package command

import (
	"fmt"
	"strings"
	"testing"
)

// TestMergeResourcesPanicsOnDuplicateName keeps one part of the registry from
// silently replacing an entry of the other.
func TestMergeResourcesPanicsOnDuplicateName(t *testing.T) {
	part := map[string]resourceDescriptor{"models": {}}
	defer func() {
		if got := fmt.Sprint(recover()); !strings.Contains(got, `"models"`) {
			t.Fatalf("panic = %s, want one naming the duplicate", got)
		}
	}()
	mergeResources(part, part)
}
