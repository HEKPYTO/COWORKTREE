package cli

import (
	"fmt"
	"io"
)

const bashCompletion = `_git_coworktree() {
    local cur subIdx=1
    cur="${COMP_WORDS[COMP_CWORD]}"
    if [[ "${COMP_WORDS[0]}" == "git" && "${COMP_WORDS[1]}" == "coworktree" ]]; then
        subIdx=2
    fi
    if [[ $COMP_CWORD -eq $subIdx ]]; then
        COMPREPLY=( $(compgen -W "add completion doctor list prune claude-worktree-create" -- "$cur") )
        return
    fi
    case "${COMP_WORDS[subIdx]}" in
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
    local offset=0
    if [[ $words[1] == git && $words[2] == coworktree ]]; then
        offset=1
    fi
    local -a subcommands
    subcommands=(add completion doctor list prune claude-worktree-create)
    if (( CURRENT == 2 + offset )); then
        _describe "command" subcommands
        return
    fi
    case $words[$((2 + offset))] in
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
# Install in fish completions/ for direct git-coworktree completion.
# Also source from conf.d or config.fish so git coworktree dispatch rules load at startup.
function __git_coworktree_tokens
    set -l tokens (commandline -poc)
    test "$tokens[1]" = git; and test "$tokens[2]" = coworktree
end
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
complete -c git -n "__git_coworktree_tokens; and not __fish_seen_subcommand_from add completion doctor list prune claude-worktree-create" -a "add completion doctor list prune claude-worktree-create"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -s b -x -d "Branch name"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -s B -x -d "Force-create branch"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -s f -l force -d "Force"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -l detach -d "Detach HEAD"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -l strict -d "Require reflink"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from add" -l no-fast-index -d "Disable fast index"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from list" -l sizes -d "Show sizes"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from prune" -l dry-run -d "Dry run"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from prune" -l merged -d "Merged branches only"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from prune" -l older-than -x -d "Older than duration"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from prune" -l max-size -x -d "Maximum size in bytes"
complete -c git -n "__git_coworktree_tokens; and __fish_seen_subcommand_from completion" -a "bash zsh fish"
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
