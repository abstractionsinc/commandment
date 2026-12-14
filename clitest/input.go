package clitest

import (
	"fmt"
	"slices"

	"github.com/abstractionsinc/commandment/cli"
)

// TokenOwner is the closed set of public semantic subjects that can own an
// input token in expectation relationships.
type TokenOwner interface{ tokenOwner() }

// InputSourceLocator identifies one public input source for clitest semantic
// expectation. Its zero value is invalid.
type InputSourceLocator struct {
	_          [0]func()
	coordinate sourceCoordinate
}

// InputOriginLocator identifies one public input origin for clitest semantic
// expectation. Its zero value is invalid.
type InputOriginLocator struct {
	_          [0]func()
	coordinate originCoordinate
}

// TokenLocator identifies one analyzed input token for clitest semantic expectation.
// Its zero value is invalid.
type TokenLocator struct {
	_     [0]func()
	index int
	valid bool
}

// InputSource returns an input-source locator selecting exactly one observed source of kind.
// InputSourceID is artifact-local, so this human locator uses the public source kind and rejects ambiguity instead of
// manufacturing cross-operation identity.
func InputSource(kind cli.InputKind) InputSourceLocator {
	state := &sourceByKind{
		kind: kind,
	}
	locator := InputSourceLocator{
		coordinate: state,
	}
	return locator
}

// InputSourceByKey returns an input-source locator selecting exactly one observed source with kind and key.
// Key is source metadata used to disambiguate within the current detached observation; it is not a declaration
// identity.
func InputSourceByKey(kind cli.InputKind, key string) InputSourceLocator {
	state := &sourceByKind{
		kind: kind,
		key:  &key,
	}
	locator := InputSourceLocator{
		coordinate: state,
	}
	return locator
}

// InspectionObservedInputSourcesExactly returns an Inspection expectation that the sources of kind present in the
// returned Inspection source map have exactly the supplied distinct semantic members.
// The expectation concerns observed map membership; InputSource map iteration order is not semantic.
func InspectionObservedInputSourcesExactly(kind cli.InputKind, sources ...InputSourceLocator) InspectionExpectation {
	sources = slices.Clone(sources)
	expectation := inspectionObservedInputSources{
		kind:    kind,
		sources: sources,
	}
	return expectation
}

// InputSourceByID returns an exact expected coordinate for the structured input source with id in the same diagnostic report;
// the ID is a caller-supplied coordinate and does not establish membership.
func InputSourceByID(id cli.InputSourceID) InputSourceLocator {
	state := &sourceByID{
		id: id,
	}
	result := InputSourceLocator{
		coordinate: state,
	}
	return result
}

// InputOriginByID returns an exact expected coordinate for the structured input origin with id in the same diagnostic report;
// the ID is a caller-supplied coordinate and does not establish membership.
func InputOriginByID(id cli.InputOriginID) InputOriginLocator {
	state := &originByID{
		id: id,
	}
	result := InputOriginLocator{
		coordinate: state,
	}
	return result
}

// TokenAt returns an expected coordinate for the token at index in Inspection.Tokens authoritative order.
func TokenAt(index int) TokenLocator {
	l := TokenLocator{
		index: index,
		valid: true,
	}
	return l
}

// Text returns an Inspection expectation that the located token has exactly expected text.
// If observed token text is redacted, mismatch reporting does not reveal that redacted text.
func (l TokenLocator) Text(expected string) InspectionExpectation {
	e := tokenText{
		token: l,
		text:  expected,
	}
	return e
}

// Origin returns the structured input origin referenced by the located token's Origin identity in the same Inspection
// observation.
func (l TokenLocator) Origin() InputOriginLocator {
	state := &originForToken{
		token: l,
	}
	result := InputOriginLocator{
		coordinate: state,
	}
	return result
}

// Role returns an Inspection expectation that the located token carries exactly role.
func (l TokenLocator) Role(role cli.TokenRole) InspectionExpectation {
	e := tokenRole{
		token: l,
		role:  role,
	}
	return e
}

// OwnedBy returns an Inspection expectation that the located token's structured owner relationship resolves to owner in
// the same Inspection observation.
func (l TokenLocator) OwnedBy(owner TokenOwner) InspectionExpectation {
	e := tokenOwner{
		token: l,
		owner: owner,
	}
	return e
}

// RejectedWith returns an Inspection expectation that the located token is rejected with exactly code as its structured
// DiagnosticCode.
func (l TokenLocator) RejectedWith(code cli.DiagnosticCode) InspectionExpectation {
	e := tokenRejection{
		token: l,
		code:  code,
	}
	return e
}

// MatchedSpelling returns an Inspection expectation that the located token carries exactly spelling as its matched
// spelling.
func (l TokenLocator) MatchedSpelling(spelling string) InspectionExpectation {
	e := tokenSpelling{
		token:    l,
		spelling: spelling,
	}
	return e
}

// Match returns an Inspection expectation that the located token carries exactly match as its structured name-match
// result.
func (l TokenLocator) Match(match cli.NameMatchKind) InspectionExpectation {
	e := tokenMatch{
		token: l,
		match: match,
	}
	return e
}

// Redacted returns an Inspection expectation that the located token is explicitly redacted. It checks the carrier's
// redaction marker without exposing or reconstructing protected token text.
func (l TokenLocator) Redacted() InspectionExpectation {
	e := tokenRedacted{
		token: l,
	}
	return e
}

// FlagValueForm returns an Inspection expectation that the located token carries exactly form as its flag-value form.
func (l TokenLocator) FlagValueForm(form cli.FlagValueForm) InspectionExpectation {
	e := tokenValueForm{
		token: l,
		form:  form,
	}
	return e
}

// OccurrenceIndex returns an Inspection expectation that the located token carries exactly index as its flag-occurrence
// coordinate.
func (l TokenLocator) OccurrenceIndex(index int) InspectionExpectation {
	e := tokenOccurrence{
		token: l,
		index: index,
	}
	return e
}

// ElementIndex returns an Inspection expectation that the located token carries exactly index as its element
// coordinate.
func (l TokenLocator) ElementIndex(index int) InspectionExpectation {
	e := tokenElement{
		token: l,
		index: index,
	}
	return e
}

// DelegatedIndex returns an Inspection expectation that the located token carries exactly index as its delegated-input
// coordinate.
func (l TokenLocator) DelegatedIndex(index int) InspectionExpectation {
	e := tokenDelegated{
		token: l,
		index: index,
	}
	return e
}

