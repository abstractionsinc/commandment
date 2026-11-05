package cli

func generateBashCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, shellSingleQuoted(request.ApplicationName),
		shellTemplateActivationMarker, shellSingleQuoted(request.ActivationEnvironment),
		shellTemplateActivationValueMarker, request.ActivationValue,
	}
	return renderShellCompletionScript(bashCompletionScript, replacements)
}
