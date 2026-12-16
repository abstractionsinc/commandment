package clitest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// DeclarationValueLiteralLocator identifies a public ValueLiteral nested in declaration state.
// Literal expectations preserve Commandment sensitivity and redaction boundaries instead of treating
// presentation text as identity; the zero value is invalid.
type DeclarationValueLiteralLocator struct {
	_          [0]func()
	coordinate literalCoordinate
}

// DeclarationExpectation is a declaration expectation whose underlying public fact
// is authoritative in Schema, Reference, and Inspection observations.
//
//nolint:iface // Distinct closed public expectation roles are part of the accepted clitest API.
type DeclarationExpectation interface {
	SchemaExpectation
	ReferenceExpectation
	InspectionExpectation
}

// StaticDeclarationExpectation is a declaration expectation applicable to the
// static Schema and detached Reference observations.
type StaticDeclarationExpectation interface {
	SchemaExpectation
	ReferenceExpectation
}

// EffectiveDeclarationExpectation is a declaration expectation applicable to the
// effective Reference and Inspection observations.
//
//nolint:iface // Distinct closed public expectation roles are part of the accepted clitest API.
type EffectiveDeclarationExpectation interface {
	ReferenceExpectation
	InspectionExpectation
}

// PresentedDeclarationExpectation is a closed presentation expectation applicable to
// detached Reference and Inspection observations.
//
//nolint:iface // Distinct closed public expectation roles are part of the accepted clitest API.
type PresentedDeclarationExpectation interface {
	ReferenceExpectation
	InspectionExpectation
}

// DeclarationIdentityLocator is the closed heterogeneous locator grammar for
// exact declaration identity, including Completion item declaration relations.
type DeclarationIdentityLocator interface{ declarationIdentityLocator() }

// ResolveDeclaration resolves locator exactly against the supplied SchemaResult and returns the same locator type
// rebound to that exact public declaration identity.
// It fails the test when the locator is absent, ambiguous, not provable, unsupported, or resolves to an identity not
// contained in the Schema. The rebinding adds no new semantic identity; it makes an existing Schema identity available
// to later relation expectations such as Help action-entry correlation.
func ResolveDeclaration[L DeclarationIdentityLocator](t testing.TB, schema SchemaResult, locator L) L {
	t.Helper()
	if schema.state == nil {
		subject := evaluationText("declaration locator")
		expected := evaluationText("valid schema result")
		actual := evaluationText("schema result is invalid")
		outcome := disprovedResult(subject, expected, actual)
		fatalFailures(t, outcome)
		return locator
	}
	r := checkedSchemaIdentity(locator, &schema.state.observation)
	if r.status != resolutionFound {
		subject := relationCoordinate(r.subject)
		if emptyEvaluationField(subject) {
			subject = evaluationText("declaration locator")
		}
		r.subject = subject
		expected := evaluationText("resolve exactly")
		outcome := r.failure(expected)
		fatalFailures(t, outcome)
		return locator
	}
	identity := r.value
	rebound, ok := rebindDeclaration(identity, schema.state.observation)
	if !ok {
		subject := relationCoordinate(r.subject)
		if emptyEvaluationField(subject) {
			subject = evaluationText("declaration locator")
		}
		expected := evaluationText("resolved identity present in schema")
		actual := evaluationText("resolved identity is absent from schema")
		outcome := disprovedResult(subject, expected, actual)
		fatalFailures(t, outcome)
		return locator
	}
	typed, ok := rebound.(L)
	if !ok {
		subject := evaluationText("declaration locator")
		expected := evaluationText("rebound locator preserves type")
		text := fmt.Sprintf("rebound locator type %T does not match source locator type %T", rebound, locator)
		actual := evaluationText(text)
		outcome := disprovedResult(subject, expected, actual)
		fatalFailures(t, outcome)
		return locator
	}
	return typed
}

// Type returns a reusable declaration expectation that checks the public type exposed by the
// located declaration literal.
func (l DeclarationValueLiteralLocator) Type(expected cli.ValueType) DeclarationExpectation {
	expectation := declarationLiteralType{
		literal:  l,
		expected: expected,
	}
	return expectation
}

// Sensitive returns a reusable declaration expectation that checks the located declaration
// literal is marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l DeclarationValueLiteralLocator) Sensitive() DeclarationExpectation {
	expectation := declarationLiteralSensitive{
		literal: l,
	}
	return expectation
}

// Redacted returns a reusable declaration expectation that checks the located declaration
// literal is marked redacted without exposing the protected representation.
func (l DeclarationValueLiteralLocator) Redacted() DeclarationExpectation {
	expectation := declarationLiteralRedacted{
		literal: l,
	}
	return expectation
}

// Text returns a declaration expectation that checks the public literal text when that text is
// safely observable. Failure reporting does not use the method to bypass Commandment
// sensitivity or redaction semantics.
func (l DeclarationValueLiteralLocator) Text(expected string) DeclarationExpectation {
	expectation := declarationLiteralText{
		literal:  l,
		expected: expected,
	}
	return expectation
}

const (
	entryNameAmbiguityDetail    = "matches entry-name IDs"
	actionEntryAmbiguityDetail  = "matches action-scoped selector IDs"
	flagAmbiguityDetail         = "matches flag-spelling flag IDs"
	flagSpellingAmbiguityDetail = "matches spelling-text IDs"
	termAmbiguityDetail         = "matches term-locator IDs"
)

// A declaration literal is selected from exactly one public declaration relationship.
// The shortcut parent is shared by its disjoint lexical and typed coordinates.
type literalCoordinate interface {
	literalCoordinate()
}

