package fixture

import "net/http"

// NewServer builds the HTTP server and registers every route.
func NewServer(cfg Config, h *Handlers) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/items", h.List)
	mux.HandleFunc("/health", h.Health)
	return &http.Server{Addr: cfg.Addr, Handler: logging(cfg, mux)}
}
