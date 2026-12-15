package cli

import (
	"slices"
	"strings"
)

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

func (op *invocation) finalizePresentation() {
	if op == nil || !op.analysis.model.Valid() {
		return
	}
	requested := op.input.locale
	model := op.analysis.model
	presentation := op.FrameworkPresentation()
	_, finalized := presentation.Locale()
	if finalized {
		return
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(requested), "", application.localization.source)
	if err != nil {
		return
	}
	op.FinalizeFrameworkPresentationLocale(locale)
}

func grammarResultFailure(operation *invocation, grammar grammarResult) error {
	diagnostics, projectionTruncated := grammarDiagnostics(operation, grammar)
	return grammarDiagnosticFailure(operation, grammar, diagnostics, grammar.Truncated || projectionTruncated)
}

func grammarDiagnostics(operation *invocation, grammar grammarResult) ([]Diagnostic, bool) {
	if operation == nil || operation.analysis == nil {
		panic("cli: grammar Diagnostic projection requires an invocation analysis")
	}
	limit := operation.DiagnosticLimit()
	result := make([]Diagnostic, 0, min(len(grammar.Issues), limit))
	model := operation.analysis.model
	var truncated bool
	for _, issue := range grammar.Issues {
		if !grammarIssueOwnsDiagnostic(issue) {
			continue
		}
		code := grammarIssueDiagnosticCode(issue)
		subject := grammarIssueSubject(model, issue)
		commandPath := model.pathNames(issue.Command)
		declaration := grammarIssueDeclaration(issue)
		suggestions := grammarIssueSuggestions(model, issue)
		base := Diagnostic{
			Code:        code,
			Subject:     subject,
			CommandPath: commandPath,
			Command:     issue.Command,
			Declaration: declaration,
			Suggestions: suggestions,
		}
		if issue.Kind == grammarIssueBlockedDefault && len(issue.Defaults) == 1 {
			base.Default = issue.Defaults[0]
		}
		if issue.Kind == grammarIssueRejectedArgumentForm {
			base.ProducerKind = ValueProducerKindArgument
			base.Tier = ResolutionTierExplicit
			base.Disposition = ValueCandidateDispositionRejected
		}
		if tokenIndex, present := issue.TokenIndex.value(); present {
			base.Origins, base.Span = grammarIssueInputContext(operation, tokenIndex)
		}
		if issue.Kind == grammarIssueArgumentFormFailure && len(issue.parserFailures) != 0 {
			base.Origins = nil
			base.Span = nil
			for _, observation := range issue.parserFailures {
				for _, origin := range observation.origins {
					if !slices.Contains(base.Origins, origin) {
						base.Origins = append(base.Origins, origin)
					}
				}
				base.Sensitive = base.Sensitive || argumentFailureSensitive(operation.analysis, observation)
			}
			base.InputSource = operation.analysis.commonOriginSource(base.Origins)
		}
		if issue.Kind == grammarIssueRejectedArgumentForm {
			if rejections, ok := normalizedInputRejections(issue.Err); ok {
				contextSensitive := grammarIssueInputSensitive(model, issue)
				remaining := max(limit-len(result), 0)
				retained := min(len(rejections), remaining)
				for _, rejection := range rejections[:retained] {
					diagnostic := base
					applyNormalizedInputRejection(operation, &diagnostic, rejection, contextSensitive)
					result = append(result, diagnostic)
				}
				if retained < len(rejections) {
					truncated = true
					break
				}
				continue
			}
		}
		if len(result) >= limit {
			truncated = true
			break
		}
		result = append(result, base)
	}
	return result, truncated
}

func grammarIssueInputContext(operation *invocation, tokenIndex int) ([]InputOriginID, *InputSpan) {
	origin, ok := operation.ArgumentOrigin(tokenIndex)
	if !ok {
		return nil, nil
	}
	origins := []InputOriginID{origin.id}
	record, ok := operation.originRecord(origin.id)
	if !ok {
		return origins, nil
	}
	span := &InputSpan{
		Source: record.span.Source,
		Entry:  record.span.Entry,
		Start: InputPosition{
			Offset: record.span.Start,
		},
		End: InputPosition{
			Offset: record.span.End,
		},
	}
	return origins, span
}

