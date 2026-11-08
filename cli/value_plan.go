package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
)

type valueCandidateComponentInput struct {
	text    string
	present bool
	origins []InputOriginID
}

type keyedEntryPlan struct {
	keyInput   valueCandidateComponentInput
	valueInput valueCandidateComponentInput
	key        func() (any, error)
	value      func() (any, error)
}

type valuePlanBuilder struct {
	state    *analysisState
	profiles map[CommandID]GrammarProfileID
	selected map[CommandID]struct{}
	include  map[ValueID]struct{}
	plans    map[ValueID][]valueCandidatePlan
	analysis *valueAnalysis
}

// A contribution has one materialization shape; alternatives are never stored
// as inactive closures and sentinel flags on the same candidate.
type valueContribution interface{ isValueContribution() }

type wholeValueContribution struct {
	evaluate            func() (any, error)
	tokenRepresentation func() ([]string, bool, error)
}

func (wholeValueContribution) isValueContribution() {}

type sequenceValueContribution struct {
	evaluate func() ([]any, error)
	inputs   []valueCandidateComponentInput
	kind     sequenceContributionKind
}

func (sequenceValueContribution) isValueContribution() {}

type keyedEntryContribution struct {
	entries      []keyedEntryPlan
	present      bool
	failureInput valueCandidateComponentInput
	err          error
}

func (keyedEntryContribution) isValueContribution() {}

type keyedReplacementContribution struct {
	entries []keyedEntryPlan
}

func (keyedReplacementContribution) isValueContribution() {}

type valueCandidatePlan struct {
	producerKind  ValueProducerKind
	tier          ResolutionTier
	order         uint64
	sensitive     bool
	origins       []InputOriginID
	declaration   valueCandidateDeclaration
	input         string
	hasInput      bool
	inputSource   InputSourceID
	producerIndex int
	tracker       *producerTracker
	contribution  valueContribution
}

// candidateInput carries the common candidate producer metadata across the
// scalar, sequence and keyed resolvers. The durable candidate retains its
// own defensive copy after validation and ID allocation.
func (plan valueCandidatePlan) candidateInput() valueCandidateInput {
	input := valueCandidateInput{
		ProducerKind: plan.producerKind,
		Tier:         plan.tier,
		Order:        plan.order,
		Sensitive:    plan.sensitive,
		Origins:      plan.origins,
	}
	return input
}

func (builder *valuePlanBuilder) appendGrammarValueCandidatePlans(ctx context.Context, operation *invocation, model grammarView, grammar grammarResult) {
	builder.appendGrammarValueCandidatePlansFromArgs(ctx, operation, model, builder.state.argsSnapshot(), grammar)
}

func (builder *valuePlanBuilder) appendGrammarValueCandidatePlansFromArgs(ctx context.Context, operation *invocation, model grammarView, args []string, grammar grammarResult) {
	flags := make(map[FlagID]flagGrammar)
	spellings := make(map[FlagSpellingID]flagSpellingGrammar)
	for _, command := range grammar.Selection.Path {
		for _, flag := range model.Flags(command) {
			flags[flag.id] = flag
			for _, spelling := range flag.Spellings() {
				spellings[spelling.id] = spelling
			}
		}
	}

	forms := make(map[ArgumentFormID]argumentFormGrammar)
	terms := make(map[ArgumentTermID]argumentTermGrammar)
	for _, form := range model.ArgumentForms(grammar.Selection.Selected) {
		forms[form.id] = form
		for _, term := range form.Terms() {
			terms[term.id] = term
		}
	}

	builder.appendFlagValueCandidatePlans(ctx, operation, args, grammar, flags, spellings, 0)
	flagOrderCount := uint64(len(grammar.Occurrences))
	selectionCount := builder.appendArgumentFormValueCandidatePlans(grammar, forms, flagOrderCount)
	builder.appendArgumentTermValueCandidatePlans(ctx, operation, args, grammar, terms, flagOrderCount+checkedUint64FromInt(selectionCount))
}

