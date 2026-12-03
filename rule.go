package turnstile

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Rule is a validation rule that asks Cloudflare whether the field holds a
// valid Turnstile token. Put it on the cf-turnstile-response field of your
// form:
//
//	type Contact struct {
//		Name      string `json:"name"`
//		Turnstile string `json:"cf-turnstile-response"`
//	}
//
//	func (f *Contact) Rules() validation.Rules {
//		return validation.For(f,
//			rule.Field(&f.Name, rule.Required, rule.Max(250)),
//			rule.Field(&f.Turnstile, turnstile.Rule{}),
//		)
//	}
//
// A rejected token fails the field with TURNSTILE_ERROR_MESSAGE. To replace
// the message for one field, wrap the rule with rule.Message.
//
// The rule also runs when the field is missing or blank, so a form submitted
// without the widget fails too. A missing secret key or an unreachable
// Cloudflare stops validation and reaches your error handler, rather than
// showing up as a field error.
//
// To pass the visitor's IP address to Cloudflare, build the rule with
// [RuleFor] in a Rules method that takes the request.
type Rule struct {
	// RemoteIP is the visitor's IP address, sent to Cloudflare with the
	// token when set.
	RemoteIP string
}

// RuleFor returns a [Rule] that sends r's IP address to Cloudflare. Use it in
// a Rules method that takes the request:
//
//	func (f *Contact) Rules(r *web.Request) (validation.Rules, error) {
//		return validation.For(f,
//			rule.Field(&f.Turnstile, turnstile.RuleFor(r)),
//		), nil
//	}
func RuleFor(r *web.Request) Rule {
	return Rule{RemoteIP: r.IP()}
}

// Validate implements validation.Rule.
func (rl Rule) Validate(ctx context.Context, field validation.Field) error {
	t := From(ctx)

	res, err := t.ValidateFrom(ctx, token(field), rl.RemoteIP)
	if err != nil {
		return err
	}

	if !res.Success {
		return field.Fail(t.cfg.ErrorMessage)
	}

	return nil
}

// Implicit makes the rule run on a missing or blank field.
func (Rule) Implicit() bool {
	return true
}

// token returns the field's value when it is text, and "" otherwise, so a
// list or an object posted in its place counts as no token.
func token(field validation.Field) string {
	switch value := field.Value.(type) {
	case string:
		return value
	case *string:
		if value != nil {
			return *value
		}
	}

	return ""
}
