function fish_greeting --description 'Shows the SuepOS logo in a new terminal window'
    # `set -U fish_greeting` turns this off, `set -U fish_greeting "Hi"` replaces it.
    if set -q fish_greeting
        test -n "$fish_greeting"; and echo $fish_greeting
        return
    end
    set -q KONSOLE_VERSION; and test "$SHLVL" -le 1 -a "$COLUMNS" -ge 90
    and type -q fastfetch; and fastfetch
end
