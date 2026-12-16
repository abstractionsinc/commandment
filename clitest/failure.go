package clitest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

const (
	reportMaxOutcomes   = 32
	reportMaxFieldBytes = 768
	reportMaxBytes      = 32 * 1024
)

const (
	reportMaxOutcomeBytes   = 3*reportMaxFieldBytes + 512
	reportTruncationReserve = 64
	reportNestedReserve     = 96
	reportNestedItemScale   = 2
)

type boundedReportWriter struct {
	out          strings.Builder
	hardLimit    int
	contentLimit int
	omittedBytes int
}

func reportFailures(t testing.TB, summary evaluationSummary) {
	t.Helper()
	report := formatReport(summary)
	if report == "" {
		return
	}
	t.Errorf("%s", report)
}

func fatalFailures(t testing.TB, outcomes ...evaluationResult) {
	t.Helper()
	summary := summarizeOutcomes(outcomes)
	reportFailures(t, summary)
	t.FailNow()
}

func formatReport(summary evaluationSummary) string {
	if summary.total == 0 {
		return ""
	}

	var out strings.Builder
	out.WriteString("clitest: expectation failed")

	const omissionReserve = 112
	rootBudget := reportMaxBytes - omissionReserve
	var written int
	for _, outcome := range summary.failures {
		failure := formatFailure(written+1, outcome)
		if out.Len()+len(failure) > rootBudget {
			break
		}
		out.WriteString(failure)
		written++
	}

	if omitted := summary.total - written; omitted > 0 {
		fmt.Fprintf(&out, "\n  ... %d additional failure(s) omitted to keep the report bounded", omitted)
	}
	if out.Len() > reportMaxBytes {
		panic("clitest: failure report budget invariant violated")
	}

	return out.String()
}

func newReportWriter(limit int) *boundedReportWriter {
	if limit < 0 {
		limit = 0
	}
	contentLimit := limit
	if contentLimit > reportTruncationReserve {
		contentLimit -= reportTruncationReserve
	} else {
		contentLimit = 0
	}

	writer := &boundedReportWriter{
		hardLimit:    limit,
		contentLimit: contentLimit,
	}
	return writer
}

func renderField(field evaluationField) string {
	writer := newReportWriter(reportMaxFieldBytes)
	writer.field(field)
	return writer.finish()
}

func (w *boundedReportWriter) field(field evaluationField) {
	switch field := field.(type) {
	case nil:
	case evaluationText:
		w.writeText(string(field))
	case quotedTextField:
		w.writeLiteral("\"")
		w.writeText(string(field))
		w.writeLiteral("\"")
	case evaluationBool:
		if field {
			w.writeLiteral("true")
		} else {
			w.writeLiteral("false")
		}
	case releaseLifecycleField:
		w.releaseLifecycle(field)
	case descriptionField:
		w.description(field)
	case helpLabelsField:
		w.helpLabels(field)
	case valueTypeField:
		w.valueType(field)
	case countRangeField:
		w.countRange(field.value)
	case stringsField:
		w.strings(field)
	case cardinalityField:
		w.cardinality(field)
	case expectedOrderField:
		w.expectedOrder(field)
	case observedOrderField:
		w.observedOrder(field)
	case completionRangesField:
		w.completionRanges(field)
	case runesField:
		w.runes(field)
	case completionMessageField:
		w.completionMessage(field)
	case diagnosticCodesField:
		w.diagnosticCodes(field)
	case resolutionStatesField:
		w.resolutionStates(field)
	case completionCursorField:
		w.completionCursor(field)
	case commandPathField:
		w.commandPath(field)
	case locatorIDField:
		w.writeText(field.prefix)
		w.writeLiteral(" ")
		w.unsigned(field.value)
	case commandIDField:
		w.writeLiteral("command id ")
		w.unsigned(uint64(field))
	case inputSpanField:
		w.inputSpan(field)
	case completionSpanField:
		w.completionSpan(field)
	case signalSenderField:
		w.signalSender(field)
	case timeField:
		text := field.value.Format(time.RFC3339Nano)
		w.writeLiteral(text)
	case noticeMatchField:
		w.noticeMatch(field)
	case semanticSubject:
		text := field.text()
		w.writeLiteral(text)
	case semanticRequirement:
		text := field.text()
		w.writeLiteral(text)
	case semanticObservation:
		text := field.text()
		w.writeLiteral(text)
	case semanticProperty:
		w.field(field.name)
		w.writeLiteral("=")
		w.field(field.value)
	case qualifiedSubject:
		if !emptyEvaluationField(field.base) {
			w.field(field.base)
			w.writeLiteral(" ")
		}
		w.field(field.qualifier)
	case indexedRelationSubject:
		w.field(field.noun)
		w.writeLiteral(" at index ")
		w.integer(field.index)
		w.writeLiteral(" of ")
		w.field(field.parent)
	case namedSubject:
		w.field(field.base)
		w.writeLiteral(" \"")
		w.writeText(field.name)
		w.writeLiteral("\"")
	case indexedSubjectField:
		w.field(field.base)
		w.writeLiteral(" at index ")
		w.integer(field.index)
	case prefixedDetail:
		w.writeText(field.prefix)
		w.field(field.detail)
	case comparisonField:
		w.field(field.name)
		w.writeText(field.separator)
		w.field(field.value)
	case *evaluationSummary:
		w.summary(*field)
	default:
		message := fmt.Sprintf("clitest: unsupported evaluation field %T", field)
		panic(message)
	}
}

