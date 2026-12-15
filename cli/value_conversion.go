package cli

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type conversionEvaluations struct {
	mu      sync.Mutex
	results map[conversionKey]*conversionReceipt
}

// producerEvaluations shares one immutable outcome for an accepted producer
// declaration and equivalent authorized prerequisite observations. Settlement
// and contribution validation remain local to each branch.
type producerEvaluations struct {
	mu      sync.Mutex
	entries map[*executableProducerDependencies][]*producerReceipt
}

type producerReceipt struct {
	prerequisites []*settlementPopulation
	result        func() (valueEvaluation, error)
}

// Only failure of the frozen evaluation itself has this identity. Validation
// of a successful output belongs to the observing settlement.
func (f *producerReceipt) failed() bool {
	if f == nil {
		return false
	}
	_, err := f.result()
	return err != nil
}

func (b *branch) evaluateProducer(key *executableProducerDependencies, prerequisites []*settlementPopulation, definition destinationDefinition, evaluate func() (valueEvaluation, error)) (valueEvaluation, *producerReceipt, error) {
	release := b.work.enter()
	defer release()
	memo := b.producers
	memo.mu.Lock()
	var entry *producerReceipt
	for _, prior := range memo.entries[key] {
		if slices.EqualFunc(prior.prerequisites, prerequisites, (*settlementPopulation).sameObservation) {
			entry = prior
			break
		}
	}
	if entry == nil {
		capture := func() (valueEvaluation, error) {
			outcome, err := evaluate()
			if err != nil {
				return valueEvaluation{}, err
			}
			value, present := outcome.Value()
			if !present {
				return outcome, nil
			}
			snapshot, valid := definition.Snapshot(value)
			if !valid {
				return valueEvaluation{}, errValueLanguageTypeMismatch
			}
			return valuePresent(snapshot), nil
		}
		result := sync.OnceValues(capture)
		snapshot := slices.Clone(prerequisites)
		entry = &producerReceipt{
			prerequisites: snapshot,
			result:        result,
		}
		if memo.entries == nil {
			memo.entries = make(map[*executableProducerDependencies][]*producerReceipt)
		}
		memo.entries[key] = append(memo.entries[key], entry)
	}
	memo.mu.Unlock()
	outcome, err := entry.result()
	if err != nil {
		return valueEvaluation{}, entry, err
	}
	value, present := outcome.Value()
	if !present {
		return outcome, entry, nil
	}
	snapshot, valid := definition.Snapshot(value)
	if !valid {
		return valueEvaluation{}, entry, errValueLanguageTypeMismatch
	}
	return valuePresent(snapshot), entry, nil
}

// The private executable is immutable. Its pointer names the accepted parser,
// even when two detached publications reuse a dense declaration number.
type conversionExecutable interface{ conversionExecutable() }

// A raw evaluation address contains only the exact executable and its input.
// A custom decomposition's output has its own entry/component coordinate;
// it need not correspond to a substring of the original text.
type conversionKey struct {
	parser         conversionExecutable
	rangeKey       string
	authored       shortcutDefaultOccurrence
	authoredIndex  int
	decomposition  *keyedEntriesExecutable
	componentIndex int
	componentRole  componentRole
	componentText  string
}

type conversionRangeCoordinate struct {
	origin     InputOriginID
	occurrence inputOccurrenceIdentity
	text       string
	start      int
	end        int
}

type conversionReceipt struct {
	result func() conversionOutcome
}

// evaluateConversion shares only the raw frozen result. Projection, including
// rejection coordinates and domain entry binding, uses the observing branch.
func (b *branch) evaluateConversion(key conversionKey, evaluate func() conversionOutcome, project func(conversionOutcome) conversionOutcome) (conversionOutcome, *conversionReceipt) {
	if b == nil {
		panic("cli: invalid conversion evaluation")
	}
	if key.parser == nil {
		panic("cli: invalid conversion evaluation")
	}
	if evaluate == nil {
		panic("cli: invalid conversion evaluation")
	}
	if project == nil {
		panic("cli: invalid conversion evaluation")
	}
	release := b.work.enter()
	defer release()
	outcome, receipt := b.conversions.evaluate(key, evaluate)
	projected := project(outcome)
	projected = projected.withFailureKey(key)
	// A local projection failure after a successful or rejected evaluation
	// is not an originating evaluation failure.
	if outcome.kind != conversionOutcomeFailed {
		return projected, nil
	}
	if failure, ok := projected.err.(inputParserFailureError); ok { //nolint:errorlint // Exact conversion-owned parser failure.
		failure.evaluation = receipt
		projected.err = failure
	}
	return projected, receipt
}

