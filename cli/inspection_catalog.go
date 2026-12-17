package cli

import (
	"cmp"
	"errors"
	"slices"
)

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

// takeReferenceSlice transfers an exclusively owned projection slice. The
// source is temporary, and the historical nil representation is preserved.
func takeReferenceSlice[T any](source []T) []T {
	if len(source) == 0 {
		return nil
	}
	return source
}

// inspectionCatalog selects from accepted identities and projects each
// retained record into its operation-owned detached Inspection.
func (op *invocation) inspectionCatalog(locale Locale, grammar *grammarResult) (Inspection, bool, error) {
	options := ReferenceOptions{
		Locale:     locale,
		Visibility: ReferenceVisibilityAll,
		Order:      ReferenceOrderDeclaration,
	}
	state, err := op.referenceProjection(options)
	if err != nil {
		return Inspection{}, false, err
	}
	// Catalog relationship membership is inclusive, but record visibility uses
	// the same ordinary presentation policy as public Reference.
	state.records = commandVisibility{
		policy: ReferenceVisibilityPublic,
		known:  make(map[CommandID]bool, len(state.source.records.commands)),
	}
	// This catalog is private to Inspection, which has no Help groups.
	state.includeHelp = false
	outcomes := op.analysis.domains.outcomes()
	return selectInspectionModel(&state, op.analysis.model, grammar, outcomes)
}

func inspectCommandRecord(value CommandReference, profile GrammarProfileID, available, visible bool) CommandInspection {
	conditions := make([]ConditionInspection, len(value.Conditions))
	for i, condition := range value.Conditions {
		expression := cloneConditionExpressionValue(condition.Expression)
		conditions[i] = ConditionInspection{
			Outcome:      EvaluationOutcomeUnknown,
			Target:       condition.Target,
			Effect:       condition.Effect,
			Expression:   expression,
			Reachability: condition.Reachability,
			Sensitive:    condition.Expression.Sensitive,
			Profile:      condition.Profile,
		}
	}
	rules := make([]RuleInspection, len(value.Rules))
	for i, rule := range value.Rules {
		operands := cloneValueOperands(rule.Operands)
		activation := cloneConditionExpression(rule.Activation)
		rules[i] = RuleInspection{
			ID:                rule.ID,
			DeclarationIndex:  rule.DeclarationIndex,
			Profile:           rule.Profile,
			Kind:              rule.Kind,
			Code:              rule.Code,
			Outcome:           EvaluationOutcomeUnknown,
			Subjects:          append([]ValueID(nil), rule.Subjects...),
			Dependencies:      append([]ValueID(nil), rule.Dependencies...),
			Operands:          operands,
			Pattern:           rule.Pattern,
			Count:             rule.Count,
			Activation:        activation,
			ActivationOutcome: EvaluationOutcomeUnknown,
			Reachability:      rule.Reachability,
			Sensitive:         rule.Sensitive,
		}
	}
	advisories := make([]AdvisoryInspection, len(value.Advisories))
	for i, advisory := range value.Advisories {
		activation := cloneConditionExpression(advisory.Activation)
		advisories[i] = AdvisoryInspection{
			Advisory:          advisory.Advisory,
			Command:           advisory.Command,
			Origin:            advisory.Origin,
			DeclarationIndex:  advisory.DeclarationIndex,
			Profile:           advisory.Profile,
			Kind:              advisory.Kind,
			Outcome:           AdvisoryOutcomeNotEvaluated,
			Activation:        activation,
			ActivationOutcome: EvaluationOutcomeUnknown,
			Reachability:      advisory.Reachability,
			Subjects:          append([]ValueID(nil), advisory.Subjects...),
			MessageArguments:  append([]AdvisoryMessageArgument(nil), advisory.MessageArguments...),
			Dependencies:      append([]ValueID(nil), advisory.Dependencies...),
		}
	}
	suppressions := make([]NoticeSuppressionInspection, len(value.NoticeSuppressions))
	for i, suppression := range value.NoticeSuppressions {
		condition := cloneConditionExpressionValue(suppression.Condition)
		suppressions[i] = NoticeSuppressionInspection{
			Command:          suppression.Command,
			Origin:           suppression.Origin,
			DeclarationIndex: suppression.DeclarationIndex,
			Profile:          suppression.Profile,
			Match:            suppression.Match,
			Condition:        condition,
			ConditionOutcome: EvaluationOutcomeUnknown,
			Reachability:     suppression.Reachability,
		}
	}
	children := takeReferenceSlice(value.Children)
	namespaceCompleteness := namespaceStateForReference(value)
	path := takeReferenceSlice(value.Path)
	examples := takeReferenceSlice(value.Examples)
	commandAccess := cloneExecutionAccess(value.Access)
	commandDialect := cloneCommandDialect(value.Dialect)
	commandEntries := takeReferenceSlice(value.CommandEntries)
	actionEntries := takeReferenceSlice(value.ActionEntries)
	commandDefaults := takeReferenceSlice(value.CommandDefaults)
	commandProviders := takeReferenceSlice(value.CommandProviders)
	flags := takeReferenceSlice(value.Flags)
	facts := takeReferenceSlice(value.Facts)
	argumentForms := takeReferenceSlice(value.ArgumentForms)
	values := takeReferenceSlice(value.Values)
	signalPolicies := takeReferenceSlice(value.SignalPolicies)
	command := CommandInspection{
		ID:                    value.ID,
		Profile:               profile,
		CanonicalEntry:        value.CanonicalEntry,
		Parent:                value.Parent,
		Children:              children,
		NamespaceCompleteness: namespaceCompleteness,
		Origin:                value.Origin,
		Name:                  value.Name,
		Path:                  path,
		Description:           value.Description,
		Examples:              examples,
		Hidden:                value.Hidden,
		Available:             available,
		Visible:               available && visible,
		Runnable:              value.Runnable,
		RequiresSubcommand:    value.RequiresSubcommand,
		Access:                commandAccess,
		LifecycleState:        value.LifecycleState,
		Dialect:               commandDialect,
		CommandEntries:        commandEntries,
		ActionEntries:         actionEntries,
		CommandDefaults:       commandDefaults,
		CommandProviders:      commandProviders,
		Flags:                 flags,
		Facts:                 facts,
		ArgumentForms:         argumentForms,
		Values:                values,
		Conditions:            conditions,
		Rules:                 rules,
		Advisories:            advisories,
		NoticeSuppressions:    suppressions,
		SignalPolicies:        signalPolicies,
	}
	if value.Profiles != nil {
		command.ProfileSelector = value.Profiles.Selector
	}
	return command
}

func inspectCommandEntryRecord(value CommandEntryReference) CommandEntryInspection {
	defaults := make([]CommandShortcutDefaultInspection, len(value.Defaults))
	for i, item := range value.Defaults {
		defaultValue := cloneValueDefault(item.Value)
		defaultValues := takeReferenceSlice(item.Values)
		defaults[i] = CommandShortcutDefaultInspection{
			Destination: item.Destination,
			Value:       defaultValue,
			Spelling:    item.Spelling,
			Values:      defaultValues,
			Active:      value.Available,
		}
	}
	targetPath := takeReferenceSlice(value.TargetPath)
	examples := takeReferenceSlice(value.Examples)
	args := takeReferenceSlice(value.Args)
	appendArgs := takeReferenceSlice(value.AppendArgs)
	replacement := cloneReplacement(value.Replacement)
	entry := CommandEntryInspection{
		ID:               value.ID,
		Parent:           value.Parent,
		Kind:             value.Kind,
		Origin:           value.Origin,
		DeclarationIndex: value.DeclarationIndex,
		Profile:          value.Profile,
		Name:             value.Name,
		TargetPath:       targetPath,
		Description:      value.Description,
		Examples:         examples,
		Args:             args,
		AppendArgs:       appendArgs,
		Defaults:         defaults,
		Hidden:           value.Hidden,
		Available:        value.Available,
		Visible:          value.Visible,
		Release:          value.Release,
		LifecycleState:   value.LifecycleState,
		Replacement:      replacement,
	}
	return entry
}

