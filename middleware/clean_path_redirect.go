package middleware

import (
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
)

// CleanPathRedirect cleans the path and redirects if it changed, except for /assets/.
// A path to charts.json or box_contents.json is cleaned but gets no trailing slash: it is a file, not a manual page.
// NOTE THIS CAN GET CACHED! Clear your browser cache to see changes
func CleanPathRedirect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx := chi.RouteContext(r.Context())

		routePath := rctx.RoutePath
		if routePath == "" {
			if r.URL.RawPath != "" {
				routePath = r.URL.RawPath
			} else {
				routePath = r.URL.Path
			}
		}

		//Do not redirect assets folder
		if !strings.Contains(routePath, "/assets/") {
			cleanPath := path.Clean(routePath)
			switch path.Base(cleanPath) {
			case "charts.json", "box_contents.json":
			default:
				cleanPath += "/"
			}

			rctx.RoutePath = cleanPath
			r.URL.Path = cleanPath
		}

		next.ServeHTTP(w, r)
	})
}
