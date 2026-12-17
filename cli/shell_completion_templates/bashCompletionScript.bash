# Completion integration for @@APP@@.
# Generated code: source this file from Bash 3.2 or newer.
__completion_@@ID@@_app=@@APP@@
__completion_@@ID@@_activation=@@ACTIVATION@@

__completion_@@ID@@_record_escape() {
    local value=$1 out='' char hex code i
    local LC_ALL=C
    for ((i = 0; i < ${#value}; i++)); do
        char=${value:i:1}
        case $char in
            $'\\') out+='\\' ;;
            $'\t') out+='\t' ;;
            $'\n') out+='\n' ;;
            $'\r') out+='\r' ;;
            *)
                printf -v code '%d' "'$char"
                if ((code >= 32 && code <= 126)); then
                    out+=$char
                else
                    printf -v hex '%02X' "$((code & 255))"
                    out+="\\x$hex"
                fi
                ;;
        esac
    done
    printf '%s' "$out"
}

__completion_@@ID@@_request() {
    local shell_version=$1 cursor_argument=$2 cursor_byte=$3
    shift 3
    local index=0 argument
    printf 'records\n'
    printf 'response-encoding\trecords\n'
    printf 'shell\tbash\t%s\n' "$(__completion_@@ID@@_record_escape "$shell_version")"
    printf 'input\tuncertain\t0\t%d\t%d\tobserved-word-bytes\n' "$cursor_argument" "$cursor_byte"
    for argument in "$@"; do
        printf 'word\t%d\t%s\tlexical\n' "$index" "$(__completion_@@ID@@_record_escape "$argument")"
        ((index++))
    done
    printf 'matching\tprefix\n'
    printf 'native-capability\tpaths\n'
    printf 'native-capability\tfiles\n'
    printf 'native-capability\tdirectories\n'
    printf 'native-capability\tfile-extensions\n'
    printf 'native-capability\tdirectory-root\n'
    printf 'native-capability\texecutables\n'
    printf 'native-capability\tusers\n'
    printf 'native-capability\thosts\n'
    printf 'native-capability\tenvironment-variables\n'
    printf 'end\n'
}

