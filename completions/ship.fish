# Fish completion for ship

complete -c ship -f

set -l ship_commands onboard add scan ls status doctor version release attach verify update log init completion help
complete -c ship -n "not __fish_seen_subcommand_from $ship_commands" -a "$ship_commands"

function __ship_projects
    ship ls --json 2>/dev/null | string match -ra '"name":"[^"]*"' | string replace -r '.*:"([^"]*)"' '$1'
end

# project name: first argument of commands that take one
for cmd in status version release attach verify log
    complete -c ship -n "__fish_seen_subcommand_from $cmd; and test (count (commandline -opc)) -eq 2; and not __fish_seen_subcommand_from show set" -a "(__ship_projects)"
end

# paths for add/scan
complete -c ship -n "__fish_seen_subcommand_from add scan" -F

complete -c ship -n "__fish_seen_subcommand_from version" -a "show set"
complete -c ship -n "__fish_seen_subcommand_from completion" -a "bash zsh fish"

complete -c ship -n "__fish_seen_subcommand_from onboard" -l json -d "JSON output"

complete -c ship -n "__fish_seen_subcommand_from add" -l name -d "Project name" -r
complete -c ship -n "__fish_seen_subcommand_from add" -l forge -d "Forge" -x -a "github gitlab"

complete -c ship -n "__fish_seen_subcommand_from scan" -l add -d "Register discovered repos"

for cmd in ls status doctor version
    complete -c ship -n "__fish_seen_subcommand_from $cmd" -l json -d "JSON output"
end

complete -c ship -n "__fish_seen_subcommand_from release" -l bump -d "Version bump" -x -a "patch minor major"
complete -c ship -n "__fish_seen_subcommand_from release" -l tag -d "Explicit tag" -r
complete -c ship -n "__fish_seen_subcommand_from release" -l targets -d "Target matrix" -x -a "linux/amd64 linux/arm64"
complete -c ship -n "__fish_seen_subcommand_from release" -l draft -d "Draft release"
complete -c ship -n "__fish_seen_subcommand_from release" -l dry-run -d "Print commands only"
complete -c ship -n "__fish_seen_subcommand_from release" -l yes -d "No prompts"
complete -c ship -n "__fish_seen_subcommand_from release" -l notes-file -d "Release notes file" -r -F
complete -c ship -n "__fish_seen_subcommand_from release" -l resume -d "Resume from journal"
complete -c ship -n "__fish_seen_subcommand_from release" -l publish-only -d "Only upload the release"
complete -c ship -n "__fish_seen_subcommand_from release" -l no-commit -d "Do not commit the version bump"

complete -c ship -n "__fish_seen_subcommand_from attach" -l tag -d "Release tag" -x -a "(git tag --list 2>/dev/null)"
complete -c ship -n "__fish_seen_subcommand_from attach" -l formats -d "Package formats" -x -a "deb rpm xbps"
complete -c ship -n "__fish_seen_subcommand_from attach" -l notes-file -d "Release notes file (edits the description)" -r -F
complete -c ship -n "__fish_seen_subcommand_from attach" -l dry-run -d "Print what would happen"
complete -c ship -n "__fish_seen_subcommand_from attach" -l yes -d "No prompts"

complete -c ship -n "__fish_seen_subcommand_from verify" -l tag -d "Tag to verify" -x -a "(git tag --list 2>/dev/null)"

complete -c ship -n "__fish_seen_subcommand_from update" -l check -d "Check only"
complete -c ship -n "__fish_seen_subcommand_from update" -l yes -d "No prompts"
complete -c ship -n "__fish_seen_subcommand_from update" -l channel -d "Release channel" -x -a "stable beta"
complete -c ship -n "__fish_seen_subcommand_from update" -l rollback -d "Restore previous binary"
complete -c ship -n "__fish_seen_subcommand_from update" -l json -d "JSON output"

complete -c ship -n "__fish_seen_subcommand_from log" -s n -d "Number of entries" -x
complete -c ship -n "__fish_seen_subcommand_from log" -l json -d "JSON output"

complete -c ship -n "__fish_seen_subcommand_from init" -l lang -d "Adapter" -x -a "go rust node python shell generic"

complete -c ship -s h -l help -d "Show help"
complete -c ship -l version -d "Show version"
