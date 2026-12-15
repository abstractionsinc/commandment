source @SHELLTEST_INTEGRATION@
PS1='audit> '
set +m
@SHELLTEST_SAME_EXECUTABLE@ </dev/null >/dev/null 2>&1 &
same=$!
set -m
@SHELLTEST_SEPARATE_EXECUTABLE@ </dev/null >/dev/null 2>&1 &
job=$!
while [ ! -f @SHELLTEST_SAME_READY@ ] || [ ! -f @SHELLTEST_SEPARATE_READY@ ]; do sleep .01; done
printf '%s %s %s' "$$" "$same" "$job" > @SHELLTEST_RECORD@
@SHELLTEST_BOUNDARY@