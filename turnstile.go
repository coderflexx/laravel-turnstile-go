// Package turnstile adds Cloudflare Turnstile to a Laravel Go application.
//
// It renders the widget in your views, and checks the token the widget
// produces with Cloudflare's siteverify endpoint, either through the [Rule]
// validation rule or by calling [Turnstile.Validate] yourself.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{turnstile.New()},
//
// Then set TURNSTILE_SITE_KEY and TURNSTILE_SECRET_KEY in your .env file.
package turnstile

import (
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"net/netip"
	"net/url"

	laravel "go.laravel.com"
)

// SiteverifyURL is Cloudflare's endpoint for verifying a Turnstile token.
const SiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// DefaultErrorMessage is the validation message for a token that Cloudflare
// rejects, unless TURNSTILE_ERROR_MESSAGE replaces it.
const DefaultErrorMessage = "The CAPTCHA thinks you are a robot! Please refresh and try again."

// Config is the package's settings.
type Config struct {
	// SiteKey is the public key that the widget markup carries.
	// TURNSTILE_SITE_KEY sets it.
	SiteKey string
	// SecretKey is the key sent to Cloudflare when a token is verified. It
	// must stay on the server. TURNSTILE_SECRET_KEY sets it.
	SecretKey string
	// ErrorMessage is the validation message for a rejected token. It may use
	// the :attribute placeholder. TURNSTILE_ERROR_MESSAGE sets it, and it
	// defaults to DefaultErrorMessage.
	ErrorMessage string
	// SiteverifyURL is where tokens are sent. It defaults to Cloudflare's
	// endpoint, and only code can change it, for example to point a test at
	// a server of its own.
	SiteverifyURL string
}

// String describes the settings with the secret key redacted, so printing
// them never leaks it.
func (c Config) String() string {
	return fmt.Sprintf("{SiteKey:%s SecretKey:%s ErrorMessage:%s SiteverifyURL:%s}",
		c.SiteKey, redact(c.SecretKey), c.ErrorMessage, c.SiteverifyURL)
}

// GoString keeps the secret key out of %#v output.
func (c Config) GoString() string {
	return "turnstile.Config" + c.String()
}

// LogValue keeps the secret key out of structured logs.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("site_key", c.SiteKey),
		slog.String("secret_key", redact(c.SecretKey)),
		slog.String("error_message", c.ErrorMessage),
		slog.String("siteverify_url", c.SiteverifyURL),
	)
}

func redact(secret string) string {
	if secret == "" {
		return ""
	}

	return "[redacted]"
}

// Turnstile is the package and its siteverify client. Install it with
// laravel.Options.Packages, and reach it from a handler or job with [From].
//
// A Turnstile is safe to use from several goroutines once the application
// has started. Register stores the application's settings in it, so give
// each application its own value from New rather than sharing one.
type Turnstile struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment:
//
//	turnstile.New(func(cfg *turnstile.Config) {
//		cfg.ErrorMessage = "Please complete the challenge and try again."
//	})
//
// Outside an application, New also builds a standalone client. Its settings
// then start empty, so set the secret key in a configure function.
func New(configure ...func(cfg *Config)) *Turnstile {
	t := &Turnstile{configure: configure}
	t.cfg = t.settings(Config{})

	return t
}

// Register installs the package in an application. It reads the settings,
// registers the client as a service, and adds the turnstileWidget and
// turnstileSiteKey functions to every view.
func (t *Turnstile) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := t.settings(Config{
		SiteKey:      env.String("TURNSTILE_SITE_KEY", ""),
		SecretKey:    env.String("TURNSTILE_SECRET_KEY", ""),
		ErrorMessage: env.String("TURNSTILE_ERROR_MESSAGE", DefaultErrorMessage),
	})

	if err := checkURL(cfg.SiteverifyURL); err != nil {
		return err
	}

	t.cfg = cfg
	app.Services(t)
	app.ViewFuncs(t.viewFuncs)

	return nil
}

// settings applies the configure functions to cfg and fills in defaults.
func (t *Turnstile) settings(cfg Config) Config {
	for _, change := range t.configure {
		change(&cfg)
	}

	if cfg.ErrorMessage == "" {
		cfg.ErrorMessage = DefaultErrorMessage
	}
	if cfg.SiteverifyURL == "" {
		cfg.SiteverifyURL = SiteverifyURL
	}

	return cfg
}

// checkURL accepts an absolute https URL, or an http URL on the local
// machine for a test server, so the secret key never crosses a network in
// plain text.
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("turnstile: the siteverify URL %q must be an absolute https URL", raw)
	}

	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if ip, err := netip.ParseAddr(host); host == "localhost" || (err == nil && ip.IsLoopback()) {
			return nil
		}
	}

	return fmt.Errorf("turnstile: the siteverify URL %q must be an absolute https URL, or http on localhost", raw)
}

// Config returns a copy of the package's settings.
func (t *Turnstile) Config() Config {
	return t.cfg
}

// String describes the client with the secret key redacted.
func (t *Turnstile) String() string {
	return "turnstile.Turnstile" + t.cfg.String()
}

// GoString keeps the secret key out of %#v output.
func (t *Turnstile) GoString() string {
	return "&" + t.String()
}

// Widget returns the widget markup for the configured site key, with
// Cloudflare's defaults. Change its fields before rendering it.
func (t *Turnstile) Widget() Widget {
	return Widget{SiteKey: t.cfg.SiteKey}
}

// From returns the Turnstile that ctx's application installed. A handler
// passes its request, and a job or command passes the ctx it received.
//
// From panics if the application didn't list the package in
// bootstrap.Options, because that mistake is in the application's setup.
func From(ctx context.Context) *Turnstile {
	return laravel.ServicesOf[*Turnstile](ctx)
}

func (t *Turnstile) viewFuncs(context.Context) template.FuncMap {
	return template.FuncMap{
		"turnstileWidget":  t.widgetFunc,
		"turnstileSiteKey": func() string { return t.cfg.SiteKey },
	}
}
