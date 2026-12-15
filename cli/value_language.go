package cli

import (
	"context"
	"errors"
	"strconv"
	"sync"
)

// ValueLanguage is a typed scalar language accepted by value-producing declarations. Built-in
// languages, ValueCodec values, and ValueDomain values implement this contract.
type ValueLanguage[T any] interface {
	valueLanguageFor(value *T)
}

// ValueCodec defines a named scalar language that parses one string into T, formats T back to
// text, and snapshots retained values. Its zero value is invalid; Name must be nonempty and Parse,
// Format, and Snapshot must be non-nil.
type ValueCodec[T any] struct {
	Name     string
	Parse    func(string) (T, error)
	Format   func(T) string
	Snapshot func(T) T
}

func (ValueCodec[T]) valueLanguageFor(*T) {}

type builtinValueLanguage[T any] struct{ name string }

func (builtinValueLanguage[T]) valueLanguageFor(*T) {}

// TokenLanguage defines a bounded token language that parses and formats one T. Its zero value is
// invalid; Name, a CountRange with minimum at least one, Parse, and Format are required.
type TokenLanguage[T any] struct {
	Name   string
	Count  CountRange
	Syntax []string
	Parse  func(context.Context, []string) (T, error)
	Format func(T) []string
}

// TokenLanguageCompleter computes completion contributions for a TokenLanguage using the current
// command configuration and token-language completion request.
type TokenLanguageCompleter[C any] func(context.Context, *C, TokenLanguageCompletionRequest) (CompletionContribution, error)

// TokenLanguageCompletionRequest describes one bounded-language completion call. Target identifies
// the exact producer; Tokens contains complete owned child tokens before the current token; Text,
// Cursor, and Replace describe the current token, while Selection, WorkingDirectory, Trigger, and
// Limit carry the surrounding completion context. Locale is the effective operation locale;
// Dependencies grants finalized declared State observations but no resolved-value Get.
type TokenLanguageCompletionRequest struct {
	Target           CompletionTarget
	Selection        CommandSelection
	Locale           Locale
	Dependencies     Dependencies
	Tokens           []string
	Text             string
	Cursor           int
	Replace          CompletionRange
	WorkingDirectory string
	Trigger          CompletionTrigger
	Limit            int
}

// KeyValueLanguage describes keyed values parsed from a key language, value language, and
// separator, with optional key-only semantics. Construct one with Value.Keyed; its zero value is
// not a valid value language.
type KeyValueLanguage[K comparable, V any] struct {
	_     [0]func()
	state *keyValueLanguageState
}

type keyValueLanguageState struct {
	key          any
	value        any
	separator    string
	separatorSet bool
	keyOnly      bool
	keyOnlyValue any
	valid        bool
}

// KeyOnly returns a copy of the keyed language that accepts a key without a separator and maps
// that key to value. Applying KeyOnly more than once makes the language invalid at compilation.
func (l KeyValueLanguage[K, V]) KeyOnly(value V) KeyValueLanguage[K, V] {
	if l.state == nil {
		return l
	}
	state := *l.state
	if state.keyOnly {
		state.valid = false
	}
	state.keyOnly = true
	state.keyOnlyValue = value
	language := KeyValueLanguage[K, V]{
		state: &state,
	}
	return language
}

// SeparatedBy returns a copy of the keyed language using separator between encoded keys and values.
// An empty separator or repeated separator configuration makes the language invalid at compilation.
func (l KeyValueLanguage[K, V]) SeparatedBy(separator string) KeyValueLanguage[K, V] {
	if l.state == nil {
		return l
	}
	state := *l.state
	if separator == "" || state.separatorSet {
		state.valid = false
	} else {
		state.separator = separator
		state.separatorSet = true
	}
	language := KeyValueLanguage[K, V]{
		state: &state,
	}
	return language
}

var (
	errInvalidValueLanguage = errors.New("cli: invalid value language")
	errInvalidTokenLanguage = errors.New("cli: invalid token language")
)

type normalizedValueLanguageKind uint8

const (
	normalizedValueLanguageUnknown normalizedValueLanguageKind = iota
	normalizedValueLanguageBuiltin
	normalizedValueLanguageCodec
	normalizedValueLanguageDomain
)

type authoringDomainUse struct {
	state *valueDomainState
	kind  ValueDomainUseKind
}

// An authored position is independent of the model's accepted entry IDs.
// Zero means no established finite-domain match.
type domainEntryMatch int