type (
	literalFromOperand         struct{ operand ValueOperandLocator }
	literalFromFlagSpelling    struct{ spelling FlagSpellingLocator }
	literalFromShortcutLexical struct {
		CommandShortcutDefaultLocator

		index int
	}
	literalFromShortcutScalar   struct{ CommandShortcutValueLocator }
	literalFromShortcutSequence struct {
		CommandShortcutValueLocator

		index int
	}
	literalFromShortcutKey struct {
		CommandShortcutValueLocator

		index int
	}
	literalFromShortcutValue struct {
		CommandShortcutValueLocator

		index int
	}
)

type typedShortcutLiteral interface {
	literalCoordinate
	schema(schema *cli.Schema) resolution[cli.ValueDefault]
	reference(reference cli.Reference) resolution[cli.ValueDefault]
	inspection(inspection cli.Inspection) resolution[cli.ValueDefault]
	selectLiteral(resolved resolution[cli.ValueDefault]) resolution[cli.ValueLiteral]
}

func (*literalFromOperand) literalCoordinate()          {}
func (*literalFromFlagSpelling) literalCoordinate()     {}
func (*literalFromShortcutLexical) literalCoordinate()  {}
func (*literalFromShortcutScalar) literalCoordinate()   {}
func (*literalFromShortcutSequence) literalCoordinate() {}
func (*literalFromShortcutKey) literalCoordinate()      {}
func (*literalFromShortcutValue) literalCoordinate()    {}

func missingResult(subject, expected, detail evaluationField) evaluationResult {
	if emptyEvaluationField(detail) {
		detail = evaluationText("subject is absent")
	}
	return disprovedResult(subject, expected, detail)
}

func compareLiteralText(r resolution[cli.ValueLiteral], text string) evaluationResult {
	subject := evaluationText("declaration literal")
	r.subject = subject
	if r.status != resolutionFound {
		expected := evaluationText("text")
		return r.declarationFailure(expected)
	}
	if r.value.Sensitive || r.value.Redacted {
		expected := evaluationText("matching text")
		actual := evaluationText("text=<redacted>")
		return disprovedResult(subject, expected, actual)
	}
	if r.value.Text == text {
		return provedResult
	}
	return publicTextMismatch(subject, "text", text, r.value.Text)
}

// rebindDeclaration checks actual Schema membership and returns the exact
// ID-bound locator for that declaration kind.
func rebindDeclaration(identity cli.DeclarationIdentity, schema cli.Schema) (any, bool) {
	switch identity.Kind {
	case cli.DeclarationKindCommandEntry:
		if _, ok := schema.CommandEntries[identity.CommandEntry]; ok {
			locator := CommandEntryByID(identity.CommandEntry)
			return locator, true
		}
	case cli.DeclarationKindActionEntry:
		if _, ok := schema.ActionEntries[identity.ActionEntry]; ok {
			locator := ActionEntryByID(identity.ActionEntry)
			return locator, true
		}
	case cli.DeclarationKindFlag:
		if _, ok := schema.Flags[identity.Flag]; ok {
			locator := FlagByID(identity.Flag)
			return locator, true
		}
	case cli.DeclarationKindFlagSpelling:
		if _, ok := schema.FlagSpellings[identity.FlagSpelling]; ok {
			locator := FlagSpellingByID(identity.FlagSpelling)
			return locator, true
		}
	case cli.DeclarationKindArgumentForm:
		if _, ok := schema.ArgumentForms[identity.ArgumentForm]; ok {
			locator := ArgumentFormByID(identity.ArgumentForm)
			return locator, true
		}
	case cli.DeclarationKindArgumentTerm:
		if _, ok := schema.ArgumentTerms[identity.ArgumentTerm]; ok {
			locator := ArgumentTermByID(identity.ArgumentTerm)
			return locator, true
		}
	case cli.DeclarationKindEnvironmentInput:
		if _, ok := schema.EnvironmentInputs[identity.EnvironmentInput]; ok {
			locator := EnvironmentInputByID(identity.EnvironmentInput)
			return locator, true
		}
	case cli.DeclarationKindValueDomainEntry:
		if _, ok := schema.ValueDomainEntries[identity.ValueDomainEntry]; ok {
			locator := ValueDomainEntryByID(identity.ValueDomainEntry)
			return locator, true
		}
	case cli.DeclarationKindUnknown, cli.DeclarationKindCommand:
		return nil, false
	}
	return nil, false
}

// validDeclaration checks the authored coordinate without requiring a
// declaration catalog. An artifact owner still decides whether it can resolve it.
func validDeclaration(locator DeclarationIdentityLocator) bool {
	switch l := locator.(type) {
	case CommandEntryLocator:
		return l.valid()
	case ActionEntryLocator:
		return l.valid()
	case FlagLocator:
		return l.valid()
	case FlagSpellingLocator:
		return l.valid()
	case ArgumentFormLocator:
		return l.valid()
	case ArgumentTermLocator:
		return l.valid()
	case EnvironmentInputLocator:
		return l.valid()
	case ValueDomainEntryLocator:
		return l.valid()
	default:
		return false
	}
}

// Preserve the authored family coordinate without resolving the artifact.
func declarationOperand(locator DeclarationIdentityLocator) (authoredCoordinate, evaluationField) {
	switch l := locator.(type) {
	case CommandEntryLocator:
		label := l.label()
		return l, label
	case ActionEntryLocator:
		label := l.label()
		return l, label
	case FlagLocator:
		label := l.label()
		return l, label
	case FlagSpellingLocator:
		label := l.label()
		return l, label
	case ArgumentFormLocator:
		label := l.label()
		return l, label
	case ArgumentTermLocator:
		label := l.relationLabel()
		return l, label
	case EnvironmentInputLocator:
		label := l.label()
		return l, label
	case ValueDomainEntryLocator:
		label := l.relationLabel()
		return l, label
	default:
		return nil, subjectDeclaration
	}
}

