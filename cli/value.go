package cli

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
)

func prepareExecutableValueProducer(kind declaredProducerKind, computation authoringValueComputation, resolver destinationAcceptanceResolver) (valueProducerRecord, valueProducer, bool) {
	if len(computation.pending) != 0 {
		return valueProducerRecord{}, nil, false
	}
	resolved, ok := resolveDestinationDependencies(computation.dependencies, resolver)
	if !ok {
		return valueProducerRecord{}, nil, false
	}
	if computation.evaluate == nil {
		return valueProducerRecord{}, nil, false
	}
	evaluator := func(ctx context.Context, configuration any, dependencies Dependencies) (valueEvaluation, error) {
		value, present, err := computation.evaluate(ctx, configuration, dependencies)
		if err != nil {
			return valueEvaluation{}, err
		}
		if !present {
			return valueEvaluation{}, nil
		}
		return valuePresent(value), nil
	}
	return acceptValueProducer(kind, resolved, computation.source), evaluator, true
}

func (c *declarationCandidate) intrinsicProducer(resolver destinationAcceptanceResolver, destinationValue destinationAcceptanceInput, destination acceptanceDestinationRef, position declarationPosition) error {
	definition, ok := destinationValue.prepareDefinition()
	if !ok {
		return errInvalidValueDomainDeclaration
	}
	var kind declaredProducerKind
	switch definition.Kind() {
	case destinationKindDerived:
		kind = declaredProducerKindDerived
	case destinationKindOptionalDerived:
		kind = declaredProducerKindOptionalDerived
	case destinationKindFactResolved:
		kind = declaredProducerKindFact
	default:
		return nil
	}
	producer, callback, ok := prepareExecutableValueProducer(kind, destinationValue.computation, resolver)
	if !ok {
		return errInvalidValueDomainDeclaration
	}
	c.DestinationProducer(destination, producer, callback, position)
	return nil
}

func prepareResolutionPolicy(policies []ResolutionPolicy, destination destinationDefinition) (semanticResolutionPolicy, bool) {
	if len(policies) == 0 {
		return semanticResolutionPolicy{}, false
	}
	kind := destination.Kind()
	if kind != destinationKindScalar && kind != destinationKindSequence && kind != destinationKindKeyed {
		return semanticResolutionPolicy{}, false
	}
	var result semanticResolutionPolicy
	for _, policy := range policies {
		if !policy.valid {
			return semanticResolutionPolicy{}, false
		}
		var ok bool
		switch policy.kind {
		case resolutionPolicyKeepFirst:
			if kind == destinationKindSequence {
				return semanticResolutionPolicy{}, false
			}
			result, ok = result.withDuplicate(duplicateResolutionKeepFirst)
		case resolutionPolicyKeepLast:
			if kind == destinationKindSequence {
				return semanticResolutionPolicy{}, false
			}
			result, ok = result.withDuplicate(duplicateResolutionKeepLast)
		case resolutionPolicyRejectMultipleTiers:
			result, ok = result.withRejectMultipleTiers()
		case resolutionPolicyCombineTiers:
			if kind != destinationKindSequence {
				return semanticResolutionPolicy{}, false
			}
			result, ok = result.withTierCombination(policy.order)
		default:
			return semanticResolutionPolicy{}, false
		}
		if !ok {
			return semanticResolutionPolicy{}, false
		}
	}
	return result, true
}

// Values declares destinations, producers, defaults, derivations, resolution policy, environment
// input, and dynamic value domains for the owning command configuration. It is a callback-scoped
// declaration capability; its zero value and retained, concurrent, or post-callback use are invalid.
type Values[C any] struct {
	Config *C

	session *declarationSession
	profile grammarProfileCaseRef
}

// Value declares a scalar destination parsed according to language and bound to storage.
func (v *Values[C]) Value[T any](storage *T, language ValueLanguage[T]) Destination[C, T] {
	normalized, languageErr := normalizeValueLanguage(language)
	var definition destinationDefinition
	var definitionComplete bool
	var domainUses []authoringDomainUse
	if languageErr == nil {
		definition, definitionComplete, domainUses = normalized.scalarDefinition()
	}
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationValue,
		storage:            storage,
		languageValid:      languageErr == nil,
		binding:            binding,
		definition:         definition,
		definitionComplete: definitionComplete,
		domainUses:         domainUses,
		valid:              storage != nil && bindingOK && languageErr == nil,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, T]{
		handle: state,
	}
	return destination
}

// String declares a string destination using the built-in string value language.
func (v *Values[C]) String(storage *string) Destination[C, string] {
	language := Value.String()
	return v.Value(storage, language)
}

// Int declares an int destination using the built-in integer value language.
func (v *Values[C]) Int(storage *int) Destination[C, int] {
	language := Value.Int()
	return v.Value(storage, language)
}

// Uint declares a uint destination using the built-in unsigned-integer value language.
func (v *Values[C]) Uint(storage *uint) Destination[C, uint] {
	language := Value.Uint()
	return v.Value(storage, language)
}

// Bool declares a bool destination using the built-in Boolean value language.
func (v *Values[C]) Bool(storage *bool) Destination[C, bool] {
	language := Value.Bool()
	return v.Value(storage, language)
}

// Sequence declares an ordered sequence destination whose element values use the supplied element language and preserve
// semantic contribution order.
func (v *Values[C]) Sequence[T any](storage *[]T, element ValueLanguage[T]) Destination[C, []T] {
	normalized, languageErr := normalizeValueLanguage(element)
	var definition destinationDefinition
	var definitionComplete bool
	var domainUses []authoringDomainUse
	if languageErr == nil {
		definition, definitionComplete, domainUses = normalized.sequenceDefinition()
	}
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationSequence,
		storage:            storage,
		languageValid:      languageErr == nil,
		binding:            binding,
		definition:         definition,
		definitionComplete: definitionComplete,
		domainUses:         domainUses,
		valid:              storage != nil && bindingOK && languageErr == nil,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, []T]{
		handle: state,
	}
	return destination
}

// Keyed declares a keyed destination using the supplied key/value language.
func (v *Values[C]) Keyed[K comparable, V any](storage *map[K]V, language KeyValueLanguage[K, V]) Destination[C, map[K]V] {
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	languageValid := language.state != nil && language.state.valid
	valid := storage != nil && bindingOK && languageValid
	definition, definitionComplete, domainUses := language.definition()
	destinationValue := destinationDraft{
		kind:               destinationDeclarationKeyed,
		storage:            storage,
		languageValid:      languageValid,
		binding:            binding,
		definition:         definition,
		definitionComplete: definitionComplete,
		domainUses:         domainUses,
		valid:              valid,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, map[K]V]{
		handle: state,
	}
	return destination
}

