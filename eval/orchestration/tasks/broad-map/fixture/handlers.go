package fixture

import (
	"encoding/json"
	"net/http"
)

// Handlers serves the HTTP API on top of a Repo.
type Handlers struct{ Repo Repo }

func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.All()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(items)
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
