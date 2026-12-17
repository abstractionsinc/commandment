package cli

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

const (
	shellCompletionActivationStemLimit       = 32
	shellCompletionActivationValue           = "1"
	shellTemplateIDMarker                    = "@@ID@@"
	shellTemplateAppMarker                   = "@@APP@@"
	shellTemplateActivationMarker            = "@@ACTIVATION@@"
	shellTemplateActivationValueMarker       = "@@ACTIVATION_VALUE@@"
	shellTemplateDescriptionCapabilityMarker = "@@DESCRIPTION_CAPABILITY@@"
)

var (
	errInvalidShellCompletionProvider        = errors.New("cli: invalid shell completion provider")
	errInvalidShellCompletionApplicationName = errors.New("cli: invalid shell completion application name")
	errInvalidShellCompletionGeneration      = errors.New("cli: invalid shell completion generation")
	errUnsupportedShellCompletionTarget      = errors.New("cli: unsupported shell completion generation target")
)

// shellCompletionError preserves shell-generation ownership while retaining the underlying cause.
type shellCompletionError struct {
	kind   error
	detail string
	cause  error
}

func (e *shellCompletionError) Error() string {
	text := e.kind.Error()
	if e.detail != "" {
		text += ": " + e.detail
	}
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

func (e *shellCompletionError) Is(target error) bool { return target == e.kind }

func (e *shellCompletionError) Unwrap() error { return e.cause }

func shellCompletionGeneration(applicationName string, options ShellCompletionOptions) ShellCompletionGeneration {
	activationEnvironment := shellCompletionActivationName(applicationName)
	generation := ShellCompletionGeneration{
		ApplicationName:       applicationName,
		TargetVersion:         options.TargetVersion,
		OmitDescriptions:      options.OmitDescriptions,
		ActivationEnvironment: activationEnvironment,
		ActivationValue:       shellCompletionActivationValue,
	}

	return generation
}

func (p shellCompletionProvider) generate(applicationName, targetVersion string) (string, error) {
	if applicationName == "" {
		return "", errInvalidShellCompletionProvider
	}
	if containsForbiddenDeclarationText(applicationName) {
		return "", errInvalidShellCompletionProvider
	}
	generation := shellCompletionGeneration(applicationName, ShellCompletionOptions{TargetVersion: targetVersion})
	script, err := p.generator(generation)
	if err != nil {
		result := &shellCompletionError{
			kind:   errInvalidShellCompletionGeneration,
			detail: "generate shell completion script",
			cause:  err,
		}
		return "", result
	}
	return script, nil
}

func (d shellCompletionDescriptor) generate(applicationName string, options ShellCompletionOptions) (string, error) {
	if applicationName == "" {
		return "", errInvalidShellCompletionApplicationName
	}
	if containsForbiddenDeclarationText(applicationName) {
		return "", errInvalidShellCompletionApplicationName
	}
	if !d.valid() {
		return "", errInvalidShellCompletionProvider
	}
	if options.TargetVersion != "" && d.family != "" && !d.versionSensitive {
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: string(d.family),
		}
		return "", failure
	}
	generation := shellCompletionGeneration(applicationName, options)
	return d.generator(generation)
}

func generateBuiltInShellCompletionScript(family ShellFamily, generation ShellCompletionGeneration) (string, error) {
	request := shellCompletionScriptRequest{
		ShellCompletionGeneration: generation,
		Family:                    family,
	}
	if err := request.validate(); err != nil {
		return "", err
	}
	switch request.Family {
	case ShellFamilyBash:
		return generateBashCompletionScript(request), nil
	case ShellFamilyZsh:
		return generateZshCompletionScript(request), nil
	case ShellFamilyFish:
		return generateFishCompletionScript(request), nil
	case ShellFamilyPowerShell:
		return generatePowerShellCompletionScript(request), nil
	case ShellFamilyElvish:
		return generateElvishCompletionScript(request)
	case ShellFamilyNushell:
		return generateNushellCompletionScript(request)
	default:
		quotedFamily := strconv.Quote(string(request.Family))
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: "built-in shell completion family " + quotedFamily,
		}
		return "", failure
	}
}

