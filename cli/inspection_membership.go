package cli

import "slices"

// Inspection selects accepted model identities before constructing presentation.
// Each selected or supporting record is projected exactly once; the detached
// Inspection is the closure's visited set. Reference record constructors are
// shared, but no inclusive or selected Reference catalog is built.
type inspectionModelSelection struct {
	projector *referenceProjection
	source    *projectionSource
	model     *model
	result    Inspection
	selected  map[CommandID]GrammarProfileID
	domains   map[int]dynamicDomainOutcome
	commands  map[CommandID]bool
	values    map[ValueID]struct{}
	profiled  bool
	err       error
}

func selectInspectionModel(projector *referenceProjection, model *model, grammar *grammarResult, domains map[int]dynamicDomainOutcome) (Inspection, bool, error) {
	source := projector.source
	catalog := newInspectionCatalog(projector.release, len(source.records.valueDomains))
	p := inspectionModelSelection{
		projector: projector,
		source:    source,
		model:     model,
		result:    catalog,
		commands:  make(map[CommandID]bool, len(source.records.commands)),
		values:    make(map[ValueID]struct{}, len(source.records.destinations)),
		profiled:  len(source.records.grammarProfiles) != 0,
		domains:   domains,
	}
	if grammar != nil {
		p.selected = grammar.SelectedProfiles
	}
	for id := range source.commands {
		p.effectiveCommand(id)
	}
	for _, value := range source.records.destinations {
		if p.applies(value.command, value.meta.profile) {
			p.values[value.meta.id] = struct{}{}
		}
	}
	p.selectEffectiveRecords()
	if p.profiled {
		p.includeGrammar(grammar)
	}
	p.selectDomains()
	if p.err != nil {
		return Inspection{}, false, p.err
	}
	return p.result, p.profiled, nil
}

func (p *inspectionModelSelection) effectiveCommand(id CommandID) bool {
	if active, known := p.commands[id]; known {
		return active
	}
	command, ok := p.source.command(id)
	if !ok {
		return false
	}
	active := !command.parent.present()
	if !active && p.effectiveCommand(command.parent) {
		entry, _ := p.source.commandEntry(p.source.canonicalEntries[id])
		active = grammarProfileApplies(p.selected, command.parent, entry.meta.profile)
	}
	p.commands[id] = active
	return active
}

func (p *inspectionModelSelection) applies(owner CommandID, profile GrammarProfileID) bool {
	return p.commands[owner] && grammarProfileApplies(p.selected, owner, profile)
}

func (p *inspectionModelSelection) effectiveEntry(id CommandEntryID) bool {
	entry, ok := p.source.commandEntry(id)
	return ok && p.applies(entry.parent, entry.meta.profile) && p.commands[entry.target]
}

func (p *inspectionModelSelection) effectiveFlag(id FlagID) bool {
	flag, ok := p.source.flag(id)
	return ok && p.applies(flag.command, flag.meta.profile)
}

func (p *inspectionModelSelection) effectiveForm(id ArgumentFormID) bool {
	form, ok := p.source.argumentForm(id)
	return ok && p.applies(form.command, form.meta.profile)
}

func (p *inspectionModelSelection) effectiveDefault(id CommandDefaultID) bool {
	i, ok := p.source.defaults[id]
	if !ok {
		return false
	}
	value := p.source.records.defaults[i]
	return p.applies(value.parent, value.meta.profile) && p.commands[value.target]
}

func (p *inspectionModelSelection) effectiveProvider(id CommandProviderID) bool {
	value, ok := p.source.provider(id)
	return ok && p.applies(value.parent, value.meta.profile)
}

func (p *inspectionModelSelection) effectivePolicy(id SignalPolicyID) bool {
	value, ok := p.model.SignalPolicy(id)
	return ok && p.applies(value.command, value.meta.profile)
}

func (p *inspectionModelSelection) effectiveValue(id ValueID) bool {
	_, effective := p.values[id]
	return effective
}
func (p *inspectionModelSelection) effectiveChild(id CommandID) bool { return p.commands[id] }
func (p *inspectionModelSelection) effectiveAction(id ActionEntryID) bool {
	value, ok := p.source.actionEntry(id)
	return ok && p.commands[value.parent]
}

