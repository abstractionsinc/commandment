package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// ValueProducerLocator identifies one producer record for a value in Inspection
// for clitest semantic expectation. Its zero value is invalid.
type ValueProducerLocator struct {
	_        [0]func()
	position *producerPosition
}

// ProducerAt returns the producer at index in the value's authoritative producer order.
func (l ValueLocator) ProducerAt(index int) ValueProducerLocator {
	position := &producerPosition{
		value: l,
		index: index,
	}
	result := ValueProducerLocator{
		position: position,
	}
	return result
}

// ProducersExactly returns an expectation that checks the located value has exactly the
// requested producer records in authoritative public order.
func (l ValueLocator) ProducersExactly(producers ...ValueProducerLocator) InspectionExpectation {
	producers = slices.Clone(producers)
	e := valueProducers{
		value:     l,
		producers: producers,
	}
	return e
}

// Kind returns an expectation that checks the producer has the requested ValueProducerKind.
func (l ValueProducerLocator) Kind(source cli.ValueProducerKind) InspectionExpectation {
	e := producerKind{
		producer: l,
		kind:     source,
	}
	return e
}

// Tier returns an expectation that checks the producer occupies the requested ResolutionTier.
func (l ValueProducerLocator) Tier(tier cli.ResolutionTier) InspectionExpectation {
	e := producerTier{
		producer: l,
		tier:     tier,
	}
	return e
}

// Outcome returns an expectation that checks the producer has the requested
// ValueProducerOutcome.
func (l ValueProducerLocator) Outcome(outcome cli.ValueProducerOutcome) InspectionExpectation {
	e := producerOutcome{
		producer: l,
		outcome:  outcome,
	}
	return e
}

// Sensitive returns an expectation that checks the producer is sensitive; mismatch reporting
// preserves redaction.
func (l ValueProducerLocator) Sensitive() InspectionExpectation {
	e := producerSensitive{
		producer: l,
	}
	return e
}

// BlockedByExactly returns an expectation that checks the producer's blocking value IDs are
// exactly the requested values in authoritative order.
func (l ValueProducerLocator) BlockedByExactly(values ...ValueLocator) InspectionExpectation {
	values = slices.Clone(values)
	e := producerBlockers{
		producer: l,
		values:   values,
	}
	return e
}

// OriginsExactly returns an expectation that checks the producer's public input-origin
// relationship is exactly the requested origins in authoritative order.
func (l ValueProducerLocator) OriginsExactly(origins ...InputOriginLocator) InspectionExpectation {
	origins = slices.Clone(origins)
	e := producerOrigins{
		producer: l,
		origins:  origins,
	}
	return e
}

// DependenciesExactly returns an expectation that checks the producer's value dependencies are
// exactly the requested values in authoritative order.
func (l ValueProducerLocator) DependenciesExactly(values ...ValueLocator) InspectionExpectation {
	values = slices.Clone(values)
	e := producerDependencies{
		producer: l,
		values:   values,
	}
	return e
}

type producerPosition struct {
	value ValueLocator
	index int
}

// A producer is identified by its destination and its position in that
// destination's producer list, not by a new globally assigned ID.
type producerRef struct {
	owner cli.ValueID
	index int
}

type producerRecord struct {
	ref    producerRef
	record cli.ValueProducerInspection
}

func (l ValueProducerLocator) label() evaluationField {
	if l.position == nil {
		return evaluationText("value producer")
	}
	owner := l.position.value.label()
	text := fmt.Sprintf("producer at index %d", l.position.index)
	name := evaluationText(text)
	return qualifySubject(owner, name)
}

func (l ValueProducerLocator) relationLabel() evaluationField {
	label := l.label()
	return relationCoordinate(label)
}

func (l ValueProducerLocator) invalid() (evaluationField, evaluationField) {
	if l.position == nil {
		return nil, evaluationText("invalid value-producer locator")
	}
	if l.position.index < 0 || !l.position.value.valid() {
		label := l.label()
		return label, evaluationText("invalid value-producer locator")
	}
	return nil, nil
}

func (l ValueProducerLocator) inspection(i cli.Inspection) resolution[producerRecord] {
	subject := l.label()
	parent := l.position.value.inspectionRecord(i)
	if parent.status != resolutionFound {
		return parent.project(producerRecord{}, subject)
	}
	index := l.position.index
	if index < len(parent.value.Producers) {
		ref := producerRef{
			owner: parent.value.ID,
			index: index,
		}
		record := producerRecord{
			ref:    ref,
			record: parent.value.Producers[index],
		}
		r := resolution[producerRecord]{
			status:  resolutionFound,
			value:   record,
			subject: subject,
		}
		return r
	}
	r := resolution[producerRecord]{
		subject: subject,
	}
	if parent.value.State == cli.ResolutionStateUnknown {
		r.status = resolutionNotProvable
		r.detail = evaluationText("value resolution is incomplete")
		return r
	}
	r.status = resolutionAbsent
	r.detail = evaluationText("producer is absent")
	return r
}

