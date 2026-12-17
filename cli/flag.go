package cli

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type flagAcceptanceInput struct {
	destinationIndex int
	producer         flagProducerKind
	completion       authoringCompletion

	tokenLanguage       any
	keyedEntriesParser  KeyedEntriesParser
	tokenCount          CountRange
	occurrences         CountRange
	occurrencesSet      bool
	valuesPerOccurrence CountRange
	valuesSet           bool
	delimiter           string
	delimiterSet        bool
	terminator          string
	terminatorSet       bool
	hyphenValues        HyphenValueMode
	hyphenValuesSet     bool
	placement           FlagPlacement
	placementSet        bool
	required            bool
	valueName           string
	valueNameSet        bool
	description         string
	descriptionSet      bool
	hidden              bool
	localeSelector      bool
	release             ReleaseLifecycle
	releaseSet          bool
}

type spellingDirectiveAcceptanceInput struct {
	kind          flagSpellingDirectiveKind
	forms         []FlagValueForm
	value         any
	sourceOptions []SourceOption
	lifecycle     ReleaseLifecycle
}

func (d flagSpellingDirectiveDraft) acceptance() (spellingDirectiveAcceptanceInput, bool) {
	if !d.valid {
		return spellingDirectiveAcceptanceInput{}, false
	}
	input := spellingDirectiveAcceptanceInput{
		kind:          d.kind,
		forms:         d.forms,
		value:         d.value,
		sourceOptions: d.sourceOptions,
		lifecycle:     d.lifecycle,
	}

	return input, true
}

func (p declarationPlan) flag(record declarationRecord) (flagAcceptanceInput, bool) {
	source := p.draft
	if source == nil {
		return flagAcceptanceInput{}, false
	}
	if record.kind != declarationRecordFlag {
		return flagAcceptanceInput{}, false
	}
	value := source.flags.entries[record.familyIndex].value
	destinationIndex, ok := p.indexes.destinations[value.destination]
	if !value.valid {
		return flagAcceptanceInput{}, false
	}
	if !ok {
		return flagAcceptanceInput{}, false
	}
	var completion authoringCompletion
	if value.completion.declared {
		frozen, complete := value.completion.freeze(source)
		if !complete {
			return flagAcceptanceInput{}, false
		}
		completion = frozen
	} else {
		completion = value.completion.snapshot()
	}
	result := flagAcceptanceInput{
		destinationIndex: destinationIndex,
		producer:         value.producer,
		completion:       completion,

		tokenLanguage:       value.tokenLanguage,
		keyedEntriesParser:  value.keyedEntriesParser,
		tokenCount:          value.tokenCount,
		occurrences:         value.occurrences,
		occurrencesSet:      value.occurrencesSet,
		valuesPerOccurrence: value.valuesPerOccurrence,
		valuesSet:           value.valuesSet,
		delimiter:           value.delimiter,
		delimiterSet:        value.delimiterSet,
		terminator:          value.terminator,
		terminatorSet:       value.terminatorSet,
		hyphenValues:        value.hyphenValues,
		hyphenValuesSet:     value.hyphenValuesSet,
		placement:           value.placement,
		placementSet:        value.placementSet,
		required:            value.required,
		valueName:           value.valueName,
		valueNameSet:        value.valueNameSet,
		description:         value.description,
		descriptionSet:      value.descriptionSet,
		hidden:              value.hidden,
		localeSelector:      value.localeSelector,
		release:             value.release,
		releaseSet:          value.releaseSet,
	}
	return result, true
}

func mutateFlag(session *declarationSession, ref flagRef, mutate func(*flagDraft)) {
	if session == nil || !ref.issued() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, _ commandRef) {
		if !ref.ownedBy(draft.identity) {
			panic("cli: issued flag reference changed owner")
		}
		record, ok := draft.flags.resolve(draft, ref)
		if !ok {
			panic("cli: issued flag draft cannot resolve")
		}
		mutate(record)
	})
}

func (d FlagDeclaration[C, T]) destinationFor(*C, *T) {}

func (d FlagDeclaration[C, T]) destinationHandle() *destinationHandle {
	return d.destination.destinationHandle()
}

// FlagDeclaration identifies one staged flag and preserves its typed Destination. Spellings,
// conditions, and replacement relationships are configured through this declaration. The zero
// value is invalid; copies identify the same declaration, and retained, concurrent, or cross-scope
// use is builder lifecycle misuse.
type FlagDeclaration[C, T any] struct {
	state       *declarationSession
	destination Destination[C, T]
	flag        flagRef
}

// FlagSpellingDeclaration identifies one spelling of a staged flag. Value forms, implicit or fixed
// values, sensitivity, visibility, and replacement are configured through this declaration. The
// zero value is invalid; copies identify the same declaration, and retained, concurrent, or
// cross-scope use is builder lifecycle misuse.
type FlagSpellingDeclaration[C, T any] struct {
	state    *declarationSession
	spelling flagSpellingRef
}

