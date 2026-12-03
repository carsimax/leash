package fixture

import (
	"log"
	"net/http"
)

// logging logs every request when cfg.Verbose is set.
func logging(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.Verbose {
			log.Println(r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}
