package clitest

import (
	"strconv"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueStaticDefaultLocator identifies the static default attached to a public value
// declaration. It distinguishes absence from scalar, sequence, keyed, and representation-free
// states and is valid only when obtained from a ValueLocator.
type ValueStaticDefaultLocator struct{ value ValueLocator }

// ValueSequenceLiteralLocator addresses the ordered sequence representation of a value's static
// default. Element indexes follow the public representation order; the zero value is invalid.
type ValueSequenceLiteralLocator struct{ root ValueStaticDefaultLocator }

// ValueKeyedLiteralLocator addresses the keyed representation of a value's static default.
// Entry indexes follow the public representation order; the zero value is invalid.
type ValueKeyedLiteralLocator struct{ root ValueStaticDefaultLocator }

// ValueKeyedEntryLocator identifies one ordered key/value entry in a keyed static default. It
// follows the public entry relationship and is invalid when zero-valued.
type ValueKeyedEntryLocator struct {
	root  ValueStaticDefaultLocator
	index int
}

// StaticValueLiteralLocator identifies one public literal within a static-default
// representation. Text expectations remain subject to Commandment sensitivity and redaction rules;
// the zero value is invalid.
type StaticValueLiteralLocator struct {
	root       ValueStaticDefaultLocator
	coordinate staticLiteralCoordinate
}

// StaticDefault returns a locator that follows the public static default relationship from the
// located value. The returned locator carries locator coordinates, not observed state.
func (l ValueLocator) StaticDefault() ValueStaticDefaultLocator {
	result := ValueStaticDefaultLocator{
		value: l,
	}
	return result
}

// The scalar coordinate has no index. The other alternatives own only the
// index meaningful to their particular static-default representation.
type staticLiteralCoordinate interface{ staticLiteralCoordinate() }

type staticLiteralScalar struct{}

type staticLiteralSequenceElement struct{ index int }

type staticLiteralKey struct{ index int }

type staticLiteralValue struct{ index int }

func (staticLiteralScalar) staticLiteralCoordinate()          {}
func (staticLiteralSequenceElement) staticLiteralCoordinate() {}
func (staticLiteralKey) staticLiteralCoordinate()             {}
func (staticLiteralValue) staticLiteralCoordinate()           {}

// Exists returns a reusable static declaration expectation that checks the located value static
// default is present in the public observation.
func (l ValueStaticDefaultLocator) Exists() StaticDeclarationExpectation {
	e := defaultExists{
		static:  l,
		present: true,
	}
	return e
}

// DoesNotExist returns a reusable static declaration expectation that checks the located value
// static default is absent from a complete relevant observation; incomplete evidence cannot
// manufacture absence.
func (l ValueStaticDefaultLocator) DoesNotExist() StaticDeclarationExpectation {
	e := defaultExists{
		static:  l,
		present: false,
	}
	return e
}

// Sensitive returns a reusable static declaration expectation that checks the located value
// static default is marked sensitive. Expectation failures preserve Commandment redaction boundaries.
func (l ValueStaticDefaultLocator) Sensitive() StaticDeclarationExpectation {
	e := defaultSensitive{
		static: l,
	}
	return e
}

// Redacted returns a reusable static declaration expectation that checks the located value
// static default is marked redacted without exposing the protected representation.
func (l ValueStaticDefaultLocator) Redacted() StaticDeclarationExpectation {
	e := defaultRedacted{
		static: l,
	}
	return e
}

// NoRepresentation returns a reusable static declaration expectation that checks the located
// value static default explicitly has no representation.
func (l ValueStaticDefaultLocator) NoRepresentation() StaticDeclarationExpectation {
	e := defaultNoRepresentation{
		static: l,
	}
	return e
}

// Scalar returns a locator for the scalar literal representation of the located static default.
// Evaluation fails when the public default does not expose that representation.
func (l ValueStaticDefaultLocator) Scalar() StaticValueLiteralLocator {
	result := StaticValueLiteralLocator{
		root:       l,
		coordinate: staticLiteralScalar{},
	}
	return result
}

// Sequence returns a locator for the ordered sequence representation of the located static
// default. Evaluation fails when the public default does not expose that representation.
func (l ValueStaticDefaultLocator) Sequence() ValueSequenceLiteralLocator {
	result := ValueSequenceLiteralLocator{
		root: l,
	}
	return result
}

// Keyed returns a locator for the ordered keyed representation of the located static default.
// Evaluation fails when the public default does not expose that representation.
func (l ValueStaticDefaultLocator) Keyed() ValueKeyedLiteralLocator {
	result := ValueKeyedLiteralLocator{
		root: l,
	}
	return result
}

// KeyType returns a reusable static declaration expectation that checks the public key type
// exposed by the located keyed static default.
func (l ValueKeyedLiteralLocator) KeyType(expected cli.ValueType) StaticDeclarationExpectation {
	e := keyedKeyType{
		keyed: l,
		kind:  expected,
	}
	return e
}

// ValueType returns a reusable static declaration expectation that checks the public value type
// exposed by the located keyed static default.
func (l ValueKeyedLiteralLocator) ValueType(expected cli.ValueType) StaticDeclarationExpectation {
	e := keyedValueType{
		keyed: l,
		kind:  expected,
	}
	return e
}

// EntryCount returns a reusable static declaration expectation that checks the entry count
// exposed by the located keyed static default.
func (l ValueKeyedLiteralLocator) EntryCount(expected int) StaticDeclarationExpectation {
	e := keyedEntryCount{
		keyed: l,
		count: expected,
	}
	return e
}

// EntryAt returns a locator for the entry at the supplied public ordered index of the located
// keyed static default. It does not search for or silently choose a first match.
func (l ValueKeyedLiteralLocator) EntryAt(index int) ValueKeyedEntryLocator {
	result := ValueKeyedEntryLocator{
		root:  l.root,
		index: index,
	}
	return result
}

// Key returns a locator that follows the public key relationship from the located keyed
// static-default entry. The returned locator carries locator coordinates, not observed state.
func (l ValueKeyedEntryLocator) Key() StaticValueLiteralLocator {
	result := StaticValueLiteralLocator{
		root: l.root,
		coordinate: staticLiteralKey{
			index: l.index,
		},
	}
	return result
}

// Value returns a locator that follows the public value relationship from the located keyed
// static-default entry. The returned locator carries locator coordinates, not observed state.
func (l ValueKeyedEntryLocator) Value() StaticValueLiteralLocator {
	result := StaticValueLiteralLocator{
		root: l.root,
		coordinate: staticLiteralValue{
			index: l.index,
		},
	}
	return result
}

// Type returns a reusable static declaration expectation that checks the public type exposed by
// the located static-default literal.
func (l StaticValueLiteralLocator) Type(expected cli.ValueType) StaticDeclarationExpectation {
	e := literalType{
		literal: l,
		kind:    expected,
	}
	return e
}

// Sensitive returns a reusable static declaration expectation that checks the located
// static-default literal is marked sensitive. Expectation failures preserve Commandment redaction
// boundaries.
func (l StaticValueLiteralLocator) Sensitive() StaticDeclarationExpectation {
	e := literalSensitive{
		literal: l,
	}
	return e
}

// Redacted returns a reusable static declaration expectation that checks the located
// static-default literal is marked redacted without exposing the protected representation.
func (l StaticValueLiteralLocator) Redacted() StaticDeclarationExpectation {
	e := literalRedacted{
		literal: l,
	}
	return e
}

// Text returns a static declaration expectation that checks safely observable literal text in
// the static default. Sensitive or redacted material remains governed by Commandment's public
// representation.
func (l StaticValueLiteralLocator) Text(expected string) StaticDeclarationExpectation {
	e := literalText{
		literal: l,
		text:    expected,
	}
	return e
}

func (l StaticValueLiteralLocator) invalid() (evaluationField, evaluationField) {
	if !l.root.value.valid() {
		detail := observed(subjectStaticLiteral, observationInvalidLocator)
		return subjectStaticLiteral, detail
	}
	switch coordinate := l.coordinate.(type) {
	case staticLiteralScalar:
		return nil, nil
	case staticLiteralSequenceElement:
		if coordinate.index >= 0 {
			return nil, nil
		}
	case staticLiteralKey:
		if coordinate.index >= 0 {
			return nil, nil
		}
	case staticLiteralValue:
		if coordinate.index >= 0 {
			return nil, nil
		}
	default:
	}
	detail := observed(subjectStaticLiteral, observationInvalidLocator)
	return subjectStaticLiteral, detail
}

// ElementType returns a reusable static declaration expectation that checks the public element
// type exposed by the located static-default sequence.
func (l ValueSequenceLiteralLocator) ElementType(expected cli.ValueType) StaticDeclarationExpectation {
	e := sequenceElementType{
		sequence: l,
		kind:     expected,
	}
	return e
}

// ElementCount returns a reusable static declaration expectation that checks the element count
// exposed by the located static-default sequence.
func (l ValueSequenceLiteralLocator) ElementCount(expected int) StaticDeclarationExpectation {
	e := sequenceElementCount{
		sequence: l,
		count:    expected,
	}
	return e
}

// ElementAt returns a locator for the element at index in the located static-default sequence.
func (l ValueSequenceLiteralLocator) ElementAt(index int) StaticValueLiteralLocator {
	result := StaticValueLiteralLocator{
		root: l.root,
		coordinate: staticLiteralSequenceElement{
			index: index,
		},
	}
	return result
}

type defaultExists struct {
	static  ValueStaticDefaultLocator
	present bool
}

type defaultSensitive struct {
	static ValueStaticDefaultLocator
}

type defaultRedacted struct {
	static ValueStaticDefaultLocator
}

type defaultNoRepresentation struct {
	static ValueStaticDefaultLocator
}

type sequenceElementType struct {
	sequence ValueSequenceLiteralLocator
	kind     cli.ValueType
}

type sequenceElementCount struct {
	sequence ValueSequenceLiteralLocator
	count    int
}

type keyedKeyType struct {
	keyed ValueKeyedLiteralLocator
	kind  cli.ValueType
}

type keyedValueType struct {
	keyed ValueKeyedLiteralLocator
	kind  cli.ValueType
}

type keyedEntryCount struct {
	keyed ValueKeyedLiteralLocator
	count int
}

type literalType struct {
	literal StaticValueLiteralLocator
	kind    cli.ValueType
}

type literalSensitive struct {
	literal StaticValueLiteralLocator
}

type literalRedacted struct {
	literal StaticValueLiteralLocator
}

type literalText struct {
	literal StaticValueLiteralLocator
	text    string
}

func (l ValueStaticDefaultLocator) schema(s *cli.Schema) resolution[cli.ValueDefault] {
	if _, detail := l.value.invalid(); detail != nil {
		subject := evaluationText("static default")
		r := resolution[cli.ValueDefault]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.schemaRecord(s)
}

func (l ValueStaticDefaultLocator) schemaRecord(s *cli.Schema) resolution[cli.ValueDefault] {
	value := l.value.schemaRecord(s)
	subject := evaluationText("static default")
	if value.status != resolutionFound {
		return value.project(cli.ValueDefault{}, subject)
	}
	if !value.value.HasStaticDefault {
		r := resolution[cli.ValueDefault]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("static default is absent"),
		}
		return r
	}
	return value.project(value.value.StaticDefault, subject)
}

func (l ValueStaticDefaultLocator) reference(r cli.Reference) resolution[cli.ValueDefault] {
	if _, detail := l.value.invalid(); detail != nil {
		subject := evaluationText("static default")
		r := resolution[cli.ValueDefault]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	return l.referenceRecord(r)
}

func (l ValueStaticDefaultLocator) referenceRecord(r cli.Reference) resolution[cli.ValueDefault] {
	value := l.value.referenceRecord(r)
	subject := evaluationText("static default")
	if value.status != resolutionFound {
		return value.project(cli.ValueDefault{}, subject)
	}
	if !value.value.HasStaticDefault {
		r := resolution[cli.ValueDefault]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("static default is absent"),
		}
		return r
	}
	return value.project(value.value.StaticDefault, subject)
}

func (l ValueSequenceLiteralLocator) schema(s *cli.Schema) resolution[cli.ValueSequenceLiteral] {
	value := l.root.schema(s)
	return staticSequence(value)
}

func (l ValueSequenceLiteralLocator) reference(r cli.Reference) resolution[cli.ValueSequenceLiteral] {
	value := l.root.reference(r)
	return staticSequence(value)
}

func staticSequence(r resolution[cli.ValueDefault]) resolution[cli.ValueSequenceLiteral] {
	subject := evaluationText("static sequence")
	if r.status != resolutionFound {
		return r.project(cli.ValueSequenceLiteral{}, subject)
	}
	if r.value.Sequence == nil {
		result := resolution[cli.ValueSequenceLiteral]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("sequence representation is absent"),
		}
		return result
	}
	value := *r.value.Sequence
	return r.project(value, subject)
}

