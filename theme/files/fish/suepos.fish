# SuepOS colors for fish. They name the terminal's own colors instead of fixed
# ones, so they follow the phosphor mode. Your own settings win.
status is-interactive; or exit
function __suepos_color
    set -qU $argv[1]; or set -g $argv
end
__suepos_color fish_color_normal normal
__suepos_color fish_color_command --bold
__suepos_color fish_color_keyword --bold
__suepos_color fish_color_param normal
__suepos_color fish_color_option normal
__suepos_color fish_color_quote yellow
__suepos_color fish_color_redirection cyan
__suepos_color fish_color_end cyan
__suepos_color fish_color_operator cyan
__suepos_color fish_color_escape magenta
__suepos_color fish_color_error red
__suepos_color fish_color_comment brblack
__suepos_color fish_color_autosuggestion brblack
__suepos_color fish_color_valid_path --underline
__suepos_color fish_color_selection --reverse
__suepos_color fish_color_search_match --reverse
__suepos_color fish_pager_color_prefix --bold
__suepos_color fish_pager_color_completion normal
__suepos_color fish_pager_color_description brblack
__suepos_color fish_pager_color_progress brblack
__suepos_color fish_pager_color_selected_background --reverse
functions -e __suepos_color
