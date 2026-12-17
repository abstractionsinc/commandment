package cli

import (
	"context"
	"slices"
	"strings"
)

type noticeCapability[C any] struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// SuppressWhen declares Notice suppression evaluated from finalized invocation semantics when
// condition and match both apply; it does not reread application-mutated execution configuration.
func (n noticeCapability[C]) SuppressWhen(condition Condition, match NoticeMatch) {
	stageNoticeSuppression(n.session, n.profile, condition, match)
}

func stageNoticeSuppression(session *declarationSession, profile grammarProfileCaseRef, condition Condition, match NoticeMatch) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		valid := condition.state.validFor(draft.identity)
		if valid {
			valid = match.valid()
		}
		record := noticeSuppressionDraft{
			position:  position,
			command:   command,
			profile:   profile,
			condition: condition,
			match:     match,
			valid:     valid,
		}
		draft.noticeSuppressions.append(draft, record)
	})
}

type noticeMatch struct {
	All          bool
	Severity     uint8
	Code         string
	AdvisoryCode string
}

func (m noticeMatch) Valid() bool {
	if NoticeSeverity(m.Severity) > NoticeSeverityWarning {
		return false
	}
	narrow := m.Severity != 0 || m.Code != "" || m.AdvisoryCode != ""
	if m.All {
		return !narrow
	}
	return narrow
}

type noticeSuppressionRecord struct {
	command   CommandID
	profile   GrammarProfileID
	position  declarationPosition
	match     noticeMatch
	condition condition
}

func acceptNoticeSuppressionRecord(command CommandID, position declarationPosition, match noticeMatch, condition condition) noticeSuppressionRecord {
	if !command.present() {
		panic("semantic: invalid Notice suppression record")
	}
	if position == 0 {
		panic("semantic: invalid Notice suppression record")
	}
	if !match.Valid() {
		panic("semantic: invalid Notice suppression record")
	}
	if !condition.Valid() {
		panic("semantic: invalid Notice suppression record")
	}
	record := noticeSuppressionRecord{
		command:   command,
		position:  position,
		match:     match,
		condition: condition,
	}

	return record
}

// projectLifecycleNoticeInspections projects declaration lifecycle warnings from the
// exact declarations exercised by this invocation. It deliberately reuses the
// existing Notice suppression contract; lifecycle state remains owned by the
// declaration and this function only projects an operation-local observation.
func projectLifecycleNoticeInspections(operation *invocation, locale Locale, grammar grammarResult, values valueAnalysis, policy policyAnalysis) []NoticeInspection {
	model := operation.analysis.model
	candidates := collectLifecycleNoticeCandidates(operation, locale, grammar, values)
	result := make([]NoticeInspection, 0, len(candidates))
	for _, candidate := range candidates {
		notice := cloneNotice(candidate)
		item := NoticeInspection{
			Notice: notice,
		}
		for _, suppression := range lifecycleNoticeSuppressions(model, policy, candidate) {
			item.Suppression = NoticeSuppressionSuppressed
			item.SuppressedBy = append(item.SuppressedBy, suppression)
		}
		if len(item.SuppressedBy) == 0 && policy.SuppressionComplete {
			item.Suppression = NoticeSuppressionNotSuppressed
		}
		result = append(result, item)
	}
	return result
}

func (op *invocation) lifecycleAttempts(locale Locale, grammar grammarResult, values valueAnalysis, policy policyAnalysis) []noticeDeliveryAttempt {
	inspections := projectLifecycleNoticeInspections(op, locale, grammar, values, policy)
	result := make([]noticeDeliveryAttempt, 0, len(inspections))
	for index, item := range inspections {
		if item.Suppression == NoticeSuppressionSuppressed {
			continue
		}
		attempt := noticeDeliveryAttempt{
			Index:  index,
			Phase:  NoticePhaseAnalysis,
			Notice: item.Notice,
		}
		result = append(result, attempt)
	}
	return result
}

