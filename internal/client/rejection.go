package client

import (
	"errors"
	"net/http"
	"strings"
)

// IsAuthRejection reports whether the gateway refused the credential of a
// request, or the lack of one, including a refused Enterprise SSO refresh.
func IsAuthRejection(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return true
	case http.StatusBadRequest:
		return strings.HasSuffix(apiErr.URL, "/api/agent/auth/refresh")
	}
	return false
}
