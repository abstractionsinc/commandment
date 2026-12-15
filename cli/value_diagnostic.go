package cli

import "slices"

func publicCandidateDeclaration(declaration valueCandidateDeclaration) DeclarationIdentity {
	var identity DeclarationIdentity
	switch value := declaration.(type) {
	case candidateFlagDeclaration:
		if value.spelling.present() {
			identity.Kind = DeclarationKindFlagSpelling
			identity.FlagSpelling = value.spelling
		} else {
			identity.Kind = DeclarationKindFlag
			identity.Flag = value.flag
		}
	case candidateArgumentDeclaration:
		identity.Kind = DeclarationKindArgumentTerm
		identity.ArgumentTerm = value.term
	case candidateEnvironmentDeclaration:
		identity.Kind = DeclarationKindEnvironmentInput
		identity.EnvironmentInput = value.input
	}
	return identity
}

func diagnosticDeclarationSubject(model *model, identity DeclarationIdentity) string {
	if model == nil {
		return ""
	}

	var flagID FlagID
	var spellingID FlagSpellingID
	switch identity.Kind {
	case DeclarationKindFlagSpelling:
		spelling, ok := model.FlagSpelling(identity.FlagSpelling)
		if !ok {
			return ""
		}
		flagID = spelling.flag
		spellingID = identity.FlagSpelling
	case DeclarationKindFlag:
		flagID = identity.Flag
	case DeclarationKindArgumentTerm:
		term, ok := model.ArgumentTerm(identity.ArgumentTerm)
		if !ok || term.name == "" {
			return ""
		}
		return "<" + term.name + ">"
	case DeclarationKindEnvironmentInput:
		input, ok := model.EnvironmentInput(identity.EnvironmentInput)
		if !ok || input.selector == "" {
			return ""
		}
		if input.prefix {
			return input.selector + "*"
		}
		return input.selector
	default:
		return ""
	}

	flag, ok := model.Flag(flagID)
	if !ok {
		return ""
	}
	grammar, ok := model.EffectiveGrammar()
	if !ok {
		return ""
	}
	for _, grammarFlag := range grammar.Flags(flag.command) {
		if grammarFlag.id != flagID {
			continue
		}
		spellings := grammarFlag.Spellings()
		if spellingID == 0 {
			if len(spellings) == 0 {
				return ""
			}
			return spellings[0].text
		}
		for _, spelling := range spellings {
			if spelling.id == spellingID {
				return spelling.text
			}
		}
		return ""
	}
	return ""
}

// Select the bounded diagnostic prefix of one settled value population. An
// Inspection consuming that prefix can attach the retained participant ranges.
// Do not project later issues merely to omit their diagnostics: the causes
// remain independently retained by valueDiagnosticFailure.
func valueDiagnostics(operation *invocation, state *branch, model *model, analysis valueAnalysis, attach func(valueIssue, diagnosticRange)) ([]Diagnostic, bool) {
	diagnosticLimit := operation.DiagnosticLimit()
	diagnostics := make([]Diagnostic, 0, min(len(analysis.Issues), diagnosticLimit))
	for _, issue := range analysis.Issues {
		if issue.Kind == valueIssueUnsupported || issue.Kind == valueIssueProducerBlocked {
			continue
		}
		projected := publicValueIssueDiagnostics(operation, state, model, analysis, issue)
		start := len(diagnostics)
		retained, truncated := diagnosticRetention(diagnosticLimit, start, len(projected))
		diagnostics = append(diagnostics, projected[:retained]...)
		if attach != nil {
			bounds := diagnosticRange{
				start: start,
				end:   start + retained,
			}
			attach(issue, bounds)
		}
		if truncated {
			return diagnostics, true
		}
	}
	return diagnostics, false
}

func publicValueIssueDiagnostics(operation *invocation, state *branch, model *model, analysis valueAnalysis, issue valueIssue) []Diagnostic {
	base := publicValueIssueDiagnostic(state, model, analysis, issue)
	if issue.Kind != valueIssueInvalidInput || base.Code != DiagnosticInvalidValue {
		return []Diagnostic{base}
	}
	rejections, ok := normalizedInputRejections(issue.Err)
	if !ok {
		return []Diagnostic{base}
	}
	result := make([]Diagnostic, len(rejections))
	for index, rejection := range rejections {
		result[index] = base
		applyNormalizedInputRejection(operation, &result[index], rejection, base.Sensitive)
	}
	return result
}

