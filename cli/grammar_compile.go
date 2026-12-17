package cli

import (
	"slices"
	"strings"
)

type flagGrammarSemantics struct {
	placement          FlagPlacement
	occurrences        semanticCountRange
	values             semanticCountRange
	delimiter          string
	terminator         string
	hyphenValues       HyphenValueMode
	tokenLanguageName  string
	tokenLanguage      tokenLanguage
	keyedEntriesParser *keyedEntriesExecutable
}

func prepareFlagGrammar(value flagAcceptanceInput, destination destinationAcceptanceInput, dialect dialectInput) (flagGrammarSemantics, bool) {
	occurrences := Count.ZeroOrMore()
	if value.occurrencesSet {
		occurrences = value.occurrences
	}
	var values CountRange
	switch value.producer {
	case flagProducerBool, flagProducerCount:
		values = Count.Exactly(0)
	case flagProducerScalar, flagProducerSequence, flagProducerKeyed, flagProducerKeyedEntries:
		values = Count.Exactly(1)
	case flagProducerTokens:
		values = value.tokenCount
	default:
		return flagGrammarSemantics{}, false
	}
	if value.valuesSet {
		if !value.producer.acceptsValueCount() {
			return flagGrammarSemantics{}, false
		}
		values = value.valuesPerOccurrence
	}
	placement := dialect.DefaultFlagPlacement
	if value.placementSet {
		mapped, ok := prepareFlagPlacement(value.placement)
		if !ok {
			return flagGrammarSemantics{}, false
		}
		placement = mapped
	}
	hyphenValues := HyphenValueDisallow
	if value.hyphenValuesSet {
		if !value.hyphenValues.valid() {
			return flagGrammarSemantics{}, false
		}
		hyphenValues = value.hyphenValues
		if hyphenValues == HyphenValueNegativeNumbers && !destination.signedInteger() {
			return flagGrammarSemantics{}, false
		}
	}
	var delimiter string
	if value.delimiterSet {
		if value.delimiter == "" {
			return flagGrammarSemantics{}, false
		}
		if value.producer != flagProducerSequence && value.producer != flagProducerKeyed {
			return flagGrammarSemantics{}, false
		}
		delimiter = value.delimiter
	}
	var terminator string
	if value.terminatorSet {
		if value.terminator == "" || strings.ContainsRune(value.terminator, '\x00') {
			return flagGrammarSemantics{}, false
		}
		terminator = value.terminator
	}
	semanticOccurrences, ok := prepareCountRange(occurrences)
	if !ok {
		return flagGrammarSemantics{}, false
	}
	if value.required && semanticOccurrences.minimum == 0 {
		maximum, bounded := semanticOccurrences.Maximum()
		if bounded {
			if maximum == 0 {
				return flagGrammarSemantics{}, false
			}
			semanticOccurrences = boundedCount(1, maximum)
		} else {
			semanticOccurrences = unboundedCount(1)
		}
	}
	semanticValues, ok := prepareCountRange(values)
	if !ok {
		return flagGrammarSemantics{}, false
	}
	if value.producer == flagProducerTokens && values.minimum < 1 {
		return flagGrammarSemantics{}, false
	}
	if value.producer.acceptsValueCount() && values.minimum < 1 {
		return flagGrammarSemantics{}, false
	}
	if delimiter != "" && semanticValues.minimum < 1 {
		return flagGrammarSemantics{}, false
	}
	if value.producer == flagProducerKeyedEntries {
		if value.keyedEntriesParser == nil {
			return flagGrammarSemantics{}, false
		}
		if value.delimiterSet {
			return flagGrammarSemantics{}, false
		}
	} else if value.keyedEntriesParser != nil {
		return flagGrammarSemantics{}, false
	}
	var tokenLanguageName string
	var tokenLanguage tokenLanguage
	if value.producer == flagProducerTokens {
		tokenLanguage, _, ok = eraseTokenLanguageAny(value.tokenLanguage)
		if !ok {
			return flagGrammarSemantics{}, false
		}
		tokenLanguageName = tokenLanguage.Name()
	}
	var keyedParser *keyedEntriesExecutable
	if value.keyedEntriesParser != nil {
		keyedParser = &keyedEntriesExecutable{
			parse: value.keyedEntriesParser,
		}
	}
	grammar := flagGrammarSemantics{
		placement:          placement,
		occurrences:        semanticOccurrences,
		values:             semanticValues,
		delimiter:          delimiter,
		terminator:         terminator,
		hyphenValues:       hyphenValues,
		tokenLanguageName:  tokenLanguageName,
		tokenLanguage:      tokenLanguage,
		keyedEntriesParser: keyedParser,
	}
	return grammar, true
}

func prepareArgumentTermGrammar(draft *declarationCandidate, term argumentTermRef, value argumentTermAcceptanceInput, destination destinationAcceptanceInput) bool {
	count := value.count
	allocation := argumentAllocationUnspecified
	if value.optional {
		if value.kind != argumentTermValue {
			return false
		}
		count = Count.Optional()
	}
	if value.allocation != argumentAllocationUnspecified {
		switch value.allocation {
		case argumentAllocationGreedy, argumentAllocationMinimal:
			allocation = value.allocation
		default:
			return false
		}
		semanticCount, ok := prepareCountRange(count)
		if !ok {
			return false
		}
		maximum, bounded := semanticCount.Maximum()
		if bounded && maximum == semanticCount.minimum {
			return false
		}
	}
	hyphenValues := HyphenValueDisallow
	if value.hyphenValuesSet {
		if !value.hyphenValues.valid() {
			return false
		}
		hyphenValues = value.hyphenValues
		if hyphenValues == HyphenValueNegativeNumbers && !destination.signedInteger() {
			return false
		}
	}

	input := argumentTermGrammarInput{
		Allocation:           allocation,
		HyphenValues:         hyphenValues,
		Delegated:            value.delegated,
		PreferSubcommands:    value.preferSubcommands,
		WrapperHelpSpellings: value.wrapperHelpSpellings,
	}
	switch value.kind {
	case argumentTermValue, argumentTermSequence, argumentTermRemainder, argumentTermPassThrough:
		semanticCount, ok := prepareCountRange(count)
		if !ok {
			return false
		}
		input.Count = semanticCount
		switch value.kind {
		case argumentTermValue, argumentTermSequence:
			input.Kind = ArgumentTermValue
		case argumentTermRemainder:
			input.Kind = ArgumentTermRemainder
		case argumentTermPassThrough:
			input.Kind = ArgumentTermPassThrough
		case argumentTermInvalid, argumentTermTokens, argumentTermLiteral:
			panic("cli: unreachable argument term kind")
		}
	case argumentTermTokens:
		semanticCount, ok := prepareCountRange(count)
		if !ok {
			return false
		}
		language, syntax, ok := eraseTokenLanguageAny(value.tokenLanguage)
		if !ok {
			return false
		}
		input.Kind = ArgumentTermTokens
		input.Count = semanticCount
		input.TokenName = language.Name()
		input.TokenSyntax = syntax
		input.TokenLanguage = language
	case argumentTermLiteral:
		if value.literal == "" {
			return false
		}
		if value.allocation != argumentAllocationUnspecified {
			return false
		}
		if value.hyphenValuesSet {
			return false
		}
		if value.optional {
			return false
		}
		input.Kind = ArgumentTermLiteral
		input.Count = boundedCount(1, 1)
		input.Literal = value.literal
		input.EndOfOptions = value.endOfOptions
	default:
		return false
	}
	draft.ArgumentTermGrammar(term, input)
	return true
}

func flagPresentation(value flagAcceptanceInput) (presentation, string, bool, bool) {
	description := Description{
		Short: value.description,
	}
	return snapshotPresentation(description, nil, value.hidden), value.valueName, value.required, value.localeSelector
}

func argumentPresentation(value argumentTermAcceptanceInput) presentation {
	description := Description{
		Short: value.description,
	}
	return snapshotPresentation(description, nil, value.hidden)
}

