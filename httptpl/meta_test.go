package httptpl

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl"
)

func TestNewMeta(t *testing.T) {
	m := NewMeta(http.StatusNotImplemented, "text/plain")
	assert.Equal(t, "default", m.Layout())
	assert.Equal(t, http.StatusNotImplemented, m.Status())
	assert.Equal(t, "text/plain", m.ContentType())
	assert.Empty(t, m.SetContentType("text/html"))
	assert.Equal(t, "text/html", m.ContentType())
	assert.Empty(t, m.SetStatus(http.StatusCreated))
	assert.Equal(t, http.StatusCreated, m.Status())
	assert.Equal(t, "", m.ErrorMessage(), "no error")

	msg := "Interrupted"
	_, err := m.Raise(http.StatusNotAcceptable, true, msg)
	var raised *apitpl.RaisedError
	require.ErrorAs(t, err, &raised)
	assert.Equal(t, msg, raised.Message, "err message")
	assert.Equal(t, msg, m.ErrorMessage(), "error message")
	assert.Equal(t, http.StatusNotAcceptable, m.Status(), "status")
}

func TestRaiseNoAbort(t *testing.T) {
	m := Meta{}

	msg := "Not Interrupted"
	_, err := m.Raise(http.StatusNotAcceptable, false, msg)
	require.NoError(t, err, "store error without abort")
	assert.Equal(t, msg, m.ErrorMessage(), "error message")
	assert.Equal(t, http.StatusNotAcceptable, m.Status(), "status")
}

func TestErrorMessageExternal(t *testing.T) {
	m := Meta{}
	msg := "ExternalError"
	e := errors.New(msg)
	m.SetError(e)
	assert.Equal(t, msg, m.ErrorMessage())
}

func TestRedirectFound(t *testing.T) {
	m := Meta{}
	_, err := m.RedirectFound("/redirect")

	require.ErrorIs(t, err, apitpl.ErrRedirect)
	assert.Equal(t, http.StatusFound, m.Status())
	assert.Equal(t, "/redirect", m.Location())
}
