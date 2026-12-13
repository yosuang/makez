package api

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/labstack/echo/v5"
	"github.com/makez-dev/makez/internal/store"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/oauth2"
)

// GoogleConfig pins the redirect and frontend origins; credentials are supplied by environment configuration.
type GoogleConfig struct {
	ClientID, ClientSecret, RedirectURL, FrontendOrigin string
	Development                                         bool
}

// GoogleAuth implements authorization code with PKCE and verified OIDC claims.
type GoogleAuth struct {
	config   GoogleConfig
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewGoogleAuth discovers only Google's canonical issuer. Tests use a local provider internally.
func NewGoogleAuth(ctx context.Context, c GoogleConfig) (*GoogleAuth, error) {
	return newGoogleAuth(ctx, c, "https://accounts.google.com")
}
func newGoogleAuth(ctx context.Context, c GoogleConfig, issuer string) (*GoogleAuth, error) {
	if c.ClientID == "" || c.ClientSecret == "" {
		return nil, errors.New("google client ID and secret are required")
	}
	front, err := url.Parse(c.FrontendOrigin)
	if err != nil || front.Host == "" || front.User != nil || front.RawQuery != "" || front.Fragment != "" || front.Path != "" || (front.Scheme != "https" && (!c.Development || front.Scheme != "http" || !loopbackHost(front.Hostname()))) {
		return nil, errors.New("invalid frontend origin")
	}
	callback, err := url.Parse(c.RedirectURL)
	if err != nil || callback.Host == "" || callback.User != nil || callback.Path != "/v1/auth/google/callback" || callback.RawQuery != "" || callback.Fragment != "" || (callback.Scheme != "https" && (!c.Development || callback.Scheme != "http" || !loopbackHost(callback.Hostname()))) {
		return nil, errors.New("invalid Google callback URL")
	}
	if !sameSite(front, callback) {
		return nil, errors.New("cross-site browser authentication requires a separately approved cookie or BFF design")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	return &GoogleAuth{config: c, oauth: oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, RedirectURL: c.RedirectURL, Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, verifier: provider.Verifier(&oidc.Config{ClientID: c.ClientID})}, nil
}
func loopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func sameSite(front, callback *url.URL) bool {
	if front.Scheme != callback.Scheme {
		return false
	}
	if strings.EqualFold(front.Hostname(), callback.Hostname()) {
		return true
	}
	left, leftErr := publicsuffix.EffectiveTLDPlusOne(front.Hostname())
	right, rightErr := publicsuffix.EffectiveTLDPlusOne(callback.Hostname())
	return leftErr == nil && rightErr == nil && strings.EqualFold(left, right)
}

func (s *Server) cookieName(kind string) string {
	if s.Development {
		return "makez-" + kind
	}
	return "__Host-makez-" + kind
}
func (s *Server) setAuthCookie(c *echo.Context, kind, value string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(c.Response(), &http.Cookie{Name: s.cookieName(kind), Value: value, Path: "/", HttpOnly: true, Secure: !s.Development, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: maxAge})
}
func (s *Server) originAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range s.AllowedOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}
func (s *Server) csrf(c *echo.Context) error {
	if !s.originAllowed(c.Request().Header.Get("Origin")) || c.Request().Header.Get("X-Makez-CSRF") != "1" {
		return echo.NewHTTPError(403, "request origin or CSRF header rejected")
	}
	return nil
}
func (s *Server) policy() store.SessionPolicy {
	if s.SessionPolicy.Absolute == 0 {
		return store.DefaultSessionPolicy()
	}
	return s.SessionPolicy
}

// StartGoogleAuth begins a browser-bound login transaction.
func (s *Server) StartGoogleAuth(c *echo.Context, params StartGoogleAuthParams) error {
	if s.Google == nil {
		return echo.NewHTTPError(503, "Google login is not configured")
	}
	if params.ReturnTo != nil && *params.ReturnTo != "" && *params.ReturnTo != "/" {
		return echo.NewHTTPError(400, "unsupported return path")
	}
	l, err := s.DB.StartLogin(c.Request().Context())
	if err != nil {
		return err
	}
	s.setAuthCookie(c, "login", l.Browser, time.Now().Add(5*time.Minute))
	return c.Redirect(http.StatusFound, s.Google.oauth.AuthCodeURL(l.State, oidc.Nonce(l.Nonce), oauth2.S256ChallengeOption(l.Verifier)))
}

// GoogleAuthCallback validates and consumes the one-time OIDC transaction.
func (s *Server) GoogleAuthCallback(c *echo.Context, params GoogleAuthCallbackParams) error {
	if s.Google == nil {
		return echo.NewHTTPError(503, "Google login is not configured")
	}
	browser, err := c.Request().Cookie(s.cookieName("login"))
	if err != nil {
		return store.ErrUnauthenticated
	}
	state := ""
	if params.State != nil {
		state = *params.State
	}
	l, err := s.DB.ConsumeLogin(c.Request().Context(), state, browser.Value)
	s.setAuthCookie(c, "login", "", time.Unix(1, 0))
	if err != nil {
		return err
	}
	code := ""
	if params.Code != nil {
		code = *params.Code
	}
	if code == "" || len(code) > 4096 {
		return store.ErrUnauthenticated
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
	defer cancel()
	tokens, err := s.Google.oauth.Exchange(ctx, code, oauth2.VerifierOption(l.Verifier))
	if err != nil {
		return store.ErrUnauthenticated
	}
	raw, ok := tokens.Extra("id_token").(string)
	if !ok {
		return store.ErrUnauthenticated
	}
	id, err := s.Google.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != l.Nonce || id.Subject == "" {
		return store.ErrUnauthenticated
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err = id.Claims(&claims); err != nil {
		return store.ErrUnauthenticated
	}
	user, err := s.DB.LoginIdentity(ctx, store.Identity{Issuer: "https://accounts.google.com", Subject: id.Subject, Email: claims.Email, EmailVerified: claims.EmailVerified, Name: claims.Name})
	if err != nil {
		return err
	}
	pair, err := s.DB.CreateSession(ctx, user.ID, s.policy())
	if err != nil {
		return err
	}
	s.setAuthCookie(c, "refresh", pair.Refresh, pair.RefreshExpires)
	return c.Redirect(http.StatusSeeOther, s.Google.config.FrontendOrigin+"/")
}

// RefreshSession exchanges the HttpOnly cookie for a new token pair.
func (s *Server) RefreshSession(c *echo.Context) error {
	if err := s.csrf(c); err != nil {
		return err
	}
	cookie, err := c.Request().Cookie(s.cookieName("refresh"))
	if err != nil {
		return store.ErrUnauthenticated
	}
	pair, err := s.DB.Refresh(c.Request().Context(), cookie.Value, s.policy())
	if err != nil {
		if errors.Is(err, store.ErrUnauthenticated) {
			s.setAuthCookie(c, "refresh", "", time.Unix(1, 0))
		}
		return err
	}
	s.setAuthCookie(c, "refresh", pair.Refresh, pair.RefreshExpires)
	return c.JSON(200, AccessResponse{AccessToken: pair.Access, TokenType: "Bearer", ExpiresIn: pair.ExpiresIn})
}

// Logout revokes this browser session even if access has expired.
func (s *Server) Logout(c *echo.Context) error {
	if err := s.csrf(c); err != nil {
		return err
	}
	if cookie, err := c.Request().Cookie(s.cookieName("refresh")); err == nil {
		if err = s.DB.Logout(c.Request().Context(), cookie.Value); err != nil {
			return err
		}
	}
	s.setAuthCookie(c, "refresh", "", time.Unix(1, 0))
	return c.NoContent(204)
}

// LogoutAll revokes all sessions of the authenticated user.
func (s *Server) LogoutAll(c *echo.Context) error {
	if err := s.csrf(c); err != nil {
		return err
	}
	if err := s.DB.LogoutAll(c.Request().Context(), store.CurrentPrincipal(c.Request().Context())); err != nil {
		return err
	}
	s.setAuthCookie(c, "refresh", "", time.Unix(1, 0))
	return c.NoContent(204)
}

// GetMe returns the current human profile.
func (s *Server) GetMe(c *echo.Context) error {
	u, err := s.DB.Me(c.Request().Context(), store.CurrentPrincipal(c.Request().Context()))
	if err != nil {
		return err
	}
	return c.JSON(200, u)
}

// ListWorkspaces lists only joined workspaces.
func (s *Server) ListWorkspaces(c *echo.Context) error {
	w, err := s.DB.Workspaces(c.Request().Context(), store.CurrentPrincipal(c.Request().Context()))
	if err != nil {
		return err
	}
	return c.JSON(200, w)
}

func (s *Server) members(c *echo.Context, workspaceID, userID string) error {
	ctx := c.Request().Context()
	p := store.CurrentPrincipal(ctx)
	if c.Request().Method == http.MethodGet {
		result, err := s.DB.Members(ctx, p, workspaceID)
		if err != nil {
			return err
		}
		return c.JSON(200, result)
	}
	revoke := c.Request().Method == http.MethodDelete
	body := MemberChangeRequest{Role: "Viewer"}
	if !revoke {
		data, err := io.ReadAll(io.LimitReader(c.Request().Body, 1025))
		if err != nil || len(data) > 1024 {
			return echo.NewHTTPError(400, "invalid member change")
		}
		if err := json.Unmarshal(data, &body, json.RejectUnknownMembers(true)); err != nil {
			return echo.NewHTTPError(400, "invalid member change")
		}
	}
	if err := s.DB.ChangeMember(ctx, p, workspaceID, userID, body.Role, revoke); err != nil {
		return err
	}
	return c.NoContent(204)
}

// ListWorkspaceMembers lists current members for an Admin.
func (s *Server) ListWorkspaceMembers(c *echo.Context, workspaceID string) error {
	return s.members(c, workspaceID, "")
}

// UpdateWorkspaceMember changes a member's role while retaining at least one Admin.
func (s *Server) UpdateWorkspaceMember(c *echo.Context, workspaceID string, userID string) error {
	return s.members(c, workspaceID, userID)
}

// RemoveWorkspaceMember revokes an existing membership.
func (s *Server) RemoveWorkspaceMember(c *echo.Context, workspaceID string, userID string) error {
	return s.members(c, workspaceID, userID)
}

func publicAuth(method, path string) bool {
	return method == http.MethodGet && (path == "/v1/auth/google/start" || path == "/v1/auth/google/callback") || method == http.MethodPost && (path == "/v1/auth/refresh" || path == "/v1/auth/logout")
}
func unscopedAuth(path string) bool {
	return path == "/v1/me" || path == "/v1/workspaces" || path == "/v1/auth/logout-all"
}
func actionFor(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/v1/workspaces/") {
		return "members"
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return "read"
	}
	return "write"
}
