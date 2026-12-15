package cli

// projectFlagSpelling projects authored presence separately from the canonical
// representation available in the supplied destination definition.
func projectFlagSpelling(grammar flagSpellingGrammar, destination destinationRecord) (FlagSpelling, error) {
	forms := flagValueForms(grammar.forms)
	spelling := FlagSpelling{
		Kind:       grammar.kind,
		Text:       grammar.text,
		ValueMode:  grammar.mode,
		ValueForms: forms,
		Sensitive:  grammar.sensitive,
	}
	if value, present, sensitive := grammar.FixedValue(); present {
		literal, err := projectValueDefaultRecord(destination, value, destination.sensitive || grammar.sensitive || sensitive)
		if err != nil {
			return FlagSpelling{}, err
		}
		spelling.FixedValue = &literal
	}
	if value, present, sensitive := grammar.ImplicitValue(); present {
		literal, err := projectValueDefaultRecord(destination, value, destination.sensitive || grammar.sensitive || sensitive)
		if err != nil {
			return FlagSpelling{}, err
		}
		spelling.ImplicitValue = &literal
	}
	return spelling, nil
}

func (p program) schema() (*Schema, error) {
	source, err := p.projectionSource()
	if err != nil {
		return nil, err
	}
	return source.projectSchema()
}

func countRange(v semanticCountRange) CountRange {
	maximum, bounded := v.Maximum()
	countRange := CountRange{
		minimum:   v.minimum,
		maximum:   maximum,
		unbounded: !bounded,
		valid:     true,
	}

	return countRange
}

func projectCompletion(v completionDeclaration, present bool) (CompletionDeclarationCapabilities, error) {
	if !present {
		return CompletionDeclarationCapabilities{}, nil
	}
	dependencies := dependencyIDs(v.dependencies)
	r := CompletionDeclarationCapabilities{
		SourceSensitive: v.source.sensitive,
		Dependencies:    dependencies,
	}
	switch v.kind {
	case completionDeclarationKindValue, completionDeclarationKindTokenLanguage:
		r.Dynamic = true
	case completionDeclarationKindDelegation:
		r.Dynamic = true
		r.Delegated = true
	case completionDeclarationKindNative:
	default:
		return r, errInvalidModelTopology
	}
	if k, m, ok := v.Native(); ok {
		r.Native = &CompletionNativeIntent{
			Kind: k,
			Mode: m,
		}
	}
	return r, nil
}

func projectValueDefaultRecord(record destinationRecord, value any, sensitive bool) (ValueDefault, error) {
	definition, ok := record.Definition()
	if !ok {
		return ValueDefault{}, errInvalidModelTopology
	}
	result := ValueDefault{
		Sensitive: sensitive,
	}
	// A dynamically materialized domain can exclude an authored typed
	// contribution. There is then no canonical representation for that value.
	// Preserve its declaration; settlement owns any invocation rejection.
	// A malformed typed value or a non-domain formatter failure is different.
	err := typedContributionValidity(definition, value)
	if exactErrorIdentity(err, errDomainContributionMembership) {
		return result, nil
	}
	if err != nil {
		return ValueDefault{}, errInvalidModelTopology
	}
	switch definition.Kind() {
	case destinationKindScalar:
		semanticType, hasType := definition.ValueType()
		language, _ := definition.Language()
		if !hasType {
			return ValueDefault{}, errInvalidModelTopology
		}
		if language.DynamicDomain() {
			return result, nil
		}
		result.HasRepresentation = true
		result.Redacted = sensitive
		literal := ValueLiteral{
			Type:      semanticType,
			Sensitive: sensitive,
			Redacted:  sensitive,
		}
		if !sensitive {
			text, err := language.Format(value)
			if err != nil {
				return ValueDefault{}, errInvalidModelTopology
			}
			literal.Text = text
		}
		result.Scalar = &literal
		return result, nil
	case destinationKindSequence:
		elementType, ok := definition.ElementType()
		if !ok {
			return ValueDefault{}, errInvalidModelTopology
		}
		language, _ := definition.Language()
		if language.DynamicDomain() {
			return result, nil
		}
		result.HasRepresentation = true
		result.Redacted = sensitive
		sequence := &ValueSequenceLiteral{
			ElementType: elementType,
		}
		result.Sequence = sequence
		if sensitive {
			return result, nil
		}
		elements, ok := definition.UnpackSequence(value)
		if !ok {
			return ValueDefault{}, errInvalidModelTopology
		}
		for _, element := range elements {
			text, err := language.Format(element)
			if err != nil {
				return ValueDefault{}, errInvalidModelTopology
			}
			sequence.Elements = append(sequence.Elements, ValueLiteral{
				Type: elementType,
				Text: text,
			})
		}
		return result, nil
	case destinationKindKeyed:
		keyType, ok := definition.KeyType()
		if !ok {
			return ValueDefault{}, errInvalidModelTopology
		}
		entryValueType, ok := definition.KeyedValueType()
		if !ok {
			return ValueDefault{}, errInvalidModelTopology
		}
		language, _ := definition.KeyedLanguage()
		// Invocation-scoped domains have no canonical detached text until
		// materialization. Static presence remains independent of renderability.
		if language.key.DynamicDomain() {
			return result, nil
		}
		valueLanguage := language.value
		if valueLanguage.DynamicDomain() {
			return result, nil
		}
		result.HasRepresentation = true
		result.Redacted = sensitive
		keyed := &ValueKeyedLiteral{
			KeyType:   keyType,
			ValueType: entryValueType,
		}
		result.Keyed = keyed
		if sensitive {
			return result, nil
		}
		entries, err := definition.canonicalKeyedEntries(value)
		if err != nil {
			return ValueDefault{}, errInvalidModelTopology
		}
		for _, entry := range entries {
			valueText, err := valueLanguage.Format(entry.entry.Value)
			if err != nil {
				return ValueDefault{}, errInvalidModelTopology
			}
			keyed.Entries = append(keyed.Entries, ValueKeyedEntry{
				Key: ValueLiteral{
					Type: keyType,
					Text: entry.text,
				},
				Value: ValueLiteral{
					Type: entryValueType,
					Text: valueText,
				},
			})
		}
		return result, nil
	case destinationKindOpaque:
		// An ordinary opaque destination can own a valid typed runtime default
		// without owning a detached CLI language or canonical formatter.
		return result, nil
	case destinationKindDerived,
		destinationKindOptionalDerived,
		destinationKindFactRequired,
		destinationKindFactResolved:
		return ValueDefault{}, errInvalidModelTopology
	default:
		return ValueDefault{}, errInvalidModelTopology
	}
}