func projectProviderWarningNoticeInspections(operation *invocation, grammar grammarResult, policy policyAnalysis) []NoticeInspection {
	if operation == nil || operation.analysis == nil {
		return nil
	}
	model := operation.analysis.model
	outcomes := operation.analysis.providers.outcomes()
	if len(outcomes) == 0 {
		return nil
	}
	owners := make([]CommandID, 0, len(outcomes))
	for owner := range outcomes {
		owners = append(owners, owner)
	}
	slices.Sort(owners)

	effectiveGrammar, hasGrammar := operationGrammarScope(operation, operation.analysis, grammar.SelectedProfiles)
	selectedEntries := make(map[CommandID]string, len(grammar.Selection.Steps))
	if hasGrammar {
		for _, step := range grammar.Selection.Steps {
			if len(step.Commands) == 0 || !step.Entry.present() {
				continue
			}
			owner := step.Commands[0]
			for _, entry := range effectiveGrammar.CommandEntries(owner) {
				if entry.id == step.Entry {
					selectedEntries[owner] = entry.name
					break
				}
			}
		}
	}

	var result []NoticeInspection
	for _, owner := range owners {
		namespace := outcomes[owner]
		ownerPath := model.pathNames(owner)
		var ownerDialect dialect
		var hasDialect bool
		if hasGrammar {
			ownerDialect, hasDialect = effectiveGrammar.Dialect(owner)
		}
		selectedEntry, hasSelectedEntry := selectedEntries[owner]
		for _, outcome := range namespace.results {
			if outcome.status != providerOutcomeReady {
				continue
			}
			for index, warning := range outcome.batch.warnings {
				if warning.conditional {
					if !hasSelectedEntry {
						continue
					}
					if !providerWarningEntryMatches(selectedEntry, warning.entry, ownerDialect, hasDialect) {
						continue
					}
				}
				notice := Notice{
					Provider:     outcome.provider,
					WarningIndex: index,
					Code:         NoticeProviderWarning,
					AdvisoryCode: AdvisoryCode(warning.code),
					Severity:     NoticeSeverityWarning,
					Message:      warning.message,
					Command:      owner,
					CommandPath:  slices.Clone(ownerPath),
					Declaration: DeclarationIdentity{
						Kind:    DeclarationKindCommand,
						Command: owner,
					},
				}
				item := NoticeInspection{
					Notice: notice,
				}
				for _, suppression := range lifecycleNoticeSuppressions(model, policy, notice) {
					item.Suppression = NoticeSuppressionSuppressed
					item.SuppressedBy = append(item.SuppressedBy, suppression)
				}
				if len(item.SuppressedBy) == 0 && policy.SuppressionComplete {
					item.Suppression = NoticeSuppressionNotSuppressed
				}
				result = append(result, item)
			}
		}
	}
	return result
}

func providerWarningEntryMatches(selectedEntry, warningEntry string, ownerDialect dialect, hasDialect bool) bool {
	if !hasDialect {
		return selectedEntry == warningEntry
	}
	left, leftOK := normalizeName(ownerDialect.commandNormalization, selectedEntry)
	right, rightOK := normalizeName(ownerDialect.commandNormalization, warningEntry)
	if !leftOK || !rightOK {
		return selectedEntry == warningEntry
	}
	return left == right
}

func (op *invocation) providerWarningAttempts(grammar grammarResult, policy policyAnalysis) []noticeDeliveryAttempt {
	inspections := projectProviderWarningNoticeInspections(op, grammar, policy)
	result := make([]noticeDeliveryAttempt, 0, len(inspections))
	for index, item := range inspections {
		if item.Suppression == NoticeSuppressionSuppressed {
			continue
		}
		attempt := noticeDeliveryAttempt{
			Index:  index,
			Phase:  NoticePhaseAnalysis,
			Notice: item.Notice,
		}
		result = append(result, attempt)
	}
	return result
}

