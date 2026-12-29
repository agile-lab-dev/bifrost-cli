package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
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
// that covers the extension instead, with a snapshot to roll back to and the
// files now configured.
func migratePiReceipt(receipt *configReceipt, profileID string, force bool) (migrated, rollback *configReceipt, paths []string, err error) {
	agent, _ := harness.Get("pi")
	paths, err = nativeConfigPaths(agent.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	auth := piAuthPath(paths[0])
	if err := checkReceipt(receipt, profileID, agent, []string{paths[0], paths[1], auth}, force); err != nil {
		return nil, nil, nil, err
	}
	// Pi rewrites auth.json when it refreshes other providers, so only the
	// other two files must be unchanged.
	checked := *receipt
	checked.Files = receipt.Files[:2]
	if err := verifyConfiguredFiles(&checked, force); err != nil {
		return nil, nil, nil, err
	}
	rollback, err = snapshotConfigFiles(profileID, "pi", append(slices.Clip(paths), auth))
	if err != nil {
		return nil, nil, nil, err
	}
	extension, err := snapshotConfigFiles(profileID, "pi", paths[2:])
	if err != nil {
		return nil, nil, nil, err
	}
	next := *receipt
	next.Files = append(receipt.Files[:2:2], extension.Files...)
	if err := restorePiAuthEntry(auth, receipt.Files[2]); err != nil {
		return nil, nil, nil, errors.Join(err, restoreConfigReceipt(rollback))
	}
	return &next, rollback, paths, nil
}

// restorePiAuthEntry puts back the user's own bifrost entry of auth.json, or
// removes the one Bifrost added, and keeps every other provider as it is now.
// A symlinked auth.json becomes a link again if no other provider changed.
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
	entry, ok := original["bifrost"]
	if ok {
		current["bifrost"] = entry
	} else if _, ok := current["bifrost"]; ok {
		delete(current, "bifrost")
	} else {
		return nil
	}
	if snapshot.LinkTarget != "" && sameJSON(current, original) {
		return restoreConfigReceipt(&configReceipt{Files: []configSnapshot{snapshot}})
	}
	body, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(path, append(body, '\n'), 0o600)
}

// sameJSON reports whether two JSON objects differ only in formatting.
func sameJSON(a, b map[string]json.RawMessage) bool {
	return maps.EqualFunc(a, b, func(x, y json.RawMessage) bool {
		var first, second any
		return json.Unmarshal(x, &first) == nil && json.Unmarshal(y, &second) == nil && reflect.DeepEqual(first, second)
	})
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
