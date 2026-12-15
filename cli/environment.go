package cli

import (
	"errors"
	"strings"
)

var errIncompleteEnvironmentProducer = errors.New("incomplete environment producer")

// environmentProducerMatch is one exact invocation-environment contribution
// selected by one accepted static environment producer. Matches preserve
// producer declaration order first and prepared environment source order
// second. Conversion and destination resolution remain downstream phases.
type environmentProducerMatch struct {
	Producer     EnvironmentInputID
	Destination  ValueID
	Contribution environmentContribution
	Delimiter    string
	EntryIndex   int
	Name         string
	KeyText      string
	ValueText    string
	Origin       InputOriginID
	Sensitive    bool
}

// matchEnvironment selects raw environment contributions from the effective model.
func (b *branch) matchEnvironment(op *invocation) ([]environmentProducerMatch, error) {
	if op == nil || b == nil {
		panic("invocation: nil operation analysis")
	}

	producers := b.model.EnvironmentInputs()
	if len(producers) == 0 {
		return nil, nil
	}
	var matches []environmentProducerMatch
	appendMatch := func(producer environmentInputRecord, index int, keyText string) {
		entry := op.input.environment[index]
		origin, ok := b.environmentOrigin(index)
		if !ok {
			panic("invocation: missing prepared environment origin")
		}
		match := environmentProducerMatch{
			Producer:     producer.meta.id,
			Destination:  producer.destination,
			Contribution: producer.contribution,
			Delimiter:    producer.delimiter,
			EntryIndex:   index,
			Name:         entry.Name,
			KeyText:      keyText,
			ValueText:    entry.Value,
			Origin:       origin.id,
			Sensitive:    producer.sensitive,
		}
		matches = append(matches, match)
	}
	if len(producers) == 1 && !producers[0].prefix {
		producer := producers[0]
		if producer.selector == "" {
			return nil, errIncompleteEnvironmentProducer
		}
		if producer.contribution == environmentContributionInvalid {
			return nil, errIncompleteEnvironmentProducer
		}
		for index, entry := range op.input.environment {
			keyText, matched := producer.match(entry.Name)
			if !matched {
				continue
			}
			appendMatch(producer, index, keyText)
		}
		return matches, nil
	}
	var hasExact bool
	for _, producer := range producers {
		if producer.selector == "" {
			return nil, errIncompleteEnvironmentProducer
		}
		if producer.contribution == environmentContributionInvalid {
			return nil, errIncompleteEnvironmentProducer
		}
		if !producer.prefix {
			hasExact = true
		}
	}

	type exactEnvironmentEntries struct {
		first    int
		overflow []int
	}
	var exactEntries map[string]exactEnvironmentEntries
	if hasExact && len(op.input.environment) != 0 {
		exactEntries = make(map[string]exactEnvironmentEntries, len(op.input.environment))
		for index, entry := range op.input.environment {
			indexed, exists := exactEntries[entry.Name]
			if !exists {
				exactEntries[entry.Name] = exactEnvironmentEntries{
					first: index,
				}
				continue
			}
			indexed.overflow = append(indexed.overflow, index)
			exactEntries[entry.Name] = indexed
		}
	}

	for _, producer := range producers {
		if !producer.prefix {
			indexed, exists := exactEntries[producer.selector]
			if !exists {
				continue
			}
			appendMatch(producer, indexed.first, "")
			for _, index := range indexed.overflow {
				appendMatch(producer, index, "")
			}
			continue
		}
		for index, entry := range op.input.environment {
			keyText, matched := producer.match(entry.Name)
			if matched {
				appendMatch(producer, index, keyText)
			}
		}
	}
	return matches, nil
}

func (r environmentInputRecord) match(name string) (string, bool) {
	if r.prefix {
		key, ok := strings.CutPrefix(name, r.selector)
		if !ok {
			return "", false
		}
		return key, true
	}
	return "", name == r.selector
}

type environmentInputSyntax struct {
	selector     string
	prefix       bool
	contribution environmentContribution
	delimiter    string
	sensitive    bool
}

