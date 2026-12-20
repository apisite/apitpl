package httptpl_test

import (
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LeKovr/go-kit/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/httptpl"
	"github.com/apisite/apitpl/lookupfs"
)

func TestRender(t *testing.T) {

	var want = map[string]string{
		"/": `200
text/html; charset=utf-8
<html>
<head>
  <title>index page</title>
</head>
<body>
  <h2>Test data</h2>
<h3>My TODO list</h3>
<ul>
<li>Task 1
<li>Task 2
<li>Task 3
</ul>
<footer>
<hr>
Host: <br />
URL: /<br />
</footer>
</body>
</html>
`,
		"/page": `200
text/html; charset=utf-8
<html>
<head>
  <title>Test page</title>
</head>
<body>
  <a href="/">Home</a><br />
<h2>Test page</h2>
<h3>Page content</h3>
<footer>
<hr>
Host: <br />
URL: /page<br />
</footer>
</body>
</html>
`,
		"/page?wide=on": `200
text/html; charset=utf-8
<html>
<head>
  <title>Test page</title>
</head>
<body>
    <h2>Test page</h2>
<h3>Page content</h3>
<footer>
<hr>
Host: <br />
URL: /page?wide=on<br />
</footer>
</body>
</html>
`,
		"/page?err=on": `501
text/html; charset=utf-8
<html>
<head>
  <title>We got an error, sorry</title>
</head>
<body>
  <a href="/">Home</a><br />
Escaped &lt;b&gt;error&lt;/b&gt; description
    <footer>
<hr>
Host: <br />
URL: /page?err=on<br />
</footer>
</body>
</html>
`,
		"/err": `403
text/html; charset=utf-8
<html>
<head>
  <title>Error 403: Sorry</title>
</head>
<body>
  <a href="/">Home</a><br />
Error description
    <footer>
<hr>
Host: <br />
URL: /err<br />
</footer>
</body>
</html>
`,
		"/redir": `302
text/html; charset=utf-8
<a href="/page">Found</a>.

`,
		"/admin/": `200
text/html; charset=utf-8
<html>
<head>
  <title>admin index</title>
</head>
<body>
  <a href="/">Home</a><br />
<h2>admin index page</h2>
<footer>
<hr>
Host: <br />
URL: /admin/<br />
</footer>
</body>
</html>
`,
		"/my/777/hello": `200
text/html; charset=utf-8
<html>
<head>
  <title>Default title</title>
</head>
<body>
  <a href="/">Home</a><br />
<h2>Hello, 777!</h2>
<footer>
<hr>
Host: <br />
URL: /my/777/hello<br />
</footer>
</body>
</html>
`,
	}
	r := mkRouter(t)

	for k, v := range want {

		req, _ := http.NewRequest("GET", k, nil)
		resp := httptest.NewRecorder()

		r.ServeHTTP(resp, req)
		got := fmt.Sprintf("%d\n%s\n%s", resp.Code, resp.Header().Get("Content-Type"), resp.Body.String())
		assert.Equal(t, v, got, fmt.Sprintf("Request for %s", k))
	}

}

func TestFooterEscapesRequestURL(t *testing.T) {
	w := httptest.NewRecorder()
	mkRouter(t).ServeHTTP(w, httptest.NewRequest("GET", "/page?q=<b>&wide=on", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "URL: /page?q=&lt;b&gt;&amp;wide=on<br />")
}

func TestConflictingRoutes(t *testing.T) {
	cfg, err := config.Defaults(lookupfs.Config{Root: "testdata"})
	require.NoError(t, err)
	funcs := make(template.FuncMap)
	setProtoFuncs(funcs)
	pages, err := apitpl.New(1).Funcs(funcs).LookupFS(lookupfs.New(cfg)).Parse()
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /blog/my/{person}/hello", http.NotFound)
	require.ErrorContains(t, httptpl.New(nil, pages).Route("/blog", mux), "register template route")
}

func mkRouter(t *testing.T) *http.ServeMux {
	t.Helper()

	// BufferPool size for rendered templates
	const bufferSize int = 64

	allFuncs := make(template.FuncMap)
	setProtoFuncs(allFuncs)

	cfg, err := config.Defaults(lookupfs.Config{Root: "testdata"})
	require.NoError(t, err)
	fs := lookupfs.New(cfg)
	tfs, err := apitpl.New(bufferSize).Funcs(allFuncs).LookupFS(fs).Parse()
	require.NoError(t, err)
	handler := httptpl.New(nil, tfs)
	handler.RequestHandler = func(req *http.Request, funcs template.FuncMap) httptpl.MetaData {
		setRequestFuncs(funcs, req)
		return httptpl.NewMeta(http.StatusOK, "text/html; charset=utf-8")
	}

	r := http.NewServeMux()
	require.NoError(t, handler.Route("", r))
	return r
}
