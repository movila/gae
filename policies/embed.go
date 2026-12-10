// Package policies embeds the reference GAE policy packs.
package policies

import "embed"

// FS holds every *.rego file (tests included; loaders skip *_test.rego).
//
//go:embed *.rego */*.rego
var FS embed.FS