func inspectActionEntryRecord(value ActionEntryReference) ActionEntryInspection {
	replacement := cloneReplacement(value.Replacement)
	entry := ActionEntryInspection{
		ID:               value.ID,
		Parent:           value.Parent,
		Kind:             value.Kind,
		Action:           value.Action,
		Origin:           value.Origin,
		DeclarationIndex: value.DeclarationIndex,
		Long:             value.Long,
		Short:            value.Short,
		Literal:          value.Literal,
		Name:             value.Name,
		Placement:        value.Placement,
		Description:      value.Description,
		Hidden:           value.Hidden,
		Available:        value.Available,
		Visible:          value.Visible,
		Release:          value.Release,
		LifecycleState:   value.LifecycleState,
		Replacement:      replacement,
	}
	return entry
}

func inspectDefaultRecord(value CommandDefaultReference) CommandDefaultInspection {
	condition := cloneConditionExpression(value.Condition)
	selection := CommandDefaultInspection{
		ID:               value.ID,
		Parent:           value.Parent,
		Target:           value.Target,
		Origin:           value.Origin,
		DeclarationIndex: value.DeclarationIndex,
		Profile:          value.Profile,
		Condition:        condition,
		ConditionOutcome: EvaluationOutcomeUnknown,
		Reachability:     value.Reachability,
	}
	return selection
}

func inspectProviderRecord(value CommandProviderReference) CommandProviderInspection {
	dependencies := takeReferenceSlice(value.Dependencies)
	provider := CommandProviderInspection{
		Discovery: value.Discovery,

		ID:               value.ID,
		Parent:           value.Parent,
		DeclarationIndex: value.DeclarationIndex,
		Profile:          value.Profile,
		Dependencies:     dependencies,
		Outcome:          CommandProviderOutcomeNotNeeded,
	}
	return provider
}

func inspectFlagRecord(value FlagReference) FlagInspection {
	spellings := takeReferenceSlice(value.Spellings)
	replacement := cloneReplacement(value.Replacement)
	flag := FlagInspection{
		ID:                  value.ID,
		Command:             value.Command,
		Origin:              value.Origin,
		Profile:             value.Profile,
		Destination:         value.Destination,
		Spellings:           spellings,
		ValueName:           value.ValueName,
		Description:         value.Description,
		Type:                value.Type,
		Occurrences:         value.Occurrences,
		ValuesPerOccurrence: value.ValuesPerOccurrence,
		Placement:           value.Placement,
		Required:            value.Required,
		Hidden:              value.Hidden,
		Sensitive:           value.Sensitive,
		LocaleSelector:      value.LocaleSelector,
		Completion:          value.Completion,
		Available:           value.Available,
		Visible:             value.Visible,
		Release:             value.Release,
		LifecycleState:      value.LifecycleState,
		Replacement:         replacement,
	}
	return flag
}

func inspectSpellingRecord(value FlagSpellingReference, flagHidden bool) FlagSpellingInspection {
	replacement := cloneReplacement(value.Replacement)
	spelling := FlagSpellingInspection{
		ShadowInherited: value.ShadowInherited,

		ID:             value.ID,
		Flag:           value.Flag,
		Origin:         value.Origin,
		Spelling:       value.Spelling,
		Hidden:         value.Hidden,
		Available:      value.Available,
		Visible:        value.Visible && !flagHidden && !value.Hidden,
		Release:        value.Release,
		LifecycleState: value.LifecycleState,
		Replacement:    replacement,
	}
	return spelling
}

func inspectFormRecord(value ArgumentFormReference) ArgumentFormInspection {
	terms := takeReferenceSlice(value.Terms)
	replacement := cloneReplacement(value.Replacement)
	form := ArgumentFormInspection{
		ID:             value.ID,
		Command:        value.Command,
		Origin:         value.Origin,
		Profile:        value.Profile,
		Terms:          terms,
		Outcome:        ArgumentFormOutcomeNoMatch,
		Available:      value.Available,
		Visible:        value.Visible,
		Release:        value.Release,
		LifecycleState: value.LifecycleState,
		Replacement:    replacement,
		Reachability:   value.Reachability,
	}
	return form
}

func inspectTermRecord(value ArgumentTermReference) ArgumentTermInspection {
	tokenLanguage := cloneTokenLanguageSyntax(value.TokenLanguage)
	replacement := cloneReplacement(value.Replacement)
	term := ArgumentTermInspection{
		Delegated:         value.Delegated,
		PreferSubcommands: value.PreferSubcommands,
		WrapperHelp:       value.WrapperHelp,
		WrapperSpellings:  takeReferenceSlice(value.WrapperSpellings),

		ID:              value.ID,
		Form:            value.Form,
		Origin:          value.Origin,
		Kind:            value.Kind,
		Destination:     value.Destination,
		Name:            value.Name,
		Literal:         value.Literal,
		Description:     value.Description,
		Type:            value.Type,
		Count:           value.Count,
		Optional:        value.Optional,
		Greedy:          value.Greedy,
		Minimal:         value.Minimal,
		EndOfOptions:    value.EndOfOptions,
		Hidden:          value.Hidden,
		Sensitive:       value.Sensitive,
		SourceSensitive: value.SourceSensitive,
		HyphenValues:    value.HyphenValues,
		TokenLanguage:   tokenLanguage,
		Completion:      value.Completion,
		Available:       value.Available,
		Visible:         value.Visible,
		Release:         value.Release,
		LifecycleState:  value.LifecycleState,
		Replacement:     replacement,
	}
	return term
}

func inspectFactRecord(value FactReference) FactInspection {
	dependencies := takeReferenceSlice(value.Dependencies)
	fact := FactInspection{
		ID:                value.ID,
		HasResolver:       value.HasResolver,
		ResolverSensitive: value.ResolverSensitive,
		Dependencies:      dependencies,
	}
	return fact
}

func inspectEnvironmentRecord(value EnvironmentInputReference) EnvironmentInputInspection {
	return EnvironmentInputInspection(value)
}

func inspectDomainEntryRecord(value ValueDomainEntryReference) ValueDomainEntryInspection {
	replacement := cloneReplacement(value.Replacement)
	entry := ValueDomainEntryInspection{
		ID:             value.ID,
		Kind:           value.Kind,
		Origin:         value.Origin,
		Name:           value.Name,
		Canonical:      value.Canonical,
		Description:    value.Description,
		Hidden:         value.Hidden,
		Available:      value.Available,
		Visible:        value.Visible && !value.Hidden,
		Release:        value.Release,
		LifecycleState: value.LifecycleState,
		Replacement:    replacement,
	}
	return entry
}

func inspectSignalPolicyRecord(value SignalPolicyReference) SignalPolicyInspection {
	return signalPolicyInspectionFromReference(value)
}

func inspectSignalEndpointRecord(value SignalEndpoint) SignalEndpointInspection {
	endpoint := SignalEndpointInspection{
		SignalEndpoint: value,
		Status:         SignalEndpointStatusUnknown,
	}
	return endpoint
}

func newInspectionCatalog(release string, domainCount int) Inspection {
	result := Inspection{
		EvaluatedRelease:   release,
		Commands:           make(map[CommandID]CommandInspection),
		CommandEntries:     make(map[CommandEntryID]CommandEntryInspection),
		ActionEntries:      make(map[ActionEntryID]ActionEntryInspection),
		CommandDefaults:    make(map[CommandDefaultID]CommandDefaultInspection),
		CommandProviders:   make(map[CommandProviderID]CommandProviderInspection),
		Flags:              make(map[FlagID]FlagInspection),
		FlagSpellings:      make(map[FlagSpellingID]FlagSpellingInspection),
		ArgumentForms:      make(map[ArgumentFormID]ArgumentFormInspection),
		ArgumentTerms:      make(map[ArgumentTermID]ArgumentTermInspection),
		Facts:              make(map[ValueID]FactInspection),
		EnvironmentInputs:  make(map[EnvironmentInputID]EnvironmentInputInspection),
		ValueDomains:       make([]ValueDomainInspection, domainCount),
		ValueDomainEntries: make(map[ValueDomainEntryID]ValueDomainEntryInspection),
		Values:             make(map[ValueID]ValueInspection),
		ValueCandidates:    make(map[ValueCandidateID]ValueCandidateInspection),
		SignalPolicies:     make(map[SignalPolicyID]SignalPolicyInspection),
		SignalEndpoints:    make(map[SignalEndpointID]SignalEndpointInspection),
	}
	return result
}

