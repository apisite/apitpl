package apitpl

import (
	"html/template"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl/lookupfs"
)

func testService(t *testing.T, files fstest.MapFS, proto template.FuncMap) *TemplateService {
	t.Helper()
	fs := lookupfs.New(lookupfs.Config{Pages: "pages", Layouts: "layouts", Ext: ".html", DefLayout: "default"}).FileSystem(files)
	s, err := New(2).LookupFS(fs).Funcs(proto).Parse()
	require.NoError(t, err)
	return s
}

func TestCachedFunctionsAreRequestLocal(t *testing.T) {
	files := fstest.MapFS{
		"pages/page.html":      {Data: []byte(`{{label}}`)},
		"layouts/default.html": {Data: []byte(`{{label}}[{{content}}]`)},
	}
	s := testService(t, files, template.FuncMap{"label": func() string { return "base" }})
	// Cached renders must not read the source files again.
	clear(files)
	funcs := template.FuncMap{"label": func() string { return "one" }}
	render := func(name string, f template.FuncMap, want string) {
		t.Helper()
		var b strings.Builder
		page := NewMeta()
		require.NoError(t, s.Execute(&b, name, f, page))
		if name == "missing" {
			require.Error(t, page.Error())
		} else {
			require.NoError(t, page.Error())
		}
		require.Equal(t, want, b.String())
	}
	render("page", funcs, "one[one]")
	require.NotContains(t, funcs, "content")
	render("missing", nil, "base[]")
	render("page", nil, "base[base]")
}

func TestCustomContent(t *testing.T) {
	files := fstest.MapFS{
		"pages/page.html":      {Data: []byte("page")},
		"layouts/default.html": {Data: []byte(`{{content}}`)},
	}
	s := testService(t, files, template.FuncMap{"content": func() string { return "default" }})
	for _, reload := range []bool{false, true} {
		s.ParseAlways(reload)
		for _, tc := range []struct {
			funcs template.FuncMap
			want  string
		}{
			{template.FuncMap{"content": func() string { return "custom" }}, "custom"},
			{template.FuncMap{"content": func() string { return "<b>&</b>" }}, "&lt;b&gt;&amp;&lt;/b&gt;"},
			{nil, "default"},
		} {
			var b strings.Builder
			require.NoError(t, s.Execute(&b, "page", tc.funcs, NewMeta()))
			require.Equal(t, tc.want, b.String())
		}
	}
}

func TestLayoutFallbackIsolation(t *testing.T) {
	files := fstest.MapFS{
		"pages/page.html":      {Data: []byte("page")},
		"layouts/default.html": {Data: []byte(`{{label}}:{{content}}`)},
	}
	s := testService(t, files, template.FuncMap{"label": func() string { return "base" }}).ParseAlways(true)
	// A failed reload uses the last successfully parsed layout.
	files["layouts/default.html"].Data = []byte("{{")
	for _, tc := range []struct {
		funcs template.FuncMap
		want  string
	}{
		{template.FuncMap{"label": func() string { return "one" }}, "one:page"},
		{nil, "base:page"},
	} {
		var b strings.Builder
		page := NewMeta()
		require.NoError(t, s.Execute(&b, "page", tc.funcs, page))
		require.Error(t, page.Error())
		require.Equal(t, tc.want, b.String())
	}
}

// A read-only function map can be reused even when content differs per page.
func TestParallelSharedFuncMap(t *testing.T) {
	files := fstest.MapFS{
		"pages/page.html":      {Data: []byte(`{{.Title}}`)},
		"layouts/default.html": {Data: []byte(`{{prefix}}:{{content}}`)},
	}
	s := testService(t, files, template.FuncMap{"prefix": func() string { return "" }})
	funcs := template.FuncMap{"prefix": func() string { return "page" }}
	for i := range 16 {
		name := strconv.Itoa(i)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := NewMeta()
			page.SetTitle(name)
			var b strings.Builder
			require.NoError(t, s.Execute(&b, "page", funcs, page))
			require.NoError(t, page.Error())
			require.Equal(t, "page:"+name, b.String())
		})
	}
}
