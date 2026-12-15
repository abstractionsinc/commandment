__external_complete() {
    local request response kind index value replacement spacing
    request=$'@REQUEST@'
    response=$(printf '%s' "$request" | env @ENVIRONMENT@=@VALUE@ @HELPER@)
    COMPREPLY=()
    while IFS=$'\t' read -r kind index value replacement spacing; do
        if [[ $kind == item ]]; then COMPREPLY+=("$value"); fi
    done <<< "$response"
}
complete -F __external_complete -- @APPLICATION@
