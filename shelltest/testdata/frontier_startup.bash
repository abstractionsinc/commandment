source @SHELLTEST_INTEGRATION@
while [ ! -f @SHELLTEST_PERMIT@ ]; do sleep .01; done
PS1='audit> '
@SHELLTEST_BOUNDARY@