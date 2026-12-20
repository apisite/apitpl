package apitpl

import (
	"errors"
	"html/template"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/apisite/apitpl/lookupfs"
	"github.com/stretchr/testify/require"
)

type failedWriter struct{ err error }

func (w failedWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteFailure(t *testing.T) {
	s := testService(t, fstest.MapFS{
		"pages/page.html":      {Data: []byte("body")},
		"layouts/default.html": {Data: []byte("layout {{content}}")},
	}, nil)
	for _, layout := range []string{"", "default"} {
		page := NewMeta()
		page.SetLayout(layout)
		want := errors.New("writer failed")
		require.ErrorIs(t, s.Execute(failedWriter{want}, "page", nil, page), want)
		require.ErrorIs(t, s.Execute(failedWriter{}, "page", nil, page), io.ErrShortWrite)
	}
}

func TestLayoutContent(t *testing.T) {
	s := testService(t, fstest.MapFS{
		"pages/page.html":      {Data: []byte(`<strong>{{.Title}}</strong>`)},
		"pages/broken.html":    {Data: []byte(`<b>partial</b>{{index "x" 4}}`)},
		"layouts/default.html": {Data: []byte(`<main>{{content}}</main>`)},
	}, nil)
	for _, reload := range []bool{false, true} {
		s.ParseAlways(reload)
		page := NewMeta()
		page.Title = "<em>Tom & Sue</em>"
		var out strings.Builder
		require.NoError(t, s.Execute(&out, "page", nil, page))
		require.NoError(t, page.Error())
		require.Equal(t, "<main><strong>&lt;em&gt;Tom &amp; Sue&lt;/em&gt;</strong></main>", out.String())

		out.Reset()
		page = NewMeta()
		require.NoError(t, s.Execute(&out, "broken", nil, page))
		require.Error(t, page.Error())
		require.Equal(t, "<main></main>", out.String())
	}
}

func TestMissingLayoutFallsBack(t *testing.T) {
	s := testService(t, fstest.MapFS{
		"pages/page.html":      {Data: []byte("body")},
		"layouts/default.html": {Data: []byte("fallback {{content}}")},
	}, nil)
	for _, reload := range []bool{false, true} {
		s.ParseAlways(reload)
		page := NewMeta()
		page.SetLayout("missing")
		var out strings.Builder
		require.NoError(t, s.Execute(&out, "page", nil, page))
		require.ErrorContains(t, page.Error(), "missing")
		require.Equal(t, "fallback body", out.String())
	}
}

func BenchmarkExecute(b *testing.B) {
	files := fstest.MapFS{
		"inc/title.tmpl":      {Data: []byte(`<h1>{{.Title}}</h1>`)},
		"page/article.tmpl":   {Data: []byte(`{{template "title" .}}<p>{{text}}</p>`)},
		"layout/default.tmpl": {Data: []byte(`<main>{{content}}</main>`)},
	}
	for _, tc := range []struct {
		name             string
		reload, parallel bool
	}{
		{"cached", false, false}, {"reparse", true, false}, {"parallel", false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			cfg := lookupfs.Config{Root: ".", Includes: "inc", Layouts: "layout", Pages: "page", Ext: ".tmpl", DefLayout: "default"}
			funcs := template.FuncMap{"text": func() string { return "article" }}
			s, err := New(16).Funcs(funcs).LookupFS(lookupfs.New(cfg).FileSystem(files)).ParseAlways(tc.reload).Parse()
			if err != nil {
				b.Fatal(err)
			}
			render := func() {
				page := NewMeta()
				page.Title = "Title"
				if err := s.Execute(io.Discard, "article", funcs, page); err != nil || page.Error() != nil {
					b.Errorf("render: %v, page: %v", err, page.Error())
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			if tc.parallel {
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						render()
					}
				})
			} else {
				for range b.N {
					render()
				}
			}
		})
	}
}

type countingFS struct {
	fs.FS
	reads int
}

func (f *countingFS) Open(name string) (fs.File, error) {
	if name == "inc/title.tmpl" {
		f.reads++
	}
	return f.FS.Open(name)
}

func TestReloadReadsIncludesOnce(t *testing.T) {
	files := fstest.MapFS{
		"inc/title.tmpl":      {Data: []byte("old")},
		"page/page.tmpl":      {Data: []byte(`{{template "title" .}}`)},
		"layout/default.tmpl": {Data: []byte(`{{template "title" .}}:{{content}}`)},
	}
	counts := &countingFS{FS: files}
	cfg := lookupfs.Config{Includes: "inc", Layouts: "layout", Pages: "page", Ext: ".tmpl", DefLayout: "default"}
	s, err := New(1).LookupFS(lookupfs.New(cfg).FileSystem(counts)).ParseAlways(true).Parse()
	require.NoError(t, err)
	for _, title := range []string{"first", "second"} {
		counts.reads = 0
		files["inc/title.tmpl"].Data = []byte(title)
		var out strings.Builder
		require.NoError(t, s.Execute(&out, "page", nil, NewMeta()))
		require.Equal(t, title+":"+title, out.String())
		require.Equal(t, 1, counts.reads)
	}
}
