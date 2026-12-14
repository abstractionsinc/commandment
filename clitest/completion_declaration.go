package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// CompletionDeclarationLocator identifies the public completion capabilities attached to a flag
// or argument term. Its zero value is invalid; it does not identify a Completion result.
type CompletionDeclarationLocator struct {
	_      [0]func()
	parent completionParent
}

type completionParent interface{ completionParent() }

type (
	completionOnFlag struct{ flag FlagLocator }
	completionOnTerm struct{ term ArgumentTermLocator }
)

func (completionOnFlag) completionParent() {}
func (completionOnTerm) completionParent() {}

// Dynamic checks the declaration's dynamic completion capability.
func (l CompletionDeclarationLocator) Dynamic() DeclarationExpectation {
	e := completionDynamic{
		completion: l,
	}
	return e
}

// Delegated checks the declaration's delegated completion capability.
func (l CompletionDeclarationLocator) Delegated() DeclarationExpectation {
	e := completionDelegated{
		completion: l,
	}
	return e
}

// Native checks the kind and mode of the declaration's native completion capability.
func (l CompletionDeclarationLocator) Native(kind cli.CompletionNativeKind, mode cli.CompletionNativeMode) DeclarationExpectation {
	e := completionNative{
		completion: l,
		kind:       kind,
		mode:       mode,
	}
	return e
}

// DependenciesExactly checks the complete semantic dependency list in public order.
func (l CompletionDeclarationLocator) DependenciesExactly(values ...ValueLocator) DeclarationExpectation {
	values = slices.Clone(values)
	e := completionDependencies{
		completion: l,
		values:     values,
	}
	return e
}

func (l CompletionDeclarationLocator) label() evaluationField {
	completion := evaluationText("completion")
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.label()
		return qualifySubject(flag, completion)
	case completionOnTerm:
		term := p.term.label()
		return qualifySubject(term, completion)
	default:
		return evaluationText("completion declaration")
	}
}

func (l CompletionDeclarationLocator) invalid() (evaluationField, evaluationField) {
	switch p := l.parent.(type) {
	case completionOnFlag:
		if p.flag.valid() {
			return nil, nil
		}
	case completionOnTerm:
		if p.term.valid() {
			return nil, nil
		}
	case nil:
		label := l.label()
		detail := observed(subjectCompletionParent, observationInvalidLocator)
		return label, detail
	}
	label := l.label()
	return label, evaluationText("invalid completion declaration locator")
}

func (l CompletionDeclarationLocator) schema(s *cli.Schema) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

func (l CompletionDeclarationLocator) schemaRecord(s *cli.Schema) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.schemaRecord(s)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.schemaRecord(s)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func (l CompletionDeclarationLocator) reference(ref cli.Reference) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(ref)
}

func (l CompletionDeclarationLocator) referenceRecord(ref cli.Reference) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.referenceRecord(ref)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.referenceRecord(ref)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func (l CompletionDeclarationLocator) inspection(i cli.Inspection) resolution[cli.CompletionDeclarationCapabilities] {
	if subject, detail := l.invalid(); detail != nil {
		r := resolution[cli.CompletionDeclarationCapabilities]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.inspectionRecord(i)
}

func (l CompletionDeclarationLocator) inspectionRecord(i cli.Inspection) resolution[cli.CompletionDeclarationCapabilities] {
	label := l.label()
	switch p := l.parent.(type) {
	case completionOnFlag:
		flag := p.flag.inspectionRecord(i)
		return flag.project(flag.value.Completion, label)
	case completionOnTerm:
		term := p.term.inspectionRecord(i)
		return term.project(term.value.Completion, label)
	default:
		panic("clitest: invalid completion parent")
	}
}

func identityPresent(identity cli.DeclarationIdentity) bool {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		return identity.Command != 0
	case cli.DeclarationKindCommandEntry:
		return identity.CommandEntry != 0
	case cli.DeclarationKindActionEntry:
		return identity.ActionEntry != 0
	case cli.DeclarationKindFlag:
		return identity.Flag != 0
	case cli.DeclarationKindFlagSpelling:
		return identity.FlagSpelling != 0
	case cli.DeclarationKindArgumentForm:
		return identity.ArgumentForm != 0
	case cli.DeclarationKindArgumentTerm:
		return identity.ArgumentTerm != 0
	case cli.DeclarationKindEnvironmentInput:
		return identity.EnvironmentInput != 0
	case cli.DeclarationKindValueDomainEntry:
		return identity.ValueDomainEntry != 0
	default:
		return false
	}
}