func (s commandSelection) public() CommandSelection {
	path := slices.Clone(s.Path)
	result := CommandSelection{
		Root:     s.Root,
		Selected: s.Selected,
		Path:     path,
		Steps:    make([]CommandSelectionStep, len(s.Steps)),
	}
	for i, step := range s.Steps {
		commands := slices.Clone(step.Commands)
		projected := CommandSelectionStep{
			Input:    step.Input,
			Commands: commands,
		}
		if step.Default.present() {
			projected.Kind = CommandSelectionStepDefault
			projected.Default = step.Default
		} else {
			projected.Kind = CommandSelectionStepEntry
			projected.Entry = step.Entry
		}
		result.Steps[i] = projected
	}
	return result
}

func grammarHasActionConflict(grammar grammarResult) bool {
	for _, issue := range grammar.Issues {
		if issue.Kind == grammarIssueActionConflict {
			return true
		}
	}
	return false
}

func projectGrammarActionSelection(grammar grammarResult, catalog *Inspection) InvocationActionSelection {
	if grammarHasActionConflict(grammar) {
		return InvocationActionSelection{}
	}
	if !grammar.Selection.ActionSelected() {
		if !grammar.ActionRecognitionClosed {
			return InvocationActionSelection{}
		}
		if len(grammar.IncompleteNamespaces) != 0 {
			return InvocationActionSelection{}
		}
		selection := InvocationActionSelection{
			Selected: InvocationActionRun,
		}
		return selection
	}
	if !grammar.Selection.Action.present() {
		trigger := InvocationActionTriggerUnknown
		switch grammar.Selection.ActionTrigger {
		case actionTriggerEmpty:
			trigger = InvocationActionTriggerEmpty
		case actionTriggerStructural:
			trigger = InvocationActionTriggerStructural
		case actionTriggerNone:
		}
		selection := InvocationActionSelection{
			Selected: InvocationActionHelp,
			Trigger:  trigger,
		}
		return selection
	}
	entryID := grammar.Selection.Action
	entry, ok := catalog.ActionEntries[entryID]
	if !ok {
		return InvocationActionSelection{}
	}
	trigger := InvocationActionTriggerEntry
	var input InputOriginID
	for _, token := range grammar.Tokens {
		if token.Ownership.ActionEntry == grammar.Selection.Action {
			input = token.Origin
			if entry.Kind == ActionEntryCommand {
				trigger = InvocationActionTriggerCommand
			}
			break
		}
	}
	selection := InvocationActionSelection{
		Selected: entry.Action,
		Trigger:  trigger,
		Entry:    entryID,
		Input:    input,
	}

	return selection
}

func (op *invocation) sources() map[InputSourceID]InputSource {
	records := op.Sources()
	result := make(map[InputSourceID]InputSource, len(records))
	for _, source := range records {
		id := source.id
		kind := source.Kind()
		revision := source.Revision()
		key := source.Key()
		location := source.Location()
		commandShortcut := source.CommandShortcut()
		result[id] = InputSource{
			ID:   id,
			Kind: kind,
			Revision: InputRevision{
				value: revision,
			},
			Key:             key,
			Location:        location,
			Sensitive:       source.sensitive,
			CommandShortcut: commandShortcut,
		}
	}
	return result
}

func (op *invocation) origins() map[InputOriginID]InputOrigin {
	records := op.Origins()
	result := make(map[InputOriginID]InputOrigin, len(records))
	for _, origin := range records {
		span := origin.span
		parentIDs := origin.parents
		parents := make([]InputOriginID, len(parentIDs))
		copy(parents, parentIDs)
		id := origin.id
		result[id] = InputOrigin{
			ID: id,
			Span: InputSpan{
				Source: span.Source,
				Entry:  span.Entry,
				Start: InputPosition{
					Offset: span.Start,
				},
				End: InputPosition{
					Offset: span.End,
				},
			},
			Parents:   parents,
			Sensitive: origin.sensitive,
		}
	}
	return result
}

func projectGrammarTokens(operation *invocation, grammar grammarResult, catalog *Inspection) []TokenInspection {
	includes := operation.ResponseIncludes()
	compareIncludes := func(left, right responseIncludeObservation) int {
		return cmp.Compare(left.BeforeArgument, right.BeforeArgument)
	}
	slices.SortStableFunc(includes, compareIncludes)
	result := make([]TokenInspection, 0, len(grammar.Tokens)+len(includes))
	var includeIndex int
	grammarModel, _ := operation.analysis.model.EffectiveGrammar()
	appendIncludes := func(before int) {
		for includeIndex < len(includes) && includes[includeIndex].BeforeArgument <= before {
			include := includes[includeIndex]
			token := TokenInspection{
				Text:           include.Spelling,
				Origin:         include.Origin.id,
				Role:           TokenRoleResponseFile,
				DelegatedIndex: -1,
			}
			if operation.originSensitive(token.Origin) {
				token.Text = ""
				token.Redacted = true
			}
			result = append(result, token)
			includeIndex++
		}
	}
	// Rejection belongs to the established token observation, not to a
	// diagnostic that may be omitted by the publication allowance.
	rejections := make(map[int]DiagnosticCode)
	for _, issue := range grammar.Issues {
		index, present := issue.TokenIndex.value()
		if present && grammarIssueOwnsDiagnostic(issue) {
			if _, exists := rejections[index]; !exists {
				rejections[index] = grammarIssueDiagnosticCode(issue)
			}
		}
	}
	for _, token := range grammar.Tokens {
		appendIncludes(token.PhysicalIndex)
		sensitive := operation.originSensitive(token.Origin) || grammarTokenSensitive(token, grammar.Issues, operation.analysis.model, grammarModel)
		projected := projectGrammarToken(token, catalog, sensitive)
		if projected.Role == TokenRoleUnknown {
			projected.RejectionCode = rejections[token.PhysicalIndex]
		}
		result = append(result, projected)
	}
	appendIncludes(len(grammar.Ownership))
	return result
}

// grammarTokenSensitive uses the accepted lexical owner, not the effective
// resolved value: suppression and rejection do not declassify input.
func grammarTokenSensitive(token tokenObservation, issues []grammarIssue, model *model, grammar grammarView) bool {
	owner := token.Ownership
	destinationSensitive := func(id ValueID) bool {
		destination, ok := model.Destination(id)
		return ok && destination.sensitive
	}
	spellingSensitive := func(id FlagSpellingID) bool {
		spelling, ok := model.FlagSpelling(id)
		if !ok {
			return false
		}
		flag, ok := model.Flag(spelling.flag)
		if !ok {
			return false
		}
		if destinationSensitive(flag.destination) {
			return true
		}
		for _, accepted := range grammar.Flags(flag.command) {
			if accepted.id == spelling.flag {
				for _, syntax := range accepted.spellings {
					if syntax.id == id {
						return syntax.sensitive
					}
				}
			}
		}
		return false
	}
	termSensitive := func(id ArgumentTermID) bool {
		term, ok := model.ArgumentTerm(id)
		return ok && (term.sourceSensitive || destinationSensitive(term.destination))
	}
	if owner.ArgumentTerm.present() && termSensitive(owner.ArgumentTerm) {
		return true
	}
	if owner.Role == tokenRoleFlagValue || (owner.Role == tokenRoleFlag && (owner.Form == flagValueFormAssigned || owner.Form == flagValueFormJoined)) {
		if destinationSensitive(owner.Destination) || spellingSensitive(owner.FlagSpelling) {
			return true
		}
	}
	if owner.Role == tokenRoleUnowned {
		for _, issue := range issues {
			index, present := issue.TokenIndex.value()
			if !present || index != token.PhysicalIndex {
				continue
			}
			if issue.ArgumentTerm.present() && termSensitive(issue.ArgumentTerm) {
				return true
			}
			if slices.ContainsFunc(issue.Flags, spellingSensitive) ||
				slices.ContainsFunc(issue.Members, spellingSensitive) {
				return true
			}
		}
	}
	return false
}