// Destination returns the typed destination produced by this flag.
func (d FlagDeclaration[C, T]) Destination() Destination[C, T] {
	return d.destination
}

// AvailableWhen makes the flag structurally available only when condition holds.
func (d FlagDeclaration[C, T]) AvailableWhen(condition Condition) FlagDeclaration[C, T] {
	if !d.flag.valid() {
		panicBuilderMisuse()
	}
	target := authoringFlagConditionTarget{
		reference: d.flag,
	}
	stageAvailabilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// Occurrences sets the accepted number of occurrences of this flag.
func (d FlagDeclaration[C, T]) Occurrences(count CountRange) FlagDeclaration[C, T] {
	applyOccurrences := func(flag *flagDraft) {
		if flag.occurrencesSet {
			flag.valid = false
			return
		}
		flag.occurrencesSet = true
		flag.occurrences = count
	}
	mutateFlag(d.state, d.flag, applyOccurrences)
	return d
}

// ValuesPerOccurrence sets the accepted value count for each sequence or keyed flag occurrence.
func (d FlagDeclaration[C, T]) ValuesPerOccurrence(count CountRange) FlagDeclaration[C, T] {
	applyValuesPerOccurrence := func(flag *flagDraft) {
		if flag.valuesSet {
			flag.valid = false
			return
		}
		flag.valuesSet = true
		flag.valuesPerOccurrence = count
	}
	mutateFlag(d.state, d.flag, applyValuesPerOccurrence)
	return d
}

// DelimitedBy enables delimiter-separated values for a sequence or keyed flag.
func (d FlagDeclaration[C, T]) DelimitedBy(delimiter string) FlagDeclaration[C, T] {
	applyDelimiter := func(flag *flagDraft) {
		if flag.delimiterSet {
			flag.valid = false
			return
		}
		flag.delimiterSet = true
		flag.delimiter = delimiter
	}
	mutateFlag(d.state, d.flag, applyDelimiter)
	return d
}

// TerminatedBy sets the token that terminates value collection for this flag.
func (d FlagDeclaration[C, T]) TerminatedBy(token string) FlagDeclaration[C, T] {
	applyTerminator := func(flag *flagDraft) {
		if flag.terminatorSet {
			flag.valid = false
			return
		}
		flag.terminatorSet = true
		flag.terminator = token
	}
	mutateFlag(d.state, d.flag, applyTerminator)
	return d
}

// HyphenValues sets how hyphen-prefixed tokens may be consumed as flag values.
func (d FlagDeclaration[C, T]) HyphenValues(mode HyphenValueMode) FlagDeclaration[C, T] {
	applyHyphenValues := func(flag *flagDraft) {
		if flag.hyphenValuesSet {
			flag.valid = false
			return
		}
		flag.hyphenValuesSet = true
		flag.hyphenValues = mode
	}
	mutateFlag(d.state, d.flag, applyHyphenValues)
	return d
}

// Placement sets whether the flag belongs to its declaring command or subtree.
func (d FlagDeclaration[C, T]) Placement(placement FlagPlacement) FlagDeclaration[C, T] {
	applyPlacement := func(flag *flagDraft) {
		if flag.placementSet {
			flag.valid = false
			return
		}
		flag.placementSet = true
		flag.placement = placement
	}
	mutateFlag(d.state, d.flag, applyPlacement)
	return d
}

// Required marks the flag as structurally required.
func (d FlagDeclaration[C, T]) Required() FlagDeclaration[C, T] {
	applyRequired := func(flag *flagDraft) {
		if flag.required {
			flag.valid = false
			return
		}
		flag.required = true
	}
	mutateFlag(d.state, d.flag, applyRequired)
	return d
}

// ValueName sets the presentation name used for the flag value.
func (d FlagDeclaration[C, T]) ValueName(name string) FlagDeclaration[C, T] {
	applyValueName := func(flag *flagDraft) {
		if flag.valueNameSet {
			flag.valid = false
			return
		}
		flag.valueNameSet = true
		flag.valueName = name
	}
	mutateFlag(d.state, d.flag, applyValueName)
	return d
}

// Description sets presentation text for the flag.
func (d FlagDeclaration[C, T]) Description(text string) FlagDeclaration[C, T] {
	applyDescription := func(flag *flagDraft) {
		if flag.descriptionSet {
			flag.valid = false
			return
		}
		flag.descriptionSet = true
		flag.description = text
	}
	mutateFlag(d.state, d.flag, applyDescription)
	return d
}

// Hidden omits the flag from ordinary presentation.
func (d FlagDeclaration[C, T]) Hidden() FlagDeclaration[C, T] {
	applyHidden := func(flag *flagDraft) {
		if flag.hidden {
			flag.valid = false
			return
		}
		flag.hidden = true
	}
	mutateFlag(d.state, d.flag, applyHidden)
	return d
}

// LocaleSelector marks this flag destination as the invocation locale selector.
func (d FlagDeclaration[C, T]) LocaleSelector() FlagDeclaration[C, T] {
	applyLocaleSelector := func(flag *flagDraft) {
		if flag.localeSelector {
			flag.valid = false
			return
		}
		flag.localeSelector = true
	}
	mutateFlag(d.state, d.flag, applyLocaleSelector)
	return d
}

// Release attaches the declared release lifecycle to this flag.
func (d FlagDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) FlagDeclaration[C, T] {
	applyRelease := func(flag *flagDraft) {
		if flag.releaseSet {
			flag.valid = false
			return
		}
		flag.releaseSet = true
		flag.release = lifecycle
	}
	mutateFlag(d.state, d.flag, applyRelease)
	return d
}

// Optional makes this positional term optional in its argument form.
func (d ArgumentDeclaration[C, T]) Optional() ArgumentDeclaration[C, T] {
	applyOptional := func(term *argumentTermDraft) {
		if term.optional {
			term.valid = false
			return
		}
		term.optional = true
	}
	mutateArgumentTerm(d.state, d.term, applyOptional)
	return d
}

// FlagValueForm selects a concrete token form that a flag spelling accepts when it carries a
// value.
type FlagValueForm uint8

const (
	// FlagValueFormUnknown is the unspecified flag-value form.
	FlagValueFormUnknown FlagValueForm = iota
	// FlagValueFormSeparate accepts the flag value as a separate following token.
	FlagValueFormSeparate
	// FlagValueFormJoined accepts the flag value joined directly to the spelling.
	FlagValueFormJoined
	// FlagValueFormAssigned accepts the flag value in an assignment form.
	FlagValueFormAssigned
)

// FlagValueMode describes whether a flag spelling takes no value, requires a value, or accepts an
// optional value.
type FlagValueMode uint8

const (
	// FlagValueModeUnknown is the unspecified flag-value mode.
	FlagValueModeUnknown FlagValueMode = iota
	// FlagValueModeNone indicates that the spelling carries no explicit value.
	FlagValueModeNone
	// FlagValueModeRequired indicates that the spelling requires an explicit value.
	FlagValueModeRequired
	// FlagValueModeOptional indicates that the spelling may omit its explicit value.
	FlagValueModeOptional
)

// KeyedEntryText is one raw entry emitted by KeyedEntriesParser before the destination's
// KeyValueLanguage converts the key and value. HasValue distinguishes a key-only entry from an
// explicit empty value.
type KeyedEntryText struct {
	Key      string
	Value    string
	HasValue bool
}

// KeyedEntriesParser decomposes one owned flag value into an ordered keyed-entry batch. Key and
// value conversion remains owned by the destination's KeyValueLanguage.
type KeyedEntriesParser func(string) ([]KeyedEntryText, error)

type keyedEntriesExecutable struct{ parse KeyedEntriesParser }

func (*keyedEntriesExecutable) conversionExecutable() {}

// Flags declares typed flag destinations and spellings for one command. Each declaration returns a
// FlagDeclaration for spelling-specific configuration. The surface is callback-scoped; its zero
// value and retained, concurrent, or post-callback use are invalid.
type Flags[C any] struct {
	Config *C

	session   *declarationSession
	profile   grammarProfileCaseRef
	helpGroup helpGroupRef
}

// Bool declares a boolean flag destination using the built-in boolean language.
func (f *Flags[C]) Bool(storage *bool) FlagDeclaration[C, bool] {
	boolValue := Value.Bool()
	normalized, err := normalizeValueLanguage[bool](boolValue)
	if err != nil {
		panic(err)
	}
	definition, complete, uses := normalized.scalarDefinition()
	destination := destinationDraft{
		kind:               destinationDeclarationValue,
		languageValid:      true,
		definition:         definition,
		definitionComplete: complete,
		domainUses:         uses,
	}
	return f.embedded(storage, flagProducerBool, destination)
}

// Count declares a counting flag whose destination accumulates occurrences.
func (f *Flags[C]) Count(storage *int) FlagDeclaration[C, int] {
	destination := destinationDraft{
		kind:               destinationDeclarationOpaque,
		definition:         countDestinationDefinition,
		definitionComplete: true,
	}
	return f.embedded(storage, flagProducerCount, destination)
}

// Int declares an integer flag destination using the built-in integer language.
func (f *Flags[C]) Int(storage *int) FlagDeclaration[C, int] {
	intValue := Value.Int()
	return f.Value(storage, intValue)
}

// Uint declares an unsigned-integer flag destination using the built-in unsigned language.
func (f *Flags[C]) Uint(storage *uint) FlagDeclaration[C, uint] {
	uintValue := Value.Uint()
	return f.Value(storage, uintValue)
}

// String declares a string flag destination using the built-in string language.
func (f *Flags[C]) String(storage *string) FlagDeclaration[C, string] {
	stringValue := Value.String()
	return f.Value(storage, stringValue)
}

// Strings declares a sequence of string flag values, preserving accepted value order.
func (f *Flags[C]) Strings(storage *[]string) FlagDeclaration[C, []string] {
	stringValue := Value.String()
	normalized, err := normalizeValueLanguage[string](stringValue)
	if err != nil {
		panic(err)
	}
	definition, complete, uses := normalized.sequenceDefinition()
	destination := destinationDraft{
		kind:               destinationDeclarationSequence,
		languageValid:      true,
		definition:         definition,
		definitionComplete: complete,
		domainUses:         uses,
	}
	return f.embedded(storage, flagProducerSequence, destination)
}

// Value declares a scalar flag destination using language.
func (f *Flags[C]) Value[T any](storage *T, language ValueLanguage[T]) FlagDeclaration[C, T] {
	normalized, err := normalizeValueLanguage(language)
	destination := destinationDraft{
		kind: destinationDeclarationValue,
	}
	if err == nil {
		destination.languageValid = true
		destination.definition, destination.definitionComplete, destination.domainUses = normalized.scalarDefinition()
	}
	return f.embedded(storage, flagProducerScalar, destination)
}

// ValueFor declares a scalar flag that contributes to an existing typed destination.
func (f *Flags[C]) ValueFor[T any](destination destinationLike[C, T]) FlagDeclaration[C, T] {
	flag := flagDraft{
		producer: flagProducerScalar,
	}
	return f.attached(destination, flag)
}

// Sequence declares a flag that contributes an ordered sequence to an existing slice destination.
func (f *Flags[C]) Sequence[T any](destination destinationLike[C, []T]) FlagDeclaration[C, []T] {
	flag := flagDraft{
		producer: flagProducerSequence,
	}
	return f.attached(destination, flag)
}

// Tokens declares a flag whose value is parsed from a TokenLanguage into an existing destination.
func (f *Flags[C]) Tokens[T any](destination destinationLike[C, T], language TokenLanguage[T]) FlagDeclaration[C, T] {
	flag := flagDraft{
		producer: flagProducerTokens,
	}
	normalized, err := normalizeTokenLanguage(language)
	if err == nil {
		flag.tokenLanguage = normalized
		flag.tokenCount = normalized.count
	}
	return f.attached(destination, flag)
}

// Keyed declares a flag that contributes keyed values to an existing map destination.
func (f *Flags[C]) Keyed[K comparable, V any](destination destinationLike[C, map[K]V]) FlagDeclaration[C, map[K]V] {
	flag := flagDraft{
		producer: flagProducerKeyed,
	}
	return f.attached(destination, flag)
}

// KeyedEntries declares a flag whose owned value text is decomposed by parser into one atomic
// batch of raw keyed entries for the destination's existing KeyValueLanguage.
func (f *Flags[C]) KeyedEntries[K comparable, V any](destination destinationLike[C, map[K]V], parser KeyedEntriesParser) FlagDeclaration[C, map[K]V] {
	draft := flagDraft{
		producer: flagProducerKeyedEntries,
	}
	declaration := f.attached(destination, draft)
	mutate := func(flag *flagDraft) {
		flag.keyedEntriesParser = parser
		if parser == nil {
			flag.valid = false
		}
	}
	mutateFlag(declaration.state, declaration.flag, mutate)
	return declaration
}

// HelpGroup declares a titled group of flags through the callback; group membership follows
// declarations made by that callback.
func (f *Flags[C]) HelpGroup(title string, declare func(*Flags[C])) helpGroupDeclaration {
	return declareFlagHelpGroup(f, title, declare)
}

// Long adds a --name spelling to the flag and returns that spelling for spelling-specific
// configuration.
func (d FlagDeclaration[C, T]) Long(name string) FlagSpellingDeclaration[C, T] {
	return longFlagSpelling(d, name)
}

// Short adds a single-rune short spelling to the flag and returns that spelling for
// spelling-specific configuration.
func (d FlagDeclaration[C, T]) Short(name rune) FlagSpellingDeclaration[C, T] {
	return shortFlagSpelling(d, name)
}

// Literal adds the exact spelling to the flag and returns that spelling for spelling-specific
// configuration.
func (d FlagDeclaration[C, T]) Literal(spelling string) FlagSpellingDeclaration[C, T] {
	return literalFlagSpelling(d, spelling)
}

// ValueForms restricts this spelling to the supplied explicit flag-value forms.
func (d FlagSpellingDeclaration[C, T]) ValueForms(forms ...FlagValueForm) FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingValueForms(d, forms...)
}

