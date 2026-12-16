package cli

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
)

type graphReferenceIssue uint8

const (
	graphRepairIndexInvalid graphReferenceIssue = iota + 1
	graphInputSourceUnresolved
	graphOriginParentUnresolved
	graphDiagnosticSourceUnresolved
	graphDiagnosticOriginUnresolved
	graphDiagnosticRepairUnresolved
	graphOriginCycle
	graphInputOriginUnresolved
	graphRepairSourceDuplicate
	graphRepairSourceUnverified
	graphCopySourceUnverified
	graphSpanSourceUnresolved
	graphRepairSourceUnresolved
)

// graphReferenceError owns one failed identity relation in a diagnostic report.
// The number belongs to the rejecting input report namespace, not the accepted output.
type graphReferenceError struct {
	issue  graphReferenceIssue
	number int64
}

func (e graphReferenceError) Error() string {
	number := strconv.FormatInt(e.number, 10)
	switch e.issue {
	case graphRepairIndexInvalid:
		return "invocation: diagnostic repair index " + number + " out of range"
	case graphInputSourceUnresolved:
		return "invocation: unresolved input source " + number
	case graphOriginParentUnresolved:
		return "invocation: unresolved origin parent " + number
	case graphDiagnosticSourceUnresolved:
		return "invocation: unresolved diagnostic source " + number
	case graphDiagnosticOriginUnresolved:
		return "invocation: unresolved diagnostic origin " + number
	case graphDiagnosticRepairUnresolved:
		return "invocation: unresolved diagnostic repair " + number
	case graphOriginCycle:
		return "invocation: origin ancestry cycle at " + number
	case graphInputOriginUnresolved:
		return "invocation: unresolved input origin " + number
	case graphRepairSourceDuplicate:
		return "invocation: duplicate repair source " + number
	case graphRepairSourceUnverified:
		return "invocation: repair source " + number + " lacks verified revision"
	case graphCopySourceUnverified:
		return "invocation: copy source " + number + " lacks verified revision"
	case graphSpanSourceUnresolved:
		return "invocation: unresolved span source " + number
	case graphRepairSourceUnresolved:
		return "invocation: unresolved repair source " + number
	default:
		panic("cli: invalid report graph reference error")
	}
}

var (
	errDiagnosticGraphZeroOriginReference      = errors.New("invocation: zero origin reference")
	errDiagnosticGraphZeroRepairSource         = errors.New("invocation: zero repair source")
	errDiagnosticGraphInvalidReplacementPart   = errors.New("invocation: replacement part must contain exactly one literal or copy")
	errDiagnosticGraphSensitiveRepairLiteral   = errors.New("invocation: sensitive semantic content cannot be retained as repair literal")
	errDiagnosticGraphFlatTextEntryEdit        = errors.New("invocation: entry edits are invalid for flat text source")
	errDiagnosticGraphForeignRepairSource      = errors.New("invocation: text edit references foreign repair source")
	errDiagnosticGraphOverlappingTextEdits     = errors.New("invocation: overlapping text edits")
	errDiagnosticGraphInvalidEntryEditRange    = errors.New("invocation: invalid entry edit range")
	errDiagnosticGraphOverlappingEntryEdits    = errors.New("invocation: overlapping entry edits")
	errDiagnosticGraphEditTargetsReplacedEntry = errors.New("invocation: text edit targets replaced entry")
	errDiagnosticGraphInvalidSourceSpan        = errors.New("invocation: invalid source span")
)

type reportBuilder struct {
	report               report
	nextSource           sourceID
	nextOrigin           originID
	presentationConflict bool
	accepted             *branch
	acceptedSources      map[InputSourceID]InputSource
	acceptedOrigins      map[InputOriginID]InputOrigin
	sourceIDs            map[provenanceKey]sourceID
	originIDs            map[provenanceKey]originID
}

func newReportBuilder() reportBuilder {
	builder := reportBuilder{
		report: report{
			Sources: make(map[sourceID]source),
			Origins: make(map[originID]origin),
		},
		nextSource: 1,
		nextOrigin: 1,
	}
	return builder
}

func (b *reportBuilder) build(payloads []payload) (report, error) {
	for _, payload := range payloads {
		if err := b.addPayload(payload); err != nil {
			return report{}, err
		}
	}
	return b.report, nil
}

// Reserve the accepted artifact namespace without copying its graph. Exact
// accepted record identity is checked only for references actually needed by
// a payload. The branch and artifact maps are borrowed until build returns.
func (b *reportBuilder) retainInput(state *branch, sources map[InputSourceID]InputSource, origins map[InputOriginID]InputOrigin) {
	b.accepted, b.acceptedSources, b.acceptedOrigins = state, sources, origins
	for id := range sources {
		b.nextSource = max(b.nextSource, sourceID(id.value)+1)
	}
	for id := range origins {
		b.nextOrigin = max(b.nextOrigin, originID(id.value)+1)
	}
}

