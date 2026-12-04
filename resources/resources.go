package resources

import (
	"embed"
	"io/fs"
)

//go:embed views lang
var files embed.FS

var Views, _ = fs.Sub(files, "views")

// Lang holds the translation files, <locale>.json, keyed by English identifiers. They are the
// interim translation mechanism until the localisation ADR (ADR-0011 §4).
var Lang, _ = fs.Sub(files, "lang")