func operandRequirement(base evaluationField, locator DeclarationIdentityLocator) evaluationField {
	_, subject := declarationOperand(locator)
	name := relationCoordinate(subject)
	return qualifySubject(base, name)
}

// A retained declaration identity is a closed producer relation. Project
// retained declaration metadata, never its contributed value. This witness is
// not an identity resolver and grants no additional proof authority.
func inspectionDeclarationWitness(identity cli.DeclarationIdentity, i cli.Inspection) evaluationField {
	switch identity.Kind {
	case cli.DeclarationKindUnknown:
		return evaluationText("no declaration identity")
	case cli.DeclarationKindCommand:
		return inspectionCommandWitness(identity.Command, i)
	case cli.DeclarationKindCommandEntry:
		if entry, ok := i.CommandEntries[identity.CommandEntry]; ok {
			base := inspectionCommandWitness(entry.Parent, i)
			member := subjectNamed(subjectCommandEntry, entry.Name)
			return qualifySubject(base, member)
		}
	case cli.DeclarationKindActionEntry:
		if entry, ok := i.ActionEntries[identity.ActionEntry]; ok {
			name := entry.Name
			if entry.Long != "" {
				name = "--" + entry.Long
			}
			if entry.Short != 0 {
				name = "-" + string(entry.Short)
			}
			if entry.Literal != "" {
				name = entry.Literal
			}
			if name != "" {
				base := inspectionCommandWitness(entry.Parent, i)
				member := subjectNamed(subjectActionEntry, name)
				return qualifySubject(base, member)
			}
		}
	case cli.DeclarationKindFlag:
		if flag, ok := i.Flags[identity.Flag]; ok {
			for _, id := range flag.Spellings {
				if spelling, present := i.FlagSpellings[id]; present && spelling.Spelling.Text != "" {
					base := inspectionCommandWitness(flag.Command, i)
					member := subjectNamed(subjectFlag, spelling.Spelling.Text)
					return qualifySubject(base, member)
				}
			}
		}
	case cli.DeclarationKindFlagSpelling:
		if s, ok := i.FlagSpellings[identity.FlagSpelling]; ok {
			label := subjectNamed(subjectFlagSpelling, s.Spelling.Text)
			if flag, present := i.Flags[s.Flag]; present {
				base := inspectionCommandWitness(flag.Command, i)
				return qualifySubject(base, label)
			}
			return label
		}
	case cli.DeclarationKindArgumentForm:
		if form, ok := i.ArgumentForms[identity.ArgumentForm]; ok {
			if command, present := i.Commands[form.Command]; present {
				if n := slices.Index(command.ArgumentForms, form.ID); n >= 0 {
					base := inspectionCommandWitness(form.Command, i)
					member := subjectAt(subjectArgumentForm, n)
					return qualifySubject(base, member)
				}
			}
		}
	case cli.DeclarationKindArgumentTerm:
		if term, ok := i.ArgumentTerms[identity.ArgumentTerm]; ok {
			form := i.ArgumentForms[term.Form]
			protected := term.Sensitive || term.SourceSensitive
			index := slices.Index(form.Terms, term.ID)
			label := termLabel(term.Name, term.Literal, protected, index)
			if label != nil {
				formIdentity := cli.DeclarationIdentity{
					Kind:         cli.DeclarationKindArgumentForm,
					ArgumentForm: term.Form,
				}
				parent := inspectionDeclarationWitness(formIdentity, i)
				return qualifySubject(parent, label)
			}
		}
	case cli.DeclarationKindValueDomainEntry:
		// This generic relation has no proof of the value destination's protection.
		return subjectValueDomainEntry
	case cli.DeclarationKindEnvironmentInput:
		if input, ok := i.EnvironmentInputs[identity.EnvironmentInput]; ok {
			noun := evaluationText("environment input")
			if input.Prefix {
				noun = evaluationText("environment prefix")
			}
			base := inspectionCommandWitness(input.Command, i)
			member := subjectNamed(noun, input.Name)
			return qualifySubject(base, member)
		}
	}
	return declarationLabel(identity)
}

// termLabel projects retained metadata without revealing protected literals.
func termLabel(name, literal string, protected bool, index int) evaluationField {
	if name != "" {
		return subjectNamed(subjectArgumentTerm, name)
	}
	if literal != "" && !protected {
		noun := evaluationText("literal argument")
		return subjectNamed(noun, literal)
	}
	if index >= 0 {
		return subjectAt(subjectArgumentTerm, index)
	}
	return nil
}