func (p *inspectionModelSelection) selectEffectiveRecords() {
	p.result.CommandOrder = p.projector.order()
	if p.profiled {
		p.result.CommandOrder = filterRetained(p.result.CommandOrder, p.effectiveChild)
	}
	for _, id := range p.source.commandOrder {
		if p.commands[id] {
			p.includeCommand(id)
		}
	}
	for _, record := range p.source.records.commandEntries {
		id := record.meta.id
		if p.effectiveEntry(id) {
			p.includeEntry(id)
		}
	}
	for _, record := range p.source.records.actionEntries {
		id := record.meta.id
		if p.effectiveAction(id) {
			p.includeAction(id)
		}
	}
	for _, record := range p.source.records.defaults {
		id := record.meta.id
		if p.effectiveDefault(id) {
			p.includeDefault(id)
		}
	}
	for _, record := range p.source.records.providers {
		id := record.meta.id
		if p.effectiveProvider(id) {
			p.includeProvider(id)
		}
	}
	for _, record := range p.source.records.flags {
		id := record.meta.id
		if p.effectiveFlag(id) {
			p.includeFlag(id)
		}
	}
	for _, spelling := range p.source.records.flagSpellings {
		id := spelling.meta.id
		if p.effectiveFlag(spelling.flag) {
			p.includeSpelling(id)
		}
	}
	for _, record := range p.source.records.argumentForms {
		id := record.meta.id
		if p.effectiveForm(id) {
			p.includeForm(id)
		}
	}
	for _, term := range p.source.records.argumentTerms {
		id := term.meta.id
		if p.effectiveForm(term.form) {
			p.includeTerm(id)
		}
	}
	for _, record := range p.source.records.destinations {
		id := record.meta.id
		if p.effectiveValue(id) {
			p.includeValue(id)
		}
	}
	for _, input := range p.source.records.environmentInputs {
		id := input.meta.id
		if p.applies(input.command, input.meta.profile) {
			p.includeEnvironment(id)
		}
	}
	for _, policy := range p.source.records.signalPolicies {
		id := policy.meta.id
		if p.effectivePolicy(id) {
			p.includePolicy(id)
		}
	}
	for _, endpoint := range p.source.records.signalEndpoints {
		id := endpoint.meta.id
		if !p.commands[endpoint.command] {
			continue
		}
		if !p.profiled {
			p.includeEndpoint(id)
			continue
		}
		policies := p.source.endpointPolicies[id]
		if len(policies) == 0 {
			p.includeEndpoint(id)
			continue
		}
		if slices.ContainsFunc(policies, p.effectivePolicy) {
			p.includeEndpoint(id)
		}
	}
}

func (p *inspectionModelSelection) includeCommand(id CommandID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.Commands[id]; exists {
		return
	}
	_, ok := p.source.command(id)
	if !ok {
		return
	}
	command, err := p.projector.command(id)
	if err != nil {
		p.err = err
		return
	}
	command = p.projector.link(command)
	if p.profiled && p.commands[id] {
		command.Children = filterRetained(command.Children, p.effectiveChild)
		command.CommandEntries = filterRetained(command.CommandEntries, p.effectiveEntry)
		command.ActionEntries = filterRetained(command.ActionEntries, p.effectiveAction)
		command.CommandDefaults = filterRetained(command.CommandDefaults, p.effectiveDefault)
		command.CommandProviders = filterRetained(command.CommandProviders, p.effectiveProvider)
		command.Flags = filterRetained(command.Flags, p.effectiveFlag)
		command.ArgumentForms = filterRetained(command.ArgumentForms, p.effectiveForm)
		command.Values = filterRetained(command.Values, p.effectiveValue)
		command.Facts = filterRetained(command.Facts, p.effectiveValue)
		command.SignalPolicies = filterRetained(command.SignalPolicies, p.effectivePolicy)
		conditionApplies := func(item ConditionSchema) bool { return p.applies(id, item.Profile) }
		ruleApplies := func(item RuleSchema) bool { return p.applies(id, item.Profile) }
		advisoryApplies := func(item AdvisoryReference) bool { return p.applies(id, item.Profile) }
		command.Conditions = filterRetained(command.Conditions, conditionApplies)
		command.Rules = filterRetained(command.Rules, ruleApplies)
		command.Advisories = filterRetained(command.Advisories, advisoryApplies)
		// Notice suppression locators name original slots even when a branch
		// is inactive. The full positional collection is a closure root.
	} else if p.profiled {
		// A support-only command names a canonical relationship, not an
		// effective declaration body.
		command.Children, command.CommandEntries, command.ActionEntries = nil, nil, nil
		command.CommandDefaults, command.CommandProviders = nil, nil
		command.Flags, command.ArgumentForms, command.Values, command.Facts = nil, nil, nil, nil
		command.Conditions, command.Rules, command.Advisories = nil, nil, nil
		command.NoticeSuppressions, command.SignalPolicies = nil, nil
	}
	if profile := p.selected[id]; profile.present() {
		dialect, ok := p.source.grammar.ProfileDialect(profile)
		if !ok {
			p.err = errInvalidModelTopology
			return
		}
		public, err := dialect.project()
		if err != nil {
			p.err = err
			return
		}
		command.Dialect = &public
	}
	available := (id == p.source.root || referenceAvailable(command.LifecycleState)) && p.commands[id]
	visible := p.projector.recordCommandVisible(id)
	p.result.Commands[id] = inspectCommandRecord(command, p.selected[id], available, visible)
	p.includeCommand(command.Parent)
	p.includeEntry(command.CanonicalEntry)
	p.includeValues(command.Access.Values)
	p.includeValues(command.Access.OptionalValues)
	p.includeValues(command.Access.ValueStates)
	if command.Profiles != nil {
		p.includeValue(command.Profiles.Selector)
	}
	for _, condition := range command.Conditions {
		p.includeDeclaration(condition.Target)
		p.includeCondition(&condition.Expression)
	}
	for _, rule := range command.Rules {
		p.includeValues(rule.Subjects)
		p.includeValues(rule.Dependencies)
		p.includeCondition(rule.Activation)
	}
	for _, advisory := range command.Advisories {
		p.includeValues(advisory.Subjects)
		p.includeValues(advisory.Dependencies)
		p.includeCondition(advisory.Activation)
	}
	for _, suppression := range command.NoticeSuppressions {
		p.includeCondition(&suppression.Condition)
	}
}