func publicValueIssueDiagnostic(state *branch, model *model, analysis valueAnalysis, issue valueIssue) Diagnostic {
	record, _ := model.Destination(issue.Destination)
	subject := model.destinationSubject(issue.Destination)
	path := model.pathNames(record.command)
	origins := slices.Clone(issue.Origins)
	diagnostic := Diagnostic{
		Code:        DiagnosticInvalidValue,
		Subject:     subject,
		Command:     record.command,
		CommandPath: path,
		Origins:     origins,
	}
	applyValueIssueParticipants(state, model, &diagnostic, record, analysis, issue)

	switch issue.Kind {
	case valueIssueInvalidInput:
		diagnostic.Code = classifyInputFailure(issue.Err)
		if rejected, ok := issue.Err.(*inputRejectionError); ok && rejected.domain.entry.present() { //nolint:errorlint // Exact conversion-owned result.
			switch rejected.domain.state {
			case LifecycleStateNotIntroduced:
				diagnostic.Code = DiagnosticNotIntroducedValue
			case LifecycleStateRemoved:
				diagnostic.Code = DiagnosticRemovedValue
			case LifecycleStateUnknown, LifecycleStateCurrent, LifecycleStateDeprecated:
				panic("cli: invalid retained domain lifecycle rejection")
			}
			diagnostic.Declaration = DeclarationIdentity{
				Kind:             DeclarationKindValueDomainEntry,
				ValueDomainEntry: rejected.domain.entry,
			}
		}
	case valueIssueResolutionConflict:
		diagnostic.Code = DiagnosticInvalidValue
	case valueIssueProducerFailure:
		definition, _ := record.Definition()
		switch definition.Kind() {
		case destinationKindFactRequired, destinationKindFactResolved:
			diagnostic.Code = DiagnosticFactResolutionFailure
		default:
			diagnostic.Code = DiagnosticValueComputationFailure
		}
	case valueIssueNone, valueIssueProducerBlocked, valueIssueUnsupported:
	}
	return diagnostic
}

// A diagnostic owns every participant's provenance, but its singular fields
// can describe only facts common to those participants. A producer failure
// before candidate commitment still owns its producer identity and outcome.
func applyValueIssueParticipants(state *branch, model *model, diagnostic *Diagnostic, record destinationRecord, analysis valueAnalysis, issue valueIssue) {
	resolution := analysis.Destinations[issue.Destination]
	var facts Diagnostic
	for index, participant := range issue.participants {
		current := Diagnostic{
			Sensitive: record.sensitive,
		}
		if candidate, found := analysis.Candidates[participant.candidate]; found {
			current = valueIssueCandidateFacts(state, record, candidate, participant.component)
		} else if participant.producer >= 0 && participant.producer < len(resolution.Producers) {
			producer := resolution.Producers[participant.producer]
			current.ProducerKind = producer.ProducerKind
			current.Tier = producer.Tier
			current.Disposition = ValueCandidateDispositionRejected
			current.Origins = producer.Origins
			current.InputSource = state.commonOriginSource(current.Origins)
			current.Sensitive = current.Sensitive || producer.Sensitive
		}
		for _, origin := range current.Origins {
			diagnostic.Origins = appendUniqueOrigin(diagnostic.Origins, origin)
		}
		if index == 0 {
			facts = current
			continue
		}
		if facts.Declaration != current.Declaration {
			facts.Declaration = DeclarationIdentity{}
		}
		if facts.InputSource != current.InputSource {
			facts.InputSource = InputSourceID{}
		}
		if facts.ProducerKind != current.ProducerKind {
			facts.ProducerKind = ValueProducerKindUnknown
		}
		if facts.Tier != current.Tier {
			facts.Tier = ResolutionTierUnknown
		}
		if facts.Disposition != current.Disposition {
			facts.Disposition = ValueCandidateDispositionUnknown
		}
		if facts.Input != current.Input {
			facts.Input = ""
		}
		facts.Sensitive = facts.Sensitive || current.Sensitive
		facts.InputRedacted = facts.InputRedacted || current.InputRedacted
	}
	diagnostic.Declaration = facts.Declaration
	if subject := diagnosticDeclarationSubject(model, facts.Declaration); subject != "" {
		diagnostic.Subject = subject
	}
	diagnostic.InputSource = facts.InputSource
	diagnostic.ProducerKind = facts.ProducerKind
	diagnostic.Tier = facts.Tier
	diagnostic.Disposition = facts.Disposition
	diagnostic.Sensitive = record.sensitive || facts.Sensitive
	diagnostic.InputRedacted = facts.InputRedacted
	if !diagnostic.Sensitive {
		diagnostic.Input = facts.Input
	}
}

