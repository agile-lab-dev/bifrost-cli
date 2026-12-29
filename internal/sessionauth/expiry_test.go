package sessionauth

import "testing"

func TestExpiryFollowsTheStoredToken(t *testing.T) {
	store := memoryStore{}
	RecordExpiry(store, "test", "token", 3600)
	if got := CheckToken(store, "test", "token"); got != TokenFresh {
		t.Fatalf("state = %v", got)
	}
	if got := CheckToken(store, "test", "other"); got != TokenUnvalidated {
		t.Fatalf("other token: state = %v", got)
	}
	if err := (Authenticator{Store: store, ProfileID: "test"}).Clear(); err != nil {
		t.Fatal(err)
	}
	if len(store) != 0 {
		t.Fatalf("store = %v", store)
	}
}