func (l ValueKeyedLiteralLocator) schema(s *cli.Schema) resolution[cli.ValueKeyedLiteral] {
	value := l.root.schema(s)
	return staticKeyed(value)
}

func (l ValueKeyedLiteralLocator) reference(r cli.Reference) resolution[cli.ValueKeyedLiteral] {
	value := l.root.reference(r)
	return staticKeyed(value)
}

func staticKeyed(r resolution[cli.ValueDefault]) resolution[cli.ValueKeyedLiteral] {
	subject := evaluationText("static keyed")
	if r.status != resolutionFound {
		return r.project(cli.ValueKeyedLiteral{}, subject)
	}
	if r.value.Keyed == nil {
		result := resolution[cli.ValueKeyedLiteral]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  evaluationText("keyed representation is absent"),
		}
		return result
	}
	value := *r.value.Keyed
	return r.project(value, subject)
}

func (l StaticValueLiteralLocator) schema(s *cli.Schema) resolution[cli.ValueLiteral] {
	subject, detail := l.invalid()
	if detail != nil {
		r := resolution[cli.ValueLiteral]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	value := l.root.schemaRecord(s)
	return l.literal(value)
}

func (l StaticValueLiteralLocator) reference(r cli.Reference) resolution[cli.ValueLiteral] {
	subject, detail := l.invalid()
	if detail != nil {
		r := resolution[cli.ValueLiteral]{
			status:  resolutionInvalid,
			subject: subject,
			detail:  detail,
		}
		return r
	}
	value := l.root.referenceRecord(r)
	return l.literal(value)
}

func (l StaticValueLiteralLocator) literal(r resolution[cli.ValueDefault]) resolution[cli.ValueLiteral] {
	subject := evaluationText("static literal")
	if r.status != resolutionFound {
		return r.project(cli.ValueLiteral{}, subject)
	}
	var detail evaluationField
	switch coordinate := l.coordinate.(type) {
	case staticLiteralScalar:
		if r.value.Scalar != nil {
			return r.project(*r.value.Scalar, subject)
		}
		detail = evaluationText("scalar literal is absent")
	case staticLiteralSequenceElement:
		if r.value.Sequence != nil && coordinate.index < len(r.value.Sequence.Elements) {
			return r.project(r.value.Sequence.Elements[coordinate.index], subject)
		}
		detail = evaluationText("sequence element is absent")
	case staticLiteralKey:
		if r.value.Keyed != nil && coordinate.index < len(r.value.Keyed.Entries) {
			return r.project(r.value.Keyed.Entries[coordinate.index].Key, subject)
		}
		detail = observed(subjectKeyedEntry, observationAbsent)
	case staticLiteralValue:
		if r.value.Keyed != nil && coordinate.index < len(r.value.Keyed.Entries) {
			return r.project(r.value.Keyed.Entries[coordinate.index].Value, subject)
		}
		detail = observed(subjectKeyedEntry, observationAbsent)
	default:
		panic("clitest: invalid admitted static literal coordinate")
	}
	result := resolution[cli.ValueLiteral]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return result
}

func (defaultExists) schemaExpectation() {}

func (defaultExists) referenceExpectation() {}

func (defaultExists) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e defaultExists) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.static.schema(s)
	return e.evaluate(r)
}

