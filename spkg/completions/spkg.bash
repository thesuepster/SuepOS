# bash completions for spkg
_spkg() {
  local cur="${COMP_WORDS[COMP_CWORD]}" cmd="${COMP_WORDS[1]:-}"
  if [[ $COMP_CWORD == 1 ]]; then
    mapfile -t COMPREPLY < <(compgen -W "search info install remove update clean history undo snap doctor" -- "$cur")
  elif [[ $cur == -* ]]; then
    mapfile -t COMPREPLY < <(compgen -W "--apt --flatpak --yes --dry-run --allow-removals --purge --full --all --fix --json" -- "$cur")
  else
    case "$cmd" in
      install|info) [[ -n $cur ]] && mapfile -t COMPREPLY < <(apt-cache pkgnames -- "$cur" 2>/dev/null) ;;
      snap) mapfile -t COMPREPLY < <(compgen -W "new pin unpin delete" -- "$cur") ;;
      remove|update) mapfile -t COMPREPLY < <(compgen -W "$(dpkg-query -W -f='${Package}\n' 2>/dev/null; flatpak list --system --app --columns=application 2>/dev/null)" -- "$cur") ;;
    esac
  fi
}
complete -F _spkg spkg
