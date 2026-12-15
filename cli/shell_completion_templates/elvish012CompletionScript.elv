# Completion integration for @@APP@@.
# Generated code: source this file from Elvish 0.12.
__completion_@@ID@@_app = @@APP@@
fn __completion_@@ID@@_append_byte [out byte]{
    joins '' [$out (printf '\\x%02X' $byte | slurp)]
}

fn __completion_@@ID@@_record_escape [value]{
    if (==s $value '') { put ''; return }
    out = ''
    for codepoint [(ord $value)] {
        if (<= $codepoint 0x7f) {
            out = (__completion_@@ID@@_append_byte $out $codepoint)
        } elif (<= $codepoint 0x7ff) {
            quotient = (/ (- $codepoint (% $codepoint 64)) 64)
            out = (__completion_@@ID@@_append_byte $out (+ 0xc0 $quotient))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $codepoint 64)))
        } elif (<= $codepoint 0xffff) {
            quotient1 = (/ (- $codepoint (% $codepoint 64)) 64)
            quotient2 = (/ (- $quotient1 (% $quotient1 64)) 64)
            out = (__completion_@@ID@@_append_byte $out (+ 0xe0 $quotient2))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $quotient1 64)))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $codepoint 64)))
        } else {
            quotient1 = (/ (- $codepoint (% $codepoint 64)) 64)
            quotient2 = (/ (- $quotient1 (% $quotient1 64)) 64)
            quotient3 = (/ (- $quotient2 (% $quotient2 64)) 64)
            out = (__completion_@@ID@@_append_byte $out (+ 0xf0 $quotient3))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $quotient2 64)))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $quotient1 64)))
            out = (__completion_@@ID@@_append_byte $out (+ 0x80 (% $codepoint 64)))
        }
    }
    put $out
}

fn __completion_@@ID@@_request [shell-version cursor-argument cursor-byte @arguments]{
    printf 'records\n'
    printf 'response-encoding\tjson\n'
    printf 'shell\telvish\t%s\n' (__completion_@@ID@@_record_escape $shell-version)
    printf 'input\tuncertain\t0\t%d\t%d\tobserved-word-bytes\n' $cursor-argument $cursor-byte
    index = 0
    for argument $arguments {
        printf 'word\t%d\t%s\texpanded\n' $index (__completion_@@ID@@_record_escape $argument)
        index = (+ $index 1)
    }
    printf 'matching\tclient\n'
    printf 'capability\tdescriptions\n'
    printf 'end\n'
}

fn __completion_@@ID@@_bytes [value]{
    if (==s $value '') { put 0; return }
    size = 0
    for codepoint [(ord $value)] {
        if (<= $codepoint 0x7f) { size = (+ $size 1) } elif (<= $codepoint 0x7ff) { size = (+ $size 2) } elif (<= $codepoint 0xffff) { size = (+ $size 3) } else { size = (+ $size 4) }
    }
    put $size
}

fn __completion_@@ID@@_complete [@all-arguments]{
    if (< (count $all-arguments) 2) { return }
    arguments = $all-arguments[1:]
    cursor-argument = (- (count $arguments) 1)
    current = $arguments[-1]
    cursor-byte = (__completion_@@ID@@_bytes $current)

    response = [&]
    had-activation = (has-env @@ACTIVATION@@)
    try {
        external~ = (external $__completion_@@ID@@_app)
        response = (__completion_@@ID@@_request @@SHELL_VERSION@@ $cursor-argument $cursor-byte $@arguments | E:@@ACTIVATION_IDENT@@=@@ACTIVATION_VALUE@@ $external~  2>/dev/null | from-json)
    } except _ {
        return
    } finally {
        if (not $had-activation) { del E:@@ACTIVATION_IDENT@@ }
    }

    replace = $response[replace]
    if (!= $replace[argument] $cursor-argument) { return }
    if (or (!= $replace[start] 0) (!= $replace[end] $cursor-byte)) { return }

    for item $response[items] {
        value = $item[value]
        if (has-key $item replacement) {
            if (!= (count $item[replacement]) 1) { continue }
            value = $item[replacement][0]
        }
        display-suffix = ''
        if (and (has-key $item description) (!=s $item[description] '')) { display-suffix = (joins '' [' - ' $item[description]]) }
        spacing = $item[spacing]
        if (==s $spacing default) { spacing = $response[spacing] }
        code-suffix = ''
        if (!=s $spacing no-space) { code-suffix = ' ' }
        edit:complex-candidate &display-suffix=$display-suffix &code-suffix=$code-suffix $value
    }
}

if (has-key $edit:completion:arg-completer $__completion_@@ID@@_app) {
    fail (printf 'completion: completion already registered for %s' $__completion_@@ID@@_app)
}
edit:completion:arg-completer[$__completion_@@ID@@_app] = $__completion_@@ID@@_complete~
