package turnstile_test

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	turnstile "github.com/coderflexx/laravel-turnstile-go"
)

func TestValidateReadsCloudflaresAnswer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		answer httpclienttest.Answer
		want   turnstile.Response
	}{
		{
			name: "a valid token",
			answer: httpclienttest.JSON(map[string]any{
				"success":      true,
				"error-codes":  []string{},
				"challenge_ts": "2026-12-03T10:00:00.000Z",
				"hostname":     "example.com",
				"action":       "contact",
				"cdata":        "session-1",
				"metadata":     map[string]any{"ephemeral_id": "x:abc"},
			}),
			want: turnstile.Response{
				Success:     true,
				ErrorCodes:  []string{},
				ChallengeTS: "2026-12-03T10:00:00.000Z",
				Hostname:    "example.com",
				Action:      "contact",
				CData:       "session-1",
				Metadata:    map[string]any{"ephemeral_id": "x:abc"},
			},
		},
		{
			name: "a rejected token",
			answer: httpclienttest.JSON(map[string]any{
				"success":     false,
				"error-codes": []string{"invalid-input-response"},
			}),
			want: turnstile.Response{ErrorCodes: []string{"invalid-input-response"}},
		},
		{
			name:   "an empty body",
			answer: httpclienttest.Text(""),
			want:   turnstile.Response{Message: turnstile.UnknownErrorMessage},
		},
		{
			name:   "a blank body",
			answer: httpclienttest.Text("  \n"),
			want:   turnstile.Response{Message: turnstile.UnknownErrorMessage},
		},
		{
			name:   "an empty object",
			answer: httpclienttest.Text("{}"),
			want:   turnstile.Response{Message: turnstile.UnknownErrorMessage},
		},
		{
			name:   "an empty list",
			answer: httpclienttest.Text("[]"),
			want:   turnstile.Response{Message: turnstile.UnknownErrorMessage},
		},
		{
			name:   "null",
			answer: httpclienttest.Text("null"),
			want:   turnstile.Response{Message: turnstile.UnknownErrorMessage},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			httpclienttest.New(client).Respond(pattern, test.answer).PreventStrayRequests()

			got, err := turnstile.From(client.Context()).Validate(client.Context(), token)
			if err != nil {
				t.Fatalf("Validate returned %v", err)
			}

			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestValidateReportsFailuresAsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		answer httpclienttest.Answer
		check  func(err error) bool
	}{
		{
			name:   "an unreachable Cloudflare",
			answer: httpclienttest.FailedConnection(),
			check: func(err error) bool {
				var failed *httpclient.ConnectionError
				return errors.As(err, &failed)
			},
		},
		{
			name:   "a server error",
			answer: httpclienttest.Status(500),
			check: func(err error) bool {
				var status *httpclient.StatusError
				return errors.As(err, &status) && status.Response.Status == 500
			},
		},
		{
			name:   "a body that isn't JSON",
			answer: httpclienttest.Text("<html>Bad gateway</html>"),
			check: func(err error) bool {
				return strings.Contains(err.Error(), "invalid JSON")
			},
		},
		{
			name:   "JSON of the wrong shape",
			answer: httpclienttest.Text(`{"success":"yes"}`),
			check: func(err error) bool {
				return strings.Contains(err.Error(), "unexpected JSON")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			httpclienttest.New(client).Respond(pattern, test.answer).PreventStrayRequests()

			_, err := turnstile.From(client.Context()).Validate(client.Context(), token)
			if err == nil || !test.check(err) {
				t.Errorf("got error %v", err)
			}
		})
	}
}

func TestValidateRejectsTokensWithoutAskingCloudflare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		token string
		code  string
	}{
		{"an empty token", "", "missing-input-response"},
		{"a blank token", " \t\n", "missing-input-response"},
		{"a token over the limit", strings.Repeat("a", turnstile.MaxTokenLength+1), "invalid-input-response"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			cloudflare := httpclienttest.New(client)

			got, err := turnstile.From(client.Context()).Validate(client.Context(), test.token)
			if err != nil {
				t.Fatalf("Validate returned %v", err)
			}

			want := turnstile.Response{ErrorCodes: []string{test.code}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
			cloudflare.AssertNothingSent()
		})
	}
}