func prepareEnvironmentInputSyntax(directive environmentInputAcceptanceInput, destination destinationDefinition) (environmentInputSyntax, bool) {
	if directive.name == "" || strings.ContainsAny(directive.name, "=\x00") {
		return environmentInputSyntax{}, false
	}
	syntax := environmentInputSyntax{
		selector:  directive.name,
		prefix:    directive.kind == valueDirectiveEnvironmentPrefix,
		delimiter: directive.delimiter,
		sensitive: directive.sensitive,
	}
	adapterSet := directive.environmentShape != environmentInputShapeDefault
	if adapterSet && directive.delimiter == "" {
		return environmentInputSyntax{}, false
	}
	switch directive.environmentShape {
	case environmentInputShapeDefault:
	case environmentInputShapeElements:
		syntax.contribution = environmentContributionSequenceElements
	case environmentInputShapeWholeSequence:
		syntax.contribution = environmentContributionWholeSequence
	case environmentInputShapeKeyedEntries:
		syntax.contribution = environmentContributionKeyedEntries
	case environmentInputShapeWholeKeyed:
		syntax.contribution = environmentContributionWholeKeyed
	default:
		return environmentInputSyntax{}, false
	}
	if syntax.prefix {
		if destination.Kind() != destinationKindKeyed {
			return environmentInputSyntax{}, false
		}
		if adapterSet {
			return environmentInputSyntax{}, false
		}
		if language, ok := destination.KeyedLanguage(); !ok || !language.Valid() {
			return environmentInputSyntax{}, false
		}
		syntax.contribution = environmentContributionKeyedEntries
		return syntax, true
	}
	switch destination.Kind() {
	case destinationKindScalar:
		language, ok := destination.Language()
		if !ok {
			return environmentInputSyntax{}, false
		}
		if !language.Valid() {
			return environmentInputSyntax{}, false
		}
		if adapterSet {
			return environmentInputSyntax{}, false
		}
		syntax.contribution = environmentContributionScalar
	case destinationKindSequence:
		language, ok := destination.Language()
		if !ok {
			return environmentInputSyntax{}, false
		}
		if !language.Valid() {
			return environmentInputSyntax{}, false
		}
		if !adapterSet {
			return environmentInputSyntax{}, false
		}
		if syntax.contribution != environmentContributionSequenceElements &&
			syntax.contribution != environmentContributionWholeSequence {
			return environmentInputSyntax{}, false
		}
	case destinationKindKeyed:
		language, ok := destination.KeyedLanguage()
		if !ok {
			return environmentInputSyntax{}, false
		}
		if !language.Valid() {
			return environmentInputSyntax{}, false
		}
		if !adapterSet {
			return environmentInputSyntax{}, false
		}
		if syntax.contribution != environmentContributionKeyedEntries &&
			syntax.contribution != environmentContributionWholeKeyed {
			return environmentInputSyntax{}, false
		}
	default:
		return environmentInputSyntax{}, false
	}
	return syntax, true
}

type environmentInputAcceptanceInput struct {
	kind             valueDirectiveKind
	name             string
	sensitive        bool
	environmentShape environmentInputShape
	delimiter        string
}

func (d valueDirectiveDraft) environmentInput() (environmentInputAcceptanceInput, bool) {
	if !d.valid {
		return environmentInputAcceptanceInput{}, false
	}
	input := environmentInputAcceptanceInput{
		kind:             d.kind,
		name:             d.name,
		sensitive:        d.sensitive,
		environmentShape: d.environmentShape,
		delimiter:        d.delimiter,
	}

	return input, true
}

// EnvironmentInputDeclaration identifies one staged environment-input producer for a destination.
// It may participate in replacement relationships within its owning scope. The zero value is
// invalid; copies identify the same declaration, and retained, concurrent, or cross-scope use is
// builder lifecycle misuse.
type EnvironmentInputDeclaration[C, T any] struct {
	state    *declarationSession
	producer valueDirectiveRef
}

// EnvironmentPrefixDeclaration identifies a prefix-matched keyed environment producer.
type EnvironmentPrefixDeclaration[C any, K comparable, V any] struct {
	state    *declarationSession
	producer valueDirectiveRef
}

type environmentInputShape uint8

const (
	environmentInputShapeDefault environmentInputShape = iota
	environmentInputShapeElements
	environmentInputShapeWholeSequence
	environmentInputShapeKeyedEntries
	environmentInputShapeWholeKeyed
)

// Environment declares an exact environment-variable producer for destination. Environment input
// participates in ordinary value resolution and preserves environment-entry provenance.
func (v *Values[C]) Environment[T any](destination destinationLike[C, T], name string) EnvironmentInputDeclaration[C, T] {
	state := destinationHandleOf(destination)
	directive := valueDirectiveDraft{
		kind:  valueDirectiveEnvironment,
		name:  name,
		valid: state != nil && name != "",
	}
	producer := stageValueDirective(v.session, v.profile, directive, state)
	declaration := EnvironmentInputDeclaration[C, T]{
		state:    v.session,
		producer: producer,
	}
	return declaration
}

// EnvironmentPrefix declares a prefix-matched environment producer for a keyed destination.
func (v *Values[C]) EnvironmentPrefix[K comparable, V any](destination destinationLike[C, map[K]V], prefix string) EnvironmentPrefixDeclaration[C, K, V] {
	state := destinationHandleOf(destination)
	directive := valueDirectiveDraft{
		kind:  valueDirectiveEnvironmentPrefix,
		name:  prefix,
		valid: state != nil && prefix != "",
	}
	producer := stageValueDirective(v.session, v.profile, directive, state)
	declaration := EnvironmentPrefixDeclaration[C, K, V]{
		state:    v.session,
		producer: producer,
	}
	return declaration
}