// FixedValue makes this spelling contribute value without parsing an explicit flag value.
func (d FlagSpellingDeclaration[C, T]) FixedValue(value T, options ...SourceOption) FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingFixedValue(d, value, options...)
}

// ImplicitValue supplies value when this spelling is used without an explicit value where
// optional-value grammar permits it.
func (d FlagSpellingDeclaration[C, T]) ImplicitValue(value T, options ...SourceOption) FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingImplicitValue(d, value, options...)
}

// Sensitive marks values supplied through this spelling as sensitive for downstream presentation
// and observation rules.
func (d FlagSpellingDeclaration[C, T]) Sensitive() FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingSensitive(d)
}

// Hidden omits this spelling from ordinary presentation while preserving the spelling in grammar.
func (d FlagSpellingDeclaration[C, T]) Hidden() FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingHidden(d)
}

// ShadowInherited marks this exact long or short command-local spelling to shadow an inherited ancestor
// flag spelling of the same normalized name within this command's scope.
func (d FlagSpellingDeclaration[C, T]) ShadowInherited() FlagSpellingDeclaration[C, T] {
	return configureFlagSpellingShadowInherited(d)
}

func (f *Flags[C]) embedded[T any](storage *T, producer flagProducerKind, destination destinationDraft) FlagDeclaration[C, T] {
	if f == nil || f.session == nil {
		panicBuilderMisuse()
	}
	binding, ok := bindConfigurationStorage(f.Config, storage)
	destination.storage = storage
	destination.binding = binding
	destination.valid = storage != nil && ok
	destination.valid = validEmbeddedDestinationDraft(destination)
	flag := flagDraft{
		producer: producer,
		valid:    destination.valid,
	}
	var ref flagRef
	var handle *destinationHandle
	f.session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		var destinationRef destinationRef
		destinationRef, handle = f.session.stageDestinationAt(f.profile, position, destination)
		ref = draft.stageFlag(command, f.profile, f.helpGroup, position, flag, destinationRef)
	})
	bound := Destination[C, T]{
		handle: handle,
	}
	declaration := FlagDeclaration[C, T]{
		state:       f.session,
		destination: bound,
		flag:        ref,
	}
	return declaration
}

