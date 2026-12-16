package cli

import (
	"context"
	"slices"
	"strings"
)

// InputKind classifies the semantic source of invocation input.
type InputKind uint8

const (
	// InputKindUnknown is the zero value and does not identify an input-source class.
	InputKindUnknown InputKind = iota
	// InputKindArguments identifies explicit invocation argument input.
	InputKindArguments
	// InputKindEnvironment identifies input obtained from the invocation environment snapshot.
	InputKindEnvironment
	// InputKindShortcut identifies Commandment-generated input contributed by a command shortcut.
	InputKindShortcut
	// InputKindResponseFile identifies input decoded from an accepted response-file source.
	InputKindResponseFile
	// InputKindGenerated identifies other Commandment-generated input with retained provenance.
	InputKindGenerated
)

// InputSourceID identifies one source within the owning artifact or operation. The
// zero value is no source; it is not a cross-operation identity.
type InputSourceID struct{ value uint32 }

// InputRevision is an opaque revision token for verifying an exact input snapshot.
// The zero value is unspecified and cannot establish a repair precondition.
type InputRevision struct{ value string }

// Revision constructs an opaque InputRevision from token.
func Revision(token string) InputRevision {
	revision := InputRevision{
		value: token,
	}
	return revision
}

// InputOriginID identifies one provenance origin within the owning artifact. The
// zero value is no origin.
type InputOriginID struct{ value uint32 }

// InputPosition identifies a byte offset and, when available, one-based line and
// column presentation coordinates within an input source.
type InputPosition struct {
	Offset int
	Line   int
	Column int
}

// InputSpan is a half-open range in one input source entry. Source and Entry select
// the original snapshot; Start and End delimit the represented bytes.
type InputSpan struct {
	Source InputSourceID
	Entry  int
	Start  InputPosition
	End    InputPosition
}

// InputSource describes one accepted invocation input snapshot. ID is artifact-local;
// Revision is the sole repair/staleness precondition; Key and Location are source
// metadata. Sensitive marks source content that library-generated presentation must
// not expose unsafely.
type InputSource struct {
	ID       InputSourceID
	Kind     InputKind
	Revision InputRevision

	CommandShortcut CommandEntryID

	Key       string
	Location  string
	Sensitive bool
}

// InputOrigin records one provenance occurrence and its parent ancestry. Parents
// preserve transformations such as nested response-file inclusion as a DAG rather
// than flattening source history.
type InputOrigin struct {
	ID        InputOriginID
	Span      InputSpan
	Parents   []InputOriginID
	Sensitive bool
}

// InputRepair is one complete optional repair alternative over verified original
// source snapshots. Commandment does not apply it. PreservesMeaning is true only
// when semantic equivalence is proven; Sensitive warns generic clients that verbatim
// preview may be unsafe.
type InputRepair struct {
	Title string

	PreservesMeaning bool
	Sensitive        bool

	Sources []InputRepairSource
}

// InputRepairSource groups all edits and copy preconditions for one original input
// source. A source may appear with no edits when it is required only for copying.
type InputRepairSource struct {
	Source InputSourceID

	TextEdits  []InputTextEdit
	EntryEdits []InputEntryEdit
}

// InputTextEdit replaces one non-overlapping span of an original source snapshot.
type InputTextEdit struct {
	Span        InputSpan
	Replacement InputReplacement
}

// InputEntryEdit replaces the half-open entry range [Start, End) with Entries.
type InputEntryEdit struct {
	Start int
	End   int

	Entries []InputReplacement
}

// InputReplacement is an ordered replacement assembled from safe literals and/or
// verbatim copies from verified original input spans.
type InputReplacement []InputReplacementPart

// InputReplacementPart contributes either Literal text or a verbatim Copy span to
// an InputReplacement. Copy does not request semantic decode/re-encode.
type InputReplacementPart struct {
	Literal string
	Copy    *InputSpan
}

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