//nolint:dupl // Schema and Reference retain distinct declaration record types; share safe term projection, not a synthetic artifact.
func schemaTargetWitness(identity cli.DeclarationIdentity, i *cli.Schema) evaluationField {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		return schemaCommandWitness(identity.Command, i)
	case cli.DeclarationKindFlag:
		if flag, ok := i.Flags[identity.Flag]; ok {
			for _, id := range flag.Spellings {
				if spelling, present := i.FlagSpellings[id]; present && spelling.Spelling.Text != "" {
					base := schemaCommandWitness(flag.Command, i)
					name := subjectNamed(subjectFlag, spelling.Spelling.Text)
					return qualifySubject(base, name)
				}
			}
		}
	case cli.DeclarationKindArgumentForm:
		if form, ok := i.ArgumentForms[identity.ArgumentForm]; ok {
			if command, present := i.Commands[form.Command]; present {
				if n := slices.Index(command.ArgumentForms, form.ID); n >= 0 {
					base := schemaCommandWitness(form.Command, i)
					name := subjectAt(subjectArgumentForm, n)
					return qualifySubject(base, name)
				}
			}
		}
	case cli.DeclarationKindArgumentTerm:
		if term, ok := i.ArgumentTerms[identity.ArgumentTerm]; ok {
			form := i.ArgumentForms[term.Form]
			protected := term.Sensitive || term.SourceSensitive
			index := slices.Index(form.Terms, term.ID)
			label := termLabel(term.Name, term.Literal, protected, index)
			if label != nil {
				formIdentity := cli.DeclarationIdentity{
					Kind:         cli.DeclarationKindArgumentForm,
					ArgumentForm: term.Form,
				}
				parent := schemaTargetWitness(formIdentity, i)
				return qualifySubject(parent, label)
			}
		}
	default:
		// Other declaration kinds do not have condition-target detail.
	}
	return declarationLabel(identity)
}

func schemaCommandWitness(id cli.CommandID, i *cli.Schema) evaluationField {
	if c, ok := i.Commands[id]; ok {
		if len(c.Path) == 0 {
			return evaluationText("root command")
		}
		return commandPathField(c.Path)
	}
	if id == 0 {
		return evaluationText("no command identity")
	}
	return commandIDField(id)
}

//nolint:dupl // Reference and Schema retain distinct declaration record types; share safe term projection, not a synthetic artifact.
func referenceTargetWitness(identity cli.DeclarationIdentity, i cli.Reference) evaluationField {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		return referenceCommandWitness(identity.Command, i)
	case cli.DeclarationKindFlag:
		if flag, ok := i.Flags[identity.Flag]; ok {
			for _, id := range flag.Spellings {
				if spelling, present := i.FlagSpellings[id]; present && spelling.Spelling.Text != "" {
					base := referenceCommandWitness(flag.Command, i)
					name := subjectNamed(subjectFlag, spelling.Spelling.Text)
					return qualifySubject(base, name)
				}
			}
		}
	case cli.DeclarationKindArgumentForm:
		if form, ok := i.ArgumentForms[identity.ArgumentForm]; ok {
			if command, present := i.Commands[form.Command]; present {
				if n := slices.Index(command.ArgumentForms, form.ID); n >= 0 {
					base := referenceCommandWitness(form.Command, i)
					name := subjectAt(subjectArgumentForm, n)
					return qualifySubject(base, name)
				}
			}
		}
	case cli.DeclarationKindArgumentTerm:
		if term, ok := i.ArgumentTerms[identity.ArgumentTerm]; ok {
			form := i.ArgumentForms[term.Form]
			protected := term.Sensitive || term.SourceSensitive
			index := slices.Index(form.Terms, term.ID)
			label := termLabel(term.Name, term.Literal, protected, index)
			if label != nil {
				formIdentity := cli.DeclarationIdentity{
					Kind:         cli.DeclarationKindArgumentForm,
					ArgumentForm: term.Form,
				}
				parent := referenceTargetWitness(formIdentity, i)
				return qualifySubject(parent, label)
			}
		}
	default:
		// Other declaration kinds do not have condition-target detail.
	}
	return declarationLabel(identity)
}

func referenceCommandWitness(id cli.CommandID, i cli.Reference) evaluationField {
	if c, ok := i.Commands[id]; ok {
		if len(c.Path) == 0 {
			return evaluationText("root command")
		}
		return commandPathField(c.Path)
	}
	if id == 0 {
		return evaluationText("no command identity")
	}
	return commandIDField(id)
}

func inspectionDeclarationRequirement(base evaluationField, locator DeclarationIdentityLocator, i cli.Inspection) evaluationField {
	if identity, exact := declarationID(locator); exact && identity.Kind != cli.DeclarationKindUnknown {
		subject := inspectionDeclarationWitness(identity, i)
		name := relationCoordinate(subject)
		return qualifySubject(base, name)
	}
	return operandRequirement(base, locator)
}

// The kind determines the only identity field that can be meaningful.
func declarationLabel(identity cli.DeclarationIdentity) evaluationField {
	if identity.Kind == cli.DeclarationKindValueDomainEntry {
		return subjectValueDomainEntry
	}
	return declarationIDLabel(identity)
}

func declarationIDLabel(identity cli.DeclarationIdentity) evaluationField {
	switch identity.Kind {
	case cli.DeclarationKindCommand:
		return commandIDField(identity.Command)
	case cli.DeclarationKindCommandEntry:
		field := locatorIDField{
			noun:   subjectCommandEntry,
			prefix: "command entry id",
			value:  uint64(identity.CommandEntry),
		}
		return field
	case cli.DeclarationKindActionEntry:
		field := locatorIDField{
			noun:   subjectActionEntry,
			prefix: "action entry id",
			value:  uint64(identity.ActionEntry),
		}
		return field
	case cli.DeclarationKindFlag:
		field := locatorIDField{
			noun:   subjectFlag,
			prefix: "flag id",
			value:  uint64(identity.Flag),
		}
		return field
	case cli.DeclarationKindFlagSpelling:
		field := locatorIDField{
			noun:   subjectFlagSpelling,
			prefix: "flag spelling id",
			value:  uint64(identity.FlagSpelling),
		}
		return field
	case cli.DeclarationKindArgumentForm:
		field := locatorIDField{
			noun:   subjectArgumentForm,
			prefix: "argument form id",
			value:  uint64(identity.ArgumentForm),
		}
		return field
	case cli.DeclarationKindArgumentTerm:
		field := locatorIDField{
			noun:   subjectArgumentTerm,
			prefix: "argument term id",
			value:  uint64(identity.ArgumentTerm),
		}
		return field
	case cli.DeclarationKindEnvironmentInput:
		field := locatorIDField{
			noun:   subjectEnvironmentInput,
			prefix: "environment input id",
			value:  uint64(identity.EnvironmentInput),
		}
		return field
	case cli.DeclarationKindValueDomainEntry:
		field := locatorIDField{
			noun:   subjectValueDomainEntry,
			prefix: "value-domain entry id",
			value:  uint64(identity.ValueDomainEntry),
		}
		return field
	default:
		return evaluationText("no declaration identity")
	}
}

