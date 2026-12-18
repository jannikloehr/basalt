// Package catalogs embeds the catalog data shipped with grc-tool.
// The BSI files are licensed under CC BY-SA 4.0 (see bsi/README.md);
// eu/ contains summaries of EU legal acts (see eu/README.md).
package catalogs

import "embed"

//go:embed bsi/*.json eu/*.json owasp/*.json
var FS embed.FS

// Vorlagen are templates shipped with Grisma (Grisma-Archiv with a
// "vorlage" block), offered under "Aus Vorlage". See vorlagen/README.md.
//
//go:embed vorlagen
var Vorlagen embed.FS