func (e defaultExists) evaluateReference(r cli.Reference) evaluationResult {
	result := e.static.reference(r)
	return e.evaluate(result)
}

func (e defaultExists) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	switch r.status {
	case resolutionFound:
		if e.present {
			return provedResult
		}
		actual := evaluationText("present")
		return disprovedResult(r.subject, requirementAbsent, actual)
	case resolutionAbsent:
		if !e.present {
			return provedResult
		}
		expected := evaluationText("exists")
		actual := evaluationText("absent")
		return disprovedResult(r.subject, expected, actual)
	default:
		expected := evaluationText("valid locator")
		missing := observed(subjectLocator, observationInvalidLocator)
		detail := nonempty(r.detail, missing)
		return disprovedResult(r.subject, expected, detail)
	}
}

func (defaultSensitive) schemaExpectation() {}

func (defaultSensitive) referenceExpectation() {}

func (defaultSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e defaultSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.static.schema(s)
	return e.evaluate(r)
}

func (e defaultSensitive) evaluateReference(r cli.Reference) evaluationResult {
	result := e.static.reference(r)
	return e.evaluate(result)
}

func (e defaultSensitive) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Sensitive {
		return provedResult
	}
	name := requirementSensitive
	expected := evaluationBool(true)
	actual := evaluationBool(r.value.Sensitive)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (defaultRedacted) schemaExpectation() {}