func (p *inspectionModelSelection) includeCondition(condition *ConditionExpression) {
	if condition == nil {
		return
	}
	p.includeValue(condition.Destination)
	for i := range condition.Children {
		p.includeCondition(&condition.Children[i])
	}
}

func (p *inspectionModelSelection) includeValues(ids []ValueID) {
	for _, id := range ids {
		p.includeValue(id)
	}
}

func (p *inspectionModelSelection) includeValue(id ValueID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.Values[id]; exists {
		return
	}
	record, ok := p.source.destination(id)
	if !ok {
		return
	}
	value, fact, isFact, err := p.projector.destination(record)
	if err != nil {
		p.err = err
		return
	}
	effective := p.effectiveValue(id)
	p.result.Values[id] = inspectValueRecord(id, value, !effective)
	p.includeCommand(value.Command)
	if isFact {
		p.result.Facts[id] = inspectFactRecord(fact)
		p.includeValues(fact.Dependencies)
	}
	if effective {
		p.includeValues(value.Dependencies)
	}
}

func (p *inspectionModelSelection) includeReplacement(replacement *DeclarationReplacement) {
	if replacement != nil {
		p.includeDeclaration(replacement.Target)
	}
}

func (p *inspectionModelSelection) includeDeclaration(id DeclarationIdentity) {
	switch id.Kind {
	case DeclarationKindUnknown, DeclarationKindValueDomainEntry:
		// Domain entry relationships are finalized after materialization.
	case DeclarationKindCommand:
		p.includeCommand(id.Command)
	case DeclarationKindCommandEntry:
		p.includeEntry(id.CommandEntry)
	case DeclarationKindActionEntry:
		p.includeAction(id.ActionEntry)
	case DeclarationKindFlag:
		p.includeFlag(id.Flag)
	case DeclarationKindFlagSpelling:
		p.includeSpelling(id.FlagSpelling)
	case DeclarationKindArgumentForm:
		p.includeForm(id.ArgumentForm)
	case DeclarationKindArgumentTerm:
		p.includeTerm(id.ArgumentTerm)
	case DeclarationKindEnvironmentInput:
		p.includeEnvironment(id.EnvironmentInput)
	}
}

