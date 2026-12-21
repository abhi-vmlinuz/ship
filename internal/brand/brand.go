// Package brand holds ship's terminal identity: the logo as colored
// half-blocks (or a plain shade preview) rendered from assets/ship-logo.svg
// by tools/logo.
package brand

import _ "embed"

//go:embed logo.ansi
var ansi string

//go:embed logo.txt
var plain string

// Logo is the colored half-block rendering, for terminals.
func Logo() string { return ansi }

// LogoPlain is the unstyled shade preview, for plain output.
func LogoPlain() string { return plain }