// Destination declares an opaque typed destination for semantic producers that do not parse CLI
// text directly.
func (v *Values[C]) Destination[T any](storage *T, snapshot func(T) T) Destination[C, T] {
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	var definition destinationDefinition
	if snapshot != nil {
		snapshotValue := func(value any) (any, bool) {
			typed, ok := erasedValue[T](value)
			if !ok {
				return nil, false
			}
			return snapshot(typed), true
		}
		definition = destinationDeclarationOpaque.opaqueDefinition(snapshotValue)
	}
	destinationValue := destinationDraft{
		kind:               destinationDeclarationOpaque,
		storage:            storage,
		binding:            binding,
		definition:         definition,
		definitionComplete: snapshot != nil,
		valid:              storage != nil && bindingOK && snapshot != nil,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, T]{
		handle: state,
	}
	return destination
}

// staticDefaultDeclaration is the inferred fluent owner for one static default producer.
type staticDefaultDeclaration struct {
	state    *declarationSession
	producer valueDirectiveRef
}

func (d staticDefaultDeclaration) Sensitive() staticDefaultDeclaration {
	setSensitive := func(producer *valueDirectiveDraft) {
		producer.sensitive = true
	}
	mutateValueDirective(d.state, d.producer, setSensitive)
	return d
}

// Default adds a static default contribution for destination.
func (v *Values[C]) Default[T any](destination destinationLike[C, T], value T) staticDefaultDeclaration {
	state := destinationHandleOf(destination)
	if state != nil && state.snapshot != nil {
		if snapshot, ok := state.snapshotValue(value); ok {
			if typed, typedOK := erasedValue[T](snapshot); typedOK {
				value = typed
			}
		}
	}
	directive := valueDirectiveDraft{
		kind:  valueDirectiveDefault,
		value: value,
		valid: state != nil,
	}
	producer := stageValueDirective(v.session, v.profile, directive, state)
	declaration := staticDefaultDeclaration{
		state:    v.session,
		producer: producer,
	}
	return declaration
}

// ResolveWith sets the explicit resolution policy sequence for destination.
func (v *Values[C]) ResolveWith[T any](destination destinationLike[C, T], policies ...ResolutionPolicy) {
	state := destinationHandleOf(destination)
	directive := valueDirectiveDraft{
		kind:     valueDirectiveResolution,
		policies: append([]ResolutionPolicy(nil), policies...),
		valid:    state != nil && len(policies) != 0,
	}
	stageValueDirective(v.session, v.profile, directive, state)
}

// Domain declares a dynamic finite value domain produced from read-only configuration and the
// listed dependencies.
func (v *Values[C]) Domain[T comparable](provide func(context.Context, *C, Dependencies, *ValueDomainBuilder[T]) error, dependencies ...Dependency) ValueDomain[T] {
	return stageDynamicValueDomain(v, provide, dependencies)
}

func mutateValueDirective(session *declarationSession, ref valueDirectiveRef, mutate func(*valueDirectiveDraft)) {
	if session == nil || !ref.issued() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, _ commandRef) {
		if !ref.ownedBy(draft.identity) {
			panic("cli: issued value directive reference changed owner")
		}
		record, ok := draft.valueDirectives.resolve(draft, ref)
		if !ok {
			panic("cli: issued value directive draft cannot resolve")
		}
		mutate(record)
	})
}

type resolutionPolicyKind uint8

const (
	resolutionPolicyUnknown resolutionPolicyKind = iota
	resolutionPolicyKeepFirst
	resolutionPolicyKeepLast
	resolutionPolicyRejectMultipleTiers
	resolutionPolicyCombineTiers
)

// ResolutionPolicy is an immutable value-resolution policy constructed by Value.
// Its zero value is invalid.
type ResolutionPolicy struct {
	kind  resolutionPolicyKind
	order ResolutionTierOrder
	valid bool
}

// ResolutionTierOrder controls the precedence direction used when combining values across
// resolution tiers. Its zero value is invalid.
type ResolutionTierOrder uint8

// ResolutionTierLowerFirst combines values from lower precedence toward higher
// precedence. ResolutionTierHigherFirst combines them from higher precedence toward
// lower precedence.
const (
	resolutionTierOrderUnknown ResolutionTierOrder = iota
	ResolutionTierLowerFirst
	ResolutionTierHigherFirst
)

// valueConstructors is the stateless namespace behind Value and constructs value languages, domains,
// keyed languages, and resolution policies.
type valueConstructors struct{}

// Value provides built-in value languages, value domains, keyed languages, and resolution
// policies.
var Value valueConstructors

// Bool returns the built-in boolean value language.
func (valueConstructors) Bool() ValueLanguage[bool] {
	language := builtinValueLanguage[bool]{
		name: builtinValueLanguageNameBool,
	}
	return language
}

// Int returns the built-in signed-integer value language.
func (valueConstructors) Int() ValueLanguage[int] {
	language := builtinValueLanguage[int]{
		name: builtinValueLanguageNameInt,
	}
	return language
}

// Uint returns the built-in unsigned-integer value language.
func (valueConstructors) Uint() ValueLanguage[uint] {
	language := builtinValueLanguage[uint]{
		name: builtinValueLanguageNameUint,
	}
	return language
}

// String returns the built-in string value language.
func (valueConstructors) String() ValueLanguage[string] {
	language := builtinValueLanguage[string]{
		name: builtinValueLanguageNameString,
	}
	return language
}

// Assign returns the identity snapshot policy for immutable or value-semantic T values.
func (valueConstructors) Assign[T any]() func(T) T {
	return func(value T) T { return value }
}

// Domain declares and returns a finite comparable value domain using the callback-scoped builder.
func (valueConstructors) Domain[T comparable](snapshot func(T) T, declare func(*ValueDomainBuilder[T])) ValueDomain[T] {
	return stageValueDomain(snapshot, declare)
}

// Keyed constructs a keyed language from the key and value scalar languages.
func (valueConstructors) Keyed[K comparable, V any](key ValueLanguage[K], value ValueLanguage[V]) KeyValueLanguage[K, V] {
	return stageKeyValueLanguage(key, value)
}

func stageKeyValueLanguage[K comparable, V any](key ValueLanguage[K], value ValueLanguage[V]) KeyValueLanguage[K, V] {
	state := &keyValueLanguageState{
		key:       key,
		value:     value,
		separator: "=",
		valid:     key != nil && value != nil,
	}
	language := KeyValueLanguage[K, V]{
		state: state,
	}
	return language
}

// KeepFirst selects the first candidate when multiple candidates contribute at the same resolution tier.
func (valueConstructors) KeepFirst() ResolutionPolicy {
	policy := ResolutionPolicy{
		kind:  resolutionPolicyKeepFirst,
		valid: true,
	}
	return policy
}

