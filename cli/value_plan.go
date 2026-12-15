package cli

import (
	"context"
	"slices"
	"strings"
)

type valueCandidateComponentInput struct {
	text          string
	decomposition *keyedEntriesExecutable
	occurrence    inputOccurrenceIdentity
	authoredIndex int
	present       bool
	origins       []InputOriginID
	start         int
	hasRange      bool
}

type componentRole uint8

const (
	componentScalar componentRole = iota + 1
	componentElement
	componentKey
	componentValue
)

// Evaluated components retain semantic identity independently of typed data.
// They belong to candidate settlement, never to application configuration.
type evaluatedComponent struct {
	value any
	entry ValueDomainEntryID
}

type evaluatedEntry struct {
	key, value evaluatedComponent
}

type evaluatedWhole struct {
	scalar   evaluatedComponent
	elements []evaluatedComponent
	entries  []evaluatedEntry
}

type keyedEntryPlan struct {
	keyInput   valueCandidateComponentInput
	valueInput valueCandidateComponentInput
	key        func() (evaluatedComponent, error)
	value      func() (evaluatedComponent, error)
}

type valuePlanBuilder struct {
	state    *branch
	profiles map[CommandID]GrammarProfileID
	selected map[CommandID]struct{}
	include  map[ValueID]struct{}
	plans    map[ValueID][]valueCandidatePlan
	analysis *valueAnalysis
}

// A contribution has one materialization shape; alternatives are never stored
// as inactive closures and sentinel flags on the same candidate.
type valueContribution interface{ valueContribution() }

type wholeValueContribution struct {
	evaluate            func() (evaluatedWhole, error)
	tokenRepresentation func() ([]string, bool, error)
}

func (wholeValueContribution) valueContribution() {}

type sequenceValueContribution struct {
	evaluate func() ([]evaluatedComponent, error)
	inputs   []valueCandidateComponentInput
	kind     sequenceContributionKind
}

func (sequenceValueContribution) valueContribution() {}

type keyedEntryContribution struct {
	entries      []keyedEntryPlan
	failureInput valueCandidateComponentInput
	err          error
}

func (keyedEntryContribution) valueContribution() {}

// Explicit custom decomposition runs at destination settlement, not planning.
type keyedDecompositionContribution struct {
	evaluate func() keyedEntryContribution
}

func (keyedDecompositionContribution) valueContribution() {}

type keyedReplacementContribution struct {
	entries      []keyedEntryPlan
	failureInput valueCandidateComponentInput
	err          error
}

func (keyedReplacementContribution) valueContribution() {}

type valueCandidatePlan struct {
	batchSource      semanticProducerSource
	authored         shortcutDefaultOccurrence
	supply           *suppliedValue
	deferredProducer bool
	admission        []conversionRangeCoordinate
	occurrenceForm   flagOccurrenceForm
	selectionOrdinal int
	shortcutTexts    []string
	producerKind     ValueProducerKind
	tier             ResolutionTier
	order            uint64
	sensitive        bool
	origins          []InputOriginID
	declaration      valueCandidateDeclaration
	selectionForm    ArgumentFormID
	input            string
	hasInput         bool
	inputSource      InputSourceID
	producerIndex    int
	tracker          *producerTracker
	contribution     valueContribution
}

// candidateInput carries the common candidate producer metadata across the
// scalar, sequence and keyed resolvers. The durable candidate retains its
// own defensive copy after validation and ID allocation.
func (p valueCandidatePlan) candidateInput() valueCandidateInput {
	input := valueCandidateInput{
		deferredProducer: p.deferredProducer,
		ProducerIndex:    p.producerIndex,
		ProducerKind:     p.producerKind,
		Tier:             p.tier,
		Order:            p.order,
		Sensitive:        p.sensitive,
		Origins:          p.origins,
	}
	return input
}

func (b *valuePlanBuilder) addGrammar(ctx context.Context, model grammarView, grammar grammarResult) {
	input := grammar.input
	flags := make(map[FlagID]flagGrammar)
	spellings := make(map[FlagSpellingID]flagSpellingGrammar)
	for _, command := range grammar.Selection.Path {
		for _, flag := range model.Flags(command) {
			flags[flag.id] = flag
			for _, spelling := range flag.spellings {
				spellings[spelling.id] = spelling
			}
		}
	}

	forms := make(map[ArgumentFormID]argumentFormGrammar)
	terms := make(map[ArgumentTermID]argumentTermGrammar)
	for _, form := range model.ArgumentForms(grammar.Selection.Selected) {
		forms[form.id] = form
		for _, term := range form.terms {
			terms[term.id] = term
		}
	}

	b.addFlags(ctx, input, grammar, flags, spellings, 0)
	flagOrderCount := uint64(len(grammar.Occurrences))
	selectionCount := b.addArgumentForms(grammar, forms, flagOrderCount)
	termOrderBase := flagOrderCount + checkedUint64FromInt(selectionCount)
	b.addArgumentTerms(ctx, input, grammar, terms, termOrderBase)
}

