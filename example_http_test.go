package apitpl_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/lookupfs"
)

// Serve a page using a custom HTTP handler and the basic page metadata.
func Example_http() {
	cfg := lookupfs.Config{
		Root: "testdata", Includes: "includes", Layouts: "layouts",
		Pages: "pages", Ext: ".html", DefLayout: "default",
	}
	pages, err := apitpl.New(64).LookupFS(lookupfs.New(cfg).FileSystem(embedFS)).ParseAlways(true).Parse()
	if err != nil {
		slog.Error("Parse templates", "error", err)
		return
	}

	router := http.NewServeMux()
	router.HandleFunc("GET /subdir3/page", func(w http.ResponseWriter, r *http.Request) {
		page := apitpl.NewMeta()
		page.SetTitle(r.URL.Path)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pages.Execute(w, "subdir3/page", nil, page); err != nil {
			slog.ErrorContext(r.Context(), "Render page", "error", err)
		}
	})

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest("GET", "/subdir3/page", nil))
	fmt.Println(resp.Code)
	fmt.Println(resp.Header().Get("Content-Type"))
	fmt.Println(resp.Body.String())

	// Output:
	// 200
	// text/html; charset=utf-8
	// <title>/subdir3/page</title>
	// ==
	// page2 here (inc2 here)==inc1
}