func (p *inspectionModelSelection) includeEntry(id CommandEntryID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.CommandEntries[id]; exists {
		return
	}
	record, ok := p.source.commandEntry(id)
	if !ok {
		return
	}
	value, err := p.projector.entry(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveEntry(id) {
		value.Available, value.Visible = false, false
	}
	p.result.CommandEntries[id] = inspectCommandEntryRecord(value)
	p.includeCommand(value.Parent)
	for _, target := range value.TargetPath {
		p.includeCommand(target)
	}
	for _, item := range value.Defaults {
		p.includeValue(item.Destination)
	}
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeAction(id ActionEntryID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.ActionEntries[id]; exists {
		return
	}
	record, ok := p.source.actionEntry(id)
	if !ok {
		return
	}
	value, err := p.projector.action(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveAction(id) {
		value.Available, value.Visible = false, false
	}
	p.result.ActionEntries[id] = inspectActionEntryRecord(value)
	p.includeCommand(value.Parent)
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeDefault(id CommandDefaultID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.CommandDefaults[id]; exists {
		return
	}
	index, exists := p.source.defaults[id]
	if !exists {
		return
	}
	record := p.source.records.defaults[index]
	value, err := p.projector.defaultEntry(record)
	if err != nil {
		p.err = err
		return
	}
	p.result.CommandDefaults[id] = inspectDefaultRecord(value)
	p.includeCommand(value.Parent)
	p.includeCommand(value.Target)
	p.includeCondition(value.Condition)
}

func (p *inspectionModelSelection) includeProvider(id CommandProviderID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.CommandProviders[id]; exists {
		return
	}
	record, ok := p.source.provider(id)
	if !ok {
		return
	}
	value := projectProviderReference(record)
	p.result.CommandProviders[id] = inspectProviderRecord(value)
	p.includeCommand(value.Parent)
	p.includeValues(value.Dependencies)
}

func (p *inspectionModelSelection) includeFlag(id FlagID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.Flags[id]; exists {
		return
	}
	record, ok := p.source.flag(id)
	if !ok {
		return
	}
	value, err := p.projector.flag(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveFlag(id) {
		value.Available, value.Visible = false, false
	}
	p.result.Flags[id] = inspectFlagRecord(value)
	p.includeCommand(value.Command)
	p.includeValue(value.Destination)
	p.includeValues(value.Completion.Dependencies)
	for _, spelling := range value.Spellings {
		p.includeSpelling(spelling)
	}
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeSpelling(id FlagSpellingID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.FlagSpellings[id]; exists {
		return
	}
	record, ok := p.source.flagSpelling(id)
	if !ok {
		return
	}
	value, err := p.projector.spelling(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveFlag(value.Flag) {
		value.Available, value.Visible = false, false
	}
	flag, _ := p.source.flag(value.Flag)
	p.result.FlagSpellings[id] = inspectSpellingRecord(value, flag.presentation.hidden)
	p.includeFlag(value.Flag)
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeForm(id ArgumentFormID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.ArgumentForms[id]; exists {
		return
	}
	record, ok := p.source.argumentForm(id)
	if !ok {
		return
	}
	value, err := p.projector.form(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveForm(id) {
		value.Available, value.Visible = false, false
	}
	p.result.ArgumentForms[id] = inspectFormRecord(value)
	p.includeCommand(value.Command)
	for _, term := range value.Terms {
		p.includeTerm(term)
	}
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeTerm(id ArgumentTermID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.ArgumentTerms[id]; exists {
		return
	}
	record, ok := p.source.argumentTerm(id)
	if !ok {
		return
	}
	value, err := p.projector.term(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectiveForm(value.Form) {
		value.Available, value.Visible = false, false
	}
	p.result.ArgumentTerms[id] = inspectTermRecord(value)
	p.includeForm(value.Form)
	p.includeValue(value.Destination)
	p.includeValues(value.Completion.Dependencies)
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includeEnvironment(id EnvironmentInputID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.EnvironmentInputs[id]; exists {
		return
	}
	record, ok := p.source.environmentInput(id)
	if !ok {
		return
	}
	value, err := p.projector.environment(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.applies(value.Command, value.Profile) {
		value.Available = false
	}
	p.result.EnvironmentInputs[id] = inspectEnvironmentRecord(value)
	p.includeCommand(value.Command)
	p.includeValue(value.Destination)
	p.includeReplacement(value.Replacement)
}

func (p *inspectionModelSelection) includePolicy(id SignalPolicyID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.SignalPolicies[id]; exists {
		return
	}
	record, ok := p.model.SignalPolicy(id)
	if !ok {
		return
	}
	value, err := p.projector.policy(record)
	if err != nil {
		p.err = err
		return
	}
	if !p.effectivePolicy(id) {
		value.Available, value.Visible = false, false
	}
	p.result.SignalPolicies[id] = inspectSignalPolicyRecord(value)
	p.includeCommand(value.Command)
	p.includeCondition(value.Activation)
	for _, action := range value.Actions {
		p.includeEndpoint(action.EndpointID)
		p.includeValue(action.SignalValueID)
		p.includeValue(action.DelayValueID)
	}
}

func (p *inspectionModelSelection) includeEndpoint(id SignalEndpointID) {
	if p.err != nil {
		return
	}
	if _, exists := p.result.SignalEndpoints[id]; exists {
		return
	}
	record, ok := p.model.SignalEndpoint(id)
	if !ok {
		return
	}
	value := p.projector.endpoint(record)
	if p.profiled {
		value.Policies = filterRetained(value.Policies, p.effectivePolicy)
	}
	p.result.SignalEndpoints[id] = inspectSignalEndpointRecord(value)
	p.includeCommand(value.Command)
	for _, policy := range value.Policies {
		p.includePolicy(policy)
	}
}

func (p *inspectionModelSelection) selectDomains() {
	// Candidate and diagnostic subjects can require an otherwise inactive
	// domain entry at the final closure boundary. Preserve those individual
	// entry projections until that boundary, without a Reference catalog.
	owners := domainEntryPresentationOwners(p.source.records.valueDomains)
	for _, record := range p.source.records.domainEntries {
		entry, err := p.projector.domainEntry(record, owners)
		if err != nil {
			p.err = err
			return
		}
		p.result.ValueDomainEntries[entry.ID] = inspectDomainEntryRecord(entry)
	}
	for index, record := range p.source.records.valueDomains {
		domain := ValueDomainInspection{
			Outcome: ValueDomainOutcomeReady,
		}
		for _, use := range record.uses {
			if !p.profiled || p.effectiveValue(use.destination) {
				domain.Uses = append(domain.Uses, ValueDomainUse{
					Destination: use.destination,
					Kind:        use.kind,
				})
			}
		}
		if p.profiled && len(domain.Uses) == 0 {
			continue
		}
		for _, id := range record.entries() {
			if entry, ok := p.result.ValueDomainEntries[id]; ok && entry.Available {
				domain.Entries = append(domain.Entries, id)
			}
		}
		if dynamic, ok := record.DynamicDefinition(); ok {
			domain.InvocationScoped = true
			domain.Command = dynamic.owner
			domain.Dependencies = dependencyIDs(dynamic.dependencies)
			outcome, demanded := p.domains[index]
			domain.Outcome = inspectionDomainOutcome(outcome, demanded)
			if p.profiled {
				p.includeCommand(dynamic.owner)
				for _, dependency := range dynamic.dependencies {
					p.includeValue(dependency.destination)
				}
			}
		}
		p.result.ValueDomains[index] = domain
	}
}

func inspectionDomainOutcome(outcome dynamicDomainOutcome, demanded bool) ValueDomainOutcome {
	if !demanded {
		return ValueDomainOutcomeNotNeeded
	}
	switch outcome.status {
	case dynamicDomainOutcomeReady:
		return ValueDomainOutcomeReady
	case dynamicDomainOutcomeInvalid:
		return ValueDomainOutcomeInvalid
	case dynamicDomainOutcomeFailed:
		return ValueDomainOutcomeFailed
	case dynamicDomainOutcomeBlocked:
		return ValueDomainOutcomeBlocked
	case dynamicDomainOutcomeCanceled:
		return ValueDomainOutcomeCanceled
	default:
		return ValueDomainOutcomeUnknown
	}
}

// Committed grammar observations and diagnostic subjects also establish
// support roots, including rejected input that identifies an exact declaration.
func (p *inspectionModelSelection) includeGrammar(grammar *grammarResult) {
	if grammar == nil {
		return
	}
	for _, id := range grammar.Selection.Path {
		p.includeCommand(id)
	}
	p.includeAction(grammar.Selection.Action)
	for _, step := range grammar.Selection.Steps {
		p.includeEntry(step.Entry)
		p.includeDefault(step.Default)
	}
	for _, token := range grammar.Tokens {
		owner := token.Ownership
		p.includeCommand(owner.Command)
		p.includeEntry(owner.CommandEntry)
		p.includeAction(owner.ActionEntry)
		p.includeFlag(owner.Flag)
		p.includeSpelling(owner.FlagSpelling)
		p.includeForm(owner.ArgumentForm)
		p.includeTerm(owner.ArgumentTerm)
		p.includeValue(owner.Destination)
	}
	for _, issue := range grammar.Issues {
		p.includeCommand(issue.Command)
		p.includeTerm(issue.ArgumentTerm)
		target := publicStructuralConditionTarget(issue.ConditionTarget)
		p.includeDeclaration(target)
		for _, id := range issue.Entries {
			p.includeEntry(id)
		}
		for _, id := range issue.Actions {
			p.includeAction(id)
		}
		for _, id := range issue.Flags {
			p.includeSpelling(id)
		}
		for _, id := range issue.FlagDeclarations {
			p.includeFlag(id)
		}
		for _, id := range issue.Forms {
			p.includeForm(id)
		}
		for _, id := range issue.Defaults {
			p.includeDefault(id)
		}
	}
}
