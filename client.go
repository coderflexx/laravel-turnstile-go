package turnstile

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/web"
)

// ResponseField is the form field the widget fills with its token.
const ResponseField = "cf-turnstile-response"

// MaxTokenLength is the longest token Cloudflare issues. Longer values are
// rejected without asking Cloudflare.
const MaxTokenLength = 2048

// Timeout is how long a siteverify request may take. Cloudflare usually
// answers in well under a second, so a slow answer fails the check rather
// than keeping the visitor waiting for the HTTP client's 30 second default.
const Timeout = 10 * time.Second

// UnknownErrorMessage is the message a [Response] carries when Cloudflare
// answers with an empty body.
const UnknownErrorMessage = "Unknown error occurred, please try again"

// ErrMissingSecretKey means the secret key isn't set, so no token can be
// verified. Set TURNSTILE_SECRET_KEY.
var ErrMissingSecretKey = errors.New("turnstile: the secret key is not set, set TURNSTILE_SECRET_KEY")

// Response is Cloudflare's answer to a siteverify request. Cloudflare's
// server-side validation guide explains each field.
type Response struct {
	// Success reports whether the token is valid.
	Success bool `json:"success"`
	// ErrorCodes holds Cloudflare's error codes, such as
	// invalid-input-response or timeout-or-duplicate.
	ErrorCodes []string `json:"error-codes"`
	// ChallengeTS is when the challenge was solved, as an ISO 8601 timestamp.
	ChallengeTS string `json:"challenge_ts,omitempty"`
	// Hostname is the hostname of the page the challenge was solved on.
	Hostname string `json:"hostname,omitempty"`
	// Action is the action name the widget was rendered with, if any.
	Action string `json:"action,omitempty"`
	// CData is the customer data the widget was rendered with, if any.
	CData string `json:"cdata,omitempty"`
	// Metadata holds extra data Cloudflare adds, such as whether the token
	// was ephemeral.
	Metadata map[string]any `json:"metadata,omitempty"`
	// Message is set by this package when Cloudflare's answer was empty.
	Message string `json:"message,omitempty"`
}

func rejected(code string) Response {
	return Response{ErrorCodes: []string{code}}
}

// Validate asks Cloudflare whether token is valid. A handler passes its
// request as ctx, and a job or command passes the ctx it received.
//
// A blank token, or one longer than [MaxTokenLength], fails with
// missing-input-response or invalid-input-response without a request to
// Cloudflare, so empty or oversized submissions cost nothing.
//
// A token that Cloudflare rejects isn't an error: check [Response.Success].
// The error is non-nil when the secret key isn't set
// ([ErrMissingSecretKey]), the request fails (*httpclient.ConnectionError),
// Cloudflare answers with a status outside 2xx (*httpclient.StatusError), or
// its answer isn't JSON.
func (t *Turnstile) Validate(ctx context.Context, token string) (Response, error) {
	return t.ValidateFrom(ctx, token, "")
}

// ValidateFrom works like [Turnstile.Validate] and passes the visitor's IP
// address along, as Cloudflare recommends. An address that doesn't parse, or
// an unspecified one such as 0.0.0.0, isn't sent.
func (t *Turnstile) ValidateFrom(ctx context.Context, token, remoteIP string) (Response, error) {
	if t.cfg.SecretKey == "" {
		return Response{}, ErrMissingSecretKey
	}

	token = strings.TrimSpace(token)
	switch {
	case token == "":
		return rejected("missing-input-response"), nil
	case len(token) > MaxTokenLength:
		return rejected("invalid-input-response"), nil
	}

	body := map[string]string{"secret": t.cfg.SecretKey, "response": token}
	if ip, err := netip.ParseAddr(remoteIP); err == nil && !ip.IsUnspecified() {
		body["remoteip"] = ip.Unmap().String()
	}

	res, err := httpclient.JSON(body).
		Timeout(Timeout).
		AcceptJSON().
		EnsureSuccessful().
		Post(ctx, t.cfg.SiteverifyURL)
	if err != nil {
		return Response{}, fmt.Errorf("turnstile: siteverify: %w", err)
	}

	return decode(res.Body)
}

func decode(body []byte) (Response, error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return Response{Message: UnknownErrorMessage}, nil
	}

	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return Response{}, fmt.Errorf("turnstile: siteverify answered with invalid JSON: %w", err)
	}

	switch value := raw.(type) {
	case nil:
		return Response{Message: UnknownErrorMessage}, nil
	case map[string]any:
		if len(value) == 0 {
			return Response{Message: UnknownErrorMessage}, nil
		}
	case []any:
		if len(value) == 0 {
			return Response{Message: UnknownErrorMessage}, nil
		}
	}

	var res Response
	if err := json.Unmarshal(body, &res); err != nil {
		return Response{}, fmt.Errorf("turnstile: siteverify answered with unexpected JSON: %w", err)
	}

	return res, nil
}

// ValidateRequest reads the cf-turnstile-response field from r's input and
// validates it, sending r's IP address along. It fails as
// [Turnstile.Validate] does, and when the input can't be read.
func (t *Turnstile) ValidateRequest(r *web.Request) (Response, error) {
	input, err := r.Bind[tokenInput]()
	if err != nil {
		return Response{}, err
	}

	return t.ValidateFrom(r, input.Token, r.IP())
}

type tokenInput struct {
	Token string `json:"cf-turnstile-response"`
}
