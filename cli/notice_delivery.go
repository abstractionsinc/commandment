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

	return result
}