type normalizedValueLanguage[T any] struct {
	kind     normalizedValueLanguageKind
	name     string
	parse    func(string) (T, error)
	format   func(T) string
	snapshot func(T) T
	domain   *valueDomainState
}

func normalizeValueLanguage[T any](language ValueLanguage[T]) (normalizedValueLanguage[T], error) {
	switch language := language.(type) {
	case builtinValueLanguage[T]:
		parse, format, ok := builtinValueLanguageFunctions[T](language.name)
		if !ok {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		snapshotIdentity := func(value T) T { return value }
		result := normalizedValueLanguage[T]{
			kind:     normalizedValueLanguageBuiltin,
			name:     language.name,
			parse:    parse,
			format:   format,
			snapshot: snapshotIdentity,
		}
		return result, nil
	case ValueCodec[T]:
		if language.Name == "" {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		if language.Parse == nil {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		if language.Format == nil {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		if language.Snapshot == nil {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		record := normalizedValueLanguage[T]{
			kind:     normalizedValueLanguageCodec,
			name:     language.Name,
			parse:    language.Parse,
			format:   language.Format,
			snapshot: language.Snapshot,
		}
		return record, nil
	default:
		domain, ok := any(language).(interface {
			valueDomainStateFor() *valueDomainState
			valueDomainFor(value *T)
		})
		if !ok {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		state := domain.valueDomainStateFor()
		if !validValueDomainState(state) {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		if state.snapshot == nil {
			return normalizedValueLanguage[T]{}, errInvalidValueLanguage
		}
		snapshotDomain := func(value T) T {
			snap, ok := state.snapshot(value)
			if !ok {
				return value
			}
			typed, ok := erasedValue[T](snap)
			if !ok {
				return value
			}
			return typed
		}
		built := normalizedValueLanguage[T]{
			kind:     normalizedValueLanguageDomain,
			domain:   state,
			snapshot: snapshotDomain,
		}
		return built, nil
	}
}

func builtinValueLanguageFunctions[T any](name string) (func(string) (T, error), func(T) string, bool) {
	parse := func(text string) (T, error) {
		var raw any
		var err error
		switch name {
		case builtinValueLanguageNameBool:
			raw, err = strconv.ParseBool(text)
		case builtinValueLanguageNameInt:
			raw, err = strconv.Atoi(text)
		case builtinValueLanguageNameUint:
			var parsed uint64
			parsed, err = strconv.ParseUint(text, 10, 0)
			if err == nil {
				raw = uint(parsed)
			}
		case builtinValueLanguageNameString:
			raw = text
		default:
			err = errInvalidValueLanguage
		}
		if err != nil {
			var zero T
			return zero, err
		}
		value, ok := raw.(T)
		if !ok {
			var zero T
			return zero, errInvalidValueLanguage
		}
		return value, nil
	}
	format := func(value T) string {
		switch typed := any(value).(type) {
		case bool:
			return strconv.FormatBool(typed)
		case int:
			return strconv.Itoa(typed)
		case uint:
			return strconv.FormatUint(uint64(typed), 10)
		case string:
			return typed
		default:
			return ""
		}
	}
	switch name {
	case builtinValueLanguageNameBool, builtinValueLanguageNameInt, builtinValueLanguageNameUint, builtinValueLanguageNameString:
		return parse, format, true
	default:
		return nil, nil, false
	}
}

// The release-effective language retains both active entries and the exact
// positions of inactive matches. Authoring without a release uses all entries.
func eraseEffectiveDomainValueLanguage(state *valueDomainState, scheme ReleaseScheme) (valueLanguage, bool) {
	if !validValueDomainState(state) {
		return valueLanguage{}, false
	}
	return eraseAdmittedEffectiveDomainValueLanguage(state, scheme)
}

func eraseAdmittedEffectiveDomainValueLanguage(state *valueDomainState, scheme ReleaseScheme) (valueLanguage, bool) {
	states := make([]LifecycleState, len(state.entries))
	for index, entry := range state.entries {
		lifecycle, err := evaluateLifecycle(scheme, entry.lifecycle, "")
		if err != nil {
			return valueLanguage{}, false
		}
		states[index] = lifecycle
	}
	return eraseDomainValueLanguage(state, states)
}

func eraseDomainValueLanguage(state *valueDomainState, states []LifecycleState) (valueLanguage, bool) {
	if state.snapshot == nil {
		return valueLanguage{}, false
	}
	if state.dynamic != nil {
		payload := deferredDomainValueLanguage{
			snapshot: state.snapshot,
		}
		language := valueLanguage{
			kind:    valueLanguageKindDomain,
			payload: payload,
		}
		return language, true
	}
	type entrySnapshot struct {
		name      string
		value     any
		match     domainEntryMatch
		canonical bool
	}
	type inactiveEntry struct {
		name      string
		rejection domainLifecycleRejection
	}
	available := func(index int) bool { return states == nil || referenceAvailable(states[index]) }
	entries := make([]entrySnapshot, 0, len(state.entries))
	var inactive []inactiveEntry
	for index, entry := range state.entries {
		match := domainEntryMatch(index + 1)
		if !available(index) {
			rejection := domainLifecycleRejection{
				match: match,
				state: states[index],
			}
			inactive = append(inactive, inactiveEntry{
				name:      entry.name,
				rejection: rejection,
			})
			continue
		}
		snapshot := entrySnapshot{
			name:  entry.name,
			match: match,
		}
		switch entry.kind {
		case domainDeclarationValue:
			snapshot.value = entry.value
			snapshot.canonical = true
		case domainDeclarationAlias:
			if entry.target < 0 || entry.target >= len(state.entries) {
				return valueLanguage{}, false
			}
			if !available(entry.target) {
				return valueLanguage{}, false
			}
			canonical := state.entries[entry.target]
			if canonical.kind != domainDeclarationValue {
				return valueLanguage{}, false
			}
			snapshot.value = canonical.value
		default:
			return valueLanguage{}, false
		}
		entries = append(entries, snapshot)
	}
	evaluate := func(text string) conversionOutcome {
		for _, entry := range entries {
			if entry.name == text {
				outcome := acceptedConversion(entry.value)
				outcome.domainMatch = entry.match
				return outcome
			}
		}
		for _, entry := range inactive {
			if entry.name == text {
				outcome := conversionOutcome{
					kind: conversionOutcomeRejected,
					err: &inputRejectionError{
						cause:  errInvalidValueLanguage,
						domain: entry.rejection,
					},
				}
				return outcome
			}
		}
		return rejectedConversion(errInvalidValueLanguage)
	}
	equal := state.equal
	format := func(value any) (formattedValue, bool) {
		for _, entry := range entries {
			if entry.canonical && equal.Equal(entry.value, value) {
				formatted := formattedValue{
					text:  entry.name,
					match: entry.match,
				}
				return formatted, true
			}
		}
		return formattedValue{}, false
	}
	language := acceptValueLanguage(valueLanguageKindDomain, "", evaluate, format, state.snapshot)
	return language, true
}

// erasedValue restores the authored type T from an erased value. A nil
// interface has no dynamic type, so a direct assertion can never recover an
// interface-typed T; when T can itself be nil (an interface type), a nil
// erased value is exactly T's zero value. This keeps an authored nil
// representation representable instead of turning it into a type mismatch.
func erasedValue[T any](value any) (T, bool) {
	if typed, ok := value.(T); ok {
		return typed, true
	}
	var zero T
	if value == nil && any(zero) == nil {
		return zero, true
	}
	return zero, false
}

func (l normalizedValueLanguage[T]) erase() (valueLanguage, bool) {
	if l.kind == normalizedValueLanguageDomain {
		return eraseDomainValueLanguage(l.domain, nil)
	}
	kind := valueLanguageKindCodec
	if l.kind == normalizedValueLanguageBuiltin {
		kind = valueLanguageKindBuiltin
	}
	parse := func(text string) conversionOutcome {
		value, err := l.parse(text)
		if err != nil {
			if l.kind == normalizedValueLanguageBuiltin {
				return rejectedConversion(err)
			}
			texts := []string{text}
			return parserFailure(err, texts)
		}
		return acceptedConversion(value)
	}
	format := func(value any) (formattedValue, bool) {
		typed, ok := erasedValue[T](value)
		if !ok {
			return formattedValue{}, false
		}
		text := l.format(typed)
		formatted := formattedValue{
			text: text,
		}
		return formatted, true
	}
	snapshotValue := func(value any) (any, bool) {
		typed, ok := erasedValue[T](value)
		if !ok {
			return nil, false
		}
		owned := l.snapshot(typed)
		return owned, true
	}
	erased := acceptValueLanguage(kind, l.name, parse, format, snapshotValue)
	return erased, true
}

func (l normalizedValueLanguage[T]) scalarDefinition() (destinationDefinition, bool, []authoringDomainUse) {
	erased, complete := l.erase()
	if !complete {
		return destinationDefinition{}, false, nil
	}

	var uses []authoringDomainUse
	if l.kind == normalizedValueLanguageDomain {
		use := authoringDomainUse{
			state: l.domain,
			kind:  ValueDomainUseDestination,
		}
		uses = []authoringDomainUse{use}
	}

	valueType := erased.valueType()
	payload := scalarDestinationPayload{
		language: erased,
	}
	definition := destinationDefinition{
		payload:   payload,
		valueType: valueType,
		snapshot:  erased.Snapshot,
	}

	return definition, true, uses
}

func (l normalizedValueLanguage[T]) sequenceDefinition() (destinationDefinition, bool, []authoringDomainUse) {
	erased, complete := l.erase()
	if !complete {
		return destinationDefinition{}, false, nil
	}
	var uses []authoringDomainUse
	if l.kind == normalizedValueLanguageDomain {
		use := authoringDomainUse{
			state: l.domain,
			kind:  ValueDomainUseSequenceElement,
		}
		uses = []authoringDomainUse{use}
	}
	assembleSequence := func(values []any) (any, bool) {
		result := make([]T, len(values))
		for i, value := range values {
			typed, ok := erasedValue[T](value)
			if !ok {
				return nil, false
			}
			result[i] = typed
		}
		return result, true
	}
	splitSequence := func(value any) ([]any, bool) {
		typed, ok := value.([]T)
		if !ok {
			return nil, false
		}
		if len(typed) == 0 {
			return nil, true
		}
		result := make([]any, len(typed))
		for i := range typed {
			result[i] = typed[i]
		}
		return result, true
	}
	snapshotValue := func(value any) (any, bool) {
		typed, ok := value.([]T)
		if !ok {
			return nil, false
		}
		result := make([]T, len(typed))
		for i := range typed {
			result[i] = l.snapshot(typed[i])
		}
		return result, true
	}
	payload := sequenceDestinationPayload{
		language: erased,
		pack:     assembleSequence,
		unpack:   splitSequence,
	}
	valueType := acceptValueType(ValueKindSequence, "")
	definition := destinationDefinition{
		payload:   payload,
		valueType: valueType,
		snapshot:  snapshotValue,
	}
	return definition, true, uses
}

func (l KeyValueLanguage[K, V]) definition() (destinationDefinition, bool, []authoringDomainUse) {
	if l.state == nil {
		return destinationDefinition{}, false, nil
	}
	if !l.state.valid {
		return destinationDefinition{}, false, nil
	}
	key, ok := l.state.key.(ValueLanguage[K])
	if !ok {
		return destinationDefinition{}, false, nil
	}
	value, ok := l.state.value.(ValueLanguage[V])
	if !ok {
		return destinationDefinition{}, false, nil
	}
	keyNormalized, err := normalizeValueLanguage(key)
	if err != nil {
		return destinationDefinition{}, false, nil
	}
	valueNormalized, err := normalizeValueLanguage(value)
	if err != nil {
		return destinationDefinition{}, false, nil
	}
	keyErased, keyComplete := keyNormalized.erase()
	valueErased, valueComplete := valueNormalized.erase()
	if !keyComplete {
		return destinationDefinition{}, false, nil
	}
	if !valueComplete {
		return destinationDefinition{}, false, nil
	}
	if l.state.separator == "" {
		panic("semantic: invalid keyed value language")
	}
	keyed := keyedValueLanguage{
		key:       keyErased,
		value:     valueErased,
		separator: l.state.separator,
	}
	if l.state.keyOnly {
		keyOnly, ok := erasedValue[V](l.state.keyOnlyValue)
		if !ok {
			return destinationDefinition{}, false, nil
		}
		keyed.keyOnly = true
		keyed.keyOnlyValue = keyOnly
	}
	uses := make([]authoringDomainUse, 0, keyedDestinationDomainUseCapacity)
	if keyNormalized.kind == normalizedValueLanguageDomain {
		use := authoringDomainUse{
			state: keyNormalized.domain,
			kind:  ValueDomainUseMapKey,
		}
		uses = append(uses, use)
	}
	if valueNormalized.kind == normalizedValueLanguageDomain {
		use := authoringDomainUse{
			state: valueNormalized.domain,
			kind:  ValueDomainUseMapValue,
		}
		uses = append(uses, use)
	}
	snapshotValue := func(value any) (any, bool) {
		typed, ok := value.(map[K]V)
		if !ok {
			return nil, false
		}
		result := make(map[K]V, len(typed))
		for key, item := range typed {
			snapshotKey := keyNormalized.snapshot(key)
			snapshotItem := valueNormalized.snapshot(item)
			result[snapshotKey] = snapshotItem
		}
		return result, true
	}
	assembleMap := func(entries []keyedValueEntry) (any, bool) {
		result := make(map[K]V, len(entries))
		for _, entry := range entries {
			key, ok := erasedValue[K](entry.Key)
			if !ok {
				return nil, false
			}
			item, ok := erasedValue[V](entry.Value)
			if !ok {
				return nil, false
			}
			result[key] = item
		}
		return result, true
	}
	splitMap := func(value any) ([]keyedValueEntry, bool) {
		typed, ok := value.(map[K]V)
		if !ok {
			return nil, false
		}
		entries := make([]keyedValueEntry, 0, len(typed))
		for key, item := range typed {
			entry := keyedValueEntry{
				Key:   key,
				Value: item,
			}
			entries = append(entries, entry)
		}
		return entries, true
	}
	sameKey := func(left, right any) bool {
		leftKey, leftOK := erasedValue[K](left)
		rightKey, rightOK := erasedValue[K](right)
		if !leftOK {
			return false
		}
		if !rightOK {
			return false
		}
		return leftKey == rightKey
	}
	payload := keyedDestinationPayload{
		language: keyed,
		pack:     assembleMap,
		unpack:   splitMap,
		equal:    sameKey,
	}
	valueType := acceptValueType(ValueKindKeyed, "")
	definition := destinationDefinition{
		payload:   payload,
		valueType: valueType,
		snapshot:  snapshotValue,
	}
	return definition, true, uses
}

func eraseNormalizedTokenLanguage[T any](language normalizedTokenLanguage[T]) tokenLanguage {
	parse := func(ctx context.Context, tokens []string) conversionOutcome {
		owned := append([]string(nil), tokens...)
		value, err := language.parse(ctx, owned)
		if err != nil {
			return parserFailure(err, tokens)
		}

		format := func() []string {
			return language.format(value)
		}

		return acceptedTokenConversion(value, format)
	}

	erased := compileTokenLanguage(language.name, parse)
	return erased
}

type normalizedTokenLanguage[T any] struct {
	name   string
	count  CountRange
	syntax []string
	parse  func(context.Context, []string) (T, error)
	format func(T) []string
}

func (l normalizedTokenLanguage[T]) tokenLanguageSyntax() []string {
	return append([]string(nil), l.syntax...)
}

func (l normalizedTokenLanguage[T]) erasedTokenLanguage() tokenLanguage {
	return eraseNormalizedTokenLanguage(l)
}

func eraseTokenLanguageAny(raw any) (tokenLanguage, []string, bool) {
	language, ok := raw.(interface {
		erasedTokenLanguage() tokenLanguage
		tokenLanguageSyntax() []string
	})
	if !ok {
		return tokenLanguage{}, nil, false
	}
	erased := language.erasedTokenLanguage()
	return erased, language.tokenLanguageSyntax(), true
}

func normalizeTokenLanguage[T any](language TokenLanguage[T]) (normalizedTokenLanguage[T], error) {
	if language.Name == "" {
		return normalizedTokenLanguage[T]{}, errInvalidTokenLanguage
	}
	if !language.Count.valid {
		return normalizedTokenLanguage[T]{}, errInvalidTokenLanguage
	}
	if language.Count.minimum < 1 {
		return normalizedTokenLanguage[T]{}, errInvalidTokenLanguage
	}
	if language.Parse == nil {
		return normalizedTokenLanguage[T]{}, errInvalidTokenLanguage
	}
	if language.Format == nil {
		return normalizedTokenLanguage[T]{}, errInvalidTokenLanguage
	}
	result := normalizedTokenLanguage[T]{
		name:   language.Name,
		count:  language.Count,
		syntax: append([]string(nil), language.Syntax...),
		parse:  language.Parse,
		format: language.Format,
	}
	return result, nil
}

type conversionOutcomeKind uint8

const (
	conversionOutcomeInvalid conversionOutcomeKind = iota
	conversionOutcomeAccepted
	conversionOutcomeRejected
	conversionOutcomeFailed
)

type conversionOutcome struct {
	// Bind the authored position only after a potentially shared conversion.
	domainMatch         domainEntryMatch
	kind                conversionOutcomeKind
	value               any
	err                 error
	rejections          []InputRejection
	tokenRepresentation func() []string
}

func acceptedConversion(value any) conversionOutcome {
	snapshotValue := snapshotMutableValue(value)
	outcome := conversionOutcome{
		kind:  conversionOutcomeAccepted,
		value: snapshotValue,
	}
	return outcome
}

func acceptedTokenConversion(value any, format func() []string) conversionOutcome {
	if format == nil {
		panic("semantic: nil token formatter")
	}
	capture := func() []string {
		formatted := format()
		return append([]string(nil), formatted...)
	}
	settle := sync.OnceValue(capture)
	snapshotValue := snapshotMutableValue(value)
	result := conversionOutcome{
		kind:                conversionOutcomeAccepted,
		value:               snapshotValue,
		tokenRepresentation: settle,
	}

	return result
}

func rejectedConversion(err error) conversionOutcome {
	if err == nil {
		panic("semantic: nil conversion rejection")
	}
	failure := &inputRejectionError{
		cause: err,
	}
	outcome := conversionOutcome{
		kind: conversionOutcomeRejected,
		err:  failure,
	}
	return outcome
}

func failedConversion(err error) conversionOutcome {
	if err == nil {
		panic("semantic: nil conversion failure")
	}
	outcome := conversionOutcome{
		kind: conversionOutcomeFailed,
		err:  err,
	}
	return outcome
}

func (o conversionOutcome) Value() (any, bool) {
	if o.kind != conversionOutcomeAccepted {
		return nil, false
	}
	return snapshotMutableValue(o.value), true
}

// Preserve the exact conversion address with the failure across settlement.
// Lifecycle binding can copy the rejection carrier without changing its key.
func (o conversionOutcome) withFailureKey(key conversionKey) conversionOutcome {
	switch err := o.err.(type) { //nolint:errorlint // Exact conversion-owned carriers.
	case inputParserFailureError:
		err.key = &key
		o.err = err
	case *inputRejectionError:
		owned := *err
		owned.key = &key
		o.err = &owned
	}
	return o
}

func (o conversionOutcome) Clone() conversionOutcome {
	o.value = snapshotMutableValue(o.value)
	return o
}

// TokenRepresentation returns the canonical token spelling bound to the exact
// accepted typed TokenLanguage result. Count belongs to the owning grammar
// declaration, so callers supply that one structural authority for validation.
func (o conversionOutcome) TokenRepresentation(count semanticCountRange) ([]string, bool, error) {
	if o.kind != conversionOutcomeAccepted || o.tokenRepresentation == nil {
		return nil, false, nil
	}
	tokenSpelling := o.tokenRepresentation()
	tokens := append([]string(nil), tokenSpelling...)
	if !count.valid() {
		return nil, true, errInvalidValueLanguageInput
	}
	if len(tokens) < count.minimum {
		return nil, true, errInvalidValueLanguageInput
	}
	if maximum, bounded := count.Maximum(); bounded && len(tokens) > maximum {
		return nil, true, errInvalidValueLanguageInput
	}
	return tokens, true, nil
}

// tokenLanguage is the immutable erased runtime form of one typed bounded
// token-language declaration. Structural cardinality remains on the owning
// FlagGrammar or ArgumentTermGrammar; this carrier owns executable conversion.
type tokenLanguage struct {
	*tokenLanguageExecutable
}

type tokenLanguageExecutable struct {
	name     string
	evaluate func(context.Context, []string) conversionOutcome
}

func compileTokenLanguage(name string, evaluate func(context.Context, []string) conversionOutcome) tokenLanguage {
	language := tokenLanguage{
		tokenLanguageExecutable: &tokenLanguageExecutable{
			name:     name,
			evaluate: evaluate,
		},
	}
	return language
}

func (*tokenLanguageExecutable) conversionExecutable() {}

func (l tokenLanguage) Valid() bool { return l.tokenLanguageExecutable != nil }

func (l tokenLanguage) Name() string {
	if !l.Valid() {
		return ""
	}
	return l.name
}
