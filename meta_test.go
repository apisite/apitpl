package apitpl

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMeta(t *testing.T) {
	var plain Meta
	require.Empty(t, plain.Layout())
	page := NewMeta()
	require.Equal(t, "default", page.Layout())
	require.Empty(t, page.SetTitle("Title"))
	require.Equal(t, "Title", page.Title)
	require.Empty(t, page.SetLayout("wide"))
	require.Equal(t, "wide", page.Layout())
	cause := errors.New("cause")
	page.SetError(cause)
	require.ErrorIs(t, page.Error(), cause)
	page.SetError(nil)
	require.NoError(t, page.Error())
}
