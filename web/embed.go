// Package web embeds the desktop UI into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:index.html all:css all:js all:vendor
var content embed.FS

func FS() fs.FS { return content }
