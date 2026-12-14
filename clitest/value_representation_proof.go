package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

func proveCanonicalText(subject evaluationField, expected string, r *cli.ValueRepresentation, sensitive bool) evaluationResult {
	requirement := evaluationText("requested canonical text")
	if r == nil {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind == cli.ValueRepresentationText && !r.Redacted {
		matches := r.Text == expected
		if matches {
			return provedResult
		}
	}
	if r.Redacted {
		detail := evaluationText("protected canonical representation (redacted)")
		return disprovedResult(subject, requirement, detail)
	}
	if sensitive {
		detail := evaluationText("protected canonical representation")
		return disprovedResult(subject, requirement, detail)
	}
	if r.Kind == cli.ValueRepresentationUnknown {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind != cli.ValueRepresentationText {
		text := fmt.Sprintf("canonical representation kind %v", r.Kind)
		actual := evaluationText(text)
		return disprovedResult(subject, requirement, actual)
	}
	return publicTextMismatch(subject, "canonical text", expected, r.Text)
}

func proveCanonicalTokens(subject evaluationField, expected []string, r *cli.ValueRepresentation, sensitive bool) evaluationResult {
	requirement := requirementExactCanonicalTokens
	if r == nil {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind == cli.ValueRepresentationTokens && !r.Redacted {
		matches := slices.Equal(r.Tokens, expected)
		if matches {
			return provedResult
		}
	}
	if r.Redacted {
		detail := evaluationText("protected canonical representation (redacted)")
		return disprovedResult(subject, requirement, detail)
	}
	if sensitive {
		detail := evaluationText("protected canonical representation")
		return disprovedResult(subject, requirement, detail)
	}
	if r.Kind == cli.ValueRepresentationUnknown {
		return disprovedResult(subject, requirement, requirementNoCanonicalRepresentation)
	}
	if r.Kind != cli.ValueRepresentationTokens {
		text := fmt.Sprintf("canonical representation kind %v", r.Kind)
		actual := evaluationText(text)
		return disprovedResult(subject, requirement, actual)
	}
	if len(expected) != len(r.Tokens) {
		want := cardinalityField{
			name:  "canonical tokens",
			count: len(expected),
		}
		actual := cardinalityField{
			name:  "canonical tokens",
			count: len(r.Tokens),
		}
		return disprovedResult(subject, want, actual)
	}
	for index, token := range expected {
		if token != r.Tokens[index] {
			name := fmt.Sprintf("canonical token %d", index)
			return publicTextMismatch(subject, name, token, r.Tokens[index])
		}
	}
	return provedResult
}

func proveRawInputText(subject evaluationField, expected string, input *cli.ValueInputInspection, sensitive bool) evaluationResult {
	requirement := evaluationText("requested input text")
	if input == nil {
		actual := observed(subjectRawInput, observationAbsent)
		return disprovedResult(subject, requirement, actual)
	}
	if !input.Redacted {
		matches := input.Text == expected
		if matches {
			return provedResult
		}
	}
	if input.Redacted {
		actual := evaluationText("protected input text (redacted)")
		return disprovedResult(subject, requirement, actual)
	}
	if sensitive {
		actual := evaluationText("protected input text")
		return disprovedResult(subject, requirement, actual)
	}
	return publicTextMismatch(subject, "raw input text", expected, input.Text)
}
