// Package bootstrap configures the contact form application.
package bootstrap

import (
	turnstile "github.com/coderflexx/laravel-turnstile-go"
	laravel "go.laravel.com"

	"app/resources"
	"app/routes"
)

// Options returns the application's options, shared by main and the tests.
func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{turnstile.New()},
		Routes: laravel.Routes{
			Web:    routes.Web,
			Health: "/up",
		},
		Views: resources.Views,
	}
}
