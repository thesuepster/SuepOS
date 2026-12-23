function fish_right_prompt --description 'How long the last command took, if it took a while'
    test "$CMD_DURATION" -gt 5000 2>/dev/null; or return
    set -l s (math -s0 $CMD_DURATION / 1000)
    set_color brblack
    if test $s -ge 60
        echo -n (math -s0 $s / 60)'m '(math $s % 60)'s'
    else
        echo -n $s's'
    end
    set_color normal
end