// Replacement presentation is a published witness, never identity authority.
func declarationResolutionCause(status resolutionStatus) evaluationField {
	switch status {
	case resolutionInvalid:
		return observed(subjectDeclaration, observationInvalidLocator)
	case resolutionAbsent:
		return observed(subjectDeclaration, observationAbsent)
	case resolutionAmbiguous:
		return evaluationText("declaration coordinate is ambiguous")
	default:
		return evaluationText("declaration coordinate is unavailable")
	}
}

func replacementWitness(replacement *cli.DeclarationReplacement) evaluationField {
	if replacement == nil {
		return evaluationText("replacement is absent")
	}
	if replacement.Target.Kind != cli.DeclarationKindValueDomainEntry && replacement.Presentation != "" {
		parent := evaluationText("replacement differs")
		name := evaluationText(replacement.Presentation)
		return qualifySubject(parent, name)
	}
	parent := evaluationText("replacement differs")
	name := declarationLabel(replacement.Target)
	return qualifySubject(parent, name)
}

func inspectionCommandWitness(id cli.CommandID, i cli.Inspection) evaluationField {
	if c, ok := i.Commands[id]; ok {
		if len(c.Path) == 0 {
			return evaluationText("root command")
		}
		return commandPathField(c.Path)
	}
	if id == 0 {
		return evaluationText("no command identity")
	}
	return commandIDField(id)
}

func declarationID(l DeclarationIdentityLocator) (cli.DeclarationIdentity, bool) {
	var identity cli.DeclarationIdentity
	switch l := l.(type) {
	case CommandEntryLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: id,
		}
	case ActionEntryLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:        cli.DeclarationKindActionEntry,
			ActionEntry: id,
		}
	case FlagLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind: cli.DeclarationKindFlag,
			Flag: id,
		}
	case FlagSpellingLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: id,
		}
	case ArgumentFormLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: id,
		}
	case ArgumentTermLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentTerm,
			ArgumentTerm: id,
		}
	case EnvironmentInputLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindEnvironmentInput,
			EnvironmentInput: id,
		}
	case ValueDomainEntryLocator:
		id, exact := l.exactID()
		if !exact || id == 0 {
			return identity, exact
		}
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: id,
		}
	default:
		return identity, false
	}
	return identity, true
}

func exactDeclaration(l DeclarationIdentityLocator) (resolution[cli.DeclarationIdentity], bool) {
	identity, exact := declarationID(l)
	if !exact {
		return resolution[cli.DeclarationIdentity]{}, false
	}
	if identity.Kind == cli.DeclarationKindUnknown {
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		result := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subjectDeclaration,
			detail:  detail,
		}
		return result, true
	}
	subject := declarationIDLabel(identity)
	result := resolution[cli.DeclarationIdentity]{
		value:   identity,
		status:  resolutionFound,
		subject: subject,
	}
	return result, true
}

func schemaIdentity(value DeclarationIdentityLocator, schema *cli.Schema) resolution[cli.DeclarationIdentity] {
	// Exact declaration coordinates are independent of an artifact's resolution domain.
	// Preserve the pre-existing invalid-zero distinction at this boundary.
	if r, exact := exactDeclaration(value); exact {
		return r
	}
	return relativeSchemaIdentity(value, schema)
}

func checkedSchemaIdentity(value DeclarationIdentityLocator, schema *cli.Schema) resolution[cli.DeclarationIdentity] {
	if r, exact := exactDeclaration(value); exact {
		return r
	}
	var operand authoredCoordinate
	switch l := value.(type) {
	case CommandEntryLocator:
		if l.coordinate != nil {
			operand = l
		}
	case ActionEntryLocator:
		if l.coordinate != nil {
			operand = l
		}
	case FlagLocator:
		if l.coordinate != nil {
			operand = l
		}
	case FlagSpellingLocator:
		if l.coordinate != nil {
			operand = l
		}
	case ArgumentFormLocator:
		if l.coordinate != nil {
			operand = l
		}
	case ArgumentTermLocator:
		if l.coordinate != nil {
			operand = l
		}
	case EnvironmentInputLocator:
		if l.coordinate != nil {
			operand = l
		}
	case ValueDomainEntryLocator:
		if l.coordinate != nil {
			operand = l
		}
	}
	if operand == nil {
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		r := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subjectDeclaration,
			detail:  detail,
		}
		return r
	}
	if subject, detail := operand.invalid(); detail != nil {
		r := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return relativeSchemaIdentity(value, schema)
}

