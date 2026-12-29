package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// Earlier versions stored the Pi credential in auth.json, and their receipts
// cover it in place of the extension.

// piAuthPath returns the auth.json beside a Pi models file.
func piAuthPath(modelsPath string) string {
	return filepath.Join(filepath.Dir(modelsPath), "auth.json")
}

// legacyPiReceipt reports whether receipt was captured by an earlier version.
func legacyPiReceipt(agent string, receipt *configReceipt) bool {
	return agent == "pi" && receipt != nil && len(receipt.Files) == 3 &&
		receipt.Files[2].Path == piAuthPath(receipt.Files[0].Path)
}

// migratePiReceipt removes the stored key from auth.json and returns a receipt
// that covers the extension instead, with a snapshot to roll back to.
func migratePiReceipt(receipt *configReceipt, profileID string, force bool) (migrated, rollback *configReceipt, err error) {
	paths, err := nativeConfigPaths("pi")
	if err != nil {
		return nil, nil, err
	}
	auth := piAuthPath(paths[0])
	if !receiptMatchesManifest(receipt, profileID, "pi", []string{paths[0], paths[1], auth}) {
		return nil, nil, manifestMismatchError("Pi", profileID, "pi")
	}
	if receipt.Pending && !force {
		return nil, nil, fmt.Errorf("a previous configuration attempt for Pi did not complete; rerun with --force to continue, or 'bifrost unconfigure pi --force' to discard it")
	}
	// Pi rewrites auth.json when it refreshes other providers, so only the
	// other two files must be unchanged.
	checked := *receipt
	checked.Files = receipt.Files[:2]
	if err := verifyConfiguredFiles(&checked, force); err != nil {
		return nil, nil, err
	}
	rollback, err = snapshotConfigFiles(profileID, "pi", append(paths, auth))
	if err != nil {
		return nil, nil, err
	}
	extension, err := snapshotConfigFiles(profileID, "pi", paths[2:])
	if err != nil {
		return nil, nil, err
	}
	next := *receipt
	next.Files = append(receipt.Files[:2:2], extension.Files...)
	if err := restorePiAuthEntry(auth, receipt.Files[2]); err != nil {
		return nil, nil, errors.Join(err, restoreConfigReceipt(rollback))
	}
	return &next, rollback, nil
}

// restorePiAuthEntry puts back the user's own bifrost entry of auth.json, or
// removes the one Bifrost added, and keeps every other provider as it is now.
func restorePiAuthEntry(path string, snapshot configSnapshot) error {
	current, err := readJSONEntries(path)
	if err != nil || current == nil {
		return err
	}
	content, err := originalContent(snapshot)
	if err != nil {
		return err
	}
	original := map[string]json.RawMessage{}
	if len(content) > 0 {
		if err := json.Unmarshal(content, &original); err != nil {
			return fmt.Errorf("parse the original %s: %w", path, err)
		}
	}
	if entry, ok := original["bifrost"]; ok {
		current["bifrost"] = entry
	} else if _, ok := current["bifrost"]; ok {
		delete(current, "bifrost")
	} else {
		return nil
	}
	body, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(path, append(body, '\n'), 0o600)
}

// readJSONEntries returns the entries of a JSON object file, or nil if it does
// not exist.
func readJSONEntries(path string) (map[string]json.RawMessage, error) {
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return entries, nil
}
