package api

import (
	"net"
	"net/http"

	"github.com/labstack/echo/v5"
	openapi "github.com/makez-dev/makez/api"
)

const scalarDocsCSP = "default-src 'none'; " +
	"base-uri 'none'; " +
	"connect-src 'self'; " +
	"font-src https://fonts.scalar.com; " +
	"form-action 'none'; " +
	"frame-ancestors 'none'; " +
	"sandbox allow-same-origin allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads; " +
	"script-src https://unpkg.com/@scalar/api-reference@1.76.0/dist/browser/standalone.js; " +
	"style-src 'unsafe-inline'"

const scalarDocsHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="referrer" content="no-referrer">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Makez API Reference</title>
  </head>
  <body>
    <script id="api-reference" data-url="/openapi.yaml" data-configuration="{&quot;persistAuth&quot;:true}"></script>
    <script src="https://unpkg.com/@scalar/api-reference@1.76.0/dist/browser/standalone.js" crossorigin integrity="sha384-oH1C0RwqcwbVXkC+r8A+4qRoyEUQdtxAzOwumkxZtQBBcsy61FOoPt7B50OVJYYQ"></script>
  </body>
</html>`

func (s *Server) registerDocs(e *echo.Echo) {
	if !s.Development || s.OperationsOnly {
		return
	}
	e.GET("/openapi.yaml", s.handleOpenAPISpec)
	e.GET("/docs", s.handleDocs)
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) handleOpenAPISpec(c *echo.Context) error {
	if !isLoopbackRemote(c.Request().RemoteAddr) {
		return echo.ErrNotFound
	}
	return c.Blob(http.StatusOK, "application/yaml; charset=utf-8", openapi.OpenAPISpec)
}

func (s *Server) handleDocs(c *echo.Context) error {
	if !isLoopbackRemote(c.Request().RemoteAddr) {
		return echo.ErrNotFound
	}
	h := c.Response().Header()
	h.Set("Content-Security-Policy", scalarDocsCSP)
	h.Set("X-Frame-Options", "DENY")
	return c.HTML(http.StatusOK, scalarDocsHTML)
}
