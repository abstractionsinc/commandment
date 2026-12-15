package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	diagnosticPresentationLimit      = 16
	diagnosticPresentationTextLimit  = 240
	diagnosticPresentationListLimit  = 6
	diagnosticPresentationUsageLimit = 2
	ruleBetweenOperandCount          = 2
)

var (
	errNilErrorWriter                = errors.New("cli: nil error writer")
	errMissingDiagnosticPresentation = errors.New("cli: Commandment presentation owner has no diagnostics")
)

// WriteError writes err to writer using Commandment's canonical human Diagnostic
// presentation only when err owns Commandment presentation. Otherwise it preserves
// the error's ordinary %v / Error() presentation. It returns rendering or publication
// failure and never owns process exit.
func WriteError(writer io.Writer, err error) error {
	if err == nil {
		return nil
	}
	if writer == nil {
		return errNilErrorWriter
	}
	if errorAlreadyPresented(err) {
		return nil
	}

	commandment, owner := errorPresentationOwner(err)
	if commandment {
		return writeDiagnosticPresentation(writer, err)
	}
	_, writeErr := fmt.Fprintf(writer, "%v\n", owner)
	if writeErr != nil {
		return writeErr //nolint:wrapcheck // WriteError preserves the exact destination failure identity.
	}
	return nil
}

func errorAlreadyPresented(err error) bool {
	switch value := err.(type) { //nolint:errorlint // Presentation ownership follows only the exact highest-precedence private branch.
	case *presentedFailureError:
		return true
	case *orderedError:
		if len(value.errors) == 0 || value.errors[0] == nil {
			return false
		}
		return errorAlreadyPresented(value.errors[0])
	default:
		return false
	}
}

func errorPresentationOwner(err error) (bool, error) {
	switch value := err.(type) { //nolint:errorlint // Presentation ownership depends on the exact top-level private owner.
	case *diagnosticFailureError:
		return true, err
	case *orderedError:
		if len(value.errors) == 0 || value.errors[0] == nil {
			return false, err
		}
		if ownsDiagnosticPresentation(value.errors[0]) {
			return true, err
		}
		return false, value.errors[0]
	default:
		return false, err
	}
}

func writeDiagnosticPresentation(writer io.Writer, err error) error {
	report, extractErr := extract(err)
	if extractErr != nil {
		return extractErr
	}
	if len(report.Diagnostics) == 0 {
		return errMissingDiagnosticPresentation
	}
	format := textFormatForWriter(writer)
	text, renderErr := renderDiagnosticReport(report, format)
	if renderErr != nil {
		return renderErr
	}
	text = strings.TrimRight(text, "\n") + "\n"
	written, writeErr := io.WriteString(writer, text)
	if writeErr != nil {
		return writeErr //nolint:wrapcheck // WriteError preserves the exact destination failure identity.
	}
	if written != len(text) {
		return io.ErrShortWrite
	}
	return nil
}

func renderDiagnosticReport(report report, format TextFormat) (string, error) {
	document := document{}
	limit := min(len(report.Diagnostics), diagnosticPresentationLimit)
	diagnostics := report.Diagnostics[:limit]
	for index := 0; index < len(diagnostics); {
		diagnostic := diagnostics[index]
		if DiagnosticCode(diagnostic.Code) == DiagnosticActionConflict {
			end := index + 1
			for end < len(diagnostics) && DiagnosticCode(diagnostics[end].Code) == DiagnosticActionConflict {
				end++
			}
			conflictBlock := actionConflictPresentationBlock(report, diagnostics[index:end])
			document.Blocks = append(document.Blocks, conflictBlock)
			index = end
			continue
		}
		presentationBlock := diagnosticPresentationBlock(report, diagnostic)
		document.Blocks = append(document.Blocks, presentationBlock)
		index++
	}
	if omitted := len(report.Diagnostics) - limit; omitted > 0 {
		template := report.ResolveFrameworkText("%d additional diagnostics were omitted from this human view.")
		omittedText := fmt.Sprintf(template, omitted)
		omittedBlock := hintBlock{
			Spans: []presentationSpan{{
				Text: omittedText,
			}},
		}
		document.Blocks = append(document.Blocks, omittedBlock)
	}
	if report.Truncated {
		truncatedText := report.ResolveFrameworkText("Analysis was truncated; additional diagnostic information may be unavailable.")
		truncatedBlock := hintBlock{
			Spans: []presentationSpan{{
				Text: truncatedText,
				Role: spanWarning,
			}},
		}
		document.Blocks = append(document.Blocks, truncatedBlock)
	}
	background := context.Background()
	return render(background, document, format)
}

