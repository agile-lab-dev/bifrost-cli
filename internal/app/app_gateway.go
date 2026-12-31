package app

import (
	"context"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// checkGateway asks whether baseURL accepts the credentials, by listing its
// models, and whether it offers Enterprise SSO.
func (l *launcher) checkGateway(ctx context.Context, baseURL, virtualKey string, project config.Project) tui.Gateway {
	if strings.TrimSpace(baseURL) == "" {
		return tui.Gateway{}
	}
	sso := make(chan bool, 1)
	go func() { sso <- l.discoverSSO(ctx, baseURL) }()

	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := l.fetchModels(checkCtx, baseURL, virtualKey, project)
	gateway := tui.Gateway{Status: tui.GatewayAccepted, SSO: <-sso}
	switch {
	case client.IsAuthRejection(err):
		gateway.Status = tui.GatewayRejected
		// A refused project answers like a rejected credential: ask without it.
		if project != (config.Project{}) {
			if _, err := l.fetchModels(checkCtx, baseURL, virtualKey, config.Project{}); err == nil {
				gateway.Status = tui.GatewayProjectRefused
			}
		}
	case err != nil:
		gateway.Status, gateway.Err = tui.GatewayUnreachable, err
	}
	return gateway
}