func (b *reportBuilder) addPayload(payload payload) error {
	if payload.Presentation != nil && !b.presentationConflict {
		if b.report.presentation == nil {
			b.report.presentation = payload.Presentation
		} else if b.report.presentation != payload.Presentation {
			b.report.presentation = nil
			b.presentationConflict = true
		}
	}
	sourceMap := make(map[sourceID]sourceID)
	originMap := make(map[originID]originID)

	neededSources := make(map[sourceID]struct{})
	neededOrigins := make(map[originID]struct{})
	neededRepairs := make(map[int]struct{})

	for _, diagnostic := range payload.Diagnostics {
		if err := validateDiagnosticMetadata(diagnostic); err != nil {
			return err
		}
		if diagnostic.Source != 0 {
			neededSources[diagnostic.Source] = struct{}{}
		}
		if diagnostic.Span != nil {
			neededSources[diagnostic.Span.Source] = struct{}{}
		}
		if diagnostic.Rejection != nil {
			for _, span := range diagnostic.Rejection.Spans {
				neededSources[span.Source] = struct{}{}
			}
		}
		for _, origin := range diagnostic.Origins {
			neededOrigins[origin] = struct{}{}
		}
		for _, index := range diagnostic.RepairIndexes {
			if index < 0 || index >= len(payload.Repairs) {
				failure := graphReferenceError{
					issue:  graphRepairIndexInvalid,
					number: int64(index),
				}
				return failure
			}
			neededRepairs[index] = struct{}{}
		}
	}
	for index := range neededRepairs {
		if err := collectRepairClosure(payload, payload.Repairs[index], neededSources); err != nil {
			return err
		}
	}
	if err := collectOriginClosure(payload, neededOrigins, neededSources); err != nil {
		return err
	}

	sourceIDs := sortedSourceIDs(neededSources)
	for _, old := range sourceIDs {
		source, ok := payload.Sources[old]
		if !ok || source.ID != old || source.Kind == InputKindUnknown {
			failure := graphReferenceError{
				issue:  graphInputSourceUnresolved,
				number: int64(old),
			}
			return failure
		}
		key := provenanceKey{
			scope: source.scope,
			id:    uint32(old),
		}
		if source.scope != nil {
			id := inputSourceID(old)
			record, accepted := b.accepted.sourceRecord(id)
			_, present := b.acceptedSources[id]
			if present && accepted && record.scope == source.scope {
				sourceMap[old] = old
				continue
			}
			if existing, ok := b.sourceIDs[key]; ok {
				sourceMap[old] = existing
				continue
			}
		}
		newID := b.nextSource
		b.nextSource++
		if source.scope != nil {
			if b.sourceIDs == nil {
				b.sourceIDs = make(map[provenanceKey]sourceID)
			}
			b.sourceIDs[key] = newID
		}
		sourceMap[old] = newID
		source.ID = newID
		source.Entries = append([]string(nil), source.Entries...)
		if source.FlatText != nil {
			source.FlatText = new(*source.FlatText)
		}
		b.report.Sources[newID] = source
	}

	originIDs := sortedOriginIDs(neededOrigins)
	newOrigins := originIDs[:0]
	for _, old := range originIDs {
		origin := payload.Origins[old]
		key := provenanceKey{
			scope: origin.scope,
			id:    uint32(old),
		}
		if origin.scope != nil {
			id := inputOriginID(old)
			record, accepted := b.accepted.originRecord(id)
			_, present := b.acceptedOrigins[id]
			if present && accepted && record.scope == origin.scope {
				originMap[old] = old
				continue
			}
			if existing, ok := b.originIDs[key]; ok {
				originMap[old] = existing
				continue
			}
		}
		newID := b.nextOrigin
		b.nextOrigin++
		if origin.scope != nil {
			if b.originIDs == nil {
				b.originIDs = make(map[provenanceKey]originID)
			}
			b.originIDs[key] = newID
		}
		originMap[old] = newID
		newOrigins = append(newOrigins, old)
	}
	for _, old := range newOrigins {
		origin := payload.Origins[old]
		origin.ID = originMap[old]
		var err error
		origin.Span, err = rebaseSpan(origin.Span, sourceMap)
		if err != nil {
			return err
		}
		parents := make([]originID, len(origin.Parents))
		for i, parent := range origin.Parents {
			mapped, ok := originMap[parent]
			if !ok {
				failure := graphReferenceError{
					issue:  graphOriginParentUnresolved,
					number: int64(parent),
				}
				return failure
			}
			parents[i] = mapped
		}
		origin.Parents = parents
		b.report.Origins[origin.ID] = origin
	}

	repairMap := make(map[int]int)
	repairIndexes := make([]int, 0, len(neededRepairs))
	for index := range neededRepairs {
		repairIndexes = append(repairIndexes, index)
	}
	slices.Sort(repairIndexes)
	for _, oldIndex := range repairIndexes {
		repair, err := rebaseRepair(payload.Repairs[oldIndex], sourceMap)
		if err != nil {
			return err
		}
		newIndex := len(b.report.Repairs)
		repairMap[oldIndex] = newIndex
		b.report.Repairs = append(b.report.Repairs, repair)
	}

	for _, diagnostic := range payload.Diagnostics {
		diagnosticCopy := cloneDiagnostic(diagnostic)
		if diagnosticCopy.Source != 0 {
			mapped, ok := sourceMap[diagnosticCopy.Source]
			if !ok {
				failure := graphReferenceError{
					issue:  graphDiagnosticSourceUnresolved,
					number: int64(diagnosticCopy.Source),
				}
				return failure
			}
			diagnosticCopy.Source = mapped
		}
		if diagnosticCopy.Span != nil {
			span, err := rebaseSpan(*diagnosticCopy.Span, sourceMap)
			if err != nil {
				return err
			}
			diagnosticCopy.Span = &span
		}
		if diagnosticCopy.Rejection != nil {
			for i, span := range diagnosticCopy.Rejection.Spans {
				mapped, err := rebaseSpan(span, sourceMap)
				if err != nil {
					return err
				}
				diagnosticCopy.Rejection.Spans[i] = mapped
			}
		}
		for i, origin := range diagnosticCopy.Origins {
			mapped, ok := originMap[origin]
			if !ok {
				failure := graphReferenceError{
					issue:  graphDiagnosticOriginUnresolved,
					number: int64(origin),
				}
				return failure
			}
			diagnosticCopy.Origins[i] = mapped
		}
		for i, index := range diagnosticCopy.RepairIndexes {
			mapped, ok := repairMap[index]
			if !ok {
				failure := graphReferenceError{
					issue:  graphDiagnosticRepairUnresolved,
					number: int64(index),
				}
				return failure
			}
			diagnosticCopy.RepairIndexes[i] = mapped
		}
		if diagnosticCopy.Sensitive {
			diagnosticCopy.Input = ""
			diagnosticCopy.Suggestions = nil
			diagnosticCopy.InputRedacted = true
		}
		b.report.Diagnostics = append(b.report.Diagnostics, diagnosticCopy)
	}
	b.report.Truncated = b.report.Truncated || payload.Truncated
	return nil
}

const (
	originVisitActive uint8 = iota + 1
	originVisitComplete
)

