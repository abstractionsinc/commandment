package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// NoticeSubject is the closed set of semantic subjects that can identify a
// Notice expectation target.
type NoticeSubject interface{ noticeSubject() }

// NoticeLocator identifies one structured Notice for clitest semantic expectation. Its
// zero value is invalid.
type NoticeLocator struct {
	_          [0]func()
	coordinate noticeCoordinate

	advisorySet bool
	advisory    cli.AdvisoryCode
	subjectSet  bool
	subject     NoticeSubject
}

// NoticesExactly checks the complete ordered Notice collection in Inspection.
// Exact absence or membership is not inferred from incomplete observation.
func NoticesExactly(notices ...NoticeLocator) InspectionExpectation {
	notices = slices.Clone(notices)
	e := noticesExactly{
		notices: notices,
	}
	return e
}

// Notice returns an expected coordinate for the unique structured Notice with code in an Inspection observation.
// Duplicate matches are ambiguous, and truncation prevents absence from being assumed.
func Notice(code cli.NoticeCode) NoticeLocator {
	l := NoticeLocator{
		coordinate: noticeByCode{
			code: code,
		},
	}
	return l
}

// NoticeAt returns an expected coordinate for the Notice at index in Inspection.Notices authoritative order. An
// out-of-range coordinate in a truncated Inspection remains not provable.
func NoticeAt(index int) NoticeLocator {
	l := NoticeLocator{
		coordinate: noticeAt{
			index: index,
		},
	}
	return l
}

// Message returns an Inspection expectation that the located Notice message exactly equals expected.
// When the Notice is sensitive, mismatch reporting redacts both expected and observed presentation text.
func (l NoticeLocator) Message(expected string) InspectionExpectation {
	e := noticeMessage{
		notice: l,
		text:   expected,
	}
	return e
}

// Reason returns an Inspection expectation that the located Notice reason exactly equals expected.
// When the Notice is sensitive, mismatch reporting redacts both expected and observed presentation text.
func (l NoticeLocator) Reason(expected string) InspectionExpectation {
	e := noticeReason{
		notice: l,
		text:   expected,
	}
	return e
}

// Hint returns an Inspection expectation that the located Notice hint exactly equals expected.
// When the Notice is sensitive, mismatch reporting redacts both expected and observed presentation text.
func (l NoticeLocator) Hint(expected string) InspectionExpectation {
	e := noticeHint{
		notice: l,
		text:   expected,
	}
	return e
}

// SubjectRedacted returns an Inspection expectation that the located Notice is sensitive and its public Subject
// presentation is empty.
// It checks the redacted public observation rather than attempting to reconstruct the hidden subject.
func (l NoticeLocator) SubjectRedacted() InspectionExpectation {
	e := noticeSubjectRedacted{
		notice: l,
	}
	return e
}

// On refines a Notice coordinate by the structured public subject identity carried by the Inspection observation. It
// does not derive subject identity from Notice presentation text.
func (l NoticeLocator) On(subject NoticeSubject) NoticeLocator {
	if l.coordinate == nil {
		return NoticeLocator{}
	}
	l.subjectSet = true
	l.subject = subject
	return l
}

// Advisory refines the Notice coordinate to the exact AdvisoryCode relationship carried by the Notice observation.
func (l NoticeLocator) Advisory(code cli.AdvisoryCode) NoticeLocator {
	if l.coordinate == nil {
		return NoticeLocator{}
	}
	l.advisorySet = true
	l.advisory = code
	return l
}

// RepairAt returns the repair at index in the located Notice's ordered RepairIndexes relationship in the same
// Inspection observation.
func (l NoticeLocator) RepairAt(index int) RepairLocator {
	state := &repairInNotice{
		notice: l,
		index:  index,
	}
	result := RepairLocator{
		coordinate: state,
	}
	return result
}