func (b *valuePlanBuilder) addFlags(ctx context.Context, input scannerInput, grammar grammarResult, flags map[FlagID]flagGrammar, spellings map[FlagSpellingID]flagSpellingGrammar, orderBase uint64) {
	// Count is one aggregated candidate per flag declaration, not one scalar
	// candidate per occurrence.
	type countFlagPlan struct {
		origins    []InputOriginID
		admissions []conversionRangeCoordinate
		firstOrder uint64
		count      int
	}
	countPlans := make(map[FlagID]*countFlagPlan)
	for index, occurrence := range grammar.Occurrences {
		flag, ok := flags[occurrence.Flag]
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		if _, ok := b.selected[flag.command]; !ok || !grammarProfileApplies(grammar.SelectedProfiles, flag.command, flag.profile) {
			continue
		}
		if b.include != nil {
			if _, wanted := b.include[occurrence.Destination]; !wanted {
				continue
			}
		}
		definition, ok := b.state.model.destinationDefinition(occurrence.Destination)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		spelling, ok := spellings[occurrence.Spelling]
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		originList := occurrenceOrigins(grammar, occurrence)
		selecting, valid := argumentConversionRange(input, []int{occurrence.TokenIndex})
		owned, valuesValid := flagConversionRange(input, occurrence)
		if !valid || !valuesValid {
			b.analysis.Unsupported = true
			continue
		}
		if occurrence.MemberEnd > occurrence.MemberStart {
			member := &selecting[0]
			member.start = occurrence.MemberStart
			member.end = occurrence.MemberEnd
			member.text = member.text[member.start:member.end]
		}
		admission := slices.Concat(selecting, owned)
		valueType, hasType := definition.ValueType()
		order := orderBase + uint64(index) + 1
		if hasType && valueType.Kind == ValueKindCount {
			entry := countPlans[occurrence.Flag]
			if entry == nil {
				entry = &countFlagPlan{
					firstOrder: order,
				}
				countPlans[occurrence.Flag] = entry
			}
			entry.origins = append(entry.origins, originList...)
			entry.admissions = append(entry.admissions, admission...)
			entry.count++
			continue
		}
		sourceOrigins := make([]InputOriginID, 0, len(owned))
		for _, coordinate := range owned {
			if coordinate.origin.present() {
				sourceOrigins = append(sourceOrigins, coordinate.origin)
			}
		}
		if len(sourceOrigins) == 0 && len(selecting) != 0 && selecting[0].origin.present() {
			sourceOrigins = append(sourceOrigins, selecting[0].origin)
		}
		inputSource := b.state.commonOriginSource(sourceOrigins)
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
			inputSource:    inputSource,
			admission:      admission,
			occurrenceForm: occurrence.OccurrenceForm,
		}
		value, fixed, sensitive := spelling.FixedValue()
		if !fixed && occurrence.OccurrenceForm == flagOccurrenceFormImplicit {
			value, fixed, sensitive = spelling.ImplicitValue()
			if !fixed {
				b.analysis.Unsupported = true
				continue
			}
		}
		if fixed {
			plan.sensitive = plan.sensitive || sensitive
			if _, whole := flag.TokenLanguage(); whole {
				plan.contribution = b.state.typedWholeContribution(occurrence.Destination, definition, value)
			} else {
				contribution, valid := b.state.fixedContribution(occurrence.Destination, definition, value)
				if !valid {
					b.analysis.Unsupported = true
					continue
				}
				plan.contribution = contribution
			}
			b.plans[occurrence.Destination] = append(b.plans[occurrence.Destination], plan)
			continue
		}
		if len(owned) == 0 {
			b.analysis.Unsupported = true
			continue
		}
		texts := make([]string, len(owned))
		for i, coordinate := range owned {
			texts[i] = coordinate.text
		}
		plan.input = strings.Join(texts, "\x00")
		plan.hasInput = true
		if language, present := flag.TokenLanguage(); present {
			convert := b.state.bindTokens(ctx, plan.authored, language, texts, owned)
			plan.contribution = b.state.tokenContribution(flag.destination, definition, flag.valuesPerOccurrence, convert)
		} else {
			inputs := make([]valueCandidateComponentInput, len(owned))
			for i, coordinate := range owned {
				component := valueCandidateComponentInput{
					text:       coordinate.text,
					present:    true,
					occurrence: coordinate.occurrence,
					start:      coordinate.start,
				}
				if coordinate.origin.present() {
					component.origins = []InputOriginID{coordinate.origin}
					component.hasRange = true
				}
				inputs[i] = component
			}
			if !b.planFlag(&plan, flag, definition, inputs) {
				b.analysis.Unsupported = true
				continue
			}
		}
		b.plans[occurrence.Destination] = append(b.plans[occurrence.Destination], plan)
	}
	for flagID, entry := range countPlans {
		flag := flags[flagID]
		if b.include != nil {
			if _, wanted := b.include[flag.destination]; !wanted {
				continue
			}
		}
		count := entry.count
		evaluateCount := func() (evaluatedWhole, error) {
			evaluated := evaluatedWhole{
				scalar: evaluatedComponent{
					value: count,
				},
			}
			return evaluated, nil
		}
		plan := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindFlag,
			tier:          ResolutionTierExplicit,
			order:         entry.firstOrder,
			admission:     entry.admissions,
			origins:       append([]InputOriginID(nil), entry.origins...),
			declaration: candidateFlagDeclaration{
				flag: flagID,
			},
			contribution: wholeValueContribution{
				evaluate: evaluateCount,
			},
		}
		destination := flag.destination
		b.plans[destination] = append(b.plans[destination], plan)
	}
}

