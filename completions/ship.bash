# Bash completion for ship

_ship_completions() {
    local cur prev cmd opts global_opts
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    cmd="${COMP_WORDS[1]}"
    global_opts="-h --help --version"

    case "$prev" in
        --bump)
            COMPREPLY=( $(compgen -W "patch minor major" -- "$cur") ); return 0 ;;
        --targets)
            COMPREPLY=( $(compgen -W "linux/amd64 linux/arm64" -- "$cur") ); return 0 ;;
        --lang)
            COMPREPLY=( $(compgen -W "go rust node python shell generic" -- "$cur") ); return 0 ;;
        --forge)
            COMPREPLY=( $(compgen -W "github gitlab" -- "$cur") ); return 0 ;;
        --formats)
            COMPREPLY=( $(compgen -W "deb rpm xbps" -- "$cur") ); return 0 ;;
        --channel)
            COMPREPLY=( $(compgen -W "stable beta" -- "$cur") ); return 0 ;;
        --tag)
            if [ "$cmd" = verify ] || [ "$cmd" = attach ]; then
                COMPREPLY=( $(compgen -W "$(git tag --list 2>/dev/null)" -- "$cur") )
            fi
            return 0 ;;
        --notes-file)
            COMPREPLY=( $(compgen -f -- "$cur") ); return 0 ;;
    esac

    if [[ "$cur" == -* ]]; then
        case "$cmd" in
            onboard) opts="--json" ;;
            add)     opts="--name --forge" ;;
            scan)    opts="--add" ;;
            ls|status|doctor|version) opts="--json" ;;
            release) opts="--bump --tag --targets --draft --dry-run --yes --notes-file --resume --publish-only --no-commit" ;;
            attach)  opts="--tag --formats --notes-file --dry-run --yes" ;;
            verify)  opts="--tag" ;;
            update)  opts="--check --yes --channel --rollback --json" ;;
            log)     opts="-n --json" ;;
            init)    opts="--lang" ;;
            *)       opts="" ;;
        esac
        COMPREPLY=( $(compgen -W "$opts $global_opts" -- "$cur") )
        return 0
    fi

    if [[ $COMP_CWORD -eq 1 ]]; then
        COMPREPLY=( $(compgen -W "onboard add scan ls status doctor version release attach verify update log init completion help" -- "$cur") )
        return 0
    fi

    case "$cmd" in
        completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") ) ;;
        version)
            COMPREPLY=( $(compgen -W "show set" -- "$cur") ) ;;
        status|release|attach|verify|log)
            COMPREPLY=( $(compgen -W "$(ship ls --json 2>/dev/null | grep -o '"name":"[^"]*"' | cut -d'"' -f4)" -- "$cur") ) ;;
    esac
}

complete -F _ship_completions ship
