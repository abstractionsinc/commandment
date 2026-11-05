package cli

import "strconv"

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
		failure := &shellCompletionError{
			kind:   errInvalidShellCompletionGeneration,
			detail: "invalid Elvish completion generation target version " + strconv.Quote(target),
		}
		return 0, failure
	}
	if major == 0 && minor < elvishLegacyMinor011 {
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: "Elvish completion generation target version " + strconv.Quote(target),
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
		shellVersion = elvishSingleQuoted(request.TargetVersion)
	case elvishGeneration012:
		template = elvish012CompletionScript
		shellVersion = elvishSingleQuoted(request.TargetVersion)
	}
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, elvishSingleQuoted(request.ApplicationName),
		shellTemplateActivationMarker, elvishSingleQuoted(request.ActivationEnvironment),
		"@@ACTIVATION_IDENT@@", request.ActivationEnvironment,
		shellTemplateActivationValueMarker, elvishSingleQuoted(request.ActivationValue),
		"@@SHELL_VERSION@@", shellVersion,
	}
	return renderShellCompletionScript(template, replacements), nil
}