func (f *Flags[C]) attached[T any](destination destinationLike[C, T], flag flagDraft) FlagDeclaration[C, T] {
	if f == nil || f.session == nil {
		panicBuilderMisuse()
	}
	handle := destinationHandleOf(destination)
	flag.valid = handle != nil
	var ref flagRef
	f.session.use(func(draft *declarationDraft, command commandRef) {
		destinationRef, ok := draft.stagedDestinationRef(handle)
		flag.valid = flag.valid && ok
		position := draft.nextPosition()
		ref = draft.stageFlag(command, f.profile, f.helpGroup, position, flag, destinationRef)
	})
	bound := Destination[C, T]{
		handle: handle,
	}
	declaration := FlagDeclaration[C, T]{
		state:       f.session,
		destination: bound,
		flag:        ref,
	}
	return declaration
}

func declareFlagSpelling[C, T any](flag FlagDeclaration[C, T], kind flagSpellingKind, text string, valid bool) FlagSpellingDeclaration[C, T] {
	spellingValue := flagSpellingDraft{
		kind:  kind,
		text:  text,
		valid: valid,
	}
	spelling := stageFlagSpelling(flag.state, flag.flag, spellingValue)
	declaration := FlagSpellingDeclaration[C, T]{
		state:    flag.state,
		spelling: spelling,
	}
	return declaration
}

