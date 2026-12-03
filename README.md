# Laravel Turnstile for Laravel Go

Laravel Turnstile adds [Cloudflare Turnstile](https://developers.cloudflare.com/turnstile/) to a [Laravel Go](https://laravel.com/go) application. It renders the widget in your forms and checks the token it produces with Cloudflare, either through a validation rule or by calling the client yourself.

It is the Go counterpart of the [`coderflex/laravel-turnstile`](https://github.com/coderflexx/laravel-turnstile) PHP package and the [Laravel Rust port](https://github.com/coderflexx/laravel-turnstile-rs).

## Installation

Add the module to your application:

```bash
go get github.com/coderflexx/laravel-turnstile-go
```

Then list the package in `bootstrap/app.go`, so it can read its settings and add its view functions:

```go
import (
	turnstile "github.com/coderflexx/laravel-turnstile-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{turnstile.New()},
		// ...
	}
}
```

## Configuration

Create a widget in the Turnstile section of your [Cloudflare dashboard](https://developers.cloudflare.com/turnstile/get-started/#get-a-sitekey-and-secret-key), then put its keys in your `.env` file:

```dotenv
TURNSTILE_SITE_KEY=1x00000000000000000000AA
TURNSTILE_SECRET_KEY=1x0000000000000000000000000000000AA
```

The site key is public and ends up in your pages. The secret key must stay on the server.

The keys above are Cloudflare's [testing keys](https://developers.cloudflare.com/turnstile/troubleshooting/testing/), which always pass. Cloudflare also publishes keys that always fail (`2x00000000000000000000AB` and `2x0000000000000000000000000000000AA`), which help you check how your forms handle a rejected challenge.

The package reads three variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `TURNSTILE_SITE_KEY` | none | The site key the widget carries |
| `TURNSTILE_SECRET_KEY` | none | The secret key sent to Cloudflare |
| `TURNSTILE_ERROR_MESSAGE` | `The CAPTCHA thinks you are a robot! Please refresh and try again.` | The validation message for a rejected token |

To set a value in code instead, pass a function to `turnstile.New`. It runs after the package reads the environment, so every other setting keeps its value from `.env`:

```go
turnstile.New(func(cfg *turnstile.Config) {
	cfg.ErrorMessage = "Please complete the challenge and try again."
})
```

`cfg.SiteverifyURL` points the package at a server other than Cloudflare's, for example one your tests start. The application refuses to start unless it is an absolute `https` URL, or an `http` URL on the local machine, so the secret key never crosses a network in plain text.

Give each application its own value from `turnstile.New`, because the package stores the application's settings in it.

## Usage

### The widget

The package adds a `turnstileWidget` function to your views. Call it inside your form:

```html
<form method="POST" action="{{route "contact.store"}}">
    {{csrfField}}

    <input type="text" name="name" value="{{old "name"}}">

    {{turnstileWidget "theme" "dark" "language" "en-US" "callback" "onSuccess"}}
    {{with error "cf-turnstile-response"}}<p class="error">{{.}}</p>{{end}}

    <button>Send</button>
</form>
```

Options come in name and value pairs, and every one is optional. `theme`, `language` and `size` default to `auto`, `en-US` and `normal`, and `callback` and `errorCallback` (or `error-callback`) name JavaScript functions. Cloudflare's [configuration reference](https://developers.cloudflare.com/turnstile/get-started/client-side-rendering/#configurations) explains each option. Pass `"class" "mt-4"` to add classes, `"script" false` to leave out the `<script>` tag when the page already loads it, and any other name, such as `"data-action" "contact"`, to add that attribute.

The widget puts its token in a hidden `cf-turnstile-response` field, so the form submits it with everything else.

For pages that write the markup themselves, `turnstileSiteKey` returns the site key.

Outside views, for example to pass the markup to an Inertia page, build it in Go with `Widget`. Empty fields keep Cloudflare's defaults:

```go
widget := turnstile.From(r).Widget()
widget.Theme = "dark"
widget.Attrs = map[string]string{"data-action": "contact"}

markup := widget.HTML() // a template.HTML, with every value escaped
```

### The validation rule

`turnstile.Rule` sends the field's token to Cloudflare and fails the field when Cloudflare rejects it. Add it to the `cf-turnstile-response` field of your form. To pass the visitor's IP address along, as Cloudflare recommends, give the form a `Rules` method that takes the request and build the rule with `turnstile.RuleFor(r)`:

```go
import (
	turnstile "github.com/coderflexx/laravel-turnstile-go"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type Contact struct {
	Name      string `json:"name"`
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *Contact) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(250)),
		rule.Field(&f.Turnstile, turnstile.RuleFor(r)),
	), nil
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Contact]()
	if err != nil {
		return web.Fail(err)
	}

	// The visitor passed the challenge...
	return web.RedirectRoute("contact.show")
}
```

A form whose `Rules` method takes no request can use `turnstile.Rule{}`, which works the same way without the IP address.

The rule also runs when the field is missing, so a form posted without the widget fails as well. A missing, blank or oversized token (Cloudflare's tokens are at most 2048 characters) fails without a request to Cloudflare, so bots posting empty forms don't make your application call out. To replace the message for one field, wrap the rule:

```go
rule.Field(&f.Turnstile, rule.Message(turnstile.RuleFor(r), "Please complete the challenge."))
```

When the secret key is missing or Cloudflare can't be reached, the rule stops validation with an error, which your error handler reports as a `500`, rather than blaming the visitor.

### Checking a token yourself

`ValidateRequest` reads `cf-turnstile-response` from the request and asks Cloudflare about it, passing the visitor's IP address along:

```go
func Store(r *web.Request) *web.Response {
	res, err := turnstile.From(r).ValidateRequest(r)
	if err != nil {
		return web.Fail(err)
	}

	if !res.Success {
		// Inspect res.ErrorCodes, such as "invalid-input-response"...
	}

	return web.RedirectRoute("contact.show")
}
```

When you already have the token, call `Validate(ctx, token)`, or `ValidateFrom(ctx, token, ip)` to send an IP address too. `turnstile.From` takes any context that carries the application: a handler passes its request, and a job or command passes the `ctx` it received.

The answer is a `turnstile.Response` with Cloudflare's fields: `Success`, `ErrorCodes`, `ChallengeTS`, `Hostname`, `Action`, `CData` and `Metadata`. Each request to Cloudflare may take up to 10 seconds (`turnstile.Timeout`). A token that Cloudflare rejects is not an error: `Success` is `false`. An error means the check couldn't run, because the secret key is missing (`turnstile.ErrMissingSecretKey`), Cloudflare couldn't be reached (`*httpclient.ConnectionError`), it answered with a status outside 2xx (`*httpclient.StatusError`), or its answer wasn't JSON. When Cloudflare answers with an empty body, you get a failed response with a `Message` instead.

Outside an application, `turnstile.New` also builds a standalone client. Its settings start empty, so set the secret key yourself:

```go
client := turnstile.New(func(cfg *turnstile.Config) { cfg.SecretKey = secret })
res, err := client.Validate(ctx, token)
```

## Testing your application

Requests go through Laravel's HTTP client, so `httpclienttest` fakes them in your tests:

```go
func TestTheContactFormRejectsRobots(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("challenges.cloudflare.com/turnstile/*", httpclienttest.JSON(map[string]any{
		"success":     false,
		"error-codes": []string{"invalid-input-response"},
	}))

	client.Post("/contact", url.Values{"name": {"Taylor"}, "cf-turnstile-response": {"invalid"}}).
		AssertInvalid("cf-turnstile-response")
}
```

## Differences from the PHP package

- The Blade `<x-turnstile-widget>` component is the `turnstileWidget` view function, because Laravel Go views are `html/template` files and have no components. The `Widget` type renders the same markup from Go.
- There is no config file to publish. Settings come from environment variables and the functions you pass to `turnstile.New`, and you can write your own markup with `turnstileSiteKey`.
- The `LaravelTurnstile` facade is the `Turnstile` client that `turnstile.From` returns. PHP's `validate()` reads the current request implicitly, while `ValidateRequest` takes it as an argument.
- The response is a typed `Response` instead of an array, and failures are Go errors instead of two exception classes.
- The validation message isn't translated, because Laravel Go doesn't ship a translator. Set `TURNSTILE_ERROR_MESSAGE` to the text in your language.
- The rule runs on a missing token. The PHP rule skips an empty field unless you also add `required`. Failing the form is the safer default for a CAPTCHA.
- Missing, blank and oversized tokens are rejected locally instead of being sent to Cloudflare, and `RuleFor` and `ValidateRequest` send the visitor's IP address. The PHP package sends every token and no IP.
- Callbacks are left out of the markup when they are empty, instead of rendering empty `data-callback` attributes, and the script tag uses `async defer` as Cloudflare recommends.

## Example application

`examples/contact-form` is a small Laravel Go application that uses the module through a `replace` directive. It renders the widget in a form and validates submissions with `turnstile.RuleFor`. Its tests call Cloudflare's real siteverify endpoint with the testing secrets, one that always passes and one that always fails, so they need network access but no Cloudflare account:

```bash
cd examples/contact-form && go test ./...
```

To try it in a browser, create its `.env` file with a fresh key, start the server, then open http://127.0.0.1:8000:

```bash
cd examples/contact-form && go run . key:generate
```

```bash
go run .
```

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). Please see the [License File](LICENSE.md) for more information.