func collectOriginClosure(payload payload, neededOrigins map[originID]struct{}, neededSources map[sourceID]struct{}) error {
	state := make(map[originID]uint8)
	var visit func(originID) error
	visit = func(id originID) error {
		if id == 0 {
			return errDiagnosticGraphZeroOriginReference
		}
		switch state[id] {
		case originVisitActive:
			failure := graphReferenceError{
				issue:  graphOriginCycle,
				number: int64(id),
			}
			return failure
		case originVisitComplete:
			return nil
		}
		origin, ok := payload.Origins[id]
		if !ok || origin.ID != id {
			failure := graphReferenceError{
				issue:  graphInputOriginUnresolved,
				number: int64(id),
			}
			return failure
		}
		state[id] = originVisitActive
		neededOrigins[id] = struct{}{}
		neededSources[origin.Span.Source] = struct{}{}
		for _, parent := range origin.Parents {
			if err := visit(parent); err != nil {
				return err
			}
		}
		state[id] = originVisitComplete
		return nil
	}
	initial := make([]originID, 0, len(neededOrigins))
	for id := range neededOrigins {
		initial = append(initial, id)
	}
	for _, id := range initial {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func collectRepairClosure(payload payload, repair repair, neededSources map[sourceID]struct{}) error {
	seen := make(map[sourceID]struct{})
	for _, sourceRepair := range repair.Sources {
		if sourceRepair.Source == 0 {
			return errDiagnosticGraphZeroRepairSource
		}
		if _, duplicate := seen[sourceRepair.Source]; duplicate {
			failure := graphReferenceError{
				issue:  graphRepairSourceDuplicate,
				number: int64(sourceRepair.Source),
			}
			return failure
		}
		seen[sourceRepair.Source] = struct{}{}
		source, ok := payload.Sources[sourceRepair.Source]
		if !ok || source.ID != sourceRepair.Source || source.Revision == "" {
			failure := graphReferenceError{
				issue:  graphRepairSourceUnverified,
				number: int64(sourceRepair.Source),
			}
			return failure
		}
		neededSources[sourceRepair.Source] = struct{}{}
		if err := validateRepairSource(sourceRepair, source); err != nil {
			return err
		}
		for _, edit := range sourceRepair.TextEdits {
			if err := collectReplacementSources(payload, edit.Replacement, neededSources); err != nil {
				return err
			}
		}
		for _, edit := range sourceRepair.EntryEdits {
			for _, replacement := range edit.Entries {
				if err := collectReplacementSources(payload, replacement, neededSources); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func collectReplacementSources(payload payload, replacement replacement, neededSources map[sourceID]struct{}) error {
	for _, part := range replacement {
		if (part.Literal == nil) == (part.Copy == nil) {
			return errDiagnosticGraphInvalidReplacementPart
		}
		if part.Sensitive && part.Literal != nil {
			return errDiagnosticGraphSensitiveRepairLiteral
		}
		if part.Copy != nil {
			if err := validateSpan(*part.Copy, payload.Sources); err != nil {
				return err
			}
			source := payload.Sources[part.Copy.Source]
			if source.Revision == "" {
				failure := graphReferenceError{
					issue:  graphCopySourceUnverified,
					number: int64(part.Copy.Source),
				}
				return failure
			}
			neededSources[part.Copy.Source] = struct{}{}
		}
	}
	return nil
}

func validateRepairSource(repair repairSource, repairTarget source) error {
	if repairTarget.FlatText != nil && len(repair.EntryEdits) != 0 {
		return errDiagnosticGraphFlatTextEntryEdit
	}
	text := append([]textEdit(nil), repair.TextEdits...)
	compareText := func(left, right textEdit) int {
		entryOrder := cmp.Compare(left.Span.Entry, right.Span.Entry)
		offsetOrder := cmp.Compare(left.Span.Start.Offset, right.Span.Start.Offset)
		return cmp.Or(entryOrder, offsetOrder)
	}
	slices.SortStableFunc(text, compareText)
	for i, edit := range text {
		if edit.Span.Source != repair.Source {
			return errDiagnosticGraphForeignRepairSource
		}
		if err := validateSpan(edit.Span, map[sourceID]source{repairTarget.ID: repairTarget}); err != nil {
			return err
		}
		if i > 0 && text[i-1].Span.Entry == edit.Span.Entry && text[i-1].Span.End.Offset > edit.Span.Start.Offset {
			return errDiagnosticGraphOverlappingTextEdits
		}
	}
	entries := append([]entryEdit(nil), repair.EntryEdits...)
	compareEntries := func(left, right entryEdit) int {
		startOrder := cmp.Compare(left.Start, right.Start)
		endOrder := cmp.Compare(left.End, right.End)
		return cmp.Or(startOrder, endOrder)
	}
	slices.SortStableFunc(entries, compareEntries)
	for i, edit := range entries {
		if edit.Start < 0 || edit.End < edit.Start || edit.End > len(repairTarget.Entries) {
			return errDiagnosticGraphInvalidEntryEditRange
		}
		if i > 0 && entries[i-1].End > edit.Start {
			return errDiagnosticGraphOverlappingEntryEdits
		}
	}
	for _, edit := range text {
		for _, entryEdit := range entries {
			if entryEdit.Start <= edit.Span.Entry && edit.Span.Entry < entryEdit.End {
				return errDiagnosticGraphEditTargetsReplacedEntry
			}
		}
	}
	return nil
}

func validateSpan(span span, sources map[sourceID]source) error {
	source, ok := sources[span.Source]
	if !ok || source.ID != span.Source {
		failure := graphReferenceError{
			issue:  graphSpanSourceUnresolved,
			number: int64(span.Source),
		}
		return failure
	}
	if span.Start.Offset < 0 || span.End.Offset < span.Start.Offset {
		return errDiagnosticGraphInvalidSourceSpan
	}
	if span.Entry == -1 {
		if source.FlatText == nil {
			return errDiagnosticGraphInvalidSourceSpan
		}
		if span.End.Offset > len(*source.FlatText) {
			return errDiagnosticGraphInvalidSourceSpan
		}
		return nil
	}
	if span.Entry < 0 || span.Entry >= len(source.Entries) {
		return errDiagnosticGraphInvalidSourceSpan
	}
	if source.FlatText != nil {
		return errDiagnosticGraphInvalidSourceSpan
	}
	if span.End.Offset > len(source.Entries[span.Entry]) {
		return errDiagnosticGraphInvalidSourceSpan
	}
	return nil
}

func rebaseRepair(value repair, sourceMap map[sourceID]sourceID) (repair, error) {
	repairCopy := repair{
		Title:            value.Title,
		PreservesMeaning: value.PreservesMeaning,
		Sensitive:        value.Sensitive,
	}
	for _, sourceRepair := range value.Sources {
		mapped, ok := sourceMap[sourceRepair.Source]
		if !ok {
			failure := graphReferenceError{
				issue:  graphRepairSourceUnresolved,
				number: int64(sourceRepair.Source),
			}
			return repair{}, failure
		}
		out := repairSource{
			Source: mapped,
		}
		for _, edit := range sourceRepair.TextEdits {
			span, err := rebaseSpan(edit.Span, sourceMap)
			if err != nil {
				return repair{}, err
			}
			replacement, err := rebaseReplacement(edit.Replacement, sourceMap)
			if err != nil {
				return repair{}, err
			}
			out.TextEdits = append(out.TextEdits, textEdit{
				Span:        span,
				Replacement: replacement,
			})
		}

		type orderedEntryEdit struct {
			edit  entryEdit
			order int
		}
		ordered := make([]orderedEntryEdit, len(sourceRepair.EntryEdits))
		for i, edit := range sourceRepair.EntryEdits {
			ordered[i] = orderedEntryEdit{
				edit:  edit,
				order: i,
			}
		}
		compareOrdered := func(left, right orderedEntryEdit) int {
			startOrder := cmp.Compare(left.edit.Start, right.edit.Start)
			endOrder := cmp.Compare(left.edit.End, right.edit.End)
			editOrder := cmp.Compare(left.order, right.order)
			return cmp.Or(startOrder, endOrder, editOrder)
		}
		slices.SortStableFunc(ordered, compareOrdered)
		for _, orderedEdit := range ordered {
			edit := orderedEdit.edit
			entries := make([]replacement, len(edit.Entries))
			for i, replacement := range edit.Entries {
				rebased, err := rebaseReplacement(replacement, sourceMap)
				if err != nil {
					return repair{}, err
				}
				entries[i] = rebased
			}
			if n := len(out.EntryEdits); n != 0 && edit.Start == edit.End && out.EntryEdits[n-1].Start == edit.Start &&
				out.EntryEdits[n-1].End == edit.End {
				out.EntryEdits[n-1].Entries = append(out.EntryEdits[n-1].Entries, entries...)
			} else {
				rebasedEdit := entryEdit{
					Start:   edit.Start,
					End:     edit.End,
					Entries: entries,
				}
				out.EntryEdits = append(out.EntryEdits, rebasedEdit)
			}
		}
		repairCopy.Sources = append(repairCopy.Sources, out)
	}
	return repairCopy, nil
}

func rebaseReplacement(value replacement, sourceMap map[sourceID]sourceID) (replacement, error) {
	result := make(replacement, len(value))
	for i, part := range value {
		result[i] = part
		if part.Literal != nil {
			result[i].Literal = new(*part.Literal)
		}
		if part.Copy != nil {
			span, err := rebaseSpan(*part.Copy, sourceMap)
			if err != nil {
				return nil, err
			}
			result[i].Copy = &span
		}
	}
	return result, nil
}

func rebaseSpan(value span, sourceMap map[sourceID]sourceID) (span, error) {
	mapped, ok := sourceMap[value.Source]
	if !ok {
		failure := graphReferenceError{
			issue:  graphSpanSourceUnresolved,
			number: int64(value.Source),
		}
		return span{}, failure
	}
	value.Source = mapped
	return value, nil
}

func sortedSourceIDs(set map[sourceID]struct{}) []sourceID {
	ids := make([]sourceID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func sortedOriginIDs(set map[originID]struct{}) []originID {
	ids := make([]originID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func cloneDiagnostic(diagnostic diagnostic) diagnostic {
	diagnosticCopy := diagnostic
	diagnosticCopy.CommandPath = append([]string(nil), diagnostic.CommandPath...)
	diagnosticCopy.Origins = append([]originID(nil), diagnostic.Origins...)
	diagnosticCopy.Expected = slices.Clone(diagnostic.Expected)
	diagnosticCopy.Suggestions = append([]string(nil), diagnostic.Suggestions...)
	diagnosticCopy.Usage = append([]string(nil), diagnostic.Usage...)
	diagnosticCopy.RepairIndexes = append([]int(nil), diagnostic.RepairIndexes...)
	if diagnostic.Rule != nil {
		rule := *diagnostic.Rule
		rule.Subjects = append([]uint32(nil), diagnostic.Rule.Subjects...)
		rule.Operands = make([]diagnosticRuleOperand, len(diagnostic.Rule.Operands))
		for i, operand := range diagnostic.Rule.Operands {
			rule.Operands[i] = operand
			if operand.Literal != nil {
				rule.Operands[i].Literal = new(*operand.Literal)
			}
		}
		diagnosticCopy.Rule = &rule
	}
	if diagnostic.Rejection != nil {
		rejection := *diagnostic.Rejection
		rejection.Expected = slices.Clone(diagnostic.Rejection.Expected)
		rejection.Spans = slices.Clone(diagnostic.Rejection.Spans)
		diagnosticCopy.Rejection = &rejection
	}
	if diagnostic.ProviderOutput != nil {
		diagnosticCopy.ProviderOutput = new(*diagnostic.ProviderOutput)
	}
	if diagnostic.Replacement != nil {
		diagnosticCopy.Replacement = new(*diagnostic.Replacement)
	}
	if diagnostic.Span != nil {
		diagnosticCopy.Span = new(*diagnostic.Span)
	}
	if diagnostic.SignalAction != nil {
		action := *diagnostic.SignalAction
		action.CommandPath = append([]string(nil), diagnostic.SignalAction.CommandPath...)
		if diagnostic.SignalAction.Event.Sender != nil {
			action.Event.Sender = new(*diagnostic.SignalAction.Event.Sender)
		}
		diagnosticCopy.SignalAction = &action
	}
	if diagnostic.SignalOverflow != nil {
		diagnosticCopy.SignalOverflow = new(*diagnostic.SignalOverflow)
	}
	if diagnostic.NoticeDelivery != nil {
		notice := *diagnostic.NoticeDelivery
		notice.CommandPath = append([]string(nil), diagnostic.NoticeDelivery.CommandPath...)
		diagnosticCopy.NoticeDelivery = &notice
	}
	return diagnosticCopy
}

const (
	diagnosticValueKindTokenBool     = "bool"
	diagnosticValueKindTokenCount    = "count"
	diagnosticValueKindTokenInt      = "int"
	diagnosticValueKindTokenUint     = "uint"
	diagnosticValueKindTokenString   = "string"
	diagnosticValueKindTokenSequence = "sequence"
	diagnosticValueKindTokenKeyed    = "keyed"
	diagnosticValueKindTokenCustom   = "custom"
)

func diagnosticReportFromError(err error) DiagnosticReport {
	report, extractionErr := extract(err)
	if extractionErr != nil {
		detail := extractionErr.Error()
		panic("cli: invalid diagnostic payload: " + detail)
	}
	return report.public()
}

func (r report) public() DiagnosticReport {
	if len(r.Diagnostics) == 0 && len(r.Sources) == 0 && len(r.Origins) == 0 && len(r.Repairs) == 0 &&
		!r.Truncated {
		return DiagnosticReport{}
	}
	result := DiagnosticReport{
		Diagnostics: make([]Diagnostic, len(r.Diagnostics)),
		Sources:     make(map[InputSourceID]InputSource, len(r.Sources)),
		Origins:     make(map[InputOriginID]InputOrigin, len(r.Origins)),
		Repairs:     make([]InputRepair, len(r.Repairs)),
		Truncated:   r.Truncated,
	}
	for id, source := range r.Sources {
		publicID := inputSourceID(id)
		result.Sources[publicID] = InputSource{
			ID:   publicID,
			Kind: source.Kind,
			Revision: InputRevision{
				value: source.Revision,
			},
			Key:             source.Key,
			Location:        source.Location,
			Sensitive:       source.Sensitive,
			CommandShortcut: source.CommandShortcut,
		}
	}
	for id, origin := range r.Origins {
		publicID := inputOriginID(id)
		parents := make([]InputOriginID, len(origin.Parents))
		for i, parent := range origin.Parents {
			parents[i] = inputOriginID(parent)
		}
		originSpan := inputSpan(origin.Span)
		result.Origins[publicID] = InputOrigin{
			ID:        publicID,
			Span:      originSpan,
			Parents:   parents,
			Sensitive: origin.Sensitive,
		}
	}
	for i, repair := range r.Repairs {
		result.Repairs[i] = inputRepair(repair)
	}
	for i, diagnostic := range r.Diagnostics {
		message := diagnostic.Message
		if diagnostic.FrameworkMessage {
			message = r.ResolveFrameworkText(message)
		}
		reason := diagnostic.Reason
		if diagnostic.FrameworkReason {
			reason = r.ResolveFrameworkText(reason)
		}
		hint := diagnostic.Hint
		if diagnostic.FrameworkHint {
			hint = r.ResolveFrameworkText(hint)
		}
		ruleFailure := diagnosticRuleFailure(diagnostic.Rule)
		origins := inputOriginIDs(diagnostic.Origins)
		producerKind := diagnosticProducerKind(diagnostic.ProducerKind)
		tier := diagnosticResolutionTier(diagnostic.Tier)
		disposition := diagnosticDisposition(diagnostic.Disposition)
		declaration := diagnosticDeclarationIdentity(diagnostic.Declaration)
		inputSource := inputSourceID(diagnostic.Source)
		result.Diagnostics[i] = Diagnostic{
			Code:          DiagnosticCode(diagnostic.Code),
			Rule:          ruleFailure,
			AdvisoryCode:  AdvisoryCode(diagnostic.AdvisoryCode),
			Message:       message,
			Reason:        reason,
			Hint:          hint,
			Subject:       diagnostic.Subject,
			CommandPath:   append([]string(nil), diagnostic.CommandPath...),
			Command:       diagnostic.Command,
			Declaration:   declaration,
			Provider:      diagnostic.Provider,
			Default:       diagnostic.Default,
			InputSource:   inputSource,
			Origins:       origins,
			Input:         diagnostic.Input,
			InputRedacted: diagnostic.InputRedacted,
			Suggestions:   append([]string(nil), diagnostic.Suggestions...),
			Usage:         append([]string(nil), diagnostic.Usage...),
			Sensitive:     diagnostic.Sensitive,
			ExitCode:      diagnostic.ExitCode,
			ProducerKind:  producerKind,
			Tier:          tier,
			Disposition:   disposition,
			RepairIndexes: append([]int(nil), diagnostic.RepairIndexes...),
		}
		if diagnostic.Rejection != nil {
			expected := slices.Clone(diagnostic.Rejection.Expected)
			rejection := &InputRejectionDiagnostic{
				Code:     diagnostic.Rejection.Code,
				Expected: expected,
				Spans:    make([]InputSpan, len(diagnostic.Rejection.Spans)),
			}
			for index, rejectionSpan := range diagnostic.Rejection.Spans {
				rejection.Spans[index] = inputSpan(rejectionSpan)
			}
			result.Diagnostics[i].Rejection = rejection
		}
		if diagnostic.ProviderOutput != nil {
			result.Diagnostics[i].ProviderOutput = &CommandProviderOutputLocator{
				Index:    diagnostic.ProviderOutput.Index,
				Kind:     diagnostic.ProviderOutput.Kind,
				Key:      diagnostic.ProviderOutput.Key,
				Location: diagnostic.ProviderOutput.Location,
				Redacted: diagnostic.ProviderOutput.Redacted,
			}
		}
		if diagnostic.Replacement != nil {
			target := diagnosticDeclarationIdentity(diagnostic.Replacement.Target)
			result.Diagnostics[i].Replacement = &DeclarationReplacement{
				Target:                          target,
				Presentation:                    diagnostic.Replacement.Presentation,
				TargetDeprecatedDuringMigration: diagnostic.Replacement.TargetDeprecatedDuringMigration,
			}
		}
		if diagnostic.Span != nil {
			span := inputSpan(*diagnostic.Span)
			result.Diagnostics[i].Span = &span
		}
		if diagnostic.SignalAction != nil {
			action := diagnostic.SignalAction.public()
			result.Diagnostics[i].SignalAction = &action
		}
		if diagnostic.SignalOverflow != nil {
			overflow := diagnostic.SignalOverflow.public()
			result.Diagnostics[i].SignalOverflow = &overflow
		}
		if diagnostic.NoticeDelivery != nil {
			notice := diagnostic.NoticeDelivery.public()
			result.Diagnostics[i].NoticeDelivery = &notice
		}
	}
	return result
}

func diagnosticRuleFailure(input *analysisDiagnosticRuleFailure) *RuleFailure {
	if input == nil {
		return nil
	}
	ruleKind := diagnosticRuleKind(input.Kind)
	violationKind := diagnosticViolationKind(input.ViolationKind)
	result := &RuleFailure{
		RuleID:        RuleID(input.ID),
		RuleKind:      ruleKind,
		RuleCode:      RuleCode(input.Code),
		ViolationKind: violationKind,
		Subjects:      make([]ValueID, len(input.Subjects)),
		Operands:      make([]ValueOperand, len(input.Operands)),
		Pattern:       input.Pattern,
	}
	for i, subject := range input.Subjects {
		result.Subjects[i] = ValueID(subject)
	}
	for i, operand := range input.Operands {
		result.Operands[i].Sensitive = operand.Sensitive
		if operand.Literal != nil {
			valueType := diagnosticValueType(operand.Literal.Type)
			result.Operands[i].Literal = &ValueLiteral{
				Type:      valueType,
				Text:      operand.Literal.Text,
				Sensitive: operand.Literal.Sensitive,
				Redacted:  operand.Literal.Redacted,
			}
		}
	}
	if input.CountValid {
		result.Count = CountRange{
			minimum:   input.CountMinimum,
			maximum:   input.CountMaximum,
			unbounded: input.CountUnbounded,
			valid:     true,
		}
	}
	return result
}

func diagnosticValueType(input analysisDiagnosticValueType) ValueType {
	var kind ValueKind
	switch input.Kind {
	case diagnosticValueKindTokenBool:
		kind = ValueKindBool
	case diagnosticValueKindTokenCount:
		kind = ValueKindCount
	case diagnosticValueKindTokenInt:
		kind = ValueKindInt
	case diagnosticValueKindTokenUint:
		kind = ValueKindUint
	case diagnosticValueKindTokenString:
		kind = ValueKindString
	case diagnosticValueKindTokenSequence:
		kind = ValueKindSequence
	case diagnosticValueKindTokenKeyed:
		kind = ValueKindKeyed
	case diagnosticValueKindTokenCustom:
		kind = ValueKindCustom
	}
	valueType := ValueType{
		Kind: kind,
		Name: input.Name,
	}
	return valueType
}

func (f diagnosticSignalActionFailure) public() SignalActionFailure {
	action := f.Action.public()
	event := f.Event.public()
	failure := SignalActionFailure{
		CommandPath: append([]string(nil), f.CommandPath...),
		PolicyID:    f.PolicyID,
		Index:       f.Index,
		Action:      action,
		Event:       event,
		Phase:       f.Phase,
	}

	return failure
}

func (a diagnosticSignalAction) public() SignalAction {
	actionKind := a.Kind.public()
	action := SignalAction{
		Kind:           actionKind,
		Name:           a.Name,
		EndpointID:     a.EndpointID,
		Signal:         a.Signal,
		SignalValueID:  a.SignalValue,
		SignalRedacted: a.SignalRedacted,
		Delayed:        a.Delayed,
		Delay:          a.Delay,
		DelayValueID:   a.DelayValue,
		DelayRedacted:  a.DelayRedacted,
		ExitCode:       a.ExitCode,
		Sensitive:      a.Sensitive,
	}

	return action
}

func (k diagnosticSignalActionKind) public() SignalActionKind {
	switch k {
	case diagnosticSignalActionIgnore:
		return SignalActionIgnore
	case diagnosticSignalActionCancel:
		return SignalActionCancel
	case diagnosticSignalActionHandle:
		return SignalActionHandle
	case diagnosticSignalActionForward:
		return SignalActionForward
	case diagnosticSignalActionSend:
		return SignalActionSend
	case diagnosticSignalActionAbort:
		return SignalActionAbort
	case diagnosticSignalActionReraise:
		return SignalActionReraise
	case diagnosticSignalActionEmit:
		return SignalActionEmit
	default:
		return SignalActionUnknown
	}
}

func (e diagnosticSignalEvent) public() SignalEvent {
	var sender *SignalSender
	if e.Sender != nil {
		sender = &SignalSender{
			ProcessID: e.Sender.ProcessID,
			UserID:    e.Sender.UserID,
			Code:      e.Sender.Code,
		}
	}
	event := SignalEvent{
		Signal:          e.Signal,
		Origin:          e.Origin,
		Sender:          sender,
		Phase:           e.Phase,
		ObservedAt:      e.ObservedAt,
		FirstObservedAt: e.FirstObservedAt,
		LastObservedAt:  e.LastObservedAt,
		FirstOccurrence: e.FirstOccurrence,
		LastOccurrence:  e.LastOccurrence,
		BatchSize:       e.BatchSize,
	}

	return event
}

func (f diagnosticSignalOverflowFailure) public() SignalOverflowFailure {
	boundary := f.Boundary.public()
	failure := SignalOverflowFailure{
		Boundary:   boundary,
		EndpointID: f.EndpointID,
		Capacity:   f.Capacity,
		Buffered:   f.Buffered,
	}

	return failure
}

func (b diagnosticSignalOverflowBoundary) public() SignalOverflowBoundary {
	switch b {
	case diagnosticSignalOverflowSource:
		return SignalOverflowBoundarySource
	case diagnosticSignalOverflowRouting:
		return SignalOverflowBoundaryRouting
	case diagnosticSignalOverflowEndpoint:
		return SignalOverflowBoundaryEndpoint
	default:
		return SignalOverflowBoundaryUnknown
	}
}

func (f diagnosticNoticeDeliveryFailure) public() NoticeDeliveryFailure {
	phase := f.Phase.public()
	failure := NoticeDeliveryFailure{
		Index:       f.Index,
		Phase:       phase,
		Code:        NoticeCode(f.Code),
		CommandPath: append([]string(nil), f.CommandPath...),
	}

	return failure
}

func (p analysisDiagnosticNoticePhase) public() NoticePhase {
	switch p {
	case diagnosticNoticePhaseAnalysis:
		return NoticePhaseAnalysis
	case diagnosticNoticePhaseExecution:
		return NoticePhaseExecution
	case diagnosticNoticePhaseCleanup:
		return NoticePhaseCleanup
	default:
		return NoticePhaseUnknown
	}
}

func diagnosticRuleKind(kind analysisDiagnosticRuleKind) RuleKind {
	switch kind {
	case diagnosticRuleCustom:
		return RuleCustom
	case diagnosticRuleRequire:
		return RuleRequire
	case diagnosticRuleForbid:
		return RuleForbid
	case diagnosticRuleNotEmpty:
		return RuleNotEmpty
	case diagnosticRuleIn:
		return RuleIn
	case diagnosticRuleNotIn:
		return RuleNotIn
	case diagnosticRuleEqual:
		return RuleEqual
	case diagnosticRuleNotEqual:
		return RuleNotEqual
	case diagnosticRuleBetween:
		return RuleBetween
	case diagnosticRuleAtLeast:
		return RuleAtLeast
	case diagnosticRuleAtMost:
		return RuleAtMost
	case diagnosticRuleGreaterThan:
		return RuleGreaterThan
	case diagnosticRuleLessThan:
		return RuleLessThan
	case diagnosticRuleMatch:
		return RuleMatch
	case diagnosticRuleItemCount:
		return RuleItemCount
	case diagnosticRuleContains:
		return RuleContains
	case diagnosticRuleEachIn:
		return RuleEachIn
	case diagnosticRuleUnique:
		return RuleUnique
	case diagnosticRuleEntryCount:
		return RuleEntryCount
	case diagnosticRuleHasKeys:
		return RuleHasKeys
	case diagnosticRuleKeysIn:
		return RuleKeysIn
	case diagnosticRuleSubsetOf:
		return RuleSubsetOf
	case diagnosticRuleDisjoint:
		return RuleDisjoint
	case diagnosticRuleKeysSubsetOf:
		return RuleKeysSubsetOf
	case diagnosticRuleKeysDisjoint:
		return RuleKeysDisjoint
	case diagnosticRuleExactlyOne:
		return RuleExactlyOne
	case diagnosticRuleAllOrNone:
		return RuleAllOrNone
	case diagnosticRuleAtMostOne:
		return RuleAtMostOne
	case diagnosticRuleAtLeastOne:
		return RuleAtLeastOne
	default:
		return RuleUnknown
	}
}

func diagnosticViolationKind(kind analysisDiagnosticViolationKind) ViolationKind {
	switch kind {
	case diagnosticViolationInvalid:
		return ViolationInvalid
	case diagnosticViolationConflict:
		return ViolationConflict
	case diagnosticViolationDuplicate:
		return ViolationDuplicate
	default:
		return ViolationUnknown
	}
}

func diagnosticProducerKind(producerKind analysisDiagnosticProducerKind) ValueProducerKind {
	switch producerKind {
	case diagnosticProducerKindFlag:
		return ValueProducerKindFlag
	case diagnosticProducerKindArgument:
		return ValueProducerKindArgument
	case diagnosticProducerKindRemainder:
		return ValueProducerKindRemainder
	case diagnosticProducerKindPassThrough:
		return ValueProducerKindPassThrough
	case diagnosticProducerKindShortcutDefault:
		return ValueProducerKindShortcutDefault
	case diagnosticProducerKindEnvironment:
		return ValueProducerKindEnvironment
	case diagnosticProducerKindInvocationDefault:
		return ValueProducerKindInvocationDefault
	case diagnosticProducerKindComputedDefault:
		return ValueProducerKindComputedDefault
	case diagnosticProducerKindStaticDefault:
		return ValueProducerKindStaticDefault
	case diagnosticProducerKindInitial:
		return ValueProducerKindInitial
	case diagnosticProducerKindSuppliedFact:
		return ValueProducerKindSuppliedFact
	case diagnosticProducerKindResolvedFact:
		return ValueProducerKindResolvedFact
	case diagnosticProducerKindDerived:
		return ValueProducerKindDerived
	default:
		return ValueProducerKindUnknown
	}
}

func projectDiagnosticProducerKind(producerKind ValueProducerKind) analysisDiagnosticProducerKind {
	switch producerKind {
	case ValueProducerKindFlag:
		return diagnosticProducerKindFlag
	case ValueProducerKindArgument:
		return diagnosticProducerKindArgument
	case ValueProducerKindRemainder:
		return diagnosticProducerKindRemainder
	case ValueProducerKindPassThrough:
		return diagnosticProducerKindPassThrough
	case ValueProducerKindShortcutDefault:
		return diagnosticProducerKindShortcutDefault
	case ValueProducerKindEnvironment:
		return diagnosticProducerKindEnvironment
	case ValueProducerKindInvocationDefault:
		return diagnosticProducerKindInvocationDefault
	case ValueProducerKindComputedDefault:
		return diagnosticProducerKindComputedDefault
	case ValueProducerKindStaticDefault:
		return diagnosticProducerKindStaticDefault
	case ValueProducerKindInitial:
		return diagnosticProducerKindInitial
	case ValueProducerKindSuppliedFact:
		return diagnosticProducerKindSuppliedFact
	case ValueProducerKindResolvedFact:
		return diagnosticProducerKindResolvedFact
	case ValueProducerKindDerived:
		return diagnosticProducerKindDerived
	default:
		return ""
	}
}

func diagnosticResolutionTier(tier analysisDiagnosticResolutionTier) ResolutionTier {
	switch tier {
	case diagnosticResolutionTierExplicit:
		return ResolutionTierExplicit
	case diagnosticResolutionTierShortcutDefault:
		return ResolutionTierShortcutDefault
	case diagnosticResolutionTierEnvironment:
		return ResolutionTierEnvironment
	case diagnosticResolutionTierInvocationDefault:
		return ResolutionTierInvocationDefault
	case diagnosticResolutionTierComputedDefault:
		return ResolutionTierComputedDefault
	case diagnosticResolutionTierStaticDefault:
		return ResolutionTierStaticDefault
	case diagnosticResolutionTierInitial:
		return ResolutionTierInitial
	default:
		return ResolutionTierUnknown
	}
}

func projectResolutionTier(tier ResolutionTier) analysisDiagnosticResolutionTier {
	switch tier {
	case ResolutionTierExplicit:
		return diagnosticResolutionTierExplicit
	case ResolutionTierShortcutDefault:
		return diagnosticResolutionTierShortcutDefault
	case ResolutionTierEnvironment:
		return diagnosticResolutionTierEnvironment
	case ResolutionTierInvocationDefault:
		return diagnosticResolutionTierInvocationDefault
	case ResolutionTierComputedDefault:
		return diagnosticResolutionTierComputedDefault
	case ResolutionTierStaticDefault:
		return diagnosticResolutionTierStaticDefault
	case ResolutionTierInitial:
		return diagnosticResolutionTierInitial
	default:
		return ""
	}
}

func diagnosticDisposition(disposition analysisDiagnosticDisposition) ValueCandidateDisposition {
	switch disposition {
	case diagnosticDispositionEffective:
		return ValueCandidateDispositionEffective
	case diagnosticDispositionNoEffect:
		return ValueCandidateDispositionNoEffect
	case diagnosticDispositionSuppressed:
		return ValueCandidateDispositionSuppressed
	case diagnosticDispositionConflicting:
		return ValueCandidateDispositionConflicting
	case diagnosticDispositionRejected:
		return ValueCandidateDispositionRejected
	case diagnosticDispositionUnresolved:
		return ValueCandidateDispositionUnresolved
	default:
		return ValueCandidateDispositionUnknown
	}
}

func projectCandidateDisposition(disposition ValueCandidateDisposition) analysisDiagnosticDisposition {
	switch disposition {
	case ValueCandidateDispositionEffective:
		return diagnosticDispositionEffective
	case ValueCandidateDispositionNoEffect:
		return diagnosticDispositionNoEffect
	case ValueCandidateDispositionSuppressed:
		return diagnosticDispositionSuppressed
	case ValueCandidateDispositionConflicting:
		return diagnosticDispositionConflicting
	case ValueCandidateDispositionRejected:
		return diagnosticDispositionRejected
	case ValueCandidateDispositionUnresolved:
		return diagnosticDispositionUnresolved
	default:
		return ""
	}
}

func diagnosticDeclarationIdentity(identity diagnosticDeclaration) DeclarationIdentity {
	result := DeclarationIdentity{
		Kind: identity.kind,
	}
	switch identity.kind {
	case DeclarationKindCommandEntry:
		result.CommandEntry = CommandEntryID(identity.id)
	case DeclarationKindActionEntry:
		result.ActionEntry = ActionEntryID(identity.id)
	case DeclarationKindFlag:
		result.Flag = FlagID(identity.id)
	case DeclarationKindFlagSpelling:
		result.FlagSpelling = FlagSpellingID(identity.id)
	case DeclarationKindArgumentForm:
		result.ArgumentForm = ArgumentFormID(identity.id)
	case DeclarationKindArgumentTerm:
		result.ArgumentTerm = ArgumentTermID(identity.id)
	case DeclarationKindEnvironmentInput:
		result.EnvironmentInput = EnvironmentInputID(identity.id)
	case DeclarationKindValueDomainEntry:
		result.ValueDomainEntry = ValueDomainEntryID(identity.id)
	default:
		result.Kind = DeclarationKindUnknown
	}
	return result
}

// The retained report consumes the same declaration decision as the public
// projection, rather than selecting a candidate again.
func privateDiagnosticDeclaration(identity DeclarationIdentity) diagnosticDeclaration {
	switch identity.Kind {
	case DeclarationKindCommandEntry:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.CommandEntry),
		}
		return declaration
	case DeclarationKindActionEntry:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.ActionEntry),
		}
		return declaration
	case DeclarationKindArgumentForm:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.ArgumentForm),
		}
		return declaration
	case DeclarationKindFlag:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.Flag),
		}
		return declaration
	case DeclarationKindFlagSpelling:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.FlagSpelling),
		}
		return declaration
	case DeclarationKindArgumentTerm:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.ArgumentTerm),
		}
		return declaration
	case DeclarationKindEnvironmentInput:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.EnvironmentInput),
		}
		return declaration
	case DeclarationKindValueDomainEntry:
		declaration := diagnosticDeclaration{
			kind: identity.Kind,
			id:   uint32(identity.ValueDomainEntry),
		}
		return declaration
	default:
		return diagnosticDeclaration{}
	}
}