func (w *boundedReportWriter) releaseLifecycle(value releaseLifecycleField) {
	w.writeLiteral("introduced=")
	w.writeText(value.IntroducedIn)
	w.writeLiteral("; deprecated=")
	w.writeText(value.DeprecatedIn)
	w.writeLiteral("; removed=")
	w.writeText(value.RemovedIn)
	w.writeLiteral("; reason=")
	w.writeText(value.Reason)
}

func (w *boundedReportWriter) description(value descriptionField) {
	w.writeLiteral("short=\"")
	w.writeText(value.Short)
	w.writeLiteral("\"; long=\"")
	w.writeText(value.Long)
	w.writeLiteral("\"")
}

func (w *boundedReportWriter) helpLabels(value helpLabelsField) {
	labels := [...]struct {
		name string
		text string
	}{
		{
			name: "usage",
			text: value.Usage,
		},
		{
			name: "commands",
			text: value.Commands,
		},
		{
			name: "arguments",
			text: value.Arguments,
		},
		{
			name: "flags",
			text: value.Flags,
		},
		{
			name: "global-flags",
			text: value.GlobalFlags,
		},
		{
			name: "aliases",
			text: value.Aliases,
		},
		{
			name: environmentLabel,
			text: value.Environment,
		},
		{
			name: "default",
			text: value.Default,
		},
		{
			name: "required",
			text: value.Required,
		},
		{
			name: "optional",
			text: value.Optional,
		},
		{
			name: "deprecated",
			text: value.Deprecated,
		},
	}
	for index, label := range labels {
		if index > 0 {
			w.writeLiteral("; ")
		}
		w.writeLiteral(label.name)
		w.writeLiteral("=")
		w.writeText(label.text)
	}
}

func (w *boundedReportWriter) valueType(value valueTypeField) {
	w.writeLiteral("kind=")
	w.unsigned(uint64(value.Kind))
	w.writeLiteral("; name=")
	w.writeText(value.Name)
}

func (w *boundedReportWriter) countRange(value cli.CountRange) {
	w.writeLiteral("minimum=")
	minimum := value.Minimum()
	w.integer(minimum)
	if maximum, bounded := value.Maximum(); bounded {
		w.writeLiteral("; maximum=")
		w.integer(maximum)
		return
	}
	w.writeLiteral("; maximum=<unbounded>")
}

func (w *boundedReportWriter) strings(values stringsField) {
	w.writeLiteral("[")
	for index, value := range values {
		if index > 0 {
			w.writeLiteral(", ")
		}
		w.writeLiteral("\"")
		w.writeText(value)
		w.writeLiteral("\"")
	}
	w.writeLiteral("]")
}

func (w *boundedReportWriter) cardinality(field cardinalityField) {
	w.writeText(field.name)
	w.writeLiteral("; count=")
	w.integer(field.count)
}

func (w *boundedReportWriter) expectedOrder(field expectedOrderField) {
	w.writeText(field.name)
	w.writeLiteral(" exact ordered collection")
	w.writeLiteral("; length=")
	w.integer(field.length)
	if field.mismatch != nil {
		w.writeLiteral("; index ")
		w.integer(*field.mismatch)
		w.writeLiteral("=")
		w.writeLiteral("<expected element>")
	}
}

func (w *boundedReportWriter) observedOrder(field observedOrderField) {
	w.writeText(field.name)
	w.writeLiteral("; length=")
	w.integer(field.length)
	if field.mismatch != nil {
		w.writeLiteral("; index ")
		w.integer(*field.mismatch)
		w.writeLiteral("=")
		w.writeLiteral("<different observed element>")
	}
}

