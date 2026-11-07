package queue

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNameBytes = 200 // marge sous la limite de 255 octets des systèmes de fichiers courants

// windowsReserved sont des noms interdits sous Windows, même avec une extension.
var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SafeName transforme un nom proposé par un serveur ou une URL en nom de fichier sûr :
// ni séparateur de dossier, ni caractère de contrôle, ni nom caché ou réservé, longueur bornée.
// Renvoie "" s'il ne reste rien d'utilisable.
func SafeName(name string) string {
	name = strings.ToValidUTF8(name, "")
	// Un serveur peut renvoyer un chemin complet : ne garder que la dernière partie.
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r): // contrôles et caractères invisibles (RTL…)
			return -1
		case strings.ContainsRune(`<>:"|?*`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.TrimLeft(name, ".") // pas de fichier caché, ni « . » / « .. »
	name = strings.TrimRight(name, ". ")

	if name == "" {
		return ""
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if windowsReserved[base] {
		name = "_" + name
	}
	return truncateName(name, maxNameBytes)
}

// truncateName coupe name à max octets en conservant l'extension et des caractères UTF-8 entiers.
func truncateName(name string, maxBytes int) string {
	if len(name) <= maxBytes {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	stem := name[:len(name)-len(ext)]
	limit := maxBytes - len(ext)
	for len(stem) > limit {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return strings.TrimRight(stem, ". ") + ext
}

var errBadSubdir = errors.New("dossier de l'entrepôt invalide")

// SafeSubdir nettoie un sous-dossier de l'entrepôt saisi par l'utilisateur (« séries/doc »).
// Chaque partie est nettoyée comme un nom de fichier ; « .. » et les chemins absolus sont refusés :
// un envoi ne peut jamais sortir de l'entrepôt.
func SafeSubdir(subdir string) (string, error) {
	subdir = strings.TrimSpace(strings.ReplaceAll(subdir, `\`, "/"))
	if subdir == "" {
		return "", nil
	}
	if strings.HasPrefix(subdir, "/") {
		return "", errBadSubdir
	}
	var parts []string
	for _, p := range strings.Split(subdir, "/") {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", errBadSubdir
		}
		clean := SafeName(p)
		if clean == "" {
			return "", errBadSubdir
		}
		parts = append(parts, clean)
	}
	if len(parts) > 8 {
		return "", errBadSubdir
	}
	return strings.Join(parts, "/"), nil
}

// within vérifie que path est bien à l'intérieur de root (défense en profondeur après SafeName/SafeSubdir).
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
