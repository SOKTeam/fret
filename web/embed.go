// Package web embarque l'interface SvelteKit compilée (web/build) dans le binaire.
package web

import (
	"embed"
	"io/fs"
)

// build contient au minimum .gitkeep, pour que le binaire compile avant le premier « npm run build ».
//
//go:embed all:build
var build embed.FS

// FS renvoie le contenu de web/build.
func FS() fs.FS {
	sub, err := fs.Sub(build, "build")
	if err != nil {
		panic(err) // impossible : le dossier est embarqué à la compilation
	}
	return sub
}
