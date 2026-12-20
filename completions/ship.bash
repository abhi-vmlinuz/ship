# Bash completion for ship

_ship_completions() {
    local cur prev commands projects
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    commands="add scan ls status doctor version release verify log init completion help"

    case "${prev}" in
        completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "${cur}") )
            return 0
            ;;
        version)
            COMPREPLY=( $(compgen -W "show set" -- "${cur}") )
            return 0
            ;;
        --bump)
            COMPREPLY=( $(compgen -W "patch minor major" -- "${cur}") )
            return 0
            ;;
        --targets)
            COMPREPLY=( $(compgen -W "linux/amd64 linux/arm64" -- "${cur}") )
            return 0
            ;;
        --notes-file)
            COMPREPLY=( $(compgen -f -- "${cur}") )
            return 0
            ;;
    esac

    if [[ "${cur}" == -* ]]; then
        COMPREPLY=( $(compgen -W "--json --dry-run --yes --draft --resume --publish-only --no-commit --tag --bump --targets --notes-file --name --forge --add --lang --version --help" -- "${cur}") )
        return 0
    fi

    if [[ ${COMP_CWORD} -eq 1 ]]; then
        COMPREPLY=( $(compgen -W "${commands}" -- "${cur}") )
        return 0
    fi

    case "${COMP_WORDS[1]}" in
        status|release|verify|version)
            projects=$(ship ls --json 2>/dev/null | grep -o '"name":"[^"]*"' | cut -d'"' -f4)
            COMPREPLY=( $(compgen -W "${projects}" -- "${cur}") )
            return 0
            ;;
    esac
}

complete -F _ship_completions ship