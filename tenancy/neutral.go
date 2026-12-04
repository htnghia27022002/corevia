package tenancy

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"app/resources"
	"app/services"
)

// NotFoundPage is the neutral 404 of a host that serves no open tenant: unknown, pending or purged
// (F-002 BR-4, BR-6).
func NotFoundPage(r *web.Request) *web.Response {
	return neutralPage(r, http.StatusNotFound, "neutral.not_found")
}

// UnavailablePage is the neutral 503 of a tenant that cannot be served now: closed, or its
// database or the registry cannot answer (BR-4, BR-13).
func UnavailablePage(r *web.Request) *web.Response {
	return neutralPage(r, http.StatusServiceUnavailable, "neutral.unavailable")
}

// neutralPage is built by Core before the web group runs, never from an error, so it is the same
// for every tenant and host, carries no session, script or link, and no debug page can replace it.
func neutralPage(r *web.Request, status int, key string) *web.Response {
	page := neutral{Locale: neutralLocale(r)}
	page.Title, page.Message = translate(page.Locale, key+".title"), translate(page.Locale, key+".message")

	var res *web.Response
	if r.ExpectsJSON() {
		res = web.JSON(map[string]string{"message": page.Message})
	} else if html, err := view.Render(r, "neutral", page); err == nil {
		res = web.HTML(string(html))
	} else {
		r.Report(fmt.Errorf("rendering the neutral page: %w", err))
		res = web.Text(page.Message)
	}

	return res.WithStatus(status).WithHeader("X-Robots-Tag", "noindex").WithHeader("Cache-Control", "no-store")
}

type neutral struct {
	Locale  string
	Title   string
	Message string
}

var neutralLocales = []string{"en", "vi"}

// neutralLocale is the browser's most preferred of en and vi, or the platform's language (Q-11).
func neutralLocale(r *web.Request) string {
	best, bestQ := "", 0.0
	for part := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		language, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		q := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if parsed, err := strconv.ParseFloat(value, 64); err == nil {
				q = parsed
			}
		}
		if slices.Contains(neutralLocales, language) && q > bestQ {
			best, bestQ = language, q
		}
	}
	if best != "" {
		return best
	}

	return services.From(r).Platform.Locale
}

func translate(locale, key string) string {
	if text, ok := translations()[locale][key]; ok {
		return text
	}

	return translations()["en"][key]
}

var translations = sync.OnceValue(func() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, locale := range neutralLocales {
		data, err := fs.ReadFile(resources.Lang, locale+".json")
		if err != nil {
			panic(fmt.Sprintf("tenancy: reading the %s translations: %v", locale, err))
		}
		texts := map[string]string{}
		if err := json.Unmarshal(data, &texts); err != nil {
			panic(fmt.Sprintf("tenancy: parsing the %s translations: %v", locale, err))
		}
		all[locale] = texts
	}

	return all
})
