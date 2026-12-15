# Completion integration for @@APP@@.
# Generated code: source this file from Fish 3.x or newer.
set -g __completion_@@ID@@_app @@APP@@
set -g __completion_@@ID@@_activation @@ACTIVATION@@

function __completion_@@ID@@_record_escape --argument-names value
    for byte in (printf '%s' "$value" | od -An -v -t x1 | string split ' ' | string match -r '[0-9a-fA-F]{2}')
        set -l upper (string upper "$byte")
        switch $upper
            case 5C
                printf '%s' '\\\\'
            case 09
                printf '%s' '\t'
            case 0A
                printf '%s' '\n'
            case 0D
                printf '%s' '\r'
            case '*'
                set -l decimal (math "0x$upper")
                if test $decimal -ge 32 -a $decimal -le 126
                    printf '%b' "\\x$upper"
                else
                    printf '%s%s' '\x' "$upper"
                end
        end
    end
end

function __completion_@@ID@@_record_decode --argument-names value
    printf '%b\0' "$value"
end

function __completion_@@ID@@_request --argument-names shell_version cursor_argument cursor_byte
    # Each pair is one word and its independently established fidelity.
    set -l arguments $argv[4..-1]
    printf 'records\n'
    printf 'response-encoding\trecords\n'
    printf 'shell\tfish\t%s\n' (__completion_@@ID@@_record_escape "$shell_version")
    printf 'input\tuncertain\t0\t%d\t%d\tobserved-word-bytes\n' $cursor_argument $cursor_byte
    set -l index 0
    for slot in (seq 1 2 (count $arguments))
        set -l value_index (math $slot + 1)
        set -l escaped (__completion_@@ID@@_record_escape "$arguments[$value_index]")
        printf 'word\t%d\t%s\t%s\n' $index "$escaped" $arguments[$slot]
        set index (math $index + 1)
    end
    printf 'matching\tclient\n'
    printf 'capability\tdescriptions\n'
    printf 'end\n'
end