func inputSourceID(id sourceID) InputSourceID {
	inputSourceID := InputSourceID{
		value: uint32(id),
	}
	return inputSourceID
}

func inputOriginID(id originID) InputOriginID {
	inputOriginID := InputOriginID{
		value: uint32(id),
	}
	return inputOriginID
}

func inputOriginIDs(ids []originID) []InputOriginID {
	if ids == nil {
		return nil
	}
	result := make([]InputOriginID, len(ids))
	for i, id := range ids {
		result[i] = inputOriginID(id)
	}
	return result
}

func projectOriginIDs(ids []InputOriginID) []originID {
	result := make([]originID, len(ids))
	for i, id := range ids {
		result[i] = originID(id.value)
	}
	return result
}

func inputSpan(span span) InputSpan {
	projectedSource := inputSourceID(span.Source)
	start := InputPosition(span.Start)
	end := InputPosition(span.End)
	inputSpan := InputSpan{
		Source: projectedSource,
		Entry:  span.Entry,
		Start:  start,
		End:    end,
	}

	return inputSpan
}

func privateInputRejectionDiagnostic(value *InputRejectionDiagnostic) *inputRejectionDiagnostic {
	if value == nil {
		return nil
	}
	expected := slices.Clone(value.Expected)
	result := &inputRejectionDiagnostic{
		Code:     value.Code,
		Expected: expected,
		Spans:    make([]span, len(value.Spans)),
	}
	for index, input := range value.Spans {
		result.Spans[index] = span{
			Source: sourceID(input.Source.value),
			Entry:  input.Entry,
			Start: analysisPosition{
				Offset: input.Start.Offset,
				Line:   input.Start.Line,
				Column: input.Start.Column,
			},
			End: analysisPosition{
				Offset: input.End.Offset,
				Line:   input.End.Line,
				Column: input.End.Column,
			},
		}
	}
	return result
}

