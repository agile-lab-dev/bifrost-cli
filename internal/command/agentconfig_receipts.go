package command

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/mcp"
)

// configReceipt records enough state to safely undo explicit agent configuration.
type configReceipt struct {
	Version   int              `json:"version"`
	ContextID string           `json:"context_id"`
	Agent     string           `json:"agent"`
	CreatedAt time.Time        `json:"created_at"`
	Pending   bool             `json:"pending"`
	Files     []configSnapshot `json:"files"`
	// ManagedEnv records the Claude model variables Bifrost last wrote.
	ManagedEnv map[string]string `json:"managed_env,omitzero"`
	// InheritedEnv holds pre-Bifrost values of variables that Original shows
	// as another context wrote them; nil means absent.
	InheritedEnv map[string]any `json:"inherited_env,omitempty"`
	// MCPServers are the user-scope MCP servers that configure saved in Claude
	// Code, by the CLAUDE_CONFIG_DIR it ran with; "" is the default.
	MCPServers map[string]mcp.Server `json:"mcp_servers,omitempty"`
}

// configSnapshot records the original and configured state of one exact file.
// For vscode it describes the Bifrost entry instead: restore it only with restoreVSCode.
// If LinkTarget is set, Path was a symlink rather than a regular file: only
// the link target is captured (Original/Mode/ConfiguredSHA256 don't apply),
// and restoration recreates the symlink instead of writing byte content.
type configSnapshot struct {
	Path             string `json:"path"`
	Existed          bool   `json:"existed"`
	Mode             uint32 `json:"mode"`
	Original         []byte `json:"original,omitempty"`
	ConfiguredSHA256 string `json:"configured_sha256,omitempty"`
	LinkTarget       string `json:"link_target,omitempty"`
}

// otherReceipts returns the other contexts' receipts for agent that cover configPath.
func otherReceipts(receiptPath, agentID, configPath string) ([]*configReceipt, error) {
	dir := filepath.Dir(receiptPath)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var others []*configReceipt
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if path == receiptPath || !strings.HasSuffix(path, "-"+agentID+".json") {
			continue
		}
		other, err := loadConfigReceipt(path)
		if err != nil {
			return nil, err
		}
		if other != nil && slices.ContainsFunc(other.Files, func(file configSnapshot) bool { return file.Path == configPath }) {
			others = append(others, other)
		}
	}
	return others, nil
}

// manifestMismatchError refuses to reconfigure over a receipt for other files.
func manifestMismatchError(label, contextID, agentID string) error {
	return fmt.Errorf("configuration receipt for %s in context %q does not match the current file manifest; discard it with 'bifrost unconfigure %s --force' before reconfiguring", label, contextID, agentID)
}

// unfinalizedReceiptError reports a written configuration with a stale receipt.
func unfinalizedReceiptError(err error) error {
	return fmt.Errorf("configuration was written but its restoration receipt could not be finalized: %w", err)
}