func (builder *valuePlanBuilder) appendFlagValueCandidatePlans(ctx context.Context, operation *invocation, args []string, grammar grammarResult, flags map[FlagID]flagGrammar, spellings map[FlagSpellingID]flagSpellingGrammar, orderBase uint64) {
	// Count is one aggregated candidate per flag declaration, not one scalar
	// candidate per occurrence.
	countOrigins := make(map[FlagID][]InputOriginID)
	countFirstOrder := make(map[FlagID]uint64)
	for index, occurrence := range grammar.Occurrences {
		flag, ok := flags[occurrence.Flag]
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		if _, ok := builder.selected[flag.command]; !ok ||
			!grammarProfileApplies(grammar.SelectedProfiles, flag.command, flag.profile) {
			continue
		}
		if builder.include != nil {
			if _, wanted := builder.include[occurrence.Destination]; !wanted {
				continue
			}
		}
		definition, ok := analysisDestinationDefinition(builder.state, occurrence.Destination)
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		spelling, ok := spellings[occurrence.Spelling]
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		originList := occurrenceOrigins(builder.state, grammar, occurrence)
		valueType, hasType := definition.ValueType()
		order := orderBase + uint64(index) + 1
		if hasType && valueType.Kind == ValueKindCount {
			countOrigins[occurrence.Flag] = append(countOrigins[occurrence.Flag], originList...)
			if _, exists := countFirstOrder[occurrence.Flag]; !exists {
				countFirstOrder[occurrence.Flag] = order
			}
			continue
		}
		plan := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindFlag,
			tier:          ResolutionTierExplicit,
			order:         order,
			sensitive:     spelling.sensitive,
			origins:       append([]InputOriginID(nil), originList...),
			declaration: candidateFlagDeclaration{
				flag:     flag.id,
				spelling: spelling.id,
			},
			inputSource: flagCandidateInputSource(builder.state, occurrence),
		}
		value, fixed, sensitive := spelling.FixedValue()
		if !fixed && occurrence.OccurrenceForm == flagOccurrenceFormImplicit {
			value, fixed, sensitive = spelling.ImplicitValue()
			if !fixed {
				builder.analysis.Unsupported = true
				continue
			}
		}
		if fixed {
			plan.sensitive = plan.sensitive || sensitive
			plan, ok = typedFixedPlan(plan, definition, value)
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			builder.plans[occurrence.Destination] = append(builder.plans[occurrence.Destination], plan)
			continue
		}
		texts := occurrenceValueTexts(args, occurrence)
		if len(texts) == 0 {
			builder.analysis.Unsupported = true
			continue
		}
		plan.input, plan.hasInput = strings.Join(texts, "\x00"), true
		if language, present := flag.TokenLanguage(); present {
			owned := append([]string(nil), texts...)
			plan.contribution = wholeValueContribution{
				evaluate: func() (any, error) {
					return conversionValue(operation.evaluateFlagTokenLanguage(ctx, builder.state, flag.id, language, occurrence, owned))
				},
				tokenRepresentation: func() ([]string, bool, error) {
					outcome := operation.evaluateFlagTokenLanguage(ctx, builder.state, flag.id, language, occurrence, owned)
					return outcome.TokenRepresentation(flag.valuesPerOccurrence)
				},
			}
			builder.plans[occurrence.Destination] = append(builder.plans[occurrence.Destination], plan)
			continue
		}
		switch definition.Kind() {
		case destinationKindScalar:
			if len(texts) != 1 {
				builder.analysis.Unsupported = true
				continue
			}
			language, present := definition.Language()
			if !present {
				builder.analysis.Unsupported = true
				continue
			}
			text := texts[0]
			plan.contribution = wholeValueContribution{
				evaluate: func() (any, error) { return language.Parse(text) },
			}
		case destinationKindSequence:
			language, present := definition.Language()
			if !present {
				builder.analysis.Unsupported = true
				continue
			}
			inputs := flagComponentInputs(builder.state, occurrence, texts)
			delimiter, _ := flag.Delimiter()
			inputs = splitComponentInputs(inputs, delimiter)
			values := make([]string, len(inputs))
			for index, input := range inputs {
				values[index] = input.text
			}
			plan.contribution = sequenceValueContribution{
				kind:     sequenceContributionSegment,
				inputs:   inputs,
				evaluate: func() ([]any, error) { return parseSequence(language, values) },
			}
		case destinationKindKeyed:
			language, present := definition.KeyedLanguage()
			if !present {
				builder.analysis.Unsupported = true
				continue
			}
			inputs := flagComponentInputs(builder.state, occurrence, texts)
			if parser, custom := flag.KeyedEntriesParser(); custom {
				entries, failureInput, err := parseKeyedEntryBatch(language, parser, inputs)
				plan.contribution = keyedEntryContribution{
					present:      true,
					err:          err,
					failureInput: failureInput,
					entries:      entries,
				}
			} else {
				delimiter, _ := flag.Delimiter()
				inputs = splitComponentInputs(inputs, delimiter)
				entries, present := keyedEntryPlans(language, inputs)
				if !present {
					builder.analysis.Unsupported = true
					continue
				}
				plan.contribution = keyedEntryContribution{
					entries: entries,
				}
			}
		default:
			builder.analysis.Unsupported = true
			continue
		}
		builder.plans[occurrence.Destination] = append(builder.plans[occurrence.Destination], plan)
	}
	for flagID, origins := range countOrigins {
		flag := flags[flagID]
		if builder.include != nil {
			if _, wanted := builder.include[flag.destination]; !wanted {
				continue
			}
		}
		count := len(origins)
		plan := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindFlag,
			tier:          ResolutionTierExplicit,
			order:         countFirstOrder[flagID],
			origins:       append([]InputOriginID(nil), origins...),
			declaration: candidateFlagDeclaration{
				flag: flagID,
			},
			contribution: wholeValueContribution{
				evaluate: func() (any, error) { return count, nil },
			},
		}
		destination := flag.destination
		builder.plans[destination] = append(builder.plans[destination], plan)
	}
}