func longFlagSpelling[C, T any](flag FlagDeclaration[C, T], name string) FlagSpellingDeclaration[C, T] {
	text := "--" + name
	valid := validLongFlagName(text)
	return declareFlagSpelling(flag, flagSpellingLong, text, valid)
}

func shortFlagSpelling[C, T any](flag FlagDeclaration[C, T], name rune) FlagSpellingDeclaration[C, T] {
	text := "-" + string(name)
	valid := validShortFlagText(text)
	return declareFlagSpelling(flag, flagSpellingShort, text, valid)
}

func literalFlagSpelling[C, T any](flag FlagDeclaration[C, T], spelling string) FlagSpellingDeclaration[C, T] {
	valid := validLiteralFlagSpelling(spelling)
	return declareFlagSpelling(flag, flagSpellingLiteral, spelling, valid)
}

func configureFlagSpellingValueForms[C, T any](spelling FlagSpellingDeclaration[C, T], forms ...FlagValueForm) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:  flagSpellingDirectiveValueForms,
		forms: append([]FlagValueForm(nil), forms...),
		valid: true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingFixedValue[C, T any](spelling FlagSpellingDeclaration[C, T], value T, options ...SourceOption) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:          flagSpellingDirectiveFixedValue,
		value:         value,
		sourceOptions: append([]SourceOption(nil), options...),
		valid:         true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingImplicitValue[C, T any](spelling FlagSpellingDeclaration[C, T], value T, options ...SourceOption) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:          flagSpellingDirectiveImplicitValue,
		value:         value,
		sourceOptions: append([]SourceOption(nil), options...),
		valid:         true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingSensitive[C, T any](spelling FlagSpellingDeclaration[C, T]) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:  flagSpellingDirectiveSensitive,
		valid: true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingHidden[C, T any](spelling FlagSpellingDeclaration[C, T]) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:  flagSpellingDirectiveHidden,
		valid: true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingShadowInherited[C, T any](spelling FlagSpellingDeclaration[C, T]) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:  flagSpellingDirectiveShadowInherited,
		valid: true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func configureFlagSpellingRelease[C, T any](spelling FlagSpellingDeclaration[C, T], lifecycle ReleaseLifecycle) FlagSpellingDeclaration[C, T] {
	directive := flagSpellingDirectiveDraft{
		kind:      flagSpellingDirectiveRelease,
		lifecycle: lifecycle,
		valid:     true,
	}
	stageFlagSpellingDirective(spelling.state, spelling.spelling, directive)
	return spelling
}

