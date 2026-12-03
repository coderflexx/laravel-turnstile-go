package turnstile_test

import (
	"html/template"
	"strings"
	"testing"

	turnstile "github.com/coderflexx/laravel-turnstile-go"
)

const script = `<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>`

func TestTheWidgetRendersItsMarkup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		widget turnstile.Widget
		want   string
	}{
		{
			name:   "the defaults",
			widget: turnstile.Widget{SiteKey: siteKey},
			want:   `<div class="cf-turnstile" data-sitekey="1x00000000000000000000AA" data-theme="auto" data-language="en-US" data-size="normal"></div>` + script,
		},
		{
			name: "every option",
			widget: turnstile.Widget{
				SiteKey:       "key",
				Theme:         "dark",
				Language:      "fr",
				Size:          "compact",
				Callback:      "onSuccess",
				ErrorCallback: "onError",
				Class:         " mt-4 ",
				NoScript:      true,
			},
			want: `<div class="cf-turnstile mt-4" data-sitekey="key" data-callback="onSuccess" data-error-callback="onError" data-theme="dark" data-language="fr" data-size="compact"></div>`,
		},
		{
			name: "attributes add to and replace the defaults",
			widget: turnstile.Widget{
				SiteKey:  "key",
				Class:    "mt-4",
				NoScript: true,
				Attrs: map[string]string{
					"class":       "mx-auto",
					"Data-Theme":  "light",
					"data-action": "login",
					"hidden":      "",
				},
			},
			want: `<div class="cf-turnstile mt-4 mx-auto" data-sitekey="key" data-language="en-US" data-size="normal" Data-Theme="light" data-action="login" hidden=""></div>`,
		},
		{
			name: "values and names are escaped",
			widget: turnstile.Widget{
				SiteKey:  `"><script>alert(1)</script>`,
				NoScript: true,
				Attrs:    map[string]string{"onclick x\"/>": "a&b'"},
			},
			want: `<div class="cf-turnstile" data-sitekey="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;" data-theme="auto" data-language="en-US" data-size="normal" onclickx="a&amp;b&#39;"></div>`,
		},
		{
			name: "a name with stray characters still replaces the default",
			widget: turnstile.Widget{
				SiteKey:  "key",
				NoScript: true,
				Attrs:    map[string]string{"data-theme ": "dark", " CLASS": "mx-auto"},
			},
			want: `<div class="cf-turnstile mx-auto" data-sitekey="key" data-language="en-US" data-size="normal" data-theme="dark"></div>`,
		},
		{
			name: "names that match without regard to case render once",
			widget: turnstile.Widget{
				SiteKey:  "key",
				NoScript: true,
				Attrs:    map[string]string{"DATA-ACTION": "a", "data-action": "b"},
			},
			want: `<div class="cf-turnstile" data-sitekey="key" data-theme="auto" data-language="en-US" data-size="normal" data-action="b"></div>`,
		},
		{
			name: "an attribute name with nothing left is dropped",
			widget: turnstile.Widget{
				SiteKey:  "key",
				NoScript: true,
				Attrs:    map[string]string{`"<>`: "x"},
			},
			want: `<div class="cf-turnstile" data-sitekey="key" data-theme="auto" data-language="en-US" data-size="normal"></div>`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := test.widget.String(); got != test.want {
				t.Errorf("got\n%s\nwant\n%s", got, test.want)
			}
			if got := test.widget.HTML(); got != template.HTML(test.want) {
				t.Errorf("HTML() differs from String(): %s", got)
			}
		})
	}
}

func TestTheWidgetTakesTheConfiguredSiteKey(t *testing.T) {
	t.Parallel()

	client := newApp(t)

	html := turnstile.From(client.Context()).Widget().String()
	if !strings.Contains(html, `data-sitekey="`+siteKey+`"`) {
		t.Errorf("got %s", html)
	}
}

func TestViewsRenderTheWidget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		view string
		want []string
		miss []string
	}{
		{
			view: "widget",
			want: []string{`<form><div class="cf-turnstile" data-sitekey="` + siteKey + `" data-theme="auto" data-language="en-US" data-size="normal"></div>` + script + `</form>`},
		},
		{
			view: "options",
			want: []string{`<div class="cf-turnstile mt-4" data-sitekey="` + siteKey + `" data-callback="onSuccess" data-error-callback="onError" data-theme="dark" data-language="fr" data-size="compact" data-action="contact"></div>`},
			miss: []string{"<script"},
		},
		{
			view: "site-key",
			want: []string{`<div data-sitekey="` + siteKey + `"></div>`},
		},
	}

	for _, test := range tests {
		t.Run(test.view, func(t *testing.T) {
			t.Parallel()

			res := newApp(t).Get("/view/" + test.view).AssertOK()
			for _, want := range test.want {
				res.AssertSeeHTML(want)
			}
			for _, miss := range test.miss {
				res.AssertDontSeeHTML(miss)
			}
		})
	}
}

func TestBadWidgetOptionsFailTheRender(t *testing.T) {
	t.Parallel()

	for _, view := range []string{"odd", "script"} {
		t.Run(view, func(t *testing.T) {
			t.Parallel()

			newApp(t).Get("/view/" + view).AssertInternalServerError()
		})
	}
}