func (builder *valuePlanBuilder) appendArgumentFormValueCandidatePlans(grammar grammarResult, forms map[ArgumentFormID]argumentFormGrammar, orderBase uint64) int {
	selectedForm, ok := forms[grammar.Arguments.Form]
	if grammar.Arguments.Form.present() &&
		(!ok || !grammarProfileApplies(grammar.SelectedProfiles, selectedForm.command, selectedForm.profile)) {
		builder.analysis.Unsupported = true
	}
	if !grammar.Arguments.Form.present() || !ok {
		return 0
	}
	form, present := builder.state.effectiveModel.ArgumentForm(grammar.Arguments.Form)
	if !present {
		builder.analysis.Unsupported = true
		return 0
	}
	selections := form.Selections()
	for selectionIndex, selection := range selections {
		destination := selection.destination
		if builder.include != nil {
			if _, wanted := builder.include[destination]; !wanted {
				continue
			}
		}
		definition, found := analysisDestinationDefinition(builder.state, destination)
		if !found {
			builder.analysis.Unsupported = true
			continue
		}
		candidate := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindArgument,
			tier:          ResolutionTierExplicit,
			order:         orderBase + uint64(selectionIndex) + 1,
		}
		plan, valid := typedFixedPlan(candidate, definition, selection.value)
		if !valid {
			builder.analysis.Unsupported = true
			continue
		}
		builder.plans[destination] = append(builder.plans[destination], plan)
	}
	return len(selections)
}

