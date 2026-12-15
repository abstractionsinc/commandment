package cli

import "slices"

// InputRejectionCode is an application-defined machine classification for parser
// rejection. Valid codes are nonempty lowercase kebab-case strings.
type InputRejectionCode string

// InputRejection is a structured parser rejection returned by an application input parser.
// Construct it with Rejection.Message. Invalid option combinations produce the zero/invalid
// value, which the Commandment treats as malformed parser output.
//
//nolint:errname // Current canonical public API fixes InputRejection; rename only with synchronized API authority.
type InputRejection struct {
	code      InputRejectionCode
	message   string
	sensitive bool

	rangeValue   inputRejectionRange
	rangePresent bool
	expected     []string
	suggestions  []string
	replacement  []string
	replaceSet   bool
	hint         string
	hintSet      bool
	valid        bool
}

type inputRejectionRange struct {
	firstToken int
	firstByte  int
	lastToken  int
	lastByte   int
}

// Error returns source-oriented parser rejection text. Sensitive rejections return only a safe
// generic message; locale-aware presentation is resolved later by the owning Commandment
// operation.
func (r InputRejection) Error() string {
	if r.sensitive {
		return "cli: input rejected"
	}
	return r.message
}

type rejectionOptionKind uint8

const (
	rejectionOptionUnknown rejectionOptionKind = iota
	rejectionOptionRange
	rejectionOptionExpected
	rejectionOptionSuggest
	rejectionOptionReplacement
	rejectionOptionHint
	rejectionOptionSensitive
)

type rejectionOption struct {
	kind       rejectionOptionKind
	inputRange inputRejectionRange
	values     []string
	text       string
}

// rejectionConstructors is the namespace behind Rejection. Its methods construct the
// validated, immutable option values accepted by Message.
type rejectionConstructors struct{}

// Rejection exposes constructors for structured InputRejection values and options.
var Rejection rejectionConstructors

// Message constructs an InputRejection with code, source message, and options. A
// malformed code, duplicate/incompatible option, empty nonsensitive message, or
// replacement without a range yields the zero/invalid rejection.
func (rejectionConstructors) Message(code InputRejectionCode, message string, options ...rejectionOption) InputRejection {
	valid := code.valid()
	rejection := InputRejection{
		code:    code,
		message: message,
		valid:   valid,
	}
	if !rejection.valid {
		return InputRejection{}
	}

	for _, option := range options {
		switch option.kind {
		case rejectionOptionRange:
			if rejection.rangePresent {
				return InputRejection{}
			}
			if !validInputRejectionRange(option.inputRange) {
				return InputRejection{}
			}
			rejection.rangeValue = option.inputRange
			rejection.rangePresent = true
		case rejectionOptionExpected:
			if hasExactDuplicate(option.values) {
				return InputRejection{}
			}
			for _, existing := range rejection.expected {
				if slices.Contains(option.values, existing) {
					return InputRejection{}
				}
			}
			rejection.expected = append(rejection.expected, option.values...)
		case rejectionOptionSuggest:
			if hasExactDuplicate(option.values) {
				return InputRejection{}
			}
			for _, existing := range rejection.suggestions {
				if slices.Contains(option.values, existing) {
					return InputRejection{}
				}
			}
			rejection.suggestions = append(rejection.suggestions, option.values...)
		case rejectionOptionReplacement:
			if rejection.replaceSet {
				return InputRejection{}
			}
			rejection.replacement = append([]string(nil), option.values...)
			rejection.replaceSet = true
		case rejectionOptionHint:
			if rejection.hintSet {
				return InputRejection{}
			}
			if option.text == "" {
				return InputRejection{}
			}
			rejection.hint = option.text
			rejection.hintSet = true
		case rejectionOptionSensitive:
			if rejection.sensitive {
				return InputRejection{}
			}
			rejection.sensitive = true
		default:
			return InputRejection{}
		}
	}
	if rejection.replaceSet && !rejection.rangePresent {
		return InputRejection{}
	}
	if !rejection.sensitive && rejection.message == "" {
		return InputRejection{}
	}
	return rejection
}

// At attaches a half-open byte range [start, end) within one rejected token.
func (rejectionConstructors) At(token, start, end int) rejectionOption {
	inputRange := inputRejectionRange{
		firstToken: token,
		firstByte:  start,
		lastToken:  token,
		lastByte:   end,
	}
	option := rejectionOption{
		kind:       rejectionOptionRange,
		inputRange: inputRange,
	}
	return option
}