// inputFrontier owns the ordering of response acquisition and shortcut
// application. Only the canonical grammar cursor recognizes tokens. The
// frontier does not maintain a second command, profile or ownership state.
type inputFrontier struct {
	cursor         *grammarScanner
	trailingAppend int
	complete       bool
	helpLookup     bool
	detached       bool
}

type settledInputRange struct {
	stop           int
	trailingAppend int
	// A failed supply is terminal. Retain the accepted scanner observations
	// rather than replaying them through a globally failed supply gate.
	supplyBlocked *grammarResult
}

func settleInputRange(ctx context.Context, operation *invocation, start, stop int, skip grammarTokenIndex, complete bool) (settledInputRange, error) {
	ownedInput := ownedGrammarInput(operation.analysis, start)
	cursorScanner := newPrefixScanner(ctx, operation, operation.analysis, ownedInput, skip, standardGrammarDemands)
	frontier := inputFrontier{
		cursor:   cursorScanner,
		complete: complete,
	}
	return frontier.settleRange(operation, start, stop)
}

// Research challenger: the same ordered input transition operates on the
// cursor's world; publication policy belongs to the enclosing operation.
func (f *inputFrontier) settleRange(operation *invocation, start, stop int) (settledInputRange, error) {
	for index := start; index < stop && f.cursor.ready(); {
		branch := f.cursor.analysis
		argument := branch.args[index]
		path, literal, include := f.responseArgument(argument)
		if include {
			priorAppend := f.trailingAppend
			produced, err := f.include(index, argument, path)
			if err != nil {
				settled := settledInputRange{
					stop:           stop,
					trailingAppend: f.trailingAppend,
				}
				return settled, err
			}
			stop += produced - 1
			if f.complete {
				stop += f.trailingAppend - priorAppend
			}
			index += produced
			continue
		}
		if literal != argument {
			if err := branch.rewriteArgument(index, literal); err != nil {
				failure := &responseArgumentExpansionError{
					argument: index,
					err:      err,
				}
				settled := settledInputRange{
					stop:           stop,
					trailingAppend: f.trailingAppend,
				}
				return settled, failure
			}
		}
		binding := branch.provenance.argumentBindings[index]
		selection, selected := f.advance(literal, binding)
		index++
		if !selected {
			continue
		}
		residualEnd := len(branch.args) - f.trailingAppend
		if f.complete && f.cursor.residualSelectsHelp(branch.args[index:residualEnd]) {
			f.helpLookup = true
			continue
		}
		prepend, appendArgs, err := branch.shortcutInput(operation, selection)
		if err != nil {
			settled := settledInputRange{
				stop:           stop,
				trailingAppend: f.trailingAppend,
			}
			return settled, err
		}
		branch.spliceShortcutInput(index, residualEnd, prepend, appendArgs)
		stop += len(prepend.args)
		if f.complete {
			stop += len(appendArgs.args)
		}
		f.trailingAppend += len(appendArgs.args)
	}
	settled := settledInputRange{
		stop:           stop,
		trailingAppend: f.trailingAppend,
	}
	if err := f.cursor.analysis.supplyErr; err != nil {
		scanner := f.cursor
		// Retain unowned input without admitting another token or callback.
		scanner.scannerInput = ownedGrammarInput(scanner.analysis, stop)
		scanner.ensureOwnership()
		grammar := finalizedGrammarResult(scanner.args, scanner.result)
		settled.supplyBlocked = &grammar
	}
	return settled, nil
}

func (f *inputFrontier) responseArgument(argument string) (string, string, bool) {
	return f.cursor.recognizeResponseInput(argument, false, false)
}

func (f *inputFrontier) advance(text string, binding scannerInputBinding) (selectedShortcut, bool) {
	before := len(f.cursor.result.Selection.Steps)
	f.cursor.append(text, binding)
	if f.helpLookup || f.cursor.analysis.supplyErr != nil {
		return selectedShortcut{}, false
	}
	return f.cursor.selectedShortcut(before)
}

