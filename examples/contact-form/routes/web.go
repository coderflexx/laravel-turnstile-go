// Package routes holds the application's routes.
package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/contact"
)

// Web registers the browser routes.
func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", contact.Show).Name("contact.show")
	route.Post("/contact", contact.Store).Name("contact.store")
}