// Present returns an Inspection expectation that the Notice coordinate resolves in the returned Inspection.
func (l NoticeLocator) Present() InspectionExpectation {
	e := noticePresence{
		notice: l,
	}
	return e
}

// Code returns an Inspection expectation that the located Notice carries exactly code.
func (l NoticeLocator) Code(code cli.NoticeCode) InspectionExpectation {
	e := noticeCode{
		notice: l,
		code:   code,
	}
	return e
}

// Absent returns an Inspection expectation that the Notice coordinate is absent from a complete Inspection. A truncated
// Inspection cannot establish that absence.
func (l NoticeLocator) Absent() InspectionExpectation {
	e := noticeAbsent{
		notice: l,
	}
	return e
}

// Severity returns an Inspection expectation that the located Notice carries exactly severity.
func (l NoticeLocator) Severity(severity cli.NoticeSeverity) InspectionExpectation {
	e := noticeSeverity{
		notice:   l,
		severity: severity,
	}
	return e
}

// Suppression returns an Inspection expectation that the located Notice carries exactly status as its suppression
// state.
func (l NoticeLocator) Suppression(disposition cli.NoticeSuppressionDisposition) InspectionExpectation {
	e := noticeSuppression{
		notice:      l,
		suppression: disposition,
	}
	return e
}

// Sensitive returns an Inspection expectation that the located Notice is marked sensitive. It checks the structured
// sensitivity marker and does not require or expose protected presentation text.
func (l NoticeLocator) Sensitive() InspectionExpectation {
	e := noticeSensitive{
		notice: l,
	}
	return e
}

// ReplacedBy returns an Inspection expectation that the Notice's structured Replacement.Target equals the declaration
// selected by replacement under the same Inspection carrier. The expected locator remains test configuration, not
// provenance evidence.
func (l NoticeLocator) ReplacedBy(replacement DeclarationIdentityLocator) InspectionExpectation {
	e := noticeReplacement{
		notice:      l,
		replacement: replacement,
	}
	return e
}

// SuppressedByExactly returns an Inspection expectation that the Notice's suppression relationships exactly equal
// suppressions in authoritative order, after each expected suppression resolves in the same Inspection.
func (l NoticeLocator) SuppressedByExactly(suppressions ...NoticeSuppressionLocator) InspectionExpectation {
	suppressions = slices.Clone(suppressions)
	e := noticeSuppressions{
		notice:       l,
		suppressions: suppressions,
	}
	return e
}

// RepairCount returns an Inspection expectation that the Notice carries exactly count repair relationships.
func (l NoticeLocator) RepairCount(count int) InspectionExpectation {
	e := noticeRepairCount{
		notice: l,
		count:  count,
	}
	return e
}

type noticeSubject struct {
	command     cli.CommandID
	declaration cli.DeclarationIdentity
}

type noticeMessage struct {
	notice NoticeLocator
	text   string
}

type noticeReason struct {
	notice NoticeLocator
	text   string
}

type noticeHint struct {
	notice NoticeLocator
	text   string
}

type noticeSubjectRedacted struct {
	notice NoticeLocator
}

type noticePresence struct {
	notice NoticeLocator
}

type noticeCode struct {
	notice NoticeLocator
	code   cli.NoticeCode
}

type noticeAbsent struct {
	notice NoticeLocator
}

type noticeSeverity struct {
	notice   NoticeLocator
	severity cli.NoticeSeverity
}

type noticeSuppression struct {
	notice      NoticeLocator
	suppression cli.NoticeSuppressionDisposition
}

type noticeSensitive struct {
	notice NoticeLocator
}

type noticeReplacement struct {
	notice      NoticeLocator
	replacement DeclarationIdentityLocator
}

type noticeSuppressions struct {
	notice       NoticeLocator
	suppressions []NoticeSuppressionLocator
}

type noticeRepairCount struct {
	notice NoticeLocator
	count  int
}

type noticesExactly struct {
	notices []NoticeLocator
}