func (w *boundedReportWriter) completionRanges(values completionRangesField) {
	w.writeLiteral("[")
	for index, value := range values {
		if index > 0 {
			w.writeLiteral(", ")
		}
		w.writeLiteral("{")
		w.integer(value.Start)
		w.writeLiteral(":")
		w.integer(value.End)
		w.writeLiteral("}")
	}
	w.writeLiteral("]")
}

func (w *boundedReportWriter) runes(values runesField) {
	w.writeLiteral("[")
	for index, value := range values {
		if index > 0 {
			w.writeLiteral(", ")
		}
		quoted := strconv.QuoteRune(value)
		w.writeLiteral(quoted)
	}
	w.writeLiteral("]")
}

func (w *boundedReportWriter) completionMessage(field completionMessageField) {
	w.writeLiteral("message ")
	w.integer(field.index)
	w.writeLiteral(" {kind=")
	w.unsigned(uint64(field.value.Kind))
	w.writeLiteral("; sensitive=")
	if field.value.Sensitive {
		w.writeLiteral("true; text=<redacted>")
	} else {
		w.writeLiteral("false; text=")
		w.writeText(field.value.Text)
	}
	w.writeLiteral("}")
}

func (w *boundedReportWriter) diagnosticCodes(values diagnosticCodesField) {
	w.writeLiteral("[")
	for index, value := range values {
		if index > 0 {
			w.writeLiteral(", ")
		}
		w.writeText(string(value))
	}
	w.writeLiteral("]")
}

func (w *boundedReportWriter) resolutionStates(values resolutionStatesField) {
	w.writeLiteral("[")
	for index, value := range values {
		if index > 0 {
			w.writeLiteral(", ")
		}
		w.unsigned(uint64(value))
	}
	w.writeLiteral("]")
}

func (w *boundedReportWriter) completionCursor(value completionCursorField) {
	w.writeLiteral("argument=")
	w.integer(value.Argument)
	w.writeLiteral("; byte=")
	w.integer(value.Byte)
}

func (w *boundedReportWriter) commandPath(values commandPathField) {
	w.writeLiteral("command path")
	for _, value := range values {
		w.writeLiteral(" \"")
		w.writeText(value)
		w.writeLiteral("\"")
	}
}

func (w *boundedReportWriter) inputSpan(span inputSpanField) {
	w.writeLiteral("source=")
	if span.Source == (cli.InputSourceID{}) {
		w.writeLiteral("none")
	} else {
		w.writeLiteral("present")
	}
	w.writeLiteral("; entry=")
	w.integer(span.Entry)
	w.inputPosition("; start={offset=", span.Start)
	w.inputPosition("}; end={offset=", span.End)
	w.writeLiteral("}")
}

func (w *boundedReportWriter) inputPosition(prefix string, p cli.InputPosition) {
	w.writeLiteral(prefix)
	w.integer(p.Offset)
	w.writeLiteral("; line=")
	w.integer(p.Line)
	w.writeLiteral("; column=")
	w.integer(p.Column)
}

func (w *boundedReportWriter) completionSpan(value completionSpanField) {
	w.writeLiteral("argument=")
	w.integer(value.Argument)
	w.writeLiteral("; start=")
	w.integer(value.Start)
	w.writeLiteral("; end=")
	w.integer(value.End)
}

func (w *boundedReportWriter) signalSender(value signalSenderField) {
	w.writeLiteral("process-id=")
	w.integer(value.ProcessID)
	w.writeLiteral("; user-id=")
	w.integer(value.UserID)
	w.writeLiteral("; code=")
	w.integer(value.Code)
}

func (w *boundedReportWriter) noticeMatch(value noticeMatchField) {
	w.writeLiteral("all=")
	all := strconv.FormatBool(value.All)
	w.writeLiteral(all)
	w.writeLiteral("; severity=")
	w.unsigned(uint64(value.Severity))
	w.writeLiteral("; code=\"")
	w.writeText(string(value.Code))
	w.writeLiteral("\"; advisory-code=\"")
	w.writeText(string(value.AdvisoryCode))
	w.writeLiteral("\"")
}

