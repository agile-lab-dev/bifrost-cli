package sessionauth

import (
	"fmt"
	"testing"
	"time"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// TestDocsTokenTimings keeps the guide's minutes those of the code.
func TestDocsTokenTimings(t *testing.T) {
	testenv.CheckSays(t, "../../website/src/content/docs/guides/enterprise-sso.md",
		fmt.Sprintf("in its last %d minutes", int(expiryMargin/time.Minute)),
		fmt.Sprintf("every %d minutes", int(recheckAfter/time.Minute)),
		fmt.Sprintf("for up to %d minutes", int(recheckAfter/time.Minute)))
}