// Source returns the input source referenced by the located origin's structured Source identity in the same diagnostic
// report.
func (l InputOriginLocator) Source() InputSourceLocator {
	if l.coordinate == nil {
		return InputSourceLocator{}
	}
	state := &sourceInOrigin{
		origin: l,
	}
	locator := InputSourceLocator{
		coordinate: state,
	}
	return locator
}

// ParentAt returns the parent origin at index in the located origin's authoritative Parents order.
func (l InputOriginLocator) ParentAt(index int) InputOriginLocator {
	state := &originInParent{
		parent: l,
		index:  index,
	}
	result := InputOriginLocator{
		coordinate: state,
	}
	return result
}

// Present returns an outcome expectation that the input-origin coordinate resolves in the structured diagnostic report.
func (l InputOriginLocator) Present() OutcomeExpectation {
	e := originPresence{
		origin: l,
	}
	return e
}

// Sensitive returns an outcome expectation that the located input origin is marked sensitive. Origin properties remain
// structured facts and protected values are not reconstructed from presentation text.
func (l InputOriginLocator) Sensitive() OutcomeExpectation {
	e := originSensitive{
		origin: l,
	}
	return e
}

// ParentsExactly returns an outcome expectation that the located origin's parent identities exactly equal parents in
// authoritative order within the same diagnostic report.
func (l InputOriginLocator) ParentsExactly(parents ...InputOriginLocator) OutcomeExpectation {
	parents = slices.Clone(parents)
	e := originParents{
		origin:  l,
		parents: parents,
	}
	return e
}

// Span returns an outcome expectation that the located input origin carries exactly span; sensitive-origin mismatch
// details remain redacted.
func (l InputOriginLocator) Span(span cli.InputSpan) OutcomeExpectation {
	e := originSpan{
		origin: l,
		span:   span,
	}
	return e
}

// Present returns an outcome expectation that the input-source coordinate resolves in the structured diagnostic report.
func (l InputSourceLocator) Present() OutcomeExpectation {
	e := sourcePresence{
		source: l,
	}
	return e
}

// Kind returns an outcome expectation that the located input source carries exactly kind.
func (l InputSourceLocator) Kind(kind cli.InputKind) OutcomeExpectation {
	e := sourceKind{
		source: l,
		kind:   kind,
	}
	return e
}

// Sensitive returns an outcome expectation that the located input source is marked sensitive. Other input-source
// property mismatches use that marker to redact protected observed values.
func (l InputSourceLocator) Sensitive() OutcomeExpectation {
	e := sourceSensitive{
		source: l,
	}
	return e
}

// Key returns an outcome expectation that the located input source carries exactly key. If the source is sensitive,
// mismatch reporting does not expose the protected key.
func (l InputSourceLocator) Key(key string) OutcomeExpectation {
	e := sourceKey{
		source: l,
		key:    key,
	}
	return e
}

// Location returns an outcome expectation that the located input source carries exactly location. If the source is
// sensitive, mismatch reporting does not expose the protected location.
func (l InputSourceLocator) Location(location string) OutcomeExpectation {
	e := sourceLocation{
		source:   l,
		location: location,
	}
	return e
}

// CommandShortcut returns an outcome expectation that the located input source references the exact CommandEntry
// identity already carried by shortcut. It does not resolve a human command-entry coordinate or treat locator origin as
// provenance.
func (l InputSourceLocator) CommandShortcut(shortcut CommandEntryLocator) OutcomeExpectation {
	e := sourceShortcut{
		source:   l,
		shortcut: shortcut,
	}
	return e
}

type (
	sourcePresence struct {
		source InputSourceLocator
	}
	sourceKind struct {
		source InputSourceLocator
		kind   cli.InputKind
	}
	sourceSensitive struct {
		source InputSourceLocator
	}
	sourceKey struct {
		source InputSourceLocator
		key    string
	}
	sourceLocation struct {
		source   InputSourceLocator
		location string
	}
	sourceShortcut struct {
		source   InputSourceLocator
		shortcut CommandEntryLocator
	}
	originPresence struct {
		origin InputOriginLocator
	}
	originSensitive struct {
		origin InputOriginLocator
	}
	originParents struct {
		origin  InputOriginLocator
		parents []InputOriginLocator
	}
	originSpan struct {
		origin InputOriginLocator
		span   cli.InputSpan
	}
	tokenText struct {
		token TokenLocator
		text  string
	}
	tokenRole struct {
		token TokenLocator
		role  cli.TokenRole
	}
	tokenRejection struct {
		token TokenLocator
		code  cli.DiagnosticCode
	}
	tokenSpelling struct {
		token    TokenLocator
		spelling string
	}
	tokenMatch struct {
		token TokenLocator
		match cli.NameMatchKind
	}
	tokenRedacted struct {
		token TokenLocator
	}
	tokenValueForm struct {
		token TokenLocator
		form  cli.FlagValueForm
	}
	tokenOccurrence struct {
		token TokenLocator
		index int
	}
	tokenElement struct {
		token TokenLocator
		index int
	}
	tokenDelegated struct {
		token TokenLocator
		index int
	}
	tokenOwner struct {
		token TokenLocator
		owner TokenOwner
	}
)

type inspectionObservedInputSources struct {
	kind    cli.InputKind
	sources []InputSourceLocator
}

// Each locator owns precisely one source coordinate; the optional key is a
// refinement of kind matching, not an alternate source ownership path.
type sourceCoordinate interface {
	sourceCoordinate()
	valid() bool
}

type sourceByID struct{ id cli.InputSourceID }

func (*sourceByID) sourceCoordinate() {}

func (c *sourceByID) valid() bool {
	return c.id != (cli.InputSourceID{})
}

type sourceByKind struct {
	kind cli.InputKind
	key  *string
}

func (*sourceByKind) sourceCoordinate() {}

func (c *sourceByKind) valid() bool {
	return c != nil && c.kind != cli.InputKindUnknown
}

