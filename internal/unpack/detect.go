// Package unpack déballe les archives livrées : ZIP, RAR (dont RAR5 et multi-volumes) et 7z
// (dont volumes .001), en bibliothèques Go pures.
package unpack

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Kind est le format d'une archive.
type Kind string

const (
	KindZIP Kind = "zip"
	KindRAR Kind = "rar"
	Kind7z  Kind = "7z"
)

// Set est une archive, éventuellement découpée en volumes.
type Set struct {
	Kind    Kind
	Name    string   // nom commun, pour l'affichage (« film » pour film.part1.rar…)
	First   string   // premier volume, celui qu'on ouvre
	Volumes []string // tous les volumes, dans l'ordre
}

var (
	rarPartRe  = regexp.MustCompile(`(?i)^(.+)\.part0*(\d+)\.rar$`)
	rarOldRe   = regexp.MustCompile(`(?i)^(.+)\.(?:rar|r(\d{2}))$`)
	sevenVolRe = regexp.MustCompile(`(?i)^(.+\.7z)\.(\d{3})$`)
	sevenRe    = regexp.MustCompile(`(?i)^(.+)\.7z$`)
	zipRe      = regexp.MustCompile(`(?i)^(.+)\.zip$`)
)

type vol struct {
	name string
	n    int
}

// Detect regroupe des noms de fichiers en archives. Les fichiers qui ne sont pas des archives sont ignorés.
func Detect(names []string) []Set {
	groups := map[string]*struct {
		kind Kind
		name string
		vols []vol
	}{}
	add := func(key string, kind Kind, name, file string, n int) {
		g, ok := groups[key]
		if !ok {
			g = &struct {
				kind Kind
				name string
				vols []vol
			}{kind: kind, name: name}
			groups[key] = g
		}
		g.vols = append(g.vols, vol{file, n})
	}

	for _, f := range names {
		switch {
		case rarPartRe.MatchString(f):
			m := rarPartRe.FindStringSubmatch(f)
			n, _ := strconv.Atoi(m[2])
			add("rar:"+strings.ToLower(m[1]), KindRAR, m[1], f, n)
		case rarOldRe.MatchString(f):
			// Ancien nommage : film.rar, film.r00, film.r01…
			m := rarOldRe.FindStringSubmatch(f)
			n := 0
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
				n++
			}
			add("rarold:"+strings.ToLower(m[1]), KindRAR, m[1], f, n)
		case sevenVolRe.MatchString(f):
			m := sevenVolRe.FindStringSubmatch(f)
			n, _ := strconv.Atoi(m[2])
			add("7z:"+strings.ToLower(m[1]), Kind7z, strings.TrimSuffix(m[1], ".7z"), f, n)
		case sevenRe.MatchString(f):
			m := sevenRe.FindStringSubmatch(f)
			add("7z:"+strings.ToLower(f), Kind7z, m[1], f, 1)
		case zipRe.MatchString(f):
			m := zipRe.FindStringSubmatch(f)
			add("zip:"+strings.ToLower(f), KindZIP, m[1], f, 1)
		}
	}

	out := make([]Set, 0, len(groups))
	for _, g := range groups {
		sort.Slice(g.vols, func(i, j int) bool { return g.vols[i].n < g.vols[j].n })
		s := Set{Kind: g.kind, Name: g.name, First: g.vols[0].name}
		for _, v := range g.vols {
			s.Volumes = append(s.Volumes, v.name)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].First < out[j].First })
	return out
}
