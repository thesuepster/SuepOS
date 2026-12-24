complete -c suep -f
complete -c suep -n __fish_use_subcommand -a phosphor -d 'Show or change the color mode'
complete -c suep -n __fish_use_subcommand -a version -d 'Show the SuepOS version'
complete -c suep -n __fish_use_subcommand -a help -d 'Show help'
complete -c suep -n '__fish_seen_subcommand_from phosphor' -a 'amber green blue'
complete -c suep -n '__fish_seen_subcommand_from phosphor' -l light -d 'Light desktop'
complete -c suep -n '__fish_seen_subcommand_from phosphor' -l dark -d 'Dark desktop'
complete -c suep -n '__fish_seen_subcommand_from phosphor' -l desktop-only -d 'Leave login and boot alone'
complete -c suep -n '__fish_seen_subcommand_from phosphor' -l own-wallpaper -x -a 'auto keep' -d 'The theme beside a wallpaper of your own'