func applyNormalizedInputRejection(operation *invocation, diagnostic *Diagnostic, rejection normalizedInputRejection, contextSensitive bool) {
	if diagnostic == nil {
		return
	}
	sensitive := diagnostic.Sensitive || contextSensitive || rejection.sensitive
	diagnostic.Sensitive = sensitive
	diagnostic.InputSource = rejection.source
	diagnostic.Origins = slices.Clone(rejection.origins)
	if rejection.primarySet {
		diagnostic.Span = &InputSpan{
			Source: rejection.primarySpan.Source,
			Entry:  rejection.primarySpan.Entry,
			Start: InputPosition{
				Offset: rejection.primarySpan.Start,
			},
			End: InputPosition{
				Offset: rejection.primarySpan.End,
			},
		}
	}
	projected := &InputRejectionDiagnostic{
		Code:  rejection.code,
		Spans: make([]InputSpan, len(rejection.spans)),
	}
	for index, rejectionSpan := range rejection.spans {
		projected.Spans[index] = InputSpan{
			Source: rejectionSpan.Source,
			Entry:  rejectionSpan.Entry,
			Start: InputPosition{
				Offset: rejectionSpan.Start,
			},
			End: InputPosition{
				Offset: rejectionSpan.End,
			},
		}
	}
	diagnostic.Rejection = projected
	if sensitive {
		diagnostic.Input = ""
		diagnostic.InputRedacted = true
		diagnostic.Message = ""
		diagnostic.Hint = ""
		diagnostic.Suggestions = nil
		return
	}
	diagnostic.Input = rejection.input
	projected.Expected = slices.Clone(rejection.expected)
	diagnostic.Message = resolveOperationDiagnosticText(operation, diagnostic.Command, rejection.message)
	diagnostic.Hint = resolveOperationDiagnosticText(operation, diagnostic.Command, rejection.hint)
	diagnostic.Suggestions = slices.Clone(rejection.suggestions)
}

