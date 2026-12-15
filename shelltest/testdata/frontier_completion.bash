peer_complete() { printf %s "$$" > @SHELLTEST_TAB@; while [ ! -f @SHELLTEST_DONE@ ]; do sleep .01; done; if [ "$(cat @SHELLTEST_DONE@)" = exit ]; then exit 42; fi; COMPREPLY=(remote); }
complete -F peer_complete -- @SHELLTEST_APPLICATION@
