#compdef ship

_ship() {
  local -a commands
  commands=(
    'add:register a repository'
    'scan:discover repositories'
    'ls:list registered projects'
    'status:show project detail'
    'doctor:check the environment'
    'version:show or set the project version'
    'release:build, sign and publish a release'
    'verify:verify a published release'
    'log:release history'
    'init:wire the release convention into a repo'
    'completion:print shell completion'
    'help:show help'
  )
  if (( CURRENT == 2 )); then
    _describe 'command' commands
    return
  fi
  case $words[2] in
    completion)
      _values 'shell' bash zsh fish
      ;;
    version)
      _values 'action' show set
      ;;
    release)
      _arguments \
        '--bump[version bump]:bump:(patch minor major)' \
        '--tag[explicit tag]:tag:' \
        '--targets[target matrix]:targets:' \
        '--draft[draft release]' \
        '--dry-run[print commands only]' \
        '--yes[no prompts]' \
        '--notes-file[release notes file]:file:_files' \
        '--resume[resume from journal]' \
        '--publish-only[only upload the release]' \
        '--no-commit[do not commit the version bump]'
      ;;
    status|verify|log)
      _arguments '*:project:($(ship ls --json 2>/dev/null | grep -o "\"name\":\"[^\"]*\"" | cut -d'"' -f4))'
      ;;
  esac
}

_ship "$@"