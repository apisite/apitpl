package apitpl_test

import (
	"embed"
	"log/slog"
	"os"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/lookupfs"
)

//go:embed testdata/*
var embedFS embed.FS

// Render template with layout
func Example_execute() {

	// BufferPool size for rendered templates
	const bufferSize int = 64

	cfg := lookupfs.Config{
		Root:      "testdata",
		Includes:  "includes",
		Layouts:   "layouts",
		Pages:     "pages",
		Ext:       ".html",
		DefLayout: "default",
	}
	tfs, err := apitpl.New(bufferSize).LookupFS(lookupfs.New(cfg).FileSystem(embedFS)).Parse()
	if err != nil {
		slog.Error("Parse templates", "error", err)
		return
	}
	if err := tfs.Execute(os.Stdout, "subdir3/page", nil, apitpl.NewMeta()); err != nil {
		slog.Error("Render page", "error", err)
		return
	}

	// Output:
	// <title>Template title</title>
	// ==
	// page2 here (inc2 here)==inc1

}
