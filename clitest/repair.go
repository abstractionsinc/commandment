package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// RepairLocator identifies one structured repair for clitest semantic expectation. Its
// zero value is invalid.
type RepairLocator struct {
	_          [0]func()
	coordinate repairCoordinate
}

// RepairSourceLocator identifies one source referenced by a repair for clitest
// semantic expectation. Its zero value is invalid.
type RepairSourceLocator struct {
	_          [0]func()
	coordinate repairSourceCoordinate
}

// RepairTextEditLocator identifies one text edit in a repair for clitest
// semantic expectation. Its zero value is invalid.
type RepairTextEditLocator struct {
	_      [0]func()
	source RepairSourceLocator
	index  int
}

// RepairEntryEditLocator identifies one entry edit in a repair for clitest
// semantic expectation. Its zero value is invalid.
type RepairEntryEditLocator struct {
	_      [0]func()
	source RepairSourceLocator
	index  int
}

// RepairAt returns an expected coordinate for the repair at index in DiagnosticReport.Repairs authoritative order.
// Truncation prevents an out-of-range coordinate from checking absence.
func RepairAt(index int) RepairLocator {
	state := &repairAtIndex{
		index: index,
	}
	result := RepairLocator{
		coordinate: state,
	}
	return result
}

// Source returns the repair-source relationship whose Source identity equals the input source selected by source in the
// same diagnostic report.
func (l RepairLocator) Source(source InputSourceLocator) RepairSourceLocator {
	state := &repairSourceForInput{
		repair: l,
		source: source,
	}
	result := RepairSourceLocator{
		coordinate: state,
	}
	return result
}

// SourceAt returns the repair source at index in the located repair's authoritative Sources order.
func (l RepairLocator) SourceAt(index int) RepairSourceLocator {
	state := &repairSourceAtIndex{
		repair: l,
		index:  index,
	}
	result := RepairSourceLocator{
		coordinate: state,
	}
	return result
}

// Present returns an outcome expectation that the repair coordinate resolves in the structured diagnostic report.
func (l RepairLocator) Present() OutcomeExpectation {
	e := repairPresence{
		repair: l,
	}
	return e
}

// PreservesMeaning returns an outcome expectation that the located repair is marked as preserving meaning.
func (l RepairLocator) PreservesMeaning() OutcomeExpectation {
	e := repairMeaning{
		repair: l,
	}
	return e
}

// Sensitive returns an outcome expectation that the located repair is marked sensitive. Mismatch reporting for
// sensitive repair data remains redacted.
func (l RepairLocator) Sensitive() OutcomeExpectation {
	e := repairSensitive{
		repair: l,
	}
	return e
}

// ProducerKindsExactly returns an outcome expectation that the located repair's source relationships exactly equal sources in
// authoritative order within the same diagnostic report.
func (l RepairLocator) ProducerKindsExactly(sources ...InputSourceLocator) OutcomeExpectation {
	sources = slices.Clone(sources)
	e := repairSources{
		repair:  l,
		sources: sources,
	}
	return e
}

// TextEditAt returns the text edit at index in the located repair source's authoritative TextEdits order.
func (l RepairSourceLocator) TextEditAt(index int) RepairTextEditLocator {
	editor := RepairTextEditLocator{
		source: l,
		index:  index,
	}
	return editor
}

// EntryEditAt returns the entry edit at index in the located repair source's authoritative EntryEdits order.
func (l RepairSourceLocator) EntryEditAt(index int) RepairEntryEditLocator {
	editor := RepairEntryEditLocator{
		source: l,
		index:  index,
	}
	return editor
}

// TextEditCount returns an outcome expectation that the located repair source carries exactly count text edits.
func (l RepairSourceLocator) TextEditCount(count int) OutcomeExpectation {
	e := textEditCount{
		source: l,
		count:  count,
	}
	return e
}

// EntryEditCount returns an outcome expectation that the located repair source carries exactly count entry edits.
func (l RepairSourceLocator) EntryEditCount(count int) OutcomeExpectation {
	e := entryEditCount{
		source: l,
		count:  count,
	}
	return e
}

// Span returns an outcome expectation that the located text edit has exactly span.
func (l RepairTextEditLocator) Span(span cli.InputSpan) OutcomeExpectation {
	e := textEditSpan{
		edit: l,
		span: span,
	}
	return e
}