func (defaultRedacted) referenceExpectation() {}

func (defaultRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e defaultRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.static.schema(s)
	return e.evaluate(r)
}

func (e defaultRedacted) evaluateReference(r cli.Reference) evaluationResult {
	result := e.static.reference(r)
	return e.evaluate(result)
}

func (e defaultRedacted) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Redacted {
		return provedResult
	}
	name := evaluationText("redacted")
	expected := evaluationBool(true)
	actual := evaluationBool(r.value.Redacted)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (defaultNoRepresentation) schemaExpectation() {}

func (defaultNoRepresentation) referenceExpectation() {}

func (defaultNoRepresentation) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e defaultNoRepresentation) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.static.schema(s)
	return e.evaluate(r)
}

func (e defaultNoRepresentation) evaluateReference(r cli.Reference) evaluationResult {
	result := e.static.reference(r)
	return e.evaluate(result)
}

func (e defaultNoRepresentation) evaluate(r resolution[cli.ValueDefault]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if !r.value.HasRepresentation {
		return provedResult
	}
	name := evaluationText("has-representation")
	expected := evaluationBool(false)
	actual := evaluationBool(r.value.HasRepresentation)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (sequenceElementType) schemaExpectation() {}

func (sequenceElementType) referenceExpectation() {}

func (sequenceElementType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e sequenceElementType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.sequence.schema(s)
	return e.evaluate(r)
}

func (e sequenceElementType) evaluateReference(r cli.Reference) evaluationResult {
	result := e.sequence.reference(r)
	return e.evaluate(result)
}

func (e sequenceElementType) evaluate(r resolution[cli.ValueSequenceLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.ElementType == e.kind {
		return provedResult
	}
	name := evaluationText("element-type")
	expected := valueTypeField(e.kind)
	actual := valueTypeField(r.value.ElementType)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (sequenceElementCount) schemaExpectation() {}

func (sequenceElementCount) referenceExpectation() {}

func (sequenceElementCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e sequenceElementCount) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.sequence.schema(s)
	return e.evaluate(r)
}

func (e sequenceElementCount) evaluateReference(r cli.Reference) evaluationResult {
	result := e.sequence.reference(r)
	return e.evaluate(result)
}

func (e sequenceElementCount) evaluate(r resolution[cli.ValueSequenceLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	count := len(r.value.Elements)
	if count == e.count {
		return provedResult
	}
	name := evaluationText("element-count")
	text := strconv.Itoa(e.count)
	expected := evaluationText(text)
	text = strconv.Itoa(count)
	actual := evaluationText(text)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (keyedKeyType) schemaExpectation() {}

func (keyedKeyType) referenceExpectation() {}

func (keyedKeyType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e keyedKeyType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.keyed.schema(s)
	return e.evaluate(r)
}

func (e keyedKeyType) evaluateReference(r cli.Reference) evaluationResult {
	result := e.keyed.reference(r)
	return e.evaluate(result)
}

func (e keyedKeyType) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.KeyType == e.kind {
		return provedResult
	}
	name := evaluationText("key-type")
	expected := valueTypeField(e.kind)
	actual := valueTypeField(r.value.KeyType)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (keyedValueType) schemaExpectation() {}

func (keyedValueType) referenceExpectation() {}

func (keyedValueType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e keyedValueType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.keyed.schema(s)
	return e.evaluate(r)
}

func (e keyedValueType) evaluateReference(r cli.Reference) evaluationResult {
	result := e.keyed.reference(r)
	return e.evaluate(result)
}

func (e keyedValueType) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.ValueType == e.kind {
		return provedResult
	}
	name := evaluationText("value-type")
	expected := valueTypeField(e.kind)
	actual := valueTypeField(r.value.ValueType)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (keyedEntryCount) schemaExpectation() {}

func (keyedEntryCount) referenceExpectation() {}

func (keyedEntryCount) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e keyedEntryCount) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.keyed.schema(s)
	return e.evaluate(r)
}

func (e keyedEntryCount) evaluateReference(r cli.Reference) evaluationResult {
	result := e.keyed.reference(r)
	return e.evaluate(result)
}

func (e keyedEntryCount) evaluate(r resolution[cli.ValueKeyedLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	count := len(r.value.Entries)
	if count == e.count {
		return provedResult
	}
	name := evaluationText("entry-count")
	text := strconv.Itoa(e.count)
	expected := evaluationText(text)
	text = strconv.Itoa(count)
	actual := evaluationText(text)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (literalType) schemaExpectation() {}

func (literalType) referenceExpectation() {}

func (literalType) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e literalType) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (e literalType) evaluateReference(r cli.Reference) evaluationResult {
	result := e.literal.reference(r)
	return e.evaluate(result)
}

func (e literalType) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Type == e.kind {
		return provedResult
	}
	name := evaluationText("type")
	expected := valueTypeField(e.kind)
	actual := valueTypeField(r.value.Type)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (literalSensitive) schemaExpectation() {}

func (literalSensitive) referenceExpectation() {}

func (literalSensitive) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e literalSensitive) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (e literalSensitive) evaluateReference(r cli.Reference) evaluationResult {
	result := e.literal.reference(r)
	return e.evaluate(result)
}

func (e literalSensitive) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Sensitive {
		return provedResult
	}
	name := requirementSensitive
	expected := evaluationBool(true)
	actual := evaluationBool(r.value.Sensitive)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (literalRedacted) schemaExpectation() {}

func (literalRedacted) referenceExpectation() {}

func (literalRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e literalRedacted) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (e literalRedacted) evaluateReference(r cli.Reference) evaluationResult {
	result := e.literal.reference(r)
	return e.evaluate(result)
}

func (e literalRedacted) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("property")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Redacted {
		return provedResult
	}
	name := evaluationText("redacted")
	expected := evaluationBool(true)
	actual := evaluationBool(r.value.Redacted)
	return propertyMismatch(r.subject, name, expected, actual)
}

func (literalText) schemaExpectation() {}

func (literalText) referenceExpectation() {}

func (literalText) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e literalText) evaluateSchema(s *cli.Schema) evaluationResult {
	r := e.literal.schema(s)
	return e.evaluate(r)
}

func (e literalText) evaluateReference(r cli.Reference) evaluationResult {
	result := e.literal.reference(r)
	return e.evaluate(result)
}

func (e literalText) evaluate(r resolution[cli.ValueLiteral]) evaluationResult {
	if r.status != resolutionFound {
		expected := evaluationText("text")
		return missingResult(r.subject, expected, r.detail)
	}
	if r.value.Sensitive || r.value.Redacted {
		expected := evaluationText("matching text")
		actual := evaluationText("text=<redacted>")
		return disprovedResult(r.subject, expected, actual)
	}
	if r.value.Text == e.text {
		return provedResult
	}
	return publicTextMismatch(r.subject, "text", e.text, r.value.Text)
}
