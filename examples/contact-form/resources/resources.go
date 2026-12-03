// Package resources embeds the application's views.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var views embed.FS

// Views holds resources/views, compiled into the binary.
var Views, _ = fs.Sub(views, "views")
