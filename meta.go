package apitpl

// Meta carries a page title, layout and rendering error. Its zero value
// renders the page without a layout. Use a separate Meta for each render.
type Meta struct {
	Title  string
	layout string
	err    error
}

// NewMeta selects the "default" layout.
func NewMeta() *Meta { return &Meta{layout: "default"} }

// SetTitle sets the title without adding text to the rendered page.
func (m *Meta) SetTitle(title string) string { m.Title = title; return "" }

// SetLayout selects a layout. An empty name disables the layout.
func (m *Meta) SetLayout(name string) string { m.layout = name; return "" }

// Layout returns the selected layout name.
func (m *Meta) Layout() string { return m.layout }

// SetError records a rendering error for the layout.
func (m *Meta) SetError(err error) { m.err = err }

// Error returns the rendering error, if any.
func (m *Meta) Error() error { return m.err }