func grammarIssueSuggestions(model *model, issue grammarIssue) []string {
	if issue.Kind == grammarIssueMissingFlagValue || issue.Kind == grammarIssueActionConflict {
		return nil
	}
	grammar, ok := model.EffectiveGrammar()
	if !ok {
		return nil
	}
	var suggestions []string
	appendSuggestion := func(value string) {
		if value == "" {
			return
		}
		if slices.Contains(suggestions, value) {
			return
		}
		suggestions = append(suggestions, value)
	}
	for _, id := range issue.Entries {
		for _, entry := range grammar.CommandEntries(issue.Command) {
			if entry.id == id {
				appendSuggestion(entry.name)
				break
			}
		}
	}
	for _, id := range issue.Actions {
		for _, action := range grammar.ActionCommands(issue.Command) {
			if action.id == id {
				appendSuggestion(action.name)
				break
			}
		}
		for _, action := range grammar.ActionFlags(issue.Command) {
			if action.id == id {
				appendSuggestion(action.text)
				break
			}
		}
	}
	for _, id := range issue.Flags {
		for _, flag := range grammar.Flags(issue.Command) {
			for _, spelling := range flag.spellings {
				if spelling.id == id {
					appendSuggestion(spelling.text)
					break
				}
			}
		}
	}
	return suggestions
}

func argumentFailureSensitive(state *branch, observation argumentFailureObservation) bool {
	if state.originsSensitive(observation.origins) {
		return true
	}
	sensitive := func(term ArgumentTermID) bool { return argumentTermSensitive(state.model, term) }
	return slices.ContainsFunc(observation.terms, sensitive)
}

func grammarIssueInputSensitive(model *model, issue grammarIssue) bool {
	return argumentTermSensitive(model, issue.ArgumentTerm)
}

func argumentTermSensitive(model *model, id ArgumentTermID) bool {
	if model == nil || !id.present() {
		return false
	}
	term, ok := model.ArgumentTerm(id)
	if !ok {
		return false
	}
	if term.sourceSensitive {
		return true
	}
	destination, ok := term.Destination()
	if !ok {
		return false
	}
	record, ok := model.Destination(destination)
	return ok && record.sensitive
}

func grammarIssueSubject(model *model, issue grammarIssue) string {
	switch issue.Kind { //nolint:exhaustive // Only issue kinds with a consumer-facing declaration subject are projected here.
	case grammarIssueMissingFlagValue:
		if len(issue.Flags) != 1 {
			return ""
		}
		grammar, ok := model.EffectiveGrammar()
		if !ok {
			return ""
		}
		for _, flag := range grammar.Flags(issue.Command) {
			for _, spelling := range flag.spellings {
				if spelling.id == issue.Flags[0] {
					return spelling.text
				}
			}
		}
	case grammarIssueNoArgumentForm, grammarIssueRejectedArgumentForm:
		if !issue.ArgumentTerm.present() {
			return ""
		}
		term, ok := model.ArgumentTerm(issue.ArgumentTerm)
		if !ok || term.name == "" {
			return ""
		}
		return "<" + term.name + ">"
	case grammarIssueActionConflict:
		grammar, ok := model.EffectiveGrammar()
		if !ok {
			return ""
		}
		values := make([]string, 0, len(issue.Actions))
		for _, id := range issue.Actions {
			for _, action := range grammar.ActionCommands(issue.Command) {
				if action.id == id {
					values = append(values, action.name)
					break
				}
			}
			for _, action := range grammar.ActionFlags(issue.Command) {
				if action.id == id {
					values = append(values, action.text)
					break
				}
			}
		}
		return strings.Join(values, " and ")
	}
	return ""
}