func (w *boundedReportWriter) summary(summary evaluationSummary) {
	var written int
	for _, outcome := range summary.failures {
		remaining := w.remaining()
		if remaining <= reportNestedReserve {
			break
		}

		limit := min(remaining-reportNestedReserve, reportMaxFieldBytes/reportNestedItemScale)
		item := newReportWriter(limit)
		if written > 0 {
			item.writeLiteral("; ")
		}
		item.field(outcome.subject)
		item.writeLiteral(": expected ")
		item.field(outcome.expected)
		if outcome.status == evaluationNotProvable {
			item.writeLiteral("; not provable: ")
		} else {
			item.writeLiteral("; observed: ")
		}
		item.field(outcome.observed)
		text := item.finish()
		w.writeLiteral(text)
		written++
	}

	if omitted := summary.total - written; omitted > 0 {
		if written > 0 {
			w.writeLiteral("; ")
		}
		text := fmt.Sprintf("... %d nested outcome(s) omitted", omitted)
		w.writeLiteral(text)
	}
}

func (w *boundedReportWriter) integer(value int) {
	text := strconv.Itoa(value)
	w.writeLiteral(text)
}

func (w *boundedReportWriter) unsigned(value uint64) {
	text := strconv.FormatUint(value, 10)
	w.writeLiteral(text)
}

func (s semanticSubject) text() string {
	switch s {
	case subjectArgumentForm:
		return "argument form"
	case subjectDelegation:
		return "delegation"
	case subjectDeclaration:
		return "declaration"
	case subjectValue:
		return "value"
	case subjectFlagSpelling:
		return "flag spelling"
	case subjectCommandDefault:
		return "command default"
	case subjectCondition:
		return "condition"
	case subjectRule:
		return "rule"
	case subjectAdvisory:
		return "advisory"
	case subjectNoticeSuppression:
		return "notice suppression"
	case subjectSignalPolicy:
		return "signal policy"
	case subjectConditionChild:
		return "condition child"
	case subjectValueOperand:
		return "value operand"
	case subjectValueOperandLiteral:
		return "value operand literal"
	case subjectFixedValue:
		return "fixed value"
	case subjectKeyedEntry:
		return "keyed entry"
	case subjectRuleOperand:
		return "rule operand"
	case subjectRuleOperandLiteral:
		return "rule operand literal"
	case subjectSignalAction:
		return "signal action"
	case subjectActionEntry:
		return "action entry"
	case subjectCommandEntry:
		return "command entry"
	case subjectShortcutDefault:
		return "shortcut default"
	case subjectShortcutDefaultValue:
		return "shortcut default value"
	case subjectValueDomainUse:
		return "value-domain use"
	case subjectTokenLanguage:
		return "token language"
	case subjectCompletionParent:
		return "completion parent"
	case subjectCommand:
		return "command"
	case subjectDiagnostic:
		return "diagnostic"
	case subjectSignalActionFailure:
		return "signal-action failure"
	case subjectRepairSource:
		return "repair source"
	case subjectDiagnosticReport:
		return "diagnostic report"
	case subjectDiagnosticSpanSource:
		return "diagnostic span source"
	case subjectDiagnosticSpan:
		return "diagnostic span"
	case subjectInputSource:
		return "input source"
	case subjectInputOrigin:
		return "input origin"
	case subjectHelpCommandGroup:
		return "help command group"
	case subjectLocator:
		return "locator"
	case subjectStaticLiteral:
		return "static literal"
	case subjectHelpFlagGroup:
		return "help flag group"
	case subjectArgumentTerm:
		return "argument term"
	case subjectValueDomainEntry:
		return "value-domain entry"
	case subjectInspection:
		return "inspection"
	case subjectSignalEndpoint:
		return "signal-endpoint"
	case subjectRawInput:
		return "raw input"
	case subjectNotice:
		return noticeLabel
	case subjectCommandProvider:
		return "command provider"
	case subjectStructuredFailureDetail:
		return "structured failure detail"
	case subjectGrammarProfileSet:
		return "grammar profile set"
	case subjectGrammarProfile:
		return "grammar profile"
	case subjectFlag:
		return "flag"
	case subjectEnvironmentInput:
		return "environment input"
	case subjectValueDomain:
		return "value domain"
	case subjectParentCommand:
		return "parent command"
	case subjectChildCommand:
		return "child command"
	case subjectFact:
		return "fact"
	case subjectRelatedSignalEndpoint:
		return "related signal endpoint"
	case subjectOrigin:
		return "origin"
	default:
		return ""
	}
}

func (r semanticRequirement) text() string {
	switch r {
	case requirementSensitive:
		return "sensitive"
	case requirementAbsent:
		return "absent"
	case requirementRequestedReplacement:
		return "requested replacement"
	case requirementNoCanonicalRepresentation:
		return "no canonical representation"
	case requirementExactCanonicalTokens:
		return "exact canonical tokens"
	case requirementExactOrigins:
		return "exact origins"
	default:
		return ""
	}
}