func configureEnvironmentShape[C, T any](declaration EnvironmentInputDeclaration[C, T], shape environmentInputShape, delimiter string) EnvironmentInputDeclaration[C, T] {
	configureShape := func(producer *valueDirectiveDraft) {
		if producer.environmentShape != environmentInputShapeDefault || delimiter == "" {
			producer.valid = false
			return
		}
		producer.environmentShape = shape
		producer.delimiter = delimiter
	}
	mutateValueDirective(declaration.state, declaration.producer, configureShape)
	return declaration
}

// Elements treats delimiter-separated environment text as sequence elements.
func (d EnvironmentInputDeclaration[C, T]) Elements(delimiter string) EnvironmentInputDeclaration[C, T] {
	return configureEnvironmentShape(d, environmentInputShapeElements, delimiter)
}

// WholeSequence treats the complete environment entry as one sequence contribution.
func (d EnvironmentInputDeclaration[C, T]) WholeSequence(delimiter string) EnvironmentInputDeclaration[C, T] {
	return configureEnvironmentShape(d, environmentInputShapeWholeSequence, delimiter)
}

// KeyedEntries treats delimiter-separated environment text as separate keyed entries.
func (d EnvironmentInputDeclaration[C, T]) KeyedEntries(delimiter string) EnvironmentInputDeclaration[C, T] {
	return configureEnvironmentShape(d, environmentInputShapeKeyedEntries, delimiter)
}

// WholeKeyed treats the complete environment entry as one keyed contribution.
func (d EnvironmentInputDeclaration[C, T]) WholeKeyed(delimiter string) EnvironmentInputDeclaration[C, T] {
	return configureEnvironmentShape(d, environmentInputShapeWholeKeyed, delimiter)
}

func (d EnvironmentInputDeclaration[C, T]) Sensitive() EnvironmentInputDeclaration[C, T] {
	markSensitive := func(producer *valueDirectiveDraft) {
		producer.sensitive = true
	}
	mutateValueDirective(d.state, d.producer, markSensitive)
	return d
}

func (d EnvironmentPrefixDeclaration[C, K, V]) Sensitive() EnvironmentPrefixDeclaration[C, K, V] {
	markSensitive := func(producer *valueDirectiveDraft) {
		producer.sensitive = true
	}
	mutateValueDirective(d.state, d.producer, markSensitive)
	return d
}

func stageEnvironmentLifecycle(session *declarationSession, target valueDirectiveRef, lifecycle ReleaseLifecycle) {
	if session == nil || !target.valid() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		profile := grammarProfileCaseRef{}
		if source, ok := draft.valueDirectives.resolve(draft, target); ok {
			profile = source.profile
		}
		position := draft.nextPosition()
		valid := target.ownedBy(draft.identity)
		record := lifecycleDirectiveDraft{
			position: position,
			command:  command,
			profile:  profile,
			target: authoringEnvironmentLifecycleTarget{
				reference: target,
			},
			lifecycle: lifecycle,
			valid:     valid,
		}
		draft.lifecycleDirectives.append(draft, record)
	})
}

func validEnvironmentInputSyntax(record environmentInputRecord) bool {
	if record.selector == "" || strings.ContainsAny(record.selector, "=\x00") {
		return false
	}
	switch record.contribution {
	case environmentContributionScalar:
		return !record.prefix && record.delimiter == ""
	case environmentContributionSequenceElements,
		environmentContributionWholeSequence,
		environmentContributionWholeKeyed:
		return !record.prefix && record.delimiter != ""
	case environmentContributionKeyedEntries:
		if record.prefix {
			return record.delimiter == ""
		}
		return record.delimiter != ""
	default:
		return false
	}
}

func environmentSelectorsOverlap(left, right environmentInputRecord) bool {
	if left.prefix && right.prefix {
		leftContainsRight := strings.HasPrefix(left.selector, right.selector)
		rightContainsLeft := strings.HasPrefix(right.selector, left.selector)
		return leftContainsRight || rightContainsLeft
	}
	if left.prefix {
		return strings.HasPrefix(right.selector, left.selector)
	}
	if right.prefix {
		return strings.HasPrefix(left.selector, right.selector)
	}
	return left.selector == right.selector
}

type environmentContribution uint8

const (
	environmentContributionInvalid environmentContribution = iota
	environmentContributionScalar
	environmentContributionSequenceElements
	environmentContributionWholeSequence
	environmentContributionKeyedEntries
	environmentContributionWholeKeyed
)

type environmentInputRecord struct {
	meta         recordMeta[EnvironmentInputID]
	command      CommandID
	destination  ValueID
	selector     string
	prefix       bool
	contribution environmentContribution
	delimiter    string
	sensitive    bool
	lifecycle    ReleaseLifecycle
}
