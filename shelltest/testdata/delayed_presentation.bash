source @SHELLTEST_QUOTED_INTEGRATION@
PS1='audit> '
fn=$(complete -p alienctl)
[[ $fn =~ -F[[:space:]]+([^[:space:]]+) ]] || exit 1
fn=${BASH_REMATCH[1]}
wrapper() { "$fn" "$@"; printf 'PART1'; sleep 2; printf 'PART2'; }
complete -F wrapper alienctl
@SHELLTEST_BOUNDARY@