func (builder *valuePlanBuilder) appendArgumentTermValueCandidatePlans(ctx context.Context, operation *invocation, args []string, grammar grammarResult, terms map[ArgumentTermID]argumentTermGrammar, orderBase uint64) {
	for allocationIndex, allocation := range grammar.Arguments.Terms {
		term, ok := terms[allocation.Term]
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		destination, hasDestination := term.Destination()
		if !hasDestination {
			continue
		}
		if builder.include != nil {
			if _, wanted := builder.include[destination]; !wanted {
				continue
			}
		}
		definition, ok := analysisDestinationDefinition(builder.state, destination)
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		origins := indicesOrigins(builder.state, allocation.Indices)
		values := make([]string, len(allocation.Indices))
		for i, inputIndex := range allocation.Indices {
			if inputIndex >= 0 && inputIndex < len(args) {
				values[i] = args[inputIndex]
			}
		}
		plan := valueCandidatePlan{
			producerKind: ValueProducerKindArgument,
			tier:         ResolutionTierExplicit,
			order:        orderBase + uint64(allocationIndex) + 1,
			origins:      origins,
			declaration: candidateArgumentDeclaration{
				term: term.id,
			},
			inputSource: builder.state.commonOriginSource(origins),
		}
		switch term.Kind() {
		case ArgumentTermValue:
			if len(values) == 0 {
				continue
			}
			language, languageOK := definition.Language()
			if !languageOK {
				builder.analysis.Unsupported = true
				continue
			}
			switch {
			case definition.Kind() == destinationKindSequence:
				texts := append([]string(nil), values...)
				owned := append([]int(nil), allocation.Indices...)
				plan.contribution = sequenceValueContribution{
					kind:   sequenceContributionSegment,
					inputs: componentInputs(texts, allocation.Indices, builder.state),
					evaluate: func() ([]any, error) {
						return parseSequenceFrozen(operation, builder.state, destination, language, texts, owned)
					},
				}
			case len(values) == 1:
				text := values[0]
				index := allocation.Indices[0]
				plan.input, plan.hasInput = text, true
				plan.contribution = wholeValueContribution{
					evaluate: func() (any, error) {
						return conversionValue(operation.evaluateValueLanguage(builder.state, destination, language, text, index))
					},
				}
			default:
				builder.analysis.Unsupported = true
				continue
			}
		case ArgumentTermRemainder:
			plan.producerKind = ValueProducerKindRemainder
			texts := append([]string(nil), values...)
			plan.contribution = sequenceValueContribution{
				kind:   sequenceContributionSegment,
				inputs: componentInputs(texts, allocation.Indices, builder.state),
				evaluate: func() ([]any, error) {
					items := make([]any, len(texts))
					for i := range texts {
						items[i] = texts[i]
					}
					return items, nil
				},
			}
		case ArgumentTermPassThrough:
			plan.producerKind = ValueProducerKindPassThrough
			texts := append([]string(nil), values...)
			plan.contribution = sequenceValueContribution{
				kind:   sequenceContributionSegment,
				inputs: componentInputs(texts, allocation.Indices, builder.state),
				evaluate: func() ([]any, error) {
					items := make([]any, len(texts))
					for i := range texts {
						items[i] = texts[i]
					}
					return items, nil
				},
			}
		case ArgumentTermTokens:
			language, languageOK := term.TokenLanguage()
			if !languageOK {
				builder.analysis.Unsupported = true
				continue
			}
			texts := append([]string(nil), values...)
			owned := append([]int(nil), allocation.Indices...)
			plan.contribution = wholeValueContribution{
				evaluate: func() (any, error) {
					return conversionValue(operation.evaluateArgumentTokenLanguage(ctx, builder.state, term.id, language, owned, texts))
				},
				tokenRepresentation: func() ([]string, bool, error) {
					outcome := operation.evaluateArgumentTokenLanguage(ctx, builder.state, term.id, language, owned, texts)
					return outcome.TokenRepresentation(term.count)
				},
			}
		default:
			continue
		}
		builder.plans[destination] = append(builder.plans[destination], plan)
	}
}

func typedFixedPlan(plan valueCandidatePlan, definition destinationDefinition, value any) (valueCandidatePlan, bool) {
	switch definition.Kind() {
	case destinationKindScalar, destinationKindOpaque:
		plan.contribution = wholeValueContribution{
			evaluate: func() (any, error) {
				snapshot, ok := definition.Snapshot(value)
				if !ok {
					return nil, errValueLanguageTypeMismatch
				}
				return snapshot, nil
			},
		}
	case destinationKindSequence:
		items, ok := definition.UnpackSequence(value)
		if !ok {
			return valueCandidatePlan{}, false
		}
		plan.contribution = sequenceValueContribution{
			kind: sequenceContributionSegment,
			evaluate: func() ([]any, error) {
				return append([]any(nil), items...), nil
			},
		}
	case destinationKindKeyed:
		entries, ok := definition.UnpackKeyed(value)
		if !ok {
			return valueCandidatePlan{}, false
		}
		contribution := keyedEntryContribution{}
		for _, entry := range entries {
			contribution.entries = append(contribution.entries, keyedEntryPlan{
				key:   func() (any, error) { return snapshotMutableValue(entry.Key), nil },
				value: func() (any, error) { return snapshotMutableValue(entry.Value), nil },
			})
		}
		plan.contribution = contribution
	default:
		return valueCandidatePlan{}, false
	}
	return plan, true
}

