# Completion integration for @@APP@@.
# Generated code: source this file from Nushell 0.108 or newer.
# The canonical process request remains the Completion Records codec. Nushell
# decodes the canonical JSON response so structured candidate text never becomes
# shell source or an ad-hoc line protocol.
def __completion_@@ID@@_record_escape [value: string] {
    let hex = ($value | encode hex)
    mut out = ""
    let length = ($hex | str length)
    if $length == 0 { return $out }
    for offset in (0..2..($length - 2)) {
        let pair = ($hex | str substring $offset..($offset + 1))
        let byte = ($pair | into int --radix 16)
        $out = ($out + (match $byte {
            0x5c => "\\\\"
            0x09 => "\\t"
            0x0a => "\\n"
            0x0d => "\\r"
            _ if $byte >= 0x20 and $byte <= 0x7e => ($pair | decode hex | decode utf-8)
            _ => ("\\x" + $pair)
        }))
    }
    $out
}

def __completion_@@ID@@_request [shell_version: string, arguments: list<string>, cursor_argument: int, cursor_byte: int] {
    mut lines = ["records" "response-encoding\tjson"]
    $lines = ($lines | append $"shell\tnushell\t(__completion_@@ID@@_record_escape $shell_version)")
    $lines = ($lines | append $"input\tprefix-exact\t($cursor_argument)\t($cursor_argument)\t($cursor_byte)\tobserved-word-bytes")
    for item in ($arguments | enumerate) {
        let fidelity = if $item.index < $cursor_argument { "exact" } else { "lexical" }
        $lines = ($lines | append $"word\t($item.index)\t(__completion_@@ID@@_record_escape $item.item)\t($fidelity)")
    }
    $lines = ($lines | append "matching\tvalue-prefix")
    $lines = ($lines | append "capability\tdescriptions")
    $lines = ($lines | append "end")
    ($lines | str join (char newline)) + (char newline)
}

def __completion_@@ID@@_complete [spans: list<string>] {
    try {
        if ($spans | is-empty) or (($spans | first) != @@APP@@) { error make {msg: "completion completion owner mismatch"} }
        let shell_version = (version | get version)
        mut arguments = ($spans | skip 1)
        if ($arguments | is-empty) { $arguments = [""] }
        if (($arguments | last) == " ") {
            $arguments = ($arguments | drop 1 | append "")
        }
        let cursor_argument = (($arguments | length) - 1)
        let current = ($arguments | last)
        let cursor_byte = ($current | str length --utf-8-bytes)
        let request = (__completion_@@ID@@_request $shell_version $arguments $cursor_argument $cursor_byte)

        let process = (with-env { @@ACTIVATION@@: @@ACTIVATION_VALUE@@ } {
            $request | @@MODERN_TRANSPORT_INVOCATION@@ | complete
        })
        if $process.exit_code != 0 { error make {msg: "completion completion transport failed"} }
        let parsed = ($process.stdout | from json)
        # A semantic completion failure may carry a valid partial result.
        let replace = $parsed.replace
        let replace_argument = $replace.argument
        let replace_start = $replace.start
        let replace_end = $replace.end
        if $replace_argument != $cursor_argument { error make {msg: "completion completion replacement argument mismatch"} }
        if $replace_start < 0 or $replace_end < $replace_start or $replace_end > $cursor_byte { error make {msg: "completion completion replacement range invalid"} }
        let result_spacing = $parsed.spacing
        let items = $parsed.items

        let prefix = ($current | str substring --utf-8-bytes 0..<($replace_start))
        let suffix = ($current | str substring --utf-8-bytes ($replace_end)..)
        mut completions = []
        for item in $items {
            mut value = $item.value
            let replacement = (try { $item.replacement } catch { null })
            if $replacement != null {
                if ($replacement | length) != 1 { continue }
                $value = ($replacement | first)
            }
            let item_spacing = $item.spacing
            let spacing = if $item_spacing == "default" { $result_spacing } else { $item_spacing }
            # Nushell's custom-completion record has no per-candidate spacing/suffix
            # control. Preserve only client-default spacing rather than changing an
            # explicit Completion append/no-space request.
            if $spacing != "default" { continue }
            $value = $prefix + $value + $suffix
            let item_description = (try { $item.description } catch { "" })
            let description = if ($item_description | is-empty) { null } else { $item_description }
            $completions = ($completions | append { value: $value, description: $description })
        }

        $completions
    } catch {
        null
    }
}
@complete __completion_@@ID@@_complete
extern @@APP@@ [...completion_args: string]
