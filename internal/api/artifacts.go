package api

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"

	"github.com/labstack/echo/v5"
)

// ListTaskArtifacts lists immutable results.
func (s *Server) ListTaskArtifacts(c *echo.Context, id string) error {
	r := c.Request()
	items, err := s.DB.Artifacts(r.Context(), workspace(r), id)
	if err != nil {
		return err
	}
	result := make([]ArtifactResponse, 0, len(items))
	for _, a := range items {
		result = append(result, artifactResponse(a))
	}
	return c.JSON(200, result)
}

// DownloadArtifact streams a stored artifact.
func (s *Server) DownloadArtifact(c *echo.Context, id string) error {
	r, w := c.Request(), c.Response()
	a, err := s.DB.Artifact(r.Context(), workspace(r), id)
	if err != nil {
		return err
	}
	f, err := s.Artifacts.OpenVerified(a.StorageKey, a.SHA256, a.Size)
	if err != nil {
		s.Metrics.ArtifactFailure(r.Context(), "download")
		return err
	}
	defer f.Close() //nolint:errcheck // The artifact is read-only and response streaming handles read errors.
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", path.Base(a.Path)))
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	if r.Method == http.MethodHead {
		return c.NoContent(200)
	}
	_, err = io.Copy(w, f)
	return err
}