func applySpellingDirective(config spellingAcceptanceConfig, directive spellingDirectiveAcceptanceInput) (spellingAcceptanceConfig, bool) {
	switch directive.kind {
	case flagSpellingDirectiveValueForms:
		config.forms = append([]FlagValueForm(nil), directive.forms...)
		config.formsSet = true
	case flagSpellingDirectiveFixedValue:
		config.fixed = true
		config.fixedValue = directive.value
		source, ok := producerSource(directive.sourceOptions)
		if !ok {
			return spellingAcceptanceConfig{}, false
		}
		config.fixedSensitive = source.sensitive
	case flagSpellingDirectiveImplicitValue:
		config.implicit = true
		config.implicitVal = directive.value
		source, ok := producerSource(directive.sourceOptions)
		if !ok {
			return spellingAcceptanceConfig{}, false
		}
		config.implicitSensitive = source.sensitive
	case flagSpellingDirectiveSensitive:
		config.sensitive = true
	case flagSpellingDirectiveHidden:
		config.hidden = true
	case flagSpellingDirectiveShadowInherited:
		if config.shadowInherited {
			return spellingAcceptanceConfig{}, false
		}
		config.shadowInherited = true
	case flagSpellingDirectiveRelease:
		if config.hasRelease {
			return spellingAcceptanceConfig{}, false
		}
		config.hasRelease = true
		config.lifecycle = directive.lifecycle
	default:
		return spellingAcceptanceConfig{}, false
	}
	return config, true
}

func prepareFlagSpellingGrammar(kind flagSpellingKind, producer flagProducerKind, config spellingAcceptanceConfig) (FlagValueMode, []flagValueForm, bool, bool) {
	if config.shadowInherited && kind != flagSpellingLong && kind != flagSpellingShort {
		return FlagValueModeUnknown, nil, false, false
	}
	if producer == flagProducerCount {
		if config.formsSet {
			return FlagValueModeUnknown, nil, false, false
		}
		if config.fixed {
			return FlagValueModeUnknown, nil, false, false
		}
		if config.implicit {
			return FlagValueModeUnknown, nil, false, false
		}
	}
	if producer == flagProducerBool {
		if config.formsSet || config.implicit {
			return FlagValueModeUnknown, nil, false, false
		}
	}
	if config.fixed && config.formsSet {
		return FlagValueModeUnknown, nil, false, false
	}
	if producer == flagProducerBool || producer == flagProducerCount || config.fixed {
		return FlagValueModeNone, nil, config.sensitive, true
	}
	forms := config.forms
	if !config.formsSet {
		forms = defaultFlagValueForms(kind, config.implicit)
	}
	semanticForms := make([]flagValueForm, 0, len(forms))
	for _, form := range forms {
		mapped, ok := prepareFlagValueForm(form)
		if !ok {
			return FlagValueModeUnknown, nil, false, false
		}
		if kind == flagSpellingLong && mapped == flagValueFormJoined {
			return FlagValueModeUnknown, nil, false, false
		}
		semanticForms = append(semanticForms, mapped)
	}
	if len(semanticForms) == 0 {
		return FlagValueModeUnknown, nil, false, false
	}
	mode := FlagValueModeRequired
	if config.implicit {
		if slices.Contains(semanticForms, flagValueFormSeparate) {
			return FlagValueModeUnknown, nil, false, false
		}
		mode = FlagValueModeOptional
	}
	return mode, semanticForms, config.sensitive, true
}

func defaultFlagValueForms(kind flagSpellingKind, implicit bool) []FlagValueForm {
	if implicit {
		switch kind {
		case flagSpellingLong:
			return []FlagValueForm{FlagValueFormAssigned}
		case flagSpellingShort:
			return []FlagValueForm{FlagValueFormJoined}
		case flagSpellingLiteral:
			return nil
		default:
			return nil
		}
	}
	switch kind {
	case flagSpellingLong:
		return []FlagValueForm{FlagValueFormSeparate, FlagValueFormAssigned}
	case flagSpellingShort:
		return []FlagValueForm{FlagValueFormSeparate, FlagValueFormJoined}
	case flagSpellingLiteral:
		return []FlagValueForm{FlagValueFormSeparate}
	default:
		return nil
	}
}

func prepareCountRange(count CountRange) (semanticCountRange, bool) {
	if !count.valid {
		return semanticCountRange{}, false
	}
	if count.minimum < 0 {
		return semanticCountRange{}, false
	}
	if count.unbounded {
		return unboundedCount(count.minimum), true
	}
	if count.maximum < count.minimum {
		return semanticCountRange{}, false
	}
	return boundedCount(count.minimum, count.maximum), true
}

func prepareFlagPlacement(value FlagPlacement) (FlagPlacement, bool) {
	switch value {
	case FlagPlacementCommand:
		return FlagPlacementCommand, true
	case FlagPlacementSubtree:
		return FlagPlacementSubtree, true
	default:
		return FlagPlacementUnknown, false
	}
}

func prepareFlagSpellingKind(value flagSpellingKind) (FlagSpellingKind, bool) {
	switch value {
	case flagSpellingLong:
		return FlagSpellingLong, true
	case flagSpellingShort:
		return FlagSpellingShort, true
	case flagSpellingLiteral:
		return FlagSpellingLiteral, true
	default:
		return FlagSpellingUnknown, false
	}
}

func prepareFlagValueForm(value FlagValueForm) (flagValueForm, bool) {
	switch value {
	case FlagValueFormSeparate:
		return flagValueFormSeparate, true
	case FlagValueFormJoined:
		return flagValueFormJoined, true
	case FlagValueFormAssigned:
		return flagValueFormAssigned, true
	default:
		return flagValueFormInvalid, false
	}
}