// Across attaches an ordered parser-local range that may span tokens. Token indexes
// and byte offsets are zero-based, and the ending byte offset is exclusive.
func (rejectionConstructors) Across(firstToken, firstByte, lastToken, lastByte int) rejectionOption {
	inputRange := inputRejectionRange{
		firstToken: firstToken,
		firstByte:  firstByte,
		lastToken:  lastToken,
		lastByte:   lastByte,
	}
	option := rejectionOption{
		kind:       rejectionOptionRange,
		inputRange: inputRange,
	}
	return option
}

// Expected records distinct values that would have satisfied the parser.
func (rejectionConstructors) Expected(values ...string) rejectionOption {
	option := rejectionOption{
		kind:   rejectionOptionExpected,
		values: append([]string(nil), values...),
	}
	return option
}

// Suggest records distinct alternative values suitable for presentation.
func (rejectionConstructors) Suggest(values ...string) rejectionOption {
	option := rejectionOption{
		kind:   rejectionOptionSuggest,
		values: append([]string(nil), values...),
	}
	return option
}

// ReplaceWith records replacement tokens for the rejection range. It is valid only
// when Message also receives At or Across.
func (rejectionConstructors) ReplaceWith(tokens ...string) rejectionOption {
	option := rejectionOption{
		kind:   rejectionOptionReplacement,
		values: append([]string(nil), tokens...),
	}
	return option
}

// Hint attaches one nonempty human-facing hint to the rejection.
func (rejectionConstructors) Hint(text string) rejectionOption {
	option := rejectionOption{
		kind: rejectionOptionHint,
		text: text,
	}
	return option
}

// Sensitive marks rejection presentation as protected. The Commandment substitutes safe
// presentation and excludes sensitive rejection message/hint text from localization lookup and
// audit surfaces.
func (rejectionConstructors) Sensitive() rejectionOption {
	option := rejectionOption{
		kind: rejectionOptionSensitive,
	}
	return option
}

func validInputRejectionRange(value inputRejectionRange) bool {
	if value.firstToken < 0 || value.lastToken < value.firstToken {
		return false
	}
	if value.firstByte < 0 {
		return false
	}
	if value.lastByte < 0 {
		return false
	}
	return value.firstToken != value.lastToken || value.firstByte <= value.lastByte
}

func hasExactDuplicate(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			return true
		}
		seen[value] = struct{}{}
	}
	return false
}

func (k InputRejectionCode) valid() bool {
	text := string(k)
	if text == "" {
		return false
	}
	segmentStart := true
	for i := range len(text) {
		c := text[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			segmentStart = false
		case c == '-':
			if segmentStart || i == len(text)-1 {
				return false
			}
			segmentStart = true
		default:
			return false
		}
	}
	return !segmentStart
}

func validInputRejectionForTokens(rejection InputRejection, tokens []string) bool {
	if !rejection.valid {
		return false
	}
	if rejection.rangePresent {
		rangeValue := rejection.rangeValue
		if rangeValue.firstToken >= len(tokens) || rangeValue.lastToken >= len(tokens) {
			return false
		}
		if rangeValue.firstByte > len(tokens[rangeValue.firstToken]) {
			return false
		}
		if rangeValue.lastByte > len(tokens[rangeValue.lastToken]) {
			return false
		}
	}
	return true
}

// inputRejectionLeaves proves purity, not the presence of a rejection. Each
// cursor borrows an aggregate's children and admits one occurrence at a time.
// A nil or empty wrapper is malformed even at the allowance boundary.
func inputRejectionLeaves(err error, tokens []string) ([]InputRejection, bool) {
	const maximumRejectionOccurrences = 4096
	if err == nil {
		return nil, false
	}
	type childCursor struct {
		children []error
		next     int
	}
	var pending []childCursor
	var leaves []InputRejection
	current := err
	for visited := 0; ; visited++ {
		if current == nil || visited == maximumRejectionOccurrences {
			return nil, false
		}
		switch value := current.(type) { //nolint:errorlint // Exact structural proof, not matching.
		case interface{ Unwrap() []error }:
			if visited+1 == maximumRejectionOccurrences {
				return nil, false
			}
			children := value.Unwrap()
			if len(children) == 0 {
				return nil, false
			}
			if len(children) > 1 {
				pending = append(pending, childCursor{
					children: children,
					next:     1,
				})
			}
			current = children[0]
			continue
		case interface{ Unwrap() error }:
			if visited+1 == maximumRejectionOccurrences {
				return nil, false
			}
			current = value.Unwrap()
			continue
		}

		var rejection InputRejection
		switch value := current.(type) { //nolint:errorlint // Only exact rejection leaves establish purity.
		case InputRejection:
			rejection = value
		case *InputRejection:
			if value == nil {
				return nil, false
			}
			rejection = *value
		default:
			return nil, false
		}
		if !validInputRejectionForTokens(rejection, tokens) {
			return nil, false
		}
		rejection.expected = slices.Clone(rejection.expected)
		rejection.suggestions = slices.Clone(rejection.suggestions)
		rejection.replacement = slices.Clone(rejection.replacement)
		leaves = append(leaves, rejection)
		if len(pending) == 0 {
			return leaves, true
		}
		cursor := &pending[len(pending)-1]
		current = cursor.children[cursor.next]
		cursor.next++
		if cursor.next == len(cursor.children) {
			pending = pending[:len(pending)-1]
		}
	}
}