func actionConflictPresentationBlock(report report, diagnostics []diagnostic) blockPayload {
	type participant struct {
		subject string
		count   int
	}

	participants := make([]participant, 0, len(diagnostics))
	participantIndex := make(map[ActionEntryID]int, len(diagnostics))
	for _, diagnostic := range diagnostics {
		if diagnostic.Declaration.kind != DeclarationKindActionEntry {
			continue
		}
		id := ActionEntryID(diagnostic.Declaration.id)
		if !id.present() {
			continue
		}
		index, ok := participantIndex[id]
		if !ok {
			index = len(participants)
			participantIndex[id] = index
			participants = append(participants, participant{})
		}
		participants[index].count++
		if participants[index].subject != "" {
			continue
		}
		subject := diagnosticSubject(diagnostic)
		if subject == "" {
			subject = diagnosticInputText(report, diagnostic)
		}
		participants[index].subject = subject
	}

	problem := report.ResolveFrameworkText("conflicting actions")
	switch {
	case len(participants) > 1:
		subjects := make([]string, 0, min(len(participants), diagnosticPresentationListLimit))
		seen := make(map[string]struct{}, len(participants))
		for _, participant := range participants {
			if participant.subject == "" {
				continue
			}
			if _, duplicate := seen[participant.subject]; duplicate {
				continue
			}
			seen[participant.subject] = struct{}{}
			subjects = append(subjects, participant.subject)
			if len(subjects) == diagnosticPresentationListLimit {
				break
			}
		}
		if len(subjects) > 1 {
			template := report.ResolveFrameworkText("conflicting actions: %s")
			subjectList := strings.Join(subjects, " and ")
			problem = fmt.Sprintf(template, subjectList)
		}
	case len(participants) == 1 && participants[0].count > 1 && participants[0].subject != "":
		template := report.ResolveFrameworkText("action %s was specified more than once")
		problem = fmt.Sprintf(template, participants[0].subject)
	}

	applicationName := report.ApplicationName()
	prefix := boundedDiagnosticText(applicationName)
	if prefix == "" {
		prefix = "commandment"
	}
	result := diagnosticGroupBlock{
		Title: prefix + ": " + problem,
	}
	return result
}

func diagnosticPresentationBlock(report report, diagnostic diagnostic) blockPayload {
	problem := diagnosticProblem(report, diagnostic)
	applicationName := report.ApplicationName()
	prefix := boundedDiagnosticText(applicationName)
	if prefix == "" {
		prefix = "commandment"
	}
	title := prefix + ": " + problem
	if diagnosticShowsCode(diagnostic) && diagnostic.Code != "" {
		title += " [" + boundedDiagnosticText(diagnostic.Code) + "]"
	}
	items := diagnosticPresentationItems(report, diagnostic)
	value := diagnosticGroupBlock{
		Title: title,
		Items: items,
	}
	return value
}