// KeepLast selects the last candidate when multiple candidates contribute at the same resolution tier.
func (valueConstructors) KeepLast() ResolutionPolicy {
	policy := ResolutionPolicy{
		kind:  resolutionPolicyKeepLast,
		valid: true,
	}
	return policy
}

// RejectMultipleTiers rejects resolution when more than one resolution tier contributes a value.
func (valueConstructors) RejectMultipleTiers() ResolutionPolicy {
	policy := ResolutionPolicy{
		kind:  resolutionPolicyRejectMultipleTiers,
		valid: true,
	}
	return policy
}

// CombineTiers combines values from all contributing resolution tiers in the declared precedence order.
func (valueConstructors) CombineTiers(order ResolutionTierOrder) ResolutionPolicy {
	valid := order == ResolutionTierLowerFirst || order == ResolutionTierHigherFirst
	result := ResolutionPolicy{
		kind:  resolutionPolicyCombineTiers,
		order: order,
		valid: valid,
	}

	return result
}

func (k destinationDeclarationKind) opaqueDefinition(snapshot func(any) (any, bool)) destinationDefinition {
	if snapshot == nil {
		panic("cli: invalid destination snapshot")
	}
	var kind destinationKind
	switch k {
	case destinationDeclarationOpaque:
		kind = destinationKindOpaque
	case destinationDeclarationDerived:
		kind = destinationKindDerived
	case destinationDeclarationOptionalDerived:
		kind = destinationKindOptionalDerived
	case destinationDeclarationFactRequired:
		kind = destinationKindFactRequired
	case destinationDeclarationFactResolved:
		kind = destinationKindFactResolved
	default:
		panic("cli: invalid destination definition")
	}
	payload := opaqueDestinationPayload{
		kind: kind,
	}
	definition := destinationDefinition{
		payload:  payload,
		snapshot: snapshot,
	}
	return definition
}

func assignmentDefinition[T any](kind destinationDeclarationKind) destinationDefinition {
	snapshotValue := func(value any) (any, bool) {
		typed, ok := erasedValue[T](value)
		if !ok {
			return nil, false
		}
		return typed, true
	}
	return kind.opaqueDefinition(snapshotValue)
}

type valueDirectiveKind uint8

const (
	valueDirectiveInvalid valueDirectiveKind = iota
	valueDirectiveDefault
	valueDirectiveComputedDefault
	valueDirectiveOptionalComputedDefault
	valueDirectiveResolution
	valueDirectiveEnvironment
	valueDirectiveEnvironmentPrefix
)

func stageValueDirective(session *declarationSession, profile grammarProfileCaseRef, directive valueDirectiveDraft, destination *destinationHandle) valueDirectiveRef {
	if session == nil {
		panicBuilderMisuse()
	}
	if destination == nil {
		return valueDirectiveRef{}
	}

	var ref valueDirectiveRef
	session.use(func(draft *declarationDraft, command commandRef) {
		relation, relationOK := draft.captureDestination(destination)
		frozen, computationOK := directive.computation.freeze(draft)
		position := draft.nextPosition()
		directiveValue := snapshotMutableValue(directive.value)
		record := valueDirectiveDraft{
			position:         position,
			command:          command,
			profile:          profile,
			kind:             directive.kind,
			destination:      relation,
			value:            directiveValue,
			computation:      frozen,
			policies:         append([]ResolutionPolicy(nil), directive.policies...),
			name:             directive.name,
			sensitive:        directive.sensitive,
			environmentShape: directive.environmentShape,
			delimiter:        directive.delimiter,
			valid:            directive.valid && relationOK && computationOK,
		}
		ref = draft.valueDirectives.append(draft, record)
	})
	return ref
}

func (c *declarationCandidate) validateDestinationProducers(commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord, ordered []destinationRecord) []rejection {
	var rejections []rejection
	type producerEdge struct {
		target      ValueID
		constraints map[CommandID]GrammarProfileID
	}
	adjacency := make(map[ValueID][]producerEdge, len(ordered))
	profiles := make(map[GrammarProfileID]grammarProfileRecord, len(c.input.GrammarProfiles))
	for _, profile := range c.input.GrammarProfiles {
		profiles[profile.meta.id] = profile
	}
	activationProfiles := c.commandActivationProfiles(commands)
	constraintsFor := func(command CommandID, profile GrammarProfileID) (map[CommandID]GrammarProfileID, bool) {
		constraints := make(map[CommandID]GrammarProfileID)
		add := func(candidate GrammarProfileID) bool {
			if !candidate.present() {
				return true
			}
			record, ok := profiles[candidate]
			if !ok {
				return false
			}
			if prior, exists := constraints[record.command]; exists && prior != candidate {
				return false
			}
			constraints[record.command] = candidate
			return true
		}
		for _, active := range activationProfiles[command] {
			if !add(active) {
				return nil, false
			}
		}
		if !add(profile) {
			return nil, false
		}
		return constraints, true
	}
	for _, record := range ordered {
		for _, producer := range record.producers {
			ownerProfile := producer.profile
			if !ownerProfile.present() {
				ownerProfile = record.meta.profile
			}
			constraints, constraintsOK := constraintsFor(record.command, ownerProfile)
			if !constraintsOK {
				rejection := semanticRejection(record.meta.position)
				rejections = append(rejections, rejection)
			}
			seen := make(map[ValueID]struct{})
			for _, dependency := range producer.requirements() {
				target, ok := destinations[dependency.destination]
				if !ok {
					rejection := semanticRejection(record.meta.position)
					rejections = append(rejections, rejection)
					continue
				}
				if _, duplicate := seen[target.meta.id]; duplicate {
					rejection := semanticRejection(record.meta.position)
					rejections = append(rejections, rejection)
					continue
				}
				seen[target.meta.id] = struct{}{}
				if !commandSameOrAncestor(commands, target.command, record.command) {
					rejection := semanticRejection(record.meta.position)
					rejections = append(rejections, rejection)
					continue
				}
				if constraintsOK {
					adjacency[record.meta.id] = append(adjacency[record.meta.id], producerEdge{
						target:      target.meta.id,
						constraints: constraints,
					})
				}
			}
		}
	}

	// A domain-backed destination cannot settle until its domain callback has
	// obtained the declared dependencies. These are edges in the same graph
	// as computed producers, not a separate declaration-cycle policy.
	for _, domain := range c.input.ValueDomains {
		definition, dynamic := domain.DynamicDefinition()
		if !dynamic {
			continue
		}
		for _, use := range domain.uses {
			record, ok := destinations[use.destination]
			if !ok {
				continue
			}
			constraints, valid := constraintsFor(record.command, record.meta.profile)
			if !valid {
				continue
			}
			for _, dependency := range definition.dependencies {
				if _, ok := destinations[dependency.destination]; !ok {
					continue
				}
				edge := producerEdge{
					target:      dependency.destination,
					constraints: constraints,
				}
				adjacency[record.meta.id] = append(adjacency[record.meta.id], edge)
			}
		}
	}

	mergeConstraints := func(base, addition map[CommandID]GrammarProfileID) (map[CommandID]GrammarProfileID, bool) {
		result := make(map[CommandID]GrammarProfileID, len(base)+len(addition))
		maps.Copy(result, base)
		for command, profile := range addition {
			if prior, exists := result[command]; exists && prior != profile {
				return nil, false
			}
			result[command] = profile
		}
		return result, true
	}
	var cycleFrom func(start, current ValueID, path map[ValueID]struct{}, constraints map[CommandID]GrammarProfileID) bool
	cycleFrom = func(start, current ValueID, path map[ValueID]struct{}, constraints map[CommandID]GrammarProfileID) bool {
		for _, edge := range adjacency[current] {
			merged, compatible := mergeConstraints(constraints, edge.constraints)
			if !compatible {
				continue
			}
			if edge.target == start {
				return true
			}
			if _, seen := path[edge.target]; seen {
				continue
			}
			path[edge.target] = struct{}{}
			if cycleFrom(start, edge.target, path, merged) {
				return true
			}
			delete(path, edge.target)
		}
		return false
	}
	for _, record := range ordered {
		path := map[ValueID]struct{}{record.meta.id: {}}
		if cycleFrom(record.meta.id, record.meta.id, path, nil) {
			rejection := semanticRejection(record.meta.position)
			rejections = append(rejections, rejection)
			break
		}
	}
	return rejections
}

