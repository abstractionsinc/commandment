if [ "$1" = --version ]; then
@SHELLTEST_HELD_EXECUTABLE@ </dev/null >/dev/null 2>&1 &
member=$!
while [ ! -f @SHELLTEST_HELD_READY@ ]; do sleep .01; done
printf '%s' "$member" > @SHELLTEST_RECORD@
while [ ! -f @SHELLTEST_PERMIT@ ]; do sleep .01; done
fi
exec @SHELLTEST_BASH@ "$@"