// Parser-return classification retains its validated leaves. Later coordinate
// projection must not repeat the proof against an application-owned graph.
func parserFailure(err error, tokens []string) conversionOutcome {
	leaves, ok := inputRejectionLeaves(err, tokens)
	if !ok {
		return failedParserConversion(err)
	}
	outcome := rejectedConversion(err)
	outcome.rejections = leaves
	return outcome
}

// inputParserFailureError preserves an operational callback result at the
// conversion boundary, even if the application returns a previous framework
// error as its cause. It is never evidence of a structured rejection.
type inputParserFailureError struct {
	cause      error
	key        *conversionKey
	evaluation *conversionReceipt
}

func (e inputParserFailureError) Error() string { return e.cause.Error() }
func (e inputParserFailureError) Unwrap() error { return e.cause }

func failedParserConversion(err error) conversionOutcome {
	outcome := failedConversion(inputParserFailureError{
		cause: err,
	})
	return outcome
}

type normalizedInputRejection struct {
	code        InputRejectionCode
	message     string
	hint        string
	sensitive   bool
	origins     []InputOriginID
	source      InputSourceID
	input       string
	primarySpan semanticInputSpan
	primarySet  bool
	expected    []string
	suggestions []string
	spans       []semanticInputSpan
	replacement []string
	replaceSet  bool
}

type inputRejectionError struct {
	key        *conversionKey
	cause      error
	rejections []normalizedInputRejection
	domain     domainLifecycleRejection
}

func (e *inputRejectionError) Error() string { return e.cause.Error() }
func (e *inputRejectionError) Unwrap() error { return e.cause }

func normalizedInputRejections(err error) ([]normalizedInputRejection, bool) {
	normalized, ok := err.(*inputRejectionError) //nolint:errorlint // The conversion owner supplies the exact normalized result.
	if !ok {
		return nil, false
	}
	if normalized == nil {
		return nil, false
	}
	return cloneNormalizedInputRejections(normalized.rejections), len(normalized.rejections) != 0
}

func cloneNormalizedInputRejections(values []normalizedInputRejection) []normalizedInputRejection {
	result := make([]normalizedInputRejection, len(values))
	for index, value := range values {
		result[index] = value
		result[index].origins = slices.Clone(value.origins)
		result[index].expected = slices.Clone(value.expected)
		result[index].suggestions = slices.Clone(value.suggestions)
		result[index].spans = slices.Clone(value.spans)
		result[index].replacement = slices.Clone(value.replacement)
	}
	return result
}

func (b *branch) normalizeRejectedConversion(outcome conversionOutcome, tokens []string, coordinates []conversionRangeCoordinate) conversionOutcome {
	if len(outcome.rejections) == 0 {
		return outcome
	}
	leaves := outcome.rejections
	if len(tokens) != len(coordinates) {
		return failedParserConversion(outcome.err)
	}
	normalized := make([]normalizedInputRejection, len(leaves))
	for index, rejection := range leaves {
		value, valid := b.normalizeInputRejection(rejection, tokens, coordinates)
		if !valid {
			return failedParserConversion(outcome.err)
		}
		normalized[index] = value
	}
	return retainNormalizedRejections(outcome, normalized)
}

func retainNormalizedRejections(outcome conversionOutcome, normalized []normalizedInputRejection) conversionOutcome {
	rejected := outcome.err.(*inputRejectionError) //nolint:errorlint,forcetypeassert // Exact conversion-owned carrier.
	outcome.err = &inputRejectionError{
		key:        rejected.key,
		cause:      rejected.cause,
		rejections: normalized,
		domain:     rejected.domain,
	}
	outcome.rejections = nil
	return outcome
}

