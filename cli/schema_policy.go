package cli

import (
	"slices"
	"strconv"
)

func (m *model) destinationSensitive(destination ValueID) (bool, error) {
	record, ok := m.Destination(destination)
	if !ok {
		return false, errInvalidModelTopology
	}
	return record.sensitive, nil
}

func (m *model) projectRuleFailure(id RuleID, definition ruleDefinition) (RuleFailure, error) {
	kind := definition.Kind()
	if !kind.valid() {
		return RuleFailure{}, errInvalidModelTopology
	}
	if !id.present() {
		return RuleFailure{}, errInvalidModelTopology
	}
	code := definition.Code()
	subjects := append([]ValueID(nil), definition.subjects...)
	result := RuleFailure{
		RuleID:   id,
		RuleKind: kind,
		RuleCode: RuleCode(code),
		Subjects: subjects,
	}
	if kind == RuleMatch {
		result.Pattern = definition.Pattern()
	}
	if kind == RuleItemCount || kind == RuleEntryCount {
		count := definition.Count()
		result.Count = countRange(count)
	}
	operands := definition.operands()
	if len(operands) != 0 {
		if len(subjects) == 0 {
			return RuleFailure{}, errInvalidModelTopology
		}
		record, ok := m.Destination(subjects[0])
		if !ok {
			return RuleFailure{}, errInvalidModelTopology
		}
		for _, operand := range operands {
			projected, err := projectValueOperandRecord(record, operand)
			if err != nil {
				return RuleFailure{}, err
			}
			result.Operands = append(result.Operands, projected)
		}
	}
	return result, nil
}

const (
	noticeSeverityInformationCode uint8 = iota + 1
	noticeSeverityWarningCode
)

func projectConditionEffect(effect ConditionEffect) (ConditionEffect, bool) {
	switch effect {
	case ConditionEffectAvailability:
		return ConditionEffectAvailability, true
	case ConditionEffectVisibility:
		return ConditionEffectVisibility, true
	default:
		return ConditionEffectUnknown, false
	}
}

