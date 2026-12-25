package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Stream executes a request, refreshes a rejected agent session once, and
// copies a successful response incrementally.
func (c *Client) Stream(ctx context.Context, input Request, writer io.Writer) error {
	usedAgentToken := strings.TrimSpace(c.CredentialsSnapshot().AgentToken)
	err := c.stream(ctx, input, writer)
	refresh, refreshErr := c.refreshRejectedAgent(ctx, input, err, usedAgentToken)
	if refreshErr != nil {
		return refreshErr
	}
	if !refresh {
		return err
	}
	return c.stream(ctx, input, writer)
}

// stream executes one streaming request attempt without auth recovery.
func (c *Client) stream(ctx context.Context, input Request, writer io.Writer) error {
	req, err := c.buildRequest(ctx, input)
	if err != nil {
		return err
	}
	resp, err := c.streamingHTTPClient().Do(req)
	if err != nil {
		return fmt.Errorf("request gateway: %w", TransportError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if c.DebugWriter != nil {
		if _, err := fmt.Fprintf(c.DebugWriter, "< HTTP %d (streaming)\n", resp.StatusCode); err != nil {
			return err
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		return NewAPIError(req, resp, body, input.BodySecrets...)
	}
	if _, err := io.Copy(writer, resp.Body); err != nil {
		return fmt.Errorf("stream gateway response: %w", err)
	}
	return nil
}

// streamingHTTPClient removes the total exchange timeout that would otherwise
// terminate a healthy long-running body. The configured timeout is retained as
// ResponseHeaderTimeout when the transport supports it.
func (c *Client) streamingHTTPClient() *http.Client {
	c.streamClientMu.Lock()
	defer c.streamClientMu.Unlock()
	base := c.HTTPClient
	if base == nil {
		base = &http.Client{}
	}
	if c.streamClient != nil && c.streamClientSource == base {
		return c.streamClient
	}
	streaming := *base
	streaming.Timeout = 0

	var transport *http.Transport
	switch configured := base.Transport.(type) {
	case nil:
		transport = http.DefaultTransport.(*http.Transport).Clone()
	case *http.Transport:
		transport = configured.Clone()
	}
	if transport != nil {
		if transport.ResponseHeaderTimeout == 0 {
			transport.ResponseHeaderTimeout = c.HeaderTimeout
		}
		streaming.Transport = transport
	}
	c.streamClient = &streaming
	c.streamClientSource = base
	return c.streamClient
}