// attachPrimaryInputRejectionSpan projects the first token of a rejection when
// its exact physical coordinate is available.
func (b *branch) attachPrimaryInputRejectionSpan(tokens []string, coordinates []conversionRangeCoordinate, firstToken int, result *normalizedInputRejection) {
	if firstToken < 0 || firstToken >= len(tokens) {
		return
	}
	if firstToken >= len(coordinates) {
		return
	}
	coordinate := coordinates[firstToken]
	span, ok := b.normalizedInputRejectionSpan(tokens[firstToken], coordinate, 0, len(tokens[firstToken]))
	if !ok {
		if origin, present := b.originRecord(coordinate.origin); present && origin.occurrence == coordinate.occurrence {
			span, ok = origin.span, true
		}
	}
	if ok {
		result.source = span.Source
		result.primarySpan = span
		result.primarySet = true
	}
	if !result.sensitive {
		result.input = tokens[firstToken]
	}
}

func (b *branch) normalizeInputRejection(rejection InputRejection, tokens []string, coordinates []conversionRangeCoordinate) (normalizedInputRejection, bool) {
	expected := slices.Clone(rejection.expected)
	suggestions := slices.Clone(rejection.suggestions)
	replacement := slices.Clone(rejection.replacement)
	result := normalizedInputRejection{
		code:        rejection.code,
		message:     rejection.message,
		hint:        rejection.hint,
		sensitive:   rejection.sensitive,
		expected:    expected,
		suggestions: suggestions,
		replacement: replacement,
		replaceSet:  rejection.replaceSet,
	}
	for _, coordinate := range coordinates {
		if coordinate.origin.present() && b.originSensitive(coordinate.origin) {
			result.sensitive = true
			break
		}
	}
	firstToken := 0
	lastToken := len(tokens) - 1
	if rejection.rangePresent {
		firstToken = rejection.rangeValue.firstToken
		lastToken = rejection.rangeValue.lastToken
	}
	for tokenIndex := firstToken; tokenIndex <= lastToken; tokenIndex++ {
		if tokenIndex < 0 || tokenIndex >= len(tokens) {
			return normalizedInputRejection{}, false
		}
		if tokenIndex >= len(coordinates) {
			return normalizedInputRejection{}, false
		}
		coordinate := coordinates[tokenIndex]
		if coordinate.origin.present() {
			result.origins = appendUniqueOrigin(result.origins, coordinate.origin)
		}
	}
	if result.sensitive {
		result.message = ""
		result.hint = ""
		result.expected = nil
		result.suggestions = nil
		result.replacement = nil
		result.replaceSet = false
	}
	b.attachPrimaryInputRejectionSpan(tokens, coordinates, firstToken, &result)
	if !rejection.rangePresent {
		return result, true
	}

	rangeValue := rejection.rangeValue
	for tokenIndex := rangeValue.firstToken; tokenIndex <= rangeValue.lastToken; tokenIndex++ {
		coordinate := coordinates[tokenIndex]
		start, end := 0, len(tokens[tokenIndex])
		if tokenIndex == rangeValue.firstToken {
			start = rangeValue.firstByte
		}
		if tokenIndex == rangeValue.lastToken {
			end = rangeValue.lastByte
		}
		if start < 0 || end < start || end > len(tokens[tokenIndex]) {
			return normalizedInputRejection{}, false
		}
		span, ok := b.normalizedInputRejectionSpan(tokens[tokenIndex], coordinate, start, end)
		if !ok {
			// The parser-local proof is already established. An unproved physical
			// coordinate cannot revoke it or authorize a partial machine edit.
			result.spans = nil
			result.replaceSet = false
			return result, true
		}
		result.spans = append(result.spans, span)
	}
	if result.replaceSet {
		result.replaceSet = b.sourceClosedRejectionReplacement(result.spans, coordinates, rangeValue, result.replacement)
	}
	return result, true
}

func (b *branch) normalizedInputRejectionSpan(token string, coordinate conversionRangeCoordinate, start, end int) (semanticInputSpan, bool) {
	origin, ok := b.originRecord(coordinate.origin)
	if !ok {
		return semanticInputSpan{}, false
	}
	if origin.occurrence != coordinate.occurrence {
		return semanticInputSpan{}, false
	}
	if coordinate.start < 0 || coordinate.end < coordinate.start {
		return semanticInputSpan{}, false
	}
	if coordinate.end-coordinate.start != len(token) {
		return semanticInputSpan{}, false
	}
	if start < 0 || end < start || end > len(token) {
		return semanticInputSpan{}, false
	}
	if origin.decoded != nil {
		decoded := origin.decoded
		if coordinate.end > len(decoded.text) {
			return semanticInputSpan{}, false
		}
		if decoded.text[coordinate.start:coordinate.end] != token {
			return semanticInputSpan{}, false
		}
	}
	return physicalInputSpan(origin, coordinate.start+start, coordinate.start+end)
}