func resolveOperationDiagnosticText(operation *invocation, command CommandID, source string) string {
	if operation == nil || source == "" {
		return source
	}
	presentation := operation.FrameworkPresentation()
	locale, finalized := presentation.Locale()
	if !finalized {
		return source
	}
	localization := operation.LocalizationForCommand(command)
	resolved, _, err := localization.Resolve(locale, source)
	if err != nil {
		return source
	}
	return resolved
}

func inputRepair(repair repair) InputRepair {
	result := InputRepair{
		Title:            repair.Title,
		PreservesMeaning: repair.PreservesMeaning,
		Sensitive:        repair.Sensitive,
		Sources:          make([]InputRepairSource, len(repair.Sources)),
	}
	for i, source := range repair.Sources {
		sourceIDValue := inputSourceID(source.Source)
		result.Sources[i] = InputRepairSource{
			Source:     sourceIDValue,
			TextEdits:  make([]InputTextEdit, len(source.TextEdits)),
			EntryEdits: make([]InputEntryEdit, len(source.EntryEdits)),
		}
		for j, edit := range source.TextEdits {
			replacementValue := inputReplacement(edit.Replacement)
			spanValue := inputSpan(edit.Span)
			result.Sources[i].TextEdits[j] = InputTextEdit{
				Span:        spanValue,
				Replacement: replacementValue,
			}
		}
		for j, edit := range source.EntryEdits {
			entries := make([]InputReplacement, len(edit.Entries))
			for k, replacement := range edit.Entries {
				entries[k] = inputReplacement(replacement)
			}
			result.Sources[i].EntryEdits[j] = InputEntryEdit{
				Start:   edit.Start,
				End:     edit.End,
				Entries: entries,
			}
		}
	}
	return result
}