func collectLifecycleNoticeCandidates(operation *invocation, locale Locale, grammar grammarResult, values valueAnalysis) []Notice {
	model := operation.analysis.model
	var source *projectionSource
	var domainOwners map[ValueDomainEntryID]domainPresentation
	// Replacement topology and the model schema snapshot are needed only when
	// a deprecated declaration has actually produced a Notice. An invocation
	// without warnings performs no static reachability or projection work.
	ensureSource := func() *projectionSource {
		if source != nil {
			return source
		}
		records, effectiveGrammar, available := model.schemaSnapshot()
		if !available {
			panic("cli: lifecycle Notice projection unavailable")
		}
		valid := model.Valid()
		application := model.Application()
		prepared, err := prepareProjectionSource(valid, application, records, effectiveGrammar, staticAnalysis{})
		if err != nil {
			panic("cli: lifecycle Notice projection invalid")
		}
		source = prepared
		return source
	}
	ensureDomainOwners := func() map[ValueDomainEntryID]domainPresentation {
		if domainOwners != nil {
			return domainOwners
		}
		projection := ensureSource()
		domainOwners = domainEntryPresentationOwners(projection.records.valueDomains)
		return domainOwners
	}
	var seen map[lifecycleNoticeKey]struct{}
	var result []Notice

	for _, occurrence := range grammar.Occurrences {
		spelling, _ := model.FlagSpelling(occurrence.Spelling)
		applicationInfo := model.Application()
		state, _ := evaluateLifecycle(applicationInfo.release, spelling.lifecycle, "")
		if state != LifecycleStateDeprecated {
			continue
		}
		flag, _ := model.Flag(spelling.flag)
		id := spelling.meta.id
		key := lifecycleNoticeKey{
			kind: DeclarationKindFlagSpelling,
			id:   uint32(id),
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		if seen == nil {
			seen = make(map[lifecycleNoticeKey]struct{})
		}
		seen[key] = struct{}{}
		projection := ensureSource()
		spellingGrammar, ok := projection.spellingGrammar[id]
		if !ok {
			panic("cli: lifecycle Notice spelling projection missing")
		}
		identity := flagSpellingReplacementIdentity(id)
		replacement, _, err := projection.genericReplacement(identity, spelling.lifecycle)
		if err != nil {
			panic("cli: lifecycle Notice replacement projection invalid")
		}
		command := flag.command
		localization := operation.LocalizationForCommand(command)
		reason := referenceText(localization, string(locale), spelling.lifecycle.Reason)
		path := model.pathNames(command)
		declaration := DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: id,
		}
		owned := cloneReplacement(replacement)
		notice := Notice{
			Code:        NoticeDeprecatedFlag,
			Severity:    NoticeSeverityWarning,
			Reason:      reason,
			Subject:     spellingGrammar.text,
			Command:     command,
			CommandPath: path,
			Declaration: declaration,
			Replacement: owned,
		}
		result = append(result, notice)
	}

	// Destination publication order is the declared/provider order retained by
	// the model. The settled-result map is lookup-only: map iteration must not
	// define semantic Notice order.
	for _, ordered := range model.Destinations() {
		destination := ordered.meta.id
		resolution, ok := values.Destinations[destination]
		if !ok || resolution.State != destinationStateResolved {
			continue
		}
		record, _ := model.Destination(destination)
		command := record.command
		for _, candidateID := range resolution.Contributors {
			candidate := values.Candidates[candidateID]
			entries := acceptedDeprecatedDomainEntries(model, destination, candidate)
			if len(entries) == 0 {
				continue
			}
			for _, entry := range entries {
				id := entry.meta.id
				key := lifecycleNoticeKey{
					kind: DeclarationKindValueDomainEntry,
					id:   uint32(id),
				}
				if _, duplicate := seen[key]; duplicate {
					continue
				}
				if seen == nil {
					seen = make(map[lifecycleNoticeKey]struct{})
				}
				seen[key] = struct{}{}
				projection := ensureSource()
				replacement, present, err := projection.domainEntryReplacement(entry)
				if err != nil {
					panic("cli: lifecycle Notice domain replacement projection invalid")
				}
				if !present {
					replacement = nil
				}
				sensitive := record.sensitive || candidate.Meta.Sensitive
				subject := entry.name
				if sensitive {
					subject = ""
				}
				owners := ensureDomainOwners()
				application := model.Application()
				localization := owners[id].localizationOr(application.localization)
				reason := referenceText(localization, string(locale), entry.lifecycle.Reason)
				path := model.pathNames(command)
				declaration := DeclarationIdentity{
					Kind:             DeclarationKindValueDomainEntry,
					ValueDomainEntry: id,
				}
				owned := cloneReplacement(replacement)
				notice := Notice{
					Code:        NoticeDeprecatedValue,
					Severity:    NoticeSeverityWarning,
					Reason:      reason,
					Subject:     subject,
					Command:     command,
					CommandPath: path,
					Declaration: declaration,
					Replacement: owned,
					Sensitive:   sensitive,
				}
				result = append(result, notice)
			}
		}
	}
	return result
}

