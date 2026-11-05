# Completion integration for @@APP@@.
# Generated code: source this file from Nushell @@BAND@@.
let __completion_@@ID@@_app = @@APP@@

def __completion_@@ID@@_record_escape [value: string] {
@@RECORD_ESCAPE_BODY@@
}

def __completion_@@ID@@_request [shell_version: string, arguments: @@LIST_TYPE@@, cursor_argument: int, cursor_byte: int] {
    mut lines = ["records" "response-encoding\tjson"]
    $lines = ($lines | append $"shell\tnushell\t(__completion_@@ID@@_record_escape $shell_version)")
    $lines = ($lines | append $"input\tuncertain\t0\t($cursor_argument)\t($cursor_byte)\tobserved-word-bytes")
    mut index = 0
    for item in $arguments {
        $lines = ($lines | append $"word\t($index)\t(__completion_@@ID@@_record_escape $item)\tlexical")
        $index = ($index + 1)
    }
    $lines = ($lines | append "matching\t@@MATCH_MODE@@")
    $lines = ($lines | append "capability\tdescriptions")
    $lines = ($lines | append "end")
    ($lines | str join (char newline)) + (char newline)
}

def __completion_@@ID@@_complete_legacy [spans: @@LIST_TYPE@@] {
    if ($spans | is-empty) or (($spans | first) != $__completion_@@ID@@_app) { return null }
    let shell_version = (version | get version)
    mut arguments = ($spans | skip 1)
    if ($arguments | is-empty) { $arguments = [""] }
    if (($arguments | last) == " ") {
        $arguments = ($arguments | drop 1 | append "")
    }
    let cursor_argument = (($arguments | length) - 1)
    let current = ($arguments | last)
    let cursor_byte = ($current | str length@@UTF8_BYTES_FLAG@@)
    let request = (__completion_@@ID@@_request $shell_version $arguments $cursor_argument $cursor_byte)
    let process = (with-env { @@ACTIVATION@@: @@ACTIVATION_VALUE@@ } {
        $request | @@TRANSPORT_INVOCATION@@ | complete
    })
    if $process.exit_code != 0 { return @@FAILURE_RESULT@@ }
    let parsed = (try { $process.stdout | from json } catch { return @@FAILURE_RESULT@@ })
    let replace = (try { $parsed.replace } catch { return @@FAILURE_RESULT@@ })
    let replace_argument = (try { $replace.argument } catch { return @@FAILURE_RESULT@@ })
    let replace_start = (try { $replace.start } catch { return @@FAILURE_RESULT@@ })
    let replace_end = (try { $replace.end } catch { return @@FAILURE_RESULT@@ })
    if $replace_argument != $cursor_argument { return @@FAILURE_RESULT@@ }
    if $replace_start < 0 or $replace_end < $replace_start or $replace_end > $cursor_byte { return @@FAILURE_RESULT@@ }
    let result_spacing = (try { $parsed.spacing } catch { return @@FAILURE_RESULT@@ })
    let items = (try { $parsed.items } catch { return @@FAILURE_RESULT@@ })
    let prefix = ($current | str substring@@UTF8_BYTES_FLAG@@ 0..<($replace_start))
    let suffix = ($current | str substring@@UTF8_BYTES_FLAG@@ ($replace_end)..)
    mut completions = []
    for item in $items {
        mut value = (try { $item.value } catch { return @@FAILURE_RESULT@@ })
        let replacement = (try { $item.replacement } catch { null })
        let replacement_valid = if $replacement == null { true } else { ($replacement | length) == 1 }
        if $replacement != null and $replacement_valid {
            $value = ($replacement | first)
        }
        let item_spacing = (try { $item.spacing } catch { return @@FAILURE_RESULT@@ })
        let spacing = if $item_spacing == "default" { $result_spacing } else { $item_spacing }
        if $replacement_valid and $spacing == "default"@@LEGACY_FILTER@@ {
            $value = $prefix + $value + $suffix
            let item_description = (try { $item.description } catch { "" })
            let description = if ($item_description | is-empty) { null } else { $item_description }
            $completions = ($completions | append { value: $value, description: $description })
        }
    }
    $completions | each {|item| $item }
}

let __completion_@@ID@@_prior_external_completer = $env.config.completions.external.completer
let __completion_@@ID@@_external_completer = {|spans|
    if (not ($spans | is-empty)) and (($spans | first) == $__completion_@@ID@@_app) {
        return (__completion_@@ID@@_complete_legacy $spans)
    }
    if $__completion_@@ID@@_prior_external_completer == null {
        return null
    }
    do $__completion_@@ID@@_prior_external_completer $spans
}
$env.config.completions.external.completer = $__completion_@@ID@@_external_completer
