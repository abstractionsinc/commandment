zmodload zsh/zle
bindkey -e
PROMPT='p> '
RPROMPT='1234'
ZLE_RPROMPT_INDENT=0
__redraw_right() {
  if [[ -n $BUFFER && $RPROMPT == 1234 ]]; then
    RPROMPT=5678
    zle reset-prompt
  fi
}
zle -N zle-line-pre-redraw __redraw_right
__shelltest_boundary() { "$SHELLTEST_BOUNDARY_HELPER" }
zle -N __shelltest_boundary
bindkey '^]' __shelltest_boundary
source @SHELLTEST_INTEGRATION@
