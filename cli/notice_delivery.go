package cli

import "context"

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
		if attempt.Index < 0 || !validNoticePhase(attempt.Phase) || attempt.Notice.Code == "" {
			panic("cli: invalid accepted Notice delivery attempt")
		}
		prepared[i] = noticeDeliveryAttempt{
			Index:  attempt.Index,
			Phase:  attempt.Phase,
			Notice: cloneNotice(attempt.Notice),
		}
	}

	var failures []error
	for _, attempt := range prepared {
		if err := handler(ctx, cloneNotice(attempt.Notice)); err != nil {
			failures = append(failures, wrapNoticeDeliveryFailure(operation, attempt, err))
		}
	}
	return failures
}

func wrapNoticeDeliveryFailure(operation *invocation, attempt noticeDeliveryAttempt, err error) error {
	wrapped := &integrationFailureError{
		message: noticeDeliveryErrorText(attempt.Index),
		err:     err,
		policy:  integrationExitPolicyGenericFailure,
	}

	notice := attempt.Notice
	detail := diagnosticNoticeDeliveryFailure{
		Index:       attempt.Index,
		Phase:       diagnosticNoticePhase(attempt.Phase),
		Code:        string(notice.Code),
		CommandPath: append([]string(nil), notice.CommandPath...),
	}
	failurePayload := payload{
		Diagnostics: []diagnostic{{
			Code:           string(DiagnosticNoticeDeliveryFailure),
			CommandPath:    append([]string(nil), notice.CommandPath...),
			NoticeDelivery: &detail,
		}},
		Presentation: operation.FrameworkPresentation(),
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

func validNoticePhase(phase NoticePhase) bool {
	switch phase {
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
		replacement := *notice.Replacement
		cloned.Replacement = &replacement
	}
	return cloned
}

func buildAdvisoryNoticeDeliveryAttempts(operation *invocation, locale Locale, values valueAnalysis, analysis policyAnalysis) ([]noticeDeliveryAttempt, error) {
	model := operation.analysis.effectiveModel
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
		path := commandPathNames(model, record.command)
		noticeDeliveryAttemptValue := noticeDeliveryAttempt{
			Index:  index,
			Phase:  NoticePhaseAnalysis,
			Notice: projectAdvisoryNotice(operation, locale, values, record, notice, path),
		}
		attempts = append(attempts, noticeDeliveryAttemptValue)
	}
	return attempts, nil
}

func projectAdvisoryNotice(operation *invocation, locale Locale, values valueAnalysis, record advisoryRecord, notice advisoryNotice, path []string) Notice {
	model := operation.analysis.effectiveModel
	severity, _ := projectNoticeSeverity(notice.Severity)
	localization := operation.LocalizationForCommand(record.command)
	result := Notice{
		Code:         NoticeAdvisory,
		AdvisoryCode: AdvisoryCode(notice.AdvisoryCode),
		Severity:     severity,
		Message:      referenceText(localization, string(locale), notice.Message),
		Reason:       referenceText(localization, string(locale), notice.Reason),
		Hint:         referenceText(localization, string(locale), notice.Hint),
		Command:      record.command,
		CommandPath:  append([]string(nil), path...),
	}
	for _, destination := range record.definition.Subjects() {
		subject := AdvisorySubject{
			Destination: destination,
		}
		if state, ok := prepareValueState(model, values, destination); ok {
			subject.State = state
		}
		result.AdvisorySubjects = append(result.AdvisorySubjects, subject)
	}

	return result
}