// Text supplied through a flag uses its accepted component language regardless
// of contribution tier. The caller establishes input and whole-token custody.
func (b *valuePlanBuilder) planFlag(plan *valueCandidatePlan, flag flagGrammar, definition destinationDefinition, inputs []valueCandidateComponentInput) bool {
	destination := flag.destination
	switch definition.Kind() {
	case destinationKindScalar:
		if len(inputs) != 1 {
			return false
		}
		language, present := definition.Language()
		if !present {
			return false
		}
		plan.contribution = b.state.scalarContribution(destination, language, plan.authored, inputs[0])
	case destinationKindSequence:
		language, present := definition.Language()
		if !present {
			return false
		}
		delimiter, _ := flag.Delimiter()
		components := splitComponentInputs(inputs, delimiter)
		plan.contribution = b.state.sequenceContribution(destination, language, plan.authored, components, sequenceContributionSegment)
	case destinationKindKeyed:
		language, present := definition.KeyedLanguage()
		if !present {
			return false
		}
		if parser, custom := flag.KeyedEntriesParser(); custom {
			tracker := &producerTracker{}
			decompose := b.state.bindKeyedEntries(destination, plan.authored, language, parser, inputs)
			evaluate := func() keyedEntryContribution {
				tracker.called = true
				entries := decompose()
				tracker.present = true
				if _, failed := entries.err.(inputParserFailureError); failed { //nolint:errorlint // Exact conversion outcome.
					tracker.err = entries.err
				}
				return entries
			}
			plan.tracker = tracker
			plan.contribution = keyedDecompositionContribution{
				evaluate: evaluate,
			}
			return true
		}
		delimiter, _ := flag.Delimiter()
		components := splitComponentInputs(inputs, delimiter)
		plan.contribution = b.state.keyedEntryPlans(destination, plan.authored, language, components)
	default:
		return false
	}
	return true
}

func (b *valuePlanBuilder) addArgumentForms(grammar grammarResult, forms map[ArgumentFormID]argumentFormGrammar, orderBase uint64) int {
	selectedForm, ok := forms[grammar.Arguments.Form]
	if grammar.Arguments.Form.present() &&
		(!ok || !grammarProfileApplies(grammar.SelectedProfiles, selectedForm.command, selectedForm.profile)) {
		b.analysis.Unsupported = true
	}
	if !grammar.Arguments.Form.present() || !ok {
		return 0
	}
	form, present := b.state.model.ArgumentForm(grammar.Arguments.Form)
	if !present {
		b.analysis.Unsupported = true
		return 0
	}
	selections := form.Selections()
	for selectionIndex, selection := range selections {
		destination := selection.destination
		if b.include != nil {
			if _, wanted := b.include[destination]; !wanted {
				continue
			}
		}
		definition, found := b.state.model.destinationDefinition(destination)
		if !found {
			b.analysis.Unsupported = true
			continue
		}
		candidate := valueCandidatePlan{
			producerIndex:    -1,
			producerKind:     ValueProducerKindArgument,
			tier:             ResolutionTierExplicit,
			order:            orderBase + uint64(selectionIndex) + 1,
			selectionForm:    form.meta.id,
			selectionOrdinal: selectionIndex,
		}
		contribution, valid := b.state.fixedContribution(selection.destination, definition, selection.value)
		if !valid {
			b.analysis.Unsupported = true
			continue
		}
		candidate.contribution = contribution
		b.plans[destination] = append(b.plans[destination], candidate)
	}
	return len(selections)
}