type lifecycleNoticeKey struct {
	kind DeclarationKind
	id   uint32
}

func acceptedDeprecatedDomainEntries(model *model, destination ValueID, candidate valueCandidateObservation) []domainEntryRecord {
	seen := make(map[ValueDomainEntryID]struct{})
	var result []domainEntryRecord
	for _, index := range model.ValueDomainIndexesForDestination(destination) {
		domain, ok := model.ValueDomain(index)
		if !ok {
			continue
		}

		for _, use := range domain.uses {
			if use.destination != destination {
				continue
			}
			ids := acceptedDomainMatches(candidate, use.kind)
			if len(ids) == 0 {
				continue
			}
			matches := make(map[ValueDomainEntryID]struct{}, len(ids))
			for _, id := range ids {
				matches[id] = struct{}{}
			}
			for _, id := range domain.entries() {
				entry, _ := model.DomainEntry(id)
				if _, matched := matches[id]; !matched {
					continue
				}
				applicationInfo := model.Application()
				state, _ := evaluateLifecycle(applicationInfo.release, entry.lifecycle, "")
				if state != LifecycleStateDeprecated {
					continue
				}
				if _, duplicate := seen[entry.meta.id]; duplicate {
					continue
				}
				seen[entry.meta.id] = struct{}{}
				result = append(result, entry)
			}
		}
	}
	return result
}

func acceptedDomainMatches(candidate valueCandidateObservation, kind ValueDomainUseKind) []ValueDomainEntryID {
	var result []ValueDomainEntryID
	switch kind {
	case ValueDomainUseDestination:
		if candidate.HasInput && candidate.HasValue && candidate.DomainEntry.present() {
			result = append(result, candidate.DomainEntry)
		}
	case ValueDomainUseSequenceElement:
		for _, element := range candidate.Elements {
			if element.HasInput && element.HasValue && element.DomainEntry.present() {
				result = append(result, element.DomainEntry)
			}
		}
	case ValueDomainUseMapKey:
		for _, entry := range candidate.Entries {
			if entry.Key.HasInput && entry.Key.HasValue && entry.Key.DomainEntry.present() {
				result = append(result, entry.Key.DomainEntry)
			}
		}
	case ValueDomainUseMapValue:
		for _, entry := range candidate.Entries {
			if entry.Value.HasInput && entry.Value.HasValue && entry.Value.DomainEntry.present() {
				result = append(result, entry.Value.DomainEntry)
			}
		}
	case ValueDomainUseUnknown:
	}
	return result
}