// Replacement returns an outcome expectation that the located text edit carries exactly replacement.
func (l RepairTextEditLocator) Replacement(replacement cli.InputReplacement) OutcomeExpectation {
	replacement = snapshotInputReplacement(replacement)
	e := textEditReplacement{
		edit:        l,
		replacement: replacement,
	}
	return e
}

// Range returns an outcome expectation that the located entry edit has exactly the half-open input range [start, end).
func (l RepairEntryEditLocator) Range(start, end int) OutcomeExpectation {
	e := entryEditRange{
		edit:  l,
		start: start,
		end:   end,
	}
	return e
}

// EntriesExactly returns an outcome expectation that the located entry edit carries exactly entries in authoritative
// order.
func (l RepairEntryEditLocator) EntriesExactly(entries ...cli.InputReplacement) OutcomeExpectation {
	snapshot := make([]cli.InputReplacement, len(entries))
	for i, entry := range entries {
		snapshot[i] = snapshotInputReplacement(entry)
	}
	e := entryEditEntries{
		edit:    l,
		entries: snapshot,
	}
	return e
}

type repairCoordinate interface {
	repairCoordinate()
}

type repairAtIndex struct{ index int }

func (*repairAtIndex) repairCoordinate() {}

type repairInDiagnostic struct {
	diagnostic DiagnosticLocator
	index      int
}

func (*repairInDiagnostic) repairCoordinate() {}

type repairInNotice struct {
	notice NoticeLocator
	index  int
}

func (*repairInNotice) repairCoordinate() {}

type repairSourceCoordinate interface {
	repairSourceCoordinate()
	owner() RepairLocator
}

type repairSourceAtIndex struct {
	repair RepairLocator
	index  int
}

func (*repairSourceAtIndex) repairSourceCoordinate() {}
func (c *repairSourceAtIndex) owner() RepairLocator  { return c.repair }

type repairSourceForInput struct {
	repair RepairLocator
	source InputSourceLocator
}

func (*repairSourceForInput) repairSourceCoordinate() {}
func (c *repairSourceForInput) owner() RepairLocator  { return c.repair }

