package cli

import (
	"slices"
	"strings"
)

// Generic and explicit replacements share their artifact construction, but
// preserve each accepted representation's lookup and presentation order.
func (p *projectionSource) projectReplacement(identity declarationReplacementIdentity, sourceLifecycle ReleaseLifecycle) (*DeclarationReplacement, error) {
	var target DeclarationIdentity
	var targetLifecycle ReleaseLifecycle
	var presentation string
	var err error
	switch identity.Kind() {
	case declarationReplacementKindCommandEntry:
		id := identity.CommandEntry()
		record, ok := p.commandEntry(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindCommandEntry,
			CommandEntry: id,
		}
		targetLifecycle = record.lifecycle
		presentation, err = p.commandReplacementPresentation(record)
		if err != nil {
			return nil, err
		}
	case declarationReplacementKindFlag:
		id := identity.Flag()
		record, ok := p.flag(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		ids := p.spellingsByFlag[id]
		if len(ids) == 0 {
			return nil, errInvalidModelTopology
		}
		grammar, ok := p.spellingGrammar[ids[0]]
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: id,
		}
		targetLifecycle = record.lifecycle
		presentation = grammar.text
	case declarationReplacementKindFlagSpelling:
		id := identity.FlagSpelling()
		record, ok := p.flagSpelling(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		grammar, ok := p.spellingGrammar[id]
		if !ok {
			return nil, errInvalidModelTopology
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: id,
		}
		targetLifecycle = record.lifecycle
		presentation = grammar.text
	case declarationReplacementKindArgumentForm:
		id := identity.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		terms := p.termsByForm[id]
		parts := make([]string, 0, len(terms))
		for _, termID := range terms {
			termRecord, _ := p.argumentTerm(termID)
			grammar := p.termGrammar[termID]
			if grammar.Kind() == ArgumentTermLiteral {
				text := grammar.Literal()
				parts = append(parts, text)
			} else {
				parts = append(parts, termRecord.name)
			}
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindArgumentForm,
			ArgumentForm: id,
		}
		targetLifecycle = record.lifecycle
		text := strings.Join(parts, " ")
		presentation = "(" + text + ")"
	case declarationReplacementKindArgumentTerm:
		id := identity.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		grammar := p.termGrammar[record.meta.id]
		if grammar.Kind() == ArgumentTermLiteral {
			presentation = grammar.Literal()
		} else {
			presentation = record.name
		}
		target = DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: id,
		}
		targetLifecycle = record.lifecycle
	case declarationReplacementKindEnvironmentInput:
		id := identity.EnvironmentInput()
		record, ok := p.environmentInput(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		if record.prefix {
			presentation = record.selector + "*"
		} else {
			presentation = record.selector
		}
		target = DeclarationIdentity{
			Kind:             DeclarationKindEnvironmentInput,
			EnvironmentInput: id,
		}
		targetLifecycle = record.lifecycle
	default:
		return nil, errInvalidModelTopology
	}
	deprecated := targetDeprecatedDuringMigration(p.application.release, sourceLifecycle, targetLifecycle)
	replacement := &DeclarationReplacement{
		Target:                          target,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecated,
	}
	return replacement, nil
}

func (p *projectionSource) projectRelation(relation declarationReplacementRecord) (*DeclarationReplacement, error) {
	lifecycle, err := p.replacementLifecycle(relation.source)
	if err != nil {
		return nil, err
	}
	return p.projectReplacement(relation.target, lifecycle)
}

func (p *projectionSource) genericReplacement(source declarationReplacementIdentity, lifecycle ReleaseLifecycle) (*DeclarationReplacement, bool, error) {
	relation, present := p.records.replacementFor(source)
	if !present {
		return nil, false, nil
	}
	replacement, err := p.projectReplacement(relation.target, lifecycle)
	if err != nil {
		return nil, false, err
	}
	return replacement, true, nil
}

func (p *projectionSource) commandEntryReplacement(record commandEntryRecord) (*DeclarationReplacement, bool, error) {
	if target, present := record.Replacement(); present {
		replacement, err := p.explicitCommandReplacement(record, target)
		if err != nil {
			return nil, false, err
		}
		return replacement, true, nil
	}
	identity := commandEntryReplacementIdentity(record.meta.id)
	return p.genericReplacement(identity, record.lifecycle)
}

func (p *projectionSource) explicitCommandReplacement(record commandEntryRecord, targetID CommandEntryID) (*DeclarationReplacement, error) {
	target, ok := p.commandEntry(targetID)
	if !ok {
		return nil, errInvalidModelTopology
	}
	presentation, err := p.commandReplacementPresentation(target)
	if err != nil {
		return nil, err
	}
	identity := DeclarationIdentity{
		Kind:         DeclarationKindCommandEntry,
		CommandEntry: targetID,
	}
	deprecated := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecated,
	}
	return replacement, nil
}