func (c *sourceByKind) lookup(sources map[cli.InputSourceID]cli.InputSource, namespaceGap evaluationField) resolution[cli.InputSource] {
	var r resolution[cli.InputSource]
	var first cli.InputSource
	var count int
	for _, source := range sources {
		if source.Kind != c.kind {
			continue
		}
		if c.key != nil && source.Key != *c.key {
			continue
		}
		if count == 0 {
			first = source
		}
		count++
	}
	text := fmt.Sprintf("input source kind %v", c.kind)
	var label evaluationField = evaluationText(text)
	if c.key != nil {
		// A caller-provided key is not public until a unique, complete,
		// nonsensitive source has actually established that identity.
		name := evaluationText("by key (identity not disclosed)")
		label = qualifySubject(label, name)
		if count == 1 && namespaceGap == nil && !first.Sensitive {
			noun := evaluationText("key")
			member := subjectNamed(noun, *c.key)
			label = qualifySubject(label, member)
		}
	}
	switch count {
	case 1:
		// A unique retained match establishes positive source presence even
		// on an incomplete frontier. Absence and exhaustive uniqueness still
		// require a complete applicable map.
		r = resolution[cli.InputSource]{
			status:  resolutionFound,
			value:   first,
			subject: label,
		}
		return r
	case 0:
		if namespaceGap != nil {
			r = resolution[cli.InputSource]{
				status:  resolutionNotProvable,
				subject: label,
				detail:  namespaceGap,
			}
			return r
		}
		r = resolution[cli.InputSource]{
			status:  resolutionAbsent,
			subject: label,
			detail:  evaluationText("input source is absent"),
		}
		return r
	default:
		message := fmt.Sprintf("matches %d input sources", count)
		failureDetail := evaluationText(message)
		r = resolution[cli.InputSource]{
			status:  resolutionAmbiguous,
			subject: label,
			detail:  failureDetail,
		}
		return r
	}
}

type sourceInDiagnostic struct{ diagnostic DiagnosticLocator }

func (*sourceInDiagnostic) sourceCoordinate() {}

func (c *sourceInDiagnostic) valid() bool {
	return c != nil && c.diagnostic.valid()
}

type sourceInOrigin struct{ origin InputOriginLocator }

func (*sourceInOrigin) sourceCoordinate() {}

func (c *sourceInOrigin) valid() bool {
	return c != nil && c.origin.valid()
}

type originCoordinate interface{ originCoordinate() }

type originByID struct{ id cli.InputOriginID }

func (*originByID) originCoordinate() {}

type originInParent struct {
	parent InputOriginLocator
	index  int
}

func (*originInParent) originCoordinate() {}

type originForToken struct{ token TokenLocator }

func (*originForToken) originCoordinate() {}

// valid checks the authored coordinate independently of the
// operation's origin records and token lookup authority.
func (l InputOriginLocator) valid() bool {
	state := l.coordinate
	for {
		switch coordinate := state.(type) {
		case *originByID:
			return coordinate.id != (cli.InputOriginID{})
		case *originInParent:
			if coordinate.index < 0 {
				return false
			}
			state = coordinate.parent.coordinate
		case *originForToken:
			return coordinate.token.valid && coordinate.token.index >= 0
		default:
			return false
		}
	}
}

func (l InputOriginLocator) invalid() (evaluationField, evaluationField) {
	if l.coordinate == nil {
		detail := observed(subjectInputOrigin, observationInvalidLocator)
		return nil, detail
	}
	if l.valid() {
		return nil, nil
	}
	detail := observed(subjectInputOrigin, observationInvalidLocator)
	return subjectInputOrigin, detail
}

func (l InputSourceLocator) valid() bool {
	return l.coordinate != nil && l.coordinate.valid()
}

func (l InputSourceLocator) invalid() (evaluationField, evaluationField) {
	if l.valid() {
		return nil, nil
	}
	detail := observed(subjectInputSource, observationInvalidLocator)
	if l.coordinate == nil {
		return nil, detail
	}
	return subjectInputSource, detail
}

func originRecord(report cli.DiagnosticReport, gap evaluationField, id cli.InputOriginID, label evaluationField) resolution[cli.InputOrigin] {
	var r resolution[cli.InputOrigin]
	// The CLI's zero InputOriginID means "no origin", not an artifact-local
	// coordinate. This holds for direct, parent and token-origin traversal.
	if id == (cli.InputOriginID{}) {
		detail := observed(subjectInputOrigin, observationInvalidLocator)
		r = resolution[cli.InputOrigin]{
			status:  resolutionInvalid,
			subject: label,
			detail:  detail,
		}
		return r
	}
	origin, ok := report.Origins[id]
	if ok {
		r = resolution[cli.InputOrigin]{
			status:  resolutionFound,
			value:   origin,
			subject: label,
		}
		return r
	}
	if gap != nil {
		r = resolution[cli.InputOrigin]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  gap,
		}
		return r
	}

	r = resolution[cli.InputOrigin]{
		status:  resolutionAbsent,
		subject: label,
		detail:  evaluationText("input origin is absent"),
	}
	return r
}

func (l InputSourceLocator) resolve[A diagnosticArtifact](artifact A) resolution[cli.InputSource] {
	report := diagnosticReport(artifact)
	// Exact-ID completeness and kind/key namespace completeness are separate.
	// A complete detached report graph can prove exact-ID absence; it cannot
	// prove kind/key absence in the application source namespace. A Ready
	// Inspection has completed both frontiers. A later published policy or
	// signal outcome also establishes completed acquisition.
	var exactGap evaluationField
	if report.Truncated {
		exactGap = observed(subjectDiagnosticReport, observationTruncated)
	}
	var namespaceGap evaluationField = evaluationText("artifact does not expose the input source namespace")
	if inspection, ok := any(artifact).(cli.Inspection); ok {
		exactGap = nil
		if !valuesSettled(inspection) {
			exactGap = evaluationText("input source acquisition is incomplete")
		}
		namespaceGap = exactGap
	}
	switch c := l.coordinate.(type) {
	case *sourceByID:
		label := evaluationText("input source by ID")
		return sourceRecord(report.Sources, exactGap, c.id, label)
	case *sourceByKind:
		return c.lookup(report.Sources, namespaceGap)
	case *sourceInDiagnostic, *sourceInOrigin:
		id := l.identity(artifact)
		if id.status != resolutionFound {
			return id.project(cli.InputSource{}, id.subject)
		}
		gap := evaluationText("input source detail is unavailable")
		return sourceRecord(report.Sources, gap, id.value, id.subject)
	default:
		panic("clitest: invalid admitted input source coordinate")
	}
}

// Resolve an authored relationship coordinate without making its referenced
// detail a prerequisite for comparing a retained source identity.
func (l InputSourceLocator) identity[A diagnosticArtifact](artifact A) resolution[cli.InputSourceID] {
	switch state := l.coordinate.(type) {
	case *sourceByID:
		resolved := resolution[cli.InputSourceID]{
			status:  resolutionFound,
			value:   state.id,
			subject: evaluationText("input source by ID"),
		}
		return resolved
	case *sourceInDiagnostic:
		return state.identity(artifact)
	case *sourceInOrigin:
		return state.identity(artifact)
	default:
		r := l.resolve(artifact)
		resolved := resolution[cli.InputSourceID]{
			status:  r.status,
			value:   r.value.ID,
			subject: r.subject,
			detail:  r.detail,
		}
		return resolved
	}
}