func applyDialectDirective(result dialectInput, directive dialectDirectiveDefinition, endOfOptionsConfigured bool) (dialectInput, bool, bool) {
	switch directive.kind {
	case dialectDirectiveFlagOrder:
		value, ok := prepareFlagOrder(directive.flagOrder)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.FlagOrder = value
	case dialectDirectiveShortFlagClustering:
		value, ok := prepareShortFlagClustering(directive.clustering)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.ShortClustering = value
	case dialectDirectiveFlagMatching:
		value, ok := prepareNameMatching(directive.matching)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.FlagMatching = value
	case dialectDirectiveCommandMatching:
		value, ok := prepareNameMatching(directive.matching)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.CommandMatching = value
	case dialectDirectiveFlagNormalization:
		value, ok := prepareNameNormalization(directive.normalization)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.FlagNormalization = value
	case dialectDirectiveCommandNormalization:
		value, ok := prepareNameNormalization(directive.normalization)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.CommandNormalization = value
	case dialectDirectiveDashlessFlags:
		value, ok := prepareDashlessFlagMode(directive.dashless)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.DashlessFlags = value
	case dialectDirectiveEndOfOptions:
		if endOfOptionsConfigured {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		if !validEndOfOptionsTokens(directive.tokens) {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		endOfOptionsConfigured = true
		result.EndOfOptions = append([]string(nil), directive.tokens...)
	case dialectDirectiveResponseFiles:
		result.ResponseFiles = directive.enabled
	case dialectDirectiveDefaultFlagPlacement:
		value, ok := prepareFlagPlacement(directive.placement)
		if !ok {
			return dialectInput{}, endOfOptionsConfigured, false
		}
		result.DefaultFlagPlacement = value
	default:
		return dialectInput{}, endOfOptionsConfigured, false
	}
	return result, endOfOptionsConfigured, true
}

func validEndOfOptionsTokens(tokens []string) bool {
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		if token == "" || strings.ContainsRune(token, '\x00') {
			return false
		}
		if _, exists := seen[token]; exists {
			return false
		}
		seen[token] = struct{}{}
	}
	return true
}

func prepareFlagOrder(value FlagOrder) (FlagOrder, bool) {
	switch value {
	case FlagOrderBeforeArguments:
		return FlagOrderBeforeArguments, true
	case FlagOrderInterspersed:
		return FlagOrderInterspersed, true
	default:
		return FlagOrderUnknown, false
	}
}

func prepareShortFlagClustering(value ShortFlagClustering) (ShortFlagClustering, bool) {
	switch value {
	case ShortFlagClusteringDisabled:
		return ShortFlagClusteringDisabled, true
	case ShortFlagClusteringEnabled:
		return ShortFlagClusteringEnabled, true
	default:
		return ShortFlagClusteringUnknown, false
	}
}

func prepareNameMatching(value NameMatching) (NameMatching, bool) {
	switch value {
	case NameMatchingExact:
		return NameMatchingExact, true
	case NameMatchingUniquePrefix:
		return NameMatchingUniquePrefix, true
	default:
		return NameMatchingUnknown, false
	}
}

func prepareNameNormalization(value NameNormalization) (NameNormalization, bool) {
	switch value {
	case NameNormalizationExact:
		return NameNormalizationExact, true
	case NameNormalizationASCIICaseFold:
		return NameNormalizationASCIICaseFold, true
	default:
		return NameNormalizationUnknown, false
	}
}

func prepareDashlessFlagMode(value DashlessFlagMode) (DashlessFlagMode, bool) {
	switch value {
	case DashlessFlagModeDisabled:
		return DashlessFlagModeDisabled, true
	case DashlessFlagModeInitialCluster:
		return DashlessFlagModeInitialCluster, true
	default:
		return DashlessFlagModeUnknown, false
	}
}

type grammarFlagDraft struct {
	placement          FlagPlacement
	occurrences        semanticCountRange
	values             semanticCountRange
	delimiter          string
	terminator         string
	hyphenValues       HyphenValueMode
	tokenLanguageName  string
	tokenLanguage      tokenLanguage
	keyedEntriesParser *keyedEntriesExecutable
	position           declarationPosition
}

type formDraft struct {
	enabled  bool
	position declarationPosition
}

type grammarDraft struct {
	dialects    map[CommandID]dialect
	entries     []commandEntryGrammar
	actions     []actionCommandGrammar
	actionFlags []semanticActionFlagGrammar
	flags       map[FlagID]grammarFlagDraft
	spellings   map[FlagID][]flagSpellingGrammar
	forms       map[ArgumentFormID]formDraft
	terms       map[ArgumentFormID][]argumentTermGrammar
}

func (c *declarationCandidate) grammarState() *grammarDraft {
	c.mustOpen()
	if c.grammar == nil {
		c.grammar = &grammarDraft{
			dialects:  make(map[CommandID]dialect),
			flags:     make(map[FlagID]grammarFlagDraft),
			spellings: make(map[FlagID][]flagSpellingGrammar),
			forms:     make(map[ArgumentFormID]formDraft),
			terms:     make(map[ArgumentFormID][]argumentTermGrammar),
		}
	}
	return c.grammar
}

// Dialect records the already-effective dialect for one command. Public
// declaration inheritance is resolved by cli acceptance before this call; the Draft
// stores only the effective semantic value.
func (c *declarationCandidate) Dialect(command acceptanceCommandRef, input dialectInput) {
	state := c.grammarState()
	if !command.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	state.dialects[command.id] = acceptDialect(input)
}

func (c *declarationCandidate) CommandEntryGrammar(entry commandEntryRef, kind CommandEntryKind, name string, enabled bool) {
	state := c.grammarState()
	if !entry.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.commandEntryRecord(entry)
	if !ok {
		c.reject(0)
		return
	}
	grammar := commandEntryGrammar{
		id:       entry.id,
		parent:   record.parent,
		target:   record.target,
		kind:     kind,
		name:     name,
		position: record.meta.position,
		enabled:  enabled,
	}
	if !grammar.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	state.entries = append(state.entries, grammar)
}

func (c *declarationCandidate) ActionCommandGrammar(entry actionEntryRef, action intrinsicAction, name string, enabled bool) {
	state := c.grammarState()
	if !entry.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(0)
		return
	}
	grammar := actionCommandGrammar{
		id:       entry.id,
		parent:   record.parent,
		action:   action,
		name:     name,
		position: record.meta.position,
		enabled:  enabled,
	}
	if !grammar.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	state.actions = append(state.actions, grammar)
}

func (c *declarationCandidate) ActionFlagGrammar(entry actionEntryRef, action intrinsicAction, kind FlagSpellingKind, text string, placement FlagPlacement, enabled bool) {
	state := c.grammarState()
	if !entry.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(0)
		return
	}
	grammar := semanticActionFlagGrammar{
		id:        entry.id,
		parent:    record.parent,
		action:    action,
		kind:      kind,
		text:      text,
		placement: placement,
		position:  record.meta.position,
		enabled:   enabled,
	}
	if !grammar.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	state.actionFlags = append(state.actionFlags, grammar)
}

func (c *declarationCandidate) ActionFlagGrammarDefaulted(entry actionEntryRef, action intrinsicAction, kind FlagSpellingKind, text string, resolvedPlacement FlagPlacement, enabled bool) {
	state := c.grammarState()
	if !entry.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(0)
		return
	}
	grammar := semanticActionFlagGrammar{
		id:               entry.id,
		parent:           record.parent,
		action:           action,
		kind:             kind,
		text:             text,
		placement:        resolvedPlacement,
		position:         record.meta.position,
		enabled:          enabled,
		defaultPlacement: true,
	}
	if !grammar.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	state.actionFlags = append(state.actionFlags, grammar)
}

func (c *declarationCandidate) FlagGrammar(flag acceptanceFlagRef, grammar flagGrammarSemantics) {
	state := c.grammarState()
	if !flag.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.flagRecord(flag)
	if !ok {
		c.reject(0)
		return
	}
	if _, exists := state.flags[flag.id]; exists {
		rejected := semanticRejection(record.meta.position)
		c.preflight = append(c.preflight, rejected)
		return
	}
	state.flags[flag.id] = grammarFlagDraft{
		placement:          grammar.placement,
		occurrences:        grammar.occurrences,
		values:             grammar.values,
		delimiter:          grammar.delimiter,
		terminator:         grammar.terminator,
		hyphenValues:       grammar.hyphenValues,
		tokenLanguageName:  grammar.tokenLanguageName,
		tokenLanguage:      grammar.tokenLanguage,
		keyedEntriesParser: grammar.keyedEntriesParser,
		position:           record.meta.position,
	}
}

func (c *declarationCandidate) FlagSpellingGrammar(spelling acceptanceFlagSpellingRef, grammar flagSpellingGrammar) {
	state := c.grammarState()
	if !spelling.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.flagSpellingRecord(spelling)
	if !ok {
		c.reject(0)
		return
	}
	grammar.id = spelling.id
	grammar.flag = record.flag
	grammar.position = record.meta.position
	grammar.forms = append([]flagValueForm(nil), grammar.forms...)
	if !grammar.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	state.spellings[record.flag] = append(state.spellings[record.flag], grammar)
}

func (c *declarationCandidate) FlagSpellingFixedValue(spelling acceptanceFlagSpellingRef, value any, sensitive bool) {
	c.flagSpellingValue(spelling, value, sensitive, flagSpellingDirectiveFixedValue)
}

func (c *declarationCandidate) FlagSpellingImplicitValue(spelling acceptanceFlagSpellingRef, value any, sensitive bool) {
	c.flagSpellingValue(spelling, value, sensitive, flagSpellingDirectiveImplicitValue)
}

func (c *declarationCandidate) flagSpellingValue(spelling acceptanceFlagSpellingRef, value any, sensitive bool, kind flagSpellingDirectiveKind) {
	state := c.grammarState()
	if !spelling.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.flagSpellingRecord(spelling)
	if !ok {
		c.reject(0)
		return
	}
	flag, flagOK := c.flagByID(record.flag)
	if !flagOK {
		c.reject(record.meta.position)
		return
	}
	definition, definitionOK := c.ExistingDestinationDefinition(flag.destination)
	if !definitionOK {
		c.reject(record.meta.position)
		return
	}
	snapshot := definition.snapshot
	items := state.spellings[record.flag]
	for index := range items {
		if items[index].id != spelling.id {
			continue
		}
		spellingGrammar := items[index]
		switch kind {
		case flagSpellingDirectiveFixedValue:
			if spellingGrammar.value != nil || spellingGrammar.mode != FlagValueModeNone {
				c.rejectStructural(record.meta.position)
				return
			}
			if snapshot == nil {
				panic("semantic: invalid fixed flag-spelling snapshot")
			}
			frozen, ok := snapshot(value)
			if !ok {
				panic("semantic: invalid fixed flag-spelling value")
			}
			spellingGrammar = spellingGrammar.withFixedValue(frozen, sensitive, snapshot)
		case flagSpellingDirectiveImplicitValue:
			if spellingGrammar.value != nil || spellingGrammar.mode != FlagValueModeOptional {
				c.rejectStructural(record.meta.position)
				return
			}
			if snapshot == nil {
				panic("semantic: invalid implicit flag-spelling snapshot")
			}
			frozen, ok := snapshot(value)
			if !ok {
				panic("semantic: invalid implicit flag-spelling value")
			}
			spellingGrammar = spellingGrammar.withImplicitValue(frozen, sensitive, snapshot)
		default:
			panic("semantic: invalid flag-spelling value directive")
		}
		items[index] = spellingGrammar
		state.spellings[record.flag] = items
		return
	}
	c.reject(record.meta.position)
}