var (
	errInvalidValueLanguageInput = errors.New("semantic: invalid value language input")
	errValueLanguageTypeMismatch = errors.New("semantic: value language type mismatch")
)

// valueEquality is semantic equality captured before typed authoring values are erased.
// It is retained with the semantic record so declaration validation and runtime selection
// use the same typed relation rather than rediscovering equality from any.
type valueEquality func(any, any) bool

// comparableValueEquality captures == for T while T is still known.
func comparableValueEquality[T comparable]() valueEquality {
	return func(left, right any) bool {
		leftTyped, leftOK := erasedValue[T](left)
		rightTyped, rightOK := erasedValue[T](right)
		return leftOK && rightOK && leftTyped == rightTyped
	}
}

// Equal compares two erased values using the typed equality relation captured
// at authoring time.
func (e valueEquality) Equal(left, right any) bool {
	return e != nil && e(left, right)
}

type destinationKind uint8

const (
	destinationKindUnknown destinationKind = iota
	destinationKindScalar
	destinationKindSequence
	destinationKindKeyed
	destinationKindOpaque
	destinationKindDerived
	destinationKindOptionalDerived
	destinationKindFactRequired
	destinationKindFactResolved
)

func acceptValueType(kind ValueKind, name string) ValueType {
	unknownKind := kind == ValueKindUnknown
	namedNonCustom := kind != ValueKindCustom && name != ""
	if unknownKind || namedNonCustom {
		panic("semantic: invalid value type")
	}
	valueType := ValueType{
		Kind: kind,
		Name: name,
	}
	return valueType
}

func (v ValueType) valid() bool {
	knownKind := v.Kind != ValueKindUnknown
	completeType := v.Kind == ValueKindCustom || v.Name == ""
	return knownKind && completeType
}

type valueLanguageKind uint8

const (
	valueLanguageKindUnknown valueLanguageKind = iota
	valueLanguageKindBuiltin
	valueLanguageKindCodec
	valueLanguageKindDomain
)

// valueLanguage is the destination-bound erased form of a typed language.
// Dynamic domains carry only a marker until materialization; executable
// languages retain their already-typed callback and snapshot policy.
type valueLanguagePayload interface{ valueLanguagePayload() }

type executableValueLanguage struct {
	evaluate func(string) conversionOutcome
	format   func(any) (formattedValue, bool)
	snapshot func(any) (any, bool)
}

type deferredDomainValueLanguage struct {
	snapshot func(any) (any, bool)
}

func (*executableValueLanguage) valueLanguagePayload()    {}
func (deferredDomainValueLanguage) valueLanguagePayload() {}

type valueLanguage struct {
	kind    valueLanguageKind
	name    string
	payload valueLanguagePayload
}

func (p *executableValueLanguage) valid() bool {
	if p.evaluate == nil {
		return false
	}
	if p.format == nil {
		return false
	}
	return p.snapshot != nil
}

func (p *executableValueLanguage) snapshotOutcome(outcome conversionOutcome) conversionOutcome {
	if outcome.kind != conversionOutcomeAccepted {
		return outcome
	}

	snapshot, valid := p.snapshot(outcome.value)
	if !valid {
		return failedConversion(errValueLanguageTypeMismatch)
	}

	outcome.value = snapshot
	return outcome
}

func acceptValueLanguage(kind valueLanguageKind, name string, evaluate func(string) conversionOutcome, format func(any) (formattedValue, bool), snapshot func(any) (any, bool)) valueLanguage {
	if kind == valueLanguageKindUnknown {
		panic("semantic: invalid value language")
	}
	payload := &executableValueLanguage{
		evaluate: evaluate,
		format:   format,
		snapshot: snapshot,
	}
	if !payload.valid() {
		panic("semantic: invalid value language")
	}
	language := valueLanguage{
		kind:    kind,
		name:    name,
		payload: payload,
	}
	return language
}

func (l valueLanguage) Valid() bool {
	if l.kind == valueLanguageKindUnknown {
		return false
	}
	switch payload := l.payload.(type) {
	case *executableValueLanguage:
		return payload.valid()
	case deferredDomainValueLanguage:
		if l.kind != valueLanguageKindDomain {
			return false
		}
		return payload.snapshot != nil
	default:
		return false
	}
}

func (l valueLanguage) DynamicDomain() bool {
	_, ok := l.payload.(deferredDomainValueLanguage)
	return l.kind == valueLanguageKindDomain && ok
}

func (l valueLanguage) Snapshot(value any) (any, bool) {
	if l.kind == valueLanguageKindUnknown {
		return nil, false
	}
	switch payload := l.payload.(type) {
	case *executableValueLanguage:
		if !payload.valid() {
			return nil, false
		}
		return payload.snapshot(value)
	case deferredDomainValueLanguage:
		if l.kind != valueLanguageKindDomain {
			return nil, false
		}
		if payload.snapshot == nil {
			return nil, false
		}
		return payload.snapshot(value)
	default:
		return nil, false
	}
}

func (*executableValueLanguage) conversionExecutable() {}

func (l valueLanguage) executable() (*executableValueLanguage, bool) {
	if l.kind == valueLanguageKindUnknown {
		return nil, false
	}
	payload, ok := l.payload.(*executableValueLanguage)
	if !ok {
		return nil, false
	}
	valid := payload.valid()
	return payload, valid
}