func validLongFlagName(text string) bool {
	name, ok := strings.CutPrefix(text, "--")
	if !ok || name == "" {
		return false
	}
	if strings.HasPrefix(name, "-") || strings.ContainsRune(name, '\x00') || strings.ContainsRune(name, '=') {
		return false
	}
	return strings.IndexFunc(name, unicode.IsSpace) < 0
}

func validShortFlagText(text string) bool {
	name, ok := strings.CutPrefix(text, "-")
	if !ok || strings.HasPrefix(name, "-") {
		return false
	}
	r, size := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError && size == 0 {
		return false
	}
	if size != len(name) || r == 0 || r == '-' || r == '=' || unicode.IsSpace(r) {
		return false
	}
	return true
}

func validLiteralFlagSpelling(text string) bool {
	return text != "" && !strings.ContainsRune(text, '\x00')
}

type flagProducerKind uint8

const (
	flagProducerInvalid flagProducerKind = iota
	flagProducerBool
	flagProducerCount
	flagProducerScalar
	flagProducerSequence
	flagProducerTokens
	flagProducerKeyed
	flagProducerKeyedEntries
)

func (k flagProducerKind) acceptsValueCount() bool {
	switch k {
	case flagProducerSequence, flagProducerKeyed, flagProducerKeyedEntries:
		return true
	default:
		return false
	}
}

type flagSpellingKind uint8

const (
	flagSpellingInvalid flagSpellingKind = iota
	flagSpellingLong
	flagSpellingShort
	flagSpellingLiteral
)

type flagSpellingDirectiveKind uint8

const (
	flagSpellingDirectiveInvalid flagSpellingDirectiveKind = iota
	flagSpellingDirectiveValueForms
	flagSpellingDirectiveFixedValue
	flagSpellingDirectiveImplicitValue
	flagSpellingDirectiveSensitive
	flagSpellingDirectiveHidden
	flagSpellingDirectiveShadowInherited
	flagSpellingDirectiveRelease
)

func (d *declarationDraft) stageFlag(command commandRef, profile grammarProfileCaseRef, helpGroup helpGroupRef, position declarationPosition, flag flagDraft, destination destinationRef) flagRef {
	if d == nil {
		panic("cli: nil declaration draft")
	}
	flag.position = position
	flag.command = command
	flag.profile = profile
	flag.helpGroup = helpGroup
	flag.destination = destination
	flag.completion = flag.completion.snapshot()
	ref := d.flags.append(d, flag)
	if !flag.valid {
		d.reject(position, errInvalidAuthoringTransaction)
	}
	return ref
}

func stageFlagSpelling(session *declarationSession, flag flagRef, spellingValue flagSpellingDraft) flagSpellingRef {
	if session == nil || !flag.valid() {
		panicBuilderMisuse()
	}

	var ref flagSpellingRef
	session.use(func(draft *declarationDraft, _ commandRef) {
		valid := spellingValue.valid && flag.ownedBy(draft.identity)
		position := draft.nextPosition()
		record := flagSpellingDraft{
			position: position,
			flag:     flag,
			kind:     spellingValue.kind,
			text:     spellingValue.text,
			valid:    valid,
		}
		ref = draft.flagSpellings.append(draft, record)
	})
	return ref
}

