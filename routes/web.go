package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Web holds only the fallback: host-dependent routes live in Surfaces (ADR-0011 §3).
func Web(route *routing.Router, cfg *config.Config) {
	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
