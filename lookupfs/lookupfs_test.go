package lookupfs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewErrors(t *testing.T) {
	cfg := Config{
		Ext: ".html",
	}
	dir := createTestDir(cfg.Ext, []templateFile{
		{[]string{"includes"}, "inc", `inc1 here`},
		{[]string{"layouts"}, "lay", `lay1 here`},
		{[]string{"pages"}, "page", `page1 here`},
		{[]string{"pages"}, ".page", `hidden page`},
	})
	// Clean up after the test; another quirk of running as an example.
	defer os.RemoveAll(dir)

	tests := []struct {
		name string
		cfg  Config
		err  string
	}{
		{name: "PrefixNoIncludesDir", cfg: Config{Includes: "404"}, err: "includes walk failed: open"},
		{name: "PrefixNoLayoutDir", cfg: Config{Includes: "includes", Layouts: "404"}, err: "layouts walk failed: open"},
		{name: "PrefixNoPageDir", cfg: Config{Includes: "includes", Layouts: "layouts", Pages: "404"}, err: "pages walk failed: open"},
		{name: "SuffixNoFiles", cfg: Config{UseSuffix: true, Root: filepath.Join(dir, "404")}, err: "templates walk failed: open"},
	}
	for _, tt := range tests {
		if tt.cfg.Root == "" {
			tt.cfg.Root = dir

		}
		err := New(tt.cfg).LookupAll()
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.True(t, strings.HasPrefix(err.Error(), tt.err), err.Error())
	}
}

func TestHiddenPages(t *testing.T) {
	cfg := Config{
		Includes:   "includes",
		Layouts:    "layouts",
		Pages:      "pages",
		Ext:        ".html",
		DefLayout:  "lay",
		HidePrefix: ".",
	}
	dir := createTestDir(cfg.Ext, []templateFile{
		{[]string{"includes"}, "inc", `inc1 here`},
		{[]string{"layouts"}, "lay", `lay1 here`},
		{[]string{"pages"}, "page", `page1 here`},
		{[]string{"pages"}, ".page", `hidden page`},
	})
	// Clean up after the test; another quirk of running as an example.
	defer os.RemoveAll(dir)
	cfg.Root = dir

	fs := New(cfg)
	err := fs.LookupAll()
	require.NoError(t, err)

	assert.Equal(t, []string{"page"}, fs.PageNames(true), "no hidden")
	assert.Equal(t, []string{".page", "page"}, fs.PageNames(false), "no hidden")

	p, ok := fs.Pages[".page"]
	assert.True(t, ok)
	s, err := fs.ReadFile(p.Path)
	require.NoError(t, err)
	assert.Equal(t, "hidden page", s)
}

func TestPageNames(t *testing.T) {
	for _, suffix := range []bool{false, true} {
		cfg := Config{Root: "site", Ext: ".tmpl", Index: "index", Pages: "page", Layouts: "layout", DefLayout: "default", UseSuffix: suffix}
		files := fstest.MapFS{}
		prefix := "site/page/"
		if suffix {
			cfg.Layouts = ".layout"
			prefix = "site/"
			files["site/default.layout.tmpl"] = &fstest.MapFile{}
		} else {
			files["site/layout/default.tmpl"] = &fstest.MapFile{}
		}
		for _, name := range []string{"index.tmpl", "reindex.tmpl", "admin/index.tmpl", "__id/hello.tmpl", "note.txt"} {
			files[prefix+name] = &fstest.MapFile{}
		}
		fs := New(cfg).FileSystem(files)
		require.NoError(t, fs.LookupAll())
		require.Equal(t, []string{"/", "admin/", "reindex", "{id}/hello"}, fs.PageNames(true))
	}
}

func TestLookupCollisionAndRefresh(t *testing.T) {
	for _, suffix := range []bool{false, true} {
		cfg := Config{Root: ".", Ext: ".tmpl", Layouts: "layout", Pages: "page", DefLayout: "default", UseSuffix: suffix}
		prefix, layout := "page/", "layout/default.tmpl"
		if suffix {
			cfg.Layouts = ".layout"
			prefix, layout = "", "default.layout.tmpl"
		}
		files := fstest.MapFS{layout: {}, prefix + "__id.tmpl": {}, prefix + "old.tmpl": {}}
		lfs := New(cfg).FileSystem(files)
		require.NoError(t, lfs.LookupAll())
		delete(files, prefix+"old.tmpl")
		files[prefix+"{id}.tmpl"] = &fstest.MapFile{}
		err := lfs.LookupAll()
		require.ErrorContains(t, err, "__id.tmpl")
		require.ErrorContains(t, err, "{id}.tmpl")
		require.Contains(t, lfs.Pages, "old")
		delete(files, prefix+"{id}.tmpl")
		require.NoError(t, lfs.LookupAll())
		require.Equal(t, []string{"{id}"}, lfs.PageNames(false))
	}
}

func TestIncludeNameCollision(t *testing.T) {
	cfg := Config{Includes: "inc", Pages: "page", Layouts: "layout", Ext: ".tmpl", DefLayout: "default"}
	for _, name := range []string{"default", "home"} {
		inc := "inc/" + name + ".tmpl"
		files := fstest.MapFS{inc: {}, "layout/default.tmpl": {}, "page/home.tmpl": {}}
		err := New(cfg).FileSystem(files).LookupAll()
		require.ErrorContains(t, err, inc)
		require.ErrorContains(t, err, "duplicate template")
	}
}

func TestSuffixWithoutRoot(t *testing.T) {
	cfg := Config{UseSuffix: true, Layouts: ".layout", Ext: ".tmpl", DefLayout: "default"}
	lfs := New(cfg).FileSystem(fstest.MapFS{"default.layout.tmpl": {}, "home.tmpl": {}})
	require.NoError(t, lfs.LookupAll())
	require.Equal(t, []string{"home"}, lfs.PageNames(false))
}

func TestNativeReadStaysUnderRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "templates")
	require.NoError(t, os.Mkdir(root, 0700))
	outside := filepath.Join(parent, "outside.tmpl")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0600))
	lfs := New(Config{Root: root})
	_, err := lfs.ReadFile(outside)
	require.Error(t, err)
	link := filepath.Join(root, "link.tmpl")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	_, err = lfs.ReadFile(link)
	require.Error(t, err)
}