func stageFlagSpellingDirective(session *declarationSession, spelling flagSpellingRef, directive flagSpellingDirectiveDraft) {
	if session == nil || !spelling.valid() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		spellingRecord, ok := draft.flagSpellings.resolve(draft, spelling)
		if !ok {
			return
		}
		flagRecord, flagOK := draft.flags.resolve(draft, spellingRecord.flag)
		profile := grammarProfileCaseRef{}
		if flagOK {
			profile = flagRecord.profile
		}
		position := draft.nextPosition()
		value := snapshotMutableValue(directive.value)
		record := flagSpellingDirectiveDraft{
			position:      position,
			command:       command,
			profile:       profile,
			spelling:      spelling,
			kind:          directive.kind,
			forms:         append([]FlagValueForm(nil), directive.forms...),
			value:         value,
			sourceOptions: append([]SourceOption(nil), directive.sourceOptions...),
			lifecycle:     directive.lifecycle,
			valid:         directive.valid && flagOK,
		}
		draft.flagSpellingDirectives.append(draft, record)
	})
}

func (s *staticAcceptance) collectSpellings() error {
	if s == nil || len(s.slots) != len(s.plan.records) {
		panic("cli: invalid static spelling acceptance state")
	}
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordFlagSpellingDirective {
			continue
		}
		directive := s.plan.draft.flagSpellingDirectives.entries[record.familyIndex].value
		spellingIndex, ok := s.plan.indexes.flagSpellings[directive.spelling]
		if !ok {
			panic("cli: validated flag-spelling directive has no spelling record")
		}
		accepted, ok := directive.acceptance()
		if !ok {
			return errStaticDeclarationRejected
		}
		config, ok := applySpellingDirective(s.slots[spellingIndex].spellingConfig, accepted)
		if !ok {
			return errStaticDeclarationRejected
		}
		s.slots[spellingIndex].spellingConfig = config
	}
	return nil
}

type flagValueForm uint8

const (
	flagValueFormInvalid flagValueForm = iota
	flagValueFormSeparate
	flagValueFormJoined
	flagValueFormAssigned
)

// HyphenValueMode controls ownership of otherwise-unrecognized hyphen-leading
// separate values while ordinary flag recognition is still active. Exact known
// flags and active end-of-options tokens remain hard lexical boundaries.

// A spelling's accepted fixed and implicit values are exclusive variants;
// the grammar's ordinary token forms remain common to both.
type flagSpellingValue interface{ flagSpellingValue() }

type flagSpellingValuePayload struct {
	value     any
	sensitive bool
	snapshot  func(any) (any, bool)
}
type (
	fixedFlagSpellingValue    flagSpellingValuePayload
	implicitFlagSpellingValue flagSpellingValuePayload
)

func (fixedFlagSpellingValue) flagSpellingValue()    {}
func (implicitFlagSpellingValue) flagSpellingValue() {}

type flagSpellingGrammar struct {
	id              FlagSpellingID
	flag            FlagID
	kind            FlagSpellingKind
	text            string
	forms           []flagValueForm
	mode            FlagValueMode
	sensitive       bool
	shadowInherited bool
	value           flagSpellingValue
	position        declarationPosition
}

func (s flagSpellingGrammar) valid() bool {
	if !s.id.present() {
		return false
	}
	if !s.flag.present() {
		return false
	}
	if !s.kind.validText(s.text) {
		return false
	}
	if s.mode == FlagValueModeUnknown {
		return false
	}
	if s.mode == FlagValueModeNone {
		if len(s.forms) != 0 {
			return false
		}
	} else if len(s.forms) == 0 {
		return false
	}
	seen := make(map[flagValueForm]struct{})
	for _, form := range s.forms {
		if form == flagValueFormInvalid {
			return false
		}
		if _, exists := seen[form]; exists {
			return false
		}
		seen[form] = struct{}{}
	}
	return true
}

func (k FlagSpellingKind) validText(text string) bool {
	switch k {
	case FlagSpellingLong:
		return validLongFlagName(text)
	case FlagSpellingShort:
		return validShortFlagText(text)
	case FlagSpellingLiteral:
		return validLiteralFlagSpelling(text)
	default:
		return false
	}
}

func (s flagSpellingGrammar) FixedValue() (any, bool, bool) {
	payload, ok := s.value.(fixedFlagSpellingValue)
	if !ok || payload.snapshot == nil {
		return nil, false, false
	}
	value, accepted := payload.snapshot(payload.value)
	return value, accepted, payload.sensitive
}

func (s flagSpellingGrammar) ImplicitValue() (any, bool, bool) {
	payload, ok := s.value.(implicitFlagSpellingValue)
	if !ok || payload.snapshot == nil {
		return nil, false, false
	}
	value, accepted := payload.snapshot(payload.value)
	return value, accepted, payload.sensitive
}

func (s flagSpellingGrammar) withFixedValue(value any, sensitive bool, snapshot func(any) (any, bool)) flagSpellingGrammar {
	payload := fixedFlagSpellingValue{
		value:     value,
		sensitive: sensitive,
		snapshot:  snapshot,
	}
	s.value = payload
	return s
}

