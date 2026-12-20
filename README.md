<p align="center">
  <span>English</span> |
  <a href="README.ru.md#apisiteapitpl">Pусский</a>
</p>

---

# apisite/apitpl
> golang template engine which renders templates by executing them 2 times, one for content and another one for layout

[![GoDoc][gd1]][gd2]
 [![codecov][cc1]][cc2]
 [![GoCard][gc1]][gc2]
 [![GitHub Release][gr1]][gr2]
 [![LoC][loc1]][loc2]
 [![GitHub code size in bytes][sz]]()
 [![GitHub license][gl1]][gl2]

[cc1]: https://codecov.io/gh/apisite/apitpl/branch/master/graph/badge.svg
[cc2]: https://codecov.io/gh/apisite/apitpl
[gd1]: https://pkg.go.dev/badge/github.com/apisite/apitpl
[gd2]: https://pkg.go.dev/github.com/apisite/apitpl?
[gc1]: https://goreportcard.com/badge/github.com/apisite/apitpl
[gc2]: https://goreportcard.com/report/github.com/apisite/apitpl
[gr1]: https://img.shields.io/github/release-pre/apisite/apitpl.svg
[gr2]: https://github.com/apisite/apitpl/releases
[sz]: https://img.shields.io/github/languages/code-size/apisite/apitpl.svg
[loc1]: .loc.svg "Lines of Code"
[loc2]: LOC.md
[gl1]: https://img.shields.io/github/license/apisite/apitpl.svg
[gl2]: LICENSE

* Project status: MVP is ready
* Future plans: tests & docs

This package offers 2-step template processing, where page content template called first, so it can
1. change page layout (among them previous markup) and content type
2. abort processing and return error page (this will render layout with error and without content)
3. abort processing and return redirect

If page content template returns HTML, at step 2, layout template will be called for result page markup build.

## Why do we need another template engine?

1. Adding template file without source recompiling
2. Support plain HTML body as template (adding layout without additional markup in content)
3. Attach all (pages,layouts,includes) templates at start (see lookupfs)
4. Auto create routes for all page templates allowing them get required data via api (see httptpl)

## Request processing flow

![Request processing flow](flow.png)

## Template structure

The [basic example](testdata/README.md) uses HTML files in `includes`,
`layouts` and `pages`. The [HTTP example](httptpl/testdata/README.md) uses
the default `.tmpl` extension and the directories `inc`, `layout` and `page`.

## Usage

Requires Go 1.26 or later. The HTTP adapter accepts a `*slog.Logger`.
Use `httptpl.New(nil, service)` to log through `slog.Default()`.

### Template parsing

Call `Parse()` before serving requests. A successful parse publishes the file
lists, functions and compiled templates together. If a later parse fails, the
service keeps the last successful set. Never run `Parse` concurrently with
`Execute`. The native filesystem restricts reads to `Root`, including when
following symlinks. An injected `fs.FS` controls its own access rules.

Set the adapter's `RequestHandler` and call `handler.Route("", mux)` with an
`*http.ServeMux`. Check the returned error for invalid or conflicting routes.
A file named `page/my/__id/hello.tmpl` registers `GET /my/{id}/hello`.
Read the value with `r.PathValue("id")`.

To reserve application paths, set `handler.ValidateRoute` before calling
`Route`. It receives the public page name and the full path with the prefix,
decoded URL segments and placeholders such as `{id}`. Returning an error
stops registration before the mux changes. Wildcards remain placeholders,
so dispatch reserved namespaces separately when they overlap wildcard routes.

For development, `ParseAlways(true)` reads the current contents of files
discovered by the last successful `Parse`. Run `Parse` again and build a new
mux to pick up added, renamed or removed pages.

Concurrent renders clone cached pages and layouts before binding request
functions. Each request needs its own metadata and writer. The renderer
leaves the supplied `template.FuncMap` unchanged. See the [HTTP example](httptpl/example_test.go).