func (l RepairLocator) resolve[A diagnosticArtifact](artifact A) resolution[row[cli.InputRepair]] {
	report := diagnosticReport(artifact)
	switch c := l.coordinate.(type) {
	case *repairAtIndex:
		text := fmt.Sprintf("repair at index %d", c.index)
		subject := evaluationText(text)
		if c.index < len(report.Repairs) {
			repair := row[cli.InputRepair]{
				index:  c.index,
				record: report.Repairs[c.index],
			}
			r := resolution[row[cli.InputRepair]]{
				status:  resolutionFound,
				value:   repair,
				subject: subject,
			}
			return r
		}
		if report.Truncated {
			detail := observed(subjectDiagnosticReport, observationTruncated)
			r := resolution[row[cli.InputRepair]]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		detail := evaluationText("repair is absent")
		r := resolution[row[cli.InputRepair]]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	case *repairInDiagnostic:
		diagnostic := c.diagnostic.resolve(artifact)
		text := fmt.Sprintf("repair %d", c.index)
		noun := evaluationText(text)
		subject := qualifySubject(diagnostic.subject, noun)
		if diagnostic.status != resolutionFound {
			return diagnostic.project(row[cli.InputRepair]{}, subject)
		}
		indexes := diagnostic.value.record.RepairIndexes
		if c.index >= len(indexes) {
			detail := evaluationText("diagnostic repair relationship is absent")
			r := resolution[row[cli.InputRepair]]{
				status:  resolutionAbsent,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		index := indexes[c.index]
		if index < 0 || index >= len(report.Repairs) {
			detail := evaluationText("diagnostic references an unavailable repair")
			r := resolution[row[cli.InputRepair]]{
				subject: subject,
				detail:  detail,
			}
			return r
		}
		repair := row[cli.InputRepair]{
			index:  index,
			record: report.Repairs[index],
		}
		r := resolution[row[cli.InputRepair]]{
			status:  resolutionFound,
			value:   repair,
			subject: subject,
		}
		return r
	case *repairInNotice:
		text := fmt.Sprintf("repair %d", c.index)
		noun := evaluationText(text)
		i, ok := any(artifact).(cli.Inspection)
		if !ok {
			parent := c.notice.label()
			subject := qualifySubject(parent, noun)
			detail := evaluationText("artifact does not expose the notice lookup domain")
			r := resolution[row[cli.InputRepair]]{
				status:  resolutionNotProvable,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		notice := c.notice.inspection(i)
		subject := qualifySubject(notice.subject, noun)
		if notice.status != resolutionFound {
			return notice.project(row[cli.InputRepair]{}, subject)
		}
		indexes := notice.value.record.RepairIndexes
		if c.index >= len(indexes) {
			detail := evaluationText("notice repair relationship is absent")
			r := resolution[row[cli.InputRepair]]{
				status:  resolutionAbsent,
				subject: subject,
				detail:  detail,
			}
			return r
		}
		index := indexes[c.index]
		if index < 0 || index >= len(report.Repairs) {
			detail := evaluationText("notice references an unavailable repair")
			r := resolution[row[cli.InputRepair]]{
				subject: subject,
				detail:  detail,
			}
			return r
		}
		repair := row[cli.InputRepair]{
			index:  index,
			record: report.Repairs[index],
		}
		r := resolution[row[cli.InputRepair]]{
			status:  resolutionFound,
			value:   repair,
			subject: subject,
		}
		return r
	default:
		panic("clitest: invalid admitted repair coordinate")
	}
}

func (l RepairSourceLocator) resolve[A diagnosticArtifact](artifact A) resolution[cli.InputRepairSource] {
	owner := l.coordinate.owner()
	repair := owner.resolve(artifact)
	noun := evaluationText("source")
	if repair.status != resolutionFound {
		subject := qualifySubject(repair.subject, noun)
		return repair.project(cli.InputRepairSource{}, subject)
	}
	sources := repair.value.record.Sources
	switch c := l.coordinate.(type) {
	case *repairSourceAtIndex:
		subject := indexedSubject(noun, c.index, repair.subject)
		if c.index < len(sources) {
			return repair.project(sources[c.index], subject)
		}
		detail := evaluationText("repair source is absent")
		r := resolution[cli.InputRepairSource]{
			status:  resolutionAbsent,
			subject: subject,
			detail:  detail,
		}
		return r
	case *repairSourceForInput:
		subject := qualifySubject(repair.subject, noun)
		source := c.source.identity(artifact)
		if source.status != resolutionFound {
			label := qualifySubject(subject, source.subject)
			detail := withDetail("expected input-source locator could not be resolved: ", source.detail)
			r := resolution[cli.InputRepairSource]{
				status:  source.status,
				subject: label,
				detail:  detail,
			}
			return r
		}
		var count, index int
		for position, candidate := range sources {
			if candidate.Source == source.value {
				count++
				index = position
			}
		}
		switch count {
		case 1:
			return repair.project(sources[index], subject)
		case 0:
			detail := evaluationText("repair source is absent")
			r := resolution[cli.InputRepairSource]{
				status:  resolutionAbsent,
				subject: subject,
				detail:  detail,
			}
			return r
		default:
			detail := cardinalityField{
				name:  "matches repair source indexes",
				count: count,
			}
			r := resolution[cli.InputRepairSource]{
				status:  resolutionAmbiguous,
				subject: subject,
				detail:  detail,
			}
			return r
		}
	default:
		panic("clitest: invalid admitted repair-source coordinate")
	}
}

func (l RepairTextEditLocator) resolve[A diagnosticArtifact](artifact A) resolution[cli.InputTextEdit] {
	source := l.source.resolve(artifact)
	noun := evaluationText("text edit")
	subject := indexedSubject(noun, l.index, source.subject)
	if source.status != resolutionFound {
		return source.project(cli.InputTextEdit{}, subject)
	}
	if l.index < len(source.value.TextEdits) {
		return source.project(source.value.TextEdits[l.index], subject)
	}
	detail := evaluationText("text edit is absent")
	r := resolution[cli.InputTextEdit]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return r
}

func (l RepairEntryEditLocator) resolve[A diagnosticArtifact](artifact A) resolution[cli.InputEntryEdit] {
	source := l.source.resolve(artifact)
	noun := evaluationText("entry edit")
	subject := indexedSubject(noun, l.index, source.subject)
	if source.status != resolutionFound {
		return source.project(cli.InputEntryEdit{}, subject)
	}
	if l.index < len(source.value.EntryEdits) {
		return source.project(source.value.EntryEdits[l.index], subject)
	}
	detail := evaluationText("entry edit is absent")
	r := resolution[cli.InputEntryEdit]{
		status:  resolutionAbsent,
		subject: subject,
		detail:  detail,
	}
	return r
}

func (repairsExactly) diagnosticReportExpectation() {}

func (e repairsExactly) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	subject := evaluationText("diagnostic repairs")
	if report.Truncated {
		expected := evaluationText("exact ordered collection")
		detail := observed(subjectDiagnosticReport, observationTruncated)
		return notProvableResult(subject, expected, detail)
	}
	resolve := func(l RepairLocator) resolution[int] {
		r := l.resolve(report)
		return r.project(r.value.index, r.subject)
	}
	c := compareOrdinals(len(report.Repairs), e.repairs, resolve)
	if c.unresolved != nil {
		failure := c.unresolved
		text := fmt.Sprintf("repair %d resolvable", failure.index)
		expected := evaluationText(text)
		r := failure.operand
		r.subject = subject
		return r.failure(expected)
	}
	if c.expectedCount != c.actualCount {
		want := fmt.Sprintf("count=%d", c.expectedCount)
		seen := fmt.Sprintf("count=%d", c.actualCount)
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	if c.mismatch != nil {
		index := c.mismatch.index
		want := fmt.Sprintf("repair-index[%d]=%d", index, index)
		seen := fmt.Sprintf("repair-index[%d]=%d", index, c.mismatch.resolved)
		expected := evaluationText(want)
		actual := evaluationText(seen)
		return disprovedResult(subject, expected, actual)
	}
	return provedResult
}

func (l RepairLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case *repairAtIndex:
		return c.index >= 0
	case *repairInDiagnostic:
		if c.index < 0 {
			return false
		}
		return c.diagnostic.valid()
	case *repairInNotice:
		if c.index < 0 {
			return false
		}
		if !c.notice.coordinateValid() {
			return false
		}
		return c.notice.subjectValid()
	default:
		return false
	}
}

func (l RepairLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	subject := evaluationText("repair")
	detail := evaluationText("invalid repair locator")
	return subject, detail
}

func (l RepairLocator) label() evaluationField {
	subject := evaluationText("repair")
	switch c := l.coordinate.(type) {
	case *repairAtIndex:
		return subjectAt(subject, c.index)
	case *repairInDiagnostic:
		parent := c.diagnostic.label()
		return indexedSubject(subject, c.index, parent)
	case *repairInNotice:
		parent := c.notice.label()
		return indexedSubject(subject, c.index, parent)
	default:
		return subject
	}
}

func (l RepairSourceLocator) valid() bool {
	switch c := l.coordinate.(type) {
	case *repairSourceAtIndex:
		if c.index < 0 {
			return false
		}
		return c.repair.valid()
	case *repairSourceForInput:
		if !c.source.valid() {
			return false
		}
		return c.repair.valid()
	default:
		return false
	}
}

func (l RepairSourceLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	detail := observed(subjectRepairSource, observationInvalidLocator)
	return subjectRepairSource, detail
}

func (l RepairTextEditLocator) invalid() (evaluationField, evaluationField) {
	if l.index >= 0 && l.source.valid() {
		return nil, nil
	}
	subject := evaluationText("repair text edit")
	detail := observed(subjectRepairSource, observationInvalidLocator)
	return subject, detail
}

func (l RepairEntryEditLocator) invalid() (evaluationField, evaluationField) {
	if l.index >= 0 && l.source.valid() {
		return nil, nil
	}
	subject := evaluationText("repair entry edit")
	detail := observed(subjectRepairSource, observationInvalidLocator)
	return subject, detail
}

func (l RepairLocator) invalidFor(expected evaluationField) (evaluationResult, bool) {
	subject := evaluationText("repair")
	missing := evaluationText("invalid repair locator")
	return operandFailure(subject, expected, missing, l)
}

type repairPresence struct {
	repair RepairLocator
}

func (repairPresence) inspectionExpectation() {}

func (e repairPresence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.repair.resolve(i)
	return e.evaluate(r)
}

func (repairPresence) completionExpectation() {}

func (e repairPresence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairPresence) diagnosticReportExpectation() {}

func (e repairPresence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairPresence) requirement() evaluationField {
	return evaluationText("present")
}

func (e repairPresence) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.repair.invalidFor(expected)
}

func (e repairPresence) evaluate(r resolution[row[cli.InputRepair]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return provedResult
}

type repairMeaning struct {
	repair RepairLocator
}

func (repairMeaning) inspectionExpectation() {}

func (e repairMeaning) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.repair.resolve(i)
	return e.evaluate(r)
}

func (repairMeaning) completionExpectation() {}

func (e repairMeaning) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairMeaning) diagnosticReportExpectation() {}

func (e repairMeaning) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairMeaning) requirement() evaluationField {
	return evaluationText("preserves meaning")
}

func (e repairMeaning) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.repair.invalidFor(expected)
}

