package httptpl_test

import (
	"bytes"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"github.com/LeKovr/go-kit/config"

	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/httptpl"
	"github.com/apisite/apitpl/lookupfs"
)

// Pause A before it reads its functions, complete B, then resume A.
// This catches cross-request state even if the template's internal locks
// prevent a data race on the function map itself.
func TestRequestIsolation(t *testing.T) {
	for _, mode := range []string{"cached", "reparse"} {
		for _, stage := range []string{"page", "layout"} {
			t.Run(mode+"/"+stage, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					checkIsolation(t, mode == "reparse", stage)
				})
			})
		}
	}
}

func checkIsolation(t *testing.T, reload bool, stage string) {
	files := fstest.MapFS{
		"inc/identity.tmpl":   {Data: []byte(`{{param "id"}}{{request.URL.Path}}`)},
		"page/__id.tmpl":      {Data: []byte(`{{pause "page"}}{{template "identity" .}}`)},
		"layout/default.tmpl": {Data: []byte(`{{pause "layout"}}{{template "identity" .}}:{{content}}`)},
	}
	resume := make(chan struct{})
	cfg, err := config.Defaults(lookupfs.Config{Root: "."})
	require.NoError(t, err)
	proto := template.FuncMap{"pause": func(string) string { return "" }}
	setProtoFuncs(proto)
	fs := lookupfs.New(cfg).FileSystem(files)
	service, err := apitpl.New(2).LookupFS(fs).Funcs(proto).ParseAlways(reload).Parse()
	require.NoError(t, err)
	handler := httptpl.New(nil, service)
	handler.RequestHandler = func(req *http.Request, funcs template.FuncMap) httptpl.MetaData {
		setRequestFuncs(funcs, req)
		funcs["pause"] = func(at string) string {
			if req.PathValue("id") == "A" && at == stage {
				<-resume
			}
			return ""
		}
		return httptpl.NewMeta(http.StatusOK, "text/html")
	}
	router := http.NewServeMux()
	require.NoError(t, handler.Route("", router))
	render := func(path string) string {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Body.String()
	}
	first := make(chan string, 1)
	go func() { first <- render("/A") }()
	synctest.Wait()
	second := render("/B")
	close(resume)
	require.Equal(t, "A/A:A/A", <-first)
	require.Equal(t, "B/B:B/B", second)
}

func TestRenderFailureLog(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	files := fstest.MapFS{
		"page/page.tmpl":      {Data: []byte("page")},
		"layout/default.tmpl": {Data: []byte(`{{template "missing" .}}`)},
	}
	cfg, err := config.Defaults(lookupfs.Config{Root: "."})
	require.NoError(t, err)
	cfg.Includes = ""
	service, err := apitpl.New(1).LookupFS(lookupfs.New(cfg).FileSystem(files)).Parse()
	require.NoError(t, err)
	handler := httptpl.New(log, service)
	handler.RequestHandler = func(*http.Request, template.FuncMap) httptpl.MetaData { return httptpl.NewMeta(200, "text/html") }
	w := httptest.NewRecorder()
	handler.HTML(w, httptest.NewRequest("GET", "/page", nil), "page", 200)
	require.Equal(t, 500, w.Code)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(logs.Bytes(), &fields))
	require.Equal(t, "ERROR", fields["level"])
	require.Equal(t, "httptpl", fields["otel.scope.name"])
	require.Contains(t, fields["error"], "missing")
	require.Equal(t, "page", fields["page"])
}
