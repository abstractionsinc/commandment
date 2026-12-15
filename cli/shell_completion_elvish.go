package cli

import (
	"strconv"
	"strings"
)

const (
	shellVersionComponentMinimum = 2
	elvishLegacyMinor011         = 11
	elvishLegacyMinor012         = 12
)

type elvishGenerationCapability uint8

const (
	elvishGenerationCurrent elvishGenerationCapability = iota
	elvishGeneration011
	elvishGeneration012
)

func elvishGenerationCapabilityForTarget(target string) (elvishGenerationCapability, error) {
	if target == "" {
		return elvishGenerationCurrent, nil
	}
	major, minor, ok := parseShellCompletionVersion(target)
	if !ok {
		quotedTarget := strconv.Quote(target)
		failure := &shellCompletionError{
			kind:   errInvalidShellCompletionGeneration,
			detail: "invalid Elvish completion generation target version " + quotedTarget,
		}
		return 0, failure
	}
	if major == 0 && minor < elvishLegacyMinor011 {
		quotedTarget := strconv.Quote(target)
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: "Elvish completion generation target version " + quotedTarget,
		}
		return 0, failure
	}
	if major == 0 && minor == elvishLegacyMinor011 {
		return elvishGeneration011, nil
	}
	if major == 0 && minor == elvishLegacyMinor012 {
		return elvishGeneration012, nil
	}
	return elvishGenerationCurrent, nil
}

func generateElvishCompletionScript(request shellCompletionScriptRequest) (string, error) {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	capability, err := elvishGenerationCapabilityForTarget(request.TargetVersion)
	if err != nil {
		return "", err
	}
	template := elvishCompletionScript
	shellVersion := "$version"
	switch capability {
	case elvishGenerationCurrent:
	case elvishGeneration011:
		template = elvish011CompletionScript
		shellVersion = "''"
	case elvishGeneration012:
		template = elvish012CompletionScript
		shellVersion = "''"
	}
	application := elvishSingleQuoted(request.ApplicationName)
	activation := elvishSingleQuoted(request.ActivationEnvironment)
	probe := elvishPresenceProbe(request.ActivationEnvironment)
	quotedProbe := elvishSingleQuoted(probe)
	value := elvishSingleQuoted(request.ActivationValue)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		shellTemplateActivationMarker, activation,
		"@@ACTIVATION_IDENT@@", request.ActivationEnvironment,
		"@@ACTIVATION_PROBE@@", quotedProbe,
		shellTemplateActivationValueMarker, value,
		"@@SHELL_VERSION@@", shellVersion,
	}
	script := renderShellCompletionScript(template, replacements)
	return script, nil
}

// The legacy probe can interpolate only a POSIX variable identifier. Other
// names cannot establish presence with this probe, so decline activation.
func elvishPresenceProbe(name string) string {
	const decline = "exit 2"
	if name == "" {
		return decline
	}
	if name[0] >= '0' && name[0] <= '9' {
		return decline
	}
	invalid := func(r rune) bool {
		return r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}
	if strings.ContainsFunc(name, invalid) {
		return decline
	}
	return `if [ "${` + name + `+x}" = x ]; then printf present; else printf absent; fi`
}
