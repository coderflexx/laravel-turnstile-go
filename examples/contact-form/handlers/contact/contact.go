// Package contact shows the contact form and handles its submissions.
package contact

import (
	turnstile "github.com/coderflexx/laravel-turnstile-go"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// Form is the form a visitor fills in.
type Form struct {
	Name      string `json:"name"`
	Turnstile string `json:"cf-turnstile-response"`
}

// Rules checks the name and asks Cloudflare about the token, passing the
// visitor's IP address along.
func (f *Form) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(250)),
		rule.Field(&f.Turnstile, turnstile.RuleFor(r)).Label("challenge"),
	), nil
}

// Show answers GET / with the contact form and the Turnstile widget.
func Show(r *web.Request) *web.Response {
	return web.View("contact", nil)
}

// Store answers POST /contact once the form passes validation, including the
// Turnstile check.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	return web.Text("Thanks, " + form.Name + "! You passed the challenge.")
}
