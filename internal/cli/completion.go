package cli

import (
	"fmt"
	"io"
)

const bashCompletion = `_git_coworktree() {
    local cur
    cur="${COMP_WORDS[COMP_CWORD]}"
    if [[ $COMP_CWORD -eq 2 ]]; then
        COMPREPLY=( $(compgen -W "add completion doctor list prune claude-worktree-create" -- "$cur") )
        return
    fi
    case "${COMP_WORDS[2]}" in
        add)
            COMPREPLY=( $(compgen -W "-b -B --detach -f --force --strict --no-fast-index --" -- "$cur") )
            ;;
        list)
            COMPREPLY=( $(compgen -W "--sizes" -- "$cur") )
            ;;
            prune)
            COMPREPLY=( $(compgen -W "--dry-run --merged --older-than --max-size" -- "$cur") )
            ;;
        completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") )
            ;;
    esac
}
complete -F _git_coworktree git-coworktree
`

const zshCompletion = `#compdef git-coworktree
_git_coworktree() {
    local -a subcommands
    subcommands=(add completion doctor list prune claude-worktree-create)
    if (( CURRENT == 3 )); then
        _describe "command" subcommands
        return
    fi
    case $words[3] in
        add)
            _arguments '-b[branch]:branch:' '-B[force-create branch]:branch:' '--detach' '-f[force]' '--force[force]' '--strict' '--no-fast-index' '--' '*:path:'
            ;;
        list)
            _arguments '--sizes'
            ;;
        prune)
            _arguments '--dry-run' '--merged' '--older-than[duration]:duration:' '--max-size[bytes]:bytes:'
            ;;
        completion)
            _values "shell" bash zsh fish
            ;;
    esac
}
_git_coworktree "$@"
`

const fishCompletion = `complete -c git-coworktree -f
complete -c git-coworktree -n "__fish_use_subcommand" -a "add completion doctor list prune claude-worktree-create"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -s b -x -d "Branch name"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -s B -x -d "Force-create branch"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -s f -l force -d "Force"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -l detach -d "Detach HEAD"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -l strict -d "Require reflink"
complete -c git-coworktree -n "__fish_seen_subcommand_from add" -l no-fast-index -d "Disable fast index"
complete -c git-coworktree -n "__fish_seen_subcommand_from list" -l sizes -d "Show sizes"
complete -c git-coworktree -n "__fish_seen_subcommand_from prune" -l dry-run -d "Dry run"
complete -c git-coworktree -n "__fish_seen_subcommand_from prune" -l merged -d "Merged branches only"
complete -c git-coworktree -n "__fish_seen_subcommand_from prune" -l older-than -x -d "Older than duration"
complete -c git-coworktree -n "__fish_seen_subcommand_from prune" -l max-size -x -d "Maximum size in bytes"
complete -c git-coworktree -n "__fish_seen_subcommand_from completion" -a "bash zsh fish"
`

func runCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: git coworktree completion bash|zsh|fish")
		return 2
	}
	switch args[1] {
	case "bash":
		fmt.Fprint(stdout, bashCompletion)
		return 0
	case "zsh":
		fmt.Fprint(stdout, zshCompletion)
		return 0
	case "fish":
		fmt.Fprint(stdout, fishCompletion)
		return 0
	}
	fmt.Fprintln(stderr, "usage: git coworktree completion bash|zsh|fish")
	return 2
}
