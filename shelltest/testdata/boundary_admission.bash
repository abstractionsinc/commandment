source @SHELLTEST_INTEGRATION@
PS1='audit> '
fn=$(complete -p alienctl)
[[ $fn =~ -F[[:space:]]+([^[:space:]]+) ]] || exit 1
fn=${BASH_REMATCH[1]}
wrapper() { "$fn" "$@"; printf completed > "$SHELLTEST_BOUNDARY_COMPLETED"; }
complete -F wrapper alienctl
@SHELLTEST_BINDING@