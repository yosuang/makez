// Package api exposes workspace-scoped task and artifact operations over HTTP.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/makez-dev/makez/internal/artifact"
	"github.com/makez-dev/makez/internal/core"
	"github.com/makez-dev/makez/internal/store"
	"github.com/makez-dev/makez/internal/telemetry"
)

// Server holds API dependencies and access settings.
type Server struct {
	DB             *store.Store
	Google         *GoogleAuth
	AllowedOrigins []string
	SessionPolicy  store.SessionPolicy
	Artifacts      *artifact.Store
	Keys           map[string]string
	Agents         map[string]core.AgentAdapter
	Secrets        core.SecretResolver
	Metrics        *telemetry.Metrics
	Development    bool
	OperationsOnly bool
	Ready          func(context.Context) error
	// Shutdown cancels stream contexts before http.Server.Shutdown drains them.
	Shutdown           context.Context
	StreamWriteTimeout time.Duration
}
type workspaceKey struct{}

var _ ServerInterface = (*Server)(nil)

// Handler constructs the API and operations routes with shared middleware.
func (s *Server) Handler() http.Handler {
	e := echo.NewWithConfig(echo.Config{Logger: slog.Default(), Router: echo.NewRouter(echo.RouterConfig{AutoHandleHEAD: true, OptionsMethodHandler: func(_ *echo.Context) error { return echo.ErrMethodNotAllowed }, UseEscapedPathForMatching: true, UnescapePathParamValues: true})})
	e.HTTPErrorHandler = s.handleError
	e.Use(s.observe, s.allowBrowser, s.authorize)
	e.GET("/healthz", func(c *echo.Context) error { return c.String(200, "ok") })
	e.GET("/readyz", s.ready)
	s.registerDocs(e)
	if !s.OperationsOnly {
		RegisterHandlers(e, s)
	}
	return e
}
func workspace(r *http.Request) string { return r.Context().Value(workspaceKey{}).(string) }

// ListAgents lists registered agent adapters.
func (s *Server) ListAgents(c *echo.Context) error {
	return c.JSON(200, adapterIdentities(s.Agents))
}

// adapterIdentities returns agents in a stable order. demo sorts before pi, so a
// console that falls back to the first entry does not select Pi by map iteration.
func adapterIdentities(agents map[string]core.AgentAdapter) []core.AdapterIdentity {
	ids := make([]core.AdapterIdentity, 0, len(agents))
	for _, item := range agents {
		ids = append(ids, item.Identity())
	}
	slices.SortFunc(ids, func(a, b core.AdapterIdentity) int {
		if c := strings.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return strings.Compare(a.Version, b.Version)
	})
	return ids
}