func lifecycleNoticeSuppressions(model *model, policy policyAnalysis, notice Notice) []NoticeSuppressionLocator {
	var result []NoticeSuppressionLocator
	indexes := make(map[CommandID]int)
	for _, record := range model.NoticeSuppressions() {
		index := indexes[record.command]
		indexes[record.command] = index + 1
		key := noticeSuppressionKey{
			Command: record.command,
			Index:   index,
		}
		runtime, ok := policy.Suppressions[key]
		if !ok {
			continue
		}
		if !runtime.Matched {
			continue
		}
		if !lifecycleNoticeMatches(notice, record.match) {
			continue
		}
		result = append(result, NoticeSuppressionLocator{
			Command: record.command,
			Index:   index,
		})
	}
	return result
}

func lifecycleNoticeMatches(notice Notice, match noticeMatch) bool {
	if match.All {
		return true
	}
	if match.Severity != 0 && uint8(notice.Severity) != match.Severity {
		return false
	}
	if match.Code != "" && string(notice.Code) != match.Code {
		return false
	}
	if match.AdvisoryCode != "" && string(notice.AdvisoryCode) != match.AdvisoryCode {
		return false
	}
	return true
}

// NoticeHandler synchronously receives one deliverable Notice for an invocation. A
// returned error is recorded as notice-delivery failure but does not stop later
// Notice delivery or the application execution pipeline.
type NoticeHandler func(context.Context, Notice) error

// NoticeCode is the stable machine classification of a normalized nonfatal Notice. Exact
// subjects remain in structured identity fields such as Declaration and AdvisoryCode.
type NoticeCode string

const (
	// NoticeAdvisory classifies a normalized application Advisory; AdvisoryCode retains its application classification.
	NoticeAdvisory NoticeCode = "advisory"
	// NoticeDeprecatedCommand reports invocation of a deprecated command declaration.
	NoticeDeprecatedCommand NoticeCode = "deprecated-command"
	// NoticeDeprecatedFlag reports invocation of a deprecated flag spelling/declaration.
	NoticeDeprecatedFlag NoticeCode = "deprecated-flag"
	// NoticeDeprecatedArgument reports use of a deprecated argument declaration.
	NoticeDeprecatedArgument NoticeCode = "deprecated-argument"
	// NoticeDeprecatedValue reports use of a deprecated finite-domain value or alias.
	NoticeDeprecatedValue NoticeCode = "deprecated-value"
	// NoticeSignalHint carries nonfatal signal-related guidance from the Commandment runtime.
	NoticeSignalHint NoticeCode = "signal-hint"
	// NoticeProviderWarning reports a nonfatal warning staged by an accepted dynamic command provider.
	NoticeProviderWarning NoticeCode = "provider-warning"
)

// NoticeSeverity is presentation severity for a Notice; it does not change semantic
// validity, execution eligibility, or delivery ordering.
type NoticeSeverity uint8

func (s NoticeSeverity) valid() bool {
	return s == NoticeSeverityInformation || s == NoticeSeverityWarning
}

const (
	// NoticeSeverityUnknown is the zero value and is not a valid deliverable severity.
	NoticeSeverityUnknown NoticeSeverity = iota
	// NoticeSeverityInformation marks informational presentation.
	NoticeSeverityInformation
	// NoticeSeverityWarning marks warning presentation.
	NoticeSeverityWarning
)

// NoticeMatch selects Notices for declarative delivery suppression. Nonzero criteria
// are conjunctive. The zero value is invalid; All explicitly matches every Notice
// and cannot be combined with narrower criteria.
type NoticeMatch struct {
	All          bool
	Severity     NoticeSeverity
	Code         NoticeCode
	AdvisoryCode AdvisoryCode
}

// AdvisorySubject is one declared Advisory subject projected with its finalized detached
// value state. Destination remains present even when State is unavailable.
type AdvisorySubject struct {
	Destination ValueID
	State       ValueState
}