func (b *valuePlanBuilder) addArgumentTerms(ctx context.Context, input scannerInput, grammar grammarResult, terms map[ArgumentTermID]argumentTermGrammar, orderBase uint64) {
	for allocationIndex, allocation := range grammar.Arguments.Terms {
		term, ok := terms[allocation.Term]
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		destination, hasDestination := term.Destination()
		if !hasDestination {
			continue
		}
		if b.include != nil {
			if _, wanted := b.include[destination]; !wanted {
				continue
			}
		}
		definition, ok := b.state.model.destinationDefinition(destination)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		origins := indicesOrigins(input, allocation.Indices)
		admission, valid := argumentConversionRange(input, allocation.Indices)
		if !valid {
			b.analysis.Unsupported = true
			continue
		}
		values := make([]string, len(allocation.Indices))
		for i, inputIndex := range allocation.Indices {
			if inputIndex >= 0 && inputIndex < len(input.args) {
				values[i] = input.args[inputIndex]
			}
		}
		inputSource := b.state.commonOriginSource(origins)
		plan := valueCandidatePlan{
			producerKind: ValueProducerKindArgument,
			tier:         ResolutionTierExplicit,
			order:        orderBase + uint64(allocationIndex) + 1,
			origins:      origins,
			declaration: candidateArgumentDeclaration{
				term: term.id,
			},
			inputSource: inputSource,
			admission:   admission,
		}
		switch term.Kind() {
		case ArgumentTermValue:
			if len(values) == 0 {
				continue
			}
			language, languageOK := definition.Language()
			if !languageOK {
				b.analysis.Unsupported = true
				continue
			}
			switch {
			case definition.Kind() == destinationKindSequence:
				inputs := componentInputs(values, allocation.Indices, input)
				conversions := make([]func() (evaluatedComponent, error), len(values))
				for i, coordinate := range admission {
					convert := b.state.bindArgumentValue(destination, language, coordinate)
					conversions[i] = b.state.bindArgumentComponent(destination, componentElement, convert)
				}
				plan.contribution = sequenceContribution(inputs, conversions, sequenceContributionSegment)
			case len(values) == 1:
				text := values[0]
				plan.input, plan.hasInput = text, true
				convert := b.state.bindArgumentValue(destination, language, admission[0])
				evaluate := b.state.bindArgumentComponent(destination, componentScalar, convert)
				plan.contribution = scalarContribution(evaluate)
			default:
				b.analysis.Unsupported = true
				continue
			}
		case ArgumentTermRemainder:
			plan.producerKind = ValueProducerKindRemainder
			model := b.state.model
			texts := append([]string(nil), values...)
			inputs := componentInputs(texts, allocation.Indices, input)
			evaluateRemainder := func() ([]evaluatedComponent, error) {
				return typedTransferSegment(model, destination, definition, texts)
			}
			plan.contribution = sequenceValueContribution{
				kind:     sequenceContributionSegment,
				inputs:   inputs,
				evaluate: evaluateRemainder,
			}
		case ArgumentTermPassThrough:
			plan.producerKind = ValueProducerKindPassThrough
			model := b.state.model
			texts := append([]string(nil), values...)
			inputs := componentInputs(texts, allocation.Indices, input)
			evaluatePassThrough := func() ([]evaluatedComponent, error) {
				return typedTransferSegment(model, destination, definition, texts)
			}
			plan.contribution = sequenceValueContribution{
				kind:     sequenceContributionSegment,
				inputs:   inputs,
				evaluate: evaluatePassThrough,
			}
			if wrapperDest, spellings, hasWrapperHelp := term.WrapperHelp(); hasWrapperHelp && len(values) > 0 && slices.Contains(spellings, values[0]) {
				if wrapperRecord, ok := model.Destination(wrapperDest); ok {
					if wrapperDef, ok := wrapperRecord.Definition(); ok {
						wrapperOrigins := origins[:1]
						wrapperSource := b.state.commonOriginSource(wrapperOrigins)
						wrapperPlan := valueCandidatePlan{
							producerKind: ValueProducerKindPassThrough,
							tier:         ResolutionTierExplicit,
							order:        orderBase + uint64(allocationIndex) + 1,
							origins:      wrapperOrigins,
							declaration: candidateArgumentDeclaration{
								term: term.id,
							},
							inputSource:  wrapperSource,
							admission:    admission[:1],
							contribution: b.state.typedWholeContribution(wrapperDest, wrapperDef, true),
						}
						b.plans[wrapperDest] = append(b.plans[wrapperDest], wrapperPlan)
					}
				}
			}
		case ArgumentTermTokens:
			language, languageOK := term.TokenLanguage()
			if !languageOK {
				b.analysis.Unsupported = true
				continue
			}
			convert := b.state.bindTokens(ctx, plan.authored, language, values, admission)
			plan.contribution = b.state.tokenContribution(destination, definition, term.count, convert)
		default:
			continue
		}
		b.plans[destination] = append(b.plans[destination], plan)
	}
}