func projectGrammarToken(token tokenObservation, catalog *Inspection, sensitive bool) TokenInspection {
	ownership := token.Ownership
	text := token.Text
	if sensitive {
		text = ""
	}
	role := publicTokenRole(ownership.Role)
	nameMatch := publicNameMatch(ownership.Match)
	valueForm := publicFlagValueForm(ownership.Form)
	item := TokenInspection{
		Text:            text,
		Redacted:        sensitive,
		Origin:          token.Origin,
		Role:            role,
		Command:         ownership.Command,
		Destination:     ownership.Destination,
		Match:           nameMatch,
		FlagValueForm:   valueForm,
		OccurrenceIndex: ownership.Occurrence,
		ElementIndex:    ownership.Element,
		DelegatedIndex:  -1,
	}
	if ownership.Flag.present() {
		item.Declaration = DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: ownership.Flag,
		}
	}
	if ownership.FlagSpelling.present() {
		spellingID := ownership.FlagSpelling
		item.Declaration = DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: spellingID,
		}
		if spelling, ok := catalog.FlagSpellings[spellingID]; ok {
			item.MatchedSpelling = spelling.Spelling.Text
		}
	}
	if ownership.CommandEntry.present() {
		item.Declaration = DeclarationIdentity{
			Kind:         DeclarationKindCommandEntry,
			CommandEntry: ownership.CommandEntry,
		}
	}
	if ownership.ActionEntry.present() {
		item.Declaration = DeclarationIdentity{
			Kind:        DeclarationKindActionEntry,
			ActionEntry: ownership.ActionEntry,
		}
	}
	if ownership.ArgumentTerm.present() {
		item.Declaration = DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: ownership.ArgumentTerm,
		}
	}
	return item
}

// finishInspectionDomainCatalog selects the catalog closure after dynamic
// materialization and observed candidates are known. Domain slots retain their
// model coordinates until this final projection, never during materialization.
func finishInspectionDomainCatalog(result *Inspection) {
	entries := make(map[ValueDomainEntryID]struct{})
	for _, candidate := range result.ValueCandidates {
		if candidate.DomainEntry.present() {
			entries[candidate.DomainEntry] = struct{}{}
		}
		for _, component := range candidate.Elements {
			if component.DomainEntry.present() {
				entries[component.DomainEntry] = struct{}{}
			}
		}
		for _, item := range candidate.Entries {
			if item.Key.DomainEntry.present() {
				entries[item.Key.DomainEntry] = struct{}{}
			}
			if item.Value.DomainEntry.present() {
				entries[item.Value.DomainEntry] = struct{}{}
			}
		}
	}
	for _, diagnostic := range result.Diagnostics {
		if id := diagnostic.Declaration.ValueDomainEntry; id.present() {
			entries[id] = struct{}{}
		}
		if diagnostic.Replacement != nil && diagnostic.Replacement.Target.ValueDomainEntry.present() {
			entries[diagnostic.Replacement.Target.ValueDomainEntry] = struct{}{}
		}
	}
	for _, notice := range result.Notices {
		if id := notice.Declaration.ValueDomainEntry; id.present() {
			entries[id] = struct{}{}
		}
		if notice.Replacement != nil && notice.Replacement.Target.ValueDomainEntry.present() {
			entries[notice.Replacement.Target.ValueDomainEntry] = struct{}{}
		}
	}
	for index := range result.ValueDomains {
		domain := &result.ValueDomains[index]
		if len(domain.Uses) != 0 {
			for _, id := range domain.Entries {
				entries[id] = struct{}{}
			}
		}
	}
	unused := func(domain ValueDomainInspection) bool { return len(domain.Uses) == 0 }
	result.ValueDomains = slices.DeleteFunc(result.ValueDomains, unused)
	// Entry replacements and alias canonical links are support relationships,
	// not additional effective domain uses.
	pending := make([]ValueDomainEntryID, 0, len(entries))
	for id := range entries {
		pending = append(pending, id)
	}
	for index := 0; index < len(pending); index++ {
		entry := result.ValueDomainEntries[pending[index]]
		targets := []ValueDomainEntryID{entry.Canonical}
		if entry.Replacement != nil {
			targets = append(targets, entry.Replacement.Target.ValueDomainEntry)
		}
		for _, target := range targets {
			if !target.present() {
				continue
			}
			if _, present := entries[target]; !present {
				entries[target] = struct{}{}
				pending = append(pending, target)
			}
		}
	}
	for id := range result.ValueDomainEntries {
		if _, present := entries[id]; !present {
			delete(result.ValueDomainEntries, id)
		}
	}
}

func applyGrammarPresence(result *Inspection, grammar grammarResult) {
	for _, occurrence := range grammar.Occurrences {
		flag := occurrence.Flag
		if value, ok := result.Flags[flag]; ok {
			value.Present = true
			result.Flags[flag] = value
		}
		spelling := occurrence.Spelling
		if value, ok := result.FlagSpellings[spelling]; ok {
			value.Present = true
			result.FlagSpellings[spelling] = value
		}
	}
	for _, token := range grammar.Tokens {
		term := token.Ownership.ArgumentTerm
		if !term.present() {
			continue
		}
		id := term
		value := result.ArgumentTerms[id]
		value.Present = true
		value.InputOrigins = append(value.InputOrigins, token.Origin)
		result.ArgumentTerms[id] = value
	}
}

// applySelectedGrammarProfiles publishes the authoritative selected grammar-profile
// identity on each selected command. Unselected or unprofiled commands keep the zero
// GrammarProfileID; the value is never inferred from static Schema alternatives.
func applySelectedGrammarProfiles(result *Inspection, grammar grammarResult) {
	if len(grammar.SelectedProfiles) == 0 {
		return
	}
	for _, commandID := range grammar.Selection.Path {
		profile := grammar.SelectedProfiles[commandID]
		if !profile.present() {
			continue
		}
		command, ok := result.Commands[commandID]
		if !ok {
			continue
		}
		command.Profile = profile
		result.Commands[commandID] = command
	}
}

func applyDefaultCommandSelections(result *Inspection, grammar grammarResult) {
	for commandIDPrivate, selection := range grammar.DefaultSelections {
		id := commandIDPrivate
		command, ok := result.Commands[id]
		if !ok {
			continue
		}
		outcome := publicDefaultSelectionOutcome(selection.Status)
		candidates := slices.Clone(selection.Candidates)
		applicable := slices.Clone(selection.Applicable)
		blocked := slices.Clone(selection.Blocked)
		command.DefaultSelection = DefaultCommandSelection{
			Outcome:    outcome,
			Candidates: candidates,
			Applicable: applicable,
			Blocked:    blocked,
			Selected:   selection.Selected,
		}
		result.Commands[id] = command
	}
	for defaultIDPrivate, outcome := range grammar.DefaultConditions {
		id := defaultIDPrivate
		item, ok := result.CommandDefaults[id]
		if !ok {
			continue
		}
		item.ConditionOutcome = publicConditionOutcome(outcome)
		result.CommandDefaults[id] = item
	}
}

func publicDefaultSelectionOutcome(status defaultSelectionStatus) DefaultCommandSelectionOutcome {
	switch status {
	case defaultSelectionNotEvaluated:
		return DefaultCommandSelectionNotEvaluated
	case defaultSelectionNone:
		return DefaultCommandSelectionNone
	case defaultSelectionSelected:
		return DefaultCommandSelectionSelected
	case defaultSelectionAmbiguous:
		return DefaultCommandSelectionAmbiguous
	case defaultSelectionBlocked:
		return DefaultCommandSelectionBlocked
	default:
		return DefaultCommandSelectionUnknown
	}
}

func publicConditionOutcome(outcome conditionOutcome) EvaluationOutcome {
	switch outcome {
	case conditionOutcomeSatisfied:
		return EvaluationOutcomeSatisfied
	case conditionOutcomeUnsatisfied:
		return EvaluationOutcomeUnsatisfied
	case conditionOutcomeBlocked, conditionOutcomeUnsupported:
		return EvaluationOutcomeFailed
	default:
		return EvaluationOutcomeUnknown
	}
}

