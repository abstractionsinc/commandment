package cli

// Each frozen declaration family detaches mutable payloads at both the acceptance
// and snapshot-reader boundaries. The records retain typed identity and callbacks.
func cloneCommandRecords(input []commandRecord) []commandRecord {
	result := append([]commandRecord(nil), input...)
	for i := range result {
		result[i].presentation = result[i].presentation.snapshot()
		result[i].execution.middleware = append([]commandMiddleware(nil), result[i].execution.middleware...)
		result[i].access = result[i].access.snapshot()
	}
	return result
}

func cloneDestinationRecords(input []destinationRecord) []destinationRecord {
	if len(input) == 0 {
		return nil
	}
	result := make([]destinationRecord, len(input))
	for i, record := range input {
		result[i] = record.snapshot()
	}
	return result
}

func cloneArgumentFormRecords(input []argumentFormRecord) []argumentFormRecord {
	result := append([]argumentFormRecord(nil), input...)
	for i := range result {
		selections := append([]argumentFormSelection(nil), result[i].selections...)
		for j := range selections {
			selections[j].value = snapshotMutableValue(selections[j].value)
		}
		result[i].selections = selections
	}
	return result
}

func cloneCommandEntryRecords(input []commandEntryRecord) []commandEntryRecord {
	result := append([]commandEntryRecord(nil), input...)
	for i := range result {
		result[i].presentation = result[i].presentation.snapshot()

		if result[i].shortcut != nil {
			shortcut := result[i].shortcut.snapshot()
			result[i].shortcut = new(shortcut)
		}
	}
	return result
}

func cloneSignalPolicyRecords(input []signalPolicyRecord) []signalPolicyRecord {
	result := append([]signalPolicyRecord(nil), input...)
	for i := range result {
		result[i].definition = result[i].definition.snapshot()
	}
	return result
}

func cloneFlagRecords(input []flagRecord) []flagRecord {
	result := append([]flagRecord(nil), input...)
	for i := range result {
		result[i].presentation = result[i].presentation.snapshot()
		result[i].completion = result[i].completion.snapshot()
	}
	return result
}

func cloneArgumentTermRecords(input []argumentTermRecord) []argumentTermRecord {
	result := append([]argumentTermRecord(nil), input...)
	for i := range result {
		result[i].presentation = result[i].presentation.snapshot()
		result[i].completion = result[i].completion.snapshot()
	}
	return result
}

func cloneActionEntryRecords(input []actionEntryRecord) []actionEntryRecord {
	result := append([]actionEntryRecord(nil), input...)
	for i := range result {
		result[i].presentation = result[i].presentation.snapshot()
	}
	return result
}

func cloneDefaultRecords(input []defaultRecord) []defaultRecord {
	result := append([]defaultRecord(nil), input...)
	for i := range result {
		result[i].condition = result[i].condition.snapshot()
	}
	return result
}

func cloneProviderRecords(input []providerRecord) []providerRecord {
	result := append([]providerRecord(nil), input...)
	for i := range result {
		result[i].definition.dependencies = append([]dependencyRequirement(nil), result[i].definition.dependencies...)
	}
	return result
}

func cloneRuleRecords(input []ruleRecord) []ruleRecord {
	result := append([]ruleRecord(nil), input...)
	for i := range result {
		result[i].definition = result[i].definition.snapshot()
	}
	return result
}

func cloneAdvisoryRecords(input []advisoryRecord) []advisoryRecord {
	result := append([]advisoryRecord(nil), input...)
	for i := range result {
		result[i].definition = result[i].definition.snapshot()
	}
	return result
}

func cloneDomainEntryRecords(input []domainEntryRecord) []domainEntryRecord {
	result := append([]domainEntryRecord(nil), input...)
	for i := range result {
		if payload, ok := result[i].payload.(canonicalDomainEntry); ok {
			payload.value = snapshotMutableValue(payload.value)
			result[i].payload = payload
		}
	}
	return result
}

func cloneGrammarProfileRecords(input []grammarProfileRecord) []grammarProfileRecord {
	result := append([]grammarProfileRecord(nil), input...)
	for i := range result {
		result[i].value = snapshotMutableValue(result[i].value)
		result[i].dialect = cloneDialect(result[i].dialect)
	}
	return result
}

func cloneConditionPolicyRecords(input []conditionPolicyRecord) []conditionPolicyRecord {
	result := append([]conditionPolicyRecord(nil), input...)
	for i := range result {
		result[i].condition = result[i].condition.snapshot()
	}
	return result
}

func cloneNoticeSuppressionRecords(input []noticeSuppressionRecord) []noticeSuppressionRecord {
	result := append([]noticeSuppressionRecord(nil), input...)
	for i := range result {
		result[i].condition = result[i].condition.snapshot()
	}
	return result
}

func cloneHelpGroupRecords(input []helpGroupRecord) []helpGroupRecord {
	result := append([]helpGroupRecord(nil), input...)
	for i := range result {
		switch payload := result[i].payload.(type) {
		case commandHelpGroupPayload:
			payload.entries = append([]helpCommandGroupEntry(nil), payload.entries...)
			result[i].payload = payload
		case flagHelpGroupPayload:
			payload.flags = append([]FlagID(nil), payload.flags...)
			result[i].payload = payload
		}
	}
	return result
}