func (b *branch) typedWholeContribution(destination ValueID, definition destinationDefinition, value any) wholeValueContribution {
	model := b.model
	evaluate := func() (evaluatedWhole, error) {
		snapshot, ok := definition.Snapshot(value)
		if !ok {
			return evaluatedWhole{}, errValueLanguageTypeMismatch
		}
		return evaluateTypedContribution(model, destination, definition, snapshot)
	}
	contribution := wholeValueContribution{
		evaluate: evaluate,
	}
	return contribution
}

func (b *branch) fixedContribution(destination ValueID, definition destinationDefinition, value any) (valueContribution, bool) {
	switch definition.Kind() {
	case destinationKindScalar, destinationKindOpaque:
		return b.typedWholeContribution(destination, definition, value), true
	case destinationKindSequence:
		_, ok := definition.UnpackSequence(value)
		if !ok {
			return nil, false
		}
		model := b.model
		evaluateSequence := func() ([]evaluatedComponent, error) {
			evaluated, err := evaluateTypedContribution(model, destination, definition, value)
			return evaluated.elements, err
		}
		contribution := sequenceValueContribution{
			kind:     sequenceContributionSegment,
			evaluate: evaluateSequence,
		}
		return contribution, true
	case destinationKindKeyed:
		entries, err := definition.UnpackKeyed(value)
		keyed, ok := definition.KeyedLanguage()
		if !ok {
			return nil, false
		}
		model := b.model
		keyLanguage := keyed.key
		valueLanguage := keyed.value
		contribution := keyedEntryContribution{
			err: err,
		}
		for _, entry := range entries {
			keyValue := entry.Key
			itemValue := entry.Value
			evaluateKeyEntry := func() (evaluatedComponent, error) {
				keySnapshot := snapshotMutableValue(keyValue)
				return evaluateTypedComponent(model, destination, componentKey, keyLanguage, keySnapshot)
			}
			evaluateValueEntry := func() (evaluatedComponent, error) {
				itemSnapshot := snapshotMutableValue(itemValue)
				return evaluateTypedComponent(model, destination, componentValue, valueLanguage, itemSnapshot)
			}
			entryPlan := keyedEntryPlan{
				key:   evaluateKeyEntry,
				value: evaluateValueEntry,
			}
			contribution.entries = append(contribution.entries, entryPlan)
		}
		return contribution, true
	default:
		return nil, false
	}
}