func (e repairMeaning) evaluate(r resolution[row[cli.InputRepair]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.PreservesMeaning {
		return provedResult
	}
	field := evaluationText("false")
	actual := redactedOutcomeField(r.value.record.Sensitive, field)
	return disprovedResult(r.subject, expected, actual)
}

type repairSensitive struct {
	repair RepairLocator
}

func (repairSensitive) inspectionExpectation() {}

func (e repairSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.repair.resolve(i)
	return e.evaluate(r)
}

func (repairSensitive) completionExpectation() {}

func (e repairSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairSensitive) diagnosticReportExpectation() {}

func (e repairSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.repair.resolve(report)
	return e.evaluate(r)
}

func (repairSensitive) requirement() evaluationField {
	return requirementSensitive
}

func (e repairSensitive) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.repair.invalidFor(expected)
}

func (e repairSensitive) evaluate(r resolution[row[cli.InputRepair]]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.record.Sensitive {
		return provedResult
	}
	actual := evaluationText("not sensitive")
	return disprovedResult(r.subject, expected, actual)
}

type repairSources struct {
	repair  RepairLocator
	sources []InputSourceLocator
}

func (repairSources) inspectionExpectation() {}

func (e repairSources) evaluateInspection(i cli.Inspection) evaluationResult {
	return e.evaluate(i)
}

