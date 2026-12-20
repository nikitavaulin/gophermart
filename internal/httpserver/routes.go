package httpserver

import "net/http"

// Route binds an HTTP method and path to a handler.
type Route struct {
	Method      string
	Path        string
	Handler     http.HandlerFunc
	Middlewares []Middleware
}