func diagnosticProblem(report report, diagnostic diagnostic) string {
	if diagnostic.Sensitive {
		return sensitiveDiagnosticProblem(report, diagnostic)
	}
	if diagnostic.Code == string(DiagnosticRuleViolation) && diagnostic.Rule != nil {
		return ruleDiagnosticProblem(report, diagnostic)
	}
	if problem, ok := grammarDiagnosticProblem(report, diagnostic); ok {
		return problem
	}
	if diagnostic.Code == string(DiagnosticInvalidValue) {
		return invalidValueProblem(report, diagnostic)
	}
	if diagnostic.Message != "" {
		message := diagnostic.Message
		if diagnostic.FrameworkMessage {
			message = report.ResolveFrameworkText(message)
		}
		return boundedDiagnosticText(message)
	}
	return diagnosticCodeProblem(report, diagnostic.Code)
}

func sensitiveDiagnosticProblem(report report, diagnostic diagnostic) string {
	subject := diagnosticSubject(diagnostic)
	switch DiagnosticCode(diagnostic.Code) {
	case DiagnosticInvalidValue:
		if subject != "" {
			template := report.ResolveFrameworkText("invalid value for %s")
			return fmt.Sprintf(template, subject)
		}
		return report.ResolveFrameworkText("invalid value")
	case DiagnosticRuleViolation:
		if subject != "" {
			template := report.ResolveFrameworkText("%s is invalid")
			return fmt.Sprintf(template, subject)
		}
		return report.ResolveFrameworkText("input is invalid")
	default:
		return diagnosticCodeProblem(report, diagnostic.Code)
	}
}

func grammarDiagnosticProblem(report report, diagnostic diagnostic) (string, bool) {
	input := diagnosticInputText(report, diagnostic)
	subject := diagnosticSubject(diagnostic)
	switch DiagnosticCode(diagnostic.Code) {
	case DiagnosticUnknownCommand:
		if input != "" {
			template := report.ResolveFrameworkText("unknown command %s")
			quotedInput := strconv.Quote(input)
			return fmt.Sprintf(template, quotedInput), true
		}
		return report.ResolveFrameworkText("unknown command"), true
	case DiagnosticAmbiguousCommand:
		if input != "" {
			template := report.ResolveFrameworkText("ambiguous command %s")
			quotedInput := strconv.Quote(input)
			return fmt.Sprintf(template, quotedInput), true
		}
		return report.ResolveFrameworkText("ambiguous command"), true
	case DiagnosticUnknownFlag:
		if input != "" {
			template := report.ResolveFrameworkText("unknown flag %s")
			return fmt.Sprintf(template, input), true
		}
		return report.ResolveFrameworkText("unknown flag"), true
	case DiagnosticAmbiguousFlag:
		if input != "" {
			template := report.ResolveFrameworkText("ambiguous flag %s")
			return fmt.Sprintf(template, input), true
		}
		return report.ResolveFrameworkText("ambiguous flag"), true
	case DiagnosticMisplacedFlag:
		if input != "" {
			template := report.ResolveFrameworkText("flag %s is not allowed here")
			return fmt.Sprintf(template, input), true
		}
		return report.ResolveFrameworkText("flag is not allowed here"), true
	case DiagnosticRepeatedFlag:
		name := subject
		if name == "" {
			name = input
		}
		if name != "" {
			template := report.ResolveFrameworkText("flag %s has an invalid number of occurrences")
			return fmt.Sprintf(template, name), true
		}
		return report.ResolveFrameworkText("flag has an invalid number of occurrences"), true
	case DiagnosticMissingValue:
		switch {
		case strings.HasPrefix(subject, "-"):
			template := report.ResolveFrameworkText("flag %s requires a value")
			return fmt.Sprintf(template, subject), true
		case strings.HasPrefix(subject, "<"):
			template := report.ResolveFrameworkText("missing required argument %s")
			return fmt.Sprintf(template, subject), true
		case subject != "":
			template := report.ResolveFrameworkText("%s is required")
			return fmt.Sprintf(template, subject), true
		default:
			return report.ResolveFrameworkText("missing required value"), true
		}
	case DiagnosticUnexpectedArgument:
		if input != "" {
			template := report.ResolveFrameworkText("unexpected argument %s")
			quotedInput := strconv.Quote(input)
			return fmt.Sprintf(template, quotedInput), true
		}
		return report.ResolveFrameworkText("unexpected argument"), true
	case DiagnosticAmbiguousArgumentForm:
		return report.ResolveFrameworkText("arguments match more than one valid form"), true
	case DiagnosticInvalidArgumentSyntax:
		return report.ResolveFrameworkText("invalid argument syntax"), true
	case DiagnosticActionConflict:
		return report.ResolveFrameworkText("conflicting actions"), true
	case DiagnosticNotIntroducedCommand:
		return lifecycleDiagnosticProblem(report, "command", input, subject, "is not available in this release"), true
	case DiagnosticRemovedCommand:
		return lifecycleDiagnosticProblem(report, "command", input, subject, "was removed"), true
	case DiagnosticUnavailableCommand:
		return lifecycleDiagnosticProblem(report, "command", input, subject, "is unavailable"), true
	case DiagnosticNotIntroducedFlag:
		return lifecycleDiagnosticProblem(report, "flag", input, subject, "is not available in this release"), true
	case DiagnosticRemovedFlag:
		return lifecycleDiagnosticProblem(report, "flag", input, subject, "was removed"), true
	case DiagnosticUnavailableFlag:
		return lifecycleDiagnosticProblem(report, "flag", input, subject, "is unavailable"), true
	case DiagnosticNotIntroducedArgument:
		return lifecycleDiagnosticProblem(report, "argument", input, subject, "is not available in this release"), true
	case DiagnosticRemovedArgument:
		return lifecycleDiagnosticProblem(report, "argument", input, subject, "was removed"), true
	case DiagnosticUnavailableArgument:
		return lifecycleDiagnosticProblem(report, "argument", input, subject, "is unavailable"), true
	case DiagnosticSubcommandRequired:
		return report.ResolveFrameworkText("subcommand required"), true
	case DiagnosticNotRunnableCommand:
		return report.ResolveFrameworkText("selected command is not runnable"), true
	default:
		return "", false
	}
}