// Candidate attribution is common to diagnostic projection and the keyed
// rejection memo. The component may truthfully have no input or origin.
func valueIssueCandidateFacts(state *branch, record destinationRecord, candidate valueCandidateObservation, site failedValueComponent) Diagnostic {
	input := valueIssueParticipantInput(candidate, site)
	declaration := publicCandidateDeclaration(candidate.Declaration)
	inputSource := state.commonOriginSource(input.Origins)
	facts := Diagnostic{
		Declaration:  declaration,
		InputSource:  inputSource,
		ProducerKind: candidate.Meta.ProducerKind,
		Tier:         candidate.Meta.Tier,
		Disposition:  candidate.Meta.Disposition,
		Origins:      input.Origins,
		Sensitive:    record.sensitive || candidate.Meta.Sensitive || input.Sensitive,
	}
	facts.InputRedacted = facts.Sensitive
	if !facts.Sensitive && input.HasInput {
		facts.Input = input.Input
	}
	return facts
}

func classifyInputFailure(err error) DiagnosticCode {
	switch err.(type) { //nolint:errorlint // Use established conversion ownership.
	case inputParserFailureError:
		return DiagnosticInputParserFailure
	case *inputRejectionError:
		return DiagnosticInvalidValue
	}
	if rejectedTypedContribution(err) {
		return DiagnosticInvalidValue
	}
	return DiagnosticInputParserFailure
}

// The selected component carries its own input and provenance, including
// truthful absence. Whole-candidate participants retain only whole input facts.
func valueIssueParticipantInput(candidate valueCandidateObservation, site failedValueComponent) valueCandidateComponentObservation {
	switch site.role {
	case componentElement:
		if site.index >= 0 && site.index < len(candidate.Elements) {
			return candidate.Elements[site.index]
		}
	case componentKey:
		if site.index >= 0 && site.index < len(candidate.Entries) {
			return candidate.Entries[site.index].Key
		}
	case componentValue:
		if site.index >= 0 && site.index < len(candidate.Entries) {
			return candidate.Entries[site.index].Value
		}
	default:
		component := valueCandidateComponentObservation{
			Input:     candidate.Input,
			HasInput:  candidate.HasInput,
			Origins:   candidate.Meta.Origins,
			Sensitive: candidate.Meta.Sensitive,
		}
		return component
	}
	return valueCandidateComponentObservation{}
}