func (m *conversionEvaluations) evaluate(key conversionKey, evaluate func() conversionOutcome) (conversionOutcome, *conversionReceipt) {
	m.mu.Lock()
	if m.results == nil {
		m.results = make(map[conversionKey]*conversionReceipt)
	}
	receipt := m.results[key]
	if receipt == nil {
		capture := func() conversionOutcome {
			outcome := evaluate()
			snapshot := outcome.Clone()
			return snapshot
		}
		result := sync.OnceValue(capture)
		receipt = &conversionReceipt{
			result: result,
		}
		m.results[key] = receipt
	}
	m.mu.Unlock()

	outcome := receipt.result()
	snapshot := outcome.Clone()
	return snapshot, receipt
}

func validConversionRange(coordinates []conversionRangeCoordinate) bool {
	for _, coordinate := range coordinates {
		if !coordinate.occurrence.valid() {
			return false
		}
	}
	return true
}

func conversionRangeKey(coordinates []conversionRangeCoordinate) string {
	var builder strings.Builder
	countText := strconv.Itoa(len(coordinates))
	builder.WriteString(countText)
	builder.WriteByte('|')
	for _, coordinate := range coordinates {
		responseText := strconv.FormatBool(coordinate.occurrence.response)
		builder.WriteString(responseText)
		builder.WriteByte(':')
		serialText := strconv.FormatUint(coordinate.occurrence.serial, 10)
		builder.WriteString(serialText)
		builder.WriteByte(':')
		startText := strconv.Itoa(coordinate.start)
		builder.WriteString(startText)
		builder.WriteByte(':')
		endText := strconv.Itoa(coordinate.end)
		builder.WriteString(endText)
		builder.WriteByte(':')
		textLengthText := strconv.Itoa(len(coordinate.text))
		builder.WriteString(textLengthText)
		builder.WriteByte(':')
		builder.WriteString(coordinate.text)
		builder.WriteByte('|')
	}
	return builder.String()
}

func argumentConversionRange(input scannerInput, indices []int) ([]conversionRangeCoordinate, bool) {
	coordinates := make([]conversionRangeCoordinate, len(indices))
	for i, index := range indices {
		if index < 0 || index >= len(input.args) {
			return nil, false
		}
		binding := input.bindings[index]
		coordinates[i] = conversionRangeCoordinate{
			origin:     binding.origin.id,
			occurrence: binding.occurrence,
			text:       input.args[index],
			start:      0,
			end:        len(input.args[index]),
		}
	}
	return coordinates, true
}

func flagConversionRange(input scannerInput, occurrence flagOccurrence) ([]conversionRangeCoordinate, bool) {
	attached, hasAttached := occurrence.attachedValue()
	if !hasAttached {
		return argumentConversionRange(input, occurrence.ValueIndices)
	}
	index := occurrence.TokenIndex
	if index < 0 || index >= len(input.args) {
		return nil, false
	}
	prefix, ok := strings.CutSuffix(input.args[index], attached)
	if !ok {
		return nil, false
	}
	binding := input.bindings[index]
	separate, ok := argumentConversionRange(input, occurrence.ValueIndices)
	if !ok {
		return nil, false
	}
	end := len(input.args[index])
	attachedCoordinate := conversionRangeCoordinate{
		origin:     binding.origin.id,
		occurrence: binding.occurrence,
		text:       attached,
		start:      len(prefix),
		end:        end,
	}
	coordinates := make([]conversionRangeCoordinate, 0, 1+len(separate))
	coordinates = append(coordinates, attachedCoordinate)
	coordinates = append(coordinates, separate...)
	return coordinates, true
}

func invalidConversion() (conversionOutcome, *conversionReceipt) {
	return failedConversion(errInvalidValueLanguageInput), nil
}

func (b *branch) bindConversion(key conversionKey, language valueLanguage, text string, project func(conversionOutcome) conversionOutcome) func() (conversionOutcome, *conversionReceipt) {
	parser, ok := language.executable()
	if !ok {
		return invalidConversion
	}

	key.parser = parser
	if language.kind != valueLanguageKindCodec {
		return func() (conversionOutcome, *conversionReceipt) {
			outcome := parser.evaluate(text)
			projected := project(outcome)
			return projected.withFailureKey(key), nil
		}
	}

	evaluate := func() conversionOutcome {
		outcome := parser.evaluate(text)
		return parser.snapshotOutcome(outcome)
	}

	settle := func(outcome conversionOutcome) conversionOutcome {
		owned := parser.snapshotOutcome(outcome)
		return project(owned)
	}

	return func() (conversionOutcome, *conversionReceipt) {
		return b.evaluateConversion(key, evaluate, settle)
	}
}

