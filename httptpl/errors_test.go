package httptpl

import (
	"bytes"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/lookupfs"
	"github.com/stretchr/testify/require"
)

func TestResponseErrors(t *testing.T) {
	files := fstest.MapFS{
		"layout/default.tmpl": {Data: []byte(`{{if .Error}}{{.ErrorMessage}}{{else}}{{content}}{{end}}`)},
		"layout/broken.tmpl":  {Data: []byte(`partial {{index "x" 4}}`)},
		"page/.404.tmpl":      {Data: []byte(`partial {{.Raise 404 true "missing <page>"}}`)},
		"page/forbidden.tmpl": {Data: []byte(`{{.SetStatus 403}}{{index "x" 4}}`)},
		"page/continue.tmpl":  {Data: []byte(`{{.Raise 409 false "taken"}}{{.ErrorMessage}}`)},
		"page/redirect.tmpl":  {Data: []byte(`{{.SetLayout "broken"}}{{.RedirectFound "/target"}}`)},
		"page/layout.tmpl":    {Data: []byte(`{{.SetLayout "broken"}}{{.Raise 403 true "denied"}}`)},
		"page/blank.tmpl":     {Data: []byte(`{{.Raise 409 true ""}}`)},
		"page/abort.tmpl":     {Data: []byte(`{{.SetLayout ""}}partial {{.Raise 422 true "invalid"}}`)},
		"page/invalid.tmpl":   {Data: []byte(`{{.SetStatus 1234}}body`)},
		"page/nobody.tmpl":    {Data: []byte(`{{.SetStatus 204}}body`)},
		"page/badplain.tmpl":  {Data: []byte(`{{.SetLayout ""}}partial {{index "x" 4}}`)},
		"page/empty.tmpl":     {Data: []byte(`{{.SetLayout ""}}{{.SetStatus 202}}`)},
		"page/plain.tmpl":     {Data: []byte(`{{.SetLayout ""}}{{.SetContentType "text/plain"}}hello`)},
	}
	var logs bytes.Buffer
	h := testHandler(t, files, &logs)
	for _, reload := range []bool{false, true} {
		h.fs.ParseAlways(reload)
		for _, tc := range []struct {
			name          string
			initial, want int
			body          string
		}{
			{".404", 404, 404, "missing &lt;page&gt;"},
			{"forbidden", 200, 500, "Internal Server Error\n"},
			{"continue", 200, 409, "taken"},
			{"redirect", 200, 302, ""},
			{"layout", 200, 500, "Internal Server Error\n"},
			{"blank", 200, 409, ""},
			{"abort", 200, 422, "invalid\n"},
			{"invalid", 200, 500, "Internal Server Error\n"},
			{"nobody", 200, 204, ""},
			{"badplain", 200, 500, "Internal Server Error\n"},
			{"empty", 200, 202, ""},
			{"plain", 200, 200, "hello"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				logs.Reset()
				w := httptest.NewRecorder()
				h.HTML(w, httptest.NewRequest("GET", "/", nil), tc.name, tc.initial)
				require.Equal(t, tc.want, w.Code)
				if tc.want == 302 {
					require.Equal(t, "/target", w.Header().Get("Location"))
				} else {
					require.Equal(t, tc.body, w.Body.String())
				}
				if tc.name == "plain" {
					require.Equal(t, "text/plain", w.Header().Get("Content-Type"))
				}
				if tc.name == "invalid" {
					require.Contains(t, logs.String(), "invalid page status")
				} else if tc.want == 500 {
					require.Contains(t, logs.String(), "index out of range")
				} else {
					require.Empty(t, logs.String())
				}
			})
		}
	}
}

type brokenResponse struct {
	*httptest.ResponseRecorder
	statuses []int
}

func (w *brokenResponse) WriteHeader(code int) {
	w.statuses = append(w.statuses, code)
	w.ResponseRecorder.WriteHeader(code)
}

func (w *brokenResponse) Write([]byte) (int, error) {
	return 0, errors.New("connection closed")
}

func TestWriteErrorAfterHeaders(t *testing.T) {
	files := fstest.MapFS{
		"layout/default.tmpl": {Data: []byte(`{{content}}`)},
		"page/page.tmpl":      {Data: []byte(`{{.SetStatus 201}}body`)},
	}
	var logs bytes.Buffer
	h := testHandler(t, files, &logs)
	w := &brokenResponse{ResponseRecorder: httptest.NewRecorder()}
	h.HTML(w, httptest.NewRequest("GET", "/", nil), "page", 200)
	require.Equal(t, []int{201}, w.statuses)
	require.Contains(t, logs.String(), "connection closed")
}

func testHandler(t *testing.T, files fstest.MapFS, logs *bytes.Buffer) *Template {
	t.Helper()
	cfg := lookupfs.Config{Pages: "page", Layouts: "layout", Ext: ".tmpl", DefLayout: "default"}
	svc, err := apitpl.New(1).LookupFS(lookupfs.New(cfg).FileSystem(files)).Parse()
	require.NoError(t, err)
	h := New(slog.New(slog.NewJSONHandler(logs, nil)), svc)
	h.RequestHandler = func(*http.Request, template.FuncMap) MetaData { return NewMeta(200, "text/html") }
	return h
}
