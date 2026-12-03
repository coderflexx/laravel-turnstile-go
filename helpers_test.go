package turnstile_test

import (
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	turnstile "github.com/coderflexx/laravel-turnstile-go"
)

const (
	siteKey   = "1x00000000000000000000AA"
	secretKey = "1x0000000000000000000000000000000AA"
	token     = "XXXX.DUMMY.TOKEN.XXXX"
	pattern   = "challenges.cloudflare.com/turnstile/*"
)

// contact is a form that checks its token with the rule.
type contact struct {
	Name      string `json:"name"`
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *contact) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required),
		rule.Field(&f.Turnstile, turnstile.Rule{}),
	)
}

// contactFromIP checks its token with a rule that forwards the visitor's IP.
type contactFromIP struct {
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *contactFromIP) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f, rule.Field(&f.Turnstile, turnstile.RuleFor(r))), nil
}

// contactWithMessage replaces the rule's message for its field.
type contactWithMessage struct {
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *contactWithMessage) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Turnstile, rule.Message(turnstile.Rule{}, "Please try the :attribute again.")),
	)
}

var views = fstest.MapFS{
	"widget.html":   {Data: []byte(`<form>{{turnstileWidget}}</form>`)},
	"options.html":  {Data: []byte(`{{turnstileWidget "theme" "dark" "language" "fr" "size" "compact" "callback" "onSuccess" "error-callback" "onError" "class" "mt-4" "data-action" "contact" "script" false}}`)},
	"site-key.html": {Data: []byte(`<div data-sitekey="{{turnstileSiteKey}}"></div>`)},
	"odd.html":      {Data: []byte(`{{turnstileWidget "theme"}}`)},
	"script.html":   {Data: []byte(`{{turnstileWidget "script" "maybe"}}`)},
}

func routes(route *routing.Router, _ *config.Config) {
	route.Post("/contact", func(r *web.Request) *web.Response {
		form, err := r.Validate[contact]()
		if err != nil {
			return web.Fail(err)
		}

		return web.Text("Thanks, " + form.Name + "!")
	})
	route.Post("/contact/ip", func(r *web.Request) *web.Response {
		if _, err := r.Validate[contactFromIP](); err != nil {
			return web.Fail(err)
		}

		return web.Text("ok")
	})
	route.Post("/contact/message", func(r *web.Request) *web.Response {
		if _, err := r.Validate[contactWithMessage](); err != nil {
			return web.Fail(err)
		}

		return web.Text("ok")
	})
	route.Post("/verify", func(r *web.Request) *web.Response {
		res, err := turnstile.From(r).ValidateRequest(r)
		if err != nil {
			return web.Fail(err)
		}

		if !res.Success {
			return web.Text("rejected")
		}

		return web.Text("passed")
	})
	route.Get("/view/{name}", func(r *web.Request) *web.Response {
		return web.View(r.PathValue("name"), nil)
	})
}

// newApp builds a test application with the package installed and the test
// keys set. Options passed by a test override the defaults.
func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"TURNSTILE_SITE_KEY":   siteKey,
			"TURNSTILE_SECRET_KEY": secretKey,
		}),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{turnstile.New()},
		Routes:   laravel.Routes{Web: routes},
		Views:    views,
	}, with...)
}