//nolint:dupl // Schema and Reference resolve different public artifact completeness; type-specific resolution preserves distinct proof domains.
func relativeSchemaIdentity(value DeclarationIdentityLocator, schema *cli.Schema) resolution[cli.DeclarationIdentity] {
	var identity cli.DeclarationIdentity
	switch locator := value.(type) {
	case CommandEntryLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ActionEntryLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:        cli.DeclarationKindActionEntry,
			ActionEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind: cli.DeclarationKindFlag,
			Flag: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagSpellingLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentFormLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentTermLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentTerm,
			ArgumentTerm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case EnvironmentInputLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindEnvironmentInput,
			EnvironmentInput: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ValueDomainEntryLocator:
		r := locator.schemaRecord(schema)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: r.value.ID,
		}
		return r.project(identity, r.subject)
	default:
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		result := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subjectDeclaration,
			detail:  detail,
		}
		return result
	}
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
//nolint:dupl // Schema and Reference resolve different public artifact completeness; type-specific resolution preserves distinct proof domains.
func referenceIdentity(value DeclarationIdentityLocator, reference cli.Reference) resolution[cli.DeclarationIdentity] {
	// Exact declaration coordinates are independent of an artifact's resolution domain.
	// Preserve the pre-existing invalid-zero distinction at this boundary.
	if r, exact := exactDeclaration(value); exact {
		return r
	}
	var identity cli.DeclarationIdentity
	switch locator := value.(type) {
	case CommandEntryLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ActionEntryLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:        cli.DeclarationKindActionEntry,
			ActionEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind: cli.DeclarationKindFlag,
			Flag: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagSpellingLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentFormLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentTermLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentTerm,
			ArgumentTerm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case EnvironmentInputLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindEnvironmentInput,
			EnvironmentInput: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ValueDomainEntryLocator:
		r := locator.referenceRecord(reference)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: r.value.ID,
		}
		return r.project(identity, r.subject)
	default:
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		result := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subjectDeclaration,
			detail:  detail,
		}
		return result
	}
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
func inspectionIdentity(value DeclarationIdentityLocator, inspection cli.Inspection) resolution[cli.DeclarationIdentity] {
	// Exact declaration coordinates are independent of an artifact's resolution domain.
	// Preserve the pre-existing invalid-zero distinction at this boundary.
	if r, exact := exactDeclaration(value); exact {
		return r
	}
	var identity cli.DeclarationIdentity
	switch locator := value.(type) {
	case CommandEntryLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ActionEntryLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:        cli.DeclarationKindActionEntry,
			ActionEntry: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind: cli.DeclarationKindFlag,
			Flag: r.value.ID,
		}
		return r.project(identity, r.subject)

	case FlagSpellingLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentFormLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ArgumentTermLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentTerm,
			ArgumentTerm: r.value.ID,
		}
		return r.project(identity, r.subject)

	case EnvironmentInputLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindEnvironmentInput,
			EnvironmentInput: r.value.ID,
		}
		return r.project(identity, r.subject)

	case ValueDomainEntryLocator:
		r := locator.inspectionRecord(inspection)
		identity = cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: r.value.ID,
		}
		return r.project(identity, r.subject)
	default:
		detail := observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		result := resolution[cli.DeclarationIdentity]{
			status:  resolutionInvalid,
			subject: subjectDeclaration,
			detail:  detail,
		}
		return result
	}
}

func (l DeclarationValueLiteralLocator) label() evaluationField {
	switch c := l.coordinate.(type) {
	case *literalFromOperand:
		parent := c.operand.label()
		return qualifySubject(parent, subjectValueOperandLiteral)
	case *literalFromFlagSpelling:
		parent := c.spelling.label()
		return qualifySubject(parent, subjectFixedValue)
	case *literalFromShortcutLexical:
		parent := c.entry.label()
		value := subjectAt(subjectShortcutDefaultValue, c.index)
		return qualifySubject(parent, value)
	case *literalFromShortcutScalar:
		parent := c.defaultLocator.entry.label()
		value := evaluationText("shortcut typed scalar")
		return qualifySubject(parent, value)
	case *literalFromShortcutSequence:
		parent := c.defaultLocator.entry.label()
		noun := evaluationText("shortcut sequence element")
		value := subjectAt(noun, c.index)
		return qualifySubject(parent, value)
	case *literalFromShortcutKey:
		parent := c.defaultLocator.entry.label()
		noun := evaluationText("shortcut keyed key")
		value := subjectAt(noun, c.index)
		return qualifySubject(parent, value)
	case *literalFromShortcutValue:
		parent := c.defaultLocator.entry.label()
		noun := evaluationText("shortcut keyed value")
		value := subjectAt(noun, c.index)
		return qualifySubject(parent, value)
	default:
		return evaluationText("declaration literal")
	}
}

func (c *literalFromShortcutScalar) selectLiteral(r resolution[cli.ValueDefault]) resolution[cli.ValueLiteral] {
	if r.status != resolutionFound {
		return r.project(cli.ValueLiteral{}, r.subject)
	}
	return resolveOptionalLiteral(r.subject, r.value.Scalar, subjectShortcutDefaultValue)
}