func (b *branch) bindArgumentValue(destination ValueID, language valueLanguage, coordinate conversionRangeCoordinate) func() (conversionOutcome, *conversionReceipt) {
	if !coordinate.occurrence.valid() {
		return invalidConversion
	}
	coordinates := []conversionRangeCoordinate{coordinate}
	rangeKey := conversionRangeKey(coordinates)
	key := conversionKey{
		rangeKey: rangeKey,
	}
	text := coordinate.text
	texts := []string{text}
	project := func(outcome conversionOutcome) conversionOutcome {
		return b.normalizeRejectedConversion(outcome, texts, coordinates)
	}
	convert := b.bindConversion(key, language, text, project)
	return func() (conversionOutcome, *conversionReceipt) {
		outcome, frozen := convert()
		rejection, ok := outcome.err.(*inputRejectionError) //nolint:errorlint // Exact conversion-owned result.
		if !ok {
			return outcome, frozen
		}
		if rejection.domain.state == LifecycleStateUnknown {
			return outcome, frozen
		}
		definition, _ := b.model.destinationDefinition(destination)
		role := componentScalar
		if definition.Kind() == destinationKindSequence {
			role = componentElement
		}
		outcome = bindDomainLifecycleRejection(b.model, destination, role, outcome)
		return outcome, frozen
	}
}

// Bind the executable and originating range without invoking the parser.
// Retention and projection occur only when the conversion is demanded.
func (b *branch) bindTokens(ctx context.Context, authored shortcutDefaultOccurrence, language tokenLanguage, tokens []string, coordinates []conversionRangeCoordinate) func() (conversionOutcome, *conversionReceipt) {
	if !language.Valid() {
		return invalidConversion
	}

	if !authored.valid() {
		if !validConversionRange(coordinates) {
			return invalidConversion
		}
	}

	parser := language.tokenLanguageExecutable
	rangeKey := conversionRangeKey(coordinates)
	key := conversionKey{
		parser:   parser,
		authored: authored,
		rangeKey: rangeKey,
	}

	evaluate := func() conversionOutcome {
		return parser.evaluate(ctx, tokens)
	}

	project := func(outcome conversionOutcome) conversionOutcome {
		return b.normalizeRejectedConversion(outcome, tokens, coordinates)
	}

	return func() (conversionOutcome, *conversionReceipt) {
		return b.evaluateConversion(key, evaluate, project)
	}
}

func (b *branch) keyedEntryValueRequired(authored shortcutDefaultOccurrence, input valueCandidateComponentInput, index int) error {
	end := len(input.text)
	location := Rejection.At(0, end, end)
	rejection := Rejection.Message("keyed-entry-value-required", "keyed entry value required", location)
	outcome := parserFailure(rejection, []string{input.text})
	key := input.componentKey(authored, input, index, 0)
	normalized := b.normalizeComponentConversion(input, outcome)
	normalized = normalized.withFailureKey(key)
	return normalized.err
}

// normalizeKeyedComponent enforces canonical key identity on an accepted key
// component before its value joins a keyed contribution.
func (b *branch) normalizeKey(destination ValueID, normalized conversionOutcome) conversionOutcome {
	key, accepted := normalized.Value()
	if !accepted {
		return normalized
	}
	definition, found := b.model.destinationDefinition(destination)
	if !found {
		return failedConversion(errValueLanguageTypeMismatch)
	}
	if !definition.EqualKey(key, key) {
		return rejectedConversion(errInvalidKeyedKey)
	}
	return normalized
}

func (c valueCandidateComponentInput) componentKey(authored shortcutDefaultOccurrence, input valueCandidateComponentInput, index int, role componentRole) conversionKey {
	coordinate := conversionRangeCoordinate{
		occurrence: c.occurrence,
		text:       input.text,
		start:      input.start,
		end:        input.start + len(input.text),
	}
	key := conversionKey{
		authored:      authored,
		authoredIndex: c.authoredIndex,
	}
	if c.decomposition != nil {
		// Custom output has an exact entry coordinate, not a physical substring.
		coordinate.text = c.text
		coordinate.start = c.start
		coordinate.end = c.start + len(c.text)
		key.decomposition = c.decomposition
		key.componentIndex = index
		key.componentRole = role
		key.componentText = input.text
	}
	coordinates := []conversionRangeCoordinate{coordinate}
	key.rangeKey = conversionRangeKey(coordinates)
	return key
}