func (p *projectionSource) projectConditionExpression(value condition) (ConditionExpression, error) {
	if !value.Valid() {
		return ConditionExpression{}, errInvalidModelTopology
	}
	destination := value.Destination()
	result := ConditionExpression{
		Destination: destination,
	}
	switch value.Kind() {
	case conditionKindResolved:
		result.Kind = ConditionExpressionResolved
	case conditionKindEqual:
		result.Kind = ConditionExpressionEqual
	case conditionKindNotEqual:
		result.Kind = ConditionExpressionNotEqual
	case conditionKindIn:
		result.Kind = ConditionExpressionIn
	case conditionKindNotIn:
		result.Kind = ConditionExpressionNotIn
	case conditionKindGreaterThan:
		result.Kind = ConditionExpressionGreaterThan
	case conditionKindAtLeast:
		result.Kind = ConditionExpressionAtLeast
	case conditionKindLessThan:
		result.Kind = ConditionExpressionLessThan
	case conditionKindAtMost:
		result.Kind = ConditionExpressionAtMost
	case conditionKindMatches:
		result.Kind = ConditionExpressionMatch
		result.Pattern = value.Pattern()
	case conditionKindAll:
		result.Kind = ConditionExpressionAll
		result.Destination = 0
	case conditionKindAny:
		result.Kind = ConditionExpressionAny
		result.Destination = 0
	case conditionKindNot:
		result.Kind = ConditionExpressionNot
		result.Destination = 0
	default:
		return ConditionExpression{}, errInvalidModelTopology
	}
	if destination.present() {
		record, ok := p.destination(destination)
		if !ok {
			return ConditionExpression{}, errInvalidModelTopology
		}
		result.Sensitive = record.sensitive
		for _, operand := range value.Operands() {
			projected, err := projectValueOperandRecord(record, operand)
			if err != nil {
				return ConditionExpression{}, err
			}
			result.Operands = append(result.Operands, projected)
		}
	}
	for _, child := range value.Children() {
		projected, err := p.projectConditionExpression(child)
		if err != nil {
			return ConditionExpression{}, err
		}
		result.Children = append(result.Children, projected)
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

func (p *projectionSource) projectPolicyConditionExpression(value policyCondition) (ConditionExpression, error) {
	if !value.Valid() {
		return ConditionExpression{}, errInvalidModelTopology
	}
	var result ConditionExpression
	var children []policyCondition
	switch variant := value.value.(type) {
	case policyStructuralCondition:
		return p.projectConditionExpression(variant.structural)
	case policySelectedCondition:
		result.Kind = ConditionExpressionCommandSelected
	case policyProvenanceCondition:
		result.Kind = ConditionExpressionContributedBy
		result.Destination = variant.destination
		record, ok := p.destination(variant.destination)
		if !ok {
			return ConditionExpression{}, errInvalidModelTopology
		}
		result.Sensitive = record.sensitive
		result.ProducerKinds = slices.Clone(variant.producerKinds)
	case policyGroupCondition:
		if variant.kind == policyConditionAll {
			result.Kind = ConditionExpressionAll
		} else {
			result.Kind = ConditionExpressionAny
		}
		children = variant.children
	case policyNegatedCondition:
		result.Kind = ConditionExpressionNot
		children = []policyCondition{variant.child}
	default:
		return ConditionExpression{}, errInvalidModelTopology
	}
	for _, child := range children {
		projected, err := p.projectPolicyConditionExpression(child)
		if err != nil {
			return ConditionExpression{}, err
		}
		result.Children = append(result.Children, projected)
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

func projectValueOperandRecord(record destinationRecord, operand any) (ValueOperand, error) {
	definition, ok := record.Definition()
	if !ok {
		return ValueOperand{}, errInvalidModelTopology
	}
	sensitive := record.sensitive
	result := ValueOperand{
		Sensitive: sensitive,
	}

	if valueType, ok := definition.ValueType(); ok && valueType.Kind == ValueKindCount {
		value, ok := operand.(int)
		if !ok {
			return ValueOperand{}, errInvalidModelTopology
		}
		literal := ValueLiteral{
			Type: valueType,
		}
		if sensitive {
			literal.Sensitive = true
			literal.Redacted = true
		} else {
			literal.Text = strconv.Itoa(value)
		}
		result.Literal = &literal
		return result, nil
	}

	language, valueType, representable, err := valueOperandLanguage(definition)
	if err != nil {
		return ValueOperand{}, err
	}
	if !representable {
		return result, nil
	}
	literal := ValueLiteral{
		Type: valueType,
	}
	if sensitive {
		// A protected operand is never formatted to discover representation.
		// A finite canonical domain still decides exact membership through its
		// captured typed equality, so a nonmember remains a valid absent literal.
		if language.kind == valueLanguageKindDomain && !language.DynamicDomain() {
			if _, member := language.canonicalRepresentation(operand); !member {
				return result, nil
			}
		}
		literal.Sensitive = true
		literal.Redacted = true
		result.Literal = &literal
		return result, nil
	}
	formatted, represented := language.canonicalRepresentation(operand)
	if !represented {
		if language.kind == valueLanguageKindDomain && !language.DynamicDomain() {
			// A nonmember has no canonical literal but remains a legal semantic
			// operand; it is not a topology failure.
			return result, nil
		}
		return ValueOperand{}, errValueLanguageTypeMismatch
	}
	literal.Text = formatted.text
	result.Literal = &literal
	return result, nil
}

func valueOperandLanguage(definition destinationDefinition) (valueLanguage, ValueType, bool, error) {
	switch definition.Kind() {
	case destinationKindScalar:
		language, _ := definition.Language()
		valueType, typeOK := definition.ValueType()
		if !typeOK {
			return valueLanguage{}, ValueType{}, false, errInvalidModelTopology
		}
		if language.DynamicDomain() {
			return valueLanguage{}, ValueType{}, false, nil
		}
		return language, valueType, true, nil
	case destinationKindSequence:
		language, _ := definition.Language()
		valueType, typeOK := definition.ElementType()
		if !typeOK {
			return valueLanguage{}, ValueType{}, false, errInvalidModelTopology
		}
		if language.DynamicDomain() {
			return valueLanguage{}, ValueType{}, false, nil
		}
		return language, valueType, true, nil
	case destinationKindKeyed:
		language, _ := definition.KeyedLanguage()
		valueType, typeOK := definition.KeyType()
		if !typeOK {
			return valueLanguage{}, ValueType{}, false, errInvalidModelTopology
		}
		return language.key, valueType, true, nil
	case destinationKindOpaque,
		destinationKindDerived,
		destinationKindOptionalDerived,
		destinationKindFactRequired,
		destinationKindFactResolved:
		return valueLanguage{}, ValueType{}, false, nil
	default:
		return valueLanguage{}, ValueType{}, false, errInvalidModelTopology
	}
}

func projectNoticeSeverity(severity uint8) (NoticeSeverity, bool) {
	switch severity {
	case noticeSeverityInformationCode:
		return NoticeSeverityInformation, true
	case noticeSeverityWarningCode:
		return NoticeSeverityWarning, true
	default:
		return NoticeSeverityUnknown, false
	}
}

func projectNoticeMatch(match noticeMatch) (NoticeMatch, bool) {
	if !match.Valid() {
		return NoticeMatch{}, false
	}
	severity := NoticeSeverityUnknown
	if match.Severity != 0 {
		var ok bool
		severity, ok = projectNoticeSeverity(match.Severity)
		if !ok {
			return NoticeMatch{}, false
		}
	}
	result := NoticeMatch{
		All:          match.All,
		Severity:     severity,
		Code:         NoticeCode(match.Code),
		AdvisoryCode: AdvisoryCode(match.AdvisoryCode),
	}
	return result, true
}