func inputReplacement(replacement replacement) InputReplacement {
	result := make(InputReplacement, len(replacement))
	for i, part := range replacement {
		if part.Literal != nil {
			result[i].Literal = *part.Literal
		}
		if part.Copy != nil {
			span := inputSpan(*part.Copy)
			result[i].Copy = &span
		}
	}
	return result
}

func diagnosticProjectRuleFailure(rule *RuleFailure) *analysisDiagnosticRuleFailure {
	if rule == nil {
		return nil
	}
	ruleKind := diagnosticProjectRuleKind(rule.RuleKind)
	violationKind := diagnosticProjectViolationKind(rule.ViolationKind)
	result := &analysisDiagnosticRuleFailure{
		ID:            uint32(rule.RuleID),
		Kind:          ruleKind,
		Code:          string(rule.RuleCode),
		ViolationKind: violationKind,
		Subjects:      make([]uint32, len(rule.Subjects)),
		Operands:      make([]diagnosticRuleOperand, len(rule.Operands)),
		Pattern:       rule.Pattern,
	}
	for i, subject := range rule.Subjects {
		result.Subjects[i] = uint32(subject)
	}
	for i, operand := range rule.Operands {
		result.Operands[i].Sensitive = operand.Sensitive
		if operand.Literal != nil {
			valueType := diagnosticProjectValueType(operand.Literal.Type)
			result.Operands[i].Literal = &diagnosticValueLiteral{
				Type:      valueType,
				Text:      operand.Literal.Text,
				Sensitive: operand.Literal.Sensitive,
				Redacted:  operand.Literal.Redacted,
			}
		}
	}
	if rule.Count.valid {
		result.CountMinimum = rule.Count.minimum
		result.CountMaximum = rule.Count.maximum
		result.CountUnbounded = rule.Count.unbounded
		result.CountValid = true
	}
	return result
}