// A finite-domain formatter establishes the canonical declaration as well as
// its spelling. Other languages establish text only.
type formattedValue struct {
	text  string
	match domainEntryMatch
}

func (l valueLanguage) Format(value any) (string, error) {
	formatted, err := l.formatValue(value)
	return formatted.text, err
}

// canonicalRepresentation is the typed representation lookup owned by the
// accepted language. For a finite domain the formatter is an exact captured
// equality membership test; for a built-in or codec language it is the
// canonical formatter. A missing result is a valid negative representation
// outcome, not an inferred topology error.
func (l valueLanguage) canonicalRepresentation(value any) (formattedValue, bool) {
	payload, ok := l.executable()
	if !ok {
		return formattedValue{}, false
	}
	return payload.format(value)
}

func (l valueLanguage) formatValue(value any) (formattedValue, error) {
	payload, ok := l.executable()
	if !ok {
		return formattedValue{}, errInvalidValueLanguageInput
	}
	formatted, ok := payload.format(value)
	if !ok {
		return formattedValue{}, errValueLanguageTypeMismatch
	}
	return formatted, nil
}

func (l valueLanguage) valueType() ValueType {
	switch l.kind {
	case valueLanguageKindBuiltin:
		switch l.name {
		case "bool":
			return acceptValueType(ValueKindBool, "")
		case "int":
			return acceptValueType(ValueKindInt, "")
		case "uint":
			return acceptValueType(ValueKindUint, "")
		case "string":
			return acceptValueType(ValueKindString, "")
		default:
			panic("semantic: unsupported builtin value language")
		}
	case valueLanguageKindCodec:
		return acceptValueType(ValueKindCustom, l.name)
	case valueLanguageKindDomain:
		// A finite domain is a custom CLI-level value whose canonical domain
		// identity, rather than a codec name, is carried separately by the
		// destination-domain relationship.
		return acceptValueType(ValueKindCustom, "")
	default:
		return ValueType{}
	}
}

type keyedValueLanguage struct {
	key          valueLanguage
	value        valueLanguage
	separator    string
	keyOnly      bool
	keyOnlyValue any
}

// rebind preserves the accepted keyed shape and key-only operand while replacing
// the two languages at the effective-domain boundary.
func (l keyedValueLanguage) rebind(key, value valueLanguage) (keyedValueLanguage, bool) {
	if l.keyOnly && value.kind == valueLanguageKindDomain {
		if _, err := value.Format(l.keyOnlyValue); err != nil {
			return keyedValueLanguage{}, false
		}
	}
	l.key = key
	l.value = value
	return l, true
}

func (l keyedValueLanguage) Valid() bool {
	if !l.key.Valid() {
		return false
	}
	if !l.value.Valid() {
		return false
	}
	return l.separator != ""
}

func (l keyedValueLanguage) KeyOnly() (any, bool) {
	return l.keyOnlyValue, l.keyOnly
}

type duplicateResolutionPolicy uint8

const (
	duplicateResolutionDefault duplicateResolutionPolicy = iota
	duplicateResolutionKeepFirst
	duplicateResolutionKeepLast
)

// semanticResolutionPolicy is the normalized set of independent destination policy
// dimensions. Its zero value is the default policy.
type semanticResolutionPolicy struct {
	duplicate           duplicateResolutionPolicy
	rejectMultipleTiers bool
	combination         ResolutionTierOrder
}

func (p semanticResolutionPolicy) withDuplicate(duplicate duplicateResolutionPolicy) (semanticResolutionPolicy, bool) {
	if duplicate != duplicateResolutionKeepFirst && duplicate != duplicateResolutionKeepLast {
		return semanticResolutionPolicy{}, false
	}
	if p.duplicate != duplicateResolutionDefault {
		return semanticResolutionPolicy{}, false
	}
	p.duplicate = duplicate
	return p, true
}

func (p semanticResolutionPolicy) withRejectMultipleTiers() (semanticResolutionPolicy, bool) {
	if p.rejectMultipleTiers {
		return semanticResolutionPolicy{}, false
	}
	p.rejectMultipleTiers = true
	return p, true
}

func (p semanticResolutionPolicy) withTierCombination(order ResolutionTierOrder) (semanticResolutionPolicy, bool) {
	if order != ResolutionTierLowerFirst && order != ResolutionTierHigherFirst {
		return semanticResolutionPolicy{}, false
	}
	if p.combination != resolutionTierOrderUnknown {
		return semanticResolutionPolicy{}, false
	}
	p.combination = order
	return p, true
}

func (p semanticResolutionPolicy) merge(addition semanticResolutionPolicy) (semanticResolutionPolicy, bool) {
	result := p
	var ok bool
	if addition.duplicate != duplicateResolutionDefault {
		result, ok = result.withDuplicate(addition.duplicate)
		if !ok {
			return semanticResolutionPolicy{}, false
		}
	}
	if addition.rejectMultipleTiers {
		result, ok = result.withRejectMultipleTiers()
		if !ok {
			return semanticResolutionPolicy{}, false
		}
	}
	if addition.combination != resolutionTierOrderUnknown {
		result, ok = result.withTierCombination(addition.combination)
		if !ok {
			return semanticResolutionPolicy{}, false
		}
	}
	return result, true
}

// keyedValueEntry is one keyed value pair in a keyed destination value.
type keyedValueEntry struct {
	Key   any
	Value any
}

// Accepted destination definitions preserve the independent resolution and
// snapshot policies while making their scalar, sequence, keyed and opaque
// payloads mutually exclusive. Authoring drafts remain malformed-capable.
type destinationPayload interface{ destinationPayload() }

type scalarDestinationPayload struct {
	language valueLanguage
}

type sequenceDestinationPayload struct {
	language valueLanguage
	pack     func([]any) (any, bool)
	unpack   func(any) ([]any, bool)
}

type keyedDestinationPayload struct {
	language keyedValueLanguage
	pack     func([]keyedValueEntry) (any, bool)
	unpack   func(any) ([]keyedValueEntry, bool)
	equal    func(any, any) bool
}

type opaqueDestinationPayload struct{ kind destinationKind }

func (scalarDestinationPayload) destinationPayload()   {}
func (sequenceDestinationPayload) destinationPayload() {}
func (keyedDestinationPayload) destinationPayload()    {}
func (opaqueDestinationPayload) destinationPayload()   {}

type destinationDefinition struct {
	payload    destinationPayload
	valueType  ValueType
	resolution semanticResolutionPolicy
	snapshot   func(any) (any, bool)
}

// countDestinationDefinition is immutable by use; each declaration receives its own value copy.
var countDestinationDefinition = destinationDefinition{ //nolint:gochecknoglobals // Immutable-by-use count declaration.
	payload: opaqueDestinationPayload{
		kind: destinationKindOpaque,
	},
	valueType: ValueType{
		Kind: ValueKindCount,
	},
	snapshot: func(value any) (any, bool) { return snapshotMutableValue(value), true },
}