type completionDynamic struct{ completion CompletionDeclarationLocator }

func (e completionDynamic) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	requirement := evaluationText("dynamic=true")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	if r.value.Dynamic {
		return provedResult
	}
	actual := evaluationText("dynamic=false")
	return disprovedResult(subject, requirement, actual)
}

func (e completionDynamic) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionDynamic) schemaExpectation()     {}
func (completionDynamic) referenceExpectation()  {}
func (completionDynamic) inspectionExpectation() {}

func (e completionDynamic) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionDynamic) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionDynamic) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionDelegated struct{ completion CompletionDeclarationLocator }

func (e completionDelegated) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	requirement := evaluationText("delegated=true")
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	if r.value.Delegated {
		return provedResult
	}
	actual := evaluationText("delegated=false")
	return disprovedResult(subject, requirement, actual)
}

func (e completionDelegated) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (completionDelegated) schemaExpectation()     {}
func (completionDelegated) referenceExpectation()  {}
func (completionDelegated) inspectionExpectation() {}

func (e completionDelegated) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionDelegated) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionDelegated) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionNative struct {
	completion CompletionDeclarationLocator
	kind       cli.CompletionNativeKind
	mode       cli.CompletionNativeMode
}

func (e completionNative) evaluate(r resolution[cli.CompletionDeclarationCapabilities]) evaluationResult {
	subject := evaluationText("completion declaration")
	text := fmt.Sprintf("native kind=%v mode=%v", e.kind, e.mode)
	requirement := evaluationText(text)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	native := r.value.Native
	if native == nil {
		detail := evaluationText("native completion is absent")
		return disprovedResult(subject, requirement, detail)
	}
	if native.Kind == e.kind && native.Mode == e.mode {
		return provedResult
	}
	text = fmt.Sprintf("native kind=%v mode=%v", native.Kind, native.Mode)
	actual := evaluationText(text)
	return disprovedResult(subject, requirement, actual)
}

func (e completionNative) invalid() (evaluationResult, bool) { return evaluationResult{}, false }
func (completionNative) schemaExpectation()                  {}
func (completionNative) referenceExpectation()               {}
func (completionNative) inspectionExpectation()              {}

func (e completionNative) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schema(s)
	return e.evaluate(r)
}

func (e completionNative) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.reference(ref)
	return e.evaluate(r)
}

func (e completionNative) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspection(i)
	return e.evaluate(r)
}

type completionDependencies struct {
	completion CompletionDeclarationLocator
	values     []ValueLocator
}

func (completionDependencies) schemaExpectation()     {}
func (completionDependencies) referenceExpectation()  {}
func (completionDependencies) inspectionExpectation() {}

const completionDependencyRequirement = "exact semantic completion dependencies in order"

func (e completionDependencies) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.completion.schemaRecord(s)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		r := value.schemaRecord(s)
		return r.identity(r.value.ID)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.completion.referenceRecord(ref)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		r := value.referenceRecord(ref)
		return r.identity(r.value.ID)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.completion.inspectionRecord(i)
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	if r.status != resolutionFound {
		r.subject = subject
		return r.declarationFailure(requirement)
	}
	resolve := func(value ValueLocator) resolution[cli.ValueID] {
		return value.inspectionID(i)
	}
	actual := r.value.Dependencies
	comparison := compareOrder(actual, e.values, resolve)
	return comparison.compareAs(subject, requirement, "semantic dependencies")
}

func (e completionDependencies) invalid() (evaluationResult, bool) {
	subject := evaluationText("completion declaration")
	requirement := evaluationText(completionDependencyRequirement)
	missing := evaluationText("invalid completion declaration locator")
	if e.completion.parent == nil {
		outcome := disprovedResult(subject, requirement, missing)
		return outcome, true
	}
	if outcome, invalid := operandFailure(subject, requirement, missing, e.completion); invalid {
		return outcome, true
	}
	missingValue := observed(subjectValue, observationInvalidLocator)
	return listFailure(subject, requirement, missingValue, e.values)
}
