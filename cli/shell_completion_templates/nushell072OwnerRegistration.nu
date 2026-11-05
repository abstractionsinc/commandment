let __completion_@@ID@@_prior_config = $env.config
let __completion_@@ID@@_prior_completions = $__completion_@@ID@@_prior_config.completions
let __completion_@@ID@@_prior_external = $__completion_@@ID@@_prior_completions.external
let __completion_@@ID@@_prior_external_completer = $__completion_@@ID@@_prior_external.completer
let __completion_@@ID@@_external_completer = {|spans|
    if (not ($spans | is-empty)) and ($spans.0 == $__completion_@@ID@@_app) {
        __completion_@@ID@@_complete_legacy $spans
    } else if $__completion_@@ID@@_prior_external_completer == null {
        null
    } else {
        do $__completion_@@ID@@_prior_external_completer $spans
    }
}
let __completion_@@ID@@_new_external = ($__completion_@@ID@@_prior_external | merge {completer: $__completion_@@ID@@_external_completer})
let __completion_@@ID@@_new_completions = ($__completion_@@ID@@_prior_completions | merge {external: $__completion_@@ID@@_new_external})
let-env config = ($__completion_@@ID@@_prior_config | merge {completions: $__completion_@@ID@@_new_completions})