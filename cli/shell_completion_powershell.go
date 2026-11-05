package cli

func generatePowerShellCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, powerShellSingleQuoted(request.ApplicationName),
		shellTemplateActivationMarker, powerShellSingleQuoted(request.ActivationEnvironment),
		shellTemplateActivationValueMarker, powerShellSingleQuoted(request.ActivationValue),
		"@@BT@@", "`",
	}
	return renderShellCompletionScript(powerShellCompletionScript, replacements)
}