func attachNormalizedInputRejectionRepair(payload *payload, diagnostic *diagnostic, rejection normalizedInputRejection) {
	if payload == nil {
		return
	}
	if diagnostic == nil {
		return
	}
	if diagnostic.Sensitive {
		return
	}
	if !rejection.replaceSet {
		return
	}
	if len(rejection.spans) == 0 {
		return
	}
	spans := make([]span, len(rejection.spans))
	for index, input := range rejection.spans {
		spans[index] = span{
			Source: sourceID(input.Source.value),
			Entry:  input.Entry,
			Start: analysisPosition{
				Offset: input.Start,
			},
			End: analysisPosition{
				Offset: input.End,
			},
		}
	}
	candidate, ok := normalizedInputRejectionRepair(*payload, spans, rejection.replacement)
	if !ok {
		return
	}
	index := len(payload.Repairs)
	payload.Repairs = append(payload.Repairs, candidate)
	diagnostic.RepairIndexes = append(diagnostic.RepairIndexes, index)
}

func normalizedInputRejectionRepair(payload payload, spans []span, tokens []string) (repair, bool) {
	if len(spans) == 0 {
		return repair{}, false
	}
	firstSource := spans[0].Source
	inputSource, ok := payload.Sources[firstSource]
	if !ok {
		return repair{}, false
	}
	if inputSource.Revision == "" {
		return repair{}, false
	}
	for _, item := range spans[1:] {
		if item.Source != firstSource {
			return repair{}, false
		}
	}

	sourceRepair := repairSource{
		Source: firstSource,
	}
	switch {
	case len(spans) == 1 && inputSource.FlatText != nil:
		if len(tokens) > 1 {
			return repair{}, false
		}
		replacementToken := singleInputReplacement(tokens)
		sourceRepair.TextEdits = []textEdit{{
			Span:        spans[0],
			Replacement: replacementToken,
		}}
	case len(spans) == 1:
		item := spans[0]
		if item.Entry < 0 || item.Entry >= len(inputSource.Entries) {
			return repair{}, false
		}
		switch {
		case len(tokens) <= 1:
			replacementToken := singleInputReplacement(tokens)
			sourceRepair.TextEdits = []textEdit{{
				Span:        item,
				Replacement: replacementToken,
			}}
		case item.Start.Offset == 0 && item.End.Offset == len(inputSource.Entries[item.Entry]):
			replacementEntries := inputReplacementEntries(tokens)
			sourceRepair.EntryEdits = []entryEdit{{
				Start:   item.Entry,
				End:     item.Entry + 1,
				Entries: replacementEntries,
			}}
		default:
			return repair{}, false
		}
	default:
		start, end, ok := contiguousInputEntries(inputSource, spans)
		if !ok {
			return repair{}, false
		}
		replacementEntries := inputReplacementEntries(tokens)
		sourceRepair.EntryEdits = []entryEdit{{
			Start:   start,
			End:     end,
			Entries: replacementEntries,
		}}
	}
	result := repair{
		Title:   "replace rejected input",
		Sources: []repairSource{sourceRepair},
	}
	return result, true
}

func contiguousInputEntries(inputSource source, spans []span) (int, int, bool) {
	if inputSource.FlatText != nil {
		return 0, 0, false
	}
	if len(spans) == 0 {
		return 0, 0, false
	}
	start := spans[0].Entry
	if start < 0 {
		return 0, 0, false
	}
	for index, item := range spans {
		entry := start + index
		if item.Entry != entry {
			return 0, 0, false
		}
		if entry >= len(inputSource.Entries) {
			return 0, 0, false
		}
		if item.Start.Offset != 0 || item.End.Offset != len(inputSource.Entries[entry]) {
			return 0, 0, false
		}
	}
	end := start + len(spans)
	return start, end, true
}

func singleInputReplacement(tokens []string) replacement {
	if len(tokens) == 0 {
		return nil
	}
	part := replacementPart{
		Literal: new(tokens[0]),
	}
	return replacement{part}
}

func inputReplacementEntries(tokens []string) []replacement {
	result := make([]replacement, len(tokens))
	for index, token := range tokens {
		result[index] = replacement{{
			Literal: new(token),
		}}
	}
	return result
}