If two files map to one name, such as `page/__id.tmpl` and `page/{id}.tmpl`,
`LookupAll` reports both paths and keeps the previous file lists. Includes
share a namespace with every page and layout.

### Page metadata

Create a fresh metadata value for each render. The page and its layout share
that value, so the layout can read the title set by `{{.SetTitle "Home"}}`.

* [`apitpl.NewMeta()`](meta.go) selects the `default` layout. Use
  `&apitpl.Meta{}` for a page without a layout or `SetLayout(name)` to select
  another one. See the [rendering example](example_execute_test.go).
* [`httptpl.NewMeta(http.StatusOK, "text/html; charset=utf-8")`](httptpl/meta.go)
  embeds `apitpl.Meta` and adds the status, content type, redirects and
  `Raise`. Return it from [`RequestHandler`](httptpl/example_test.go).

To add application fields, embed the corresponding type in your own struct.
The renderer accepts any implementation of `apitpl.MetaData`, and the HTTP
adapter accepts any implementation of `httptpl.MetaData`.

### Rendering

Call `service.Execute(w, name, funcs, page)` to render the page and its optional
layout. With `ParseAlways(true)`, both stages share one set of includes read
per request. The writer receives the completed output in one call.
`Execute` reports failed and short writes even when `{{.SetLayout ""}}` disables
the layout.

In the layout, place `{{content}}` in the HTML body, for example
`<main>{{content}}</main>`. The built-in function returns the page rendered
by `html/template` as `template.HTML`. This preserves the page's markup and
escapes dynamic data only once. A custom `content` function that returns a
string still gets normal contextual escaping.

When updating layouts, replace `{{content | HTML}}` with `{{content}}`.
Remove the `HTML` helper from your function map. Render request and database
values directly so `html/template` can escape them in context.

A page error discards partial content. The layout can read the error via
`.Error`. Without a layout, `Execute` returns the error directly. If a selected
layout is missing or fails to reparse, the renderer records the error and
uses the cached default layout.

In `httptpl`, `{{.Raise 404 true "Missing"}}` passes a `*apitpl.RaisedError` to
the layout or sends a plain text message when the layout is disabled.
`.RedirectFound` returns `apitpl.ErrRedirect` and skips the layout.
Unexpected rendering errors are logged and produce a generic HTTP 500
even if the page called `.SetStatus`.

Run `go test -race ./...` to check all packages. Use
`go test -run '^$' -bench BenchmarkExecute -benchmem .` to compare cached,
reparsed and parallel renders.

### See also
* [Package examples](https://pkg.go.dev/github.com/apisite/apitpl#pkg-examples)
* [httptpl](https://pkg.go.dev/github.com/apisite/apitpl/httptpl) - page routes for `net/http`

### Template methods
Get http.Request data
```
{{ request.Host }}{{ request.URL.String }}
```
Get query params
```
{{ $param := request.URL.Query.Get "param" -}}
```
Set page title
```
{{ .SetTitle "admin:index" -}}
```
Choose layout
```
{{ .SetLayout "wide" -}}
```
Stop template processing and raise error
```
{{ .Raise 403 true "Error description" }}
```
Stop template processing and return redirect 
```
{{ .RedirectFound "/page" }}
```

### Request data

Register a `data` function before parsing, then bind it to each request as
shown in the [HTTP example](httptpl/example_test.go). The example returns
a list of strings in `Todos`. The [index page](httptpl/testdata/page/index.tmpl)
renders each string in the current HTML context.

```html
{{range data.Todos}}
    <li>{{.}}</li>
{{end}}
```

## See also

* https://stackoverflow.com/questions/42747183/how-to-render-templates-to-multiple-layouts-in-go
* https://medium.com/@leeprovoost/dealing-with-go-template-errors-at-runtime-1b429e8b854a

## License

The MIT License (MIT), see [LICENSE](LICENSE).

Copyright (c) 2018 Aleksei Kovrizhkin <lekovr+apisite@gmail.com>
