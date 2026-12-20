# Fish completion for ship

complete -c ship -f

set -l ship_commands add scan ls status doctor version release verify log init completion help
complete -c ship -n "not __fish_seen_subcommand_from $ship_commands" -a "$ship_commands"

complete -c ship -n "__fish_seen_subcommand_from completion" -a "bash zsh fish"
complete -c ship -n "__fish_seen_subcommand_from version" -a "show set"
complete -c ship -n "__fish_seen_subcommand_from status release verify version log" -a "(ship ls --json 2>/dev/null | string match -ra '\"name\":\"[^\"]*\"' | string replace -r '.*:\"([^\"]*)\"' '\$1')"

complete -c ship -l json -d "JSON output"
complete -c ship -l dry-run -d "Print commands only"
complete -c ship -l yes -d "No prompts"
complete -c ship -l draft -d "Draft release"
complete -c ship -l resume -d "Resume from journal"
complete -c ship -l publish-only -d "Only upload the release"
complete -c ship -l no-commit -d "Do not commit the version bump"
complete -c ship -l tag -d "Explicit tag" -x
complete -c ship -l bump -d "Version bump" -x -a "patch minor major"
complete -c ship -l targets -d "Target matrix" -x -a "linux/amd64 linux/arm64"
complete -c ship -s h -l help -d "Show help"
complete -c ship -l version -d "Show version"