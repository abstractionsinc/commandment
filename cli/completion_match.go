package cli

import (
	"cmp"
	"iter"
	"slices"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const beyondOneEdit = 2

type matchUnit struct {
	key   int64
	start int
	end   int
}

type completionMatcher struct {
	mode             CompletionMatchMode
	caseMode         CompletionCaseMode
	ignoreDiacritics bool
	fields           []CompletionMatchField
	matchRanges      bool
	acceptAll        bool
	rejectAll        bool
	queryKeys        []int64
	substringFailure []int
}

type matchScratch struct {
	units  []matchUnit
	misses []string
}

func prepareMatcher(input completionInput, query string) completionMatcher {
	caseMode := matchCase(input.client.Match.Case, query)
	matcher := completionMatcher{
		mode:             input.client.Match.Mode,
		caseMode:         caseMode,
		ignoreDiacritics: input.client.Match.IgnoreDiacritics,
		fields:           append([]CompletionMatchField(nil), input.client.Match.Fields...),
		matchRanges:      input.client.Capabilities.MatchRanges,
	}
	if query == "" || matcher.mode == CompletionMatchModeUnfiltered {
		matcher.acceptAll = true
		return matcher
	}
	queryUnits := matcher.units(query, nil)
	if len(queryUnits) == 0 {
		matcher.rejectAll = true
		return matcher
	}
	matcher.queryKeys = make([]int64, len(queryUnits))
	for i := range queryUnits {
		matcher.queryKeys[i] = queryUnits[i].key
	}
	if matcher.mode == CompletionMatchModeSubstring || matcher.mode == CompletionMatchModeFuzzy ||
		matcher.mode == CompletionMatchModeApproximate {
		matcher.substringFailure = substringTable(matcher.queryKeys)
	}
	return matcher
}

func (m completionMatcher) matchCandidate(candidate CompletionCandidate, scratch *matchScratch) (CompletionMatch, bool) {
	if m.acceptAll {
		return CompletionMatch{}, true
	}
	if m.rejectAll {
		return CompletionMatch{}, false
	}
	if scratch == nil {
		scratch = &matchScratch{}
	}
	clear(scratch.misses)
	scratch.misses = scratch.misses[:0]

	matchField := func(field CompletionMatchField, index int, text string) (CompletionMatch, bool) {
		if slices.Contains(scratch.misses, text) {
			return CompletionMatch{}, false
		}
		scratch.units = m.units(text, scratch.units)
		kind, start, end, edits, ok := m.matchUnits(scratch.units)
		if !ok {
			scratch.misses = append(scratch.misses, text)
			return CompletionMatch{}, false
		}
		match := CompletionMatch{
			Kind:       kind,
			Field:      field,
			FieldIndex: index,
			Edits:      edits,
		}
		if m.matchRanges {
			if kind == CompletionMatchKindFuzzy {
				positions := make([]int, 0, len(m.queryKeys))
				sequence := m.subsequence(scratch.units)
				positions = slices.AppendSeq(positions, sequence)
				if len(positions) == len(m.queryKeys) {
					match.Ranges = positionRanges(scratch.units, positions)
				}
			} else {
				match.Ranges = windowRanges(scratch.units, start, end, text)
			}
		}
		return match, true
	}

	fields := m.fields
	if len(fields) == 0 {
		fields = []CompletionMatchField{
			CompletionMatchFieldValue,
			CompletionMatchFieldDisplayText,
			CompletionMatchFieldSearchTerm,
		}
	}
	for _, field := range fields {
		switch field {
		case CompletionMatchFieldValue:
			if match, ok := matchField(field, 0, candidate.Value); ok {
				return match, true
			}
		case CompletionMatchFieldDisplayText:
			if match, ok := matchField(field, 0, candidate.DisplayText); ok {
				return match, true
			}
		case CompletionMatchFieldSearchTerm:
			for index, term := range candidate.SearchTerms {
				if match, ok := matchField(field, index, term); ok {
					return match, true
				}
			}
		case CompletionMatchFieldDescription:
			if match, ok := matchField(field, 0, candidate.Description); ok {
				return match, true
			}
		case CompletionMatchFieldDetail:
			if match, ok := matchField(field, 0, candidate.Detail); ok {
				return match, true
			}
		case CompletionMatchFieldUnknown:
		}
	}
	return CompletionMatch{}, false
}

func (m completionMatcher) matchUnits(candidate []matchUnit) (CompletionMatchKind, int, int, int, bool) {
	query := m.queryKeys
	prefix := m.prefix(candidate)
	if prefix && len(candidate) == len(query) {
		return CompletionMatchKindExact, 0, len(candidate), 0, true
	}
	if m.mode == CompletionMatchModeExact {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	if prefix {
		return CompletionMatchKindPrefix, 0, len(query), 0, true
	}
	if m.mode == CompletionMatchModePrefix {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	if start, ok := m.substring(candidate); ok {
		end := start + len(query)
		return CompletionMatchKindSubstring, start, end, 0, true
	}
	if m.mode == CompletionMatchModeSubstring {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	var matched int
	for range m.subsequence(candidate) {
		matched++
	}
	if matched == len(query) {
		return CompletionMatchKindFuzzy, 0, 0, 0, true
	}
	if m.mode == CompletionMatchModeFuzzy {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	if m.mode != CompletionMatchModeApproximate {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	start, end, edits, ok := m.approximate(candidate)
	if !ok {
		return CompletionMatchKindUnknown, 0, 0, 0, false
	}
	return CompletionMatchKindApproximate, start, end, edits, true
}

func matchCase(mode CompletionCaseMode, query string) CompletionCaseMode {
	if mode != CompletionCaseSmart {
		return mode
	}
	for len(query) != 0 {
		r, size := utf8.DecodeRuneInString(query)
		if r == utf8.RuneError && size == 1 {
			query = query[1:]
			continue
		}
		if unicode.IsUpper(r) || unicode.Is(unicode.Other_Uppercase, r) {
			return CompletionCaseSensitive
		}
		query = query[size:]
	}
	return CompletionCaseInsensitive
}

func (m completionMatcher) units(text string, storage []matchUnit) []matchUnit {
	units := storage[:0]
	for offset := 0; offset < len(text); {
		r, size := utf8.DecodeRuneInString(text[offset:])
		if r == utf8.RuneError && size == 1 {
			unit := matchUnit{
				key:   int64(utf8.MaxRune) + 1 + int64(text[offset]),
				start: offset,
				end:   offset + 1,
			}
			units = append(units, unit)
			offset++
			continue
		}
		start, end := offset, offset+size
		decomposed := string(r)
		if m.ignoreDiacritics {
			decomposed = norm.NFD.String(decomposed)
		}
		for _, unitRune := range decomposed {
			if m.ignoreDiacritics && unicode.Is(unicode.Properties["Diacritic"], unitRune) {
				continue
			}
			if m.caseMode == CompletionCaseInsensitive {
				unitRune = foldRune(unitRune)
			}
			unit := matchUnit{
				key:   int64(unitRune),
				start: start,
				end:   end,
			}
			units = append(units, unit)
		}
		offset = end
	}
	return units
}

func foldRune(r rune) rune {
	best := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		if next < best {
			best = next
		}
	}
	return best
}

func (m completionMatcher) prefix(candidate []matchUnit) bool {
	query := m.queryKeys
	if len(query) > len(candidate) {
		return false
	}
	for i := range query {
		if candidate[i].key != query[i] {
			return false
		}
	}
	return true
}

func substringTable(query []int64) []int {
	failure := make([]int, len(query))
	for i, matched := 1, 0; i < len(query); {
		if query[i] == query[matched] {
			matched++
			failure[i] = matched
			i++
			continue
		}
		if matched != 0 {
			matched = failure[matched-1]
			continue
		}
		i++
	}
	return failure
}

func (m completionMatcher) substring(candidate []matchUnit) (int, bool) {
	query := m.queryKeys
	failure := m.substringFailure
	if len(query) == 0 {
		return 0, true
	}
	if len(query) > len(candidate) {
		return 0, false
	}
	for i, matched := 0, 0; i < len(candidate); {
		if candidate[i].key == query[matched] {
			i++
			matched++
			if matched == len(query) {
				start := i - matched
				return start, true
			}
			continue
		}
		if matched != 0 {
			matched = failure[matched-1]
			continue
		}
		i++
	}
	return 0, false
}

func (m completionMatcher) subsequence(candidate []matchUnit) iter.Seq[int] {
	return func(yield func(int) bool) {
		var at int
		for _, wanted := range m.queryKeys {
			for at < len(candidate) && candidate[at].key != wanted {
				at++
			}
			if at == len(candidate) || !yield(at) {
				return
			}
			at++
		}
	}
}

func (m completionMatcher) approximate(candidate []matchUnit) (int, int, int, bool) {
	query := m.queryKeys
	minLength := max(len(query)-1, 0)
	maxLength := len(query) + 1
	for start := 0; start <= len(candidate); start++ {
		for length := minLength; length <= maxLength; length++ {
			end := start + length
			if end > len(candidate) {
				continue
			}
			edits := oneEditDistance(query, candidate[start:end])
			if edits == 1 {
				return start, end, edits, true
			}
		}
	}
	return 0, 0, beyondOneEdit, false
}

func oneEditDistance(left []int64, right []matchUnit) int {
	delta := len(left) - len(right)
	if delta > 1 || delta < -1 {
		return beyondOneEdit
	}
	if delta == 0 {
		return equalLengthDistance(left, right)
	}
	if delta == 1 {
		return deletionDistance(left, right)
	}
	// A shorter candidate is rejected by the approximate-window planner;
	// a one-unit insertion is already the fuzzy class.
	return beyondOneEdit
}

func equalLengthDistance(left []int64, right []matchUnit) int {
	first := -1
	for i := range left {
		if left[i] == right[i].key {
			continue
		}
		if first < 0 {
			first = i
			continue
		}
		if i == first+1 && left[first] == right[i].key && left[i] == right[first].key {
			for j := i + 1; j < len(left); j++ {
				if left[j] != right[j].key {
					return beyondOneEdit
				}
			}
			return 1
		}
		return beyondOneEdit
	}
	if first < 0 {
		return 0
	}
	return 1
}

func deletionDistance(left []int64, right []matchUnit) int {
	li, ri, edits := 0, 0, 0
	for li < len(left) && ri < len(right) {
		if left[li] == right[ri].key {
			li++
			ri++
			continue
		}
		edits++
		if edits > 1 {
			return beyondOneEdit
		}
		li++
	}
	if li < len(left) {
		edits++
	}
	if edits == 1 {
		return 1
	}
	return beyondOneEdit
}

func positionRanges(units []matchUnit, positions []int) []CompletionRange {
	if len(positions) == 0 {
		return nil
	}
	ranges := make([]CompletionRange, 0, len(positions))
	for _, position := range positions {
		if position < 0 || position >= len(units) {
			continue
		}
		matchRange := CompletionRange{
			Start: units[position].start,
			End:   units[position].end,
		}
		ranges = appendMatchRange(ranges, matchRange)
	}
	return ranges
}

func windowRanges(units []matchUnit, start, end int, text string) []CompletionRange {
	if start < 0 || end < start || end > len(units) {
		return nil
	}
	if start == end {
		byteOffset := len(text)
		if start < len(units) {
			byteOffset = units[start].start
		}
		rangeAtCursor := CompletionRange{
			Start: byteOffset,
			End:   byteOffset,
		}
		return []CompletionRange{rangeAtCursor}
	}
	ranges := make([]CompletionRange, 0, end-start)
	for i := start; i < end; i++ {
		matchRange := CompletionRange{
			Start: units[i].start,
			End:   units[i].end,
		}
		ranges = appendMatchRange(ranges, matchRange)
	}
	return ranges
}

func appendMatchRange(ranges []CompletionRange, next CompletionRange) []CompletionRange {
	if len(ranges) != 0 && ranges[len(ranges)-1].End >= next.Start {
		if next.End > ranges[len(ranges)-1].End {
			ranges[len(ranges)-1].End = next.End
		}
		return ranges
	}
	return append(ranges, next)
}

// completionRank is transient ordering evidence, not an artifact field.
type completionRank struct {
	index    int
	priority int
	text     string
	value    string
}

func rankCompletionItem(item CompletionItem, index int) completionRank {
	text := cmp.Or(item.SortText, item.Value)
	rank := completionRank{
		index:    index,
		priority: item.Priority,
		text:     text,
		value:    item.Value,
	}
	return rank
}

func (r completionRank) compare(other completionRank, mode CompletionRankingMode) int {
	switch mode {
	case CompletionRankingModeRelevance:
		if order := cmp.Compare(other.priority, r.priority); order != 0 {
			return order
		}
	case CompletionRankingModeLexical:
	default:
		return cmp.Compare(r.index, other.index)
	}
	if order := cmp.Compare(r.text, other.text); order != 0 {
		return order
	}
	if order := cmp.Compare(r.value, other.value); order != 0 {
		return order
	}
	return cmp.Compare(r.index, other.index)
}

func rankCompletionItems(items []CompletionItem, mode CompletionRankingMode) {
	if mode != CompletionRankingModeRelevance && mode != CompletionRankingModeLexical {
		return
	}
	if len(items) <= 1 {
		return
	}
	ranks := make([]completionRank, len(items))
	for i, item := range items {
		ranks[i] = rankCompletionItem(item, i)
	}
	compare := func(a, b completionRank) int { return a.compare(b, mode) }
	slices.SortFunc(ranks, compare)
	// The sorted ranks map each output position to its original input. Move
	// each cycle once and mark its visited positions with identity indexes.
	for i := range ranks {
		if ranks[i].index == i {
			continue
		}
		saved := items[i]
		current := i
		for {
			next := ranks[current].index
			ranks[current].index = current
			if next == i {
				items[current] = saved
				break
			}
			items[current] = items[next]
			current = next
		}
	}
}

func topCompletionItems(items []CompletionItem, mode CompletionRankingMode, limit int) []CompletionItem {
	if limit <= 0 || limit >= len(items) {
		result := append([]CompletionItem(nil), items...)
		rankCompletionItems(result, mode)
		return result
	}
	heap := make([]completionRank, 0, limit)
	compare := func(a, b completionRank) int { return a.compare(b, mode) }
	for i, item := range items {
		rank := rankCompletionItem(item, i)
		if len(heap) < limit {
			heap = append(heap, rank)
			for child := len(heap) - 1; child > 0; {
				const heapArity = 2
				parent := (child - 1) / heapArity
				if compare(heap[parent], heap[child]) >= 0 {
					break
				}
				heap[parent], heap[child] = heap[child], heap[parent]
				child = parent
			}
			continue
		}
		if compare(rank, heap[0]) >= 0 {
			continue
		}
		heap[0] = rank
		siftCompletionRanks(heap, compare)
	}
	slices.SortFunc(heap, compare)
	result := make([]CompletionItem, len(heap))
	for i, rank := range heap {
		result[i] = items[rank.index]
	}
	return result
}

func siftCompletionRanks(heap []completionRank, compare func(completionRank, completionRank) int) {
	const heapArity = 2
	parent := 0
	for {
		left := parent*heapArity + 1
		if left >= len(heap) {
			return
		}
		worst := left
		right := left + 1
		if right < len(heap) && compare(heap[left], heap[right]) < 0 {
			worst = right
		}
		if compare(heap[parent], heap[worst]) >= 0 {
			return
		}
		heap[parent], heap[worst] = heap[worst], heap[parent]
		parent = worst
	}
}
