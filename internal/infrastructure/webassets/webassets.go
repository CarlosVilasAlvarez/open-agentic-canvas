// Package webassets holds the browser bundles that `make web` builds from web/src.
package webassets

import (
	"embed"
	"io/fs"
)

// all: keeps .gitkeep, so the package compiles before anything has been built.
//
//go:embed all:dist
var dist embed.FS

func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		// Only an invalid path makes fs.Sub fail, and "dist" is a constant.
		panic(err)
	}
	return files
}
