// Package httpserver provides the HTTP server and routing for Gophermart.
package httpserver

import "net/http"

// Router dispatches requests to handlers registered by method and path.
type Router struct {
	*http.ServeMux
}

// NewRouter creates a router with the supplied routes.
func NewRouter(routes ...Route) *Router {
	router := &Router{ServeMux: http.NewServeMux()}
	router.RegisterRoutes(routes)
	return router
}

// RegisterRoutes registers the given routes with the underlying mux.
func (r *Router) RegisterRoutes(routes []Route) {
	for _, route := range routes {
		r.Handle(route.Method+" "+route.Path, applyMiddleware(route.Handler, route.Middlewares...))
	}
}
