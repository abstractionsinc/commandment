let __completion_@@ID@@_prior_external_completer = $env.config.completions.external.completer
let __completion_@@ID@@_external_completer = {|spans|
    if (not ($spans | is-empty)) and (($spans | first) == $__completion_@@ID@@_app) {
        __completion_@@ID@@_complete_legacy $spans
    } else if $__completion_@@ID@@_prior_external_completer == null {
        null
    } else {
        do $__completion_@@ID@@_prior_external_completer $spans
    }
}
$env.config.completions.external.completer = $__completion_@@ID@@_external_completer