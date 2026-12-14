package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (a api) setWorkspaceStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	if err := a.Lifecycle.SetStatus(r.Context(), chi.URLParam(r, "id"), in.Status); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) setWorkspaceSlug(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug string `json:"slug"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	if err := a.Lifecycle.Rename(r.Context(), chi.URLParam(r, "id"), in.Slug); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) deleteWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Confirm  string `json:"confirm"`
		PurgeNow bool   `json:"purge_now"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	at, err := a.Lifecycle.RequestDelete(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), in.Confirm, in.PurgeNow)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, map[string]any{"delete_at": at.UTC()})
}

// setWorkspaceEveryone marca o desmarca el área para toda la empresa (§3.6).
func (a api) setWorkspaceEveryone(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Everyone bool `json:"everyone"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	if err := a.Lifecycle.SetEveryone(r.Context(), chi.URLParam(r, "id"), in.Everyone); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) cancelWorkspaceDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.Lifecycle.CancelDelete(r.Context(), chi.URLParam(r, "id")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