// originalContent returns a snapshot's pre-Bifrost bytes. A symlink snapshot
// holds none, but configure replaces the link and leaves its target untouched.
func originalContent(snapshot configSnapshot) ([]byte, error) {
	if snapshot.LinkTarget == "" {
		return snapshot.Original, nil
	}
	target := snapshot.LinkTarget
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(snapshot.Path), target)
	}
	body, err := os.ReadFile(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

// receiptMatchesManifest reports whether receipt was captured for the same
// context, agent, and exact set of file paths currently in effect. A
// mismatch (e.g. a changed $HOME between runs) means the receipt's captured
// originals no longer correspond to the files about to be configured, so it
// cannot be trusted to restore them correctly.
func receiptMatchesManifest(receipt *configReceipt, profileID, agentID string, paths []string) bool {
	if receipt.ContextID != profileID || receipt.Agent != agentID || len(receipt.Files) != len(paths) {
		return false
	}
	for index, path := range paths {
		if receipt.Files[index].Path != path {
			return false
		}
	}
	return true
}

// rollbackFailedConfigure restores original files after a failed
// WriteNativeConfig call. The receipt is the only backup of the user's
// pre-configuration state, so it is preserved for manual recovery whenever
// rollback itself fails, and removed only once rollback has succeeded.
func rollbackFailedConfigure(receipt *configReceipt, receiptPath string, writeErr error) error {
	if rollbackErr := restoreConfigReceipt(receipt); rollbackErr != nil {
		return fmt.Errorf("configuration failed (%w) and could not be rolled back (%w); the restoration receipt was preserved at %s for manual recovery", writeErr, rollbackErr, receiptPath)
	}
	if removeErr := os.Remove(receiptPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return fmt.Errorf("configuration failed (%w) and was rolled back, but the receipt could not be removed: %w", writeErr, removeErr)
	}
	return writeErr
}

// rollbackReconfigureFailure restores the state captured immediately before
// a failed attempt to reconfigure an already-configured agent, preserving
// the existing canonical receipt: the prior configuration this rolls back
// to is still valid and remains restorable via unconfigure.
func rollbackReconfigureFailure(attemptSnapshot *configReceipt, writeErr error) error {
	if rollbackErr := restoreConfigReceipt(attemptSnapshot); rollbackErr != nil {
		return fmt.Errorf("configuration failed (%w) and could not be rolled back to the last working configuration (%w)", writeErr, rollbackErr)
	}
	return writeErr
}

// agentReceiptPath returns the receipt path for one context and agent pair.
func (r *Runner) agentReceiptPath(env *environment, agentID string) string {
	return filepath.Join(filepath.Dir(env.StatePath), "receipts", env.ProfileID+"-"+agentID+".json")
}

// newConfigReceipt returns a receipt that records no files yet.
func newConfigReceipt(contextID, agentID string) *configReceipt {
	return &configReceipt{Version: 1, ContextID: contextID, Agent: agentID, CreatedAt: time.Now().UTC()}
}

// snapshotConfigFiles captures original files before any configuration mutation.
func snapshotConfigFiles(contextID, agentID string, paths []string) (*configReceipt, error) {
	receipt := newConfigReceipt(contextID, agentID)
	receipt.Pending = true
	for _, path := range paths {
		snapshot := configSnapshot{Path: path, Mode: 0o600}
		// Check for a symlink first (Lstat, not Stat) so a symlink-backed
		// config file (e.g. one managed by a dotfiles tool) is captured as
		// a link rather than by reading through to its target's bytes —
		// WriteAtomic's os.Rename would otherwise replace the symlink
		// itself with a plain file on restore.
		linkInfo, lstatErr := os.Lstat(path)
		if lstatErr == nil && linkInfo.Mode()&os.ModeSymlink != 0 {
			target, readErr := os.Readlink(path)
			if readErr != nil {
				return nil, fmt.Errorf("read symlink %s: %w", path, readErr)
			}
			snapshot.Existed = true
			snapshot.LinkTarget = target
			receipt.Files = append(receipt.Files, snapshot)
			continue
		}
		body, err := os.ReadFile(path)
		if err == nil {
			info, statErr := os.Stat(path)
			if statErr != nil {
				return nil, fmt.Errorf("stat %s: %w", path, statErr)
			}
			snapshot.Existed = true
			snapshot.Mode = uint32(info.Mode().Perm())
			snapshot.Original = body
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		receipt.Files = append(receipt.Files, snapshot)
	}
	return receipt, nil
}

// recordConfiguredHashes records the expected post-configuration file contents.
func recordConfiguredHashes(receipt *configReceipt) error {
	for index := range receipt.Files {
		body, err := os.ReadFile(receipt.Files[index].Path)
		if err != nil {
			return fmt.Errorf("read configured file %s: %w", receipt.Files[index].Path, err)
		}
		receipt.Files[index].ConfiguredSHA256 = sha256Hex(body)
	}
	return nil
}

// verifyConfiguredFiles refuses to overwrite subsequent user changes by default.
func verifyConfiguredFiles(receipt *configReceipt, force bool) error {
	if force {
		return nil
	}
	for _, snapshot := range receipt.Files {
		body, err := os.ReadFile(snapshot.Path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && snapshot.ConfiguredSHA256 == "" {
				continue
			}
			return fmt.Errorf("%s changed after Bifrost configured it; rerun with --force to overwrite", snapshot.Path)
		}
		if snapshot.ConfiguredSHA256 != "" && sha256Hex(body) != snapshot.ConfiguredSHA256 {
			return fmt.Errorf("%s changed after Bifrost configured it; rerun with --force to overwrite", snapshot.Path)
		}
	}
	return nil
}

// restoreConfigReceipt restores original files or removes files created by configuration.
func restoreConfigReceipt(receipt *configReceipt) error {
	for _, snapshot := range receipt.Files {
		if !snapshot.Existed {
			if err := os.Remove(snapshot.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove generated config %s: %w", snapshot.Path, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(snapshot.Path), 0o700); err != nil {
			return fmt.Errorf("create config directory: %w", err)
		}
		if snapshot.LinkTarget != "" {
			if err := os.Remove(snapshot.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove configured file %s before restoring symlink: %w", snapshot.Path, err)
			}
			if err := os.Symlink(snapshot.LinkTarget, snapshot.Path); err != nil {
				return fmt.Errorf("restore symlink %s: %w", snapshot.Path, err)
			}
			continue
		}
		if err := config.WriteAtomic(snapshot.Path, snapshot.Original, os.FileMode(snapshot.Mode)); err != nil {
			return fmt.Errorf("restore config %s: %w", snapshot.Path, err)
		}
	}
	return nil
}

// saveConfigReceipt writes a secret-bearing restoration receipt with owner-only permissions.
func saveConfigReceipt(path string, receipt *configReceipt) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create receipt directory: %w", err)
	}
	body, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal configuration receipt: %w", err)
	}
	if err := config.WriteAtomic(path, body, 0o600); err != nil {
		return fmt.Errorf("write configuration receipt: %w", err)
	}
	return nil
}

