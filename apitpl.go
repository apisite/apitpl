// Package apitpl renders a page and its optional layout with html/template.
package apitpl

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"maps"

	"github.com/oxtoacart/bpool"

	"github.com/apisite/apitpl/lookupfs"
)

// MetaData carries the page's layout choice and errors to the layout.
type MetaData interface {
	Error() error
	SetError(error)
	Layout() string
}

// RaisedError is an intentional page abort with a message for the layout.
type RaisedError struct{ Message string }

func (e *RaisedError) Error() string { return e.Message }

// ErrRedirect stops rendering before the layout runs.
var ErrRedirect = errors.New("Abort with redirect")

// TemplateService supports concurrent rendering after configuration and Parse.
// Cached templates are prototypes. Only their clones may be executed.
type TemplateService struct {
	source      *lookupfs.LookupFileSystem
	prototypes  template.FuncMap
	pool        *bpool.BufferPool
	parseAlways bool
	parsedTemplates
}

type parsedTemplates struct {
	funcs          template.FuncMap
	lfs            lookupfs.LookupFileSystem
	layouts, pages map[string]*template.Template
}

// New creates an engine that retains at most size unused buffers.
func New(size int) *TemplateService {
	return &TemplateService{prototypes: make(template.FuncMap), pool: bpool.NewBufferPool(size)}
}

// LookupFS sets the filesystem and discovery rules used by Parse.
func (s *TemplateService) LookupFS(fs *lookupfs.LookupFileSystem) *TemplateService {
	s.source = fs
	return s
}

// ParseAlways reparses existing files on each execution.
func (s *TemplateService) ParseAlways(enabled bool) *TemplateService {
	s.parseAlways = enabled
	return s
}

// Funcs registers helpers and request function prototypes for the next Parse.
func (s *TemplateService) Funcs(funcs template.FuncMap) *TemplateService {
	maps.Copy(s.prototypes, funcs)
	return s
}

// PageNames returns sorted names, optionally excluding hidden pages.
func (s *TemplateService) PageNames(hide bool) []string {
	return s.lfs.PageNames(hide)
}

// Parse publishes the file lists and prototypes only after the entire tree
// parses successfully. Finish parsing before serving requests.
func (s *TemplateService) Parse() (*TemplateService, error) {
	if s.source == nil {
		return nil, errors.New("missing template filesystem")
	}
	next := parsedTemplates{lfs: *s.source, funcs: maps.Clone(s.prototypes)}
	if err := next.lfs.LookupAll(); err != nil {
		return nil, err
	}
	base, err := next.parseIncludes()
	if err != nil {
		return nil, err
	}
	next.layouts, err = next.parseTemplates(base, next.lfs.Layouts)
	if err != nil {
		return nil, err
	}
	next.pages, err = next.parseTemplates(base, next.lfs.Pages)
	if err != nil {
		return nil, err
	}
	*s.source, s.parsedTemplates = next.lfs, next
	return s, nil
}

// The shared include prototype is never executed.
func (s *parsedTemplates) parseIncludes() (*template.Template, error) {
	base := template.New("").Funcs(template.FuncMap{"content": func() template.HTML { return "" }}).Funcs(s.funcs)
	for _, name := range s.lfs.IncludeNames() {
		if _, err := s.parseTemplate(base, name, s.lfs.Includes[name]); err != nil {
			return nil, err
		}
	}
	return base, nil
}

func (s *parsedTemplates) parseTemplates(base *template.Template, files map[string]lookupfs.File) (map[string]*template.Template, error) {
	result := make(map[string]*template.Template, len(files))
	for name, f := range files {
		t, err := s.cloneAndParse(base, name, f)
		if err != nil {
			return nil, err
		}
		result[name] = t
	}
	return result, nil
}

func (s *parsedTemplates) cloneAndParse(base *template.Template, name string, f lookupfs.File) (*template.Template, error) {
	t, err := base.Clone()
	if err != nil {
		return nil, err
	}
	return s.parseTemplate(t, name, f)
}

func (s *parsedTemplates) parseTemplate(t *template.Template, name string, f lookupfs.File) (*template.Template, error) {
	src, err := s.lfs.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	parsed, err := t.New(name).Parse(src)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", f.Path, err)
	}
	return parsed, nil
}

func (s *parsedTemplates) load(base *template.Template, name, kind string, cache map[string]*template.Template, files map[string]lookupfs.File) (*template.Template, error) {
	if cache[name] == nil {
		return nil, fmt.Errorf("%s %s does not exist", kind, name)
	}
	if base != nil {
		return s.cloneAndParse(base, name, files[name])
	}
	return cache[name].Clone()
}

// Execute renders into a private buffer and writes the completed result once.
// In a layout, the built-in {{content}} returns the rendered page as template.HTML.
// Page errors are available to the layout through data.Error. Without a layout
// they are returned directly. Redirects, layout execution and write failures
// are returned to the caller. Give concurrent requests distinct data and writers.
func (s *TemplateService) Execute(w io.Writer, name string, funcs template.FuncMap, data MetaData) error {
	var base *template.Template
	if s.pages == nil {
		return errors.New("templates have not been parsed")
	}
	if s.parseAlways {
		var err error
		base, err = s.parseIncludes()
		if err != nil {
			return err
		}
	}
	buf := s.pool.Get()
	defer s.pool.Put(buf)
	page, err := s.load(base, name, "page", s.pages, s.lfs.Pages)
	if err == nil {
		err = page.Funcs(funcs).Execute(buf, data)
	}
	if err != nil {
		if errors.Is(err, ErrRedirect) || data.Layout() == "" {
			return err
		}
		// Keep the template execution trace out of the public error message.
		var raised *RaisedError
		if errors.As(err, &raised) {
			err = raised
		}
		data.SetError(err)
		buf.Reset()
	}
	if layout := data.Layout(); layout != "" {
		if err := s.renderLayout(buf, base, layout, funcs, data); err != nil {
			return err
		}
	}
	n, err := w.Write(buf.Bytes())
	if err == nil && n != buf.Len() {
		err = io.ErrShortWrite
	}
	if err != nil {
		return fmt.Errorf("write page: %w", err)
	}
	return nil
}

func (s *parsedTemplates) renderLayout(buf *bytes.Buffer, base *template.Template, name string, funcs template.FuncMap, data MetaData) error {
	layout, err := s.load(base, name, "layout", s.layouts, s.lfs.Layouts)
	if err != nil {
		data.SetError(err)
		layout, err = s.layouts[s.lfs.DefaultLayout()].Clone()
		if err != nil {
			return fmt.Errorf("clone default layout: %w", err)
		}
	}
	layout.Funcs(funcs)
	if _, custom := s.funcs["content"]; !custom {
		// Copy before reusing the page buffer for the layout.
		content := template.HTML(buf.String()) // #nosec G203 -- Only html/template output reaches this buffer. Failed pages are discarded.
		layout.Funcs(template.FuncMap{"content": func() template.HTML { return content }})
	}
	buf.Reset()
	if err := layout.Execute(buf, data); err != nil {
		return fmt.Errorf("exec layout: %w", err)
	}
	return nil
}