func lifecycleDiagnosticProblem(report report, kind, input, subject, state string) string {
	name := subject
	if name == "" {
		name = input
	}
	if name == "" {
		return report.ResolveFrameworkText(kind + " " + state)
	}
	if kind == "command" || kind == "argument" {
		name = strconv.Quote(name)
	}
	template := report.ResolveFrameworkText("%s %s %s")
	return fmt.Sprintf(template, kind, name, state)
}

func invalidValueProblem(report report, diagnostic diagnostic) string {
	if diagnostic.Rejection != nil && diagnostic.Message != "" {
		return boundedDiagnosticText(diagnostic.Message)
	}
	input := diagnosticInputText(report, diagnostic)
	subject := diagnosticSubject(diagnostic)
	var problem string
	switch {
	case input != "" && subject != "":
		template := report.ResolveFrameworkText("invalid value %s for %s")
		quotedInput := strconv.Quote(input)
		problem = fmt.Sprintf(template, quotedInput, subject)
	case input != "":
		template := report.ResolveFrameworkText("invalid value %s")
		quotedInput := strconv.Quote(input)
		problem = fmt.Sprintf(template, quotedInput)
	case subject != "":
		template := report.ResolveFrameworkText("invalid value for %s")
		problem = fmt.Sprintf(template, subject)
	default:
		problem = report.ResolveFrameworkText("invalid value")
	}
	if len(diagnostic.Expected) == 1 {
		template := report.ResolveFrameworkText("expected %s")
		expected := fmt.Sprintf(template, diagnostic.Expected[0])
		problem += ": " + expected
	}
	return problem
}

