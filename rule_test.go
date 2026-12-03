package turnstile_test

import (
	"net/url"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
)

var passed = httpclienttest.JSON(map[string]any{"success": true})

var failed = httpclienttest.JSON(map[string]any{
	"success":     false,
	"error-codes": []string{"invalid-input-response"},
})

func TestTheRuleChecksTheTokenWithCloudflare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		form   url.Values
		answer httpclienttest.Answer
		valid  bool
		sent   int
	}{
		{name: "a passing token", form: url.Values{"name": {"Taylor"}, "cf-turnstile-response": {token}}, answer: passed, valid: true, sent: 1},
		{name: "a rejected token", form: url.Values{"name": {"Taylor"}, "cf-turnstile-response": {token}}, answer: failed, sent: 1},
		{name: "a missing token", form: url.Values{"name": {"Taylor"}}, answer: passed},
		{name: "a blank token", form: url.Values{"name": {"Taylor"}, "cf-turnstile-response": {"   "}}, answer: passed},
		{name: "an empty answer", form: url.Values{"name": {"Taylor"}, "cf-turnstile-response": {token}}, answer: httpclienttest.Text(""), sent: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			cloudflare := httpclienttest.New(client).Respond(pattern, test.answer).PreventStrayRequests()

			res := client.From("/form").Post("/contact", test.form)
			if test.valid {
				res.AssertOK().AssertSee("Thanks, Taylor!")
			} else {
				res.AssertRedirect("/form").
					AssertInvalidMessage("cf-turnstile-response", "The CAPTCHA thinks you are a robot!")
			}
			cloudflare.AssertSentCount(test.sent)
		})
	}
}

func TestTheRuleAnswersJSONClientsWithA422(t *testing.T) {
	t.Parallel()

	client := newApp(t)
	httpclienttest.New(client).Respond(pattern, failed).PreventStrayRequests()

	client.PostJSON("/contact", map[string]any{"name": "Taylor", "cf-turnstile-response": token}).
		AssertStatus(422).
		AssertInvalid("cf-turnstile-response").
		AssertValid("name")
}

func TestTheRuleTreatsATokenThatIsNotTextAsMissing(t *testing.T) {
	t.Parallel()

	client := newApp(t)
	cloudflare := httpclienttest.New(client).Respond(pattern, passed)

	client.PostJSON("/contact", map[string]any{"name": "Taylor", "cf-turnstile-response": []string{token}}).
		AssertStatus(422).
		AssertInvalid("cf-turnstile-response")
	cloudflare.AssertNothingSent()
}

func TestTheRuleUsesTheConfiguredMessage(t *testing.T) {
	t.Parallel()

	client := newApp(t, laraveltest.Env(map[string]string{
		"TURNSTILE_ERROR_MESSAGE": "Please complete the :attribute challenge.",
	}))
	httpclienttest.New(client).Respond(pattern, failed)

	client.PostJSON("/contact", map[string]any{"name": "Taylor", "cf-turnstile-response": token}).
		AssertInvalidMessage("cf-turnstile-response", "Please complete the cf-turnstile-response challenge.")
}

func TestAFormMayReplaceTheRulesMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		form map[string]any
	}{
		{name: "a rejected token", form: map[string]any{"cf-turnstile-response": token}},
		{name: "a missing token", form: map[string]any{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			httpclienttest.New(client).Respond(pattern, failed)

			client.PostJSON("/contact/message", test.form).
				AssertInvalidMessage("cf-turnstile-response", "Please try the cf-turnstile-response again.")
		})
	}
}

func TestTheRuleStopsValidationWhenTheCheckCannotRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		env    map[string]string
		answer httpclienttest.Answer
	}{
		{name: "an unreachable Cloudflare", answer: httpclienttest.FailedConnection()},
		{name: "a server error", answer: httpclienttest.Status(503)},
		{name: "a missing secret key", env: map[string]string{"TURNSTILE_SECRET_KEY": ""}, answer: passed},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t, laraveltest.Env(test.env))
			httpclienttest.New(client).Respond(pattern, test.answer)

			client.Post("/contact", url.Values{"name": {"Taylor"}, "cf-turnstile-response": {token}}).
				AssertInternalServerError()
		})
	}
}

func TestRuleForSendsTheVisitorsIP(t *testing.T) {
	t.Parallel()

	client := newApp(t)
	cloudflare := httpclienttest.New(client).Respond(pattern, passed).PreventStrayRequests()

	client.WithIP("203.0.113.5").
		Post("/contact/ip", url.Values{"cf-turnstile-response": {token}}).
		AssertOK()

	cloudflare.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["remoteip"] == "203.0.113.5"
	})
}

func TestValidateRequestReadsTheTokenAndTheIP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		form   url.Values
		answer httpclienttest.Answer
		want   string
		sent   int
	}{
		{name: "a passing token", form: url.Values{"cf-turnstile-response": {token}}, answer: passed, want: "passed", sent: 1},
		{name: "a rejected token", form: url.Values{"cf-turnstile-response": {token}}, answer: failed, want: "rejected", sent: 1},
		{name: "a missing token", form: url.Values{}, answer: passed, want: "rejected"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := newApp(t)
			cloudflare := httpclienttest.New(client).Respond(pattern, test.answer).PreventStrayRequests()

			client.WithIP("198.51.100.7").Post("/verify", test.form).AssertOK().AssertSee(test.want)

			cloudflare.AssertSentCount(test.sent)
			if test.sent > 0 {
				cloudflare.AssertSent(func(req *httpclienttest.Request) bool {
					return req.Data()["remoteip"] == "198.51.100.7" && req.Data()["response"] == token
				})
			}
		})
	}
}
