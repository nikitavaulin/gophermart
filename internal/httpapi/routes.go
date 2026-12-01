package httpapi

import "net/http"

// Route binds an HTTP method and path to a handler.
type Route struct {
	Method  string
	Path    string
	Handler http.Handler
}

// apiRoutes lists the routes served by Gophermart.
var apiRoutes = []Route{}