func ruleDiagnosticProblem(report report, diagnostic diagnostic) string {
	subject := diagnosticSubject(diagnostic)
	if subject == "" {
		subject = report.ResolveFrameworkText("value")
	}
	rule := diagnostic.Rule
	operands := rulePresentationOperands(diagnostic.Sensitive, *rule)
	switch rule.Kind {
	case diagnosticRuleRequire:
		template := report.ResolveFrameworkText("%s is required")
		return fmt.Sprintf(template, subject)
	case diagnosticRuleForbid:
		template := report.ResolveFrameworkText("%s is not allowed")
		return fmt.Sprintf(template, subject)
	case diagnosticRuleNotEmpty:
		template := report.ResolveFrameworkText("%s must not be empty")
		return fmt.Sprintf(template, subject)
	case diagnosticRuleBetween:
		if len(operands) >= ruleBetweenOperandCount {
			template := report.ResolveFrameworkText("%s must be between %s and %s")
			return fmt.Sprintf(template, subject, operands[0], operands[1])
		}
	case diagnosticRuleAtLeast:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must be at least %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleAtMost:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must be at most %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleGreaterThan:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must be greater than %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleLessThan:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must be less than %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleEqual:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must equal %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleNotEqual:
		if len(operands) != 0 {
			template := report.ResolveFrameworkText("%s must not equal %s")
			return fmt.Sprintf(template, subject, operands[0])
		}
	case diagnosticRuleMatch:
		if rule.Pattern != "" {
			template := report.ResolveFrameworkText("%s has an invalid format")
			return fmt.Sprintf(template, subject)
		}
	case diagnosticRuleCustom,
		diagnosticRuleIn,
		diagnosticRuleNotIn,
		diagnosticRuleItemCount,
		diagnosticRuleContains,
		diagnosticRuleEachIn,
		diagnosticRuleUnique,
		diagnosticRuleEntryCount,
		diagnosticRuleHasKeys,
		diagnosticRuleKeysIn,
		diagnosticRuleSubsetOf,
		diagnosticRuleDisjoint,
		diagnosticRuleKeysSubsetOf,
		diagnosticRuleKeysDisjoint,
		diagnosticRuleExactlyOne,
		diagnosticRuleAllOrNone,
		diagnosticRuleAtMostOne,
		diagnosticRuleAtLeastOne:
	}
	template := report.ResolveFrameworkText("%s does not satisfy the required rule")
	return fmt.Sprintf(template, subject)
}

func rulePresentationOperands(diagnosticSensitive bool, rule analysisDiagnosticRuleFailure) []string {
	if diagnosticSensitive {
		return nil
	}
	operands := rule.Operands[:min(len(rule.Operands), diagnosticPresentationListLimit)]
	for _, operand := range operands {
		if operand.Sensitive {
			return nil
		}
		if operand.Literal == nil {
			return nil
		}
		if operand.Literal.Sensitive || operand.Literal.Redacted {
			return nil
		}
	}
	result := make([]string, 0, len(operands))
	for _, operand := range operands {
		text := boundedDiagnosticText(operand.Literal.Text)
		if text == "" {
			continue
		}
		result = append(result, text)
	}
	return result
}