func grammarIssueDeclaration(issue grammarIssue) DeclarationIdentity {
	declaration := privateGrammarIssueDeclaration(issue)
	return diagnosticDeclarationIdentity(declaration)
}

func privateGrammarIssueDeclaration(issue grammarIssue) diagnosticDeclaration {
	switch issue.Kind {
	case grammarIssueBlockedExplicitEntry, grammarIssueUnavailableCommand, grammarIssueNotIntroducedCommand, grammarIssueRemovedCommand:
		if len(issue.Entries) == 1 && len(issue.Actions) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindCommandEntry,
				id:   uint32(issue.Entries[0]),
			}
			return declaration
		}
		if len(issue.Actions) == 1 && len(issue.Entries) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueActionConflict:
		if len(issue.Actions) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueUnavailableFlag, grammarIssueNotIntroducedFlag, grammarIssueRemovedFlag,
		grammarIssueMissingFlagValue, grammarIssuePrematureFlagTerminator, grammarIssueTooManyFlagOccurrences, grammarIssueMisplacedFlag:
		if len(issue.Flags) == 1 && len(issue.Actions) == 0 && issue.Flags[0].present() {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindFlagSpelling,
				id:   uint32(issue.Flags[0]),
			}
			return declaration
		}
		if len(issue.Actions) == 1 && len(issue.Flags) == 0 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindActionEntry,
				id:   uint32(issue.Actions[0]),
			}
			return declaration
		}
	case grammarIssueMissingFlagOccurrence:
		if len(issue.FlagDeclarations) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindFlag,
				id:   uint32(issue.FlagDeclarations[0]),
			}
			return declaration
		}
	case grammarIssueNoArgumentForm, grammarIssueRejectedArgumentForm, grammarIssueArgumentFormFailure,
		grammarIssueUnavailableArgument, grammarIssueNotIntroducedArgument, grammarIssueRemovedArgument:
		if issue.ArgumentTerm.present() {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindArgumentTerm,
				id:   uint32(issue.ArgumentTerm),
			}
			return declaration
		}
		if len(issue.Forms) == 1 {
			declaration := diagnosticDeclaration{
				kind: DeclarationKindArgumentForm,
				id:   uint32(issue.Forms[0]),
			}
			return declaration
		}
	default:
		return diagnosticDeclaration{}
	}
	return diagnosticDeclaration{}
}

func grammarIssueDiagnosticCode(issue grammarIssue) DiagnosticCode {
	if issue.Kind == grammarIssueNoArgumentForm && issue.ArgumentTerm.present() {
		return DiagnosticMissingValue
	}
	return grammarDiagnosticCode(issue.Kind)
}

func grammarDiagnosticCode(kind grammarIssueKind) DiagnosticCode {
	switch kind {
	case grammarIssueAmbiguousName:
		return DiagnosticAmbiguousCommand
	case grammarIssueBlockedExplicitEntry, grammarIssueUnavailableCommand:
		return DiagnosticUnavailableCommand
	case grammarIssueUnavailableFlag:
		return DiagnosticUnavailableFlag
	case grammarIssueUnavailableArgument:
		return DiagnosticUnavailableArgument
	case grammarIssueNotIntroducedCommand:
		return DiagnosticNotIntroducedCommand
	case grammarIssueNotIntroducedFlag:
		return DiagnosticNotIntroducedFlag
	case grammarIssueNotIntroducedArgument:
		return DiagnosticNotIntroducedArgument
	case grammarIssueRemovedCommand:
		return DiagnosticRemovedCommand
	case grammarIssueRemovedFlag:
		return DiagnosticRemovedFlag
	case grammarIssueRemovedArgument:
		return DiagnosticRemovedArgument
	case grammarIssueConditionEvaluation:
		return DiagnosticInvalidValue
	case grammarIssueAmbiguousDefault:
		return DiagnosticAmbiguousCommandDefault
	case grammarIssueBlockedDefault:
		return DiagnosticBlockedCommandDefault
	case grammarIssueAmbiguousFlag:
		return DiagnosticAmbiguousFlag
	case grammarIssueMisplacedFlag:
		return DiagnosticMisplacedFlag
	case grammarIssueUnknownFlag:
		return DiagnosticUnknownFlag
	case grammarIssueUnknownCommand:
		return DiagnosticUnknownCommand
	case grammarIssueActionConflict:
		return DiagnosticActionConflict
	case grammarIssueMissingFlagValue, grammarIssuePrematureFlagTerminator:
		return DiagnosticMissingValue
	case grammarIssueTooManyFlagOccurrences, grammarIssueMissingFlagOccurrence:
		return DiagnosticRepeatedFlag
	case grammarIssueAmbiguousOwnership,
		grammarIssueAmbiguousArgumentForm,
		grammarIssueAmbiguousFormAllocation:
		return DiagnosticAmbiguousArgumentForm
	case grammarIssueRejectedArgumentForm:
		return DiagnosticInvalidValue
	case grammarIssueArgumentFormFailure:
		return DiagnosticInputParserFailure
	case grammarIssueNoArgumentForm, grammarIssueUnexpectedInput:
		return DiagnosticUnexpectedArgument
	default:
		return DiagnosticInvalidArgumentSyntax
	}
}