func (c *sourceInDiagnostic) identity[A diagnosticArtifact](artifact A) resolution[cli.InputSourceID] {
	diagnostic := c.diagnostic.resolve(artifact)
	name := evaluationText("span source")
	label := qualifySubject(diagnostic.subject, name)
	if diagnostic.status != resolutionFound {
		resolved := resolution[cli.InputSourceID]{
			status:  diagnostic.status,
			subject: label,
			detail:  diagnostic.detail,
		}
		return resolved
	}
	if diagnostic.value.record.Span == nil {
		reason := observed(subjectDiagnosticSpan, observationAbsent)
		resolved := resolution[cli.InputSourceID]{
			status:  resolutionAbsent,
			subject: label,
			detail:  reason,
		}
		return resolved
	}
	id := diagnostic.value.record.Span.Source
	if id == (cli.InputSourceID{}) {
		resolved := resolution[cli.InputSourceID]{
			status:  resolutionAbsent,
			subject: label,
			detail:  evaluationText("input source is absent"),
		}
		return resolved
	}
	resolved := resolution[cli.InputSourceID]{
		status:  resolutionFound,
		value:   id,
		subject: label,
	}
	return resolved
}

func (c *sourceInOrigin) identity[A diagnosticArtifact](artifact A) resolution[cli.InputSourceID] {
	origin := c.origin.resolve(artifact)
	name := evaluationText("source")
	label := qualifySubject(origin.subject, name)
	if origin.status != resolutionFound {
		resolved := resolution[cli.InputSourceID]{
			status:  origin.status,
			subject: label,
			detail:  origin.detail,
		}
		return resolved
	}
	id := origin.value.Span.Source
	if id == (cli.InputSourceID{}) {
		resolved := resolution[cli.InputSourceID]{
			status:  resolutionAbsent,
			subject: label,
			detail:  evaluationText("input source is absent"),
		}
		return resolved
	}
	resolved := resolution[cli.InputSourceID]{
		status:  resolutionFound,
		value:   id,
		subject: label,
	}
	return resolved
}

func sourceRecord(sources map[cli.InputSourceID]cli.InputSource, gap evaluationField, id cli.InputSourceID, label evaluationField) resolution[cli.InputSource] {
	var r resolution[cli.InputSource]
	if id == (cli.InputSourceID{}) {
		r := resolution[cli.InputSource]{
			status:  resolutionAbsent,
			subject: label,
			detail:  evaluationText("input source is absent"),
		}
		return r
	}
	source, ok := sources[id]
	if ok {
		r = resolution[cli.InputSource]{
			status:  resolutionFound,
			value:   source,
			subject: label,
		}
		return r
	}
	if gap != nil {
		r = resolution[cli.InputSource]{
			status:  resolutionNotProvable,
			subject: label,
			detail:  gap,
		}
		return r
	}

	r = resolution[cli.InputSource]{
		status:  resolutionAbsent,
		subject: label,
		detail:  evaluationText("input source is absent"),
	}
	return r
}

func (l InputOriginLocator) resolve[A diagnosticArtifact](artifact A) resolution[cli.InputOrigin] {
	report := diagnosticReport(artifact)
	var r resolution[cli.InputOrigin]
	switch state := l.coordinate.(type) {
	case *originByID:
		var gap evaluationField
		if report.Truncated {
			gap = observed(subjectDiagnosticReport, observationTruncated)
		}
		if inspection, ok := any(artifact).(cli.Inspection); ok {
			gap = nil
			if !valuesSettled(inspection) {
				gap = evaluationText("input origin acquisition is incomplete")
			}
		}
		return originRecord(report, gap, state.id, evaluationText("input origin by ID"))
	case *originInParent:
		parent := state.parent.resolve(artifact)
		noun := evaluationText("parent")
		label := indexedSubject(noun, state.index, parent.subject)
		if parent.status != resolutionFound {
			r = resolution[cli.InputOrigin]{
				status:  parent.status,
				subject: label,
				detail:  parent.detail,
			}
			return r
		}
		if state.index >= len(parent.value.Parents) {
			r = resolution[cli.InputOrigin]{
				status:  resolutionAbsent,
				subject: label,
				detail:  evaluationText("parent origin is absent"),
			}
			return r
		}
		return originRecord(report, evaluationText("input origin detail is unavailable"), parent.value.Parents[state.index], label)
	case *originForToken:
		// A nil token or negative token index is malformed authoring. A valid
		// token-relative origin is unavailable, not malformed, when the artifact
		// owns no token lookup domain.
		inspection, ok := any(artifact).(cli.Inspection)
		if !ok {
			base := evaluationText("token")
			member := evaluationText("origin")
			witness := qualifySubject(base, member)
			r = resolution[cli.InputOrigin]{
				status:  resolutionNotProvable,
				subject: witness,
				detail:  evaluationText("artifact does not expose the token lookup domain"),
			}
			return r
		}
		token := state.token.inspectionRecord(inspection)
		name := evaluationText("origin")
		label := qualifySubject(token.subject, name)
		if token.status != resolutionFound {
			return token.project(cli.InputOrigin{}, label)
		}
		if token.value.Origin == (cli.InputOriginID{}) {
			message := observed(subjectInputOrigin, observationAbsent)
			result := resolution[cli.InputOrigin]{
				status:  resolutionAbsent,
				subject: label,
				detail:  message,
			}
			return result
		}
		return originRecord(report, evaluationText("input origin detail is unavailable"), token.value.Origin, label)
	default:
		panic("clitest: invalid admitted input origin coordinate")
	}
}

func redactedOutcomeField(sensitive bool, actual evaluationField) evaluationField {
	if sensitive {
		return evaluationText("value differs (redacted)")
	}
	return actual
}

// Exact origin identities do not require their retained detail records. Relative
// coordinates retain the actual artifact lookup and its role-safe witness.
func (l InputOriginLocator) admittedID[A diagnosticArtifact](artifact A) resolution[cli.InputOriginID] {
	if exact, ok := l.coordinate.(*originByID); ok {
		r := resolution[cli.InputOriginID]{
			status: resolutionFound,
			value:  exact.id,
		}
		return r
	}
	r := l.resolve(artifact)
	return r.identity(r.value.ID)
}