func (builder *valuePlanBuilder) appendEnvironmentValueCandidatePlans(operation *invocation) {
	matches, err := operation.matchEnvironmentProducersAt(builder.state)
	if err != nil {
		builder.analysis.Unsupported = true
		builder.analysis.Issues = append(builder.analysis.Issues, valueIssue{
			Kind: valueIssueUnsupported,
			Err:  err,
		})
		return
	}
	for index, match := range matches {
		record, ok := builder.state.effectiveModel.EnvironmentInput(match.Producer)
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		if _, ok := builder.selected[record.command]; !ok ||
			!grammarProfileApplies(builder.profiles, record.command, record.meta.profile) {
			continue
		}
		if builder.include != nil {
			if _, wanted := builder.include[match.Destination]; !wanted {
				continue
			}
		}
		definition, ok := analysisDestinationDefinition(builder.state, match.Destination)
		if !ok {
			builder.analysis.Unsupported = true
			continue
		}
		plan := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindEnvironment,
			tier:          ResolutionTierEnvironment,
			order:         uint64(index + 1),
			sensitive:     match.Sensitive,
			origins:       []InputOriginID{match.Origin},
			declaration: candidateEnvironmentDeclaration{
				input: match.Producer,
			},
			input:       match.ValueText,
			hasInput:    true,
			inputSource: operation.EnvironmentSource().ID(),
		}
		switch match.Contribution {
		case environmentContributionScalar:
			language, ok := definition.Language()
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			text := match.ValueText
			plan.contribution = wholeValueContribution{
				evaluate: func() (any, error) { return language.Parse(text) },
			}
		case environmentContributionSequenceElements:
			language, ok := definition.Language()
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			texts := environmentCollectionParts(match.ValueText, match.Delimiter)
			plan.contribution = sequenceValueContribution{
				kind:     sequenceContributionSegment,
				inputs:   repeatedOriginComponentInputs(texts, match.Origin),
				evaluate: func() ([]any, error) { return parseSequence(language, texts) },
			}
		case environmentContributionWholeSequence:
			language, ok := definition.Language()
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			texts := environmentCollectionParts(match.ValueText, match.Delimiter)
			plan.contribution = sequenceValueContribution{
				kind:     sequenceContributionWhole,
				inputs:   repeatedOriginComponentInputs(texts, match.Origin),
				evaluate: func() ([]any, error) { return parseSequence(language, texts) },
			}
		case environmentContributionKeyedEntries:
			language, ok := definition.KeyedLanguage()
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			contribution := keyedEntryContribution{}
			if record.prefix {
				entry, _ := keyedEntryPlanFromParts(language, match.KeyText, match.ValueText, true, []InputOriginID{match.Origin})
				contribution.entries = []keyedEntryPlan{entry}
			} else if match.ValueText != "" {
				raw := repeatedOriginComponentInputs(splitContribution(match.ValueText, match.Delimiter), match.Origin)
				entries, ok := keyedEntryPlans(language, raw)
				if !ok {
					builder.analysis.Unsupported = true
					continue
				}
				contribution.entries = entries
			}
			plan.contribution = contribution
		case environmentContributionWholeKeyed:
			language, ok := definition.KeyedLanguage()
			if !ok {
				builder.analysis.Unsupported = true
				continue
			}
			contribution := keyedReplacementContribution{}
			if match.ValueText != "" {
				raw := repeatedOriginComponentInputs(splitContribution(match.ValueText, match.Delimiter), match.Origin)
				entries, ok := keyedEntryPlans(language, raw)
				if !ok {
					builder.analysis.Unsupported = true
					continue
				}
				contribution.entries = entries
			}
			plan.contribution = contribution
		default:
			builder.analysis.Unsupported = true
			continue
		}
		builder.plans[match.Destination] = append(builder.plans[match.Destination], plan)
	}
}

func analysisDestinationDefinition(state *analysisState, destination ValueID) (destinationDefinition, bool) {
	record, ok := state.effectiveModel.Destination(destination)
	if !ok {
		return destinationDefinition{}, false
	}
	return record.Definition()
}

