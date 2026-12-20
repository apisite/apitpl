package httptpl_test

import (
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"

	"github.com/LeKovr/go-kit/config"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/httptpl"
	"github.com/apisite/apitpl/lookupfs"
)

//go:embed testdata/*
var embedFS embed.FS

func Example() {

	// BufferPool size for rendered templates
	const bufferSize int = 64

	log := slog.Default()

	allFuncs := make(template.FuncMap)
	setProtoFuncs(allFuncs)

	cfg, err := config.Defaults(lookupfs.Config{Root: "testdata"})
	if err != nil {
		log.Error("Configure template lookup", "error", err)
		return
	}
	lfs := lookupfs.New(cfg).FileSystem(embedFS)
	// Parse all of templates
	tfs, err := apitpl.New(bufferSize).Funcs(allFuncs).LookupFS(lfs).Parse()
	if err != nil {
		log.Error("Parse templates", "error", err)
		return
	}
	handler := httptpl.New(log, tfs)
	handler.RequestHandler = func(req *http.Request, funcs template.FuncMap) httptpl.MetaData {
		setRequestFuncs(funcs, req)
		return httptpl.NewMeta(http.StatusOK, "text/html; charset=utf-8")
	}

	r := http.NewServeMux()
	if err := handler.Route("", r); err != nil {
		log.Error("Register pages", "error", err)
		return
	}

	req, _ := http.NewRequest("GET", "/", nil)
	resp := httptest.NewRecorder()

	r.ServeHTTP(resp, req)

	fmt.Println(resp.Code)
	fmt.Println(resp.Header().Get("Content-Type"))
	fmt.Println(resp.Body.String())

	// Output:
	// 200
	// text/html; charset=utf-8
	// <html>
	// <head>
	//   <title>index page</title>
	// </head>
	// <body>
	//   <h2>Test data</h2>
	// <h3>My TODO list</h3>
	// <ul>
	// <li>Task 1
	// <li>Task 2
	// <li>Task 3
	// </ul>
	// <footer>
	// <hr>
	// Host: <br />
	// URL: /<br />
	// </footer>
	// </body>
	// </html>

}

// Register placeholders before parsing the templates.
func setProtoFuncs(funcs template.FuncMap) {
	funcs["data"] = func() any { return nil }
	funcs["request"] = func() any { return nil }
	funcs["param"] = func(key string) string { return "" }
}

// Bind the request and example data to this render.
func setRequestFuncs(funcs template.FuncMap, req *http.Request) {
	funcs["data"] = func() any {
		return struct {
			PageTitle string
			Todos     []string
		}{"My TODO list", []string{"Task 1", "Task 2", "Task 3"}}
	}
	funcs["request"] = func() *http.Request { return req }
	funcs["param"] = req.PathValue
}