// fork retains the already-recognized prefix and changes its analysis owner.
// The child model owns subsequent scope reads, including newly published
// providers. No callback is replayed merely to enter a response frame.
func (f *inputFrontier) fork(branch *branch) inputFrontier {
	child := *f
	scanner := f.cursor.clone()
	scanner.analysis = branch
	model, ok := branch.model.EffectiveGrammar()
	if !ok {
		panic("cli: response child has no grammar")
	}
	scanner.model = model
	scanner.flagFrontierValid = false
	child.cursor = scanner
	return child
}

func (f *inputFrontier) include(index int, spelling, path string) (int, error) {
	scanner := f.cursor
	operation := scanner.operation
	parent := scanner.analysis
	prefix := f.cursor.prefix()
	child := parent
	staged := *f
	if !f.detached {
		child = parent.forkResponse(operation)
		staged = f.fork(child)
	}
	origin, ok := child.argumentOrigin(index)
	if !ok {
		panic("cli: response include lacks input origin")
	}
	binding := child.provenance.argumentBindings[index]
	publication := prepareResponsePrefixPublication(operation, child, index, spelling, origin)
	produced, err := staged.expand(publication, path, binding)
	if err != nil {
		if !f.detached && operation.analysis != parent {
			panic("rejected response lost parent authority")
		}
		child.work.freezeForResponse()
		failure := &responseArgumentExpansionError{
			argument:  index,
			prefix:    prefix,
			hasPrefix: true,
			err:       err,
		}
		return 0, failure
	}
	if !f.detached {
		operation.publishResponse(parent, child)
	}
	*f = staged
	return produced, nil
}

// responseInputFrame owns the remaining lexical entries of one acquired
// source. A shortcut selected within it can insert decoded argv before the
// next entry. Generated argv is not charged as decoded response text.
type responseInputFrame struct {
	responseExpansionFrame

	parent  originRef
	pending shortcutInput
}

func (f *inputFrontier) expand(publication *responsePrefixPublication, path string, binding scannerInputBinding) (int, error) {
	parent := binding.origin
	scanner := f.cursor
	operation := scanner.operation
	ctx := scanner.ctx
	branch := publication.branch
	acquisitionLimit := responseFileAcquisitionLimit(operation.input.limits.ResponseFiles)
	load := responseFileLoad(operation.input.responseFiles, acquisitionLimit)
	reference := responseReference{
		Path: path,
		Base: operation.input.workingDirectory,
	}
	state, err := branch.responses.prepareExpansion(ctx, load, reference)
	if err != nil {
		return 0, err
	}
	state.occurrence = responseAcquisitionOccurrence{
		root: binding.occurrence,
	}
	root, err := state.openFrame(ctx, path, reference.Base, 1, -1)
	if err != nil {
		return 0, err
	}
	stack := []responseInputFrame{
		{
			responseExpansionFrame: root,
			parent:                 parent,
		},
	}
	for len(stack) != 0 {
		frame := &stack[len(stack)-1]
		if len(frame.pending.args) != 0 {
			child, included, err := f.consumeGenerated(state, frame, len(stack))
			if err != nil {
				return 0, err
			}
			if included {
				stack = append(stack, child)
			}
			continue
		}
		if frame.next == len(frame.lexemes) {
			delete(state.active, frame.key)
			stack = stack[:len(stack)-1]
			continue
		}
		entry, err := state.nextEntry(ctx, &frame.responseExpansionFrame, f.cursor)
		if err != nil {
			return 0, err
		}
		entryIndex := len(state.entries)
		state.entries = append(state.entries, entry)
		origin := publication.accept(state.sources, frame.parent, entry)
		if entry.include {
			child, err := state.openChild(ctx, frame.responseExpansionFrame, entry, len(stack), entryIndex)
			if err != nil {
				return 0, err
			}
			stack = append(stack, responseInputFrame{
				responseExpansionFrame: child,
				parent:                 origin,
			})
			continue
		}
		binding := admittedScannerBinding(origin)
		selection, selected := f.advance(entry.text, binding)
		if !selected {
			continue
		}
		if f.complete && f.responseResidualSelectsHelp(state, stack, publication) {
			f.helpLookup = true
			continue
		}
		prepend, appendArgs, err := branch.shortcutInput(operation, selection)
		if err != nil {
			return 0, err
		}
		frame.pending = prepend
		end := len(publication.suffix) - f.trailingAppend
		publication.suffix = slices.Insert(publication.suffix, end, appendArgs.args...)
		publication.suffixBindings = slices.Insert(publication.suffixBindings, end, appendArgs.bindings...)
		f.trailingAppend += len(appendArgs.args)
	}
	expansion := state.expansion()
	if err := validateResponseExpansion(expansion); err != nil {
		return 0, err
	}
	produced := publication.finish(expansion.sources)
	branch.responses.commit(expansion)
	return produced, nil
}

