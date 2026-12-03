package turnstile

import (
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ScriptURL is the script that turns cf-turnstile elements into widgets.
const ScriptURL = "https://challenges.cloudflare.com/turnstile/v0/api.js"

// Widget is the Turnstile widget markup: a div.cf-turnstile and the script
// that renders it. Its fields mirror Cloudflare's widget configurations, and
// empty fields keep Cloudflare's defaults:
//
//	html := turnstile.Widget{
//		SiteKey:  "1x00000000000000000000AA",
//		Theme:    "dark",
//		Language: "fr",
//		Attrs:    map[string]string{"data-action": "contact"},
//	}.HTML()
//
// In views, the package registers the same markup as the turnstileWidget
// function.
type Widget struct {
	// SiteKey is the public site key.
	SiteKey string
	// Theme is auto, light or dark. It defaults to auto.
	Theme string
	// Language is a language tag such as en-US, fr or auto. It defaults to
	// en-US.
	Language string
	// Size is normal, flexible or compact. It defaults to normal.
	Size string
	// Callback names a JavaScript function to call with the token once the
	// challenge is solved.
	Callback string
	// ErrorCallback names a JavaScript function to call when the challenge
	// fails.
	ErrorCallback string
	// Class adds classes after cf-turnstile.
	Class string
	// Attrs adds attributes to the div, such as data-action, or replaces one
	// of the widget's own, such as data-theme. Names are compared without
	// regard to case, and a class attribute adds classes. An empty value
	// renders an attribute without a value, such as hidden="".
	Attrs map[string]string
	// NoScript leaves out the script tag, for a page that loads the script
	// itself or renders more than one widget.
	NoScript bool
}

// HTML returns the widget's markup, with every value escaped.
func (w Widget) HTML() template.HTML {
	return template.HTML(w.String())
}

// String returns the widget's markup, with every value escaped.
func (w Widget) String() string {
	classes := []string{"cf-turnstile"}
	if class := strings.TrimSpace(w.Class); class != "" {
		classes = append(classes, class)
	}

	// Clean each name first, so a name with stray characters still replaces
	// the default it matches. When two names match without regard to case,
	// the last in sorted order wins.
	var attrs [][2]string
	custom := make(map[string]int, len(w.Attrs))
	for _, raw := range slices.Sorted(maps.Keys(w.Attrs)) {
		name, value := cleanName(raw), w.Attrs[raw]
		key := strings.ToLower(name)
		switch {
		case name == "":
			continue
		case key == "class":
			if class := strings.TrimSpace(value); class != "" {
				classes = append(classes, class)
			}
			continue
		}
		if i, seen := custom[key]; seen {
			attrs[i] = [2]string{name, value}
			continue
		}
		custom[key] = len(attrs)
		attrs = append(attrs, [2]string{name, value})
	}

	var html strings.Builder
	html.WriteString(`<div class="`)
	html.WriteString(template.HTMLEscapeString(strings.Join(classes, " ")))
	html.WriteByte('"')

	defaults := [][2]string{
		{"data-sitekey", w.SiteKey},
		{"data-callback", w.Callback},
		{"data-error-callback", w.ErrorCallback},
		{"data-theme", or(w.Theme, "auto")},
		{"data-language", or(w.Language, "en-US")},
		{"data-size", or(w.Size, "normal")},
	}
	for _, attr := range defaults {
		_, replaced := custom[attr[0]]
		if replaced || (attr[1] == "" && attr[0] != "data-sitekey") {
			continue
		}
		writeAttr(&html, attr[0], attr[1])
	}

	for _, attr := range attrs {
		writeAttr(&html, attr[0], attr[1])
	}

	html.WriteString("></div>")

	if !w.NoScript {
		html.WriteString(`<script src="` + ScriptURL + `" async defer></script>`)
	}

	return html.String()
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// cleanName drops the characters that could end an attribute name. Names
// come from code, but keep them from breaking out of the tag anyway.
func cleanName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`"'<>/=`, r) {
			return -1
		}
		return r
	}, name)
}

func writeAttr(html *strings.Builder, name, value string) {
	html.WriteByte(' ')
	html.WriteString(name)
	html.WriteString(`="`)
	html.WriteString(template.HTMLEscapeString(value))
	html.WriteByte('"')
}

// widgetFunc is the turnstileWidget view function. It takes pairs of option
// names and values:
//
//	{{turnstileWidget "theme" "dark" "data-action" "contact" "script" false}}
//
// theme, language, size, callback, errorCallback (or error-callback) and
// class set the widget's
// options, script false leaves out the script tag, and any other name adds
// an attribute.
func (t *Turnstile) widgetFunc(args ...any) (template.HTML, error) {
	if len(args)%2 != 0 {
		return "", fmt.Errorf("turnstileWidget: options come in name and value pairs, got %d arguments", len(args))
	}

	w := t.Widget()
	for i := 0; i < len(args); i += 2 {
		name, ok := args[i].(string)
		if !ok {
			return "", fmt.Errorf("turnstileWidget: option name %v is not a string", args[i])
		}
		value := fmt.Sprint(args[i+1])

		switch name {
		case "theme":
			w.Theme = value
		case "language":
			w.Language = value
		case "size":
			w.Size = value
		case "callback":
			w.Callback = value
		case "errorCallback", "error-callback":
			w.ErrorCallback = value
		case "class":
			w.Class = strings.TrimSpace(w.Class + " " + value)
		case "script":
			script, err := strconv.ParseBool(value)
			if err != nil {
				return "", fmt.Errorf("turnstileWidget: script must be true or false, got %q", value)
			}
			w.NoScript = !script
		default:
			if w.Attrs == nil {
				w.Attrs = map[string]string{}
			}
			w.Attrs[name] = value
		}
	}

	return w.HTML(), nil
}
