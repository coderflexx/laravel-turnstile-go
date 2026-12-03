// These tests call Cloudflare's real siteverify endpoint with Cloudflare's
// published testing secrets, so they need network access but no Cloudflare
// account.
package feature_test

import (
	"net/url"
	"testing"

	turnstile "github.com/coderflexx/laravel-turnstile-go"
	"go.laravel.com/laraveltest"

	"app/tests"
)

const (
	siteKey       = "1x00000000000000000000AA"
	passingSecret = "1x0000000000000000000000000000000AA"
	failingSecret = "2x0000000000000000000000000000000AA"
	dummyToken    = "XXXX.DUMMY.TOKEN.XXXX"
)

func withSecret(t *testing.T, secret string) *laraveltest.Client {
	t.Helper()

	return tests.New(t, laraveltest.Env(map[string]string{
		"TURNSTILE_SITE_KEY":   siteKey,
		"TURNSTILE_SECRET_KEY": secret,
	}))
}

func TestTheFormRendersTheWidget(t *testing.T) {
	t.Parallel()

	withSecret(t, passingSecret).Get("/").
		AssertOK().
		AssertSeeHTML(`data-sitekey="` + siteKey + `"`).
		AssertSeeHTML(`data-action="contact"`).
		AssertSeeHTML(`data-theme="light"`).
		AssertSeeHTML(turnstile.ScriptURL)
}

func TestTheAlwaysPassSecretAcceptsTheSubmission(t *testing.T) {
	t.Parallel()

	withSecret(t, passingSecret).
		Post("/contact", url.Values{"name": {"Taylor"}, "cf-turnstile-response": {dummyToken}}).
		AssertOK().
		AssertSee("Thanks, Taylor!")
}

func TestTheAlwaysFailSecretRejectsTheSubmission(t *testing.T) {
	t.Parallel()

	withSecret(t, failingSecret).From("/").
		Post("/contact", url.Values{"name": {"Taylor"}, "cf-turnstile-response": {dummyToken}}).
		AssertRedirect("/").
		AssertInvalidMessage("cf-turnstile-response", turnstile.DefaultErrorMessage).
		AssertValid("name")
}

func TestASubmissionWithoutATokenIsRejected(t *testing.T) {
	t.Parallel()

	withSecret(t, passingSecret).
		PostJSON("/contact", map[string]any{"name": "Taylor"}).
		AssertStatus(422).
		AssertInvalid("cf-turnstile-response")
}

func TestTheClientReportsCloudflaresAnswers(t *testing.T) {
	t.Parallel()

	ctx := withSecret(t, passingSecret).Context()

	passed, err := turnstile.New(func(cfg *turnstile.Config) { cfg.SecretKey = passingSecret }).
		ValidateFrom(ctx, dummyToken, "203.0.113.5")
	if err != nil {
		t.Fatalf("the passing secret returned %v", err)
	}
	if !passed.Success {
		t.Errorf("the passing secret answered %+v", passed)
	}

	failed, err := turnstile.New(func(cfg *turnstile.Config) { cfg.SecretKey = failingSecret }).
		Validate(ctx, dummyToken)
	if err != nil {
		t.Fatalf("the failing secret returned %v", err)
	}
	if failed.Success || len(failed.ErrorCodes) != 1 || failed.ErrorCodes[0] != "invalid-input-response" {
		t.Errorf("the failing secret answered %+v", failed)
	}
}
