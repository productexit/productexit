// Package content holds the markdown that ships with the server: the guides
// at /guides and the category-page intros at /c/<category>. They are embedded
// so the production image needs no files on disk.
package content

import "embed"

// Guides are content/guides/*.md, each with YAML-style frontmatter.
//
//go:embed guides/*.md
var Guides embed.FS

// CategoryIntros are content/categories/<category>.md: the default intro for
// each category page, plain text with a blank line between paragraphs.
// service.LoadCategoryIntros reads them; startup fills only intros no admin has written.
//
//go:embed categories/*.md
var CategoryIntros embed.FS