func (b *branch) bindComponent(destination ValueID, language valueLanguage, key conversionKey, input valueCandidateComponentInput, role componentRole) func() (evaluatedComponent, error) {
	if !input.occurrence.valid() && !key.authored.valid() {
		return func() (evaluatedComponent, error) {
			return evaluatedComponent{}, errInvalidValueLanguageInput
		}
	}
	project := func(outcome conversionOutcome) conversionOutcome {
		outcome = bindDomainLifecycleRejection(b.model, destination, role, outcome)
		outcome = b.normalizeComponentConversion(input, outcome)
		if role == componentKey {
			outcome = b.normalizeKey(destination, outcome)
		}
		return outcome
	}
	convert := b.bindConversion(key, language, input.text, project)
	return func() (evaluatedComponent, error) {
		outcome, _ := convert()
		return convertedComponent(b.model, destination, role, outcome)
	}
}

func (b *branch) bindArgumentComponent(destination ValueID, role componentRole, convert func() (conversionOutcome, *conversionReceipt)) func() (evaluatedComponent, error) {
	return func() (evaluatedComponent, error) {
		outcome, _ := convert()
		return convertedComponent(b.model, destination, role, outcome)
	}
}

func (b *branch) normalizeComponentConversion(input valueCandidateComponentInput, outcome conversionOutcome) conversionOutcome {
	if len(outcome.rejections) == 0 {
		return outcome
	}
	if input.hasRange && len(input.origins) == 1 {
		coordinate := conversionRangeCoordinate{
			origin:     input.origins[0],
			occurrence: input.occurrence,
			start:      input.start,
			end:        input.start + len(input.text),
		}
		mapped := b.normalizeRejectedConversion(outcome, []string{input.text}, []conversionRangeCoordinate{coordinate})
		if mapped.kind == conversionOutcomeRejected {
			return mapped
		}
	}
	// Decomposed and authored components may not correspond to a raw substring.
	// Keep established leaves and origins without fabricating spans or repairs.
	normalized := make([]normalizedInputRejection, len(outcome.rejections))
	for i, leaf := range outcome.rejections {
		origins := slices.Clone(input.origins)
		source := b.commonOriginSource(input.origins)
		expected := slices.Clone(leaf.expected)
		suggestions := slices.Clone(leaf.suggestions)
		item := normalizedInputRejection{
			code:        leaf.code,
			message:     leaf.message,
			hint:        leaf.hint,
			sensitive:   leaf.sensitive,
			origins:     origins,
			source:      source,
			input:       input.text,
			expected:    expected,
			suggestions: suggestions,
		}
		for _, origin := range input.origins {
			item.sensitive = item.sensitive || b.originSensitive(origin)
		}
		if item.sensitive {
			item.message, item.hint, item.input = "", "", ""
			item.expected, item.suggestions = nil, nil
		}
		normalized[i] = item
	}
	return retainNormalizedRejections(outcome, normalized)
}

func (b *branch) bindDecomposition(authored shortcutDefaultOccurrence, parser *keyedEntriesExecutable, input valueCandidateComponentInput) func() conversionOutcome {
	if !input.occurrence.valid() && !authored.valid() {
		return func() conversionOutcome {
			return failedConversion(errInvalidValueLanguageInput)
		}
	}
	coordinate := conversionRangeCoordinate{
		occurrence: input.occurrence,
		text:       input.text,
		start:      input.start,
		end:        input.start + len(input.text),
	}
	coordinates := []conversionRangeCoordinate{coordinate}
	rangeKey := conversionRangeKey(coordinates)
	key := conversionKey{
		parser:        parser,
		authored:      authored,
		authoredIndex: input.authoredIndex,
		rangeKey:      rangeKey,
	}
	evaluate := func() conversionOutcome {
		entries, err := parser.parse(input.text)
		if err != nil {
			return parserFailure(err, []string{input.text})
		}
		owned := slices.Clone(entries)
		return acceptedConversion(owned)
	}
	project := func(outcome conversionOutcome) conversionOutcome {
		return b.normalizeComponentConversion(input, outcome)
	}
	return func() conversionOutcome {
		outcome, _ := b.evaluateConversion(key, evaluate, project)
		return outcome
	}
}

func convertedComponent(model *model, destination ValueID, role componentRole, outcome conversionOutcome) (evaluatedComponent, error) {
	if value, ok := outcome.Value(); ok {
		entry := boundDomainEntry(model, destination, role, outcome.domainMatch)
		evaluated := evaluatedComponent{
			value: value,
			entry: entry,
		}
		return evaluated, nil
	}
	return evaluatedComponent{}, outcome.err
}
