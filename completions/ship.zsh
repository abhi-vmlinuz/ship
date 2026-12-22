#compdef ship

_ship_projects() {
  local -a projects
  projects=(${(f)"$(ship ls --json 2>/dev/null | grep -o '"name":"[^"]*"' | cut -d'"' -f4)"})
  _describe -t projects 'project' projects
}

_ship() {
  local -a commands
  commands=(
    'onboard:create the signing key and global config (one-time)'
    'add:register a repository'
    'scan:discover repositories'
    'ls:list registered projects'
    'status:show project detail'
    'doctor:check the environment'
    'version:show or set the project version'
    'release:build, sign and publish a release'
    'attach:add package formats to an existing release'
    'verify:verify a published release'
    'update:check for or install a newer ship'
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
    onboard)
      _arguments '--json[json output]' ;;
    add)
      _arguments '--name[project name]:name:' '--forge[forge]:forge:(github gitlab)' '1:path:_files -/' ;;
    scan)
      _arguments '--add[register discovered repos]' '1:dir:_files -/' ;;
    ls|status|doctor)
      _arguments '--json[json output]' ;;
    version)
      _arguments '1:project:_ship_projects' '2:action:(show set)' ;;
    release)
      _arguments         '--bump[bump]:bump:(patch minor major)'         '--tag[tag]:tag:'         '--targets[targets]:targets:(linux/amd64 linux/arm64)'         '--draft[draft release]'         '--dry-run[dry run]'         '--yes[no prompts]'         '--notes-file[release notes]:file:_files'         '--resume[resume from journal]'         '--publish-only[publish only]'         '--no-commit[no commit]'         '1:project:_ship_projects' ;;
    attach)
      _arguments '--tag[tag]:tag:($(git tag --list 2>/dev/null))' '--formats[formats]:formats:(deb rpm xbps)' '--notes-file[release notes file]:file:_files' '--dry-run[dry run]' '--yes[no prompts]' '1:project:_ship_projects' ;;
    verify)
      _arguments '--tag[tag]:tag:($(git tag --list 2>/dev/null))' '1:project:_ship_projects' ;;
    update)
      _arguments '--check[check only]' '--yes[no prompts]' '--channel[channel]:(stable beta)' '--rollback[restore previous binary]' '--json[json output]' ;;
    log)
      _arguments '-n[entries]:n:' '--json[json output]' '1:project:_ship_projects' ;;
    init)
      _arguments '--lang[adapter]:(go rust node python shell generic)' ;;
    completion)
      _values 'shell' bash zsh fish ;;
  esac
}

_ship "$@"
