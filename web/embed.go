// Package web embeds the compiled SvelteKit UI (web/build) into the binary.
package web

import (
	"embed"
	"io/fs"
)

// build always holds at least .gitkeep, so the binary compiles before the first "npm run build".
//
//go:embed all:build
var build embed.FS

// FS returns the content of web/build.
func FS() fs.FS {
	sub, err := fs.Sub(build, "build")
	if err != nil {
		panic(err) // impossible: the directory is embedded at compile time
	}
	return sub
}
