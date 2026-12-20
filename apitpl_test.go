package apitpl

import (
	"html/template"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl/lookupfs"
)

func TestExecuteWithoutIncludes(t *testing.T) {
	cfg := lookupfs.Config{
		Root: "testdata", Layouts: "layouts", Pages: "pages", Ext: ".html", DefLayout: "default",
	}
	s, err := New(1).LookupFS(lookupfs.New(cfg)).ParseAlways(true).Parse()
	require.NoError(t, err)

	t.Run("no layout", func(t *testing.T) {
		var out strings.Builder
		require.NoError(t, s.Execute(&out, "page", nil, &Meta{}))
		require.Equal(t, "page1 here", out.String())
	})

	t.Run("missing page", func(t *testing.T) {
		page := &Meta{}
		page.SetLayout("simple")
		var out strings.Builder
		require.NoError(t, s.Execute(&out, "page_unknown", nil, page))
		require.Equal(t, "<title>Error</title>\npage page_unknown does not exist\n", out.String())
	})

	t.Run("missing layout and broken fallback", func(t *testing.T) {
		page := &Meta{}
		page.SetLayout("unknown")
		var out strings.Builder
		// The default layout needs an include absent from this configuration.
		err := s.Execute(&out, "page", nil, page)
		require.ErrorContains(t, err, `no such template "inc"`)
		require.ErrorContains(t, page.Error(), "layout unknown does not exist")
		require.Empty(t, out.String())
	})
}

func TestParsePublishesOnlyCompleteSet(t *testing.T) {
	cfg := lookupfs.Config{Includes: "inc", Pages: "pages", Layouts: "layouts", Ext: ".html", DefLayout: "default"}
	for _, broken := range []string{"inc/new-include.html", "layouts/wide.html", "pages/new.html"} {
		t.Run(broken, func(t *testing.T) {
			files := fstest.MapFS{
				"inc/title.html":       {Data: []byte("old")},
				"layouts/default.html": {Data: []byte(`[{{content}}]`)},
				"pages/home.html":      {Data: []byte(`{{template "title" .}}`)},
				"pages/old.html":       {},
			}
			fs := lookupfs.New(cfg).FileSystem(files)
			s, err := New(1).LookupFS(fs).Parse()
			require.NoError(t, err)
			delete(files, "pages/old.html")
			files["pages/new.html"] = &fstest.MapFile{}
			files[broken] = &fstest.MapFile{Data: []byte("{{")}
			s.Funcs(template.FuncMap{"content": func() string { return "custom" }})
			_, err = s.Parse()
			require.ErrorContains(t, err, broken)
			require.Equal(t, []string{"home", "old"}, s.PageNames(true))
			require.Equal(t, s.PageNames(false), fs.PageNames(false))
			require.Equal(t, []string{"default"}, fs.LayoutNames())
			require.Equal(t, []string{"title"}, fs.IncludeNames())
			render := func(want string) {
				t.Helper()
				var out strings.Builder
				page := NewMeta()
				require.NoError(t, s.Execute(&out, "home", nil, page))
				require.NoError(t, page.Error())
				require.Equal(t, want, out.String())
			}
			files["inc/title.html"].Data = []byte("current")
			render("[old]")
			s.ParseAlways(true)
			render("[current]")

			files[broken].Data = []byte("fixed")
			_, err = s.Parse()
			require.NoError(t, err)
			require.Equal(t, []string{"home", "new"}, s.PageNames(true))
			require.Equal(t, s.PageNames(false), fs.PageNames(false))
			s.ParseAlways(false)
			render("[custom]")
		})
	}
}

func TestParseFailedFirstLoadAndSourceChange(t *testing.T) {
	cfg := lookupfs.Config{Pages: "pages", Layouts: "layouts", Ext: ".html", DefLayout: "default"}
	bad := lookupfs.New(cfg).FileSystem(fstest.MapFS{"layouts/default.html": {}, "pages/bad.html": {Data: []byte("{{")}})
	s := New(1).LookupFS(bad)
	_, err := s.Parse()
	require.Error(t, err)
	require.Empty(t, bad.Pages)
	require.Empty(t, s.PageNames(false))
	require.ErrorContains(t, s.Execute(io.Discard, "bad", nil, &Meta{}), "not been parsed")

	s = testService(t, fstest.MapFS{"layouts/default.html": {}, "pages/home.html": {Data: []byte("home")}}, nil)
	_, err = s.LookupFS(bad).Parse()
	require.Error(t, err)
	require.Equal(t, []string{"home"}, s.PageNames(true))
	var out strings.Builder
	require.NoError(t, s.ParseAlways(true).Execute(&out, "home", nil, &Meta{}))
	require.Equal(t, "home", out.String())
}