# Capture only Bash's own programmable-completion observation. COMP_WORDS is
# Readline/editor state, not execution argv: COMP_WORDBREAKS may split one
# eventual argument into multiple observed words. Never reconstruct argv by
# parsing COMP_LINE; preserve value and topology uncertainty explicitly.
__completion_@@ID@@_context() {
    local -i cword=${COMP_CWORD:-0}
    ((cword >= 1 && cword < ${#COMP_WORDS[@]})) || return 1

    __completion_@@ID@@_args=("${COMP_WORDS[@]:1}")
    __completion_@@ID@@_cursor_argument=$((cword - 1))
    __completion_@@ID@@_current=${COMP_WORDS[cword]-}

    # Match the native prefix and the entire lexical observed word to the
    # host's cursor boundary. Neither word breaks nor quotes grant decoded
    # argument identity. Decline an ambiguous or absent correspondence.
    local current_prefix=${1-} before_point
    local point=$COMP_POINT
    # Bash 4.3 changed COMP_POINT from bytes to characters. Convert in
    # the host locale before switching to byte indexing for the record.
    if ((BASH_VERSINFO[0] > 4 || (BASH_VERSINFO[0] == 4 && BASH_VERSINFO[1] >= 3))); then
        ((point >= 0 && point <= ${#COMP_LINE})) || return 1
        before_point=${COMP_LINE:0:point}
        local LC_ALL=C
        point=${#before_point}
    fi
    local LC_ALL=C
    ((point >= 0 && point <= ${#COMP_LINE})) || return 1
    local current=$__completion_@@ID@@_current
    local cursor offset start matches=0 prefix_length=${#current_prefix}
    for ((offset = 0; offset + prefix_length <= ${#current}; offset++)); do
        [[ ${current:offset:prefix_length} == "$current_prefix" ]] || continue
        cursor=$((offset + prefix_length))
        start=$((point - cursor))
        ((start >= 0)) || continue
        [[ ${COMP_LINE:start:${#current}} == "$current" ]] || continue
        ((matches++))
        ((matches == 1)) || return 1
        __completion_@@ID@@_cursor_byte=$cursor
        __completion_@@ID@@_readline_start_byte=$offset
    done
    ((matches == 1)) || return 1
    __completion_@@ID@@_has_suffix=false
    __completion_@@ID@@_next_character=''
    if ((point < ${#COMP_LINE})); then
        __completion_@@ID@@_has_suffix=true
        __completion_@@ID@@_next_character=${COMP_LINE:point:1}
    fi
}

# Candidate bytes and host lexical expansion anchors have different owners.
# Use native quoting wherever it faithfully represents the literal. Otherwise
# use an alternative host spelling only in an established simple fragment.
__completion_@@ID@@_candidate() {
    local value=$1 anchor=${2-} raw_ok=true encoded=''
    local LC_ALL=$native_locale
    local body=$value
    [[ -z $anchor ]] || body=${value:${#anchor}}
    if [[ -z $value && $quote_context == unquoted ]]; then raw_ok=false; fi
    if [[ $quote_context == single ]]; then
        [[ $fullquote == true || $body != *"'"* ]] || raw_ok=false
    elif [[ $quote_context == ansi ]]; then
        # ANSI-C quote bodies decode backslash escapes; native fullquote does
        # not establish a literal result in this context.
        raw_ok=false
    elif [[ $quote_context == double ]]; then
        [[ $body != *'$'* && $body != *'`'* && $body != *'!'* ]] || raw_ok=false
        if [[ $fullquote == false && ( $body == *'"'* || $body == *'\'* ) ]]; then raw_ok=false; fi
    else
        if [[ $body == *'$'* || $body == *'`'* || $body == '~'* || $body == '#'* || $body == *'!'* ]]; then raw_ok=false; fi
        if [[ $fullquote == false && $body == *[![:alnum:]_./+=:-]* ]]; then raw_ok=false; fi
        local control_body=${body//$'\t'/}
        control_body=${control_body//$'\n'/}
        if [[ $fullquote == true && $control_body == *[[:cntrl:]]* ]]; then raw_ok=false; fi
    fi
    if [[ -n $anchor && $body == *[![:alnum:]_./+=:-]* ]]; then raw_ok=false; fi
    case $quote_context in
        unquoted)
            # The exact anchor belongs to the user's native input. It is
            # not evaluated or converted to a literal semantic value.
            printf -v encoded '%q' "$body"
            # Keep a simple literal prefix outside ANSI-C quoting. A control
            # byte in one candidate must not hide a common ordinary prefix.
            if [[ $encoded == "\$'"* ]]; then
                local leading=${body%%[![:alnum:]_./+=:-]*}
                if [[ -n $leading ]]; then
                    printf -v encoded '%q' "${body:${#leading}}"
                    encoded=$leading$encoded
                fi
            fi
            encoded=$anchor$encoded
            ;;
        single)
            [[ -z $anchor ]] || return 1
            encoded=${body//\'/\'\\\'\'}
            ;;
        ansi)
            [[ -z $anchor ]] || return 1
            encoded=${body//\\/\\\\}
            encoded=${encoded//\'/\\\'}
            ;;
        double)
            encoded=${body//\\/\\\\}
            encoded=${encoded//\"/\\\"}
            encoded=${encoded//\$/\\\$}
            encoded=${encoded//\`/\\\`}
            # History expansion runs before parsing; a backslash before !
            # inside double quotes does not encode a literal exclamation.
            # Close, quote the literal, and restore the existing context.
            encoded=${encoded//\!/\"\'\!\'\"}
            encoded=$anchor$encoded
            ;;
        *) return 1 ;;
    esac
    # Native fullquote may insert a closing quote before the retained suffix.
    # In a bounded open-quote fragment, retain the existing quote context.
    if [[ $has_suffix == true && ( $quote_context == single || $quote_context == double ) ]]; then
        raw_ok=false
    fi
    [[ $raw_ok == true ]] || all_raw=false
    COMPREPLY+=("$value")
    literal_reply+=("$encoded")
    return 0
}

# Only preserve a simple expansion anchor actually observed in the seed and
# returned by native enumeration. No shell source is evaluated here.
__completion_@@ID@@_native_candidate() {
    local kind=$1 candidate=$2 prefix=$3 suffix=$4 anchor=''
    if [[ $kind == paths || $kind == files || $kind == directories || $kind == executables ]]; then
        if [[ -z $prefix && $quote_context != single && $native_seed =~ ^(~[a-zA-Z0-9_-]*/|\$[a-zA-Z_][a-zA-Z_0-9]*/|\$\{[a-zA-Z_][a-zA-Z_0-9]*\}/) ]]; then
            local observed=${BASH_REMATCH[0]}
            if [[ $candidate == "$observed"* && ( $quote_context == unquoted || $observed == '$'* ) ]]; then
                anchor=$observed
            fi
        fi
    fi
    __completion_@@ID@@_candidate "$prefix$candidate$suffix" "$anchor" || return 0
    case $kind in
        directories) native_open=true ;;
        paths|files)
            if [[ -n $anchor ]]; then
                # Native enumeration, not shell expansion or a stat of the
                # lexical anchor, establishes the actual directory class.
                local directory
                for directory in "${native_directories[@]}"; do
                    [[ $directory != "$candidate" ]] || native_open=true
                done
            else
                [[ -e $candidate && ! -d $candidate ]] || native_open=true
            fi
            ;;
    esac
}

# Enumerate native matches into the caller's generated array. The host owns
# matching and ordering. Legacy compgen writes lines, which are not candidate
# boundaries: a legal native name may itself contain a newline. Reserve a
# suffix absent from the matching population, and let compgen exclude any
# colliding name at enumeration time. This needs no evaluation of shell source.
__completion_@@ID@@_enumerate() {
    local seed=$1
    shift
    generated=()
    if ((BASH_VERSINFO[0] > 5 || (BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 3))); then
        compgen -V generated "$@" -- "$seed" || true
        return 0
    fi
    local marker=$'\034' line candidate=''
    while (compgen "$@" -X "!*$marker*" -- "$seed" >/dev/null); do
        marker+=$marker
    done
    while IFS= read -r line; do
        candidate+=$line
        if [[ $line == *"$marker" ]]; then
            generated+=("${candidate%"$marker"}")
            candidate=''
        else
            candidate+=$'\n'
        fi
    done < <(compgen "$@" -X "*$marker*" -S "$marker" -- "$seed")
}

__completion_@@ID@@_native() {
    local kind=$1 seed=$2 prefix=$3 suffix=$4 root=$5 candidate literal_anchor=false
    shift 5
    local extension eligible root_prefix=''
    local -a extensions=("$@")
    if [[ -n $root ]]; then
        # A restricted directory root accepts literal relative seeds only.
        case $seed in /*|~*|'$'*) return 0 ;; esac
        case /$seed/ in */../*) return 0 ;; esac
        root_prefix=${root%/}/
        [[ $root_prefix == /* ]] || root_prefix=./$root_prefix
        seed=$root_prefix$seed
    fi
    local -a generated=() native_directories=()
    # Quoting can make an otherwise expandable leading spelling literal.
    # Ask the native filesystem enumerator for the literal relative path.
    case $kind in
        paths|files|directories)
            if [[ ( $quote_context == single && $seed == '$'* ) || ( $quote_context != unquoted && $seed == '~'* ) ]]; then
                seed=./$seed
                literal_anchor=true
            fi
            ;;
    esac
    if [[ ( $kind == paths || $kind == files ) && ( $seed == '~'* || $seed == '$'* ) ]]; then
        __completion_@@ID@@_enumerate "$seed" -d
        native_directories=("${generated[@]}")
    fi
    case $kind in
        paths|files) __completion_@@ID@@_enumerate "$seed" -f ;;
        directories) __completion_@@ID@@_enumerate "$seed" -d ;;
        executables) __completion_@@ID@@_enumerate "$seed" -c ;;
        users) __completion_@@ID@@_enumerate "$seed" -u ;;
        hosts) __completion_@@ID@@_enumerate "$seed" -A hostname ;;
        environment-variables) __completion_@@ID@@_enumerate "$seed" -v ;;
        *) return 0 ;;
    esac
    for candidate in "${generated[@]}"; do
        if [[ -n $root_prefix ]]; then
            [[ $candidate == "$root_prefix"* ]] || continue
            candidate=${candidate#"$root_prefix"}
        fi
        if ((${#extensions[@]} > 0)); then
            eligible=false
            # Preserve native directory navigation and literal file suffixes.
            if [[ -d $candidate ]]; then eligible=true; fi
            for extension in "${extensions[@]}"; do
                [[ $candidate != *"$extension" ]] || eligible=true
            done
            for directory in "${native_directories[@]}"; do
                [[ $directory != "$candidate" ]] || eligible=true
            done
            [[ $eligible == true ]] || continue
        fi
        if [[ $literal_anchor == true ]]; then
            [[ $candidate == ./* ]] || continue
            candidate=${candidate:2}
            [[ -e $candidate || -L $candidate ]] || continue
        fi
        __completion_@@ID@@_native_candidate "$kind" "$candidate" "$prefix" "$suffix"
    done
}

# Assign the caller's local effect. All candidates use the same editor facts.
__completion_@@ID@@_spacing_effect() {
    local requested=$1 has_suffix=$2 next_character=$3 supports_nospace=$4 inside_word=$5
    effect=natural
    case $requested in
        default) ;;
        append-space) [[ $has_suffix == false || ( $inside_word == false && $next_character == ' ' ) ]] || return 1 ;;
        no-space)
            if [[ $has_suffix == false ]]; then
                [[ $supports_nospace == true ]] || return 1
                effect=suppress
            fi
            ;;
        *) return 1 ;;
    esac
}

__completion_@@ID@@_complete() {
    __completion_@@ID@@_context "${2-}" || return 0
    local -a completion_args=("${__completion_@@ID@@_args[@]}")
    local cursor_argument=$__completion_@@ID@@_cursor_argument
    local cursor_byte=$__completion_@@ID@@_cursor_byte
    local readline_start_byte=$__completion_@@ID@@_readline_start_byte
    local current=$__completion_@@ID@@_current
    local has_suffix=$__completion_@@ID@@_has_suffix next_character=$__completion_@@ID@@_next_character
    local native_locale=${LC_ALL-}
    local LC_ALL=C
    local inside_word=false
    ((cursor_byte < ${#current})) && inside_word=true

    local response status
    response=$(
        __completion_@@ID@@_request "$BASH_VERSION" "$cursor_argument" "$cursor_byte" "${completion_args[@]}" |
            env "$__completion_@@ID@@_activation=@@ACTIVATION_VALUE@@" \
                "$__completion_@@ID@@_app" 2>/dev/null
    )
    status=$?
    ((status == 0)) || return 0

    local replace_argument=-1 replace_start=0 replace_end=0 result_spacing=default
    local -a item_value item_replacement_present item_replacement item_replacement_count item_spacing native_kind native_directory native_extension_owner native_extension
    local line tag decoded
    local -a fields
    local item_index replacement_index native_index
    local saw_end=false

    while IFS= read -r line; do
        local split=${line//$'\t'/$'\034'}
        IFS=$'\034' read -r -a fields <<< "$split"
        tag=${fields[0]-}
        case $tag in
            replace)
                replace_argument=${fields[1]:--1}
                replace_start=${fields[2]:-0}
                replace_end=${fields[3]:-0}
                ;;
            item)
                item_index=${fields[1]-}
                [[ $item_index =~ ^[0-9]+$ ]] || continue
                printf -v decoded '%b' "${fields[2]-}"
                item_value[item_index]=$decoded
                item_replacement_present[item_index]=${fields[3]-false}
                item_spacing[item_index]=${fields[4]-default}
                ;;
            item-replacement)
                item_index=${fields[1]-}
                replacement_index=${fields[2]-}
                [[ $item_index =~ ^[0-9]+$ && $replacement_index =~ ^[0-9]+$ ]] || continue
                if [[ -z ${item_replacement_count[item_index]+x} ]]; then
                    item_replacement_count[item_index]=0
                fi
                ((item_replacement_count[item_index]++))
                if ((replacement_index == 0)); then
                    printf -v decoded '%b' "${fields[3]-}"
                    item_replacement[item_index]=$decoded
                fi
                ;;
            spacing)
                result_spacing=${fields[1]-default}
                ;;
            native)
                native_index=${fields[1]-}
                [[ $native_index =~ ^[0-9]+$ ]] || continue
                native_kind[native_index]=${fields[2]-}
                ;;
            native-extension)
                native_index=${fields[1]-}
                [[ $native_index =~ ^[0-9]+$ ]] || continue
                printf -v decoded '%b' "${fields[2]-}"
                native_extension_owner+=("$native_index")
                native_extension+=("$decoded")
                ;;
            native-directory)
                native_index=${fields[1]-}
                [[ $native_index =~ ^[0-9]+$ ]] || continue
                printf -v decoded '%b' "${fields[2]-}"
                native_directory[native_index]=$decoded
                ;;
            end)
                saw_end=true
                ;;
        esac
    done <<< "$response"

    # A semantic completion failure may carry a valid partial result. The process
    # transport succeeded, so project any canonical items that were returned.
    [[ $saw_end == true ]] || return 0
    [[ $replace_argument == "$cursor_argument" ]] || return 0
    ((replace_start >= 0 && replace_end >= replace_start && replace_end <= cursor_byte && cursor_byte <= ${#current})) || return 0
    # An opening quote is editor syntax, not part of a native pathname.
    # For a whole native-only edit, retain the opener Readline owns.
    if ((replace_start < readline_start_byte)); then
        if ((replace_start == 0 && readline_start_byte == 1 && replace_end >= 1 && ${#item_value[@]} == 0 && ${#native_kind[@]} > 0)) && [[ ${current:0:1} == "'" || ${current:0:1} == '"' ]]; then
            replace_start=1
        else
            return 0
        fi
    fi

    # Readline replaces only its current fragment up to COMP_POINT and keeps the
    # suffix after the cursor. Recompose from that fragment boundary; content
    # before it (for example --flag= when = is in COMP_WORDBREAKS) remains in
    # the line and must not be duplicated in COMPREPLY.
    local prefix=${current:readline_start_byte:replace_start-readline_start_byte}
    local suffix=${current:replace_end:cursor_byte-replace_end}
    local value spacing index count effect suppress_space=false
    local -a literal_reply=() natural_items=()
    local all_raw=true fullquote=false
    if ((BASH_VERSINFO[0] > 5 || (BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 3))); then
        fullquote=true
    fi
    # Only bounded lexical fragments qualify for alternate quoting. Native
    # matching and quote closure remain owned by Readline. Do not reconstruct
    # argv or parse arbitrary source to infer a quote state.
    local quote_context=unknown preceding=${current:0:readline_start_byte}
    local fragment=${current:readline_start_byte:cursor_byte-readline_start_byte}
    local quote_prefix=$preceding
    local escaped_fragment='^([[:alnum:]_./+=:@,-]|\\[[:print:]])*\\?$'
    # Readline's native directory edit can close a simple quoted path before
    # its slash. Recognize just that spelling, not a general quoted word.
    local quoted_path="^'([[:alnum:]_./+=: -]+)'(/[[:alnum:]_./+=:-]*)$"
    local variable_path='^\$(\{[a-zA-Z_][a-zA-Z_0-9]*\}|[a-zA-Z_][a-zA-Z_0-9]*)/[[:alnum:]_./+=: -]*$'
    local double_quoted_path='^"([[:alnum:]_./+=: -]+)"(/[[:alnum:]_./+=:-]*)$'
    LC_ALL=$native_locale
    # An opening delimiter may follow a literal word fragment. Admit only
    # bounded literal prefixes; arbitrary expansions cannot establish quote state.
    if [[ $preceding == *"$'" ]]; then
        quote_prefix=${preceding:0:${#preceding}-2}
        if [[ $quote_prefix != *[!a-zA-Z0-9_./+=:@,-]* && $fragment != *"'"* && $fragment != *'\'* ]]; then
            quote_context=ansi
        fi
    elif [[ $preceding == *'"' ]]; then
        quote_prefix=${preceding:0:${#preceding}-1}
        if [[ $quote_prefix != *[!a-zA-Z0-9_./+=:@,-]* && $fragment != *'"'* && $fragment != *'\'* && $fragment != *'`'* ]] && [[ $fragment != *'$'* || $fragment =~ $variable_path ]]; then
            quote_context=double
        fi
    elif [[ $preceding == *"'" ]]; then
        quote_prefix=${preceding:0:${#preceding}-1}
        if [[ $quote_prefix != *[!a-zA-Z0-9_./+=:@,-]* && $fragment != *"'"* ]]; then
            quote_context=single
        fi
    elif [[ $preceding != *[!a-zA-Z0-9_./+=:@,-]* ]]; then
        if [[ ( $fragment != *'"'* && $fragment != *"'"* && $fragment != *'\'* && $fragment != *[[:space:]]* ) || $fragment =~ $escaped_fragment || $fragment =~ $quoted_path || $fragment =~ $double_quoted_path ]]; then
            quote_context=unquoted
        fi
    fi
    LC_ALL=C
    [[ $quote_context != unknown ]] || return 0
    # Recomposition of a preserved lexical prefix/suffix is safe only for
    # simple literal bytes. Native input coordinates cannot prove a decoded
    # rewrite across complex unchanged syntax.
    LC_ALL=$native_locale
    [[ $prefix != *[![:alnum:]_./+=:@,-]* && $suffix != *[![:alnum:]_./+=:@,-]* ]] || return 0
    LC_ALL=C
    local supports_nospace=false
    ((BASH_VERSINFO[0] >= 4)) && supports_nospace=true
    COMPREPLY=()
    for ((index = 0; index < ${#item_value[@]}; index++)); do
        [[ -n ${item_value[index]+x} ]] || continue
        value=${item_value[index]}
        if [[ ${item_replacement_present[index]-false} == true ]]; then
            count=${item_replacement_count[index]-0}
            ((count == 1)) || continue
            value=${item_replacement[index]-}
        fi
        spacing=${item_spacing[index]-default}
        [[ $spacing == default ]] && spacing=$result_spacing
        __completion_@@ID@@_spacing_effect "$spacing" "$has_suffix" "$next_character" "$supports_nospace" "$inside_word" || continue
        __completion_@@ID@@_candidate "$prefix$value$suffix" || continue
        if [[ $effect == suppress ]]; then
            suppress_space=true
        else
            natural_items+=("$((${#COMPREPLY[@]} - 1))")
        fi
    done

    local kind native_spacing=$result_spacing native_seed=${current:replace_start:replace_end-replace_start}
    # A bounded literal pathname spelling is not execution argv. Normalize
    # only the two forms Readline produces for an ordinary space in a path.
    # Other escape forms do not establish a native enumeration seed.
    local native_seed_ok=true
    LC_ALL=$native_locale
    if [[ $quote_context == unquoted ]]; then
        if [[ $native_seed =~ $quoted_path || $native_seed =~ $double_quoted_path ]]; then
            native_seed=${BASH_REMATCH[1]}${BASH_REMATCH[2]}
        elif [[ $native_seed == *'\'* ]]; then
            local space_seed=${native_seed//\\ / }
            if [[ $space_seed != *[![:alnum:]_./+=:\ -]* ]]; then
                native_seed=$space_seed
            else
                native_seed_ok=false
            fi
        fi
    fi
    LC_ALL=C
    local before_native=${#COMPREPLY[@]} native_open=false native_paths_only=true
    # For an explicit native policy, establish individual host feasibility
    # before enumeration. Default is a host choice over the actual population.
    if [[ $native_seed_ok == true ]] && __completion_@@ID@@_spacing_effect "$native_spacing" "$has_suffix" "$next_character" "$supports_nospace" "$inside_word"; then
        for native_index in "${!native_kind[@]}"; do
            kind=${native_kind[native_index]}
            local prior_native=${#COMPREPLY[@]} extension_index
            local -a extensions=()
            for extension_index in "${!native_extension_owner[@]}"; do
                if [[ ${native_extension_owner[extension_index]} == "$native_index" ]]; then
                    extensions+=("${native_extension[extension_index]}")
                fi
            done
            __completion_@@ID@@_native "$kind" "$native_seed" "$prefix" "$suffix" "${native_directory[native_index]-}" "${extensions[@]}"
            if ((${#COMPREPLY[@]} > prior_native)); then
                case $kind in paths|files|directories) ;; *) native_paths_only=false ;; esac
            fi
        done
        if ((${#COMPREPLY[@]} > before_native)); then
            if [[ $native_spacing == default && $supports_nospace == true && $has_suffix == false ]]; then
                # Retain the established native-only open edit; for mixed
                # populations, regular files and nonpath names may use the
                # natural editor mode. A directory or unknown path must not
                # be closed merely to accommodate an ordinary candidate.
                if ((before_native == 0 || ${#natural_items[@]} == 0)) || [[ $native_open == true ]]; then
                    effect=suppress
                fi
            fi
            if [[ $effect == suppress ]]; then
                suppress_space=true
            else
                for ((index = before_native; index < ${#COMPREPLY[@]}; index++)); do
                    natural_items+=("$index")
                done
            fi
        fi
    fi
    # Readline's spacing option applies to the whole population. At a
    # bounded unquoted word end, literal encoding can represent a separator
    # for individual candidates while suppressing the global append. In an
    # open quote, Readline's own quote closure follows the candidate bytes;
    # the same technique would put a second opening quote after the separator.
    if [[ $suppress_space == true ]] && ((${#natural_items[@]} > 0)); then
        if [[ $quote_context == unquoted && $has_suffix == false ]]; then
            for index in "${natural_items[@]}"; do literal_reply[index]+=' '; done
            all_raw=false
        elif [[ $has_suffix == false ]]; then
            # Preserve literal values under shared no-space when independent
            # separator effects cannot be expressed after quote closure.
            :
        else
            COMPREPLY=()
            return 0
        fi
    fi
    # Native filename quoting is sufficient for simple literal paths,
    # including spaces, when the whole population has native path ownership.
    # It must not reinterpret semantic values or expansion anchors.
    local filenames=false
    if [[ $native_paths_only == true && $native_open == true && $native_spacing == default && $supports_nospace == true && $has_suffix == false && -z $prefix && -z $suffix && $quote_context != ansi ]] && ((before_native == 0 && ${#COMPREPLY[@]} > 0)); then
        LC_ALL=$native_locale
        filenames=true
        for value in "${COMPREPLY[@]}"; do
            if [[ $value == *[![:alnum:]_./+=:\ -]* ]]; then
                filenames=false
                break
            fi
        done
        LC_ALL=C
    fi
    if [[ $filenames == true ]]; then
        compopt -o filenames 2>/dev/null || { COMPREPLY=(); return 0; }
    elif [[ $all_raw == false ]]; then
        COMPREPLY=("${literal_reply[@]}")
        if [[ $fullquote == true ]]; then
            compopt +o fullquote 2>/dev/null || { COMPREPLY=(); return 0; }
        fi
    fi
    if [[ $suppress_space == true ]]; then
        compopt -o nospace 2>/dev/null || { COMPREPLY=(); return 0; }
    fi
    if ((BASH_VERSINFO[0] > 4 || (BASH_VERSINFO[0] == 4 && BASH_VERSINFO[1] >= 4))); then
        compopt -o nosort 2>/dev/null || true
    fi
    return 0
}

# Bash 3.2 is the practical floor. Newer completion options are enabled only
# when the running shell actually provides them. Bash 5.3's fullquote mode is
# strictly stronger for arbitrary candidate values; older supported releases
# retain Bash's native programmable-completion quoting behavior.
if ((BASH_VERSINFO[0] > 5 || (BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 3))); then
    complete -o fullquote -F __completion_@@ID@@_complete -- @@APP@@
else
    complete -F __completion_@@ID@@_complete -- @@APP@@
fi