type noticeCoordinate interface{ noticeCoordinate() }

type noticeByCode struct{ code cli.NoticeCode }

type noticeAt struct{ index int }

func (noticeByCode) noticeCoordinate() {}
func (noticeAt) noticeCoordinate()     {}

func noticeSubjectID(subject NoticeSubject, i cli.Inspection) resolution[noticeSubject] {
	switch subject := subject.(type) {
	case CommandLocator:
		id := subject.admittedID(i)
		value := noticeSubject{
			command: id.value,
		}
		return id.project(value, id.subject)
	case DeclarationIdentityLocator:
		declaration := inspectionIdentity(subject, i)
		r := resolution[noticeSubject]{
			status: declaration.status,
			detail: declaration.detail,
		}
		if r.status == resolutionFound {
			r.value.declaration = declaration.value
		}
		return r
	default:
		r := resolution[noticeSubject]{
			status: resolutionInvalid,
			detail: evaluationText("invalid notice subject locator"),
		}
		return r
	}
}

func (l NoticeLocator) label() evaluationField {
	if l.coordinate == nil {
		return evaluationText(noticeLabel)
	}
	switch coordinate := l.coordinate.(type) {
	case noticeAt:
		return subjectAt(subjectNotice, coordinate.index)
	case noticeByCode:
		return subjectNamed(subjectNotice, string(coordinate.code))
	default:
		return subjectNamed(subjectNotice, "")
	}
}

func (l NoticeLocator) matches(subject noticeSubject, notice cli.NoticeInspection) bool {
	if l.advisorySet && notice.AdvisoryCode != l.advisory {
		return false
	}
	if !l.subjectSet {
		return true
	}
	if subject.declaration.Kind != cli.DeclarationKindUnknown {
		return notice.Declaration == subject.declaration
	}
	return notice.Command == subject.command
}

// Research alternative: a Notice cannot belong to a command absent from
// an authoritative declaration catalog. This is independent of Notice
// collection closure. A retained matching Notice remains positive evidence.
func noticeCommandSubjectAbsent(subject noticeSubject, i cli.Inspection) bool {
	if subject.command == 0 {
		return false
	}
	if _, present := i.Commands[subject.command]; present {
		return false
	}
	complete := catalogGap(i) == nil
	return complete
}

func (l NoticeLocator) inspection(i cli.Inspection) resolution[row[cli.NoticeInspection]] {
	label := l.label()
	var subject noticeSubject
	if l.subjectSet {
		resolved := noticeSubjectID(l.subject, i)
		if resolved.status != resolutionFound {
			return resolved.project(row[cli.NoticeInspection]{}, label)
		}
		subject = resolved.value
	}
	switch c := l.coordinate.(type) {
	case noticeAt:
		if c.index >= len(i.Notices) {
			if gap := noticeGap(i); gap != nil && !noticeCommandSubjectAbsent(subject, i) {
				r := resolution[row[cli.NoticeInspection]]{
					status:  resolutionNotProvable,
					subject: label,
					detail:  gap,
				}
				return r
			}
			detail := evaluationText("notice is absent")
			r := resolution[row[cli.NoticeInspection]]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		notice := i.Notices[c.index]
		if !l.matches(subject, notice) {
			detail := evaluationText("notice is absent")
			r := resolution[row[cli.NoticeInspection]]{
				status:  resolutionAbsent,
				subject: label,
				detail:  detail,
			}
			return r
		}
		item := row[cli.NoticeInspection]{
			index:  c.index,
			record: notice,
		}
		r := resolution[row[cli.NoticeInspection]]{
			status:  resolutionFound,
			value:   item,
			subject: label,
		}
		return r
	case noticeByCode:
		var first, count int
		for index, notice := range i.Notices {
			if notice.Code != c.code {
				continue
			}
			if !l.matches(subject, notice) {
				continue
			}
			if count == 0 {
				first = index
			}
			count++
		}
		if count > 1 {
			detail := cardinalityField{
				name:  "matches notice indexes",
				count: count,
			}
			r := resolution[row[cli.NoticeInspection]]{
				status:  resolutionAmbiguous,
				subject: label,
				detail:  detail,
			}
			return r
		}
		gap := noticeGap(i)
		if count == 1 && gap == nil {
			item := row[cli.NoticeInspection]{
				index:  first,
				record: i.Notices[first],
			}
			r := resolution[row[cli.NoticeInspection]]{
				status:  resolutionFound,
				value:   item,
				subject: label,
			}
			return r
		}
		if gap != nil && (count != 0 || !noticeCommandSubjectAbsent(subject, i)) {
			r := resolution[row[cli.NoticeInspection]]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  gap,
			}
			return r
		}
		detail := evaluationText("notice is absent")
		r := resolution[row[cli.NoticeInspection]]{
			status:  resolutionAbsent,
			subject: label,
			detail:  detail,
		}
		return r
	default:
		panic("clitest: invalid admitted notice coordinate")
	}
}