func (c *declarationCandidate) ArgumentFormGrammar(form argumentFormRef) {
	state := c.grammarState()
	if !form.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.argumentFormRecord(form)
	if !ok {
		c.reject(0)
		return
	}
	if _, exists := state.forms[form.id]; exists {
		rejected := semanticRejection(record.meta.position)
		c.preflight = append(c.preflight, rejected)
		return
	}
	state.forms[form.id] = formDraft{
		enabled:  true,
		position: record.meta.position,
	}
}

func (c *declarationCandidate) ArgumentTermGrammar(term argumentTermRef, input argumentTermGrammarInput) {
	state := c.grammarState()
	if !term.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.argumentTermRecord(term)
	if !ok {
		c.reject(0)
		return
	}
	input.ID = term.id
	input.Position = record.meta.position
	destination, hasDestination := record.Destination()
	input.Destination = destination
	input.HasDestination = hasDestination
	if input.Kind == ArgumentTermLiteral && hasDestination {
		rejected := semanticRejection(record.meta.position)
		c.preflight = append(c.preflight, rejected)
		return
	}
	if input.Kind != ArgumentTermLiteral && !hasDestination {
		rejected := semanticRejection(record.meta.position)
		c.preflight = append(c.preflight, rejected)
		return
	}
	if !input.valid() {
		c.rejectStructural(record.meta.position)
		return
	}
	grammarTerm := acceptArgumentTermGrammar(input)
	state.terms[record.form] = append(state.terms[record.form], grammarTerm)
}

func (c *declarationCandidate) ArgumentTermWrapperHelp(term argumentTermRef, destination acceptanceDestinationRef, spellings []string) {
	state := c.grammarState()
	if !term.OwnedBy(c.owner) || !destination.OwnedBy(c.owner) {
		c.reject(0)
		return
	}
	_, record, ok := c.argumentTermRecord(term)
	if !ok {
		c.reject(0)
		return
	}
	if !validWrapperHelpSpellings(spellings) {
		c.rejectStructural(record.meta.position)
		return
	}
	terms := state.terms[record.form]
	for index := range terms {
		if terms[index].id != term.id {
			continue
		}
		payload, isDest := terms[index].payload.(destinationArgumentTerm)
		if !isDest || !payload.delegated {
			c.rejectStructural(record.meta.position)
			return
		}
		payload.wrapperHelpDestination = destination.id
		payload.wrapperHelpSpellings = slices.Clone(spellings)
		terms[index].payload = payload
		state.terms[record.form] = terms
		return
	}
	c.rejectStructural(record.meta.position)
}

func (c *declarationCandidate) buildGrammar() (grammarModel, bool, []rejection) {
	return c.buildGrammarNamespace(CommandID(0))
}

func (c *declarationCandidate) buildGrammarNamespace(deferredNamespace CommandID) (grammarModel, bool, []rejection) {
	model, available, rejections := c.buildGrammarStructure()
	if !available {
		return model, available, rejections
	}
	collisions := validateLifecycleLexicalCollisions(c.application.release, c.input, model, deferredNamespace)
	rejections = append(rejections, collisions...)
	decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, rejections)
	return model, true, decision.rejections
}

// buildGrammarStructure constructs the candidate-local relationships before
// lexical acceptance. Provider settlement needs these relationships to narrow
// alias and shortcut lifetimes by their canonical targets.
func (c *declarationCandidate) buildGrammarStructure() (grammarModel, bool, []rejection) {
	if c.grammar == nil {
		return grammarModel{}, false, nil
	}
	state := c.grammar
	root, ok := c.rootCommand()
	if !ok {
		failure := rejection{
			Kind: rejectionStructuralInvalidity,
		}
		return grammarModel{}, true, []rejection{failure}
	}
	input := grammarInput{
		Root:            root,
		Dialects:        state.dialects,
		ProfileDialects: make(map[GrammarProfileID]dialect, len(c.input.GrammarProfiles)),
		ProfileCommands: make(map[GrammarProfileID]CommandID, len(c.input.GrammarProfiles)),
		ProfileOrder:    make([]GrammarProfileID, 0, len(c.input.GrammarProfiles)),
		ActionCommands:  state.actions,
		ActionFlags:     state.actionFlags,
	}
	entryProfiles := make(map[CommandEntryID]GrammarProfileID, len(c.input.CommandEntries))
	for _, record := range c.input.CommandEntries {
		entryProfiles[record.meta.id] = record.meta.profile
	}
	for _, entry := range state.entries {
		if profile := entryProfiles[entry.id]; profile.present() {
			entry.profile = profile
		}
		input.CommandEntries = append(input.CommandEntries, entry)
	}
	for _, profile := range c.input.GrammarProfiles {
		dialect, ok := profile.Dialect()
		if !ok {
			rejected := semanticRejection(profile.meta.position)
			return grammarModel{}, true, []rejection{rejected}
		}
		input.ProfileDialects[profile.meta.id] = dialect
		input.ProfileCommands[profile.meta.id] = profile.command
		input.ProfileOrder = append(input.ProfileOrder, profile.meta.id)
	}
	for _, record := range c.input.Flags {
		draft, ok := state.flags[record.meta.id]
		if !ok {
			rejected := semanticRejection(record.meta.position)
			return grammarModel{}, true, []rejection{rejected}
		}
		spellings := append([]flagSpellingGrammar(nil), state.spellings[record.meta.id]...)
		hyphenValues := draft.hyphenValues.normalized()
		flag := flagGrammar{
			id:                  record.meta.id,
			command:             record.command,
			destination:         record.destination,
			placement:           draft.placement,
			occurrences:         draft.occurrences,
			valuesPerOccurrence: draft.values,
			delimiter:           draft.delimiter,
			terminator:          draft.terminator,
			hyphenValues:        hyphenValues,
			tokenLanguageName:   draft.tokenLanguageName,
			tokenLanguage:       draft.tokenLanguage,
			keyedEntriesParser:  draft.keyedEntriesParser,
			spellings:           spellings,
			position:            draft.position,
		}
		if !flag.valid() {
			rejected := semanticRejection(record.meta.position)
			return grammarModel{}, true, []rejection{rejected}
		}
		if profile := record.meta.profile; profile.present() {
			flag.profile = profile
		}
		input.Flags = append(input.Flags, flag)
	}
	for _, record := range c.input.ArgumentForms {
		draft, ok := state.forms[record.meta.id]
		if !ok {
			rejected := semanticRejection(record.meta.position)
			return grammarModel{}, true, []rejection{rejected}
		}
		terms := append([]argumentTermGrammar(nil), state.terms[record.meta.id]...)
		form := argumentFormGrammar{
			id:       record.meta.id,
			command:  record.command,
			terms:    terms,
			position: draft.position,
			enabled:  draft.enabled,
		}
		if !form.id.present() {
			panic("semantic: invalid argument form grammar")
		}
		if !form.command.present() {
			panic("semantic: invalid argument form grammar")
		}
		if profile := record.meta.profile; profile.present() {
			form.profile = profile
		}
		input.ArgumentForms = append(input.ArgumentForms, form)
	}
	model := acceptGrammarModel(input)
	rejections := validateGrammarStructure(model)
	delegatedRejections := validateDelegatedCommands(model, c.input)
	rejections = append(rejections, delegatedRejections...)
	decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, rejections)
	return model, true, decision.rejections
}