func applyArgumentFormSelection(result *Inspection, grammar grammarResult) {
	selected := grammar.Arguments.Form
	selectedID := selected
	selectedCommandID := grammar.Selection.Selected
	command := result.Commands[selectedCommandID]
	if !grammar.ArgumentFormAllocationReached {
		command.ArgumentFormSelection = ArgumentFormSelection{
			Outcome: ArgumentFormSelectionNotEvaluated,
		}
		result.Commands[selectedCommandID] = command
		return
	}
	if len(command.ArgumentForms) == 0 {
		command.ArgumentFormSelection = ArgumentFormSelection{
			Outcome: ArgumentFormSelectionNoForms,
		}
		result.Commands[selectedCommandID] = command
		return
	}

	var accepted, rejected, failed, blocked []ArgumentFormID
	for _, evaluation := range grammar.ArgumentForms {
		id := evaluation.Form
		observation, ok := result.ArgumentForms[id]
		if !ok {
			continue
		}
		switch evaluation.Status {
		case formNoMatch:
			observation.Outcome = ArgumentFormOutcomeNoMatch
		case formRejected, formAmbiguousAllocation:
			observation.Outcome = ArgumentFormOutcomeRejected
			rejected = append(rejected, evaluation.Form)
		case formAccepted:
			observation.Outcome = ArgumentFormOutcomeMatched
			accepted = append(accepted, evaluation.Form)
		case formBlocked:
			observation.Outcome = ArgumentFormOutcomeBlocked
			blocked = append(blocked, evaluation.Form)
		case formFailed:
			observation.Outcome = ArgumentFormOutcomeFailed
			failed = append(failed, evaluation.Form)
		case formUnknown:
		}
		result.ArgumentForms[id] = observation
	}
	if selected.present() {
		setArgumentFormOutcomes(result, []ArgumentFormID{selected}, ArgumentFormOutcomeSelected)
		command.ArgumentFormSelection = ArgumentFormSelection{
			Outcome:  ArgumentFormSelectionSelected,
			Selected: selectedID,
			Matches:  []ArgumentFormID{selectedID},
		}
		result.Commands[selectedCommandID] = command
		return
	}

	for _, issue := range grammar.Issues {
		if issue.Command.present() && issue.Command != grammar.Selection.Selected {
			continue
		}
		switch issue.Kind {
		case grammarIssueArgumentFormFailure:
			outcome := ArgumentFormSelectionFailed
			if len(failed) == 0 {
				if len(blocked) != 0 {
					outcome = ArgumentFormSelectionBlocked
				} else {
					failed = append(failed, issue.Forms...)
				}
			}
			blockedForms := slices.Clone(blocked)
			acceptedForms := slices.Clone(accepted)
			failedForms := slices.Clone(failed)
			command.ArgumentFormSelection = ArgumentFormSelection{
				Outcome: outcome,
				Blocked: blockedForms,
				Matches: acceptedForms,
				Failed:  failedForms,
			}
			result.Commands[selectedCommandID] = command
			return
		case grammarIssueAmbiguousArgumentForm:
			if len(accepted) == 0 {
				accepted = append(accepted, issue.Forms...)
				setArgumentFormOutcomes(result, issue.Forms, ArgumentFormOutcomeMatched)
			}
			acceptedForms := slices.Clone(accepted)
			command.ArgumentFormSelection = ArgumentFormSelection{
				Outcome: ArgumentFormSelectionAmbiguous,
				Matches: acceptedForms,
			}
			result.Commands[selectedCommandID] = command
			return
		case grammarIssueRejectedArgumentForm, grammarIssueAmbiguousFormAllocation:
			if len(rejected) == 0 {
				rejected = append(rejected, issue.Forms...)
			}
			rejectedForms := slices.Clone(rejected)
			command.ArgumentFormSelection = ArgumentFormSelection{
				Outcome: ArgumentFormSelectionRejected,
				Matches: rejectedForms,
			}
			result.Commands[selectedCommandID] = command
			return
		case grammarIssueNoArgumentForm:
			command.ArgumentFormSelection = ArgumentFormSelection{
				Outcome: ArgumentFormSelectionNoMatch,
			}
			result.Commands[selectedCommandID] = command
			return
		case grammarIssueNone,
			grammarIssueMissingDialect,
			grammarIssueAmbiguousName,
			grammarIssueBlockedExplicitEntry,
			grammarIssueAmbiguousFlag,
			grammarIssueMisplacedFlag,
			grammarIssueUnknownFlag,
			grammarIssueUnknownCommand,
			grammarIssueMissingFlagValue,
			grammarIssuePrematureFlagTerminator,
			grammarIssueTooManyFlagOccurrences,
			grammarIssueMissingFlagOccurrence,
			grammarIssueAmbiguousOwnership,
			grammarIssueUnexpectedInput,
			grammarIssueActionConflict,
			grammarIssueProfileSelection,
			grammarIssueUnavailableCommand,
			grammarIssueUnavailableFlag,
			grammarIssueUnavailableArgument,
			grammarIssueNotIntroducedCommand,
			grammarIssueNotIntroducedFlag,
			grammarIssueNotIntroducedArgument,
			grammarIssueRemovedCommand,
			grammarIssueRemovedFlag,
			grammarIssueRemovedArgument,
			grammarIssueConditionEvaluation,
			grammarIssueAmbiguousDefault,
			grammarIssueBlockedDefault:
		}
	}

	command.ArgumentFormSelection = ArgumentFormSelection{
		Outcome: ArgumentFormSelectionNotEvaluated,
	}
	result.Commands[selectedCommandID] = command
}

func setArgumentFormOutcomes(result *Inspection, forms []ArgumentFormID, status ArgumentFormOutcome) {
	for _, form := range forms {
		id := form
		if observation, ok := result.ArgumentForms[id]; ok {
			observation.Outcome = status
			result.ArgumentForms[id] = observation
		}
	}
}

func inspectionPostValueComplete(model *model, grammar grammarResult) bool {
	if len(grammar.Issues) != 0 {
		return true
	}
	for _, command := range grammar.Selection.Path {
		if _, ok := model.Command(command); !ok {
			return false
		}
	}
	return true
}

func projectStaticExecution(result *Inspection, model *model, selection commandSelection) {
	if selection.Action.present() {
		result.ExecutionAdmission.Status = ExecutionAdmissionNotApplicable
		return
	}
	record, ok := model.Command(selection.Selected)
	if !ok {
		return
	}
	execution := record.execution
	if !execution.Runnable() {
		result.ExecutionAdmission.Status = ExecutionAdmissionNotRunnable
		return
	}
	result.ExecutionAdmission.Status = ExecutionAdmissionReady
	result.ExecutionAdmission.HandlerCommand = selection.Selected
	for _, command := range selection.Path {
		current, ok := model.Command(command)
		if !ok {
			continue
		}
		plan := current.execution
		for index := range plan.middleware {
			scope := MiddlewareScopeCommand
			if _, hasParent := current.Parent(); !hasParent {
				scope = MiddlewareScopeApplication
			}
			middleware := MiddlewareInspection{
				Scope:            scope,
				Command:          command,
				DeclarationIndex: index,
			}
			result.ExecutionAdmission.Middleware = append(result.ExecutionAdmission.Middleware, middleware)
		}
	}
}

func namespaceStateForReference(command CommandReference) CommandNamespaceCompleteness {
	if len(command.CommandProviders) != 0 {
		return CommandNamespaceUnresolved
	}
	return CommandNamespaceComplete
}

func signalPolicyInspectionFromReference(reference SignalPolicyReference) SignalPolicyInspection {
	schema := reference.SignalPolicySchema
	activation := cloneConditionExpression(schema.Activation)
	inspection := SignalPolicyInspection{
		ID:                         schema.ID,
		CounterID:                  schema.CounterID,
		Command:                    schema.Command,
		Origin:                     schema.Origin,
		Profile:                    schema.Profile,
		Selector:                   schema.Selector,
		Occurrence:                 schema.Occurrence,
		Aggregation:                schema.Aggregation,
		Deferred:                   schema.Deferred,
		ContinueMatching:           schema.ContinueMatching,
		Hint:                       schema.Hint,
		Actions:                    append([]SignalAction(nil), schema.Actions...),
		RequiredSourceCapabilities: schema.RequiredSourceCapabilities,
		RequiredHostCapabilities:   schema.RequiredHostCapabilities,
		Sensitive:                  schema.Sensitive,
		Activation:                 activation,
		ActivationOutcome:          EvaluationOutcomeUnknown,
		Reachability:               schema.Reachability,
		Status:                     SignalPolicyStatusUnknown,
	}

	return inspection
}

func publicTokenRole(role tokenRole) TokenRole {
	switch role {
	case tokenRoleCommand:
		return TokenRoleCommand
	case tokenRoleAction:
		return TokenRoleAction
	case tokenRoleFlag:
		return TokenRoleFlag
	case tokenRoleFlagValue:
		return TokenRoleFlagValue
	case tokenRolePositional:
		return TokenRolePositional
	case tokenRoleLiteral:
		return TokenRoleLiteral
	case tokenRoleTokenLanguage:
		return TokenRoleTokenLanguage
	case tokenRoleEndOfOptions:
		return TokenRoleEndOfOptions
	case tokenRoleResponseFile:
		return TokenRoleResponseFile
	case tokenRoleRemainder:
		return TokenRoleRemainder
	case tokenRolePassThrough:
		return TokenRolePassThrough
	default:
		return TokenRoleUnknown
	}
}