// Snapshot detaches a destination value according to its typed ownership policy.
func (d destinationDefinition) Snapshot(value any) (any, bool) {
	if !d.Valid() {
		return nil, false
	}
	if d.snapshot == nil {
		return nil, false
	}
	return d.snapshot(value)
}

func (d destinationDefinition) PackSequence(values []any) (any, bool) {
	shape, ok := d.payload.(sequenceDestinationPayload)
	if !ok {
		return nil, false
	}
	if shape.pack == nil {
		return nil, false
	}
	return shape.pack(values)
}

func (d destinationDefinition) UnpackSequence(value any) ([]any, bool) {
	shape, ok := d.payload.(sequenceDestinationPayload)
	if !ok {
		return nil, false
	}
	if shape.unpack == nil {
		return nil, false
	}
	return shape.unpack(value)
}

func (d destinationDefinition) PackKeyed(entries []keyedValueEntry) (any, bool) {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return nil, false
	}
	if shape.pack == nil {
		return nil, false
	}
	return shape.pack(entries)
}

func (d destinationDefinition) unpackKeyedEntries(value any) ([]keyedValueEntry, bool) {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return nil, false
	}
	if shape.unpack == nil {
		return nil, false
	}
	return shape.unpack(value)
}

type canonicalKeyedEntry struct {
	index int
	text  string
	entry keyedValueEntry
}

// canonicalKeyedEntries establishes effective-language uniqueness and order
// once. Static projection consumes the same canonical text used for ordering.
func (d destinationDefinition) canonicalKeyedEntries(value any) ([]canonicalKeyedEntry, error) {
	entries, ok := d.unpackKeyedEntries(value)
	if !ok {
		return nil, errValueLanguageTypeMismatch
	}
	ordered, _, err := d.canonicalKeyedEntriesFor(entries)
	if err != nil {
		return nil, err
	}
	compareOrdered := func(left, right canonicalKeyedEntry) int { return cmp.Compare(left.text, right.text) }
	slices.SortFunc(ordered, compareOrdered)
	return ordered, nil
}

// Preserve input order until the caller actually needs canonical ordering.
// The collision indices name the two distinct entries in that input.
func (d destinationDefinition) canonicalKeyedEntriesFor(entries []keyedValueEntry) ([]canonicalKeyedEntry, []int, error) {
	language, ok := d.KeyedLanguage()
	if !ok {
		return nil, nil, errValueLanguageTypeMismatch
	}
	for i, entry := range entries {
		if !d.EqualKey(entry.Key, entry.Key) {
			return nil, []int{i}, errInvalidKeyedKey
		}
	}
	canonical := make([]canonicalKeyedEntry, len(entries))
	seen := make(map[string]int, len(entries))
	keyLanguage := language.key
	for i, entry := range entries {
		text, err := keyLanguage.Format(entry.Key)
		if err != nil {
			if keyLanguage.kind == valueLanguageKindDomain && !keyLanguage.DynamicDomain() {
				return nil, []int{i}, errDomainContributionMembership
			}
			return nil, []int{i}, err
		}
		if first, duplicate := seen[text]; duplicate {
			indices := []int{first, i}
			failure := canonicalKeyCollisionError{
				first:  first,
				second: i,
			}
			return nil, indices, failure
		}
		seen[text] = i
		canonical[i] = canonicalKeyedEntry{
			index: i,
			text:  text,
			entry: entry,
		}
	}
	return canonical, nil, nil
}

func (d destinationDefinition) UnpackKeyed(value any) ([]keyedValueEntry, error) {
	ordered, err := d.canonicalKeyedEntries(value)
	if err != nil {
		return nil, err
	}
	entries := make([]keyedValueEntry, len(ordered))
	for i, item := range ordered {
		entries[i] = item.entry
	}
	return entries, nil
}

func (d destinationDefinition) EqualKey(left, right any) bool {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return false
	}
	if shape.equal == nil {
		return false
	}
	return shape.equal(left, right)
}

// rebindLanguage changes the release-effective language, not its collection shape.
func (d destinationDefinition) rebindLanguage(language valueLanguage) destinationDefinition {
	switch shape := d.payload.(type) {
	case scalarDestinationPayload:
		shape.language = language
		d.payload = shape
		d.valueType = language.valueType()
		d.snapshot = language.Snapshot
	case sequenceDestinationPayload:
		shape.language = language
		d.payload = shape
	default:
		panic("semantic: invalid destination language replacement")
	}
	return d
}

func (d destinationDefinition) rebindKeyedLanguage(language keyedValueLanguage) destinationDefinition {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		panic("semantic: invalid keyed destination language replacement")
	}
	shape.language = language
	d.payload = shape
	return d
}

