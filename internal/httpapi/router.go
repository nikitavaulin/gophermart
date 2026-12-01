// Package httpapi provides the HTTP server and routing for Gophermart.
package httpapi

import "net/http"

// Router dispatches requests to handlers registered by method and path.
type Router struct {
	*http.ServeMux
}

// NewRouter creates a router with the Gophermart API routes.
func NewRouter() *Router {
	router := &Router{ServeMux: http.NewServeMux()}
	router.RegisterRoutes(apiRoutes)
	return router
}

// RegisterRoutes registers the given routes with the underlying mux.
func (r *Router) RegisterRoutes(routes []Route) {
	for _, route := range routes {
		r.Handle(route.Method+" "+route.Path, route.Handler)
	}
}