func (b *valuePlanBuilder) addEnvironment(operation *invocation) {
	matches, err := b.state.matchEnvironment(operation)
	if err != nil {
		b.analysis.Unsupported = true
		b.analysis.Issues = append(b.analysis.Issues, valueIssue{
			Kind: valueIssueUnsupported,
			Err:  err,
		})
		return
	}
	for index, match := range matches {
		record, ok := b.state.model.EnvironmentInput(match.Producer)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		if _, ok := b.selected[record.command]; !ok ||
			!grammarProfileApplies(b.profiles, record.command, record.meta.profile) {
			continue
		}
		if b.include != nil {
			if _, wanted := b.include[match.Destination]; !wanted {
				continue
			}
		}
		definition, ok := b.state.model.destinationDefinition(match.Destination)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		environmentSource := operation.EnvironmentSource()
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
			inputSource: environmentSource.id,
		}
		origin, ok := b.state.originRecord(match.Origin)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		text := match.Name + "=" + match.ValueText
		plan.admission = []conversionRangeCoordinate{{
			origin:     match.Origin,
			occurrence: origin.occurrence,
			text:       text,
			end:        len(text),
		}}
		switch match.Contribution {
		case environmentContributionScalar:
			language, ok := definition.Language()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			input := valueCandidateComponentInput{
				text:       match.ValueText,
				occurrence: origin.occurrence,
				present:    true,
				origins:    []InputOriginID{match.Origin},
				start:      len(match.Name) + 1,
				hasRange:   true,
			}
			plan.contribution = b.state.scalarContribution(match.Destination, language, plan.authored, input)
		case environmentContributionSequenceElements:
			language, ok := definition.Language()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			inputs := environmentComponentInputs(match, origin.occurrence)
			if match.ValueText == "" {
				inputs = nil
			}
			plan.contribution = b.state.sequenceContribution(match.Destination, language, plan.authored, inputs, sequenceContributionSegment)
		case environmentContributionWholeSequence:
			language, ok := definition.Language()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			inputs := environmentComponentInputs(match, origin.occurrence)
			if match.ValueText == "" {
				inputs = nil
			}
			plan.contribution = b.state.sequenceContribution(match.Destination, language, plan.authored, inputs, sequenceContributionWhole)
		case environmentContributionKeyedEntries:
			language, ok := definition.KeyedLanguage()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			contribution := keyedEntryContribution{}
			if record.prefix {
				keyStart := len(match.Name) - len(match.KeyText)
				valueStart := len(match.Name) + 1
				raw := valueCandidateComponentInput{
					occurrence: origin.occurrence,
					origins:    []InputOriginID{match.Origin},
					start:      keyStart,
					text:       match.KeyText + "=" + match.ValueText,
					hasRange:   true,
				}
				keyInput := raw.component(match.KeyText, keyStart)
				valueInput := raw.component(match.ValueText, valueStart)
				entry := keyedEntryPlan{
					keyInput:   keyInput,
					valueInput: valueInput,
				}
				b.state.bindEntry(match.Destination, plan.authored, language, raw, 0, &entry)
				contribution.entries = []keyedEntryPlan{entry}
			} else if match.ValueText != "" {
				raw := environmentComponentInputs(match, origin.occurrence)
				contribution = b.state.keyedEntryPlans(match.Destination, plan.authored, language, raw)
			}
			plan.contribution = contribution
		case environmentContributionWholeKeyed:
			language, ok := definition.KeyedLanguage()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			contribution := keyedReplacementContribution{}
			if match.ValueText != "" {
				raw := environmentComponentInputs(match, origin.occurrence)
				batch := b.state.keyedEntryPlans(match.Destination, plan.authored, language, raw)
				contribution.entries = batch.entries
				contribution.failureInput = batch.failureInput
				contribution.err = batch.err
			}
			plan.contribution = contribution
		default:
			b.analysis.Unsupported = true
			continue
		}
		b.plans[match.Destination] = append(b.plans[match.Destination], plan)
	}
}

func occurrenceOrigins(grammar grammarResult, occurrence flagOccurrence) []InputOriginID {
	var origins []InputOriginID
	if occurrence.SelectionOrigin.present() {
		origins = append(origins, occurrence.SelectionOrigin)
	}
	for _, index := range occurrence.ValueIndices {
		origin, ok := grammar.input.origin(index)
		if ok {
			origins = appendUniqueOrigin(origins, origin.id)
		}
	}
	if index, present := occurrence.TerminatorIndex.value(); present {
		origin, ok := grammar.input.origin(index)
		if ok {
			origins = appendUniqueOrigin(origins, origin.id)
		}
	}
	return origins
}

