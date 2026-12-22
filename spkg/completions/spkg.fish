# fish completions for spkg
set -l cmds search info install remove update clean history doctor

function __spkg_available
    set -l word (commandline -ct)
    test -n "$word"; and apt-cache pkgnames -- $word 2>/dev/null
end

function __spkg_installed
    dpkg-query -W -f='${db:Status-Abbrev}\t${Package}\n' 2>/dev/null | string replace -rf '^.i.?\s+' ''
    command -q flatpak; and flatpak list --system --app --columns=application 2>/dev/null
end

complete -c spkg -f
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a search -d "Find packages in every source"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a info -d "Show everything about a package"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a install -d "Install packages"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a remove -d "Remove packages"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a update -d "Update everything, or just some"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a clean -d "Remove unused dependencies"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a history -d "Show past changes"
complete -c spkg -n "not __fish_seen_subcommand_from $cmds" -a doctor -d "Check package management health"

complete -c spkg -n "__fish_seen_subcommand_from install info" -a "(__spkg_available)"
complete -c spkg -n "__fish_seen_subcommand_from remove update" -a "(__spkg_installed)"

complete -c spkg -n "__fish_seen_subcommand_from search info install remove update clean" -l apt -d "Only APT"
complete -c spkg -n "__fish_seen_subcommand_from search info install remove update clean" -l flatpak -d "Only Flatpak"
complete -c spkg -n "__fish_seen_subcommand_from install remove update clean doctor" -s y -l yes -d "Don't ask"
complete -c spkg -n "__fish_seen_subcommand_from install remove update clean" -s n -l dry-run -d "Only show what would happen"
complete -c spkg -n "__fish_seen_subcommand_from install remove update" -l allow-removals -d "With -y, accept extra removals"
complete -c spkg -n "__fish_seen_subcommand_from remove clean" -l purge -d "Delete config files too"
complete -c spkg -n "__fish_seen_subcommand_from update" -l full -d "Include updates that remove packages"
complete -c spkg -n "__fish_seen_subcommand_from search history" -l all -d "Show everything"
complete -c spkg -n "__fish_seen_subcommand_from doctor" -l fix -d "Repair what can be repaired"
complete -c spkg -n "__fish_seen_subcommand_from $cmds" -l json -d "Print JSON"
