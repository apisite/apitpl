package httptpl

import (
	"net/http"

	"github.com/apisite/apitpl"
)

// Meta extends page metadata with HTTP response settings.
type Meta struct {
	apitpl.Meta
	status       int
	contentType  string
	location     string
	errorMessage string
}

// NewMeta selects the "default" layout and initializes the HTTP response.
func NewMeta(status int, contentType string) *Meta {
	return &Meta{Meta: *apitpl.NewMeta(), status: status, contentType: contentType}
}

// SetStatus sets the HTTP status without adding text to the page.
func (m *Meta) SetStatus(status int) string { m.status = status; return "" }

// Status returns the HTTP response status.
func (m *Meta) Status() int { return m.status }

// SetContentType sets the Content-Type response header.
func (m *Meta) SetContentType(value string) string { m.contentType = value; return "" }

// ContentType returns the response media type.
func (m *Meta) ContentType() string { return m.contentType }

// Raise sets the status and message. If abort is true, rendering stops
// and the layout receives a RaisedError.
func (m *Meta) Raise(status int, abort bool, message string) (string, error) {
	m.status = status
	m.errorMessage = message
	if abort {
		return "", &apitpl.RaisedError{Message: message}
	}
	return "", nil
}

// RedirectFound stops rendering and requests a 302 redirect.
func (m *Meta) RedirectFound(uri string) (string, error) {
	m.status = http.StatusFound
	m.location = uri
	return "", apitpl.ErrRedirect
}

// ErrorMessage returns the page's message or the rendering error.
func (m *Meta) ErrorMessage() string {
	if err := m.Error(); m.errorMessage == "" && err != nil {
		return err.Error()
	}
	return m.errorMessage
}

// Location returns the redirect target.
func (m *Meta) Location() string { return m.location }