func (p *projectionSource) actionEntryReplacement(record actionEntryRecord) (*DeclarationReplacement, bool, error) {
	targetID, present := record.Replacement()
	if !present {
		return nil, false, nil
	}
	target, ok := p.actionEntry(targetID)
	if !ok {
		return nil, false, errInvalidModelTopology
	}
	presentation, err := p.actionEntryReplacementPresentation(target)
	if err != nil {
		return nil, false, err
	}
	identity := DeclarationIdentity{
		Kind:        DeclarationKindActionEntry,
		ActionEntry: targetID,
	}
	deprecatedDuringMigration := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecatedDuringMigration,
	}
	return replacement, true, nil
}

func (p *projectionSource) domainEntryReplacement(record domainEntryRecord) (*DeclarationReplacement, bool, error) {
	targetID, present := record.Replacement()
	if !present {
		return nil, false, nil
	}
	target, ok := p.domainEntry(targetID)
	if !ok {
		return nil, false, errInvalidModelTopology
	}
	presentation, err := p.domainReplacementPresentation(target)
	if err != nil {
		return nil, false, err
	}
	identity := DeclarationIdentity{
		Kind:             DeclarationKindValueDomainEntry,
		ValueDomainEntry: targetID,
	}
	deprecatedDuringMigration := targetDeprecatedDuringMigration(p.application.release, record.lifecycle, target.lifecycle)
	replacement := &DeclarationReplacement{
		Target:                          identity,
		Presentation:                    presentation,
		TargetDeprecatedDuringMigration: deprecatedDuringMigration,
	}
	return replacement, true, nil
}

func (p *projectionSource) replacementLifecycle(identity declarationReplacementIdentity) (ReleaseLifecycle, error) {
	switch identity.Kind() {
	case declarationReplacementKindCommandEntry:
		id := identity.CommandEntry()
		record, ok := p.commandEntry(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindFlag:
		id := identity.Flag()
		record, ok := p.flag(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindFlagSpelling:
		id := identity.FlagSpelling()
		record, ok := p.flagSpelling(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindArgumentForm:
		id := identity.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindArgumentTerm:
		id := identity.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	case declarationReplacementKindEnvironmentInput:
		id := identity.EnvironmentInput()
		record, ok := p.environmentInput(id)
		if !ok {
			return ReleaseLifecycle{}, errInvalidModelTopology
		}
		return record.lifecycle, nil
	default:
		return ReleaseLifecycle{}, errInvalidModelTopology
	}
}

func (p *projectionSource) actionEntryReplacementPresentation(record actionEntryRecord) (string, error) {
	if grammar, ok := p.actionCommandGrammar[record.meta.id]; ok {
		return grammar.name, nil
	}
	if grammar, ok := p.actionFlagGrammar[record.meta.id]; ok {
		return grammar.text, nil
	}
	return "", errInvalidModelTopology
}

func (p *projectionSource) domainReplacementPresentation(record domainEntryRecord) (string, error) {
	if record.Kind() == domainEntryKindCanonical {
		return record.name, nil
	}
	canonicalID := record.Canonical()
	canonical, ok := p.domainEntry(canonicalID)
	if !ok {
		return "", errInvalidModelTopology
	}
	if canonical.Kind() != domainEntryKindCanonical {
		return "", errInvalidModelTopology
	}
	return canonical.name, nil
}

func (p *projectionSource) commandReplacementPresentation(record commandEntryRecord) (string, error) {
	grammar := p.entryGrammar[record.meta.id]
	if grammar.kind == CommandEntryCanonical {
		path, ok := p.commandPaths[record.target]
		if !ok {
			return "", errInvalidModelTopology
		}
		return strings.Join(path, " "), nil
	}
	parent, ok := p.commandPaths[record.parent]
	if !ok {
		return "", errInvalidModelTopology
	}
	extendedPath := slices.Clone(parent)
	extendedPath = append(extendedPath, grammar.name)
	return strings.Join(extendedPath, " "), nil
}
