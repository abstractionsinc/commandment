package cli

import "strings"

// inputByteMap retains copied byte runs from lexical acquisition. The first
// contiguous run needs no slice allocation; discontinuities retain raw offsets.
type inputByteRun struct {
	decoded, raw, length int
}

type inputByteMap struct {
	first            inputByteRun
	rest             []inputByteRun
	length           int
	emptyBoundary    int
	hasEmptyBoundary bool
}

func (m *inputByteMap) append(decoded, raw, length int) {
	if length == 0 {
		return
	}
	if decoded != m.length || length < 0 {
		panic("cli: invalid decoded byte run")
	}
	run := inputByteRun{
		decoded: decoded,
		raw:     raw,
		length:  length,
	}
	if m.length == 0 {
		m.first = run
	} else {
		last := &m.first
		if len(m.rest) != 0 {
			last = &m.rest[len(m.rest)-1]
		}
		if last.raw+last.length == raw {
			last.length += length
		} else {
			m.rest = append(m.rest, run)
		}
	}
	m.length += length
}

func (m *inputByteMap) rawByte(offset int) (int, bool) {
	if offset < 0 || offset >= m.length {
		return 0, false
	}
	if offset < m.first.length {
		raw := m.first.raw + offset
		return raw, true
	}
	for _, run := range m.rest {
		if offset < run.decoded+run.length {
			raw := run.raw + offset - run.decoded
			return raw, true
		}
	}
	return 0, false
}

// span returns the physical hull of a nonempty decoded interval. An empty
// interval uses the next copied byte boundary, or the recorded empty-token
// boundary. Edit authorization remains a separate lexical proof.
func (m *inputByteMap) span(start, end int) (int, int, bool) {
	if start < 0 || end < start || end > m.length {
		return 0, 0, false
	}
	if m.length == 0 {
		return m.emptyBoundary, m.emptyBoundary, m.hasEmptyBoundary
	}
	if start < end {
		first, ok := m.rawByte(start)
		last, found := m.rawByte(end - 1)
		limit := last + 1
		mapped := ok && found
		return first, limit, mapped
	}
	if start == 0 {
		first, ok := m.rawByte(0)
		return first, first, ok
	}
	previous, ok := m.rawByte(start - 1)
	if !ok {
		return 0, 0, false
	}
	if start == m.length {
		boundary := previous + 1
		return boundary, boundary, true
	}
	next, ok := m.rawByte(start)
	if !ok {
		return 0, 0, false
	}
	return next, next, true
}

type decodedInputOrigin struct {
	text  string
	skip  int
	bytes inputByteMap
}

// physicalInputSpan composes logical byte offsets with acquisition-owned
// correspondence. It does not authorize an edit or change the origin's source.
func physicalInputSpan(origin inputOriginRecord, start, end int) (semanticInputSpan, bool) {
	if start < 0 || end < start {
		return semanticInputSpan{}, false
	}
	mappedStart := origin.span.Start + start
	mappedEnd := origin.span.Start + end
	if origin.decoded != nil {
		decoded := origin.decoded
		if end > len(decoded.text) {
			return semanticInputSpan{}, false
		}
		var ok bool
		mappedStart, mappedEnd, ok = decoded.bytes.span(decoded.skip+start, decoded.skip+end)
		if !ok {
			return semanticInputSpan{}, false
		}
	}
	if mappedStart < origin.span.Start || mappedEnd > origin.span.End {
		return semanticInputSpan{}, false
	}
	result := semanticInputSpan{
		Source: origin.span.Source,
		Entry:  origin.span.Entry,
		Start:  mappedStart,
		End:    mappedEnd,
	}
	return result, true
}

// A physical span alone does not prove a replacement can be inserted into
// response syntax. Verify the edited lexeme once at normalization, using the
// actual decoder, with no loader or parser callbacks. A context-dependent
// marker, discontinuity or lexical change without proof yields no repair.
func (b *branch) sourceClosedRejectionReplacement(spans []semanticInputSpan, coordinates []conversionRangeCoordinate, selected inputRejectionRange, replacement []string) bool {
	for index := selected.firstToken; index <= selected.lastToken; index++ {
		origin, ok := b.originRecord(coordinates[index].origin)
		if !ok {
			return false
		}
		if origin.occurrence != coordinates[index].occurrence {
			return false
		}
		source, ok := b.sourceRecord(origin.span.Source)
		if !ok {
			return false
		}
		if source.Kind() != InputKindResponseFile {
			// Literal-at rewriting is not a plain argv offset. Preserve its diagnostic
			// coordinates but omit edits until the surrounding marker is proved safe.
			if origin.decoded != nil {
				return false
			}
			continue
		}
		if len(spans) != 1 {
			return false
		}
		if selected.firstToken != selected.lastToken {
			return false
		}
		if len(replacement) > 1 {
			return false
		}
		if origin.decoded == nil {
			return false
		}
		raw, ok := source.FlatText()
		if !ok {
			return false
		}
		edit := spans[0]
		if origin.span.Start < 0 || origin.span.End > len(raw) {
			return false
		}
		if edit.Start < origin.span.Start || edit.End > origin.span.End {
			return false
		}
		var substitute string
		if len(replacement) == 1 {
			substitute = replacement[0]
		}
		coordinate := coordinates[index]
		start := coordinate.start + selected.firstByte
		end := coordinate.start + selected.lastByte
		text := origin.decoded.text
		if start < 0 || end < start || end > len(text) {
			return false
		}
		expected := text[:start] + substitute + text[end:]
		edited := raw[origin.span.Start:edit.Start] + substitute + raw[edit.End:origin.span.End]
		// A BOM is legal only at the beginning of a complete source. A standalone
		// lexeme decode must not mistake an embedded BOM for a valid source prefix.
		if strings.Contains(edited, "\ufeff") {
			return false
		}
		lexemes, err := decodeResponseFile([]byte(edited))
		if err != nil {
			return false
		}
		if len(lexemes) != 1 {
			return false
		}
		if lexemes[0].Start != 0 || lexemes[0].End != len(edited) {
			return false
		}
		lexeme := lexemes[0]
		// Prove both ordinary recognition and the literal-at transform when it is
		// active; without dialect custody the conservative choice is to omit.
		_, literal, include := recognizeResponseToken(lexeme.Text, lexeme.escapedLeadingAt)
		if include {
			return false
		}
		if literal != expected {
			return false
		}
		if lexeme.Text != expected {
			return false
		}
		return true
	}
	return true
}
