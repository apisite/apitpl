# Page rendering fixtures

The [rendering example](../example_execute_test.go) and the [custom HTTP
handler](../example_http_test.go) share these templates. The nested page
sets a title only if the handler has not supplied one. The default layout
uses an include. The simple layout also works when includes are disabled.

```
├── includes
│   ├── inc.html
│   └── subdir1
│       └── inc.html
├── layouts
│   ├── default.html
│   └── simple.html
└── pages
    ├── page.html
    └── subdir3
        └── page.html
```
