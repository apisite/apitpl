// Package httptpl serves apitpl pages on a standard HTTP mux.
package httptpl

import (
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/LeKovr/go-kit/slogger"
	"github.com/apisite/apitpl"
)

// MetaData holds HTTP response settings for a single page.
type MetaData interface {
	apitpl.MetaData
	ContentType() string
	Location() string
	Status() int
	SetStatus(int) string
}

// Template binds a page engine to request-specific functions and metadata.
type Template struct {
	RequestHandler func(*http.Request, template.FuncMap) MetaData
	// ValidateRoute optionally checks each public page before registration.
	// The path includes the prefix, decoded literal segments and any {wildcards}.
	ValidateRoute func(name, path string) error
	fs            *apitpl.TemplateService
	log           *slog.Logger
}

// New selects slog.Default when log is nil.
func New(log *slog.Logger, fs *apitpl.TemplateService) *Template {
	return &Template{fs: fs, log: slogger.WithScope(log, "httptpl")}
}

// Route registers public pages. An index page matches only its directory.
func (t *Template) Route(prefix string, mux *http.ServeMux) (err error) {
	names := t.fs.PageNames(true)
	prefix = strings.TrimSuffix(prefix, "/") + "/"
	patternFor := func(name string) string { return prefix + strings.TrimPrefix(name, "/") }
	if t.ValidateRoute != nil {
		for _, name := range names {
			if err := t.ValidateRoute(name, decodedPath(patternFor(name))); err != nil {
				return err
			}
		}
	}

	// ServeMux panics for conflicting or invalid patterns derived from filenames.
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("register template route: %v", e)
		}
	}()
	for _, name := range names {
		pattern := patternFor(name)
		if strings.HasSuffix(pattern, "/") {
			pattern += "{$}"
		}
		mux.HandleFunc("GET "+pattern, func(w http.ResponseWriter, r *http.Request) {
			t.HTML(w, r, name, http.StatusOK)
		})
	}
	return nil
}

// ServeMux unescapes each segment separately, retaining malformed escapes.
func decodedPath(pattern string) string {
	if !strings.Contains(pattern, "%") {
		return pattern
	}
	segments := strings.Split(pattern, "/")
	for i, segment := range segments {
		if decoded, err := url.PathUnescape(segment); err == nil {
			segments[i] = decoded
		}
	}
	return strings.Join(segments, "/")
}

// HTML serves a page, including hidden pages such as the not-found template.
func (t *Template) HTML(w http.ResponseWriter, r *http.Request, name string, status int) {
	funcs := make(template.FuncMap)
	page := t.RequestHandler(r, funcs)
	page.SetStatus(status)
	out := &response{w: w, page: page}
	err := t.fs.Execute(out, name, funcs, page)
	if err == nil {
		return
	}
	if out.sent {
		t.log.ErrorContext(r.Context(), "Write page", "page", name, slogger.ErrAttr(err))
		return
	}
	if code := page.Status(); code >= 200 && code <= 599 {
		if errors.Is(err, apitpl.ErrRedirect) {
			http.Redirect(w, r, page.Location(), code)
			return
		}
		// An abort without a completed layout has no rendered error page.
		var raised *apitpl.RaisedError
		if errors.As(err, &raised) {
			http.Error(w, raised.Message, code)
			return
		}
	}
	t.log.ErrorContext(r.Context(), "Render page", "page", name, slogger.ErrAttr(err))
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// Execute calls Write once, after the layout has finished setting metadata.
type response struct {
	w    http.ResponseWriter
	page MetaData
	sent bool
}

func (out *response) Write(body []byte) (int, error) {
	var raised *apitpl.RaisedError
	if err := out.page.Error(); err != nil && !errors.As(err, &raised) {
		return 0, err
	}
	status := out.page.Status()
	if status < 200 || status > 599 {
		return 0, fmt.Errorf("invalid page status %d", status)
	}
	out.w.Header().Set("Content-Type", out.page.ContentType())
	out.sent = true
	out.w.WriteHeader(status)
	if len(body) == 0 || status == http.StatusNoContent || status == http.StatusNotModified {
		return len(body), nil
	}
	return out.w.Write(body)
}
