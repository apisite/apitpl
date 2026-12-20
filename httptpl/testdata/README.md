# HTTP page fixtures

The [HTTP example](../example_test.go) and [route tests](../httptpl_test.go)
use these templates with `httptpl.Meta`. They exercise index pages, path
parameters, layout selection, redirects and HTTP errors. The example supplies
the task list through the `data` function.

```
├── inc
│   ├── foot.tmpl
│   ├── head.tmpl
│   └── menu.tmpl
├── layout
│   ├── default.tmpl
│   └── wide.tmpl
└── page
    ├── admin
    │   └── index.tmpl
    ├── err.tmpl
    ├── index.tmpl
    ├── my
    │   └── __id
    │       └── hello.tmpl
    ├── page.tmpl
    └── redir.tmpl
```