// An unconstructed origin has no authored coordinate. Its collection owns
// the missing-operand witness, independently of a malformed nonzero locator.
func originsInvalid(subject, expected, missing evaluationField, origins []InputOriginLocator) (evaluationResult, bool) {
	for index, origin := range origins {
		detail := missing
		if origin.coordinate != nil {
			detail = intrinsicDetail(origin, missing)
		}
		if detail != nil {
			outcome := indexedFailure(subject, expected, index, detail)
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func compareOrigins[A diagnosticArtifact](actual []cli.InputOriginID, origins []InputOriginLocator, artifact A) orderedComparison[cli.InputOriginID] {
	resolve := func(origin InputOriginLocator) resolution[cli.InputOriginID] {
		return origin.admittedID(artifact)
	}
	return compareOrder(actual, origins, resolve)
}

func equalInputReplacementPart(left, right cli.InputReplacementPart) bool {
	if left.Literal != right.Literal {
		return false
	}
	if left.Copy == nil || right.Copy == nil {
		return left.Copy == nil && right.Copy == nil
	}

	return *left.Copy == *right.Copy
}

func equalInputReplacement(left, right cli.InputReplacement) bool {
	return slices.EqualFunc(left, right, equalInputReplacementPart)
}

func equalReplacements(a, b []cli.InputReplacement) bool {
	return slices.EqualFunc(a, b, equalInputReplacement)
}

func observedInputSourcesExactly[A diagnosticArtifact](artifact A, kind cli.InputKind, expected []InputSourceLocator) evaluationResult {
	report := diagnosticReport(artifact)
	subject := evaluationText("observed input sources")
	text := fmt.Sprintf("exact distinct sources of kind %v", kind)
	requirement := evaluationText(text)
	var count int
	for _, source := range report.Sources {
		if source.Kind == kind {
			count++
		}
	}
	seen := make(map[cli.InputSourceID]struct{}, len(expected))
	var mismatch, duplicate *int
	for index, locator := range expected {
		// Exact and relative relationships have the original artifact's authority.
		// Kind/key membership uses only the returned source namespace.
		var r resolution[cli.InputSourceID]
		if c, byKind := locator.coordinate.(*sourceByKind); byKind {
			source := c.lookup(report.Sources, nil)
			r = source.project(source.value.ID, source.subject)
		} else {
			r = locator.identity(artifact)
		}
		if r.status != resolutionFound {
			coordinate := relationCoordinate(r.subject)
			expected := qualifySubject(requirement, coordinate)
			prefix := fmt.Sprintf("source %d: ", index)
			r.detail = withDetail(prefix, r.detail)
			r.subject = subject
			return r.failure(expected)
		}
		id := r.value
		if source, ok := report.Sources[id]; (!ok || source.Kind != kind) && mismatch == nil {
			mismatch = new(index)
		}
		if _, ok := seen[id]; ok && duplicate == nil {
			duplicate = new(index)
		}
		seen[id] = struct{}{}
	}
	if mismatch != nil {
		detail := fmt.Sprintf("expected source at position %d is not observed with requested kind", *mismatch)
		observedField := evaluationText(detail)
		return disprovedResult(subject, requirement, observedField)
	}
	if duplicate != nil {
		detail := fmt.Sprintf("duplicate expected source at position %d", *duplicate)
		observedField := evaluationText(detail)
		return disprovedResult(subject, requirement, observedField)
	}
	if count != len(expected) {
		want := fmt.Sprintf("exactly %d sources of kind %v", len(expected), kind)
		expectedField := evaluationText(want)
		actualText := fmt.Sprintf("%d observed sources of kind %v", count, kind)
		actual := evaluationText(actualText)
		return disprovedResult(subject, expectedField, actual)
	}
	return provedResult
}

func (sourcePresence) inspectionExpectation()       {}
func (sourcePresence) completionExpectation()       {}
func (sourcePresence) diagnosticReportExpectation() {}

func (e sourcePresence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourcePresence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourcePresence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourcePresence) evaluate(r resolution[cli.InputSource]) evaluationResult {
	if r.status == resolutionFound {
		return provedResult
	}
	expected := evaluationText("present")
	return r.failure(expected)
}

func (e sourcePresence) invalid() (evaluationResult, bool) {
	expected := evaluationText("present")
	return sourceFailure(e.source, expected)
}

func (sourceKind) inspectionExpectation()       {}
func (sourceKind) completionExpectation()       {}
func (sourceKind) diagnosticReportExpectation() {}

func (e sourceKind) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourceKind) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceKind) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceKind) evaluate(r resolution[cli.InputSource]) evaluationResult {
	if r.status == resolutionFound && r.value.Kind == e.kind {
		return provedResult
	}
	text := fmt.Sprintf("input source kind %v", e.kind)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text = fmt.Sprint(r.value.Kind)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (e sourceKind) invalid() (evaluationResult, bool) {
	text := fmt.Sprintf("input source kind %v", e.kind)
	expected := evaluationText(text)
	return sourceFailure(e.source, expected)
}

func (sourceSensitive) inspectionExpectation()       {}
func (sourceSensitive) completionExpectation()       {}
func (sourceSensitive) diagnosticReportExpectation() {}

func (e sourceSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourceSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceSensitive) evaluate(r resolution[cli.InputSource]) evaluationResult {
	if r.status == resolutionFound && r.value.Sensitive {
		return provedResult
	}
	expected := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := evaluationText("not sensitive")
	return disprovedResult(r.subject, expected, actual)
}

func (e sourceSensitive) invalid() (evaluationResult, bool) {
	expected := requirementSensitive
	return sourceFailure(e.source, expected)
}

func (sourceKey) inspectionExpectation()       {}
func (sourceKey) completionExpectation()       {}
func (sourceKey) diagnosticReportExpectation() {}

func (e sourceKey) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourceKey) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceKey) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceKey) evaluate(r resolution[cli.InputSource]) evaluationResult {
	return compareSourceText(r, "input source key", e.key, r.value.Key)
}

func (e sourceKey) invalid() (evaluationResult, bool) {
	name := evaluationText("input source key")
	field := evaluationText("identity not disclosed")
	expected := property(name, field)
	return sourceFailure(e.source, expected)
}

func (sourceLocation) inspectionExpectation()       {}
func (sourceLocation) completionExpectation()       {}
func (sourceLocation) diagnosticReportExpectation() {}

func (e sourceLocation) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourceLocation) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceLocation) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceLocation) evaluate(r resolution[cli.InputSource]) evaluationResult {
	return compareSourceText(r, "input source location", e.location, r.value.Location)
}

