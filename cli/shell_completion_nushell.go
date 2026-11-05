package cli

import (
	"strconv"
	"strings"
)

const (
	nushellLegacyMinor072 = 72
	nushellLegacyMinor102 = 102
	nushellLegacyMinor108 = 108
)

type nushellGenerationBand uint8

const (
	nushellGenerationLegacyFloor072 nushellGenerationBand = iota
	nushellGenerationLegacyFloor
	nushellGenerationLegacyNull
	nushellGenerationModern
)

func nushellGenerationBandForTarget(target string) (nushellGenerationBand, error) {
	if target == "" {
		return nushellGenerationModern, nil
	}
	major, minor, ok := parseShellCompletionVersion(target)
	if !ok {
		failure := &shellCompletionError{
			kind:   errInvalidShellCompletionGeneration,
			detail: "invalid Nushell completion generation target version " + strconv.Quote(target),
		}
		return 0, failure
	}
	if major > 0 {
		return nushellGenerationModern, nil
	}
	switch {
	case minor < nushellLegacyMinor072:
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: "Nushell completion generation target version " + strconv.Quote(target),
		}
		return 0, failure
	case minor == nushellLegacyMinor072:
		return nushellGenerationLegacyFloor072, nil
	case minor < nushellLegacyMinor102:
		return nushellGenerationLegacyFloor, nil
	case minor < nushellLegacyMinor108:
		return nushellGenerationLegacyNull, nil
	default:
		return nushellGenerationModern, nil
	}
}

func generateNushellCompletionScript(request shellCompletionScriptRequest) (string, error) {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	band, err := nushellGenerationBandForTarget(request.TargetVersion)
	if err != nil {
		return "", err
	}

	template := nushellCompletionScript
	transportInvocation := "^$__completion_" + identifier + "_app"
	modernTransportInvocation := "^" + nushellDoubleQuoted(request.ApplicationName)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, nushellDoubleQuoted(request.ApplicationName),
		"@@MODERN_TRANSPORT_INVOCATION@@", modernTransportInvocation,
		shellTemplateActivationMarker, nushellDoubleQuoted(request.ActivationEnvironment),
		shellTemplateActivationValueMarker, nushellDoubleQuoted(request.ActivationValue),
	}
	switch band {
	case nushellGenerationLegacyFloor072, nushellGenerationLegacyFloor:
		template = nushellLegacyCompletionScript
		if band == nushellGenerationLegacyFloor072 {
			template = strings.Replace(template, nushellLegacyOwnerRegistration, nushell072OwnerRegistration, 1)
			template = strings.Replace(template, "    let prefix = ($current | str substring@@UTF8_BYTES_FLAG@@ 0..<($replace_start))", "    let prefix = (if $replace_start == 0 { \"\" } else { $current | str substring 0..<($replace_start) })", 1)
		}
		legacyFilter := ""
		if band == nushellGenerationLegacyFloor072 {
			legacyFilter = " and ($replace_start != 0 or $replace_end != $cursor_byte or ($value | str starts-with $current))"
		}
		replacements = append(replacements, "@@BAND@@", "0.72 through 0.101", "@@FAILURE_RESULT@@", "[]", "@@LIST_TYPE@@", "list", "@@UTF8_BYTES_FLAG@@", "", "@@RECORD_ESCAPE_BODY@@", nushell072RecordEscapeBody, "@@TRANSPORT_INVOCATION@@", transportInvocation, "@@MATCH_MODE@@", "client", "@@LEGACY_FILTER@@", legacyFilter)
	case nushellGenerationLegacyNull:
		template = nushellLegacyCompletionScript
		template = strings.Replace(template, nushellLegacyOwnerRegistration, nushell0102OwnerRegistration, 1)
		replacements = append(replacements, "@@BAND@@", "0.102 through 0.107", "@@FAILURE_RESULT@@", "null", "@@LIST_TYPE@@", "list<string>", "@@UTF8_BYTES_FLAG@@", " --utf-8-bytes", "@@RECORD_ESCAPE_BODY@@", nushellLegacyRecordEscapeBody, "@@TRANSPORT_INVOCATION@@", "^$__completion_"+identifier+"_app", "@@MATCH_MODE@@", "prefix", "@@LEGACY_FILTER@@", "")
	case nushellGenerationModern:
		return renderShellCompletionScript(template, replacements), nil
	}
	return renderShellCompletionScript(template, replacements), nil
}