func validateDelegatedCommands(model grammarModel, input declarationRecordInput) []rejection {
	var rejections []rejection
	commandsByID := make(map[CommandID]commandRecord, len(input.Commands))
	for _, record := range input.Commands {
		commandsByID[record.meta.id] = record
	}
	hasDefault := make(map[CommandID]bool, len(input.Defaults))
	for _, record := range input.Defaults {
		hasDefault[record.parent] = true
	}
	hasProvider := make(map[CommandID]bool, len(input.Providers))
	for _, record := range input.Providers {
		hasProvider[record.parent] = true
	}
	for command, forms := range model.formsByCommand {
		for _, profile := range grammarBranches(model, command) {
			var branchForms []argumentFormGrammar
			var delegatedTerm argumentTermGrammar
			var hasDelegated bool
			for _, form := range forms {
				if !grammarBranchContains(profile, form.profile) {
					continue
				}
				branchForms = append(branchForms, form)
				for _, term := range form.Terms() {
					if term.Delegated() {
						delegatedTerm = term
						hasDelegated = true
					}
				}
			}
			if !hasDelegated {
				continue
			}
			reject := func() {
				rejections = append(rejections, rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: uint64(delegatedTerm.position),
				})
			}
			if len(branchForms) != 1 || len(branchForms[0].Terms()) != 1 {
				reject()
				continue
			}
			for _, flag := range model.flagsByCommand[command] {
				if grammarBranchContains(profile, flag.profile) {
					reject()
					break
				}
			}
			if record, ok := commandsByID[command]; ok && record.requireSubcommand {
				reject()
			}
			if hasDefault[command] {
				reject()
			}
			if !delegatedTerm.PreferSubcommands() {
				if hasProvider[command] {
					reject()
				}
				for _, entry := range model.entriesByParent[command] {
					if grammarBranchContains(profile, entry.profile) {
						reject()
						break
					}
				}
				continue
			}
			for _, entry := range model.entriesByParent[command] {
				if grammarBranchContains(profile, entry.profile) && entry.kind != CommandEntryCanonical {
					reject()
					break
				}
			}
		}
	}
	return rejections
}

func (c *declarationCandidate) rootCommand() (CommandID, bool) {
	var root CommandID
	for _, record := range c.input.Commands {
		if _, parent := record.Parent(); parent {
			continue
		}
		if root.present() {
			return CommandID(0), false
		}
		root = record.meta.id
	}
	return root, root.present()
}

func (c *declarationCandidate) flagByID(id FlagID) (flagRecord, bool) {
	for _, record := range c.input.Flags {
		if record.meta.id == id {
			return record, true
		}
	}
	return flagRecord{}, false
}

func grammarDraftFromModel(draft *declarationCandidate, model grammarModel) *grammarDraft {
	entries := append([]commandEntryGrammar(nil), model.commandEntries...)
	actions := append([]actionCommandGrammar(nil), model.actionCommands...)
	actionFlags := append([]semanticActionFlagGrammar(nil), model.actionFlags...)
	state := &grammarDraft{
		dialects:    make(map[CommandID]dialect),
		entries:     entries,
		actions:     actions,
		actionFlags: actionFlags,
		flags:       make(map[FlagID]grammarFlagDraft),
		spellings:   make(map[FlagID][]flagSpellingGrammar),
		forms:       make(map[ArgumentFormID]formDraft),
		terms:       make(map[ArgumentFormID][]argumentTermGrammar),
	}
	for _, record := range draft.input.Commands {
		if dialect, ok := model.Dialect(record.meta.id); ok {
			state.dialects[record.meta.id] = dialect
		}
	}
	for _, flag := range model.flags {
		tokenLanguage, _ := flag.TokenLanguage()
		keyedEntriesParser, _ := flag.KeyedEntriesParser()
		state.flags[flag.id] = grammarFlagDraft{
			placement:          flag.placement,
			occurrences:        flag.occurrences,
			values:             flag.valuesPerOccurrence,
			hyphenValues:       flag.hyphenValues,
			tokenLanguageName:  flag.tokenLanguageName,
			tokenLanguage:      tokenLanguage,
			keyedEntriesParser: keyedEntriesParser,
			position:           flag.position,
		}
		if delimiter, ok := flag.Delimiter(); ok {
			flagGrammar := state.flags[flag.id]
			flagGrammar.delimiter = delimiter
			state.flags[flag.id] = flagGrammar
		}
		if terminator, ok := flag.Terminator(); ok {
			flagGrammar := state.flags[flag.id]
			flagGrammar.terminator = terminator
			state.flags[flag.id] = flagGrammar
		}
		state.spellings[flag.id] = flag.Spellings()
	}
	for _, form := range model.argumentForms {
		state.forms[form.id] = formDraft{
			enabled:  form.enabled,
			position: form.position,
		}
		state.terms[form.id] = form.Terms()
	}
	return state
}

func grammarProfileCanSee(owner, target GrammarProfileID) bool {
	return !target.present() || owner == target
}