// Notice is structured nonfatal semantic information produced by analysis or runtime
// lifecycle. Suppression affects delivery only: the Notice remains semantically
// present for applicable artifacts. AdvisorySubjects preserve declared Advisory subject
// order. Sensitive marks presentation that must be redacted by library-generated output.
type Notice struct {
	// Provider and WarningIndex identify an accepted provider warning by its zero-based batch position.
	Provider     CommandProviderID
	WarningIndex int

	Code         NoticeCode
	AdvisoryCode AdvisoryCode
	Severity     NoticeSeverity

	Message string
	Reason  string
	Hint    string

	Subject     string
	CommandPath []string

	Command     CommandID
	Declaration DeclarationIdentity
	Replacement *DeclarationReplacement

	AdvisorySubjects []AdvisorySubject
	Sensitive        bool
}

// NoticePhase identifies the invocation phase in which Notice delivery was attempted.
type NoticePhase uint8

const (
	// NoticePhaseUnknown is the zero value and does not identify a delivery phase.
	NoticePhaseUnknown NoticePhase = iota
	// NoticePhaseAnalysis identifies Notice delivery associated with invocation analysis.
	NoticePhaseAnalysis
	// NoticePhaseExecution identifies Notice delivery associated with application execution.
	NoticePhaseExecution
	// NoticePhaseCleanup identifies Notice delivery associated with Commandment cleanup.
	NoticePhaseCleanup
)

// NoticeDeliveryFailure identifies one failed delivery attempt by deterministic
// delivery index, phase, code, and command path.
type NoticeDeliveryFailure struct {
	Index       int
	Phase       NoticePhase
	Code        NoticeCode
	CommandPath []string
}

// noticeDeliveryAttempt is one already-admitted Notice delivery operation.
// The owning invocation fixes its index and phase before execution.
type noticeDeliveryAttempt struct {
	Index  int
	Phase  NoticePhase
	Notice Notice
}

// deliverNotices snapshots all accepted attempts before invoking any handler.
// A failed attempt does not prevent subsequent delivery, and handlers receive
// their own detached Notice values.
func deliverNotices(ctx context.Context, operation *invocation, handler NoticeHandler, attempts []noticeDeliveryAttempt) []error {
	if handler == nil || len(attempts) == 0 {
		return nil
	}

	prepared := make([]noticeDeliveryAttempt, len(attempts))
	for i, attempt := range attempts {
		if attempt.Index < 0 {
			panic("cli: invalid accepted Notice delivery attempt")
		}
		if !attempt.Phase.valid() {
			panic("cli: invalid accepted Notice delivery attempt")
		}
		if attempt.Notice.Code == "" {
			panic("cli: invalid accepted Notice delivery attempt")
		}
		clonedNotice := cloneNotice(attempt.Notice)
		prepared[i] = noticeDeliveryAttempt{
			Index:  attempt.Index,
			Phase:  attempt.Phase,
			Notice: clonedNotice,
		}
	}

	var failures []error
	for _, attempt := range prepared {
		deliveredNotice := cloneNotice(attempt.Notice)
		if err := handler(ctx, deliveredNotice); err != nil {
			failure := wrapNoticeDeliveryFailure(operation, attempt, err)
			failures = append(failures, failure)
		}
	}
	return failures
}

func wrapNoticeDeliveryFailure(operation *invocation, attempt noticeDeliveryAttempt, err error) error {
	message := noticeDeliveryErrorText(attempt.Index)
	wrapped := &integrationFailureError{
		message: message,
		err:     err,
	}

	notice := attempt.Notice
	phase := diagnosticNoticePhase(attempt.Phase)
	detail := diagnosticNoticeDeliveryFailure{
		Index:       attempt.Index,
		Phase:       phase,
		Code:        string(notice.Code),
		CommandPath: append([]string(nil), notice.CommandPath...),
	}
	presentation := operation.FrameworkPresentation()
	failurePayload := payload{
		Diagnostics: []diagnostic{{
			Code:           string(DiagnosticNoticeDeliveryFailure),
			CommandPath:    append([]string(nil), notice.CommandPath...),
			NoticeDelivery: &detail,
		}},
		Presentation: presentation,
	}
	return retainDiagnosticFailure(failurePayload, wrapped)
}