func grammarDiagnosticFailure(operation *invocation, grammar grammarResult, diagnostics []Diagnostic, truncated bool) error {
	payload := operation.analysis.diagnosticPayload(operation, truncated)
	payload.Diagnostics = make([]diagnostic, 0, len(diagnostics))
	var projectedIndex int
	for _, issue := range grammar.Issues {
		if !grammarIssueOwnsDiagnostic(issue) {
			continue
		}
		count := 1
		var rejections []normalizedInputRejection
		if issue.Kind == grammarIssueRejectedArgumentForm {
			if values, ok := normalizedInputRejections(issue.Err); ok {
				rejections = values
				count = len(values)
			}
		}
		for rejectionIndex := range count {
			if projectedIndex >= len(diagnostics) {
				break
			}
			item := diagnostics[projectedIndex]
			commandPath := slices.Clone(item.CommandPath)
			declaration := privateDiagnosticDeclaration(item.Declaration)
			origins := projectOriginIDs(item.Origins)
			suggestions := slices.Clone(item.Suggestions)
			usage := slices.Clone(item.Usage)
			projected := diagnostic{
				Code:          string(item.Code),
				Message:       item.Message,
				Reason:        item.Reason,
				Hint:          item.Hint,
				Subject:       item.Subject,
				CommandPath:   commandPath,
				Command:       issue.Command,
				Declaration:   declaration,
				Default:       item.Default,
				Source:        sourceID(item.InputSource.value),
				Origins:       origins,
				Input:         item.Input,
				InputRedacted: item.InputRedacted,
				Suggestions:   suggestions,
				Usage:         usage,
				Sensitive:     item.Sensitive,
			}
			projected.Replacement = diagnosticLifecycleReplacement(operation.analysis.model, item.Code, projected.Declaration)
			if item.Rejection != nil {
				projected.Rejection = privateInputRejectionDiagnostic(item.Rejection)
			}
			if item.Span != nil {
				projected.Span = &span{
					Source: sourceID(item.Span.Source.value),
					Entry:  item.Span.Entry,
					Start: analysisPosition{
						Offset: item.Span.Start.Offset,
						Line:   item.Span.Start.Line,
						Column: item.Span.Start.Column,
					},
					End: analysisPosition{
						Offset: item.Span.End.Offset,
						Line:   item.Span.End.Line,
						Column: item.Span.End.Column,
					},
				}
			}
			if issue.Kind == grammarIssueRejectedArgumentForm {
				projected.ProducerKind = projectDiagnosticProducerKind(ValueProducerKindArgument)
				projected.Tier = projectResolutionTier(ResolutionTierExplicit)
				projected.Disposition = projectCandidateDisposition(ValueCandidateDispositionRejected)
			}
			if rejectionIndex < len(rejections) {
				attachNormalizedInputRejectionRepair(&payload, &projected, rejections[rejectionIndex])
			}
			payload.Diagnostics = append(payload.Diagnostics, projected)
			projectedIndex++
		}
	}
	causes := slices.Clone(grammar.prerequisiteFailures)
	for _, issue := range grammar.Issues {
		if issue.Err != nil {
			causes = append(causes, issue.Err)
		}
	}
	if len(payload.Diagnostics) == 0 && !truncated {
		return joinOrdered(causes...)
	}
	joined := joinOrdered(causes...)
	return retainDiagnosticFailure(payload, joined)
}