func (noticeMatchField) evaluationField() {}

func (l NoticeLocator) invalidFor(expected evaluationField) (evaluationResult, bool) {
	if subject, detail := l.invalid(); detail != nil {
		outcome := disprovedResult(subject, expected, detail)
		return outcome, true
	}
	return evaluationResult{}, false
}

func compareNoticeText(r resolution[row[cli.NoticeInspection]], name, expected, actual string) evaluationResult {
	field := evaluationText(name)
	if r.status != resolutionFound {
		return r.failure(field)
	}
	if actual == expected {
		return provedResult
	}
	if r.value.record.Sensitive {
		redacted := evaluationText(name + "=<redacted>")
		return disprovedResult(r.subject, redacted, redacted)
	}
	expectedText := quotedTextField(expected)
	actualText := quotedTextField(actual)
	requirement := property(field, expectedText)
	witness := property(field, actualText)
	return disprovedResult(r.subject, requirement, witness)
}

func (noticeMessage) inspectionExpectation() {}

func (e noticeMessage) invalid() (evaluationResult, bool) {
	expected := evaluationText("notice presentation")
	return e.notice.invalidFor(expected)
}

func (e noticeMessage) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	return compareNoticeText(r, "message", e.text, r.value.record.Message)
}

func (noticeReason) inspectionExpectation() {}

func (e noticeReason) invalid() (evaluationResult, bool) {
	expected := evaluationText("notice presentation")
	return e.notice.invalidFor(expected)
}

func (e noticeReason) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	return compareNoticeText(r, "reason", e.text, r.value.record.Reason)
}

func (noticeHint) inspectionExpectation() {}

func (e noticeHint) invalid() (evaluationResult, bool) {
	expected := evaluationText("notice presentation")
	return e.notice.invalidFor(expected)
}

func (e noticeHint) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	return compareNoticeText(r, "hint", e.text, r.value.record.Hint)
}

func (noticeSubjectRedacted) inspectionExpectation() {}

func (e noticeSubjectRedacted) invalid() (evaluationResult, bool) {
	expected := evaluationText("notice presentation")
	return e.notice.invalidFor(expected)
}

func (e noticeSubjectRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := evaluationText("subject redacted")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	notice := r.value.record
	if notice.Sensitive && notice.Subject == "" {
		return provedResult
	}
	text := fmt.Sprintf("sensitive=%t; subject-redacted=%t", notice.Sensitive, notice.Subject == "")
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (noticePresence) inspectionExpectation() {}

func (noticePresence) requirement() evaluationField {
	return evaluationText("present")
}

func (e noticePresence) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticePresence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	return provedResult
}

func (noticeCode) inspectionExpectation() {}

func (e noticeCode) requirement() evaluationField {
	name := evaluationText("code")
	field := evaluationText(e.code)
	return property(name, field)
}

