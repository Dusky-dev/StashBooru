package api

import (
	"net/http"
	"strings"
)

// crossSiteWriteGuard rejects state-changing requests that a browser sent
// from another site or origin, before they reach any handler.
//
// The server answers CORS preflights for every origin, and a cross-site
// <form enctype="text/plain"> can post a JSON-looking body without any
// preflight at all. Many StashBooru REST routes decode JSON without checking
// the Content-Type, so without this guard any web page could change upscaler
// executables, point the remote worker at another host, or empty the Trash on
// a server without a password, and a page on another port of the same host
// could do so even with a password, because the session cookie is SameSite=Lax.
//
// Browsers always send Origin on cross-origin POSTs and send Sec-Fetch-Site on
// every request, so the check needs neither a token nor a UI change. Clients
// that are not browsers (scripts, curl, plugins) send neither header and are
// unaffected. GraphQL keeps upstream Stash's behaviour, since third-party
// tools call it from other origins with an API key, and login/logout handle
// their own form posts.
func crossSiteWriteGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if crossSiteWriteRejected(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func crossSiteWriteRejected(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	p := r.URL.Path
	if p == gqlEndpoint || strings.HasPrefix(p, loginEndpoint) || p == logoutEndpoint {
		return false
	}
	return !mediaUploadSameOrigin(r)
}
