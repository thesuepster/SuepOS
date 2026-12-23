function fish_prompt --description 'SuepOS prompt'
    set -l last $status
    set -l mark '■'
    fish_is_root_user; and set mark '#'
    # The square is the accent color, or red after something failed.
    if test $last -ne 0
        set_color red
    else
        set_color --bold
    end
    echo -n "$mark "
    set_color normal
    if set -q SSH_TTY
        set_color brblack
        echo -n "$USER@"(prompt_hostname)' '
    end
    set_color normal
    echo -n (prompt_pwd)
    set_color brblack
    echo -n (fish_git_prompt)
    set_color --bold
    echo -n ' > '
    set_color normal
end