func publicFlagValueForm(form flagValueForm) FlagValueForm {
	switch form {
	case flagValueFormSeparate:
		return FlagValueFormSeparate
	case flagValueFormJoined:
		return FlagValueFormJoined
	case flagValueFormAssigned:
		return FlagValueFormAssigned
	default:
		return FlagValueFormUnknown
	}
}

func publicNameMatch(match nameMatchKind) NameMatchKind {
	switch match {
	case nameMatchKindExact:
		return NameMatchKindExact
	case nameMatchKindUniquePrefix:
		return NameMatchKindUniquePrefix
	default:
		return NameMatchKindUnknown
	}
}

func cloneCommandDialect(input *CommandDialect) *CommandDialect {
	if input == nil {
		return nil
	}
	out := *input
	out.EndOfOptions = append([]string(nil), input.EndOfOptions...)
	return &out
}

func cloneReplacement(input *DeclarationReplacement) *DeclarationReplacement {
	if input == nil {
		return nil
	}
	out := *input
	return &out
}

func cloneConditionExpressionValue(input ConditionExpression) ConditionExpression {
	result := input
	result.Operands = cloneValueOperands(input.Operands)
	result.ProducerKinds = append([]ValueProducerKind(nil), input.ProducerKinds...)
	result.Children = make([]ConditionExpression, len(input.Children))
	for i, child := range input.Children {
		result.Children[i] = cloneConditionExpressionValue(child)
	}
	return result
}

func cloneConditionExpression(input *ConditionExpression) *ConditionExpression {
	if input == nil {
		return nil
	}
	out := cloneConditionExpressionValue(*input)
	return &out
}

func cloneTokenLanguageSyntax(input *TokenLanguageSyntax) *TokenLanguageSyntax {
	if input == nil {
		return nil
	}
	out := *input
	out.Fragments = append([]string(nil), input.Fragments...)
	return &out
}