func occurrenceOrigins(state *analysisState, grammar grammarResult, occurrence flagOccurrence) []InputOriginID {
	var origins []InputOriginID
	for _, token := range grammar.Tokens {
		if token.Ownership.Flag == occurrence.Flag && token.Ownership.Occurrence == occurrence.Occurrence {
			origins = append(origins, token.Origin)
		}
	}
	for _, index := range occurrence.ValueIndices {
		origin, ok := state.argumentOrigin(index)
		if ok {
			origins = appendUniqueOrigin(origins, origin.ID())
		}
	}
	return origins
}

func indicesOrigins(state *analysisState, indices []int) []InputOriginID {
	result := make([]InputOriginID, 0, len(indices))
	for _, index := range indices {
		if origin, ok := state.argumentOrigin(index); ok {
			result = append(result, origin.ID())
		}
	}
	return result
}

func occurrenceValueTexts(args []string, occurrence flagOccurrence) []string {
	attached, hasAttached := occurrence.attachedValue()
	capacity := len(occurrence.ValueIndices)
	if hasAttached {
		capacity++
	}
	result := make([]string, 0, capacity)
	if hasAttached {
		result = append(result, attached)
	}
	for _, index := range occurrence.ValueIndices {
		if index >= 0 && index < len(args) {
			result = append(result, args[index])
		}
	}
	return result
}

func componentInputs(texts []string, indices []int, state *analysisState) []valueCandidateComponentInput {
	result := make([]valueCandidateComponentInput, len(texts))
	for i, text := range texts {
		result[i] = valueCandidateComponentInput{
			text:    text,
			present: true,
		}
		if i < len(indices) {
			if origin, ok := state.argumentOrigin(indices[i]); ok {
				result[i].origins = []InputOriginID{origin.ID()}
			}
		}
	}
	return result
}

func repeatedOriginComponentInputs(texts []string, origin InputOriginID) []valueCandidateComponentInput {
	result := make([]valueCandidateComponentInput, len(texts))
	for i, text := range texts {
		result[i] = valueCandidateComponentInput{
			text:    text,
			present: true,
			origins: []InputOriginID{origin},
		}
	}
	return result
}

func flagCandidateInputSource(state *analysisState, occurrence flagOccurrence) InputSourceID {
	origins := flagValueComponentOrigins(state, occurrence)
	if len(origins) == 0 {
		if origin, ok := state.argumentOrigin(occurrence.TokenIndex); ok {
			origins = []InputOriginID{origin.ID()}
		}
	}
	return state.commonOriginSource(origins)
}

func flagComponentInputs(state *analysisState, occurrence flagOccurrence, texts []string) []valueCandidateComponentInput {
	result := make([]valueCandidateComponentInput, len(texts))
	textIndex := 0
	if _, ok := occurrence.attachedValue(); ok && len(texts) != 0 {
		result[0] = valueCandidateComponentInput{
			text:    texts[0],
			present: true,
		}
		if origin, found := state.argumentOrigin(occurrence.TokenIndex); found {
			result[0].origins = []InputOriginID{origin.ID()}
		}
		textIndex = 1
	}
	for valueIndex, argumentIndex := range occurrence.ValueIndices {
		componentIndex := textIndex + valueIndex
		if componentIndex >= len(texts) {
			break
		}
		result[componentIndex] = valueCandidateComponentInput{
			text:    texts[componentIndex],
			present: true,
		}
		if origin, found := state.argumentOrigin(argumentIndex); found {
			result[componentIndex].origins = []InputOriginID{origin.ID()}
		}
	}
	return result
}

func flagValueComponentOrigins(state *analysisState, occurrence flagOccurrence) []InputOriginID {
	_, hasAttached := occurrence.attachedValue()
	capacity := len(occurrence.ValueIndices)
	if hasAttached {
		capacity++
	}
	result := make([]InputOriginID, 0, capacity)
	if hasAttached {
		if origin, found := state.argumentOrigin(occurrence.TokenIndex); found {
			result = append(result, origin.ID())
		}
	}
	result = append(result, indicesOrigins(state, occurrence.ValueIndices)...)
	return result
}

func splitComponentInputs(inputs []valueCandidateComponentInput, delimiter string) []valueCandidateComponentInput {
	if delimiter == "" {
		return inputs
	}
	var result []valueCandidateComponentInput
	for _, input := range inputs {
		for _, text := range splitContribution(input.text, delimiter) {
			component := input
			component.text = text
			result = append(result, component)
		}
	}
	return result
}

var errKeyedEntryValueRequired = errors.New("keyed entry value required")

