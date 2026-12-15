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