func diagnosticNoticePhase(phase NoticePhase) analysisDiagnosticNoticePhase {
	switch phase {
	case NoticePhaseAnalysis:
		return diagnosticNoticePhaseAnalysis
	case NoticePhaseExecution:
		return diagnosticNoticePhaseExecution
	case NoticePhaseCleanup:
		return diagnosticNoticePhaseCleanup
	default:
		return ""
	}
}

func (p NoticePhase) valid() bool {
	switch p {
	case NoticePhaseAnalysis, NoticePhaseExecution, NoticePhaseCleanup:
		return true
	default:
		return false
	}
}

func cloneNotice(notice Notice) Notice {
	cloned := notice
	cloned.CommandPath = append([]string(nil), notice.CommandPath...)
	cloned.AdvisorySubjects = append([]AdvisorySubject(nil), notice.AdvisorySubjects...)
	if notice.Replacement != nil {
		cloned.Replacement = new(*notice.Replacement)
	}
	return cloned
}

func (op *invocation) advisoryAttempts(locale Locale, values valueAnalysis, analysis policyAnalysis) ([]noticeDeliveryAttempt, error) {
	model := op.analysis.model
	if len(analysis.Notices) == 0 {
		return nil, nil
	}
	attempts := make([]noticeDeliveryAttempt, 0, len(analysis.Notices))
	for index, notice := range analysis.Notices {
		if len(notice.SuppressedBy) != 0 {
			continue
		}
		record, ok := model.Advisory(notice.AdvisoryID)
		if !ok {
			return nil, errInvalidModelTopology
		}
		path := model.pathNames(record.command)
		projectedNotice := projectAdvisoryNotice(op, locale, values, record, notice, path)
		attempt := noticeDeliveryAttempt{
			Index:  index,
			Phase:  NoticePhaseAnalysis,
			Notice: projectedNotice,
		}
		attempts = append(attempts, attempt)
	}
	return attempts, nil
}

func projectAdvisoryNotice(operation *invocation, locale Locale, values valueAnalysis, record advisoryRecord, notice advisoryNotice, path []string) Notice {
	model := operation.analysis.model
	severity, _ := projectNoticeSeverity(notice.Severity)
	localization := operation.LocalizationForCommand(record.command)
	localeText := string(locale)
	message := referenceText(localization, localeText, notice.Message)
	reason := referenceText(localization, localeText, notice.Reason)
	hint := referenceText(localization, localeText, notice.Hint)
	result := Notice{
		Code:         NoticeAdvisory,
		AdvisoryCode: AdvisoryCode(notice.AdvisoryCode),
		Severity:     severity,
		Message:      message,
		Reason:       reason,
		Hint:         hint,
		Command:      record.command,
		CommandPath:  append([]string(nil), path...),
	}
	for _, destination := range record.definition.subjects {
		subject := AdvisorySubject{
			Destination: destination,
		}
		if record, ok := model.Destination(destination); ok {
			if state, ok := prepareValueState(record, values); ok {
				subject.State = state
			}
		}
		result.AdvisorySubjects = append(result.AdvisorySubjects, subject)
	}
	if len(record.definition.messageArguments) != 0 {
		pairs := make([]string, 0, 2*len(record.definition.messageArguments))
		for _, argument := range record.definition.messageArguments {
			text := "<unavailable>"
			for _, subject := range result.AdvisorySubjects {
				if subject.Destination != argument.Destination {
					continue
				}
				representation, available := subject.State.Representation()
				switch {
				case subject.State.Sensitive() || representation.Redacted:
					text = "<redacted>"
				case available && subject.State.State() == ResolutionStateResolved && representation.Kind == ValueRepresentationText:
					text = representation.Text
				}
				break
			}
			pairs = append(pairs, "{"+argument.Name+"}", text)
		}
		result.Message = strings.NewReplacer(pairs...).Replace(result.Message)
	}

	return result
}