func (repairSources) completionExpectation() {}

func (e repairSources) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	return e.evaluate(report)
}

func (repairSources) diagnosticReportExpectation() {}

func (e repairSources) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	return e.evaluate(report)
}

func (repairSources) requirement() evaluationField {
	return evaluationText("exact repair sources in authoritative order")
}

func (e repairSources) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	if outcome, invalid := e.repair.invalidFor(expected); invalid {
		return outcome, true
	}
	subject := e.repair.label()
	missing := observed(subjectInputSource, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.sources)
}

func (e repairSources) evaluate[A diagnosticArtifact](a A) evaluationResult {
	r := e.repair.resolve(a)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	resolve := func(source InputSourceLocator) resolution[cli.InputSourceID] {
		id := source.identity(a)
		id.subject = relationCoordinate(id.subject)
		return id
	}
	sources := r.value.record.Sources
	at := func(index int) cli.InputSourceID {
		return sources[index].Source
	}
	c := compareAdmitted(len(sources), e.sources, resolve, at)
	return c.compareAs(r.subject, expected, "sources")
}

type textEditCount struct {
	source RepairSourceLocator
	count  int
}

func (textEditCount) inspectionExpectation() {}

func (e textEditCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (textEditCount) completionExpectation() {}

func (e textEditCount) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (textEditCount) diagnosticReportExpectation() {}

func (e textEditCount) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e textEditCount) requirement() evaluationField {
	text := fmt.Sprintf("text edit count %d", e.count)
	return evaluationText(text)
}