function __completion_@@ID@@_complete
    set -l major (string split -m 1 . $version)[1]
    string match -qr '^[0-9]+$' -- $major; or return 0
    test $major -ge 3; or return 0

    # Native token observation is newline-framed on both supported bands.
    # A newline in the lexical value is not an additional native token. Keep
    # the source observation intact until the framing premise is established.
    set -l source (begin; commandline -p; printf '\0'; end | string split0)
    string match -qr '^[^\n]*\n$' -- "$source"; or return 0
    # Fish can replace a whole native token, not an arbitrary mid-token range.
    set -l raw_current (commandline -t)
    set -l raw_prefix (commandline -ct)
    test "$raw_current" = "$raw_prefix"; or return 0

    set -l prior
    set -l all
    if test $major -ge 4
        set prior (commandline -cp --tokens-raw)
        set all (commandline -p --tokens-raw)
    else
        # Fish 3 has no raw-token interface. Native unescape establishes
        # newline-free lexical framing; its output is never sent as argv.
        if string match -qr '[\\\\]' -- "$source"
            set -l body (string replace -r '\n$' '' -- "$source")
            set -l proved false
            for close in '' "'" '"'
                set -l decoded (begin; string unescape -- "$body$close"; printf '\0'; end | string split0)
                if test -n "$decoded"
                    string match -qr '^[^\n]*\n$' -- "$decoded"; or return 0
                    set proved true
                end
            end
            test "$proved" = true; or return 0
        end
        set prior (commandline -cpo)
        set all (commandline -po)
    end
    test (count $prior) -ge 1; or return 0
    test (count $all) -ge 1; or return 0
    for index in (seq (count $prior))
        set -q all[$index]; or return 0
        test "$prior[$index]" = "$all[$index]"; or return 0
    end
    set -e prior[1]
    set -e all[1]
    set -l cursor_argument (count $prior)
    set -l current_index (math $cursor_argument + 1)
    set -l current ''
    set -l current_fidelity lexical
    if test $major -ge 4
        set current_fidelity expanded
    end
    if test -n "$raw_current"
        set -q all[$current_index]; or return 0
        if test $major -ge 4
            test "$all[$current_index]" = "$raw_current"; or return 0
            # Only the actual current-token observation authorizes the edit.
            # Multiple output lines do not establish argument boundaries.
            set -l observed (begin; commandline -tx; printf '\0'; end | string split0)
            string match -qr '^[^\n]*\n$' -- "$observed"; or return 0
            set -l parts (string split \n -- "$observed")
            set current "$parts[1]"
        else
            set current $all[$current_index]
        end
    end
    set -l words
    for index in (seq (count $all))
        if test $index -eq $current_index
            set -a words $current_fidelity "$current"
            if test -n "$raw_current"
                continue
            end
        end
        set -l token $all[$index]
        # An ambiguous transformed observation of another token does not
        # invalidate the current token. Retain its native lexical source
        # without inventing transformed values or argv cardinality.
        if test $major -ge 4
            set -l observed (begin; commandline --input="completion-observation $token" -tx; printf '\0'; end | string split0)
            if string match -qr '^[^\n]*\n$' -- "$observed"
                set -l parts (string split \n -- "$observed")
                set -a words expanded "$parts[1]"
                continue
            end
        end
        set -a words lexical "$token"
    end
    if test -z "$raw_current"; and test $current_index -gt (count $all)
        set -a words $current_fidelity ''
    end
    set -l cursor_byte (printf '%s' "$current" | wc -c | string trim)

    set -l response (
        __completion_@@ID@@_request $version $cursor_argument $cursor_byte $words |
            env "$__completion_@@ID@@_activation=@@ACTIVATION_VALUE@@" \
                "$__completion_@@ID@@_app" 2>/dev/null
    )
    or return 0

    set -l failed true
    set -l saw_end false
    set -l replace_argument -1
    set -l replace_start 0
    set -l replace_end 0
    set -l item_value
    set -l item_description
    set -l item_replacement_present
    set -l item_replacement
    set -l item_replacement_count
    set -l item_spacing
    set -l result_spacing default

    for line in $response
        set -l fields (string split \t -- "$line")
        set -l tag $fields[1]
        switch $tag
            case result
                set failed $fields[2]
            case replace
                set replace_argument $fields[2]
                set replace_start $fields[3]
                set replace_end $fields[4]
            case item
                set -l slot (math $fields[2] + 1)
                set item_value[$slot] (__completion_@@ID@@_record_decode "$fields[3]" | string split0)
                set item_replacement_present[$slot] $fields[4]
                set item_description[$slot] ''
                set item_spacing[$slot] $fields[5]
            case item-description
                set -l slot (math $fields[2] + 1)
                set item_description[$slot] (__completion_@@ID@@_record_decode "$fields[3]" | string split0)
            case spacing
                set result_spacing $fields[2]
            case item-replacement
                set -l slot (math $fields[2] + 1)
                set item_replacement_count[$slot] (math 0$item_replacement_count[$slot] + 1)
                if test $fields[3] -eq 0
                    set item_replacement[$slot] (__completion_@@ID@@_record_decode "$fields[4]" | string split0)
                end
            case end
                set saw_end true
        end
    end

    # A semantic completion failure may carry a valid partial result.
    test "$saw_end" = true; or return 0
    test "$replace_argument" -eq "$cursor_argument"; or return 0
    # Fish owns quoting and insertion. Its completion API does not expose a
    # general in-token byte-range replacement primitive, so only the exact
    # current-token range can be represented truthfully here.
    set -l current_bytes (printf '%s' "$current" | wc -c | string trim)
    test "$replace_start" -eq 0 -a "$replace_end" -eq "$current_bytes"; or return 0

    for slot in (seq (count $item_value))
        set -q item_value[$slot]; or continue
        set -l value $item_value[$slot]
        if test "$item_replacement_present[$slot]" = true
            test "0$item_replacement_count[$slot]" -eq 1; or continue
            set value $item_replacement[$slot]
        end
        # Fish's dynamic completion wire is newline-delimited with tab-delimited
        # descriptions. Values containing those delimiters are not representable
        # on this API surface; omit them rather than changing candidate text.
        string match -qr '[\t\r\n]' -- "$value"; and continue

        # Fish owns spacing after accepted dynamic candidates and exposes no
        # per-candidate suffix control here. Only Completion's client-default
        # spacing is therefore representable without silently changing intent.
        set -l spacing $item_spacing[$slot]
        test "$spacing" = default; and set spacing $result_spacing
        test "$spacing" = default; or continue

        set -l description $item_description[$slot]
        if string match -qr '[\t\r\n]' -- "$description"
            set description ''
        end
        if test -n "$description"
            printf '%s\t%s\n' "$value" "$description"
        else
            printf '%s\n' "$value"
        end
    end
end

complete -c @@APP@@ -f -k -a '(__completion_@@ID@@_complete)'