func (d destinationDefinition) Valid() bool {
	switch shape := d.payload.(type) {
	case scalarDestinationPayload:
		return shape.language.Valid()
	case sequenceDestinationPayload:
		if !shape.language.Valid() {
			return false
		}
		if shape.pack == nil {
			return false
		}
		if shape.unpack == nil {
			return false
		}
		return d.snapshot != nil
	case keyedDestinationPayload:
		if !shape.language.Valid() {
			return false
		}
		if shape.pack == nil {
			return false
		}
		if shape.unpack == nil {
			return false
		}
		if shape.equal == nil {
			return false
		}
		return d.snapshot != nil
	case opaqueDestinationPayload:
		switch shape.kind {
		case destinationKindOpaque, destinationKindDerived, destinationKindOptionalDerived, destinationKindFactRequired, destinationKindFactResolved:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func (d destinationDefinition) Kind() destinationKind {
	switch shape := d.payload.(type) {
	case scalarDestinationPayload:
		return destinationKindScalar
	case sequenceDestinationPayload:
		return destinationKindSequence
	case keyedDestinationPayload:
		return destinationKindKeyed
	case opaqueDestinationPayload:
		return shape.kind
	default:
		return destinationKindUnknown
	}
}

func (d destinationDefinition) ValueType() (ValueType, bool) {
	valid := d.valueType.valid()
	return d.valueType, valid
}

func (d destinationDefinition) Language() (valueLanguage, bool) {
	switch shape := d.payload.(type) {
	case scalarDestinationPayload:
		return shape.language, true
	case sequenceDestinationPayload:
		return shape.language, true
	default:
		return valueLanguage{}, false
	}
}

func (d destinationDefinition) KeyedLanguage() (keyedValueLanguage, bool) {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return keyedValueLanguage{}, false
	}
	return shape.language, true
}

func (d destinationDefinition) ElementType() (ValueType, bool) {
	shape, ok := d.payload.(sequenceDestinationPayload)
	if !ok {
		return ValueType{}, false
	}
	if !shape.language.Valid() {
		return ValueType{}, false
	}
	valueType := shape.language.valueType()
	valid := valueType.valid()
	return valueType, valid
}

func (d destinationDefinition) KeyType() (ValueType, bool) {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return ValueType{}, false
	}
	if !shape.language.Valid() {
		return ValueType{}, false
	}
	valueType := shape.language.key.valueType()
	valid := valueType.valid()
	return valueType, valid
}

func (d destinationDefinition) KeyedValueType() (ValueType, bool) {
	shape, ok := d.payload.(keyedDestinationPayload)
	if !ok {
		return ValueType{}, false
	}
	if !shape.language.Valid() {
		return ValueType{}, false
	}
	valueType := shape.language.value.valueType()
	valid := valueType.valid()
	return valueType, valid
}

type sourceAnnotationKind uint8

const (
	sourceAnnotationKindUnknown sourceAnnotationKind = iota
	sourceAnnotationKindKey
	sourceAnnotationKindLocation
	sourceAnnotationKindText
)

func (k sourceAnnotationKind) valid() bool {
	return k == sourceAnnotationKindKey || k == sourceAnnotationKindLocation || k == sourceAnnotationKindText
}

type sourceAnnotation struct {
	kind  sourceAnnotationKind
	value string
}

type semanticProducerSource struct {
	annotations []sourceAnnotation
	sensitive   bool
}

func (s semanticProducerSource) snapshot() semanticProducerSource {
	s.annotations = append([]sourceAnnotation(nil), s.annotations...)
	return s
}

type declaredProducerKind uint8

const (
	declaredProducerKindUnknown declaredProducerKind = iota
	declaredProducerKindDefault
	declaredProducerKindComputedDefault
	declaredProducerKindOptionalComputedDefault
	declaredProducerKindDerived
	declaredProducerKindOptionalDerived
	declaredProducerKindFact
)

type dependencyRequirement struct {
	destination ValueID
	optional    bool
}

func acceptDependencyRequirement(destination ValueID, optional bool) dependencyRequirement {
	mustDestination(destination)
	requirement := dependencyRequirement{
		destination: destination,
		optional:    optional,
	}
	return requirement
}

type valueEvaluation struct {
	value   any
	present bool
}

func valuePresent(value any) valueEvaluation {
	evaluation := valueEvaluation{
		value:   value,
		present: true,
	}
	return evaluation
}

func (e valueEvaluation) Value() (any, bool) { return e.value, e.present }

type valueProducer func(context.Context, any, Dependencies) (valueEvaluation, error)

// valueProducerRecord is an immutable canonical producer plan. The authoring
// boundary has already erased the exact typed callback relationship.
type valueProducerPayload interface{ valueProducerPayload() }

type (
	staticProducerValue            struct{ value any }
	executableProducerDependencies struct{ dependencies []dependencyRequirement }
)

func (staticProducerValue) valueProducerPayload()             {}
func (*executableProducerDependencies) valueProducerPayload() {}

type valueProducerRecord struct {
	kind    declaredProducerKind
	payload valueProducerPayload
	source  semanticProducerSource
	profile GrammarProfileID
}

func acceptStaticValueProducer(kind declaredProducerKind, value any, source semanticProducerSource) valueProducerRecord {
	if kind != declaredProducerKindDefault {
		panic("semantic: invalid static value producer")
	}
	payload := staticProducerValue{
		value: value,
	}
	record := valueProducerRecord{
		kind:    kind,
		payload: payload,
		source:  source,
	}
	return record
}

func acceptValueProducer(kind declaredProducerKind, dependencies []dependencyRequirement, source semanticProducerSource) valueProducerRecord {
	switch kind {
	case declaredProducerKindComputedDefault, declaredProducerKindOptionalComputedDefault,
		declaredProducerKindDerived, declaredProducerKindOptionalDerived, declaredProducerKindFact:
	default:
		panic("semantic: invalid executable value producer")
	}
	payload := &executableProducerDependencies{
		dependencies: append([]dependencyRequirement(nil), dependencies...),
	}
	record := valueProducerRecord{
		kind:    kind,
		payload: payload,
		source:  source,
	}
	return record
}

func (p valueProducerRecord) Valid() bool {
	switch p.kind {
	case declaredProducerKindDefault:
		_, ok := p.payload.(staticProducerValue)
		return ok
	case declaredProducerKindComputedDefault, declaredProducerKindOptionalComputedDefault,
		declaredProducerKindDerived, declaredProducerKindOptionalDerived, declaredProducerKindFact:
		payload, ok := p.payload.(*executableProducerDependencies)
		return ok && payload != nil
	default:
		return false
	}
}

func (p valueProducerRecord) requirements() []dependencyRequirement {
	payload, ok := p.payload.(*executableProducerDependencies)
	if !ok {
		return nil
	}
	if payload == nil {
		return nil
	}
	return payload.dependencies
}

func (p valueProducerRecord) Static() (any, bool) {
	payload, ok := p.payload.(staticProducerValue)
	if !ok || p.kind != declaredProducerKindDefault {
		return nil, false
	}
	return payload.value, true
}

// snapshotMutableValue detaches the small set of framework-owned mutable representations that
// cross erased internal boundaries without a destination snapshot. User value semantics are not
// discovered here: arbitrary slices/maps must carry the typed snapshot policy captured by their
// ValueLanguage or DestinationDefinition before erasure.
func snapshotMutableValue(value any) any {
	switch typed := value.(type) {
	case []string:
		return append([]string(nil), typed...)
	case map[string]string:
		result := make(map[string]string, len(typed))
		maps.Copy(result, typed)
		return result
	default:
		return value
	}
}

var errInvalidValueContribution = errors.New("cli: invalid value contribution")

// ValueContribution is the result of an optional value computation. ContributeValue records a
// present value, including a Go zero value or nil; OmitValue records semantic absence. Its zero
// value is invalid callback output.
type ValueContribution[T any] struct {
	state contributionState
	value T
}

type contributionState uint8

const (
	contributionInvalid contributionState = iota
	contributionValue
	contributionOmitted
)

// ContributeValue returns an optional-computation result containing value, including when value
// is a Go zero value or nil.
func ContributeValue[T any](value T) ValueContribution[T] {
	contribution := ValueContribution[T]{
		state: contributionValue,
		value: value,
	}
	return contribution
}

// OmitValue returns an optional-computation result representing semantic absence.
func OmitValue[T any]() ValueContribution[T] {
	contribution := ValueContribution[T]{
		state: contributionOmitted,
	}
	return contribution
}

// ValueComputation computes one required typed value from read-only configuration and declared
// dependencies during invocation analysis.
type ValueComputation[C, T any] func(context.Context, *C, Dependencies) (T, error)

// OptionalValueComputation computes either a typed contribution or semantic absence from read-only
// configuration and declared dependencies.
type OptionalValueComputation[C, T any] func(context.Context, *C, Dependencies) (ValueContribution[T], error)

// valueComputation is the immutable fluent carrier for one required value computation, source
// annotations, and explicitly declared dependencies.
type valueComputation[C, T any] struct {
	compute      ValueComputation[C, T]
	dependencies []Dependency
	options      []SourceOption
}

// optionalValueComputation is the immutable fluent carrier for one optional value computation,
// source annotations, and explicitly declared dependencies.
type optionalValueComputation[C, T any] struct {
	compute      OptionalValueComputation[C, T]
	dependencies []Dependency
	options      []SourceOption
}

// From replaces the dependencies declared for this required value computation.
func (c valueComputation[C, T]) From(dependencies ...Dependency) valueComputation[C, T] {
	c.dependencies = append([]Dependency(nil), dependencies...)
	return c
}

// From replaces the dependencies declared for this optional value computation.
func (c optionalValueComputation[C, T]) From(dependencies ...Dependency) optionalValueComputation[C, T] {
	c.dependencies = append([]Dependency(nil), dependencies...)
	return c
}

// ComputedBy starts a required value computation with the supplied source annotations.
func (valueConstructors) ComputedBy[C, T any](compute ValueComputation[C, T], options ...SourceOption) valueComputation[C, T] {
	computation := valueComputation[C, T]{
		compute: compute,
		options: append([]SourceOption(nil), options...),
	}
	return computation
}

// OptionallyComputedBy starts an optional value computation whose callback must return ContributeValue
// or OmitValue.
func (valueConstructors) OptionallyComputedBy[C, T any](compute OptionalValueComputation[C, T], options ...SourceOption) optionalValueComputation[C, T] {
	computation := optionalValueComputation[C, T]{
		compute: compute,
		options: append([]SourceOption(nil), options...),
	}
	return computation
}

func (v *Values[C]) ComputedDefault[T any](destination destinationLike[C, T], computation valueComputation[C, T]) {
	state := destinationHandleOf(destination)
	erased, ok := eraseValueComputation(computation)
	directive := valueDirectiveDraft{
		kind:        valueDirectiveComputedDefault,
		computation: erased,
		valid:       state != nil && computation.compute != nil && ok,
	}
	stageValueDirective(v.session, v.profile, directive, state)
}

func (v *Values[C]) OptionalComputedDefault[T any](destination destinationLike[C, T], computation optionalValueComputation[C, T]) {
	state := destinationHandleOf(destination)
	erased, ok := eraseOptionalValueComputation(computation)
	directive := valueDirectiveDraft{
		kind:        valueDirectiveOptionalComputedDefault,
		computation: erased,
		valid:       state != nil && computation.compute != nil && ok,
	}
	stageValueDirective(v.session, v.profile, directive, state)
}

func (v *Values[C]) Derive[T any](storage *T, computation valueComputation[C, T]) Destination[C, T] {
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	erased, ok := eraseValueComputation(computation)
	definition := assignmentDefinition[T](destinationDeclarationDerived)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationDerived,
		storage:            storage,
		computation:        erased,
		binding:            binding,
		definition:         definition,
		definitionComplete: ok,
		valid:              storage != nil && bindingOK && computation.compute != nil && ok,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, T]{
		handle: state,
	}
	return destination
}

