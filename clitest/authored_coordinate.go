package clitest

import (
	"fmt"
)

// authoredCoordinate is the private intrinsic-validity contract shared by
// every concrete locator state. A coordinate must answer from authored data
// alone: no artifact, subject presence, relationship or collection completeness
// may influence the answer. invalid returns a non-nil detail exactly
// when the coordinate is malformed, together with the family-owned subject that
// makes the failure meaningful.
//
// The interface is private so the public closed marker vocabulary is unchanged.
// The typed comparison and admission operations constrain their locator
// operands to this contract. Each family owns its intrinsic validation.
type authoredCoordinate interface {
	invalid() (subject, detail evaluationField)
}

func invalidCoordinate(coordinate authoredCoordinate) (evaluationField, evaluationField) {
	if coordinate == nil {
		// A nil interface has no concrete family. The owning resolver reports
		// its exact family invalid witness, so validation defers to it rather
		// than inventing a generic subject.
		return nil, nil
	}
	return coordinate.invalid()
}

func coordinateFailure(coordinate authoredCoordinate, expected evaluationField) (evaluationResult, bool) {
	subject, detail := invalidCoordinate(coordinate)
	if detail == nil {
		return evaluationResult{}, false
	}
	outcome := disprovedResult(subject, expected, detail)
	return outcome, true
}

// authoredExpectation is the private pre-admission hook for expectations that
// own an ordered authored collection. It runs after operation/default-success/
// FailsWith admission and before any subject or collection evidence is read,
// so an absent outer subject cannot conceal a malformed expected operand.
type authoredExpectation interface {
	invalid() (evaluationResult, bool)
}

func intrinsicDetail(coordinate authoredCoordinate, missing evaluationField) evaluationField {
	if coordinate == nil {
		return missing
	}
	subject, detail := coordinate.invalid()
	if detail == nil {
		return nil
	}
	if !emptyEvaluationField(subject) {
		return operandDetail(subject, detail)
	}
	return detail
}

// The relation owns its subject and requirement even when the invalidity is
// in the other operand. A zero interface has no family; the caller supplies
// the missing-coordinate witness rather than letting observation hide it.
func operandFailure(subject, requirement, missing evaluationField, coordinate authoredCoordinate) (evaluationResult, bool) {
	if detail := intrinsicDetail(coordinate, missing); detail != nil {
		outcome := disprovedResult(subject, requirement, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

// Each collection owns the invalid witness for a missing interface state.
// Retain its typed slice: converting it to an interface slice loses the
// family of a zero locator and adds a second allocation to every evaluation.
func listFailure[C authoredCoordinate](label, expected, missing evaluationField, coordinates []C) (evaluationResult, bool) {
	for index, coordinate := range coordinates {
		if detail := intrinsicDetail(coordinate, missing); detail != nil {
			result := indexedFailure(label, expected, index, detail)
			return result, true
		}
	}
	return evaluationResult{}, false
}

func indexedFailure(subject, requirement evaluationField, index int, detail evaluationField) evaluationResult {
	prefix := fmt.Sprintf("item %d: ", index)
	actual := prefixedDetail{
		prefix: prefix,
		detail: detail,
	}
	return disprovedResult(subject, requirement, actual)
}