func (s flagSpellingGrammar) withImplicitValue(value any, sensitive bool, snapshot func(any) (any, bool)) flagSpellingGrammar {
	payload := implicitFlagSpellingValue{
		value:     value,
		sensitive: sensitive,
		snapshot:  snapshot,
	}
	s.value = payload
	return s
}

func (s flagSpellingGrammar) Allows(form flagValueForm) bool {
	return slices.Contains(s.forms, form)
}

type flagGrammar struct {
	id                  FlagID
	command             CommandID
	destination         ValueID
	profile             GrammarProfileID
	disabled            bool
	placement           FlagPlacement
	occurrences         semanticCountRange
	valuesPerOccurrence semanticCountRange
	delimiter           string
	terminator          string
	hyphenValues        HyphenValueMode
	tokenLanguageName   string
	tokenLanguage       tokenLanguage
	keyedEntriesParser  *keyedEntriesExecutable
	spellings           []flagSpellingGrammar
	position            declarationPosition
}

// valid checks the accepted, normalized grammar representation, not a
// separate transport tuple whose fields duplicate this record.
func (f flagGrammar) valid() bool {
	if !f.id.present() {
		return false
	}
	if !f.command.present() {
		return false
	}
	if !f.destination.present() {
		return false
	}
	if f.placement == FlagPlacementUnknown {
		return false
	}
	if !f.occurrences.valid() {
		return false
	}
	if !f.valuesPerOccurrence.valid() {
		return false
	}
	if len(f.spellings) == 0 {
		return false
	}
	if !f.hyphenValues.valid() {
		return false
	}
	if f.delimiter != "" && f.valuesPerOccurrence.minimum < 1 {
		return false
	}
	if f.keyedEntriesParser != nil && f.tokenLanguage.Valid() {
		return false
	}
	for _, spelling := range f.spellings {
		if spelling.flag != f.id {
			return false
		}
		if spelling.shadowInherited && ((spelling.kind != FlagSpellingLong && spelling.kind != FlagSpellingShort) || f.placement != FlagPlacementCommand) {
			return false
		}
	}
	if !f.tokenLanguage.Valid() {
		return true
	}
	if f.tokenLanguageName == "" {
		return true
	}
	return f.tokenLanguage.Name() == f.tokenLanguageName
}

func (f flagGrammar) Enabled() bool { return !f.disabled }

func (f flagGrammar) Delimiter() (string, bool) { return f.delimiter, f.delimiter != "" }

func (f flagGrammar) Terminator() (string, bool) { return f.terminator, f.terminator != "" }

func (f flagGrammar) TokenLanguage() (tokenLanguage, bool) {
	return f.tokenLanguage, f.tokenLanguage.Valid()
}

func (f flagGrammar) KeyedEntriesParser() (*keyedEntriesExecutable, bool) {
	return f.keyedEntriesParser, f.keyedEntriesParser != nil
}

func cloneFlagGrammar(input flagGrammar) flagGrammar {
	result := input
	result.spellings = append([]flagSpellingGrammar(nil), input.spellings...)
	for i := range result.spellings {
		result.spellings[i].forms = append([]flagValueForm(nil), input.spellings[i].forms...)
	}
	return result
}

func cloneFlagGrammars(input []flagGrammar) []flagGrammar {
	result := append([]flagGrammar(nil), input...)
	for i := range result {
		result[i] = cloneFlagGrammar(result[i])
	}
	return result
}

func (f flagGrammar) Spellings() []flagSpellingGrammar {
	return append([]flagSpellingGrammar(nil), f.spellings...)
}

// flagRecord preserves exact flag declaration identity separately from the
// destination identity that owns value semantics.
type flagRecord struct {
	meta           recordMeta[FlagID]
	command        CommandID
	destination    ValueID
	presentation   presentation
	valueName      string
	required       bool
	localeSelector bool
	lifecycle      ReleaseLifecycle
	completion     completionDeclaration
}

func acceptFlagRecord(id FlagID, command CommandID, destination ValueID, position declarationPosition) flagRecord {
	mustCommand(command)
	mustDestination(destination)
	meta := acceptRecordMeta(id, position)
	record := flagRecord{
		meta:        meta,
		command:     command,
		destination: destination,
	}

	return record
}

func (r flagRecord) Completion() (completionDeclaration, bool) {
	return r.completion, r.completion.Valid()
}

type flagSpellingRecord struct {
	meta      recordMeta[FlagSpellingID]
	flag      FlagID
	hidden    bool
	lifecycle ReleaseLifecycle
}

func acceptFlagSpellingRecord(id FlagSpellingID, flag FlagID, position declarationPosition) flagSpellingRecord {
	if !flag.present() {
		panic("semantic: invalid flag identity")
	}
	meta := acceptRecordMeta(id, position)
	record := flagSpellingRecord{
		meta: meta,
		flag: flag,
	}
	return record
}