// loadConfigReceipt loads a receipt or returns nil when none exists.
func loadConfigReceipt(path string) (*configReceipt, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read configuration receipt: %w", err)
	}
	var receipt configReceipt
	if err := json.Unmarshal(body, &receipt); err != nil {
		return nil, fmt.Errorf("parse configuration receipt: %w", err)
	}
	if receipt.Version != 1 {
		return nil, fmt.Errorf("unsupported configuration receipt version %d", receipt.Version)
	}
	return &receipt, nil
}

// sha256Hex returns a stable content digest for change detection.
func sha256Hex(body []byte) string {
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

// receiptConfigPaths retains the restore contract for older Codex receipts that
// captured auth.json as well as config.toml. New receipts only capture config.
func receiptConfigPaths(agent string, paths []string, receipt *configReceipt) []string {
	if legacyPiReceipt(agent, receipt) && len(paths) >= 2 {
		return []string{paths[0], paths[1], piAuthPath(paths[0])}
	}
	if agent != "codex" || receipt == nil || len(paths) != 1 || len(receipt.Files) != 2 {
		return paths
	}
	legacy := []string{filepath.Join(filepath.Dir(paths[0]), "auth.json"), paths[0]}
	if receipt.Files[0].Path == legacy[0] && receipt.Files[1].Path == legacy[1] {
		return legacy
	}
	return paths
}

// recordedAntigravityPaths returns the profile paths an earlier configure
// recorded, so unconfigure can restore them after SHELL or ZDOTDIR changed.
func recordedAntigravityPaths(receipt *configReceipt) ([]string, bool) {
	if receipt == nil {
		return nil, false
	}
	recorded := make([]string, len(receipt.Files))
	for i, file := range receipt.Files {
		recorded[i] = file.Path
	}
	if !harness.ValidRecordedAntigravityPaths(recorded) {
		return nil, false
	}
	return recorded, true
}
