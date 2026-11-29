// Package grafuria embeds the files of the web interface into the
// executable, so Grafuria can be distributed as a single file (plus the
// graphs/ and scripts/ folders, which users edit).
package grafuria

import (
	"embed"
	"io/fs"
)

//go:embed src/grafuria/webui/static
var static embed.FS

//go:embed docs
var docs embed.FS

// Static returns the page files (index.html, app.js, vendor/...).
func Static() fs.FS {
	sub, err := fs.Sub(static, "src/grafuria/webui/static")
	if err != nil {
		panic(err) // the path is fixed at compile time
	}
	return sub
}

// Docs returns the documentation (tutorial and its images).
func Docs() fs.FS {
	sub, err := fs.Sub(docs, "docs")
	if err != nil {
		panic(err)
	}
	return sub
}