func (c *literalFromShortcutSequence) selectLiteral(r resolution[cli.ValueDefault]) resolution[cli.ValueLiteral] {
	if c.index < 0 {
		detail := observed(subjectShortcutDefaultValue, observationInvalidLocator)
		result := resolution[cli.ValueLiteral]{
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	if r.status != resolutionFound {
		return r.project(cli.ValueLiteral{}, r.subject)
	}
	if r.value.Sequence == nil || c.index >= len(r.value.Sequence.Elements) {
		detail := observed(subjectShortcutDefaultValue, observationAbsent)
		result := resolution[cli.ValueLiteral]{
			status:  resolutionAbsent,
			subject: r.subject,
			detail:  detail,
		}
		return result
	}
	return r.project(r.value.Sequence.Elements[c.index], r.subject)
}

func shortcutKeyedEntry(r resolution[cli.ValueDefault], index int) resolution[cli.ValueKeyedEntry] {
	subject := r.subject
	if index < 0 {
		detail := observed(subjectShortcutDefaultValue, observationInvalidLocator)
		result := resolution[cli.ValueKeyedEntry]{
			subject: subject,
			detail:  detail,
		}
		return result
	}
	if r.status != resolutionFound {
		return r.project(cli.ValueKeyedEntry{}, subject)
	}
	if r.value.Keyed == nil || index >= len(r.value.Keyed.Entries) {
		detail := observed(subjectShortcutDefaultValue, observationAbsent)
		result := resolution[cli.ValueKeyedEntry]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return result
	}
	return r.project(r.value.Keyed.Entries[index], subject)
}

func (c *literalFromShortcutKey) selectLiteral(r resolution[cli.ValueDefault]) resolution[cli.ValueLiteral] {
	entry := shortcutKeyedEntry(r, c.index)
	return entry.project(entry.value.Key, entry.subject)
}

func (c *literalFromShortcutValue) selectLiteral(r resolution[cli.ValueDefault]) resolution[cli.ValueLiteral] {
	entry := shortcutKeyedEntry(r, c.index)
	return entry.project(entry.value.Value, entry.subject)
}

func (c *literalFromShortcutLexical) selectLiteral(values resolution[[]cli.ValueLiteral]) resolution[cli.ValueLiteral] {
	if c.index < 0 {
		detail := observed(subjectShortcutDefaultValue, observationInvalidLocator)
		r := resolution[cli.ValueLiteral]{
			subject: values.subject,
			detail:  detail,
		}
		return r
	}
	absent := observed(subjectShortcutDefaultValue, observationAbsent)
	return selectAt(values, c.index, absent)
}

func (l DeclarationValueLiteralLocator) schema(s *cli.Schema) resolution[cli.ValueLiteral] {
	subject := l.label()
	switch c := l.coordinate.(type) {
	case *literalFromOperand:
		operand := c.operand.schema(s)
		return operandLiteral(operand, subject)
	case *literalFromFlagSpelling:
		spelling := c.spelling.schema(s)
		if spelling.status != resolutionFound {
			return spelling.project(cli.ValueLiteral{}, subject)
		}
		return spellingScalar(subject, spelling.value.Spelling.FixedValue)
	case *literalFromShortcutLexical:
		shortcut := c.schema(s)
		values := shortcut.project(shortcut.value.Values, subject)
		return c.selectLiteral(values)
	case typedShortcutLiteral:
		value := c.schema(s)
		value.subject = subject
		return c.selectLiteral(value)
	default:
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ValueLiteral]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
func (l DeclarationValueLiteralLocator) reference(ref cli.Reference) resolution[cli.ValueLiteral] {
	subject := l.label()
	switch c := l.coordinate.(type) {
	case *literalFromOperand:
		operand := c.operand.reference(ref)
		return operandLiteral(operand, subject)
	case *literalFromFlagSpelling:
		spelling := c.spelling.reference(ref)
		if spelling.status != resolutionFound {
			return spelling.project(cli.ValueLiteral{}, subject)
		}
		return spellingScalar(subject, spelling.value.Spelling.FixedValue)
	case *literalFromShortcutLexical:
		shortcut := c.reference(ref)
		values := shortcut.project(shortcut.value.Values, subject)
		return c.selectLiteral(values)
	case typedShortcutLiteral:
		value := c.reference(ref)
		value.subject = subject
		return c.selectLiteral(value)
	default:
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ValueLiteral]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

//nolint:dupl // artifact-specific resolution and proof domains deliberately remain typed rather than generalized through an unowned adapter.
func (l DeclarationValueLiteralLocator) inspection(i cli.Inspection) resolution[cli.ValueLiteral] {
	subject := l.label()
	switch c := l.coordinate.(type) {
	case *literalFromOperand:
		operand := c.operand.inspection(i)
		return operandLiteral(operand, subject)
	case *literalFromFlagSpelling:
		spelling := c.spelling.inspection(i)
		if spelling.status != resolutionFound {
			return spelling.project(cli.ValueLiteral{}, subject)
		}
		return spellingScalar(subject, spelling.value.Spelling.FixedValue)
	case *literalFromShortcutLexical:
		shortcut := c.inspection(i)
		values := shortcut.project(shortcut.value.Values, subject)
		return c.selectLiteral(values)
	case typedShortcutLiteral:
		value := c.inspection(i)
		value.subject = subject
		return c.selectLiteral(value)
	default:
		detail := observed(subjectLocator, observationInvalidLocator)
		r := resolution[cli.ValueLiteral]{
			subject: subject,
			detail:  detail,
		}
		return r
	}
}

func resolveOptionalLiteral(label evaluationField, value *cli.ValueLiteral, subject semanticSubject) resolution[cli.ValueLiteral] {
	var r resolution[cli.ValueLiteral]
	if value == nil {
		detail := observed(subject, observationAbsent)
		r = resolution[cli.ValueLiteral]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	}
	r = resolution[cli.ValueLiteral]{
		status:  resolutionFound,
		value:   *value,
		subject: label,
	}
	return r
}

// Direct replacement is one typed declaration relation. Artifact-specific
// resolution owns the lookup domain; retained replacement presentation is
// only a mismatch witness. No destination lookup is required for exact IDs.
func schemaReplacement(r resolution[*cli.DeclarationReplacement], expected DeclarationIdentityLocator, schema *cli.Schema) evaluationResult {
	requirement := operandRequirement(requirementRequestedReplacement, expected)
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	if r.value == nil {
		actual := replacementWitness(nil)
		return disprovedResult(r.subject, requirement, actual)
	}
	target := schemaIdentity(expected, schema)
	return compareReplacementTarget(r.subject, requirement, r.value, target)
}

func referenceReplacement(r resolution[*cli.DeclarationReplacement], expected DeclarationIdentityLocator, reference cli.Reference) evaluationResult {
	requirement := operandRequirement(requirementRequestedReplacement, expected)
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	if r.value == nil {
		actual := replacementWitness(nil)
		return disprovedResult(r.subject, requirement, actual)
	}
	target := referenceIdentity(expected, reference)
	return compareReplacementTarget(r.subject, requirement, r.value, target)
}

func inspectionReplacement(r resolution[*cli.DeclarationReplacement], expected DeclarationIdentityLocator, inspection cli.Inspection) evaluationResult {
	requirement := inspectionDeclarationRequirement(requirementRequestedReplacement, expected, inspection)
	if r.status != resolutionFound {
		return r.failure(requirement)
	}
	if r.value == nil {
		actual := replacementWitness(nil)
		return disprovedResult(r.subject, requirement, actual)
	}
	target := inspectionIdentity(expected, inspection)
	return compareReplacementTarget(r.subject, requirement, r.value, target)
}

func compareReplacementTarget(subject, requirement evaluationField, replacement *cli.DeclarationReplacement, expected resolution[cli.DeclarationIdentity]) evaluationResult {
	if expected.status != resolutionFound {
		expected.subject = subject
		return expected.failure(requirement)
	}
	if replacement.Target == expected.value {
		return provedResult
	}
	actual := replacementWitness(replacement)
	return disprovedResult(subject, requirement, actual)
}

func lastCommandID(path []cli.CommandID) cli.CommandID {
	if len(path) == 0 {
		return 0
	}
	return path[len(path)-1]
}

func spellingScalar(label evaluationField, value *cli.ValueDefault) resolution[cli.ValueLiteral] {
	if value == nil {
		return resolveOptionalLiteral(label, nil, subjectFixedValue)
	}
	if !value.HasRepresentation || value.Scalar == nil {
		r := resolution[cli.ValueLiteral]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  evaluationText("fixed contribution has no scalar representation"),
		}
		return r
	}
	return resolveOptionalLiteral(label, value.Scalar, subjectFixedValue)
}

type declarationLiteralType struct {
	literal  DeclarationValueLiteralLocator
	expected cli.ValueType
}

func (declarationLiteralType) schemaExpectation() {}
func (e declarationLiteralType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (declarationLiteralType) referenceExpectation() {}
func (e declarationLiteralType) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.literal.reference(ref)
	return e.evaluate(r)
}

func (declarationLiteralType) inspectionExpectation() {}
func (e declarationLiteralType) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.inspection(i)
	return e.evaluate(r)
}

func (declarationLiteralType) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e declarationLiteralType) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		r.subject = evaluationText("declaration literal")
		expected := evaluationText("type")
		return r.declarationFailure(expected)
	}
	if r.value.Type == e.expected {
		return provedResult
	}
	subject := evaluationText("declaration literal")
	name := evaluationText("type")
	expected := valueTypeField(e.expected)
	actual := valueTypeField(r.value.Type)
	return propertyMismatch(subject, name, expected, actual)
}

