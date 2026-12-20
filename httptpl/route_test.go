package httptpl

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/lookupfs"
)

func TestValidateRoute(t *testing.T) {
	cfg := lookupfs.Config{Pages: "page", Layouts: "layout", DefLayout: "default", Ext: ".tmpl", Index: "index", HidePrefix: "."}
	files := fstest.MapFS{
		"layout/default.tmpl":      {},
		"page/.hidden.tmpl":        {},
		"page/admin/.secret.tmpl":  {},
		"page/index.tmpl":          {},
		"page/admin/index.tmpl":    {},
		"page/%72pc/__method.tmpl": {},
		"page/api%2Fv1/%zz.tmpl":   {},
	}
	s, err := apitpl.New(1).LookupFS(lookupfs.New(cfg).FileSystem(files)).Parse()
	require.NoError(t, err)
	h := New(nil, s)
	mux := http.NewServeMux()
	reserved := errors.New("reserved route")
	h.ValidateRoute = func(name, path string) error {
		if path == "/blog/api/v1/%zz" {
			return reserved
		}
		return nil
	}
	require.ErrorIs(t, h.Route("/blog", mux), reserved)
	_, pattern := mux.Handler(httptest.NewRequest("GET", "/blog/", nil))
	require.Empty(t, pattern, "a rejected route must leave the mux untouched")

	got := map[string]string{}
	h.ValidateRoute = func(name, path string) error {
		got[name] = path
		return nil
	}
	require.NoError(t, h.Route("/bl%6Fg/", mux))
	require.Equal(t, map[string]string{
		"/":              "/blog/",
		"admin/":         "/blog/admin/",
		"%72pc/{method}": "/blog/rpc/{method}",
		"api%2Fv1/%zz":   "/blog/api/v1/%zz",
	}, got)
	for path, want := range map[string]string{
		"/blog/":               "GET /bl%6Fg/{$}",
		"/blog/admin/":         "GET /bl%6Fg/admin/{$}",
		"/blog/admin/other":    "",
		"/blog/rpc/echo":       "GET /bl%6Fg/%72pc/{method}",
		"/blog/api%2Fv1/%25zz": "GET /bl%6Fg/api%2Fv1/%zz",
		"/blog/.hidden":        "",
	} {
		_, pattern := mux.Handler(httptest.NewRequest("GET", path, nil))
		require.Equal(t, want, pattern, path)
	}
}
