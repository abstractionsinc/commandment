source @SHELLTEST_INTEGRATION@
PS1='audit> '
fn=$(complete -p alienctl)
[[ $fn =~ -F[[:space:]]+([^[:space:]]+) ]] || exit 1
fn=${BASH_REMATCH[1]}
marker_wrapper() { printf '%s\0%s' "$COMP_LINE" "$COMP_POINT" > @SHELLTEST_MARKER@; "$fn" "$@"; printf '\033[s@SHELLTEST_CONTROLS@AUDIT-MARGIN\033[r\033[u' >/dev/tty; }
complete -F marker_wrapper alienctl
@SHELLTEST_BOUNDARY@