# Completion integration for @@APP@@.
# Generated code: source this file from current Elvish.
use str

var __completion_@@ID@@_app = @@APP@@
var __completion_@@ID@@_activation = @@ACTIVATION@@
var __completion_@@ID@@_external~ = (external $__completion_@@ID@@_app)

fn __completion_@@ID@@_record_escape {|value|
    var out = ''
    for byte [(str:to-utf8-bytes $value)] {
        var encoded = ''
        if (== $byte 0x5c) {
            set encoded = '\\'
        } elif (== $byte 0x09) {
            set encoded = '\t'
        } elif (== $byte 0x0a) {
            set encoded = '\n'
        } elif (== $byte 0x0d) {
            set encoded = '\r'
        } elif (and (>= $byte 0x20) (<= $byte 0x7e)) {
            set encoded = (str:from-utf8-bytes $byte)
        } else {
            set encoded = (printf '\\x%02X' $byte | slurp)
        }
        set out = (str:join '' [$out $encoded])
    }
    put $out
}

fn __completion_@@ID@@_request {|shell-version cursor-argument cursor-byte @arguments|
    printf "records\n"
    printf "response-encoding\tjson\n"
    printf "shell\telvish\t%s\n" (__completion_@@ID@@_record_escape $shell-version)
    printf "input\tuncertain\t0\t%d\t%d\tobserved-word-bytes\n" $cursor-argument $cursor-byte
    var index = 0
    for argument $arguments {
        printf "word\t%d\t%s\tlexical\n" $index (__completion_@@ID@@_record_escape $argument)
        set index = (+ $index 1)
    }
    printf "matching\tclient\n"
    printf "capability\tdescriptions\n"
    printf "end\n"
}

fn __completion_@@ID@@_bytes {|value|
    str:to-utf8-bytes $value | count
}

fn __completion_@@ID@@_complete {|@all-arguments|
    # Elvish calls argument completers with the command name followed by all
    # arguments, retaining the final empty argument at a completion boundary.
    if (< (count $all-arguments) 2) { return }
    var arguments = $all-arguments[1..]
    var cursor-argument = (- (count $arguments) 1)
    var current = $arguments[-1]
    var cursor-byte = (__completion_@@ID@@_bytes $current)

    var response = [&]
    var had-activation = (has-env $__completion_@@ID@@_activation)
    var old-activation = ''
    if $had-activation { set old-activation = (get-env $__completion_@@ID@@_activation) }
    set-env $__completion_@@ID@@_activation @@ACTIVATION_VALUE@@
    try {
        set response = (__completion_@@ID@@_request @@SHELL_VERSION@@ $cursor-argument $cursor-byte $@arguments |
            $__completion_@@ID@@_external~  2>/dev/null |
            from-json)
    } catch _ {
        return
    } finally {
        if $had-activation {
            set-env $__completion_@@ID@@_activation $old-activation
        } else {
            unset-env $__completion_@@ID@@_activation
        }
    }

    # A semantic completion failure may carry a valid partial result.
    var replace = $response[replace]
    if (!= $replace[argument] $cursor-argument) { return }
    # Elvish exposes decoded arguments but no byte-range replacement primitive.
    # Completion replacement offsets are UTF-8 bytes, so only exact replacement
    # of the current argument is representable without corrupting non-ASCII text.
    if (or (!= $replace[start] 0) (!= $replace[end] $cursor-byte)) { return }

    for item $response[items] {
        var value = $item[value]
        if (has-key $item replacement) {
            if (!= (count $item[replacement]) 1) { continue }
            set value = $item[replacement][0]
        }
        var display = $item[value]
        if (has-key $item display_text) { set display = $item[display_text] }
        if (and (has-key $item description) (!=s $item[description] '')) {
            set display = (str:join '' [$display ' - ' $item[description]])
        }
        var spacing = $item[spacing]
        if (==s $spacing default) { set spacing = $response[spacing] }
        var code-suffix = ''
        if (!=s $spacing no-space) { set code-suffix = ' ' }
        edit:complex-candidate $value &display=$display &code-suffix=$code-suffix
    }
}

if (has-key $edit:completion:arg-completer $__completion_@@ID@@_app) {
    fail (str:join '' ['completion: completion already registered for ' $__completion_@@ID@@_app])
}
set edit:completion:arg-completer[$__completion_@@ID@@_app] = $__completion_@@ID@@_complete~
