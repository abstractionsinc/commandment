package clitest

import (
	"fmt"

	"github.com/abstractionsinc/commandment/cli"
)

// Each comparison consumes only the published property needed by the proposition.
func compareOrigin(r resolution[cli.DeclarationOrigin], origin cli.DeclarationOrigin) evaluationResult {
	if r.status == resolutionFound && r.value == origin {
		return provedResult
	}
	name := evaluationText("origin")
	r.subject = qualifySubject(r.subject, name)
	text := fmt.Sprintf("origin %v", origin)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprintf("origin %v", r.value)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func compareLifecycle(r resolution[cli.ReleaseLifecycle], release cli.ReleaseLifecycle) evaluationResult {
	if r.status == resolutionFound && r.value == release {
		return provedResult
	}
	name := evaluationText("release lifecycle")
	r.subject = qualifySubject(r.subject, name)
	expected := releaseLifecycleField(release)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := releaseLifecycleField(r.value)
	return disprovedResult(r.subject, expected, actual)
}

func noReplacement(r resolution[*cli.DeclarationReplacement]) evaluationResult {
	if r.status == resolutionFound && r.value == nil {
		return provedResult
	}
	name := evaluationText("replacement")
	r.subject = qualifySubject(r.subject, name)
	expected := evaluationText("replacement absent")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := evaluationText("replacement present")
	return disprovedResult(r.subject, expected, actual)
}

func compareReplacementPresentation(r resolution[*cli.DeclarationReplacement], presentation string) evaluationResult {
	if r.status == resolutionFound && r.value != nil && r.value.Presentation == presentation {
		return provedResult
	}
	name := evaluationText("replacement presentation")
	r.subject = qualifySubject(r.subject, name)
	expected := evaluationText(presentation)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value == nil {
		actual := evaluationText("replacement is absent")
		return disprovedResult(r.subject, expected, actual)
	}
	actual := evaluationText(r.value.Presentation)
	return disprovedResult(r.subject, expected, actual)
}

func compareMigration(r resolution[*cli.DeclarationReplacement], deprecated bool) evaluationResult {
	if r.status == resolutionFound && r.value != nil && r.value.TargetDeprecatedDuringMigration == deprecated {
		return provedResult
	}
	name := evaluationText("replacement target deprecated during migration")
	r.subject = qualifySubject(r.subject, name)
	text := fmt.Sprintf("target deprecated during migration=%t", deprecated)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value == nil {
		actual := evaluationText("replacement is absent")
		return disprovedResult(r.subject, expected, actual)
	}
	text = fmt.Sprintf("target deprecated during migration=%t", r.value.TargetDeprecatedDuringMigration)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}