func applyPolicyAnalysis(result *Inspection, operation *invocation, locale Locale, values valueAnalysis, analysis policyAnalysis) ([]Diagnostic, error) {
	model := operation.analysis.model
	if result == nil {
		return nil, nil
	}
	var diagnostics []Diagnostic
	var causes []error

	for _, id := range analysis.RuleOrder {
		record, ok := model.Rule(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		evaluation, ok := analysis.Rules[id]
		if !ok {
			continue
		}
		commandID := record.command
		command, ok := result.Commands[commandID]
		if !ok {
			continue
		}
		index := ruleInspectionIndex(command.Rules, record.meta.id)
		if index < 0 {
			continue
		}
		rule := command.Rules[index]
		rule.ActivationOutcome = policyEvaluationOutcome(evaluation.Activation)
		rule.Outcome = ruleEvaluationOutcome(evaluation)
		start := len(diagnostics)
		committed := analysis.RuleDiagnosticCounts[record.meta.id]
		var err error
		diagnostics, causes, err = appendRuleOutcomeDiagnostics(model, record, evaluation.Outcome, committed, diagnostics, causes)
		if err != nil {
			return nil, err
		}
		for i := start; i < len(diagnostics); i++ {
			rule.DiagnosticIndexes = append(rule.DiagnosticIndexes, len(result.Diagnostics)+i)
		}
		command.Rules[index] = rule
		result.Commands[commandID] = command
	}

	for _, id := range analysis.AdvisoryOrder {
		record, ok := model.Advisory(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		evaluation, ok := analysis.Advisories[id]
		if !ok {
			continue
		}
		commandID := record.command
		command, ok := result.Commands[commandID]
		if !ok {
			continue
		}
		code := AdvisoryCode(record.definition.code)
		index := advisoryInspectionIndex(command.Advisories, code)
		if index < 0 {
			continue
		}
		advisory := command.Advisories[index]
		advisory.ActivationOutcome = policyEvaluationOutcome(evaluation.Activation)
		advisory.Outcome = advisoryEvaluationOutcome(evaluation.Status)
		if evaluation.Status == advisoryEvaluationFailed {
			if _, ok := analysis.AdvisoryDiagnostics[record.meta.id]; ok {
				path := model.pathNames(commandID)
				item := Diagnostic{
					Code:         DiagnosticAdvisoryEvaluationFailure,
					AdvisoryCode: code,
					Command:      commandID,
					CommandPath:  path,
				}
				diagnostics = append(diagnostics, item)
			}
			if evaluation.Err != nil {
				causes = append(causes, evaluation.Err)
			}
		}
		command.Advisories[index] = advisory
		result.Commands[commandID] = command
	}

	for commandID, command := range result.Commands {
		for index := range command.NoticeSuppressions {
			key := noticeSuppressionKey{
				Command: commandID,
				Index:   index,
			}
			evaluation, ok := analysis.Suppressions[key]
			if !ok {
				continue
			}
			suppression := command.NoticeSuppressions[index]
			suppression.ConditionOutcome = policyEvaluationOutcome(evaluation.Condition)
			command.NoticeSuppressions[index] = suppression
		}
		result.Commands[commandID] = command
	}

	result.Notices = make([]NoticeInspection, len(analysis.Notices))
	for i, notice := range analysis.Notices {
		record, ok := model.Advisory(notice.AdvisoryID)
		if !ok {
			continue
		}
		path := append([]string(nil), result.Commands[record.command].Path...)
		projectedNotice := projectAdvisoryNotice(operation, locale, values, record, notice, path)
		public := NoticeInspection{
			Notice: projectedNotice,
		}
		if len(notice.SuppressedBy) != 0 {
			public.Suppression = NoticeSuppressionSuppressed
			public.SuppressedBy = make([]NoticeSuppressionLocator, len(notice.SuppressedBy))
			for j, item := range notice.SuppressedBy {
				public.SuppressedBy[j] = NoticeSuppressionLocator(item)
			}
		}
		if len(public.SuppressedBy) == 0 && analysis.SuppressionComplete {
			public.Suppression = NoticeSuppressionNotSuppressed
		}
		result.Notices[i] = public
	}
	return diagnostics, errors.Join(causes...)
}

func ruleInspectionIndex(values []RuleInspection, id RuleID) int {
	for i := range values {
		if values[i].ID == id {
			return i
		}
	}
	return -1
}

func advisoryInspectionIndex(values []AdvisoryInspection, code AdvisoryCode) int {
	for i := range values {
		if values[i].Code == code {
			return i
		}
	}
	return -1
}

func policyEvaluationOutcome(outcome conditionOutcome) EvaluationOutcome {
	switch outcome {
	case conditionOutcomeSatisfied:
		return EvaluationOutcomeSatisfied
	case conditionOutcomeUnsatisfied:
		return EvaluationOutcomeUnsatisfied
	case conditionOutcomeBlocked:
		return EvaluationOutcomeFailed
	default:
		return EvaluationOutcomeUnknown
	}
}

func ruleEvaluationOutcome(evaluation ruleEvaluation) EvaluationOutcome {
	if evaluation.Skipped {
		return EvaluationOutcomeSkipped
	}
	switch evaluation.Outcome.Kind {
	case ruleOutcomeSatisfied:
		return EvaluationOutcomeSatisfied
	case ruleOutcomeViolated:
		return EvaluationOutcomeUnsatisfied
	case ruleOutcomeEvaluationFailed, ruleOutcomeInvalidResult:
		return EvaluationOutcomeFailed
	case ruleOutcomeUpstreamBlocked:
		return EvaluationOutcomeSkipped
	default:
		return EvaluationOutcomeUnknown
	}
}

func advisoryEvaluationOutcome(status analysisAdvisoryEvaluationOutcome) AdvisoryOutcome {
	switch status {
	case advisoryEvaluationNotMatched:
		return AdvisoryOutcomeNotMatched
	case advisoryEvaluationMatched:
		return AdvisoryOutcomeMatched
	case advisoryEvaluationBlocked:
		return AdvisoryOutcomeBlocked
	case advisoryEvaluationFailed:
		return AdvisoryOutcomeFailed
	default:
		return AdvisoryOutcomeNotEvaluated
	}
}

// applySignalInspection projects the frozen non-subscribing Signal plan. The
// source description is used only to resolve concrete selector membership and
// compatibility; Inspection never subscribes, binds endpoints, starts timers,
// or executes application Signal callbacks.
func applySignalInspection(result *Inspection, operation *inspectionOperation, selection commandSelection, selectedProfiles map[CommandID]GrammarProfileID, values valueAnalysis) ([]Diagnostic, bool, error) {
	if result == nil {
		return nil, false, nil
	}
	model := operation.invocation.analysis.model
	plan, ok := buildSignalPlan(model, selection, selectedProfiles, values)
	if !ok {
		return nil, false, nil
	}
	activePolicies := plan.activePolicyIDs()
	for id, observation := range result.SignalPolicies {
		observation.Status = SignalPolicyStatusInactive
		result.SignalPolicies[id] = observation
	}
	for id, observation := range result.SignalEndpoints {
		observation.Status = SignalEndpointStatusInactive
		result.SignalEndpoints[id] = observation
	}
	for _, policy := range plan.policies {
		publicID := policy.record.meta.id
		observation := result.SignalPolicies[publicID]
		observation.ActivationOutcome = policyEvaluationOutcome(policy.activation)
		if policy.active {
			observation.Status = SignalPolicyStatusReady
		} else {
			observation.Status = SignalPolicyStatusInactive
		}
		result.SignalPolicies[publicID] = observation
	}

	result.SignalSource.Required = len(activePolicies) != 0
	result.SignalSource.RequiredSourceCapabilities = plan.requiredSource
	result.SignalSource.RequiredHostCapabilities = plan.requiredHost
	availableHost := operation.signalCapabilities
	result.SignalSource.AvailableHostCapabilities = availableHost
	result.ExecutionAdmission.SignalPolicies = slices.Clone(activePolicies)
	if len(activePolicies) == 0 {
		result.SignalSource.Status = SignalIntegrationStatusNotRequired
		return nil, true, nil
	}
	if len(operation.signalSources) == 0 {
		result.SignalSource.Status = SignalIntegrationStatusMissing
		result.SignalSource.MissingSignals = slices.Clone(plan.requiredSignals)
		result.SignalSource.MissingSourceCapabilities = plan.requiredSource
		result.SignalSource.MissingHostCapabilities = plan.requiredHost &^ availableHost
		markActiveSignalPoliciesBlocked(result, activePolicies)
		projectSignalEndpointPolicies(result, plan.policies, false)
		diagnostic := Diagnostic{
			Code: DiagnosticIncompatibleSignalSource,
		}
		return []Diagnostic{diagnostic}, true, nil
	}

	result.SignalSource.Supplied = true
	description := operation.invocation.signalDescription
	result.SignalSource.Described = true
	resolved, err := description.resolvePlan(plan, availableHost)
	if err != nil {
		result.SignalSource.Status = SignalIntegrationStatusFailed
		markActiveSignalPoliciesBlocked(result, activePolicies)
		projectSignalEndpointPolicies(result, plan.policies, false)
		diagnostic := Diagnostic{
			Code: DiagnosticSignalSourceFailure,
		}
		return []Diagnostic{diagnostic}, true, err
	}
	result.SignalSource.ResolvedSignals = slices.Clone(resolved.resolvedSignals)
	result.SignalSource.MissingSignals = slices.Clone(resolved.compatibility.missingSignals)
	result.SignalSource.MissingSourceCapabilities = resolved.compatibility.missingSourceCapabilities
	result.SignalSource.AvailableHostCapabilities = resolved.compatibility.availableHostCapabilities
	result.SignalSource.MissingHostCapabilities = resolved.compatibility.missingHostCapabilities
	result.ExecutionAdmission.SignalEndpoints = slices.Clone(resolved.endpoints)
	compatible := resolved.compatibility.compatible()
	projectSignalEndpointPolicies(result, plan.policies, compatible)
	if !resolved.compatibility.compatible() {
		result.SignalSource.Status = SignalIntegrationStatusIncompatible
		markActiveSignalPoliciesBlocked(result, activePolicies)
		diagnostic := Diagnostic{
			Code: DiagnosticIncompatibleSignalSource,
		}
		return []Diagnostic{diagnostic}, true, nil
	}
	result.SignalSource.Status = SignalIntegrationStatusReady
	return nil, true, nil
}

// Endpoint policy relationships are established by the active action plan.
// Source resolution establishes readiness, not whether an active policy targets
// an endpoint. Execution admission retains its separate resolved endpoint order.
func projectSignalEndpointPolicies(result *Inspection, policies []signalPlanPolicy, ready bool) {
	for _, policy := range policies {
		if !policy.active {
			continue
		}
		id := policy.record.meta.id
		for _, action := range policy.definition.actions {
			endpoint, present := action.Endpoint()
			if !present {
				continue
			}
			observation := result.SignalEndpoints[endpoint]
			var ids *[]SignalPolicyID
			if ready {
				observation.Status = SignalEndpointStatusReady
				ids = &observation.EffectivePolicies
			} else {
				observation.Status = SignalEndpointStatusBlocked
				ids = &observation.BlockedPolicies
			}
			if len(*ids) == 0 || (*ids)[len(*ids)-1] != id {
				*ids = append(*ids, id)
			}
			result.SignalEndpoints[endpoint] = observation
		}
	}
}

func availableSignalHostCapabilities(snapshot *runState) SignalHostCapabilities {
	var result SignalHostCapabilities
	if snapshot.abort != nil {
		result |= SignalHostCapabilityAbort
	}
	return result
}

func effectiveSignalPolicies(model *model, selection commandSelection, selectedProfiles map[CommandID]GrammarProfileID) []signalPolicyRecord {
	var effective []signalPolicyRecord
	for _, command := range selection.Path {
		type event struct {
			position declarationPosition
			clear    bool
			policy   signalPolicyRecord
		}
		var events []event
		for _, policy := range model.SignalPoliciesForCommand(command) {
			if policy.meta.profile.present() && selectedProfiles[policy.command] != policy.meta.profile {
				continue
			}
			item := event{
				position: policy.meta.position,
				policy:   policy,
			}
			events = append(events, item)
		}
		for _, scope := range model.SignalPolicyScopesForCommand(command) {
			if scope.profile.present() {
				if selectedProfiles[scope.command] != scope.profile {
					continue
				}
			}
			if scope.clearInherited {
				item := event{
					position: scope.position,
					clear:    true,
				}
				events = append(events, item)
			}
		}
		compareEvents := func(left, right event) int { return cmp.Compare(left.position, right.position) }
		slices.SortStableFunc(events, compareEvents)
		for _, item := range events {
			if item.clear {
				kept := effective[:0]
				for _, policy := range effective {
					if policy.command == command {
						kept = append(kept, policy)
					}
				}
				clear(effective[len(kept):])
				effective = kept
				continue
			}
			effective = append(effective, item.policy)
		}
	}
	return effective
}

func markActiveSignalPoliciesBlocked(result *Inspection, policies []SignalPolicyID) {
	for _, id := range policies {
		publicID := id
		observation := result.SignalPolicies[publicID]
		observation.Status = SignalPolicyStatusBlocked
		result.SignalPolicies[publicID] = observation
	}
}

func signalInspectionDiagnosticFailure(operation *invocation, diagnostics []Diagnostic, cause error) error {
	payload := operation.analysis.diagnosticPayload(operation, false)
	payload.Diagnostics = make([]diagnostic, len(diagnostics))
	for i, item := range diagnostics {
		payload.Diagnostics[i] = diagnostic{
			Code: string(item.Code),
		}
	}
	return retainDiagnosticFailure(payload, cause)
}

// applyStructuralConditionInspection projects the already-authoritative
// availability decisions made by grammar and evaluates visibility only after
// value resolution. Visibility never changes token ownership.
func applyStructuralConditionInspection(result *Inspection, model *model, grammar grammarResult, values valueAnalysis, valuesReady bool) bool {
	if result == nil {
		return false
	}
	complete := true
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	availability := make(map[conditionTarget]conditionOutcome, len(grammar.Conditions))
	for _, observation := range grammar.Conditions {
		if observation.Effect == ConditionEffectAvailability {
			availability[observation.Target] = observation.Outcome
		}
	}

	for _, record := range model.ConditionPolicies() {
		owner := structuralConditionOwner(model, record.target)
		if !structuralConditionActive(model, selected, record.target) ||
			!grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			setConditionInspectionOutcome(result, model, record, EvaluationOutcomeSkipped)
			continue
		}

		var outcome conditionOutcome
		switch record.effect {
		case ConditionEffectAvailability:
			var ok bool
			outcome, ok = availability[record.target]
			if !ok && valuesReady {
				// An unused declaration reaches its first presentation frontier only
				// after value resolution. Evaluating here does not revise token
				// ownership because the declaration was never used by grammar.
				outcome = evaluateCondition(record.condition, values)
				ok = true
			}
			if !ok {
				complete = false
				setConditionInspectionOutcome(result, model, record, EvaluationOutcomeUnknown)
				continue
			}
		case ConditionEffectVisibility:
			if !valuesReady {
				complete = false
				setConditionInspectionOutcome(result, model, record, EvaluationOutcomeUnknown)
				continue
			}
			outcome = evaluateCondition(record.condition, values)
		default:
			complete = false
			continue
		}
		evaluationOutcome := policyEvaluationOutcome(outcome)
		setConditionInspectionOutcome(result, model, record, evaluationOutcome)
		switch outcome {
		case conditionOutcomeSatisfied:
			// Static lifecycle/presentation state remains authoritative.
		case conditionOutcomeUnsatisfied:
			applyStructuralTargetState(result, record.target, record.effect, false)
		case conditionOutcomeBlocked,
			conditionOutcomeUnsupported,
			conditionOutcomeUnknown:
			complete = false
		}
	}
	return complete
}

func structuralConditionActive(model *model, selected map[CommandID]struct{}, target conditionTarget) bool {
	owner := structuralConditionOwner(model, target)
	if target.Kind() != conditionTargetCommand {
		_, ok := selected[owner]
		return ok
	}
	if _, ok := selected[owner]; ok {
		return true
	}
	command, ok := model.Command(owner)
	if !ok {
		return false
	}
	parent, ok := command.Parent()
	if !ok {
		return false
	}
	_, ok = selected[parent]
	return ok
}

func structuralConditionOwner(model *model, target conditionTarget) CommandID {
	switch target.Kind() {
	case conditionTargetCommand:
		return target.Command()
	case conditionTargetFlag:
		flagID := target.Flag()
		record, ok := model.Flag(flagID)
		if ok {
			return record.command
		}
	case conditionTargetArgumentForm:
		formID := target.ArgumentForm()
		record, ok := model.ArgumentForm(formID)
		if ok {
			return record.command
		}
	case conditionTargetArgumentTerm:
		termID := target.ArgumentTerm()
		term, ok := model.ArgumentTerm(termID)
		if !ok {
			break
		}
		form, ok := model.ArgumentForm(term.form)
		if ok {
			return form.command
		}
	case conditionTargetUnknown:
	}
	return CommandID(0)
}

func setConditionInspectionOutcome(result *Inspection, model *model, record conditionPolicyRecord, outcome EvaluationOutcome) {
	owner := structuralConditionOwner(model, record.target)
	command, ok := result.Commands[owner]
	if !ok {
		return
	}
	target := publicStructuralConditionTarget(record.target)
	profile := record.profile
	effect := ConditionEffectUnknown
	switch record.effect {
	case ConditionEffectAvailability:
		effect = ConditionEffectAvailability
	case ConditionEffectVisibility:
		effect = ConditionEffectVisibility
	case ConditionEffectUnknown:
	}
	for index := range command.Conditions {
		condition := &command.Conditions[index]
		if condition.Target == target && condition.Effect == effect && condition.Profile == profile {
			condition.Outcome = outcome
			break
		}
	}
	result.Commands[owner] = command
}

func publicStructuralConditionTarget(target conditionTarget) DeclarationIdentity {
	switch target.Kind() {
	case conditionTargetCommand:
		commandID := target.Command()
		identity := DeclarationIdentity{
			Kind:    DeclarationKindCommand,
			Command: commandID,
		}
		return identity
	case conditionTargetFlag:
		flagID := target.Flag()
		identity := DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: flagID,
		}
		return identity
	case conditionTargetArgumentForm:
		formID := target.ArgumentForm()
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentForm,
			ArgumentForm: formID,
		}
		return identity
	case conditionTargetArgumentTerm:
		termID := target.ArgumentTerm()
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: termID,
		}
		return identity
	default:
		return DeclarationIdentity{}
	}
}

