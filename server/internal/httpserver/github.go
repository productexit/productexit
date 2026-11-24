package httpserver

import (
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

func (h *handlers) githubRoutes(r chi.Router) {
	limit := h.limitUser("github_user")
	if h.deps.GitHub == nil {
		return // routes are absent without the service (some tests build Deps by hand)
	}
	svc := h.deps.GitHub

	r.Get("/studio/products/{productId}/github", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		p, err := uuidParam(r, "productId")
		if err != nil {
			return err
		}
		out, err := svc.Settings(r.Context(), u, p)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	}))
	// The install URL carries a signed state for this user, so it isn't cached.
	r.With(limit).Post("/studio/products/{productId}/github/install", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		p, err := uuidParam(r, "productId")
		if err != nil {
			return err
		}
		url, err := svc.InstallURL(r.Context(), u, p)
		if err != nil {
			return err
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"url": url})
		return nil
	}))
	settingsAction := func(fn func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.GitHubSettings, error)) http.HandlerFunc {
		return withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
			p, err := uuidParam(r, "productId")
			if err != nil {
				return err
			}
			out, err := fn(r, w, u, p)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, out)
			return nil
		})
	}
	r.With(limit).Post("/studio/products/{productId}/github/repos", settingsAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.GitHubSettings, error) {
		var in struct {
			InstallationID int64 `json:"installationId"`
			RepoID         int64 `json:"repoId"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.GitHubSettings{}, err
		}
		return svc.LinkRepo(r.Context(), u, p, in.InstallationID, in.RepoID)
	}))
	r.Patch("/studio/products/{productId}/github/repos/{repoId}", settingsAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.GitHubSettings, error) {
		var in struct {
			ShowName bool `json:"showName"`
		}
		repoID, err := pathInt64(r, "repoId")
		if err != nil {
			return models.GitHubSettings{}, err
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.GitHubSettings{}, err
		}
		return svc.SetShowName(r.Context(), u, p, repoID, in.ShowName)
	}))
	r.Delete("/studio/products/{productId}/github/repos/{repoId}", settingsAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.GitHubSettings, error) {
		repoID, err := pathInt64(r, "repoId")
		if err != nil {
			return models.GitHubSettings{}, err
		}
		return svc.UnlinkRepo(r.Context(), u, p, repoID)
	}))
	r.With(limit).Post("/studio/products/{productId}/github/sync", settingsAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.GitHubSettings, error) {
		return svc.SyncNow(r.Context(), u, p)
	}))

	// The browser returns from GitHub to the SPA, which posts here with its token.
	r.With(limit).Post("/integrations/github/callback", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		var in struct {
			Code           string `json:"code"`
			State          string `json:"state"`
			InstallationID int64  `json:"installationId"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := svc.Callback(r.Context(), u, in.Code, in.State, in.InstallationID)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	}))
	r.Get("/me/github", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		id, err := svc.Identity(r.Context(), u)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"configured": svc.Configured(), "identity": id})
		return nil
	}))
	r.With(limit).Post("/me/github/link", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		url, err := svc.LinkURL(u)
		if err != nil {
			return err
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"url": url})
		return nil
	}))
	r.Delete("/me/github", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		if err := svc.UnlinkIdentity(r.Context(), u); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	r.With(limit).Post("/deals/{dealId}/items/{itemId}/github-check", h.dealAction([]string{"dealId", "itemId"},
		func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
			return svc.CheckTransfer(r.Context(), u, id[0], id[1])
		}))
}

func (h *handlers) githubWebhook(w http.ResponseWriter, r *http.Request) {
	if h.deps.GitHub == nil {
		apierr.Write(w, r, apierr.Unavailable("GitHub isn't connected on this server."))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid GitHub event."))
		return
	}
	if err := h.deps.GitHub.HandleWebhook(r.Context(), body, r.Header.Get("X-Hub-Signature-256"), r.Header.Get("X-GitHub-Event")); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// pathInt64 parses a numeric path parameter. A malformed one is a 404.
func pathInt64(r *http.Request, name string) (int64, error) {
	n, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || n <= 0 {
		return 0, apierr.NotFound("Not found.")
	}
	return n, nil
}