func (e noticeCode) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticeCode) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Code == e.code {
		return provedResult
	}
	name := evaluationText("code")
	field := evaluationText(v.Code)
	actual := property(name, field)
	return disprovedResult(subject, expected, actual)
}

func (noticeAbsent) inspectionExpectation() {}

func (e noticeAbsent) invalid() (evaluationResult, bool) {
	expected := evaluationText("notice absence")
	return e.notice.invalidFor(expected)
}

func (e noticeAbsent) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	switch r.status {
	case resolutionAbsent:
		return provedResult
	case resolutionFound:
		actual := evaluationText("notice is present")
		return disprovedResult(r.subject, requirementAbsent, actual)
	default:
		return r.failure(requirementAbsent)
	}
}

func (noticeSeverity) inspectionExpectation() {}

func (e noticeSeverity) requirement() evaluationField {
	text := fmt.Sprintf("severity %v", e.severity)
	return evaluationText(text)
}

func (e noticeSeverity) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticeSeverity) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Severity == e.severity {
		return provedResult
	}
	text := fmt.Sprintf("severity %v", v.Severity)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

func (noticeSuppression) inspectionExpectation() {}

func (e noticeSuppression) requirement() evaluationField {
	text := fmt.Sprintf("suppression %v", e.suppression)
	return evaluationText(text)
}

func (e noticeSuppression) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticeSuppression) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Suppression == e.suppression {
		return provedResult
	}
	text := fmt.Sprintf("suppression %v", v.Suppression)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

func (noticeSensitive) inspectionExpectation() {}

func (noticeSensitive) requirement() evaluationField {
	return requirementSensitive
}

func (e noticeSensitive) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticeSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Sensitive {
		return provedResult
	}
	actual := evaluationText("sensitive=false")
	return disprovedResult(subject, expected, actual)
}

func (noticeReplacement) inspectionExpectation() {}

func (noticeReplacement) requirement() evaluationField {
	return requirementRequestedReplacement
}

func (e noticeReplacement) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	if outcome, invalid := e.notice.invalidFor(expected); invalid {
		return outcome, true
	}
	subject := e.notice.label()
	if !validDeclaration(e.replacement) {
		actual := observed(subjectDeclaration, observationInvalidLocator)
		outcome := disprovedResult(subject, expected, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (e noticeReplacement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Replacement == nil {
		actual := replacementWitness(nil)
		return disprovedResult(subject, expected, actual)
	}
	resolved := inspectionIdentity(e.replacement, i)
	if resolved.status != resolutionFound {
		resolved.subject = subject
		resolved.detail = declarationResolutionCause(resolved.status)
		return resolved.failure(expected)
	}
	if v.Replacement.Target == resolved.value {
		return provedResult
	}
	if !v.Sensitive {
		coordinate := inspectionDeclarationWitness(resolved.value, i)
		name := relationCoordinate(coordinate)
		expected = qualifySubject(expected, name)
	}
	if v.Sensitive {
		actual := evaluationText("value differs (redacted)")
		return disprovedResult(subject, expected, actual)
	}
	actual := replacementWitness(v.Replacement)
	return disprovedResult(subject, expected, actual)
}

func (noticeSuppressions) inspectionExpectation() {}

func (noticeSuppressions) requirement() evaluationField {
	return evaluationText("suppressions exactly")
}

func (e noticeSuppressions) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	if outcome, invalid := e.notice.invalidFor(expected); invalid {
		return outcome, true
	}
	subject := e.notice.label()
	missing := observed(subjectNoticeSuppression, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.suppressions)
}

func (e noticeSuppressions) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if v.Suppression == cli.NoticeSuppressionUnknown || (v.Suppression == cli.NoticeSuppressionSuppressed && !noticeAnalysisComplete(i)) {
		detail := evaluationText("notice suppression is incomplete")
		return notProvableResult(subject, expected, detail)
	}
	resolve := func(l NoticeSuppressionLocator) resolution[cli.NoticeSuppressionLocator] {
		member := l.inspectionMember(i)
		if member.status != resolutionFound {
			coordinate := relationCoordinate(member.subject)
			return member.project(cli.NoticeSuppressionLocator{}, coordinate)
		}
		identity := cli.NoticeSuppressionLocator{
			Command: member.value.record.Command,
			Index:   member.value.position.index,
		}
		result := resolution[cli.NoticeSuppressionLocator]{
			status: resolutionFound,
			value:  identity,
		}
		return result
	}
	c := compareOrder(v.SuppressedBy, e.suppressions, resolve)
	return c.compareAs(subject, expected, "notice suppressions")
}