func (v *Values[C]) OptionalDerive[T any](storage *T, computation optionalValueComputation[C, T]) Destination[C, T] {
	binding, bindingOK := bindConfigurationStorage(v.Config, storage)
	erased, ok := eraseOptionalValueComputation(computation)
	definition := assignmentDefinition[T](destinationDeclarationOptionalDerived)
	destinationValue := destinationDraft{
		kind:               destinationDeclarationOptionalDerived,
		storage:            storage,
		computation:        erased,
		binding:            binding,
		definition:         definition,
		definitionComplete: ok,
		valid:              storage != nil && bindingOK && computation.compute != nil && ok,
	}
	state := v.session.stageDestination(v.profile, destinationValue)
	destination := Destination[C, T]{
		handle: state,
	}
	return destination
}

type authoringValueEvaluator func(context.Context, any, Dependencies) (any, bool, error)

type authoringValueComputation struct {
	pending      []destinationDependency
	dependencies []authoringDestinationDependency
	source       semanticProducerSource
	evaluate     authoringValueEvaluator
}

func (c authoringValueComputation) freeze(draft *declarationDraft) (authoringValueComputation, bool) {
	if len(c.pending) == 0 {
		return c, true
	}
	dependencies, ok := draft.freezeDependencies(c.pending)
	if !ok {
		return authoringValueComputation{}, false
	}
	c.pending = nil
	c.dependencies = dependencies
	return c, true
}

func eraseValueComputation[C, T any](computation valueComputation[C, T]) (authoringValueComputation, bool) {
	dependencies, ok := dependencyDescriptors(computation.dependencies)
	source, sourceOK := producerSource(computation.options)
	if !ok {
		return authoringValueComputation{}, false
	}
	if !sourceOK {
		return authoringValueComputation{}, false
	}
	if computation.compute == nil {
		return authoringValueComputation{}, false
	}
	evaluate := func(ctx context.Context, raw any, dependencies Dependencies) (any, bool, error) {
		config, ok := raw.(*C)
		if !ok || config == nil {
			panic("cli: invalid value computation configuration")
		}
		value, err := computation.compute(ctx, config, dependencies)
		if err != nil {
			return nil, false, err
		}
		return value, true, nil
	}
	result := authoringValueComputation{
		pending:  dependencies,
		source:   source,
		evaluate: evaluate,
	}
	return result, true
}

func eraseOptionalValueComputation[C, T any](computation optionalValueComputation[C, T]) (authoringValueComputation, bool) {
	dependencies, ok := dependencyDescriptors(computation.dependencies)
	source, sourceOK := producerSource(computation.options)
	if !ok {
		return authoringValueComputation{}, false
	}
	if !sourceOK {
		return authoringValueComputation{}, false
	}
	if computation.compute == nil {
		return authoringValueComputation{}, false
	}
	evaluate := func(ctx context.Context, raw any, dependencies Dependencies) (any, bool, error) {
		config, ok := raw.(*C)
		if !ok || config == nil {
			panic("cli: invalid value computation configuration")
		}
		contribution, err := computation.compute(ctx, config, dependencies)
		if err != nil {
			return nil, false, err
		}
		value, present, valid := contributionResult(contribution)
		if !valid {
			return nil, false, errInvalidValueContribution
		}
		if !present {
			return nil, false, nil
		}
		return value, true, nil
	}
	result := authoringValueComputation{
		pending:  dependencies,
		source:   source,
		evaluate: evaluate,
	}
	return result, true
}