// keyedEntryPlanFromParts binds one admitted raw entry to its key/value
// languages. Both literal and custom entry producers use the same conversion
// and origin ownership; the caller retains the producer-specific rejection.
func keyedEntryPlanFromParts(language keyedValueLanguage, keyText, valueText string, hasValue bool, origins []InputOriginID) (keyedEntryPlan, bool) {
	entry := keyedEntryPlan{
		keyInput: valueCandidateComponentInput{
			text:    keyText,
			present: true,
			origins: append([]InputOriginID(nil), origins...),
		},
	}
	entry.key = func() (any, error) { return language.Key().Parse(keyText) }
	if !hasValue {
		keyOnly, ok := language.KeyOnly()
		if !ok {
			return keyedEntryPlan{}, false
		}
		entry.value = func() (any, error) { return snapshotMutableValue(keyOnly), nil }
		return entry, true
	}
	entry.valueInput = valueCandidateComponentInput{
		text:    valueText,
		present: true,
		origins: append([]InputOriginID(nil), origins...),
	}
	entry.value = func() (any, error) { return language.Value().Parse(valueText) }
	return entry, true
}

func parseKeyedEntryBatch(language keyedValueLanguage, parser KeyedEntriesParser, inputs []valueCandidateComponentInput) ([]keyedEntryPlan, valueCandidateComponentInput, error) {
	var result []keyedEntryPlan
	for _, input := range inputs {
		entries, err := parser(input.text)
		if err != nil {
			return nil, input, err
		}
		for _, raw := range entries {
			entry, ok := keyedEntryPlanFromParts(language, raw.Key, raw.Value, raw.HasValue, input.origins)
			if !ok {
				return nil, input, errKeyedEntryValueRequired
			}
			result = append(result, entry)
		}
	}
	return result, valueCandidateComponentInput{}, nil
}

func keyedEntryPlans(language keyedValueLanguage, inputs []valueCandidateComponentInput) ([]keyedEntryPlan, bool) {
	result := make([]keyedEntryPlan, 0, len(inputs))
	for _, input := range inputs {
		keyText, valueText, hasValue := strings.Cut(input.text, language.Separator())
		entry, ok := keyedEntryPlanFromParts(language, keyText, valueText, hasValue, input.origins)
		if !ok {
			return nil, false
		}
		result = append(result, entry)
	}
	return result, true
}

func conversionValue(outcome conversionOutcome) (any, error) {
	if value, ok := outcome.Value(); ok {
		return value, nil
	}
	return nil, outcome.Err()
}

func parseSequenceFrozen(operation *invocation, analysis *analysisState, destination ValueID, language valueLanguage, texts []string, indices []int) ([]any, error) {
	values := make([]any, len(texts))
	for i, text := range texts {
		index := -1
		if i < len(indices) {
			index = indices[i]
		}
		value, err := conversionValue(operation.evaluateValueLanguage(analysis, destination, language, text, index))
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

func parseSequence(language valueLanguage, texts []string) ([]any, error) {
	values := make([]any, len(texts))
	for i, text := range texts {
		value, err := language.Parse(text)
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

func splitContribution(text, delimiter string) []string {
	if delimiter == "" {
		return []string{text}
	}
	return strings.Split(text, delimiter)
}

// environmentCollectionParts reserves the exact empty environment value
// for an empty segment/collection. Interior empty fields in a nonempty value
// remain real element/entry texts and are therefore still split normally.
func environmentCollectionParts(text, delimiter string) []string {
	if text == "" {
		return nil
	}
	return splitContribution(text, delimiter)
}

func resolutionIssueKind(err error) valueIssueKind {
	if errors.Is(err, errSameTierConflict) || errors.Is(err, errMultipleResolutionTiers) ||
		errors.Is(err, errKeyedDuplicate) {
		return valueIssueResolutionConflict
	}
	return valueIssueInvalidInput
}

func appendUniqueOrigin(values []InputOriginID, value InputOriginID) []InputOriginID {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func findPlanIndex(plans []valueCandidatePlan, producerKind ValueProducerKind, tier ResolutionTier, order uint64) int {
	for i, plan := range plans {
		if plan.producerKind == producerKind && plan.tier == tier && plan.order == order {
			return i
		}
	}
	return -1
}
