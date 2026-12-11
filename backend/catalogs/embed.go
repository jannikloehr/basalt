// Package catalogs embeds the catalog data shipped with grc-tool.
// The BSI files are licensed under CC BY-SA 4.0 (see bsi/README.md).
package catalogs

import "embed"

//go:embed bsi/*.json
var FS embed.FS