func (e textEditCount) invalid() (evaluationResult, bool) {
	if subject, detail := e.source.invalid(); detail != nil {
		expected := evaluationText("repair source")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e textEditCount) evaluate(r resolution[cli.InputRepairSource]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	count := len(r.value.TextEdits)
	if count == e.count {
		return provedResult
	}
	text := fmt.Sprintf("text edit count %d", count)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type entryEditCount struct {
	source RepairSourceLocator
	count  int
}

func (entryEditCount) inspectionExpectation() {}

func (e entryEditCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (entryEditCount) completionExpectation() {}

func (e entryEditCount) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (entryEditCount) diagnosticReportExpectation() {}

func (e entryEditCount) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e entryEditCount) requirement() evaluationField {
	text := fmt.Sprintf("entry edit count %d", e.count)
	return evaluationText(text)
}

func (e entryEditCount) invalid() (evaluationResult, bool) {
	if subject, detail := e.source.invalid(); detail != nil {
		expected := evaluationText("repair source")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e entryEditCount) evaluate(r resolution[cli.InputRepairSource]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	count := len(r.value.EntryEdits)
	if count == e.count {
		return provedResult
	}
	text := fmt.Sprintf("entry edit count %d", count)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type textEditSpan struct {
	edit RepairTextEditLocator
	span cli.InputSpan
}

func (textEditSpan) inspectionExpectation() {}

func (e textEditSpan) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.edit.resolve(i)
	return e.evaluate(r)
}

func (textEditSpan) completionExpectation() {}

func (e textEditSpan) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (textEditSpan) diagnosticReportExpectation() {}

func (e textEditSpan) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (e textEditSpan) requirement() evaluationField {
	return inputSpanField(e.span)
}

func (e textEditSpan) invalid() (evaluationResult, bool) {
	if subject, detail := e.edit.invalid(); detail != nil {
		expected := evaluationText("repair text edit")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e textEditSpan) evaluate(r resolution[cli.InputTextEdit]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Span == e.span {
		return provedResult
	}
	actual := inputSpanField(r.value.Span)
	return disprovedResult(r.subject, expected, actual)
}

type textEditReplacement struct {
	edit        RepairTextEditLocator
	replacement cli.InputReplacement
}

func (textEditReplacement) inspectionExpectation() {}

func (e textEditReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.edit.resolve(i)
	return e.evaluate(r)
}

func (textEditReplacement) completionExpectation() {}

func (e textEditReplacement) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (textEditReplacement) diagnosticReportExpectation() {}

func (e textEditReplacement) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (textEditReplacement) requirement() evaluationField {
	return evaluationText("exact replacement")
}

func (e textEditReplacement) invalid() (evaluationResult, bool) {
	if subject, detail := e.edit.invalid(); detail != nil {
		expected := evaluationText("repair text edit")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e textEditReplacement) evaluate(r resolution[cli.InputTextEdit]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if equalInputReplacement(r.value.Replacement, e.replacement) {
		return provedResult
	}
	actual := evaluationText("replacement differs")
	return disprovedResult(r.subject, expected, actual)
}

type entryEditRange struct {
	edit       RepairEntryEditLocator
	start, end int
}

func (entryEditRange) inspectionExpectation() {}

func (e entryEditRange) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.edit.resolve(i)
	return e.evaluate(r)
}

func (entryEditRange) completionExpectation() {}

func (e entryEditRange) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (entryEditRange) diagnosticReportExpectation() {}

func (e entryEditRange) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (e entryEditRange) requirement() evaluationField {
	text := fmt.Sprintf("range [%d,%d)", e.start, e.end)
	return evaluationText(text)
}

func (e entryEditRange) invalid() (evaluationResult, bool) {
	if subject, detail := e.edit.invalid(); detail != nil {
		expected := evaluationText("repair entry edit")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e entryEditRange) evaluate(r resolution[cli.InputEntryEdit]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Start == e.start && r.value.End == e.end {
		return provedResult
	}
	text := fmt.Sprintf("range [%d,%d)", r.value.Start, r.value.End)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

type entryEditEntries struct {
	edit    RepairEntryEditLocator
	entries []cli.InputReplacement
}

func (entryEditEntries) inspectionExpectation() {}

func (e entryEditEntries) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.edit.resolve(i)
	return e.evaluate(r)
}

func (entryEditEntries) completionExpectation() {}

func (e entryEditEntries) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (entryEditEntries) diagnosticReportExpectation() {}

func (e entryEditEntries) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.edit.resolve(report)
	return e.evaluate(r)
}

func (entryEditEntries) requirement() evaluationField {
	return evaluationText("exact replacement entries")
}

func (e entryEditEntries) invalid() (evaluationResult, bool) {
	if subject, detail := e.edit.invalid(); detail != nil {
		expected := evaluationText("repair entry edit")
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e entryEditEntries) evaluate(r resolution[cli.InputEntryEdit]) evaluationResult {
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if equalReplacements(r.value.Entries, e.entries) {
		return provedResult
	}
	actual := evaluationText("replacement entries differ")
	return disprovedResult(r.subject, expected, actual)
}