func valueDiagnosticFailure(payload payload, model *model, analysis valueAnalysis, diagnostics []Diagnostic) *diagnosticFailureError {
	payload.Diagnostics = make([]diagnostic, 0, len(diagnostics))
	var projectedIndex int
	for _, issue := range analysis.Issues {
		if issue.Kind == valueIssueUnsupported || issue.Kind == valueIssueProducerBlocked {
			continue
		}
		count := 1
		var rejections []normalizedInputRejection
		if issue.Kind == valueIssueInvalidInput {
			if values, ok := normalizedInputRejections(issue.Err); ok {
				rejections = values
				count = len(values)
			}
		}
		for rejectionIndex := range count {
			if projectedIndex >= len(diagnostics) {
				break
			}
			public := diagnostics[projectedIndex]
			commandPath := slices.Clone(public.CommandPath)
			origins := projectOriginIDs(public.Origins)
			expected := valueDiagnosticPresentationExpected(model, issue.Destination)
			suggestions := slices.Clone(public.Suggestions)
			usage := slices.Clone(public.Usage)
			producerKind := projectDiagnosticProducerKind(public.ProducerKind)
			tier := projectResolutionTier(public.Tier)
			disposition := projectCandidateDisposition(public.Disposition)
			repairIndexes := slices.Clone(public.RepairIndexes)
			private := diagnostic{
				Code:          string(public.Code),
				Message:       public.Message,
				Reason:        public.Reason,
				Hint:          public.Hint,
				Subject:       public.Subject,
				CommandPath:   commandPath,
				Command:       public.Command,
				Source:        sourceID(public.InputSource.value),
				Origins:       origins,
				Input:         public.Input,
				InputRedacted: public.InputRedacted,
				Expected:      expected,
				Suggestions:   suggestions,
				Usage:         usage,
				Sensitive:     public.Sensitive,
				ProducerKind:  producerKind,
				Tier:          tier,
				Disposition:   disposition,
				RepairIndexes: repairIndexes,
			}
			if public.Span != nil {
				private.Span = &span{
					Source: sourceID(public.Span.Source.value),
					Entry:  public.Span.Entry,
					Start:  analysisPosition(public.Span.Start),
					End:    analysisPosition(public.Span.End),
				}
			}
			if public.Rejection != nil {
				private.Rejection = privateInputRejectionDiagnostic(public.Rejection)
			}
			private.Declaration = privateDiagnosticDeclaration(public.Declaration)
			private.Replacement = diagnosticLifecycleReplacement(model, public.Code, private.Declaration)
			if rejectionIndex < len(rejections) {
				attachNormalizedInputRejectionRepair(&payload, &private, rejections[rejectionIndex])
			}
			payload.Diagnostics = append(payload.Diagnostics, private)
			projectedIndex++
		}
	}
	failure := valueIssueFailure(analysis)
	return retainDiagnosticFailure(payload, failure)
}

func valueDiagnosticPresentationExpected(model *model, destination ValueID) []string {
	const maximumExpectedValues = 6

	if model == nil || !destination.present() {
		return nil
	}
	var expected []string
	for _, index := range model.ValueDomainIndexesForDestination(destination) {
		domain, ok := model.ValueDomain(index)
		if !ok {
			continue
		}
		for _, id := range domain.entries() {
			entry, ok := model.DomainEntry(id)
			if !ok {
				continue
			}
			if entry.Kind() != domainEntryKindCanonical {
				continue
			}
			if entry.hidden {
				continue
			}
			release := model.Application().release
			state, err := evaluateLifecycle(release, entry.lifecycle, "")
			if err != nil {
				continue
			}
			if !referenceAvailable(state) {
				continue
			}
			if slices.Contains(expected, entry.name) {
				continue
			}
			expected = append(expected, entry.name)
			if len(expected) > maximumExpectedValues {
				return nil
			}
		}
	}
	if len(expected) != 0 {
		return expected
	}

	record, ok := model.Destination(destination)
	if !ok {
		return nil
	}
	definition, ok := record.Definition()
	if !ok {
		return nil
	}
	language, ok := definition.Language()
	if !ok || language.kind != valueLanguageKindBuiltin {
		return nil
	}
	switch language.name {
	case builtinValueLanguageNameBool:
		return []string{"a boolean"}
	case builtinValueLanguageNameInt:
		return []string{"an integer"}
	case builtinValueLanguageNameUint:
		return []string{"an unsigned integer"}
	case builtinValueLanguageNameString:
		return nil
	default:
		return nil
	}
}

func valueIssueFailure(analysis valueAnalysis) error {
	var failures []error
	for _, issue := range analysis.Issues {
		if issue.Kind != valueIssueUnsupported && issue.Kind != valueIssueProducerBlocked &&
			issue.Err != nil {
			failures = append(failures, issue.Err)
		}
	}
	return joinOrdered(failures...)
}
