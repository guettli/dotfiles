# Your own settings belong in ~/.bashrc.local (or ~/.config/shell/local.sh for
# bash and zsh). dotfiles never touches those files. Lines which installers
# (conda, nvm, sdkman, ...) append to this file are moved to ~/.bashrc.local
# by the next `dotfiles apply`.

# System wide settings (Fedora, RHEL. Debian and Ubuntu read
# /etc/bash.bashrc without help; macOS's /etc/profile reads /etc/bashrc in
# login shells, which Terminal starts.)
if [ -f /etc/bashrc ] && ! { [[ $OSTYPE == darwin* ]] && shopt -q login_shell; }; then
    source /etc/bashrc
fi

# Source common configuration
if [[ -f "$HOME/.config/shell/common.sh" ]]; then
    source "$HOME/.config/shell/common.sh"
fi

if [[ $- == *i* ]]; then
    # Bash completion (from the system package: apt install bash-completion;
    # macOS: Homebrew's bash-completion for bash 3.2, bash-completion@2 for
    # bash 4.2 and newer)
    # (_filedir: 1.x has no _init_completion.)
    if ! declare -F _init_completion >/dev/null && ! declare -F _filedir >/dev/null; then
        if [ -f /usr/share/bash-completion/bash_completion ]; then
            source /usr/share/bash-completion/bash_completion
        elif [ -f /etc/bash_completion ]; then
            source /etc/bash_completion
        elif [[ $OSTYPE == darwin* ]]; then
            # Apple Silicon, Intel.
            __dotfiles_brew_completion() {
                local prefix
                for prefix in /opt/homebrew /usr/local; do
                    if [ "${BASH_VERSINFO[0]}" -ge 5 ] || { [ "${BASH_VERSINFO[0]}" -eq 4 ] && [ "${BASH_VERSINFO[1]}" -ge 2 ]; }; then
                        if [ -f "$prefix/etc/profile.d/bash_completion.sh" ]; then
                            source "$prefix/etc/profile.d/bash_completion.sh"
                            return
                        fi
                    fi
                    if [ -f "$prefix/etc/bash_completion" ]; then
                        source "$prefix/etc/bash_completion"
                        return
                    fi
                done
            }
            __dotfiles_brew_completion
            unset -f __dotfiles_brew_completion
        fi
    fi

    # Keep the history of all open terminals; Atuin (Ctrl-R) searches it.
    shopt -s histappend checkwinsize
    HISTSIZE=10000
    HISTFILESIZE=20000
    HISTCONTROL=ignoreboth

    # FZF Support
    if command -v fzf >/dev/null; then
        eval "$(fzf --bash)"

        # `fzf --bash` binds Ctrl-R to fzf's own history search, overwriting the
        # binding Atuin installed in ~/.config/shell/common.sh. Atuin is the
        # better history search, so hand Ctrl-R back to it (atuin-bind is
        # defined by `atuin init bash`; Zsh never loads fzf's key bindings).
        if declare -F atuin-bind >/dev/null; then
            atuin-bind -m emacs '\C-r' atuin-search-emacs
            atuin-bind -m vi-insert '\C-r' atuin-search-viins
        fi

        # Previews for `**<TAB>` completion
        _fzf_comprun() {
            local command=$1
            shift

            case "$command" in
                cd) if command -v eza >/dev/null; then
                        fzf --preview 'eza --tree --color=always {} | head -200' "$@"
                    else
                        fzf --preview 'ls -la {}' "$@"
                    fi ;;
                export | unset) fzf --preview "eval 'echo \$'{}" "$@" ;;
                ssh) fzf --preview 'dig {}' "$@" ;;
                *) fzf --preview 'bat -n --color=always {}' "$@" ;;
            esac
        }
    fi

    # kubectl completion, loaded eagerly: the `k` alias is completed by
    # __start_kubectl, and bash-completion's lazy loader never loads kubectl's
    # script for `k`. Generating it is slow (~150ms), so source the copy that
    # `dotfiles apply` caches. Missing (kubectl installed after the last
    # apply)? `dotfiles doctor` says so; `dotfiles apply` creates it.
    if [[ -s "$HOME/.cache/dotfiles/completions/kubectl.bash" ]] && command -v kubectl >/dev/null; then
        source "$HOME/.cache/dotfiles/completions/kubectl.bash"
        complete -o default -F __start_kubectl k
    fi

    # Interactive Tab Menu (Roughly the same as Zsh menu select)
    bind 'set show-all-if-ambiguous on'
    bind 'set menu-complete-display-prefix on'
    bind 'set colored-stats on'
    bind 'TAB:menu-complete'
    bind '"\e[Z": menu-complete-backward' # Shift-Tab cycles backward

    # Smart Matching
    bind 'set completion-ignore-case on' # Ignore case
    bind 'set mark-directories on'       # Add / to directories
    bind 'set visible-stats on'          # Append file type indicators
fi

# Your own settings (not managed by dotfiles).
if [ -f "$HOME/.bashrc.local" ]; then
    source "$HOME/.bashrc.local"
fi
