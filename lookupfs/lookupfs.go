// Package lookupfs implements a filesystem backend for apitpl.
// It can use native filesystem (by default) or embedded filesystem (which can be set via FileSystem func).
package lookupfs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Config holds config variables and its defaults
type Config struct {
	Root       string `long:"templates" default:"tmpl/" description:"Templates root path"`
	Ext        string `long:"mask" default:".tmpl" description:"Templates filename mask"`
	Includes   string `long:"includes" default:"inc/" description:"Includes path"`
	Layouts    string `long:"layouts" default:"layout/" description:"Layouts path"`
	Pages      string `long:"pages" default:"page/" description:"Pages path"`
	UseSuffix  bool   `long:"use_suffix" description:"Template type defined by suffix"`
	Index      string `long:"index" default:"index" description:"Index page name"`
	DefLayout  string `long:"def_layout" default:"default" description:"Default layout template"`
	HidePrefix string `long:"hide_prefix" default:"." description:"Treat files with this prefix as hidden"`
}

// Native paths include the configured root, which may be absolute.
type nativeFS string

func (root nativeFS) Open(name string) (fs.File, error) {
	rel, err := filepath.Rel(string(root), name)
	if err != nil {
		return nil, err
	}
	return os.OpenInRoot(string(root), rel)
}

// File holds file metadata
type File struct {
	Path    string
	ModTime time.Time
}

// LookupFileSystem holds filesystem with template lookup functionality
type LookupFileSystem struct {
	config   Config
	fs       fs.FS
	Includes map[string]File
	Layouts  map[string]File
	Pages    map[string]File
}

// New creates LookupFileSystem
func New(cfg Config) *LookupFileSystem {
	cfg.Root = filepath.Clean(cfg.Root)
	return &LookupFileSystem{
		config:   cfg,
		fs:       nativeFS(cfg.Root),
		Includes: map[string]File{},
		Layouts:  map[string]File{},
		Pages:    map[string]File{},
	}
}

// FileSystem changes filesystem access object
func (lfs *LookupFileSystem) FileSystem(fsys fs.FS) *LookupFileSystem {
	lfs.fs = fsys
	return lfs
}

// DefaultLayout returns default layout name
// This name has been checked for availability in LookupAll()
func (lfs LookupFileSystem) DefaultLayout() string {
	return lfs.config.DefLayout
}

// IncludeNames return sorted slice of include names
func (lfs LookupFileSystem) IncludeNames() []string {
	return mapKeys(lfs.Includes, "", false)
}

// LayoutNames return sorted slice of layout names
func (lfs LookupFileSystem) LayoutNames() []string {
	return mapKeys(lfs.Layouts, "", false)
}

// PageNames return sorted slice of page names
func (lfs LookupFileSystem) PageNames(hide bool) []string {
	return mapKeys(lfs.Pages, lfs.config.HidePrefix, hide)
}

// LookupAll replaces the file lists only after a successful scan.
func (lfs *LookupFileSystem) LookupAll() error {
	cfg := lfs.config
	next := New(cfg).FileSystem(lfs.fs)
	if cfg.UseSuffix {
		if err := next.walk("", nil); err != nil {
			return fmt.Errorf("templates walk failed: %w", err)
		}
	} else {
		if cfg.Includes != "" {
			if err := next.walk(cfg.Includes, next.Includes); err != nil {
				return fmt.Errorf("includes walk failed: %w", err)
			}
		}
		if err := next.walk(cfg.Layouts, next.Layouts); err != nil {
			return fmt.Errorf("layouts walk failed: %w", err)
		}
		if err := next.walk(cfg.Pages, nil); err != nil {
			return fmt.Errorf("pages walk failed: %w", err)
		}
	}
	// Includes share a template namespace with every page and layout.
	for name, inc := range next.Includes {
		for _, files := range []map[string]File{next.Pages, next.Layouts} {
			if other, ok := files[name]; ok {
				return fmt.Errorf("duplicate template %q: %s and %s", name, inc.Path, other.Path)
			}
		}
	}
	if _, ok := next.Layouts[cfg.DefLayout]; !ok {
		return fmt.Errorf("default layout (%s) does not exist", cfg.DefLayout)
	}
	*lfs = *next
	return nil
}

// ReadFile reads a template from the configured filesystem.
func (lfs LookupFileSystem) ReadFile(name string) (string, error) {
	b, err := fs.ReadFile(lfs.fs, name)
	return string(b), err
}

// A nil destination selects pages and, in suffix mode, classifies each file.
func (lfs *LookupFileSystem) walk(dir string, dest map[string]File) error {
	cfg := lfs.config
	root := filepath.ToSlash(filepath.Join(cfg.Root, dir))
	prefix := strings.TrimSuffix(root, "/") + "/"
	return fs.WalkDir(lfs.fs, root, func(path string, f fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if f.IsDir() || !strings.HasSuffix(f.Name(), cfg.Ext) {
			return nil
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, prefix), cfg.Ext)
		files := dest
		switch {
		case cfg.UseSuffix && cfg.Includes != "" && strings.HasSuffix(name, cfg.Includes):
			files, name = lfs.Includes, strings.TrimSuffix(name, cfg.Includes)
		case cfg.UseSuffix && strings.HasSuffix(name, cfg.Layouts):
			files, name = lfs.Layouts, strings.TrimSuffix(name, cfg.Layouts)
		case dest == nil:
			files, name = lfs.Pages, lfs.pageName(name)
		}
		if prev, ok := files[name]; ok {
			return fmt.Errorf("duplicate template %q: %s and %s", name, prev.Path, path)
		}
		info, err := f.Info()
		if err != nil {
			return err
		}
		files[name] = File{Path: path, ModTime: info.ModTime()}
		return nil
	})
}

func (lfs LookupFileSystem) pageName(name string) string {
	parts := strings.Split(name, "/")
	last := len(parts) - 1
	if parts[last] == lfs.config.Index {
		parts[last] = ""
	}
	for i, part := range parts {
		if param, ok := strings.CutPrefix(part, "__"); ok {
			parts[i] = "{" + param + "}"
		}
	}
	if len(parts) == 1 && parts[0] == "" {
		return "/"
	}
	return strings.Join(parts, "/")
}

// mapKeys returns sorted map keys
func mapKeys(m map[string]File, prefix string, hide bool) []string {
	var keys []string // len depends on hide
	for k := range m {
		if hide && prefix != "" && (strings.HasPrefix(k, prefix) || strings.Contains(k, "/"+prefix)) {
			// Skip hidden pages
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