func (e sourceLocation) invalid() (evaluationResult, bool) {
	name := evaluationText("input source location")
	field := evaluationText("identity not disclosed")
	expected := property(name, field)
	return sourceFailure(e.source, expected)
}

func (sourceShortcut) inspectionExpectation()       {}
func (sourceShortcut) completionExpectation()       {}
func (sourceShortcut) diagnosticReportExpectation() {}

func (e sourceShortcut) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.source.resolve(i)
	return e.evaluate(r)
}

func (e sourceShortcut) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceShortcut) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.source.resolve(report)
	return e.evaluate(r)
}

func (e sourceShortcut) evaluate(r resolution[cli.InputSource]) evaluationResult {
	subject := r.subject
	if emptyEvaluationField(subject) {
		subject = subjectInputSource
	}
	expected := evaluationText("command shortcut")
	if r.status != resolutionFound {
		r.subject = subject
		return r.failure(expected)
	}
	id, exact := e.shortcut.exactID()
	if !exact || id == 0 {
		actual := observed(subjectCommandEntry, observationInvalidLocator)
		return disprovedResult(subject, expected, actual)
	}
	if r.value.CommandShortcut == id {
		return provedResult
	}
	text := fmt.Sprintf("shortcut %v", r.value.CommandShortcut)
	actual := evaluationText(text)
	return disprovedResult(subject, expected, actual)
}

func (e sourceShortcut) invalid() (evaluationResult, bool) {
	expected := evaluationText("command shortcut")
	if outcome, invalid := sourceFailure(e.source, expected); invalid {
		return outcome, true
	}
	id, exact := e.shortcut.exactID()
	if !exact || id == 0 {
		actual := observed(subjectCommandEntry, observationInvalidLocator)
		outcome := disprovedResult(subjectInputSource, expected, actual)
		return outcome, true
	}
	return evaluationResult{}, false
}

func (originPresence) inspectionExpectation()       {}
func (originPresence) completionExpectation()       {}
func (originPresence) diagnosticReportExpectation() {}

func (e originPresence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.origin.resolve(i)
	return e.evaluate(r)
}

func (e originPresence) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originPresence) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originPresence) evaluate(r resolution[cli.InputOrigin]) evaluationResult {
	if r.status == resolutionFound {
		return provedResult
	}
	expected := evaluationText("present")
	return r.failure(expected)
}

func (e originPresence) invalid() (evaluationResult, bool) {
	expected := evaluationText("present")
	return originFailure(e.origin, expected)
}

func (originSensitive) inspectionExpectation()       {}
func (originSensitive) completionExpectation()       {}
func (originSensitive) diagnosticReportExpectation() {}

func (e originSensitive) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.origin.resolve(i)
	return e.evaluate(r)
}

func (e originSensitive) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originSensitive) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originSensitive) evaluate(r resolution[cli.InputOrigin]) evaluationResult {
	if r.status == resolutionFound && r.value.Sensitive {
		return provedResult
	}
	expected := requirementSensitive
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	actual := evaluationText("not sensitive")
	return disprovedResult(r.subject, expected, actual)
}

func (e originSensitive) invalid() (evaluationResult, bool) {
	expected := requirementSensitive
	return originFailure(e.origin, expected)
}

func (originParents) inspectionExpectation()       {}
func (originParents) completionExpectation()       {}
func (originParents) diagnosticReportExpectation() {}

func (e originParents) evaluateInspection(i cli.Inspection) evaluationResult {
	return e.evaluate(i)
}

func (e originParents) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	return e.evaluate(report)
}

func (e originParents) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	return e.evaluate(report)
}

func (e originParents) evaluate[A diagnosticArtifact](artifact A) evaluationResult {
	r := e.origin.resolve(artifact)
	expected := evaluationText("exact origin parents in authoritative order")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	parents := r.value.Parents
	c := compareOrigins(parents, e.parents, artifact)
	if c.unresolved != nil {
		return c.compareAs(r.subject, expected, "parents")
	}
	if c.matches() {
		return provedResult
	}
	if r.value.Sensitive {
		actual := evaluationText("value differs (redacted)")
		return disprovedResult(r.subject, expected, actual)
	}
	return c.difference(r.subject, "parents")
}

func (e originParents) invalid() (evaluationResult, bool) {
	expected := evaluationText("exact origin parents in authoritative order")
	if outcome, invalid := originFailure(e.origin, expected); invalid {
		return outcome, true
	}
	subject := subjectInputOrigin
	missing := observed(subject, observationInvalidLocator)
	return originsInvalid(subject, expected, missing, e.parents)
}

func (originSpan) inspectionExpectation()       {}
func (originSpan) completionExpectation()       {}
func (originSpan) diagnosticReportExpectation() {}

func (e originSpan) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.origin.resolve(i)
	return e.evaluate(r)
}

func (e originSpan) evaluateCompletion(c cli.Completion) evaluationResult {
	report := completionReport(c)
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originSpan) evaluateDiagnosticReport(report cli.DiagnosticReport) evaluationResult {
	r := e.origin.resolve(report)
	return e.evaluate(r)
}

func (e originSpan) requirement() evaluationField {
	field := inputSpanField(e.span)
	name := evaluationText("origin span")
	return qualifySubject(name, field)
}

func (e originSpan) evaluate(r resolution[cli.InputOrigin]) evaluationResult {
	if r.status == resolutionFound && r.value.Span == e.span {
		return provedResult
	}
	expected := e.requirement()
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	field := inputSpanField(r.value.Span)
	actual := redactedOutcomeField(r.value.Sensitive, field)
	return disprovedResult(r.subject, expected, actual)
}

func (e originSpan) invalid() (evaluationResult, bool) {
	expected := e.requirement()
	return originFailure(e.origin, expected)
}

func sourceFailure(source InputSourceLocator, expected evaluationField) (evaluationResult, bool) {
	subject := subjectInputSource
	missing := observed(subject, observationInvalidLocator)
	return operandFailure(subject, expected, missing, source)
}

func originFailure(origin InputOriginLocator, expected evaluationField) (evaluationResult, bool) {
	subject := subjectInputOrigin
	missing := observed(subject, observationInvalidLocator)
	return operandFailure(subject, expected, missing, origin)
}

