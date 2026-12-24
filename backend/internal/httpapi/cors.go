package httpapi

import "net/http"

func WithCORS(next http.Handler, origin string) http.Handler {
	if origin == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		requestOrigin := r.Header.Get("Origin")
		if requestOrigin == "" {
			next.ServeHTTP(w, r)
			return
		}
		if requestOrigin != origin {
			writeJSON(w, http.StatusForbidden, apiError{Error: "origin не разрешён"})
			return
		}
		if r.Method == http.MethodOptions {
			writePreflight(w, r, origin)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		next.ServeHTTP(w, r)
	})
}

func writePreflight(w http.ResponseWriter, r *http.Request, origin string) {
	w.Header().Add("Vary", "Access-Control-Request-Method")
	w.Header().Add("Vary", "Access-Control-Request-Headers")
	method := r.Header.Get("Access-Control-Request-Method")
	if method != http.MethodGet && method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{Error: "метод не разрешён"})
		return
	}
	if r.Header.Get("Access-Control-Request-Headers") != "" {
		writeJSON(w, http.StatusForbidden, apiError{Error: "заголовки запроса не разрешены"})
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD")
	w.WriteHeader(http.StatusNoContent)
}
