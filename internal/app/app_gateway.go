package app

import (
	"context"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// checkGateway asks whether baseURL accepts the credentials, by listing its
// models, and whether it offers Enterprise SSO.
func (l *launcher) checkGateway(ctx context.Context, baseURL, virtualKey string) tui.Gateway {
	if strings.TrimSpace(baseURL) == "" {
		return tui.Gateway{}
	}
	sso := make(chan bool, 1)
	go func() { sso <- l.discoverSSO(ctx, baseURL) }()

	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := l.app.fetchModels(checkCtx, l.profile.ID, l.profile.BaseURL, baseURL, virtualKey)
	gateway := tui.Gateway{SSO: <-sso, Rejected: client.IsAuthRejection(err)}
	if !gateway.Rejected {
		gateway.Err = err
	}
	return gateway
}