func diagnosticPresentationItems(report report, diagnostic diagnostic) []string {
	if diagnostic.Sensitive {
		return nil
	}
	items := make([]string, 0, diagnosticPresentationListLimit)
	input := diagnosticInputText(report, diagnostic)
	if diagnostic.Rejection != nil && diagnostic.Message != "" && input != "" {
		inputLabel := report.ResolveFrameworkText("input")
		items = append(items, inputLabel+": "+input)
	}
	expected := diagnosticExpectedPresentation(diagnostic)
	expectedMultiple := len(expected) > 1
	expectedSingular := len(expected) == 1 && diagnostic.Rejection != nil
	if expectedMultiple || expectedSingular {
		expectedLabel := report.ResolveFrameworkText("expected")
		expectedText := strings.Join(expected, ", ")
		items = append(items, expectedLabel+": "+expectedText)
	}
	if len(diagnostic.Suggestions) == 1 {
		suggestionLabel := report.ResolveFrameworkText("suggestion")
		suggestionValue := boundedDiagnosticText(diagnostic.Suggestions[0])
		items = append(items, suggestionLabel+": "+suggestionValue)
	} else if len(diagnostic.Suggestions) > 1 {
		limit := min(len(diagnostic.Suggestions), diagnosticPresentationListLimit)
		values := make([]string, 0, limit)
		for _, suggestion := range diagnostic.Suggestions[:limit] {
			suggestionText := boundedDiagnosticText(suggestion)
			values = append(values, suggestionText)
		}
		suggestionsLabel := report.ResolveFrameworkText("suggestions")
		suggestionList := strings.Join(values, ", ")
		items = append(items, suggestionsLabel+": "+suggestionList)
	}
	if diagnostic.Reason != "" {
		reason := diagnostic.Reason
		if diagnostic.FrameworkReason {
			reason = report.ResolveFrameworkText(reason)
		}
		reasonLabel := report.ResolveFrameworkText("reason")
		reasonText := boundedDiagnosticText(reason)
		items = append(items, reasonLabel+": "+reasonText)
	}
	if diagnostic.Hint != "" {
		hint := diagnostic.Hint
		if diagnostic.FrameworkHint {
			hint = report.ResolveFrameworkText(hint)
		}
		hintLabel := report.ResolveFrameworkText("hint")
		hintText := boundedDiagnosticText(hint)
		items = append(items, hintLabel+": "+hintText)
	}
	for _, usage := range diagnostic.Usage[:min(len(diagnostic.Usage), diagnosticPresentationUsageLimit)] {
		usageLabel := report.ResolveFrameworkText("usage")
		usageText := boundedDiagnosticText(usage)
		items = append(items, usageLabel+": "+usageText)
	}
	if diagnosticShowsCode(diagnostic) && len(diagnostic.CommandPath) != 0 {
		commandPathText := strings.Join(diagnostic.CommandPath, " ")
		commandLabel := report.ResolveFrameworkText("command")
		commandText := boundedDiagnosticText(commandPathText)
		items = append(items, commandLabel+": "+commandText)
	}
	if location := diagnosticSourceLocation(report, diagnostic); location != "" {
		sourceLabel := report.ResolveFrameworkText("source")
		items = append(items, sourceLabel+": "+location)
	}
	if failure := diagnostic.NoticeDelivery; failure != nil {
		noticeLabel := report.ResolveFrameworkText("notice")
		noticeCode := boundedDiagnosticText(failure.Code)
		items = append(items, noticeLabel+": "+noticeCode)
	}
	if overflow := diagnostic.SignalOverflow; overflow != nil {
		boundaryLabel := report.ResolveFrameworkText("signal boundary")
		boundaryText := report.ResolveFrameworkText(string(overflow.Boundary))
		items = append(items, boundaryLabel+": "+boundaryText)
	}
	return items
}

func diagnosticExpectedPresentation(diagnostic diagnostic) []string {
	if diagnostic.Sensitive {
		return nil
	}
	if diagnostic.Rejection != nil && len(diagnostic.Rejection.Expected) != 0 {
		return boundedDiagnosticList(diagnostic.Rejection.Expected)
	}
	return boundedDiagnosticList(diagnostic.Expected)
}

