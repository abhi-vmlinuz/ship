package completions

import _ "embed"

//go:embed ship.bash
var Bash string

//go:embed ship.fish
var Fish string

//go:embed ship.zsh
var Zsh string