func indicesOrigins(input scannerInput, indices []int) []InputOriginID {
	result := make([]InputOriginID, 0, len(indices))
	for _, index := range indices {
		if origin, ok := input.origin(index); ok {
			result = append(result, origin.id)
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

func componentInputs(texts []string, indices []int, input scannerInput) []valueCandidateComponentInput {
	result := make([]valueCandidateComponentInput, len(texts))
	for i, text := range texts {
		result[i] = valueCandidateComponentInput{
			text:    text,
			present: true,
		}
		if i < len(indices) {
			result[i].occurrence = input.bindings[indices[i]].occurrence
			if origin, ok := input.origin(indices[i]); ok {
				result[i].origins = []InputOriginID{origin.id}
			}
		}
	}
	return result
}

func splitComponentInputs(inputs []valueCandidateComponentInput, delimiter string) []valueCandidateComponentInput {
	if delimiter == "" {
		return inputs
	}
	var result []valueCandidateComponentInput
	for _, input := range inputs {
		start := input.start
		for _, text := range splitContribution(input.text, delimiter) {
			component := input
			component.text = text
			component.start = start
			result = append(result, component)
			start += len(text) + len(delimiter)
		}
	}
	return result
}

func environmentComponentInputs(match environmentProducerMatch, occurrence inputOccurrenceIdentity) []valueCandidateComponentInput {
	input := valueCandidateComponentInput{
		text:       match.ValueText,
		present:    true,
		origins:    []InputOriginID{match.Origin},
		occurrence: occurrence,
		start:      len(match.Name) + 1,
		hasRange:   true,
	}
	return splitComponentInputs([]valueCandidateComponentInput{input}, match.Delimiter)
}

// A malformed owned entry is a rejection, not an unsupported producer.
// Only assert source coordinates when the raw component has an exact mapping.
// A component retains the originating occurrence and origins. Derived text
// has no physical source range; its conversion key uses the raw entry.
func (c valueCandidateComponentInput) component(text string, start int) valueCandidateComponentInput {
	origins := slices.Clone(c.origins)
	component := valueCandidateComponentInput{
		text:       text,
		occurrence: c.occurrence,
		present:    true,
		origins:    origins,
		start:      start,
		hasRange:   c.hasRange && start >= 0,
	}
	return component
}

func (b *branch) bindEntry(destination ValueID, authored shortcutDefaultOccurrence, language keyedValueLanguage, raw valueCandidateComponentInput, index int, entry *keyedEntryPlan) bool {
	key := raw.componentKey(authored, entry.keyInput, index, componentKey)
	entry.key = b.bindComponent(destination, language.key, key, entry.keyInput, componentKey)
	valueLanguage := language.value
	if !entry.valueInput.present {
		keyOnly, ok := language.KeyOnly()
		if !ok {
			return false
		}
		entry.value = func() (evaluatedComponent, error) {
			owned := snapshotMutableValue(keyOnly)
			return evaluateTypedComponent(b.model, destination, componentValue, valueLanguage, owned)
		}
		return true
	}
	key = raw.componentKey(authored, entry.valueInput, index, componentValue)
	entry.value = b.bindComponent(destination, valueLanguage, key, entry.valueInput, componentValue)
	return true
}

func (b *branch) bindKeyedEntries(destination ValueID, authored shortcutDefaultOccurrence, language keyedValueLanguage, parser *keyedEntriesExecutable, inputs []valueCandidateComponentInput) func() keyedEntryContribution {
	conversions := make([]func() conversionOutcome, len(inputs))
	for i, input := range inputs {
		conversions[i] = b.bindDecomposition(authored, parser, input)
	}
	return func() keyedEntryContribution {
		var result keyedEntryContribution
		for i, input := range inputs {
			outcome := conversions[i]()
			value, ok := outcome.Value()
			if !ok {
				failure := keyedEntryContribution{
					failureInput: input,
					err:          outcome.err,
				}
				return failure
			}
			entries, ok := value.([]KeyedEntryText)
			if !ok {
				panic("cli: keyed decomposition returned a non-keyed entry value")
			}
			input.decomposition = parser
			for index, raw := range entries {
				keyInput := input.component(raw.Key, -1)
				entry := keyedEntryPlan{
					keyInput: keyInput,
				}
				if raw.HasValue {
					entry.valueInput = input.component(raw.Value, -1)
				}
				if !b.bindEntry(destination, authored, language, input, index, &entry) {
					err := b.keyedEntryValueRequired(authored, input, index)
					failure := keyedEntryContribution{
						failureInput: input,
						err:          err,
					}
					return failure
				}
				result.entries = append(result.entries, entry)
			}
		}
		return result
	}
}

func (b *branch) keyedEntryPlans(destination ValueID, authored shortcutDefaultOccurrence, language keyedValueLanguage, inputs []valueCandidateComponentInput) keyedEntryContribution {
	result := keyedEntryContribution{
		entries: make([]keyedEntryPlan, 0, len(inputs)),
	}
	separator := language.separator
	for index, input := range inputs {
		keyText, valueText, hasValue := strings.Cut(input.text, separator)
		keyInput := input.component(keyText, input.start)
		entry := keyedEntryPlan{
			keyInput: keyInput,
		}
		if hasValue {
			valueStart := input.start + len(keyText) + len(separator)
			entry.valueInput = input.component(valueText, valueStart)
		}
		if !b.bindEntry(destination, authored, language, input, index, &entry) {
			err := b.keyedEntryValueRequired(authored, input, index)
			failure := keyedEntryContribution{
				failureInput: input,
				err:          err,
			}
			return failure
		}
		result.entries = append(result.entries, entry)
	}
	return result
}

// Token languages establish a whole typed contribution. They do not replace
// the destination's membership contract.
func typedTokenContribution(model *model, destination ValueID, definition destinationDefinition, outcome conversionOutcome) (evaluatedWhole, error) {
	value, ok := outcome.Value()
	if !ok {
		return evaluatedWhole{}, outcome.err
	}
	result, err := evaluateTypedContribution(model, destination, definition, value)
	if exactErrorIdentity(err, errInvalidKeyedKey) {
		failure := rejectedConversion(err)
		return evaluatedWhole{}, failure.err
	}
	return result, err
}

func typedTransferSegment(model *model, destination ValueID, definition destinationDefinition, texts []string) ([]evaluatedComponent, error) {
	language, ok := definition.Language()
	if !ok {
		return nil, errValueLanguageTypeMismatch
	}
	items := make([]evaluatedComponent, 0, len(texts))
	for _, text := range texts {
		item, err := evaluateTypedComponent(model, destination, componentElement, language, text)
		if err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (b *branch) scalarContribution(destination ValueID, language valueLanguage, authored shortcutDefaultOccurrence, input valueCandidateComponentInput) wholeValueContribution {
	key := input.componentKey(authored, input, 0, componentScalar)
	convert := b.bindComponent(destination, language, key, input, componentScalar)
	return scalarContribution(convert)
}

func scalarContribution(convert func() (evaluatedComponent, error)) wholeValueContribution {
	evaluate := func() (evaluatedWhole, error) {
		component, err := convert()
		result := evaluatedWhole{
			scalar: component,
		}
		return result, err
	}
	contribution := wholeValueContribution{
		evaluate: evaluate,
	}
	return contribution
}

func (b *branch) sequenceContribution(destination ValueID, language valueLanguage, authored shortcutDefaultOccurrence, inputs []valueCandidateComponentInput, kind sequenceContributionKind) sequenceValueContribution {
	conversions := make([]func() (evaluatedComponent, error), len(inputs))
	for i, input := range inputs {
		key := input.componentKey(authored, input, i, componentElement)
		conversions[i] = b.bindComponent(destination, language, key, input, componentElement)
	}
	return sequenceContribution(inputs, conversions, kind)
}

func sequenceContribution(inputs []valueCandidateComponentInput, conversions []func() (evaluatedComponent, error), kind sequenceContributionKind) sequenceValueContribution {
	evaluate := func() ([]evaluatedComponent, error) {
		values := make([]evaluatedComponent, len(conversions))
		for i, convert := range conversions {
			value, err := convert()
			if err != nil {
				return values[:i], err
			}
			values[i] = value
		}
		return values, nil
	}
	contribution := sequenceValueContribution{
		kind:     kind,
		inputs:   inputs,
		evaluate: evaluate,
	}
	return contribution
}

func (b *branch) tokenContribution(destination ValueID, definition destinationDefinition, count semanticCountRange, convert func() (conversionOutcome, *conversionReceipt)) wholeValueContribution {
	evaluate := func() (evaluatedWhole, error) {
		outcome, _ := convert()
		return typedTokenContribution(b.model, destination, definition, outcome)
	}
	represent := func() ([]string, bool, error) {
		outcome, _ := convert()
		return outcome.TokenRepresentation(count)
	}
	contribution := wholeValueContribution{
		evaluate:            evaluate,
		tokenRepresentation: represent,
	}
	return contribution
}

func splitContribution(text, delimiter string) []string {
	if delimiter == "" {
		return []string{text}
	}
	return strings.Split(text, delimiter)
}

func resolutionIssueKind(err error) valueIssueKind {
	// The callback boundary retains the origin as an explicit error type.
	// Candidate conversion failures and resolution conflicts remain separate.
	// The callback-origin carrier belongs to this exact error node. Descendant
	// searches would classify another failure according to a nested callback.
	if _, ok := err.(valueProducerError); ok { //nolint:errorlint // Exact-node classification.
		return valueIssueProducerFailure
	}
	if exactErrorIdentity(err, errSameTierConflict) || exactErrorIdentity(err, errMultipleResolutionTiers) ||
		exactErrorIdentity(err, errKeyedDuplicate) {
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