func cloneValueDefault(value ValueDefault) ValueDefault {
	result := value
	if value.Scalar != nil {
		result.Scalar = new(*value.Scalar)
	}
	if value.Sequence != nil {
		sequence := *value.Sequence
		sequence.Elements = append([]ValueLiteral(nil), value.Sequence.Elements...)
		result.Sequence = &sequence
	}
	if value.Keyed != nil {
		keyed := *value.Keyed
		keyed.Entries = append([]ValueKeyedEntry(nil), value.Keyed.Entries...)
		result.Keyed = &keyed
	}
	return result
}

func projectValueDestinationKind(kind destinationKind) (ValueDestinationKind, bool) {
	switch kind {
	case destinationKindScalar:
		return ValueDestinationScalar, true
	case destinationKindSequence:
		return ValueDestinationSequence, true
	case destinationKindKeyed:
		return ValueDestinationKeyed, true
	case destinationKindOpaque:
		return ValueDestinationOpaque, true
	case destinationKindDerived:
		return ValueDestinationDerived, true
	case destinationKindOptionalDerived:
		return ValueDestinationOptionalDerived, true
	case destinationKindFactRequired:
		return ValueDestinationFactRequired, true
	case destinationKindFactResolved:
		return ValueDestinationFactResolved, true
	default:
		return ValueDestinationUnknown, false
	}
}

func dependencyIDs(v []dependencyRequirement) []ValueID {
	out := make([]ValueID, len(v))
	for i, d := range v {
		out[i] = d.destination
	}
	return out
}

func appendUniqueValueIDs(base []ValueID, more ...ValueID) []ValueID {
	seen := make(map[ValueID]struct{})
	for _, v := range base {
		seen[v] = struct{}{}
	}
	for _, v := range more {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			base = append(base, v)
		}
	}
	return base
}

func invocationAction(v intrinsicAction) InvocationAction {
	switch v {
	case intrinsicActionHelp:
		return InvocationActionHelp
	case intrinsicActionVersion:
		return InvocationActionVersion
	default:
		return InvocationActionUnknown
	}
}

func flagValueForms(v []flagValueForm) []FlagValueForm {
	out := make([]FlagValueForm, len(v))
	for i, x := range v {
		out[i] = FlagValueForm(x)
	}
	return out
}

func valueDomainEntryKind(v domainEntryKind) ValueDomainEntryKind {
	switch v {
	case domainEntryKindCanonical:
		return ValueDomainEntryCanonical
	case domainEntryKindAlias:
		return ValueDomainEntryAlias
	default:
		return ValueDomainEntryUnknown
	}
}

func valueCandidateContribution(v environmentContribution) (ValueCandidateContribution, bool) {
	switch v {
	case environmentContributionScalar:
		return ValueCandidateContributionWhole, true
	case environmentContributionSequenceElements:
		return ValueCandidateContributionSequenceSegment, true
	case environmentContributionWholeSequence:
		return ValueCandidateContributionWhole, true
	case environmentContributionKeyedEntries:
		return ValueCandidateContributionKeyedEntry, true
	case environmentContributionWholeKeyed:
		return ValueCandidateContributionKeyedReplacement, true
	default:
		return ValueCandidateContributionUnknown, false
	}
}

func cloneExecutionAccess(access ExecutionAccess) ExecutionAccess {
	access.Values = append([]ValueID(nil), access.Values...)
	access.OptionalValues = append([]ValueID(nil), access.OptionalValues...)
	access.ValueStates = append([]ValueID(nil), access.ValueStates...)
	return access
}