func (c *declarationCandidate) validateGrammarProfiles(commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord, flags map[FlagID]flagRecord, forms map[ArgumentFormID]argumentFormRecord) []rejection {
	profiles := make(map[GrammarProfileID]grammarProfileRecord, len(c.input.GrammarProfiles))
	profilesByCommand := make(map[CommandID][]grammarProfileRecord)
	var rejections []rejection
	for _, record := range c.input.GrammarProfiles {
		if _, ok := commands[record.command]; !ok {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		selector, selectorOK := record.Selector()
		_, dialectOK := record.Dialect()
		if !selectorOK || !dialectOK {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		selectorRecord, ok := destinations[selector]
		if !ok || selectorRecord.command != record.command || selectorRecord.meta.profile.present() {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		profiles[record.meta.id] = record
		profilesByCommand[record.command] = append(profilesByCommand[record.command], record)
	}

	validProfileOwner := func(profile GrammarProfileID, command CommandID, position declarationPosition) bool {
		if !profile.present() {
			return true
		}
		record, ok := profiles[profile]
		if !ok || record.command != command {
			rejected := semanticRejection(position)
			rejections = append(rejections, rejected)
			return false
		}
		return true
	}

	activationProfiles := c.commandActivationProfiles(commands)
	referenceVisible := func(ownerCommand CommandID, ownerProfile GrammarProfileID, target destinationRecord) bool {
		if !target.meta.profile.present() || ownerProfile == target.meta.profile {
			return true
		}
		return slices.Contains(activationProfiles[ownerCommand], target.meta.profile)
	}

	// Every profile-bearing declaration belongs to one branch of its owning command.
	for _, record := range c.input.Destinations {
		validProfileOwner(record.meta.profile, record.command, record.meta.position)
	}
	for _, record := range c.input.Flags {
		if validProfileOwner(record.meta.profile, record.command, record.meta.position) {
			if destination, ok := destinations[record.destination]; ok &&
				!referenceVisible(record.command, record.meta.profile, destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	for _, record := range c.input.ArgumentForms {
		validProfileOwner(record.meta.profile, record.command, record.meta.position)
		for _, selection := range record.selections {
			destination, ok := destinations[selection.destination]
			if !ok || !referenceVisible(record.command, record.meta.profile, destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	for _, term := range c.input.ArgumentTerms {
		form, ok := forms[term.form]
		if !ok {
			continue
		}
		if ValueID, present := term.Destination(); present {
			destination, ok := destinations[ValueID]
			if !ok || !referenceVisible(form.command, form.meta.profile, destination) {
				rejected := semanticRejection(term.meta.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	for _, record := range c.input.CommandEntries {
		validProfileOwner(record.meta.profile, record.parent, record.meta.position)
	}
	for _, record := range c.input.Defaults {
		if validProfileOwner(record.meta.profile, record.parent, record.meta.position) && c.grammar != nil {
			if !c.profileDefaultTargetVisible(record) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		if condition, ok := record.Condition(); ok {
			for _, dependency := range condition.Dependencies() {
				destination, exists := destinations[dependency]
				if !exists || !referenceVisible(record.parent, record.meta.profile, destination) {
					rejected := semanticRejection(record.meta.position)
					rejections = append(rejections, rejected)
				}
			}
		}
	}
	for _, record := range c.input.EnvironmentInputs {
		if validProfileOwner(record.meta.profile, record.command, record.meta.position) {
			destination, ok := destinations[record.destination]
			if !ok || !referenceVisible(record.command, record.meta.profile, destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	for _, record := range c.input.Providers {
		validProfileOwner(record.meta.profile, record.parent, record.meta.position)
	}
	for _, record := range c.input.Rules {
		validProfileOwner(record.meta.profile, record.command, record.meta.position)
	}
	for _, record := range c.input.Advisories {
		validProfileOwner(record.meta.profile, record.command, record.meta.position)
	}
	for _, record := range c.input.SignalPolicies {
		validProfileOwner(record.meta.profile, record.command, record.meta.position)
	}
	for _, record := range c.input.ConditionPolicies {
		ownerCommand, targetProfile, ok := conditionTargetProfile(record.target, commands, flags, forms, c.input.ArgumentTerms)
		if !ok || !validProfileOwner(record.profile, ownerCommand, record.position) ||
			!grammarProfileCanSee(record.profile, targetProfile) {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
			continue
		}
		if record.target.Kind() == conditionTargetCommand && record.profile.present() {
			// The owning command's availability/visibility is established before profile selection.
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
		}
		for _, dependency := range record.condition.Dependencies() {
			destination, exists := destinations[dependency]
			if !exists || !referenceVisible(ownerCommand, record.profile, destination) {
				rejected := semanticRejection(record.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	for _, destination := range c.input.Destinations {
		for _, producer := range destination.producers {
			ownerProfile := producer.profile
			if !ownerProfile.present() {
				ownerProfile = destination.meta.profile
			}
			if !validProfileOwner(ownerProfile, destination.command, destination.meta.position) {
				continue
			}
			for _, dependency := range producer.requirements() {
				target, ok := destinations[dependency.destination]
				if !ok || !referenceVisible(destination.command, ownerProfile, target) {
					rejected := semanticRejection(destination.meta.position)
					rejections = append(rejections, rejected)
				}
			}
		}
	}

	for command, commandProfiles := range profilesByCommand {
		var selector ValueID
		var defaultCount int
		explicitProfiles := make([]grammarProfileRecord, 0, len(commandProfiles))
		for _, profile := range commandProfiles {
			candidate, _ := profile.Selector()
			if !selector.present() {
				selector = candidate
			} else if selector != candidate {
				rejected := semanticRejection(profile.meta.position)
				rejections = append(rejections, rejected)
			}
			if profile.defaultCase {
				defaultCount++
				if defaultCount > 1 {
					rejected := semanticRejection(profile.meta.position)
					rejections = append(rejections, rejected)
				}
				continue
			}
			value, ok := profile.Value()
			if !ok {
				rejected := semanticRejection(profile.meta.position)
				rejections = append(rejections, rejected)
				continue
			}
			for _, prior := range explicitProfiles {
				priorValue, priorOK := prior.Value()
				if priorOK && profile.ValuesEqual(priorValue, value) {
					rejected := semanticRejection(profile.meta.position)
					rejections = append(rejections, rejected)
					break
				}
			}
			explicitProfiles = append(explicitProfiles, profile)
		}
		if selector.present() {
			selectorRejections := c.validateProfileSelector(command, selector, commandProfiles, defaultCount != 0, destinations)
			rejections = append(rejections, selectorRejections...)
		}
	}
	return rejections
}

func (c *declarationCandidate) commandActivationProfiles(commands map[CommandID]commandRecord) map[CommandID][]GrammarProfileID {
	if c.grammar == nil {
		return nil
	}
	return commandActivationProfiles(commands, c.grammar.entries, c.input.CommandEntries)
}

func commandActivationProfiles(commands map[CommandID]commandRecord, entries []commandEntryGrammar, records []commandEntryRecord) map[CommandID][]GrammarProfileID {
	result := make(map[CommandID][]GrammarProfileID, len(commands))
	entryProfiles := make(map[CommandEntryID]GrammarProfileID, len(records))
	for _, record := range records {
		entryProfiles[record.meta.id] = record.meta.profile
	}
	direct := make(map[CommandID]GrammarProfileID)
	for _, entry := range entries {
		if entry.kind == CommandEntryCanonical {
			direct[entry.target] = entryProfiles[entry.id]
		}
	}
	var resolve func(CommandID) []GrammarProfileID
	resolving := make(map[CommandID]struct{})
	resolved := make(map[CommandID]struct{})
	resolve = func(command CommandID) []GrammarProfileID {
		if _, ok := resolved[command]; ok {
			return result[command]
		}
		if _, ok := resolving[command]; ok {
			return nil
		}
		resolving[command] = struct{}{}
		record, ok := commands[command]
		if ok {
			if parent, hasParent := record.Parent(); hasParent {
				resolvedParent := resolve(parent)
				result[command] = append(result[command], resolvedParent...)
			}
		}
		if profile := direct[command]; profile.present() {
			result[command] = append(result[command], profile)
		}
		delete(resolving, command)
		resolved[command] = struct{}{}
		return result[command]
	}
	for command := range commands {
		resolve(command)
	}
	return result
}

func (c *declarationCandidate) profileDefaultTargetVisible(record defaultRecord) bool {
	if c.grammar == nil {
		return false
	}
	entryProfiles := make(map[CommandEntryID]GrammarProfileID, len(c.input.CommandEntries))
	for _, entry := range c.input.CommandEntries {
		entryProfiles[entry.meta.id] = entry.meta.profile
	}
	for _, entry := range c.grammar.entries {
		if entry.kind != CommandEntryCanonical || entry.parent != record.parent ||
			entry.target != record.target {
			continue
		}
		return grammarProfileCanSee(record.meta.profile, entryProfiles[entry.id])
	}
	return false
}

func (c *declarationCandidate) validateLocaleSelector(destinations map[ValueID]destinationRecord, flags map[FlagID]flagRecord, boundary acceptanceBoundary) []rejection {
	var root CommandID
	for _, command := range c.input.Commands {
		if _, hasParent := command.Parent(); !hasParent {
			root = command.meta.id
			break
		}
	}

	selectorFlags := make([]flagRecord, 0, 1)
	for _, flag := range c.input.Flags {
		if flag.localeSelector {
			selectorFlags = append(selectorFlags, flag)
		}
	}
	if len(selectorFlags) == 0 {
		return nil
	}

	var rejections []rejection
	for index, flag := range selectorFlags {
		if index > 0 {
			rejected := semanticRejection(flag.meta.position)
			rejections = append(rejections, rejected)
		}
		if !root.present() || flag.command != root {
			rejected := semanticRejection(flag.meta.position)
			rejections = append(rejections, rejected)
		}
		destination, ok := destinations[flag.destination]
		if !ok {
			continue
		}
		if destination.command != root {
			rejected := semanticRejection(destination.meta.position)
			rejections = append(rejections, rejected)
		}
		selectorRejections := c.validateEarlySelector(root, destination)
		rejections = append(rejections, selectorRejections...)

		if destination.sensitive {
			rejected := semanticRejection(destination.meta.position)
			rejections = append(rejections, rejected)
		}
		for _, producer := range destination.producers {
			if producer.source.sensitive {
				rejected := semanticRejection(destination.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		for _, input := range c.input.EnvironmentInputs {
			if input.destination == destination.meta.id && input.sensitive {
				rejected := semanticRejection(input.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		if c.grammar != nil {
			for _, spelling := range c.grammar.spellings[flag.meta.id] {
				if spelling.sensitive {
					rejected := semanticRejection(spelling.position)
					rejections = append(rejections, rejected)
				}
			}
		}
		for _, policy := range c.input.ConditionPolicies {
			target := policy.target
			if target.Kind() == conditionTargetFlag && target.Flag() == flag.meta.id {
				rejected := semanticRejection(policy.position)
				rejections = append(rejections, rejected)
			}
		}
	}

	if boundary == acceptanceBoundaryProviderBatch {
		for index := c.base.flags; index < len(c.input.Flags); index++ {
			flag := c.input.Flags[index]
			if flag.localeSelector {
				rejected := semanticRejection(flag.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		for index := c.base.replacements; index < len(c.input.Replacements); index++ {
			relation := c.input.Replacements[index]
			source := relation.source
			if source.Kind() != declarationReplacementKindFlag {
				continue
			}
			flag, ok := flags[source.Flag()]
			if ok && flag.localeSelector {
				rejected := semanticRejection(relation.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	return rejections
}

func (g grammarFlagDraft) supportsEarlySelection() bool {
	maximum, bounded := g.occurrences.Maximum()
	if !bounded || maximum > 1 {
		return false
	}
	if g.values.minimum != 1 {
		return false
	}
	valueMaximum, bounded := g.values.Maximum()
	if !bounded || valueMaximum != 1 {
		return false
	}
	if g.delimiter != "" {
		return false
	}
	return g.terminator == ""
}

func (c *declarationCandidate) validateEarlySelectorFlag(command CommandID, flag flagRecord) []rejection {
	if flag.meta.profile.present() {
		rejected := semanticRejection(flag.meta.position)
		return []rejection{rejected}
	}
	if c.grammar == nil {
		rejected := semanticRejection(flag.meta.position)
		return []rejection{rejected}
	}
	dialect, ok := c.grammar.dialects[command]
	if !ok {
		rejected := semanticRejection(flag.meta.position)
		return []rejection{rejected}
	}
	flagGrammar, ok := c.grammar.flags[flag.meta.id]
	if !ok {
		rejected := semanticRejection(flag.meta.position)
		return []rejection{rejected}
	}
	if dialect.flagMatching != NameMatchingExact {
		rejected := semanticRejection(flag.meta.position)
		return []rejection{rejected}
	}
	var rejections []rejection
	if !flagGrammar.supportsEarlySelection() {
		rejected := semanticRejection(flag.meta.position)
		rejections = append(rejections, rejected)
	}
	for _, spelling := range c.grammar.spellings[flag.meta.id] {
		if spelling.mode != FlagValueModeRequired {
			rejected := semanticRejection(spelling.position)
			rejections = append(rejections, rejected)
			continue
		}
		for _, form := range spelling.forms {
			if form != flagValueFormSeparate && form != flagValueFormAssigned {
				rejected := semanticRejection(spelling.position)
				rejections = append(rejections, rejected)
			}
		}
		if spelling.kind == FlagSpellingShort {
			if dialect.shortClustering != ShortFlagClusteringDisabled || dialect.dashlessFlags != DashlessFlagModeDisabled {
				rejected := semanticRejection(spelling.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	return rejections
}

func (c *declarationCandidate) validateEarlySelector(command CommandID, selectorRecord destinationRecord) []rejection {
	selector := selectorRecord.meta.id
	position := selectorRecord.meta.position
	var rejections []rejection
	if selectorRecord.meta.profile.present() {
		rejected := semanticRejection(position)
		rejections = append(rejections, rejected)
	}

	var staticDefaults int
	for _, producer := range selectorRecord.producers {
		if producer.profile.present() || producer.kind != declaredProducerKindDefault {
			rejected := semanticRejection(position)
			rejections = append(rejections, rejected)
			continue
		}
		staticDefaults++
	}
	if staticDefaults > 1 {
		rejected := semanticRejection(position)
		rejections = append(rejections, rejected)
	}

	var selectorFlag flagRecord
	var flagCount int
	for _, flag := range c.input.Flags {
		if flag.destination == selector {
			if flagCount == 0 {
				selectorFlag = flag
			}
			flagCount++
		}
	}
	switch flagCount {
	case 0:
	case 1:
		flagRejections := c.validateEarlySelectorFlag(command, selectorFlag)
		rejections = append(rejections, flagRejections...)
	default:
		rejected := semanticRejection(position)
		rejections = append(rejections, rejected)
	}

	for _, term := range c.input.ArgumentTerms {
		destination, present := term.Destination()
		if present && destination == selector {
			rejected := semanticRejection(term.meta.position)
			rejections = append(rejections, rejected)
		}
	}
	for _, input := range c.input.EnvironmentInputs {
		if input.destination != selector {
			continue
		}
		if input.meta.profile.present() || input.contribution != environmentContributionScalar || input.prefix || input.delimiter != "" {
			rejected := semanticRejection(input.meta.position)
			rejections = append(rejections, rejected)
		}
	}
	return rejections
}

func (c *declarationCandidate) validateProfileSelector(command CommandID, selector ValueID, profiles []grammarProfileRecord, hasDefault bool, destinations map[ValueID]destinationRecord) []rejection {
	selectorRecord, ok := destinations[selector]
	if !ok {
		failure := rejection{
			Kind: rejectionStructuralInvalidity,
		}
		return []rejection{failure}
	}
	position := selectorRecord.meta.position
	var rejections []rejection
	definition, ok := selectorRecord.Definition()
	language, languageOK := definition.Language()
	var valid bool
	switch {
	case !ok:
	case definition.Kind() != destinationKindScalar:
	case !languageOK:
	case language.kind != valueLanguageKindDomain:
	default:
		valid = true
	}
	if !valid {
		rejected := semanticRejection(position)
		rejections = append(rejections, rejected)
	}

	var selectorDomain *valueDomainRecord
	for index := range c.input.ValueDomains {
		domain := &c.input.ValueDomains[index]
		for _, use := range domain.uses {
			if use.destination == selector && use.kind == ValueDomainUseDestination {
				if selectorDomain != nil {
					rejected := semanticRejection(position)
					rejections = append(rejections, rejected)
				} else {
					selectorDomain = domain
				}
			}
		}
	}
	if selectorDomain == nil {
		rejected := semanticRejection(position)
		rejections = append(rejections, rejected)
		return rejections
	}

	entryByID := make(map[ValueDomainEntryID]domainEntryRecord, len(c.input.DomainEntries))
	for _, entry := range c.input.DomainEntries {
		entryByID[entry.meta.id] = entry
	}
	explicitCases := make([]grammarProfileRecord, 0, len(profiles))
	for _, profile := range profiles {
		if profile.defaultCase {
			continue
		}
		if _, ok := profile.Value(); !ok {
			continue
		}
		explicitCases = append(explicitCases, profile)
	}
	var canonicalValues []any
	var effectiveValues []any
	for _, id := range selectorDomain.entries() {
		entry, ok := entryByID[id]
		if !ok {
			continue
		}
		if entry.Kind() != domainEntryKindCanonical {
			continue
		}
		value, ok := entry.Value()
		if !ok {
			continue
		}
		canonicalValues = append(canonicalValues, value)
		state, err := evaluateLifecycle(c.application.release, entry.lifecycle, "")
		if err != nil {
			rejected := semanticRejection(entry.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		if state == LifecycleStateCurrent || state == LifecycleStateDeprecated {
			effectiveValues = append(effectiveValues, value)
		}
	}
	for _, explicit := range explicitCases {
		var found bool
		for _, canonical := range canonicalValues {
			if explicit.ValuesEqual(canonical, explicit.value) {
				found = true
				break
			}
		}
		if !found {
			rejected := semanticRejection(explicit.meta.position)
			rejections = append(rejections, rejected)
		}
	}
	if !hasDefault {
		for _, value := range effectiveValues {
			var covered bool
			for _, explicit := range explicitCases {
				if explicit.ValuesEqual(explicit.value, value) {
					covered = true
					break
				}
			}
			if !covered {
				rejected := semanticRejection(position)
				rejections = append(rejections, rejected)
				break
			}
		}
	}

	earlyRejections := c.validateEarlySelector(command, selectorRecord)
	rejections = append(rejections, earlyRejections...)

	return rejections
}

// validateGrammarStructure validates static grammar shape. Lexical collision
// ownership is lifecycle-aware and lives in ValidateLifecycleLexicalCollisions.
func validateGrammarStructure(model grammarModel) []rejection {
	if !model.Valid() {
		failure := rejection{
			Kind: rejectionStructuralInvalidity,
		}
		return []rejection{failure}
	}
	commandRejections := validateCommandNamespaceStructure(model)
	flagRejections := validateFlagNamespaceStructure(model)
	argumentRejections := validateArgumentForms(model)
	rejections := make([]rejection, 0, len(commandRejections)+len(flagRejections)+len(argumentRejections))
	rejections = append(rejections, commandRejections...)
	rejections = append(rejections, flagRejections...)
	rejections = append(rejections, argumentRejections...)
	return normalizeRejections(rejections)
}

func validateCommandNamespaceStructure(model grammarModel) []rejection {
	var rejections []rejection
	commands := map[CommandID]struct{}{model.Root(): {}}
	for _, entry := range model.commandEntries {
		commands[entry.parent] = struct{}{}
		commands[entry.target] = struct{}{}
	}
	for _, action := range model.actionCommands {
		commands[action.parent] = struct{}{}
	}
	for command := range commands {
		for _, profile := range grammarBranches(model, command) {
			dialect, ok := grammarBranchDialect(model, command, profile)
			if !ok {
				rejections = append(rejections, rejection{
					Kind: rejectionStructuralInvalidity,
				})
				continue
			}
			mode := dialect.commandNormalization
			if !mode.valid() {
				rejections = append(rejections, rejection{
					Kind: rejectionInvalidNormalization,
				})
				continue
			}
			for _, entry := range model.entriesByParent[command] {
				if !grammarBranchContains(profile, entry.profile) {
					continue
				}
				name, valid := normalizeName(mode, entry.name)
				if !valid || name == "" {
					rejections = append(rejections, rejection{
						Kind:  rejectionInvalidNormalization,
						Order: uint64(entry.position),
					})
				}
			}
			for _, action := range model.actionsByParent[command] {
				name, valid := normalizeName(mode, action.name)
				if !valid || name == "" {
					rejections = append(rejections, rejection{
						Kind:  rejectionInvalidNormalization,
						Order: uint64(action.position),
					})
				}
			}
		}
	}
	return rejections
}

func validateFlagNamespaceStructure(model grammarModel) []rejection {
	var rejections []rejection
	commands := make(map[CommandID]struct{})
	for _, flag := range model.flags {
		commands[flag.command] = struct{}{}
	}
	for _, action := range model.actionFlags {
		commands[action.parent] = struct{}{}
	}
	for command := range commands {
		for _, profile := range grammarBranches(model, command) {
			dialect, ok := grammarBranchDialect(model, command, profile)
			if !ok {
				rejections = append(rejections, rejection{
					Kind: rejectionStructuralInvalidity,
				})
				continue
			}
			mode := dialect.flagNormalization
			if !mode.valid() {
				rejections = append(rejections, rejection{
					Kind: rejectionInvalidNormalization,
				})
				continue
			}
			for _, flag := range model.flagsByCommand[command] {
				if !grammarBranchContains(profile, flag.profile) {
					continue
				}
				if terminator, present := flag.Terminator(); present {
					invalidTerminator := terminator == "" || strings.ContainsRune(terminator, '\x00')
					if !invalidTerminator {
						invalidTerminator = dialect.isEndOfOptions(terminator)
					}
					if invalidTerminator {
						rejections = append(rejections, rejection{
							Kind:  rejectionStructuralInvalidity,
							Order: uint64(flag.position),
						})
					}
					for _, spelling := range flag.spellings {
						if spelling.text == terminator {
							rejected := rejection{
								Kind:    rejectionStructuralInvalidity,
								Order:   uint64(flag.position),
								Related: uint64(spelling.position),
							}
							rejections = append(rejections, rejected)
						}
					}
				}
				for _, spelling := range flag.spellings {
					name, valid := normalizeName(mode, spelling.text)
					if !valid || name == "" {
						rejections = append(rejections, rejection{
							Kind:  rejectionInvalidNormalization,
							Order: uint64(spelling.position),
						})
					}
				}
			}
			for _, action := range model.actionFlagsByCommand[command] {
				name, valid := normalizeName(mode, action.text)
				if !valid || name == "" {
					rejections = append(rejections, rejection{
						Kind:  rejectionInvalidNormalization,
						Order: uint64(action.position),
					})
				}
			}
		}
	}
	return rejections
}

func validateArgumentForms(model grammarModel) []rejection {
	var rejections []rejection
	seenRejections := make(map[rejection]struct{})
	appendRejection := func(rejection rejection) {
		if _, duplicate := seenRejections[rejection]; duplicate {
			return
		}
		seenRejections[rejection] = struct{}{}
		rejections = append(rejections, rejection)
	}
	commands := make(map[CommandID]struct{})
	for _, form := range model.argumentForms {
		commands[form.command] = struct{}{}
	}
	for command := range commands {
		for _, profile := range grammarBranches(model, command) {
			dialect, dialectOK := grammarBranchDialect(model, command, profile)
			if !dialectOK {
				structuralRejection := rejection{
					Kind: rejectionStructuralInvalidity,
				}
				appendRejection(structuralRejection)
			}
			for _, form := range model.formsByCommand[command] {
				if !grammarBranchContains(profile, form.profile) {
					continue
				}
				seenTerms := make(map[ArgumentTermID]struct{})
				terms := form.Terms()
				var endOfOptionsSeen bool
				for index, term := range terms {
					if _, exists := seenTerms[term.id]; exists {
						structuralRejection := rejection{
							Kind:  rejectionStructuralInvalidity,
							Order: uint64(term.position),
						}
						appendRejection(structuralRejection)
					}
					seenTerms[term.id] = struct{}{}
					if term.allocation != argumentAllocationUnspecified {
						maximum, bounded := term.count.Maximum()
						if bounded && maximum == term.count.minimum {
							structuralRejection := rejection{
								Kind:  rejectionStructuralInvalidity,
								Order: uint64(term.position),
							}
							appendRejection(structuralRejection)
						}
					}
					if term.EndOfOptions() {
						conflictingEndOfOptions := endOfOptionsSeen || term.Kind() != ArgumentTermLiteral
						if !conflictingEndOfOptions && dialectOK {
							literal := term.Literal()
							conflictingEndOfOptions = dialect.isEndOfOptions(literal)
						}
						if conflictingEndOfOptions {
							structuralRejection := rejection{
								Kind:  rejectionStructuralInvalidity,
								Order: uint64(term.position),
							}
							appendRejection(structuralRejection)
						}
						endOfOptionsSeen = true
					}
					switch term.Kind() {
					case ArgumentTermRemainder, ArgumentTermPassThrough:
						if index != len(terms)-1 {
							structuralRejection := rejection{
								Kind:  rejectionStructuralInvalidity,
								Order: uint64(term.position),
							}
							appendRejection(structuralRejection)
						}
					case ArgumentTermValue, ArgumentTermLiteral, ArgumentTermTokens:
					default:
						structuralRejection := rejection{
							Kind:  rejectionStructuralInvalidity,
							Order: uint64(term.position),
						}
						appendRejection(structuralRejection)
					}
				}
			}
		}
	}
	return rejections
}

func grammarBranches(model grammarModel, command CommandID) []GrammarProfileID {
	profiles := model.Profiles(command)
	if len(profiles) == 0 {
		return []GrammarProfileID{0}
	}
	return profiles
}

func grammarBranchDialect(model grammarModel, command CommandID, profile GrammarProfileID) (dialect, bool) {
	if profile.present() {
		return model.ProfileDialect(profile)
	}
	return model.Dialect(command)
}

func grammarBranchContains(branch, declaration GrammarProfileID) bool {
	return !declaration.present() || declaration == branch
}

// normalizeName applies the locale-independent recognition normalization used
// before lexical collision checks.
func normalizeName(mode NameNormalization, value string) (string, bool) {
	switch mode {
	case NameNormalizationExact:
		return value, true
	case NameNormalizationASCIICaseFold:
		var firstUpper int
		// Byte subtraction is uint8: only ASCII A-Z falls inside this range.
		for firstUpper < len(value) && value[firstUpper]-'A' > 'Z'-'A' {
			firstUpper++
		}
		if firstUpper == len(value) {
			return value, true
		}
		bytes := []byte(value)
		for i := firstUpper; i < len(bytes); i++ {
			if bytes[i]-'A' <= 'Z'-'A' {
				bytes[i] += 'a' - 'A'
			}
		}
		return string(bytes), true
	default:
		return "", false
	}
}

// lifecycleInterval is one normalized half-open active lexical interval. Rank
// values are supplied by the owning release-scheme adapter; zero HasStart or
// HasEnd means unbounded in that direction.
type lifecycleInterval struct {
	Start    int64
	End      int64
	HasStart bool
	HasEnd   bool
}

func (i lifecycleInterval) Valid() bool {
	return !i.HasStart || !i.HasEnd || i.Start < i.End
}

func lifecycleIntervalsOverlap(left, right lifecycleInterval) bool {
	if !left.Valid() || !right.Valid() {
		return false
	}
	if left.HasEnd && right.HasStart && left.End <= right.Start {
		return false
	}
	if right.HasEnd && left.HasStart && right.End <= left.Start {
		return false
	}
	return true
}