func (m *model) destinationSubject(destination ValueID) string {
	if m == nil {
		return ""
	}
	if !destination.present() {
		return ""
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	grammar, available := m.effectiveGrammarLocked()
	if available {
		if subject, ok := m.base.flagSubject(grammar, destination); ok {
			return subject
		}
		for _, publication := range m.providers {
			if subject, ok := publication.declarations.flagSubject(grammar, destination); ok {
				return subject
			}
		}
	}
	if subject, ok := m.base.argumentSubject(destination); ok {
		return subject
	}
	for _, publication := range m.providers {
		if subject, ok := publication.declarations.argumentSubject(destination); ok {
			return subject
		}
	}
	return ""
}

func policyRuleDiagnostic(model *model, id RuleID, definition ruleDefinition, violation violation) (Diagnostic, error) {
	diagnostic, err := policyRuleFailureDiagnostic(model, id, DiagnosticRuleViolation, definition)
	if err != nil {
		return Diagnostic{}, err
	}
	diagnostic.Rule.ViolationKind = policyViolationKind(violation.Kind)
	diagnostic.Origins = make([]InputOriginID, len(violation.Origins))
	copy(diagnostic.Origins, violation.Origins)
	return diagnostic, nil
}

func policyRuleFailureDiagnostic(model *model, id RuleID, code DiagnosticCode, definition ruleDefinition) (Diagnostic, error) {
	rule, err := model.projectRuleFailure(id, definition)
	if err != nil {
		return Diagnostic{}, err
	}
	record, ok := model.Rule(id)
	if !ok {
		return Diagnostic{}, errInvalidModelTopology
	}
	path := model.pathNames(record.command)
	diagnostic := Diagnostic{
		Code:        code,
		Rule:        &rule,
		Command:     record.command,
		CommandPath: path,
	}
	if len(rule.Subjects) == 1 {
		diagnostic.Subject = model.destinationSubject(rule.Subjects[0])
	}
	return diagnostic, nil
}

func policyViolationKind(kind ruleViolationKind) ViolationKind {
	switch kind {
	case ruleViolationInvalid:
		return ViolationInvalid
	case ruleViolationConflict:
		return ViolationConflict
	case ruleViolationDuplicate:
		return ViolationDuplicate
	default:
		return ViolationUnknown
	}
}

func policyDiagnosticFailure(operation *invocation, diagnostics []Diagnostic, truncated bool, cause error) error {
	payload := operation.analysis.diagnosticPayload(operation, truncated)
	payload.Diagnostics = make([]diagnostic, len(diagnostics))
	for i, item := range diagnostics {
		origins := make([]originID, len(item.Origins))
		for j, sourceOrigin := range item.Origins {
			origins[j] = originID(sourceOrigin.value)
		}
		ruleFailure := diagnosticProjectRuleFailure(item.Rule)
		commandPath := slices.Clone(item.CommandPath)
		payload.Diagnostics[i] = diagnostic{
			Code:         string(item.Code),
			Rule:         ruleFailure,
			AdvisoryCode: string(item.AdvisoryCode),
			Subject:      item.Subject,
			Command:      item.Command,
			CommandPath:  commandPath,
			Origins:      origins,
		}
	}
	return retainDiagnosticFailure(payload, cause)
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