func TestValidateSendsTheSecretTheTokenAndTheIP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		token    string
		ip       string
		wantIP   string
		wantSent string
	}{
		{name: "no IP", token: token, wantSent: token},
		{name: "an IPv4 address", token: token, ip: "203.0.113.5", wantIP: "203.0.113.5", wantSent: token},
		{name: "an IPv6 address", token: token, ip: "2001:db8::1", wantIP: "2001:db8::1", wantSent: token},
		{name: "an IPv4-mapped address", token: token, ip: "::ffff:203.0.113.5", wantIP: "203.0.113.5", wantSent: token},
		{name: "an unspecified address", token: token, ip: "0.0.0.0", wantSent: token},
		{name: "text that isn't an address", token: token, ip: "not-an-ip", wantSent: token},
		{name: "a token with spaces around it", token: "  " + token + "\n", wantSent: token},
		{name: "a token at the limit", token: strings.Repeat("a", turnstile.MaxTokenLength), wantSent: strings.Repeat("a", turnstile.MaxTokenLength)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			cloudflare := httpclienttest.New(client).
				Respond(pattern, httpclienttest.JSON(map[string]any{"success": true})).
				PreventStrayRequests()

			if _, err := turnstile.From(client.Context()).ValidateFrom(client.Context(), test.token, test.ip); err != nil {
				t.Fatalf("ValidateFrom returned %v", err)
			}

			cloudflare.AssertSentCount(1)
			req := cloudflare.Sent()[0]
			want := map[string]any{"secret": secretKey, "response": test.wantSent}
			if test.wantIP != "" {
				want["remoteip"] = test.wantIP
			}
			if req.Method != "POST" || req.URL != turnstile.SiteverifyURL {
				t.Errorf("sent %s %s", req.Method, req.URL)
			}
			if !req.HasHeader("Accept", "application/json") {
				t.Errorf("sent Accept %q", req.Header.Get("Accept"))
			}
			if got := req.Data(); !reflect.DeepEqual(got, want) {
				t.Errorf("sent %v, want %v", got, want)
			}
		})
	}
}

func TestValidateNeedsTheSecretKey(t *testing.T) {
	t.Parallel()

	client := newApp(t, laraveltest.Env(map[string]string{"TURNSTILE_SECRET_KEY": ""}))
	cloudflare := httpclienttest.New(client)

	_, err := turnstile.From(client.Context()).Validate(client.Context(), token)
	if !errors.Is(err, turnstile.ErrMissingSecretKey) {
		t.Errorf("got %v, want ErrMissingSecretKey", err)
	}
	cloudflare.AssertNothingSent()
}