// Source metadata is comparable even when sensitive; a mismatch must not disclose it.
func compareSourceText(r resolution[cli.InputSource], name, expected, actual string) evaluationResult {
	label := evaluationText(name)
	if r.status != resolutionFound {
		field := evaluationText("identity not disclosed")
		requirement := property(label, field)
		return r.failure(requirement)
	}
	if actual == expected {
		return provedResult
	}
	if r.value.Sensitive {
		expectedField := evaluationText("redacted expected")
		actualField := evaluationText("redacted observed")
		requirement := property(label, expectedField)
		witness := property(label, actualField)
		return disprovedResult(r.subject, requirement, witness)
	}
	field := evaluationText(expected)
	requirement := property(label, field)
	witness := evaluationText(actual)
	return disprovedResult(r.subject, requirement, witness)
}

func (l TokenLocator) inspection(i cli.Inspection) resolution[cli.TokenInspection] {
	var r resolution[cli.TokenInspection]
	if !l.valid || l.index < 0 {
		r.status = resolutionInvalid
		r.subject = evaluationText("token")
		r.detail = evaluationText("invalid token locator")
		return r
	}
	return l.inspectionRecord(i)
}

func (l TokenLocator) inspectionRecord(i cli.Inspection) resolution[cli.TokenInspection] {
	var r resolution[cli.TokenInspection]
	text := fmt.Sprintf("token at index %d", l.index)
	r.subject = evaluationText(text)
	if l.index < len(i.Tokens) {
		r.status = resolutionFound
		r.value = i.Tokens[l.index]
		return r
	}
	if i.Status != cli.InspectionStatusReady && i.Selection.Action.Selected != cli.InvocationActionRun && !allocationReached(i) {
		r.status = resolutionNotProvable
		r.detail = evaluationText("complete token acquisition is not established")
		return r
	}
	r.status = resolutionAbsent
	r.detail = evaluationText("token is absent")
	return r
}

func redactedToken(subject evaluationField) evaluationResult {
	expected := evaluationText("redacted expected token property")
	actual := evaluationText("redacted observed token property")
	return disprovedResult(subject, expected, actual)
}

func (tokenText) inspectionExpectation() {}

func (tokenText) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenText) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status != resolutionFound {
		expected := evaluationText("requested token text (redacted)")
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	if r.value.Text == e.text {
		return provedResult
	}
	name := evaluationText("text")
	expected := subjectNamed(name, e.text)
	actual := subjectNamed(name, r.value.Text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenRole) inspectionExpectation() {}

func (tokenRole) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenRole) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.Role == e.role {
		return provedResult
	}
	text := fmt.Sprintf("role %v", e.role)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("role %v", r.value.Role)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenRejection) inspectionExpectation() {}

func (tokenRejection) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenRejection) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.RejectionCode == e.code {
		return provedResult
	}
	name := evaluationText("rejection")
	expected := subjectNamed(name, string(e.code))
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	actual := subjectNamed(name, string(r.value.RejectionCode))
	return disprovedResult(r.subject, expected, actual)
}

func (tokenSpelling) inspectionExpectation() {}

func (tokenSpelling) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenSpelling) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.MatchedSpelling == e.spelling {
		return provedResult
	}
	name := evaluationText("matched spelling")
	expected := subjectNamed(name, e.spelling)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	actual := subjectNamed(name, r.value.MatchedSpelling)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenMatch) inspectionExpectation() {}

func (tokenMatch) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenMatch) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.Match == e.match {
		return provedResult
	}
	text := fmt.Sprintf("name match %v", e.match)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("name match %v", r.value.Match)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenRedacted) inspectionExpectation() {}

func (tokenRedacted) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenRedacted) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.Redacted {
		return provedResult
	}
	expected := evaluationText("redacted")
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	text := fmt.Sprintf("redacted=%t", r.value.Redacted)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenValueForm) inspectionExpectation() {}

func (tokenValueForm) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenValueForm) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.FlagValueForm == e.form {
		return provedResult
	}
	text := fmt.Sprintf("flag-value form %v", e.form)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("flag-value form %v", r.value.FlagValueForm)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenOccurrence) inspectionExpectation() {}

func (tokenOccurrence) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenOccurrence) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.OccurrenceIndex == e.index {
		return provedResult
	}
	text := fmt.Sprintf("occurrence index %d", e.index)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("occurrence index %d", r.value.OccurrenceIndex)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenElement) inspectionExpectation() {}

func (tokenElement) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenElement) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.ElementIndex == e.index {
		return provedResult
	}
	text := fmt.Sprintf("element index %d", e.index)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("element index %d", r.value.ElementIndex)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenDelegated) inspectionExpectation() {}

func (tokenDelegated) invalid() (evaluationResult, bool) {
	return evaluationResult{}, false
}

func (e tokenDelegated) evaluateInspection(i cli.Inspection) evaluationResult {
	r := e.token.inspection(i)
	if r.status == resolutionFound && r.value.DelegatedIndex == e.index {
		return provedResult
	}
	text := fmt.Sprintf("delegated index %d", e.index)
	expected := evaluationText(text)
	if r.status != resolutionFound {
		return r.failure(expected)
	}
	if r.value.Redacted {
		return redactedToken(r.subject)
	}
	text = fmt.Sprintf("delegated index %d", r.value.DelegatedIndex)
	actual := evaluationText(text)
	return disprovedResult(r.subject, expected, actual)
}

func (tokenOwner) inspectionExpectation() {}

