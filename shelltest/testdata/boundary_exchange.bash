source @SHELLTEST_INTEGRATION@
PS1='audit> '
fn=$(complete -p alienctl)
[[ $fn =~ -F[[:space:]]+([^[:space:]]+) ]] || exit 1
fn=${BASH_REMATCH[1]}
wrapper() { "$fn" "$@"; printf '\r\033[2Kaudit> alienctl remote '; sleep @SHELLTEST_DELAY@; COMPREPLY=(); "$fn" "$@"; printf '%s' "${COMPREPLY[*]}" > @SHELLTEST_MARKER@; }
complete -F wrapper alienctl
@SHELLTEST_BOUNDARY@