func (l ValueProducerLocator) inspectionRef(i cli.Inspection) resolution[producerRef] {
	r := l.inspection(i)
	return r.identity(r.value.ref)
}

// The producer's sensitivity protects either role of a property mismatch.
// Comparison is complete before this witness is constructed.
func producerMismatch(r resolution[producerRecord], expected, actual evaluationField) evaluationResult {
	if r.value.record.Sensitive {
		expected = evaluationText("redacted expected producer property")
		actual = evaluationText("redacted observed producer property")
	}
	return disprovedResult(r.subject, expected, actual)
}

type producerKind struct {
	producer ValueProducerLocator
	kind     cli.ValueProducerKind
}

func (producerKind) inspectionExpectation() {}

func (e producerKind) requirement() evaluationField {
	text := fmt.Sprintf("producer kind %v", e.kind)
	return evaluationText(text)
}

func (e producerKind) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprintf("producer kind %v", r.value.record.Kind)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerTier struct {
	producer ValueProducerLocator
	tier     cli.ResolutionTier
}

func (producerTier) inspectionExpectation() {}

func (e producerTier) requirement() evaluationField {
	text := fmt.Sprintf("tier %v", e.tier)
	return evaluationText(text)
}

func (e producerTier) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerTier) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Tier == e.tier {
		return provedResult
	}
	text := fmt.Sprintf("tier %v", r.value.record.Tier)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerOutcome struct {
	producer ValueProducerLocator
	outcome  cli.ValueProducerOutcome
}

func (producerOutcome) inspectionExpectation() {}

func (e producerOutcome) requirement() evaluationField {
	text := fmt.Sprintf("outcome %v", e.outcome)
	return evaluationText(text)
}

func (e producerOutcome) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerOutcome) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Outcome == e.outcome {
		return provedResult
	}
	text := fmt.Sprintf("outcome %v", r.value.record.Outcome)
	actual := evaluationText(text)
	return producerMismatch(r, expected, actual)
}

type producerSensitive struct {
	producer ValueProducerLocator
}

func (producerSensitive) inspectionExpectation() {}

func (e producerSensitive) requirement() evaluationField {
	return requirementSensitive
}

func (e producerSensitive) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	return operandFailure(subject, expected, missing, e.producer)
}

func (e producerSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Sensitive {
		return provedResult
	}
	actual := evaluationText("sensitive=false")
	return producerMismatch(r, expected, actual)
}

type producerBlockers struct {
	producer ValueProducerLocator
	values   []ValueLocator
}

func (producerBlockers) inspectionExpectation() {}

func (e producerBlockers) requirement() evaluationField {
	return evaluationText("exact blocked by")
}

func (e producerBlockers) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value locator in expected collection")
	return listFailure(subject, expected, missing, e.values)
}

func (e producerBlockers) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.BlockedBy
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	c := compareOrder(ids, e.values, resolve)
	return producerOrderResult(r, expected, "blocked by IDs", c)
}

type producerDependencies struct {
	producer ValueProducerLocator
	values   []ValueLocator
}

func (producerDependencies) inspectionExpectation() {}

func (e producerDependencies) requirement() evaluationField {
	return evaluationText("exact dependencies")
}

func (e producerDependencies) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid value locator in expected collection")
	return listFailure(subject, expected, missing, e.values)
}

func (e producerDependencies) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.Dependencies
	resolve := func(l ValueLocator) resolution[cli.ValueID] {
		return l.inspectionID(i)
	}
	c := compareOrder(ids, e.values, resolve)
	return producerOrderResult(r, expected, "dependencies IDs", c)
}

type producerOrigins struct {
	producer ValueProducerLocator
	origins  []InputOriginLocator
}

func (producerOrigins) inspectionExpectation() {}

func (e producerOrigins) requirement() evaluationField {
	return requirementExactOrigins
}

func (e producerOrigins) invalid() (evaluationResult, bool) {
	subject := e.producer.label()
	expected := e.requirement()
	missing := evaluationText("invalid value-producer locator")
	if outcome, invalid := operandFailure(subject, expected, missing, e.producer); invalid {
		return outcome, true
	}
	missing = evaluationText("invalid origin locator in expected collection")
	return originsInvalid(subject, expected, missing, e.origins)
}

func (e producerOrigins) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.producer.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	ids := r.value.record.Origins
	c := compareOrigins(ids, e.origins, i)
	return producerOrderResult(r, expected, originIDsLabel, c)
}

func producerOrderResult[ID comparable](r resolution[producerRecord], expected evaluationField, name string, c orderedComparison[ID]) evaluationResult {
	if c.unresolved != nil {
		return c.unresolved.result(r.subject, expected)
	}
	if c.matches() {
		return provedResult
	}
	actual := cardinalityField{
		name:  name,
		count: c.actualCount,
	}
	return producerMismatch(r, expected, actual)
}