func applyStructuralTargetState(result *Inspection, target conditionTarget, effect ConditionEffect, state bool) {
	apply := func(available, visible *bool) {
		switch effect {
		case ConditionEffectAvailability:
			*available = *available && state
			if !*available {
				*visible = false
			}
		case ConditionEffectVisibility:
			*visible = *visible && state
		default:
			return
		}
	}
	switch target.Kind() {
	case conditionTargetCommand:
		id := target.Command()
		value, ok := result.Commands[id]
		if !ok {
			return
		}
		apply(&value.Available, &value.Visible)
		result.Commands[id] = value
	case conditionTargetFlag:
		id := target.Flag()
		value, ok := result.Flags[id]
		if !ok {
			return
		}
		apply(&value.Available, &value.Visible)
		result.Flags[id] = value
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		value, ok := result.ArgumentForms[id]
		if !ok {
			return
		}
		apply(&value.Available, &value.Visible)
		result.ArgumentForms[id] = value
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		value, ok := result.ArgumentTerms[id]
		if !ok {
			return
		}
		apply(&value.Available, &value.Visible)
		result.ArgumentTerms[id] = value
	case conditionTargetUnknown:
	}
}

// completeInspectionEligibility closes the local presentation and availability
// facts over the accepted ownership relationships. No condition is evaluated
// here, and supporting records cannot acquire eligibility from their owners.
func completeInspectionEligibility(result *Inspection) {
	inherit := func(available, visible *bool, ownerAvailable, ownerVisible bool) {
		*available = *available && ownerAvailable
		*visible = *visible && *available && ownerVisible
	}
	settled := make(map[CommandID]struct{}, len(result.Commands))
	var commandState func(CommandID) CommandInspection
	commandState = func(id CommandID) CommandInspection {
		command, exists := result.Commands[id]
		if !exists {
			return CommandInspection{}
		}
		if _, ok := settled[id]; ok {
			return command
		}
		if command.Parent.present() {
			parent := commandState(command.Parent)
			inherit(&command.Available, &command.Visible, parent.Available, parent.Visible)
		}
		command.Visible = command.Visible && command.Available
		result.Commands[id] = command
		settled[id] = struct{}{}
		return command
	}
	for id := range result.Commands {
		commandState(id)
	}
	for id, entry := range result.CommandEntries {
		parent := result.Commands[entry.Parent]
		inherit(&entry.Available, &entry.Visible, parent.Available, parent.Visible)
		for _, target := range entry.TargetPath {
			command := result.Commands[target]
			inherit(&entry.Available, &entry.Visible, command.Available, command.Visible)
		}
		result.CommandEntries[id] = entry
	}
	for id, action := range result.ActionEntries {
		owner := result.Commands[action.Parent]
		inherit(&action.Available, &action.Visible, owner.Available, owner.Visible)
		result.ActionEntries[id] = action
	}
	for id, flag := range result.Flags {
		owner := result.Commands[flag.Command]
		inherit(&flag.Available, &flag.Visible, owner.Available, owner.Visible)
		result.Flags[id] = flag
	}
	for id, spelling := range result.FlagSpellings {
		owner := result.Flags[spelling.Flag]
		inherit(&spelling.Available, &spelling.Visible, owner.Available, owner.Visible)
		result.FlagSpellings[id] = spelling
	}
	for id, form := range result.ArgumentForms {
		owner := result.Commands[form.Command]
		inherit(&form.Available, &form.Visible, owner.Available, owner.Visible)
		result.ArgumentForms[id] = form
	}
	for id, term := range result.ArgumentTerms {
		owner := result.ArgumentForms[term.Form]
		inherit(&term.Available, &term.Visible, owner.Available, owner.Visible)
		result.ArgumentTerms[id] = term
	}
	// Domain entries can be shared by several unrelated uses. They retain
	// their own accepted lifecycle and presentation facts, not the visibility
	// of an arbitrary consuming flag or argument.
}