func (noticeRepairCount) inspectionExpectation() {}

func (e noticeRepairCount) requirement() evaluationField {
	text := fmt.Sprintf("repair count %d", e.count)
	return evaluationText(text)
}

func (e noticeRepairCount) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return e.notice.invalidFor(expected)
}

func (e noticeRepairCount) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.notice.inspection(i)
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	v := r.value.record
	subject := r.subject
	if len(v.RepairIndexes) == e.count {
		return provedResult
	}
	text := fmt.Sprintf("repair count %d", len(v.RepairIndexes))
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

func (noticesExactly) inspectionExpectation() {}

func (e noticesExactly) evaluateInspection(i cli.Inspection) evaluationResult {
	subject := evaluationText("notices")
	if gap := noticeGap(i); gap != nil {
		requirement := evaluationText("exact ordered collection")
		return notProvableResult(subject, requirement, gap)
	}
	resolve := func(l NoticeLocator) resolution[int] {
		r := l.inspection(i)
		return r.project(r.value.index, r.subject)
	}
	c := compareOrdinals(len(i.Notices), e.notices, resolve)
	if c.unresolved != nil {
		requirement := evaluationText("notice in exact collection")
		return c.unresolved.operand.failure(requirement)
	}
	if c.matches() {
		return provedResult
	}
	return c.difference(subject, "notice indexes")
}

func (e noticesExactly) invalid() (evaluationResult, bool) {
	subject := evaluationText(noticeLabel)
	expected := evaluationText("exact notice collection")
	missing := observed(subjectNotice, observationInvalidLocator)
	return listFailure(subject, expected, missing, e.notices)
}

// Notice production precedes signal planning and execution admission. A completed
// structural action intentionally produces no invocation Notices. A retained
// prefix alone cannot establish uniqueness or exhaustion.
func noticeGap(i cli.Inspection) evaluationField {
	if i.Truncated {
		return observed(subjectInspection, observationTruncated)
	}
	if !noticeAnalysisComplete(i) {
		return evaluationText("notice observation domain is incomplete")
	}
	return nil
}

func noticeAnalysisComplete(i cli.Inspection) bool {
	return i.Status == cli.InspectionStatusReady || signalPlanEstablished(i.SignalSource.Status)
}

func (l NoticeLocator) coordinateValid() bool {
	switch c := l.coordinate.(type) {
	case noticeAt:
		return c.index >= 0
	case noticeByCode:
		return true
	default:
		return false
	}
}

func (l NoticeLocator) subjectValid() bool {
	if !l.subjectSet {
		return true
	}
	switch subject := l.subject.(type) {
	case CommandLocator:
		return subject.valid()
	case DeclarationIdentityLocator:
		return validDeclaration(subject)
	default:
		return false
	}
}

func (l NoticeLocator) invalid() (evaluationField, evaluationField) {
	if !l.coordinateValid() {
		subject := l.label()
		if l.coordinate == nil {
			subject = evaluationText(noticeLabel)
		}
		detail := observed(subjectNotice, observationInvalidLocator)
		return subject, detail
	}
	if !l.subjectValid() {
		subject := l.label()
		detail := evaluationText("invalid notice subject locator")
		return subject, detail
	}
	return nil, nil
}