func TestTheSettingsComeFromTheEnvironmentAndCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		env       map[string]string
		configure []func(cfg *turnstile.Config)
		want      turnstile.Config
	}{
		{
			name: "the defaults",
			env:  map[string]string{"TURNSTILE_SITE_KEY": "", "TURNSTILE_SECRET_KEY": ""},
			want: turnstile.Config{ErrorMessage: turnstile.DefaultErrorMessage, SiteverifyURL: turnstile.SiteverifyURL},
		},
		{
			name: "the environment",
			env: map[string]string{
				"TURNSTILE_SITE_KEY":      "site",
				"TURNSTILE_SECRET_KEY":    "secret",
				"TURNSTILE_ERROR_MESSAGE": "Try again.",
			},
			want: turnstile.Config{SiteKey: "site", SecretKey: "secret", ErrorMessage: "Try again.", SiteverifyURL: turnstile.SiteverifyURL},
		},
		{
			name: "code changes what the environment set",
			env:  map[string]string{"TURNSTILE_SITE_KEY": "site", "TURNSTILE_SECRET_KEY": "secret"},
			configure: []func(cfg *turnstile.Config){
				func(cfg *turnstile.Config) { cfg.ErrorMessage = "From code." },
				func(cfg *turnstile.Config) { cfg.SiteverifyURL = "http://127.0.0.1:9999/siteverify" },
			},
			want: turnstile.Config{SiteKey: "site", SecretKey: "secret", ErrorMessage: "From code.", SiteverifyURL: "http://127.0.0.1:9999/siteverify"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := laraveltest.New(t, laravel.Options{
				Packages: []laravel.Package{turnstile.New(test.configure...)},
			}, laraveltest.Env(test.env))

			if got := turnstile.From(client.Context()).Config(); got != test.want {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestPlainHTTPIsAllowedOnlyOnTheLocalMachine(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"http://localhost:8080/siteverify", "http://127.0.0.1/siteverify", "http://[::1]:9000/siteverify"} {
		_, err := laravel.New(laravel.Options{
			Config: laraveltest.Config(),
			Env:    config.NewEnv(nil),
			Packages: []laravel.Package{turnstile.New(func(cfg *turnstile.Config) {
				cfg.SiteverifyURL = raw
			})},
		})
		if err != nil {
			t.Errorf("%q: got %v, want the application to start", raw, err)
		}
	}
}

func TestACustomSiteverifyURLReceivesTheTokens(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{turnstile.New(func(cfg *turnstile.Config) {
			cfg.SecretKey = secretKey
			cfg.SiteverifyURL = "https://turnstile.test/siteverify"
		})},
	})
	fake := httpclienttest.New(client).
		Respond("turnstile.test/siteverify", httpclienttest.JSON(map[string]any{"success": true})).
		PreventStrayRequests()

	res, err := turnstile.From(client.Context()).Validate(client.Context(), token)
	if err != nil || !res.Success {
		t.Fatalf("got %+v, %v", res, err)
	}
	fake.AssertSentCount(1)
}

func TestAnInvalidSiteverifyURLStopsTheApplication(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"challenges.cloudflare.com/siteverify",
		"ftp://example.com",
		"https://",
		"::",
		"http://challenges.cloudflare.com/turnstile/v0/siteverify",
		"http://10.0.0.5/siteverify",
	} {
		_, err := laravel.New(laravel.Options{
			Config: laraveltest.Config(),
			Env:    config.NewEnv(nil),
			Packages: []laravel.Package{turnstile.New(func(cfg *turnstile.Config) {
				cfg.SiteverifyURL = raw
			})},
		})

		if err == nil || !strings.Contains(err.Error(), "must be an absolute https URL") {
			t.Errorf("%q: got %v, want an error about the URL", raw, err)
		}
	}
}

func TestAStandaloneClientWorksWithoutAnApplication(t *testing.T) {
	t.Parallel()

	client := newApp(t)
	fake := httpclienttest.New(client).
		Respond(pattern, httpclienttest.JSON(map[string]any{"success": true})).
		PreventStrayRequests()

	standalone := turnstile.New(func(cfg *turnstile.Config) { cfg.SecretKey = "standalone" })
	res, err := standalone.Validate(client.Context(), token)
	if err != nil || !res.Success {
		t.Fatalf("got %+v, %v", res, err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["secret"] == "standalone"
	})

	if _, err := turnstile.New().Validate(client.Context(), token); !errors.Is(err, turnstile.ErrMissingSecretKey) {
		t.Errorf("a client without a secret returned %v", err)
	}
}

func TestTheSecretKeyStaysOutOfOutput(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-value"
	cfg := turnstile.Config{SiteKey: siteKey, SecretKey: secret}
	client := turnstile.New(func(c *turnstile.Config) { c.SecretKey = secret })

	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("settings", "turnstile", cfg)

	outputs := []string{
		fmt.Sprint(cfg),
		fmt.Sprintf("%+v", cfg),
		fmt.Sprintf("%#v", cfg),
		fmt.Sprint(client),
		fmt.Sprintf("%+v", client),
		fmt.Sprintf("%#v", client),
		logged.String(),
	}
	for _, out := range outputs {
		if strings.Contains(out, secret) {
			t.Errorf("the secret leaked into %q", out)
		}
		if !strings.Contains(out, "[redacted]") {
			t.Errorf("%q doesn't mark the secret as redacted", out)
		}
	}
}