func diagnosticProjectValueType(value ValueType) analysisDiagnosticValueType {
	var kind string
	switch value.Kind {
	case ValueKindBool:
		kind = diagnosticValueKindTokenBool
	case ValueKindCount:
		kind = diagnosticValueKindTokenCount
	case ValueKindInt:
		kind = diagnosticValueKindTokenInt
	case ValueKindUint:
		kind = diagnosticValueKindTokenUint
	case ValueKindString:
		kind = diagnosticValueKindTokenString
	case ValueKindSequence:
		kind = diagnosticValueKindTokenSequence
	case ValueKindKeyed:
		kind = diagnosticValueKindTokenKeyed
	case ValueKindCustom:
		kind = diagnosticValueKindTokenCustom
	case ValueKindUnknown:
	}
	valueType := analysisDiagnosticValueType{
		Kind: kind,
		Name: value.Name,
	}
	return valueType
}

func diagnosticProjectRuleKind(kind RuleKind) analysisDiagnosticRuleKind {
	switch kind {
	case RuleCustom:
		return diagnosticRuleCustom
	case RuleRequire:
		return diagnosticRuleRequire
	case RuleForbid:
		return diagnosticRuleForbid
	case RuleNotEmpty:
		return diagnosticRuleNotEmpty
	case RuleIn:
		return diagnosticRuleIn
	case RuleNotIn:
		return diagnosticRuleNotIn
	case RuleEqual:
		return diagnosticRuleEqual
	case RuleNotEqual:
		return diagnosticRuleNotEqual
	case RuleBetween:
		return diagnosticRuleBetween
	case RuleAtLeast:
		return diagnosticRuleAtLeast
	case RuleAtMost:
		return diagnosticRuleAtMost
	case RuleGreaterThan:
		return diagnosticRuleGreaterThan
	case RuleLessThan:
		return diagnosticRuleLessThan
	case RuleMatch:
		return diagnosticRuleMatch
	case RuleItemCount:
		return diagnosticRuleItemCount
	case RuleContains:
		return diagnosticRuleContains
	case RuleEachIn:
		return diagnosticRuleEachIn
	case RuleUnique:
		return diagnosticRuleUnique
	case RuleEntryCount:
		return diagnosticRuleEntryCount
	case RuleHasKeys:
		return diagnosticRuleHasKeys
	case RuleKeysIn:
		return diagnosticRuleKeysIn
	case RuleSubsetOf:
		return diagnosticRuleSubsetOf
	case RuleDisjoint:
		return diagnosticRuleDisjoint
	case RuleKeysSubsetOf:
		return diagnosticRuleKeysSubsetOf
	case RuleKeysDisjoint:
		return diagnosticRuleKeysDisjoint
	case RuleExactlyOne:
		return diagnosticRuleExactlyOne
	case RuleAllOrNone:
		return diagnosticRuleAllOrNone
	case RuleAtMostOne:
		return diagnosticRuleAtMostOne
	case RuleAtLeastOne:
		return diagnosticRuleAtLeastOne
	default:
		return ""
	}
}

func diagnosticProjectViolationKind(kind ViolationKind) analysisDiagnosticViolationKind {
	switch kind {
	case ViolationInvalid:
		return diagnosticViolationInvalid
	case ViolationConflict:
		return diagnosticViolationConflict
	case ViolationDuplicate:
		return diagnosticViolationDuplicate
	default:
		return ""
	}
}