func (o semanticObservation) text() string {
	subject := o.subject.text()
	switch o.condition {
	case observationAbsent:
		return subject + " is absent"
	case observationInvalidLocator:
		if o.subject == subjectLocator {
			return "invalid locator"
		}
		return "invalid " + o.subject.locatorText() + " locator"
	case observationInvalidOrForeignLocator:
		return "invalid or foreign " + o.subject.locatorText() + " locator"
	case observationLocatorDoesNotIdentify:
		return "locator does not identify a " + subject
	case observationTruncated:
		return subject + " is truncated"
	case observationNotDeclaration:
		return subject + " is not a declaration"
	case observationMustBeFlagOrArgumentTerm:
		return subject + " must be flag or argument term"
	case observationNoRuleFailure:
		return subject + " has no Rule failure"
	case observationAbsentOrAmbiguous:
		return subject + " is absent or ambiguous"
	case observationDifferent:
		return "different " + subject
	case observationNoSignalEndpointRelation:
		return subject + " has no signal-endpoint relation"
	case observationInvalidLocatorInExpectedCollection:
		return "invalid " + subject + " locator in expected collection"
	default:
		return ""
	}
}

func (s semanticSubject) locatorText() string {
	switch s {
	case subjectArgumentForm:
		return "argument-form"
	case subjectCommandEntry:
		return "command-entry"
	case subjectEnvironmentInput:
		return environmentLabel
	case subjectFlagSpelling:
		return "flag-spelling"
	default:
		return s.text()
	}
}

func formatFailure(index int, outcome evaluationResult) string {
	if outcome.status != evaluationDisproved && outcome.status != evaluationNotProvable {
		panic("clitest: invalid failure outcome")
	}

	subject := renderField(outcome.subject)
	if subject == "" {
		subject = "expectation subject"
	}
	expected := renderField(outcome.expected)
	if expected == "" {
		expected = "specified expectation"
	}
	observed := renderField(outcome.observed)
	if observed == "" {
		observed = "no additional detail"
	}

	writer := newReportWriter(reportMaxOutcomeBytes)
	writer.writeLiteral("\n  ")
	writer.integer(index)
	writer.writeLiteral(". ")
	writer.writeLiteral(subject)
	writer.writeLiteral("\n     expected: ")
	writer.writeLiteral(expected)
	if outcome.status == evaluationNotProvable {
		writer.writeLiteral("\n     not provable: ")
	} else {
		writer.writeLiteral("\n     observed: ")
	}
	writer.writeLiteral(observed)
	return writer.finish()
}

func escapeRune(firstByte byte, r rune, size int) string {
	if r == utf8.RuneError && size == 1 {
		return fmt.Sprintf("\\x%02x", firstByte)
	}
	switch r {
	case '\\':
		return `\\`
	case '"':
		return `\"`
	case '\n':
		return `\n`
	case '\r':
		return `\r`
	case '\t':
		return `\t`
	case '\x1b':
		return `\x1b`
	}
	if r < 0x20 || r == 0x7f {
		return fmt.Sprintf("\\x%02x", r)
	}
	if !unicode.IsPrint(r) {
		const maxBMP = '\uffff'
		if r <= maxBMP {
			return fmt.Sprintf("\\u%04x", r)
		}
		return fmt.Sprintf("\\U%08x", r)
	}
	return string(r)
}

func (w *boundedReportWriter) remaining() int {
	if w == nil || w.contentLimit <= w.out.Len() {
		return 0
	}
	return w.contentLimit - w.out.Len()
}

func (w *boundedReportWriter) writeLiteral(text string) {
	if w == nil || text == "" {
		return
	}
	if w.omittedBytes != 0 || len(text) > w.remaining() {
		w.omittedBytes += len(text)
		return
	}
	w.out.WriteString(text)
}

func (w *boundedReportWriter) writeText(text string) {
	if w == nil {
		return
	}
	for offset := 0; offset < len(text); {
		r, size := utf8.DecodeRuneInString(text[offset:])
		encoded := escapeRune(text[offset], r, size)
		w.writeLiteral(encoded)
		offset += size
	}
}

func (w *boundedReportWriter) finish() string {
	if w == nil {
		return ""
	}
	if w.omittedBytes == 0 {
		return w.out.String()
	}

	marker := fmt.Sprintf("... <%d rendered bytes omitted>", w.omittedBytes)
	if w.out.Len()+len(marker) > w.hardLimit {
		available := w.hardLimit - w.out.Len()
		if available <= 0 {
			return w.out.String()
		}
		if len(marker) > available {
			marker = marker[:available]
		}
	}
	w.out.WriteString(marker)
	return w.out.String()
}
