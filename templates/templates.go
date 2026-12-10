// Package templates embeds the HTML pages and their shared layouts.
package templates

import "embed"

// FS holds every page (*.gohtml) and layout (layouts/*.gohtml).
//
//go:embed *.gohtml layouts/*.gohtml
var FS embed.FS