func (e tokenOwner) evaluateInspection(inspection cli.Inspection) evaluationResult {
	base := evaluationText("configured semantic owner")
	r := e.token.inspectionRecord(inspection)
	if r.status != resolutionFound {
		return r.failure(base)
	}
	token := r.value
	label := r.subject
	var match resolution[bool]
	var expected, actual evaluationField
	switch owner := e.owner.(type) {
	case CommandLocator:
		id := owner.admittedID(inspection)
		equal := token.Command == id.value
		match = id.project(equal, label)
		if match.status != resolutionFound || !match.value {
			if !token.Redacted {
				coordinate := owner.relationLabel()
				expected = qualifySubject(base, coordinate)
				actual = inspectionCommandWitness(token.Command, inspection)
			}
		}
	case DeclarationIdentityLocator:
		if token.Declaration.Kind == cli.DeclarationKindUnknown {
			detail := evaluationText("no declaration identity")
			return disprovedResult(label, base, detail)
		}
		resolved := inspectionIdentity(owner, inspection)
		equal := token.Declaration == resolved.value
		match = resolved.project(equal, label)
		if match.status != resolutionFound || !match.value {
			if !token.Redacted {
				expected = operandRequirement(base, owner)
				if match.status == resolutionFound {
					witness := inspectionDeclarationWitness(resolved.value, inspection)
					coordinate := relationCoordinate(witness)
					expected = qualifySubject(base, coordinate)
				} else {
					match.detail = declarationResolutionCause(match.status)
				}
				actual = inspectionDeclarationWitness(token.Declaration, inspection)
			}
		}
	case FactLocator:
		if token.Destination == 0 {
			detail := evaluationText("no value destination")
			return disprovedResult(label, base, detail)
		}
		fact := owner.inspectionRecord(inspection)
		equal := token.Destination == fact.value.ID
		match = fact.project(equal, label)
		if match.status != resolutionFound || !match.value {
			if !token.Redacted {
				name := owner.label()
				coordinate := relationCoordinate(name)
				expected = qualifySubject(base, coordinate)
				actual = tokenDestinationWitness(token, inspection)
			}
		}
	case ValueLocator:
		if token.Destination == 0 {
			detail := evaluationText("no value destination")
			return disprovedResult(label, base, detail)
		}
		id := owner.inspectionID(inspection)
		equal := token.Destination == id.value
		match = id.project(equal, label)
		if match.status != resolutionFound || !match.value {
			if !token.Redacted {
				coordinate := owner.relationLabel()
				expected = qualifySubject(base, coordinate)
				actual = tokenDestinationWitness(token, inspection)
			}
		}
	default:
		detail := evaluationText("invalid token-owner locator")
		return disprovedResult(label, base, detail)
	}
	if match.status != resolutionFound {
		if token.Redacted {
			expected = base
			match.detail = evaluationText("redacted token-owner coordinate cannot be resolved")
		}
		return match.failure(expected)
	}
	if match.value {
		return provedResult
	}
	if token.Redacted {
		want := evaluationText("redacted expected token property")
		detail := evaluationText("redacted observed token property")
		return disprovedResult(label, want, detail)
	}
	return disprovedResult(label, expected, actual)
}

// A declaration witness may explain the destination only if the retained
// declaration relation establishes that exact destination.
func tokenDestinationWitness(token cli.TokenInspection, inspection cli.Inspection) evaluationField {
	if token.Destination == 0 {
		return evaluationText("no value destination")
	}
	var destination cli.ValueID
	switch identity := token.Declaration; identity.Kind {
	case cli.DeclarationKindFlag:
		destination = inspection.Flags[identity.Flag].Destination
	case cli.DeclarationKindFlagSpelling:
		destination = inspection.Flags[inspection.FlagSpellings[identity.FlagSpelling].Flag].Destination
	case cli.DeclarationKindArgumentTerm:
		destination = inspection.ArgumentTerms[identity.ArgumentTerm].Destination
	case cli.DeclarationKindEnvironmentInput:
		destination = inspection.EnvironmentInputs[identity.EnvironmentInput].Destination
	default:
		// Other declarations do not identify a token destination.
	}
	if destination == token.Destination {
		parent := inspectionDeclarationWitness(token.Declaration, inspection)
		return qualifySubject(parent, subjectValue)
	}
	field := locatorIDField{
		noun:   evaluationText("value destination"),
		prefix: "value destination id",
		value:  uint64(token.Destination),
	}
	return field
}

func (inspectionObservedInputSources) inspectionExpectation() {}

func (e inspectionObservedInputSources) evaluateInspection(inspection cli.Inspection) evaluationResult {
	return observedInputSourcesExactly(inspection, e.kind, e.sources)
}

func (e tokenOwner) invalid() (evaluationResult, bool) {
	requirement := evaluationText("configured semantic owner")
	if !e.token.valid || e.token.index < 0 {
		label := evaluationText("token")
		actual := evaluationText("invalid token locator")
		outcome := disprovedResult(label, requirement, actual)
		return outcome, true
	}
	var actual evaluationField
	switch owner := e.owner.(type) {
	case CommandLocator:
		if !owner.valid() {
			actual = observed(subjectCommand, observationInvalidLocator)
		}
	case DeclarationIdentityLocator:
		if !validDeclaration(owner) {
			actual = observed(subjectDeclaration, observationLocatorDoesNotIdentify)
		}
	case FactLocator:
		if !owner.valid() {
			actual = observed(subjectFact, observationInvalidLocator)
		}
	case ValueLocator:
		if !owner.valid() {
			actual = observed(subjectValue, observationInvalidLocator)
		}
	default:
		actual = evaluationText("invalid token-owner locator")
	}
	if actual == nil {
		return evaluationResult{}, false
	}
	text := fmt.Sprintf("token at index %d", e.token.index)
	subject := evaluationText(text)
	outcome := disprovedResult(subject, requirement, actual)
	return outcome, true
}

func observedInputSourceAuthored(sources []InputSourceLocator) (evaluationResult, bool) {
	subject := evaluationText("observed input sources")
	missing := observed(subjectInputSource, observationInvalidLocator)
	for index, source := range sources {
		want := fmt.Sprintf("source at position %d", index)
		expected := evaluationText(want)
		if outcome, invalid := operandFailure(subject, expected, missing, source); invalid {
			return outcome, true
		}
	}
	return evaluationResult{}, false
}

func (e inspectionObservedInputSources) invalid() (evaluationResult, bool) {
	return observedInputSourceAuthored(e.sources)
}

func (l InputOriginLocator) selectionID(origins map[cli.InputOriginID]cli.InputOrigin) resolution[cli.InputOriginID] {
	switch c := l.coordinate.(type) {
	case *originByID:
		r := resolution[cli.InputOriginID]{
			value:  c.id,
			status: resolutionFound,
		}
		return r
	case *originInParent:
		parent := c.parent.selectionID(origins)
		if parent.status != resolutionFound {
			return parent
		}
		if origins == nil {
			r := resolution[cli.InputOriginID]{
				status: resolutionNotProvable,
				detail: evaluationText("operation does not expose origin relationships"),
			}
			return r
		}
		origin, ok := origins[parent.value]
		if !ok {
			r := resolution[cli.InputOriginID]{
				status: resolutionAbsent,
				detail: evaluationText("parent origin is absent"),
			}
			return r
		}
		if c.index >= len(origin.Parents) {
			r := resolution[cli.InputOriginID]{
				status: resolutionAbsent,
				detail: evaluationText("origin parent relationship is absent"),
			}
			return r
		}
		r := resolution[cli.InputOriginID]{
			value:  origin.Parents[c.index],
			status: resolutionFound,
		}
		return r
	case *originForToken:
		r := resolution[cli.InputOriginID]{
			status: resolutionNotProvable,
			detail: evaluationText("selection observation does not expose the token lookup domain"),
		}
		return r
	default:
		panic("clitest: invalid admitted input origin coordinate")
	}
}