// parseShellCompletionVersion reads the major and minor generation selectors.
// Shell-specific version bands and error descriptions stay with each generator.
func parseShellCompletionVersion(target string) (int, int, bool) {
	parts := strings.Split(target, ".")
	if len(parts) < shellVersionComponentMinimum {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	if major < 0 {
		return 0, 0, false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	if minor < 0 {
		return 0, 0, false
	}
	return major, minor, true
}

type shellCompletionScriptRequest struct {
	ShellCompletionGeneration

	Family ShellFamily
}

func (r shellCompletionScriptRequest) validate() error {
	if r.ApplicationName == "" {
		return errInvalidShellCompletionGeneration
	}
	if containsForbiddenDeclarationText(r.ApplicationName) {
		return errInvalidShellCompletionGeneration
	}
	if r.ActivationEnvironment == "" {
		return errInvalidShellCompletionGeneration
	}
	if r.ActivationValue == "" {
		return errInvalidShellCompletionGeneration
	}
	if r.TargetVersion != "" && r.Family != ShellFamilyElvish && r.Family != ShellFamilyNushell {
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: string(r.Family),
		}
		return failure
	}
	return nil
}

func shellCompletionActivationName(applicationName string) string {
	var stem strings.Builder
	var underscore bool
	for index := range len(applicationName) {
		value := applicationName[index]
		if value >= 'a' && value <= 'z' {
			value -= 'a' - 'A'
		}
		upperLetter := value >= 'A' && value <= 'Z'
		digit := value >= '0' && value <= '9'
		if upperLetter || digit {
			stem.WriteByte(value)
			underscore = false
			continue
		}
		if stem.Len() > 0 && !underscore {
			stem.WriteByte('_')
			underscore = true
		}
	}

	stemText := stem.String()
	name := strings.Trim(stemText, "_")
	if name == "" {
		name = "APP"
	}
	if len(name) > shellCompletionActivationStemLimit {
		name = name[:shellCompletionActivationStemLimit]
	}

	sum := sha256.Sum256([]byte(applicationName))
	digest := hex.EncodeToString(sum[:16])
	digestText := strings.ToUpper(digest)
	return "_" + name + "_" + digestText + "_COMPLETE"
}

func shellCompletionIdentifier(applicationName string) string {
	sum := sha256.Sum256([]byte(applicationName))
	return hex.EncodeToString(sum[:6])
}

func (r shellCompletionScriptRequest) descriptionCapability(line string) string {
	if r.OmitDescriptions {
		return ""
	}
	return line
}

func renderShellCompletionScript(template string, replacements []string) string {
	replacer := strings.NewReplacer(replacements...)
	return replacer.Replace(template)
}

func shellSingleQuoted(value string) string {
	escaped := strings.ReplaceAll(value, "'", "'\"'\"'")
	return "'" + escaped + "'"
}

func powerShellSingleQuoted(value string) string {
	escaped := strings.ReplaceAll(value, "'", "''")
	return "'" + escaped + "'"
}

func fishSingleQuoted(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `'`, `\'`)
	return "'" + value + "'"
}

func elvishSingleQuoted(value string) string {
	escaped := strings.ReplaceAll(value, "'", "''")
	return "'" + escaped + "'"
}

func nushellDoubleQuoted(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	escaped := replacer.Replace(value)
	return `"` + escaped + `"`
}

// Native shell sources are individual immutable embedded strings, with no
// runtime filesystem lookup, conversion, or initializer failure path.
var (
	//go:embed shell_completion_templates/bashCompletionScript.bash
	bashCompletionScript string
	//go:embed shell_completion_templates/elvish011CompletionScript.elv
	elvish011CompletionScript string
	//go:embed shell_completion_templates/elvish012CompletionScript.elv
	elvish012CompletionScript string
	//go:embed shell_completion_templates/elvishCompletionScript.elv
	elvishCompletionScript string
	//go:embed shell_completion_templates/fishCompletionScript.fish
	fishCompletionScript string
	//go:embed shell_completion_templates/nushell0102OwnerRegistration.nu
	nushell0102OwnerRegistration string
	//go:embed shell_completion_templates/nushell072OwnerRegistration.nu
	nushell072OwnerRegistration string
	//go:embed shell_completion_templates/nushell072RecordEscapeBody.nu
	nushell072RecordEscapeBody string
	//go:embed shell_completion_templates/nushellCompletionScript.nu
	nushellCompletionScript string
	//go:embed shell_completion_templates/nushellLegacyCompletionScript.nu
	nushellLegacyCompletionScript string
	//go:embed shell_completion_templates/nushellLegacyOwnerRegistration.nu
	nushellLegacyOwnerRegistration string
	//go:embed shell_completion_templates/nushellLegacyRecordEscapeBody.nu
	nushellLegacyRecordEscapeBody string
	//go:embed shell_completion_templates/powerShellCompletionScript.ps1
	powerShellCompletionScript string
	//go:embed shell_completion_templates/zshCompletionScript.zsh
	zshCompletionScript string
)

// Native shell-specific marker substitution belongs with the shared script dispatcher.

func generateBashCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	application := shellSingleQuoted(request.ApplicationName)
	activation := shellSingleQuoted(request.ActivationEnvironment)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		shellTemplateActivationMarker, activation,
		shellTemplateActivationValueMarker, request.ActivationValue,
	}
	return renderShellCompletionScript(bashCompletionScript, replacements)
}

func generateFishCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	application := fishSingleQuoted(request.ApplicationName)
	activation := fishSingleQuoted(request.ActivationEnvironment)
	replacements := []string{
		shellTemplateDescriptionCapabilityMarker, request.descriptionCapability(`printf 'capability\tdescriptions\n'`),
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		shellTemplateActivationMarker, activation,
		shellTemplateActivationValueMarker, request.ActivationValue,
	}
	return renderShellCompletionScript(fishCompletionScript, replacements)
}

func generatePowerShellCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	application := powerShellSingleQuoted(request.ApplicationName)
	activation := powerShellSingleQuoted(request.ActivationEnvironment)
	value := powerShellSingleQuoted(request.ActivationValue)
	replacements := []string{
		shellTemplateDescriptionCapabilityMarker, request.descriptionCapability("$lines.Add(\"capability`tdescriptions\")"),
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		shellTemplateActivationMarker, activation,
		shellTemplateActivationValueMarker, value,
		"@@BT@@", "`",
	}
	return renderShellCompletionScript(powerShellCompletionScript, replacements)
}

func generateZshCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	application := shellSingleQuoted(request.ApplicationName)
	activation := shellSingleQuoted(request.ActivationEnvironment)
	replacements := []string{
		shellTemplateDescriptionCapabilityMarker, request.descriptionCapability(`request_buffer=$request_buffer$'capability\tdescriptions\n'`),
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		shellTemplateActivationMarker, activation,
		shellTemplateActivationValueMarker, request.ActivationValue,
	}
	return renderShellCompletionScript(zshCompletionScript, replacements)
}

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
	descriptionCapability := `printf "capability\tdescriptions\n"`
	if capability != elvishGenerationCurrent {
		descriptionCapability = `printf 'capability\tdescriptions\n'`
	}
	application := elvishSingleQuoted(request.ApplicationName)
	activation := elvishSingleQuoted(request.ActivationEnvironment)
	probe := elvishPresenceProbe(request.ActivationEnvironment)
	quotedProbe := elvishSingleQuoted(probe)
	value := elvishSingleQuoted(request.ActivationValue)
	replacements := []string{
		shellTemplateDescriptionCapabilityMarker, request.descriptionCapability(descriptionCapability),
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
		quotedTarget := strconv.Quote(target)
		failure := &shellCompletionError{
			kind:   errInvalidShellCompletionGeneration,
			detail: "invalid Nushell completion generation target version " + quotedTarget,
		}
		return 0, failure
	}
	if major > 0 {
		return nushellGenerationModern, nil
	}
	switch {
	case minor < nushellLegacyMinor072:
		quotedTarget := strconv.Quote(target)
		failure := &shellCompletionError{
			kind:   errUnsupportedShellCompletionTarget,
			detail: "Nushell completion generation target version " + quotedTarget,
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
	application := nushellDoubleQuoted(request.ApplicationName)
	modernTransportInvocation := "^" + application
	activation := nushellDoubleQuoted(request.ActivationEnvironment)
	value := nushellDoubleQuoted(request.ActivationValue)
	replacements := []string{
		shellTemplateDescriptionCapabilityMarker, request.descriptionCapability(`$lines = ($lines | append "capability\tdescriptions")`),
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, application,
		"@@MODERN_TRANSPORT_INVOCATION@@", modernTransportInvocation,
		shellTemplateActivationMarker, activation,
		shellTemplateActivationValueMarker, value,
	}
	switch band {
	case nushellGenerationLegacyFloor072, nushellGenerationLegacyFloor:
		template = nushellLegacyCompletionScript
		if band == nushellGenerationLegacyFloor072 {
			template = strings.Replace(template, nushellLegacyOwnerRegistration, nushell072OwnerRegistration, 1)
			template = strings.Replace(template, "    let prefix = ($current | str substring@@UTF8_BYTES_FLAG@@ 0..<($replace_start))", "    let prefix = (if $replace_start == 0 { \"\" } else { $current | str substring 0..<($replace_start) })", 1)
		}
		var legacyFilter string
		if band == nushellGenerationLegacyFloor072 {
			legacyFilter = " and ($replace_start != 0 or $replace_end != $cursor_byte or ($value | str starts-with $current))"
		}
		replacements = append(replacements, "@@BAND@@", "0.72 through 0.101", "@@FAILURE_RESULT@@", "[]", "@@LIST_TYPE@@", "list", "@@UTF8_BYTES_FLAG@@", "", "@@RECORD_ESCAPE_BODY@@", nushell072RecordEscapeBody, "@@TRANSPORT_INVOCATION@@", transportInvocation, "@@MATCH_MODE@@", "client", "@@LEGACY_FILTER@@", legacyFilter)
	case nushellGenerationLegacyNull:
		template = nushellLegacyCompletionScript
		template = strings.Replace(template, nushellLegacyOwnerRegistration, nushell0102OwnerRegistration, 1)
		replacements = append(replacements, "@@BAND@@", "0.102 through 0.107", "@@FAILURE_RESULT@@", "null", "@@LIST_TYPE@@", "list<string>", "@@UTF8_BYTES_FLAG@@", " --utf-8-bytes", "@@RECORD_ESCAPE_BODY@@", nushellLegacyRecordEscapeBody, "@@TRANSPORT_INVOCATION@@", transportInvocation, "@@MATCH_MODE@@", "prefix", "@@LEGACY_FILTER@@", "")
	case nushellGenerationModern:
	}
	script := renderShellCompletionScript(template, replacements)
	return script, nil
}
