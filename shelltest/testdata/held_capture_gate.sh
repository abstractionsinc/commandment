printf '%s' "$(tty)" > @RECORD@
while [ ! -f @PERMIT@ ]; do sleep .01; done
