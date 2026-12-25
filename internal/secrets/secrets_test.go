package secrets

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestKeyForProfileSeparatesKindsAndProfiles(t *testing.T) {
	if got := keyForProfile("engineering", VirtualKey); got != "profile:engineering:virtual-key" {
		t.Fatalf("key = %q", got)
	}
	if keyForProfile("engineering", VirtualKey) == keyForProfile("production", VirtualKey) ||
		keyForProfile("engineering", VirtualKey) == keyForProfile("engineering", ManagementKey) {
		t.Fatal("profile key does not isolate profile and credential kind")
	}
}

func TestGetTreatsMissingCredentialAsEmpty(t *testing.T) {
	keyring.MockInit()
	value, err := Get("engineering", AgentToken)
	if err != nil || value != "" {
		t.Fatalf("Get() = %q, %v", value, err)
	}
}

func TestGetWrapsBackendFailure(t *testing.T) {
	keyring.MockInitWithError(errors.New("backend unavailable"))
	_, err := Get("engineering", AgentToken)
	if err == nil || !strings.Contains(err.Error(), "read agent-token") || !strings.Contains(err.Error(), "backend unavailable") {
		t.Fatalf("Get() error = %v", err)
	}
}

func TestSetTrimsCredentialAndEmptyDeletes(t *testing.T) {
	keyring.MockInit()
	if err := Set("engineering", VirtualKey, "  sk-bf-test  "); err != nil {
		t.Fatal(err)
	}
	if stored, err := keyring.Get(service, "profile:engineering:virtual-key"); err != nil || stored != "sk-bf-test" {
		t.Fatalf("stored = %q, %v", stored, err)
	}
	// The second empty value finds nothing to delete, which is not an error.
	for range 2 {
		if err := Set("engineering", VirtualKey, "  "); err != nil {
			t.Fatal(err)
		}
		if _, err := keyring.Get(service, "profile:engineering:virtual-key"); !errors.Is(err, keyring.ErrNotFound) {
			t.Fatalf("Get() after empty Set = %v", err)
		}
	}
}