func (f *inputFrontier) consumeGenerated(state *responseExpansionState, frame *responseInputFrame, depth int) (responseInputFrame, bool, error) {
	scanner := f.cursor
	branch := scanner.analysis
	argument := frame.pending.args[0]
	binding := frame.pending.bindings[0]
	origin := binding.origin
	frame.pending.args[0] = ""
	frame.pending.bindings[0] = scannerInputBinding{}
	frame.pending.args = frame.pending.args[1:]
	frame.pending.bindings = frame.pending.bindings[1:]
	path, literal, include := f.responseArgument(argument)
	if include {
		observation := responseIncludeObservation{
			Spelling:       argument,
			Origin:         origin,
			BeforeArgument: len(branch.args),
		}
		branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
		state.occurrence = responseAcquisitionOccurrence{
			root: binding.occurrence,
		}
		child, err := state.openFrame(scanner.ctx, path, scanner.operation.input.workingDirectory, depth+1, -1)
		if err != nil {
			return responseInputFrame{}, false, err
		}
		result := responseInputFrame{
			responseExpansionFrame: child,
			parent:                 origin,
		}
		return result, true, nil
	}
	index := len(branch.args)
	branch.args = append(branch.args, argument)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, binding)
	if literal != argument {
		if err := branch.rewriteArgument(index, literal); err != nil {
			return responseInputFrame{}, false, err
		}
	}
	// The scanner enforces canonical-only command selectors for authored input.
	if _, selected := f.advance(literal, binding); selected {
		panic("cli: authored shortcut input selected a shortcut")
	}
	return responseInputFrame{}, false, nil
}

func (f *inputFrontier) responseResidualSelectsHelp(state *responseExpansionState, stack []responseInputFrame, publication *responsePrefixPublication) bool {
	preview := f.cursor.shortcutHelpPreview()
	entries, tokens := len(state.entries), state.ledger.tokenCountValue()
	for _, frame := range slices.Backward(stack) {
		for _, token := range frame.pending.args {
			if !preview.previewHelpToken(token) {
				return false
			}
			if preview.helpSelected() {
				return true
			}
		}
		for _, lexeme := range frame.lexemes[frame.next:] {
			_, literal, include := preview.recognizeResponseInput(lexeme.Text, true, lexeme.escapedLeadingAt)
			if !preview.ready() || include || responseEntryAdmissionError(state.session.limits, frame.path, literal, false, entries, tokens) != nil {
				return false
			}
			entries++
			tokens++
			if !preview.advanceHelpPreview(literal) {
				return false
			}
			if preview.helpSelected() {
				return true
			}
		}
	}
	for _, token := range publication.suffix[:len(publication.suffix)-f.trailingAppend] {
		if !preview.previewHelpToken(token) {
			return false
		}
		if preview.helpSelected() {
			return true
		}
	}
	return false
}