func boundedDiagnosticList(values []string) []string {
	limit := min(len(values), diagnosticPresentationListLimit)
	result := make([]string, 0, limit)
	for _, value := range values[:limit] {
		value = boundedDiagnosticText(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func diagnosticSourceLocation(report report, diagnostic diagnostic) string {
	if diagnostic.Sensitive || diagnostic.Source == 0 {
		return ""
	}
	source, ok := report.Sources[diagnostic.Source]
	if !ok {
		return ""
	}
	if source.Sensitive {
		return ""
	}
	return boundedDiagnosticText(source.Location)
}

func diagnosticShowsCode(diagnostic diagnostic) bool {
	switch DiagnosticCode(diagnostic.Code) {
	case DiagnosticUnknownCommand,
		DiagnosticAmbiguousCommand,
		DiagnosticUnknownFlag,
		DiagnosticAmbiguousFlag,
		DiagnosticMisplacedFlag,
		DiagnosticRepeatedFlag,
		DiagnosticMissingValue,
		DiagnosticInvalidValue,
		DiagnosticUnexpectedArgument,
		DiagnosticAmbiguousArgumentForm,
		DiagnosticInvalidArgumentSyntax,
		DiagnosticActionConflict,
		DiagnosticNotIntroducedValue,
		DiagnosticRemovedValue,
		DiagnosticNotIntroducedCommand,
		DiagnosticNotIntroducedFlag,
		DiagnosticNotIntroducedArgument,
		DiagnosticRemovedCommand,
		DiagnosticRemovedFlag,
		DiagnosticRemovedArgument,
		DiagnosticUnavailableCommand,
		DiagnosticUnavailableFlag,
		DiagnosticUnavailableArgument,
		DiagnosticRuleViolation,
		DiagnosticSubcommandRequired,
		DiagnosticNotRunnableCommand:
		return false
	default:
		return diagnostic.Code != ""
	}
}

func diagnosticCodeProblem(report report, code string) string {
	label := boundedDiagnosticText(code)
	text := strings.ReplaceAll(label, "-", " ")
	switch {
	case strings.HasSuffix(text, " failure"):
		text = strings.TrimSuffix(text, " failure") + " failed"
	case strings.HasSuffix(text, " cancellation"):
		text = strings.TrimSuffix(text, " cancellation") + " was cancelled"
	}
	if text == "" {
		text = "frontend failure"
	}
	return report.ResolveFrameworkText(text)
}

func diagnosticInputText(report report, diagnostic diagnostic) string {
	if diagnostic.Sensitive || diagnostic.InputRedacted {
		return ""
	}
	if diagnostic.Input != "" {
		return boundedDiagnosticText(diagnostic.Input)
	}
	if input, ok := diagnosticInputExcerpt(report, diagnostic); ok {
		return input
	}
	return ""
}

func diagnosticSubject(diagnostic diagnostic) string {
	return boundedDiagnosticText(diagnostic.Subject)
}

func diagnosticInputExcerpt(report report, diagnostic diagnostic) (string, bool) {
	if diagnostic.Sensitive {
		return "", false
	}
	if diagnostic.Span != nil {
		if text, ok := safeSpanText(report, *diagnostic.Span); ok {
			return text, true
		}
	}
	for _, id := range diagnostic.Origins {
		origin, ok := report.Origins[id]
		if !ok {
			continue
		}
		if origin.Sensitive {
			continue
		}
		if text, ok := safeSpanText(report, origin.Span); ok {
			return text, true
		}
	}
	return "", false
}

func safeSpanText(report report, span span) (string, bool) {
	source, ok := report.Sources[span.Source]
	if !ok {
		return "", false
	}
	if source.Sensitive {
		return "", false
	}
	if span.Start.Offset < 0 || span.End.Offset < span.Start.Offset {
		return "", false
	}
	if span.Entry == -1 {
		if source.FlatText == nil || span.End.Offset > len(*source.FlatText) {
			return "", false
		}
		return boundedDiagnosticText((*source.FlatText)[span.Start.Offset:span.End.Offset]), true
	}
	if span.Entry < 0 || span.Entry >= len(source.Entries) {
		return "", false
	}
	if source.FlatText != nil {
		return "", false
	}
	if span.End.Offset > len(source.Entries[span.Entry]) {
		return "", false
	}
	return boundedDiagnosticText(source.Entries[span.Entry][span.Start.Offset:span.End.Offset]), true
}

func boundedDiagnosticText(text string) string {
	var count int
	for index := range text {
		if count == diagnosticPresentationTextLimit {
			return text[:index] + "…"
		}
		count++
	}
	return text
}