type declarationLiteralSensitive struct {
	literal DeclarationValueLiteralLocator
}

func (declarationLiteralSensitive) schemaExpectation() {}
func (e declarationLiteralSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (declarationLiteralSensitive) referenceExpectation() {}
func (e declarationLiteralSensitive) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.literal.reference(ref)
	return e.evaluate(r)
}

func (declarationLiteralSensitive) inspectionExpectation() {}
func (e declarationLiteralSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.inspection(i)
	return e.evaluate(r)
}

func (declarationLiteralSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e declarationLiteralSensitive) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		r.subject = evaluationText("declaration literal")
		return r.declarationFailure(requirementSensitive)
	}
	if r.value.Sensitive {
		return provedResult
	}
	subject := evaluationText("declaration literal")
	expected := evaluationBool(true)
	actual := evaluationBool(false)
	return propertyMismatch(subject, requirementSensitive, expected, actual)
}

type declarationLiteralRedacted struct {
	literal DeclarationValueLiteralLocator
}

func (declarationLiteralRedacted) schemaExpectation() {}
func (e declarationLiteralRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (declarationLiteralRedacted) referenceExpectation() {}
func (e declarationLiteralRedacted) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.literal.reference(ref)
	return e.evaluate(r)
}

func (declarationLiteralRedacted) inspectionExpectation() {}
func (e declarationLiteralRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.inspection(i)
	return e.evaluate(r)
}

func (declarationLiteralRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e declarationLiteralRedacted) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		r.subject = evaluationText("declaration literal")
		requirement := evaluationText("redacted")
		return r.declarationFailure(requirement)
	}
	if r.value.Redacted {
		return provedResult
	}
	subject := evaluationText("declaration literal")
	expected := evaluationBool(true)
	actual := evaluationBool(false)
	name := evaluationText("redacted")
	return propertyMismatch(subject, name, expected, actual)
}

type declarationLiteralText struct {
	literal  DeclarationValueLiteralLocator
	expected string
}

func (declarationLiteralText) schemaExpectation() {}
func (e declarationLiteralText) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (declarationLiteralText) referenceExpectation() {}
func (e declarationLiteralText) evaluateReference(ref cli.Reference) evaluationResult {
	r := e.literal.reference(ref)
	return e.evaluate(r)
}

func (declarationLiteralText) inspectionExpectation() {}
func (e declarationLiteralText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.literal.inspection(i)
	return e.evaluate(r)
}

func (declarationLiteralText) invalid() (evaluationResult, bool) { return evaluationResult{}, false }

func (e declarationLiteralText) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	return compareLiteralText(r, e.expected)
}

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
