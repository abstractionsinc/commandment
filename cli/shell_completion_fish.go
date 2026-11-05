package cli

func generateFishCompletionScript(request shellCompletionScriptRequest) string {
	identifier := shellCompletionIdentifier(request.ApplicationName)
	replacements := []string{
		shellTemplateIDMarker, identifier,
		shellTemplateAppMarker, fishSingleQuoted(request.ApplicationName),
		shellTemplateActivationMarker, fishSingleQuoted(request.ActivationEnvironment),
		shellTemplateActivationValueMarker, request.ActivationValue,
	}
	return renderShellCompletionScript(fishCompletionScript, replacements)
}
