__record_complete() {
printf '%s\n%s' "$LBUFFER" "$RBUFFER" > @SHELLTEST_RECORD@
@SHELLTEST_REQUEST_COMMAND@ | env @SHELLTEST_ACTIVATION_NAME@=@SHELLTEST_ACTIVATION_VALUE@ @SHELLTEST_APPLICATION@ >/dev/null
}
zle -N __record_complete
bindkey '^I' __record_complete
