// Package content holds the markdown that ships with the server: the guides
// at /guides. They are embedded so the production image needs no files on disk.
package content

import "embed"

// Guides are content/guides/*.md, each with YAML-style frontmatter.
//
//go:embed guides/*.md
var Guides embed.FS
