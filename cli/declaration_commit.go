package cli

import (
	"errors"
	"maps"
	"slices"
)

var (
	errDraftClosed        = errors.New("application draft closed")
	errAcceptanceBoundary = errors.New("invalid declaration acceptance boundary")
)

// rejectionError is private declaration-acceptance control state. Public
// diagnostic projection is owned downstream; this type is not a public failure vocabulary.
type rejectionError struct{ rejections []rejection }

func (e rejectionError) Error() string { return "declaration program rejected" }

// publicationRecordCounts captures the accepted-record slice frontiers at the
// start of one operation-local publication transaction.
type publicationRecordCounts struct {
	commands, destinations, flags, flagSpellings, argumentForms, argumentTerms int
	commandEntries, actionEntries, defaults, providers, rules, advisories      int
	signalPolicies, domainEntries, valueDomains, environmentInputs             int
	grammarProfiles, signalEndpoints, signalCounters, conditionPolicies        int
	noticeSuppressions, signalPolicyScopes, helpGroups, replacements           int
}

type publicationGrammarCounts struct {
	commandEntries, actionCommands, actionFlags, flags, argumentForms int
}

type lifecycleAssignment struct {
	family uint8
	id     uint32
}

type declarationCandidate struct {
	owner                stagingOwner
	closed               bool
	ids                  *declarationIdentities
	base                 publicationRecordCounts
	baseGrammar          publicationGrammarCounts
	baseGrammarModel     grammarModel
	input                declarationRecordInput
	preflight            []rejection
	grammar              *grammarDraft
	application          applicationMetadata
	hasApplication       bool
	lifecycleAssignments map[lifecycleAssignment]struct{}
	callbacks            *declarationCallbacks
}

// publicationDelta is the immutable accepted output of one disposable staging
// transaction. It contains only newly accepted declarations and grammar; it is
// never a flattened effective application model.
type publicationDelta struct {
	declarations declarationDelta
	grammar      grammarDelta
}

// publicationPreview is a read-only candidate-local relationship view used
// before final publication. It is intentionally narrower than declarations:
// only destination lookup and grammar path resolution are exposed.
type publicationPreview struct {
	destinations map[ValueID]destinationRecord
	grammar      grammarModel
}

func (p publicationPreview) Destination(id ValueID) (destinationRecord, bool) {
	record, ok := p.destinations[id]
	return record, ok
}

func (p publicationPreview) Grammar() (grammarModel, bool) {
	return p.grammar, p.grammar.Valid()
}

// prepareStaticCandidate creates the application-lifetime acceptance candidate
// and the exact static identity scope that will be sealed with it.
func prepareStaticCandidate() (*declarationCandidate, staticIdentityScope) {
	identities := allocateStaticIdentityScope()
	callbacks := declarationCallbacks{
		valueProducers: make(map[valueProducerKey]valueProducer),
		completions: completionCallbacks{
			flags:     make(map[FlagID]completionCallback),
			arguments: make(map[ArgumentTermID]completionCallback),
		},
		commandProviders: make(map[CommandProviderID]commandProviderFunc),
	}
	owner := allocateStagingOwner()
	candidate := &declarationCandidate{
		owner:     owner,
		ids:       identities.declarationIdentities,
		callbacks: &callbacks,
	}

	return candidate, identities
}

// newPublicationCandidate creates one disposable operation-local declaration
// staging transaction from the already-selected validation scope. The scope is
// copied as candidate input only; no declarations or StaticRecords is built.
func newPublicationCandidate(input declarationRecordInput, grammar grammarModel, application applicationMetadata, ids operationIDs) *declarationCandidate {
	if !grammar.Valid() {
		panic("application: invalid publication draft grammar")
	}
	input = snapshotPublicationInput(input)
	draft := new(declarationCandidate)
	owner := allocateStagingOwner()
	base := publicationCounts(input)
	baseGrammar := publicationGrammarBaseCounts(grammar)
	*draft = declarationCandidate{
		owner:            owner,
		ids:              ids.declarationIdentities,
		base:             base,
		baseGrammar:      baseGrammar,
		baseGrammarModel: grammar,
		input:            input,
		application:      application,
		hasApplication:   true,
	}
	draft.grammar = grammarDraftFromModel(draft, grammar)
	return draft
}

// Application records the already-validated canonical application-root
// metadata. Public snapshotting and semantic validation are facade/acceptance
// responsibilities; this Draft stores only the accepted immutable value.
func (c *declarationCandidate) Application(metadata applicationMetadata) {
	c.mustOpen()
	if c.hasApplication {
		c.preflight = append(c.preflight, rejection{
			Kind: rejectionStructuralInvalidity,
		})
		return
	}
	c.application = metadata
	c.hasApplication = true
}

func (c *declarationCandidate) IntrinsicActions(actions intrinsicActions) {
	c.mustOpen()
	if !actions.Valid() {
		c.preflight = append(c.preflight, rejection{
			Kind: rejectionStructuralInvalidity,
		})
		return
	}
	if c.input.IntrinsicActions.Valid() {
		c.preflight = append(c.preflight, rejection{
			Kind: rejectionStructuralInvalidity,
		})
		return
	}
	c.input.IntrinsicActions = actions
}

func (c *declarationCandidate) mustOpen() {
	if c == nil || c.closed {
		panic(errDraftClosed)
	}
}

func (c *declarationCandidate) reject(position declarationPosition) {
	c.preflight = append(c.preflight, rejection{
		Kind:  rejectionForeignOrigin,
		Order: uint64(position),
	})
}

func (c *declarationCandidate) rejectStructural(position declarationPosition) {
	structuralRejection := semanticRejection(position)
	c.preflight = append(c.preflight, structuralRejection)
}

// acceptStaticDeclarations closes the static acceptance candidate and returns
// immutable application declarations. Operation-local publication uses the same
// candidate mechanics but a distinct transaction and terminal product.
func acceptStaticDeclarations(draft *declarationCandidate, identities staticIdentityScope, decision acceptanceDecision) (program, error) {
	if draft == nil || draft.closed {
		return program{}, errDraftClosed
	}
	boundary := decision.boundary
	if boundary != acceptanceBoundaryStatic {
		return program{}, errAcceptanceBoundary
	}
	draft.closed = true
	defer draft.clear()

	rejections := append([]rejection(nil), decision.rejections...)
	rejections = append(rejections, draft.preflight...)
	referenceRejections := draft.validateReferences(boundary)
	rejections = append(rejections, referenceRejections...)
	if len(rejections) == 0 {
		proofRejections := draft.validateProofInvariants()
		rejections = append(rejections, proofRejections...)
	}
	if len(rejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryStatic, rejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return program{}, failure
	}

	records := freezeStaticRecords(draft.input)
	grammar, _, grammarRejections := draft.buildGrammar()
	if len(grammarRejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryStatic, grammarRejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return program{}, failure
	}
	if err := validateAcceptedTopology(records, grammar); err != nil {
		return program{}, err
	}
	baseline := identities.Seal()
	return freezeStaticProgram(records, baseline, grammar, draft.application), nil
}

// preview validates the current operation-local transaction and returns the
// narrow candidate-local relationship view needed for provider target/default
// settlement. It does not close the Draft or publish declaration identity.
func (c *declarationCandidate) preview(decision acceptanceDecision) (publicationPreview, error) {
	if c == nil || c.closed {
		return publicationPreview{}, errDraftClosed
	}
	grammar, err := c.validate(decision)
	if err != nil {
		return publicationPreview{}, err
	}
	return c.candidateRelationships(grammar), nil
}

// candidateRelationships exposes staged identities for relationship validation;
// it does not confer acceptance or publish the candidate.
func (c *declarationCandidate) candidateRelationships(grammar grammarModel) publicationPreview {
	destinations := make(map[ValueID]destinationRecord, len(c.input.Destinations))
	for _, record := range c.input.Destinations {
		destinations[record.meta.id] = record
	}
	preview := publicationPreview{
		destinations: destinations,
		grammar:      grammar,
	}
	return preview
}

// acceptPublication closes one operation-local acceptance transaction and returns only
// its immutable typed deltas. The caller commits the forked operation identity
// scope atomically with declarations publication after this method succeeds.
func (c *declarationCandidate) acceptPublication(decision acceptanceDecision) (publicationDelta, error) {
	if c == nil || c.closed {
		return publicationDelta{}, errDraftClosed
	}
	c.closed = true
	defer c.clear()
	grammar, err := c.validate(decision)
	if err != nil {
		return publicationDelta{}, err
	}
	records := freezeStaticRecords(c.input)
	if err := validateAcceptedTopology(records, grammar); err != nil {
		return publicationDelta{}, err
	}
	declarations := c.declarationDelta()
	grammarChanges := c.grammarDelta(grammar)
	delta := publicationDelta{
		declarations: declarations,
		grammar:      grammarChanges,
	}
	return delta, nil
}

func (c *declarationCandidate) clear() {
	c.input = declarationRecordInput{}
	c.owner = stagingOwner{}
	c.ids = nil
	c.base = publicationRecordCounts{}
	c.baseGrammar = publicationGrammarCounts{}
	c.preflight = nil
	c.grammar = nil
	c.application = applicationMetadata{}
	c.hasApplication = false
}

// CommandByID imports one already-accepted command identity into this
// Draft as a relationship capability. It never allocates or copies a
// declaration.
func (c *declarationCandidate) CommandByID(id CommandID) acceptanceCommandRef {
	c.mustOpen()
	if !id.present() {
		c.reject(0)
		return issueStagingRef(c.owner, id)
	}
	for index, record := range c.input.Commands {
		if record.meta.id == id {
			return issueIndexedStagingRef(c.owner, id, index)
		}
	}
	c.reject(0)
	return issueStagingRef(c.owner, id)
}

// DestinationByID imports one already-accepted destination identity into this
// Draft as a relationship capability.
func (c *declarationCandidate) DestinationByID(id ValueID) acceptanceDestinationRef {
	c.mustOpen()
	if !id.present() {
		c.reject(0)
		return issueStagingRef(c.owner, id)
	}
	for index, record := range c.input.Destinations {
		if record.meta.id == id {
			return issueIndexedStagingRef(c.owner, id, index)
		}
	}
	c.reject(0)
	return issueStagingRef(c.owner, id)
}

// ExistingDestinationDefinition returns the accepted definition for an
// already-present destination without creating or mutating a declaration.
func (c *declarationCandidate) ExistingDestinationDefinition(id ValueID) (destinationDefinition, bool) {
	c.mustOpen()
	if !id.present() {
		return destinationDefinition{}, false
	}
	for _, record := range c.input.Destinations {
		if record.meta.id == id {
			return record.Definition()
		}
	}
	return destinationDefinition{}, false
}

func (c *declarationCandidate) commandRecord(command acceptanceCommandRef) (int, commandRecord, bool) {
	if index, ok := command.RecordIndex(); ok && index < len(c.input.Commands) {
		record := c.input.Commands[index]
		if record.meta.id == command.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Commands {
		if record.meta.id == command.id {
			return index, record, true
		}
	}
	return 0, commandRecord{}, false
}

func (c *declarationCandidate) destinationRecord(destination acceptanceDestinationRef) (int, destinationRecord, bool) {
	if index, ok := destination.RecordIndex(); ok && index < len(c.input.Destinations) {
		record := c.input.Destinations[index]
		if record.meta.id == destination.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Destinations {
		if record.meta.id == destination.id {
			return index, record, true
		}
	}
	return 0, destinationRecord{}, false
}

func (c *declarationCandidate) flagRecord(flag acceptanceFlagRef) (int, flagRecord, bool) {
	if index, ok := flag.RecordIndex(); ok && index < len(c.input.Flags) {
		record := c.input.Flags[index]
		if record.meta.id == flag.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Flags {
		if record.meta.id == flag.id {
			return index, record, true
		}
	}
	return 0, flagRecord{}, false
}

func (c *declarationCandidate) flagSpellingRecord(spelling acceptanceFlagSpellingRef) (int, flagSpellingRecord, bool) {
	if index, ok := spelling.RecordIndex(); ok && index < len(c.input.FlagSpellings) {
		record := c.input.FlagSpellings[index]
		if record.meta.id == spelling.id {
			return index, record, true
		}
	}
	for index, record := range c.input.FlagSpellings {
		if record.meta.id == spelling.id {
			return index, record, true
		}
	}
	return 0, flagSpellingRecord{}, false
}

func (c *declarationCandidate) argumentFormRecord(form argumentFormRef) (int, argumentFormRecord, bool) {
	if index, ok := form.RecordIndex(); ok && index < len(c.input.ArgumentForms) {
		record := c.input.ArgumentForms[index]
		if record.meta.id == form.id {
			return index, record, true
		}
	}
	for index, record := range c.input.ArgumentForms {
		if record.meta.id == form.id {
			return index, record, true
		}
	}
	return 0, argumentFormRecord{}, false
}

func (c *declarationCandidate) argumentTermRecord(term argumentTermRef) (int, argumentTermRecord, bool) {
	if index, ok := term.RecordIndex(); ok && index < len(c.input.ArgumentTerms) {
		record := c.input.ArgumentTerms[index]
		if record.meta.id == term.id {
			return index, record, true
		}
	}
	for index, record := range c.input.ArgumentTerms {
		if record.meta.id == term.id {
			return index, record, true
		}
	}
	return 0, argumentTermRecord{}, false
}

func (c *declarationCandidate) commandEntryRecord(entry commandEntryRef) (int, commandEntryRecord, bool) {
	if index, ok := entry.RecordIndex(); ok && index < len(c.input.CommandEntries) {
		record := c.input.CommandEntries[index]
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	for index, record := range c.input.CommandEntries {
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	return 0, commandEntryRecord{}, false
}

func (c *declarationCandidate) actionEntryRecord(entry actionEntryRef) (int, actionEntryRecord, bool) {
	if index, ok := entry.RecordIndex(); ok && index < len(c.input.ActionEntries) {
		record := c.input.ActionEntries[index]
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	for index, record := range c.input.ActionEntries {
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	return 0, actionEntryRecord{}, false
}

func (c *declarationCandidate) defaultRecord(defaultRef defaultRef) (int, defaultRecord, bool) {
	if index, ok := defaultRef.RecordIndex(); ok && index < len(c.input.Defaults) {
		record := c.input.Defaults[index]
		if record.meta.id == defaultRef.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Defaults {
		if record.meta.id == defaultRef.id {
			return index, record, true
		}
	}
	return 0, defaultRecord{}, false
}

func (c *declarationCandidate) providerRecord(provider providerRef) (int, providerRecord, bool) {
	if index, ok := provider.RecordIndex(); ok && index < len(c.input.Providers) {
		record := c.input.Providers[index]
		if record.meta.id == provider.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Providers {
		if record.meta.id == provider.id {
			return index, record, true
		}
	}
	return 0, providerRecord{}, false
}

func (c *declarationCandidate) ruleRecord(rule ruleRef) (int, ruleRecord, bool) {
	if index, ok := rule.RecordIndex(); ok && index < len(c.input.Rules) {
		record := c.input.Rules[index]
		if record.meta.id == rule.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Rules {
		if record.meta.id == rule.id {
			return index, record, true
		}
	}
	return 0, ruleRecord{}, false
}

func (c *declarationCandidate) advisoryRecord(advisory advisoryRef) (int, advisoryRecord, bool) {
	if index, ok := advisory.RecordIndex(); ok && index < len(c.input.Advisories) {
		record := c.input.Advisories[index]
		if record.meta.id == advisory.id {
			return index, record, true
		}
	}
	for index, record := range c.input.Advisories {
		if record.meta.id == advisory.id {
			return index, record, true
		}
	}
	return 0, advisoryRecord{}, false
}

func (c *declarationCandidate) signalPolicyRecord(policy signalPolicyRef) (int, signalPolicyRecord, bool) {
	if index, ok := policy.RecordIndex(); ok && index < len(c.input.SignalPolicies) {
		record := c.input.SignalPolicies[index]
		if record.meta.id == policy.id {
			return index, record, true
		}
	}
	for index, record := range c.input.SignalPolicies {
		if record.meta.id == policy.id {
			return index, record, true
		}
	}
	return 0, signalPolicyRecord{}, false
}

func (c *declarationCandidate) domainEntryRecord(entry domainEntryRef) (int, domainEntryRecord, bool) {
	if index, ok := entry.RecordIndex(); ok && index < len(c.input.DomainEntries) {
		record := c.input.DomainEntries[index]
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	for index, record := range c.input.DomainEntries {
		if record.meta.id == entry.id {
			return index, record, true
		}
	}
	return 0, domainEntryRecord{}, false
}

func (c *declarationCandidate) environmentInputRecord(input environmentInputRef) (int, environmentInputRecord, bool) {
	if index, ok := input.RecordIndex(); ok && index < len(c.input.EnvironmentInputs) {
		record := c.input.EnvironmentInputs[index]
		if record.meta.id == input.id {
			return index, record, true
		}
	}
	for index, record := range c.input.EnvironmentInputs {
		if record.meta.id == input.id {
			return index, record, true
		}
	}
	return 0, environmentInputRecord{}, false
}

func (c *declarationCandidate) grammarProfileRecord(profile grammarProfileRef) (int, grammarProfileRecord, bool) {
	if index, ok := profile.RecordIndex(); ok && index < len(c.input.GrammarProfiles) {
		record := c.input.GrammarProfiles[index]
		if record.meta.id == profile.id {
			return index, record, true
		}
	}
	for index, record := range c.input.GrammarProfiles {
		if record.meta.id == profile.id {
			return index, record, true
		}
	}
	return 0, grammarProfileRecord{}, false
}

func (c *declarationCandidate) signalEndpointRecord(endpoint signalEndpointRef) (int, signalEndpointRecord, bool) {
	if index, ok := endpoint.RecordIndex(); ok && index < len(c.input.SignalEndpoints) {
		record := c.input.SignalEndpoints[index]
		if record.meta.id == endpoint.id {
			return index, record, true
		}
	}
	for index, record := range c.input.SignalEndpoints {
		if record.meta.id == endpoint.id {
			return index, record, true
		}
	}
	return 0, signalEndpointRecord{}, false
}

func (c *declarationCandidate) definition(destination acceptanceDestinationRef) (destinationDefinition, bool) {
	_, record, ok := c.destinationRecord(destination)
	if !ok {
		return destinationDefinition{}, false
	}
	return record.Definition()
}

func (c *declarationCandidate) RootCommand(position declarationPosition, configuration *semanticCommandConfiguration, requireSubcommand bool) acceptanceCommandRef {
	c.mustOpen()
	id := c.ids.AllocateCommandID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Commands))
	if configuration == nil || configuration.new == nil {
		c.reject(position)
		return result
	}
	accepted := acceptRootCommandRecord(id, position, configuration, requireSubcommand)
	c.input.Commands = append(c.input.Commands, accepted)
	return result
}

func (c *declarationCandidate) Command(parent acceptanceCommandRef, position declarationPosition, configuration *semanticCommandConfiguration, requireSubcommand bool, origin DeclarationOrigin) acceptanceCommandRef {
	c.mustOpen()
	id := c.ids.AllocateCommandID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Commands))
	if !parent.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	if !origin.valid() {
		c.reject(position)
		return result
	}
	accepted := acceptCommandRecord(id, parent.id, position, configuration, requireSubcommand, origin)
	c.input.Commands = append(c.input.Commands, accepted)
	return result
}

func (c *declarationCandidate) Destination(birth destinationRef, command acceptanceCommandRef, position declarationPosition, definition destinationDefinition, binding configurationBinding) acceptanceDestinationRef {
	c.mustOpen()
	id := c.ids.AllocateDestinationID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Destinations))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	if !definition.Valid() {
		c.reject(position)
		return result
	}
	accepted := acceptDestinationRecord(birth, id, command.id, position, definition, binding)
	c.input.Destinations = append(c.input.Destinations, accepted)
	return result
}

func (c *declarationCandidate) DestinationProducer(destination acceptanceDestinationRef, producer valueProducerRecord, callback valueProducer, position declarationPosition) {
	c.mustOpen()
	if !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !producer.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.destinationRecord(destination)
	if !ok {
		c.reject(position)
		return
	}
	if c.callbacks != nil && callback != nil {
		producerIndex := len(record.producers)
		key := valueProducerKey{
			destination: destination.id,
			index:       producerIndex,
		}
		if _, exists := c.callbacks.valueProducers[key]; exists {
			panic("cli: duplicate static value producer callback custody")
		}
		c.callbacks.valueProducers[key] = callback
	}
	record.producers = append(append([]valueProducerRecord(nil), record.producers...), producer)
	c.input.Destinations[index] = record
}

func (c *declarationCandidate) DestinationDefinition(destination acceptanceDestinationRef, definition destinationDefinition, position declarationPosition) {
	c.mustOpen()
	if !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !definition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.destinationRecord(destination)
	if !ok {
		c.reject(position)
		return
	}
	record.definition = definition
	c.input.Destinations[index] = record
}

func (c *declarationCandidate) DestinationResolution(destination acceptanceDestinationRef, addition semanticResolutionPolicy, position declarationPosition) {
	c.mustOpen()
	if !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.destinationRecord(destination)
	if !ok {
		c.reject(position)
		return
	}
	definition, ok := record.Definition()
	if !ok {
		c.reject(position)
		return
	}
	merged, ok := definition.resolution.merge(addition)
	if !ok {
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: uint64(position),
		}
		c.preflight = append(c.preflight, candidateRejection)
		return
	}
	definition.resolution = merged
	record.definition = definition
	c.input.Destinations[index] = record
}

func (c *declarationCandidate) Flag(command acceptanceCommandRef, destination acceptanceDestinationRef, position declarationPosition) acceptanceFlagRef {
	c.mustOpen()
	id := c.ids.AllocateFlagID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Flags))
	if !command.OwnedBy(c.owner) || !destination.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptFlagRecord(id, command.id, destination.id, position)
	c.input.Flags = append(c.input.Flags, record)
	return result
}

func (c *declarationCandidate) CommandAccess(command acceptanceCommandRef, access executionAccess, position declarationPosition) {
	c.mustOpen()
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandRecord(command)
	if !ok {
		c.reject(position)
		return
	}
	record.access = access
	c.input.Commands[index] = record
}

func (c *declarationCandidate) CommandExecution(command acceptanceCommandRef, execution commandExecution, position declarationPosition) {
	c.mustOpen()
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandRecord(command)
	if !ok {
		c.reject(position)
		return
	}
	record.execution = execution
	c.input.Commands[index] = record
}

func (c *declarationCandidate) CommandPresentation(command acceptanceCommandRef, presentation presentation, position declarationPosition) {
	c.mustOpen()
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandRecord(command)
	if !ok {
		c.reject(position)
		return
	}
	record.presentation = presentation
	c.input.Commands[index] = record
}

func (c *declarationCandidate) CommandEntryPresentation(entry commandEntryRef, presentation presentation, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.presentation = presentation
	c.input.CommandEntries[index] = record
}

func (c *declarationCandidate) ActionEntryPresentation(entry actionEntryRef, presentation presentation, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.presentation = presentation
	c.input.ActionEntries[index] = record
}

func (c *declarationCandidate) DestinationSensitive(destination acceptanceDestinationRef, sensitive bool, position declarationPosition) {
	c.mustOpen()
	if !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.destinationRecord(destination)
	if !ok {
		c.reject(position)
		return
	}
	record.sensitive = sensitive
	c.input.Destinations[index] = record
}

func (c *declarationCandidate) FlagPresentation(flag acceptanceFlagRef, presentation presentation, valueName string, required, localeSelector bool, position declarationPosition) {
	c.mustOpen()
	if !flag.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.flagRecord(flag)
	if !ok {
		c.reject(position)
		return
	}
	record.presentation = presentation
	record.valueName = valueName
	record.required = required
	record.localeSelector = localeSelector
	c.input.Flags[index] = record
}

//nolint:dupl // Ordered admission guards intentionally mirror the sibling completion owner.
func (c *declarationCandidate) FlagCompletion(flag acceptanceFlagRef, completion completionDeclaration, callback completionCallback, position declarationPosition) {
	c.mustOpen()
	if !flag.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !completion.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.flagRecord(flag)
	if !ok {
		c.reject(position)
		return
	}
	if _, exists := record.Completion(); exists {
		c.reject(position)
		return
	}
	if c.callbacks != nil && callback.present() {
		if _, exists := c.callbacks.completions.flags[flag.id]; exists {
			panic("cli: duplicate static flag completion callback custody")
		}
		c.callbacks.completions.flags[flag.id] = callback
	}
	record.completion = completion
	c.input.Flags[index] = record
}

//nolint:dupl // Ordered admission guards intentionally mirror the sibling completion owner.
func (c *declarationCandidate) ArgumentTermCompletion(term argumentTermRef, completion completionDeclaration, callback completionCallback, position declarationPosition) {
	c.mustOpen()
	if !term.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !completion.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.argumentTermRecord(term)
	if !ok {
		c.reject(position)
		return
	}
	if _, exists := record.Completion(); exists {
		c.reject(position)
		return
	}
	if c.callbacks != nil && callback.present() {
		if _, exists := c.callbacks.completions.arguments[term.id]; exists {
			panic("cli: duplicate static argument completion callback custody")
		}
		c.callbacks.completions.arguments[term.id] = callback
	}
	record.completion = completion
	c.input.ArgumentTerms[index] = record
}

func (c *declarationCandidate) ArgumentTermPresentation(term argumentTermRef, presentation presentation, name string, sourceSensitive bool, position declarationPosition) {
	c.mustOpen()
	if !term.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.argumentTermRecord(term)
	if !ok {
		c.reject(position)
		return
	}
	record.presentation = presentation
	record.name = name
	record.sourceSensitive = sourceSensitive
	c.input.ArgumentTerms[index] = record
}

func (c *declarationCandidate) FlagLifecycle(flag acceptanceFlagRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !flag.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	index, record, ok := c.flagRecord(flag)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.Flags[index] = record
}

func (c *declarationCandidate) FlagSpelling(flag acceptanceFlagRef, position declarationPosition) acceptanceFlagSpellingRef {
	c.mustOpen()
	id := c.ids.AllocateFlagSpellingID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.FlagSpellings))
	if !flag.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptFlagSpellingRecord(id, flag.id, position)
	c.input.FlagSpellings = append(c.input.FlagSpellings, record)
	return result
}

func (c *declarationCandidate) FlagSpellingHidden(spelling acceptanceFlagSpellingRef, position declarationPosition) {
	c.mustOpen()
	if !spelling.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.flagSpellingRecord(spelling)
	if !ok {
		c.reject(position)
		return
	}
	record.hidden = true
	c.input.FlagSpellings[index] = record
}

func (c *declarationCandidate) FlagSpellingLifecycle(spelling acceptanceFlagSpellingRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !spelling.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	index, record, ok := c.flagSpellingRecord(spelling)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.FlagSpellings[index] = record
}

func (c *declarationCandidate) ArgumentForm(command acceptanceCommandRef, position declarationPosition) argumentFormRef {
	c.mustOpen()
	id := c.ids.AllocateArgumentFormID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.ArgumentForms))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptArgumentFormRecord(id, command.id, position)
	c.input.ArgumentForms = append(c.input.ArgumentForms, record)
	return result
}

func (c *declarationCandidate) ArgumentFormSelection(form argumentFormRef, destination acceptanceDestinationRef, value any, position declarationPosition) {
	c.mustOpen()
	if !form.OwnedBy(c.owner) || !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	formIndex, formRecord, ok := c.argumentFormRecord(form)
	if !ok {
		c.reject(position)
		return
	}
	_, record, ok := c.destinationRecord(destination)
	if !ok || record.command != formRecord.command {
		c.reject(position)
		return
	}
	for _, selection := range formRecord.selections {
		if selection.destination != destination.id {
			continue
		}
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: uint64(position),
		}
		c.preflight = append(c.preflight, candidateRejection)
		return
	}
	selection := acceptArgumentFormSelection(destination.id, value)
	formRecord.selections = append(append([]argumentFormSelection(nil), formRecord.selections...), selection)
	c.input.ArgumentForms[formIndex] = formRecord
}

func (c *declarationCandidate) ArgumentFormLifecycle(form argumentFormRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !form.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	lifecycleID := uint32(form.id)
	if !c.claimLifecycle(lifecycleFamilyArgumentForm, lifecycleID, position) {
		return
	}
	index, record, ok := c.argumentFormRecord(form)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.ArgumentForms[index] = record
}

func (c *declarationCandidate) ArgumentTerm(form argumentFormRef, position declarationPosition) argumentTermRef {
	c.mustOpen()
	id := c.ids.AllocateArgumentTermID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.ArgumentTerms))
	if !form.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptArgumentTermRecord(id, form.id, position)
	c.input.ArgumentTerms = append(c.input.ArgumentTerms, record)
	return result
}

const (
	lifecycleFamilyArgumentForm uint8 = iota + 1
	lifecycleFamilyArgumentTerm
	lifecycleFamilyEnvironmentInput
)

func (c *declarationCandidate) ArgumentTermLifecycle(term argumentTermRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !term.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	lifecycleID := uint32(term.id)
	if !c.claimLifecycle(lifecycleFamilyArgumentTerm, lifecycleID, position) {
		return
	}
	index, record, ok := c.argumentTermRecord(term)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.ArgumentTerms[index] = record
}

func (c *declarationCandidate) ArgumentValueTerm(form argumentFormRef, destination acceptanceDestinationRef, position declarationPosition) argumentTermRef {
	c.mustOpen()
	id := c.ids.AllocateArgumentTermID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.ArgumentTerms))
	if !form.OwnedBy(c.owner) || !destination.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptArgumentValueTermRecord(id, form.id, destination.id, position)
	c.input.ArgumentTerms = append(c.input.ArgumentTerms, record)
	return result
}

func (c *declarationCandidate) CommandEntry(parent, target acceptanceCommandRef, position declarationPosition) commandEntryRef {
	c.mustOpen()
	id := c.ids.AllocateCommandEntryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.CommandEntries))
	if !parent.OwnedBy(c.owner) || !target.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptCommandEntryRecord(id, parent.id, target.id, position)
	c.input.CommandEntries = append(c.input.CommandEntries, record)
	return result
}

func (c *declarationCandidate) CommandEntryShortcut(entry commandEntryRef, definition shortcutDefinition, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	for _, value := range definition.defaults {
		if !value.Valid() {
			c.reject(position)
			return
		}
	}
	shortcut := definition.snapshot()
	record.shortcut = &shortcut
	c.input.CommandEntries[index] = record
}

func (c *declarationCandidate) CommandEntryReplacement(entry, replacement commandEntryRef, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) || !replacement.OwnedBy(c.owner) || entry.id == replacement.id {
		c.reject(position)
		return
	}
	index, record, ok := c.commandEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.replacement = replacement.id
	c.input.CommandEntries[index] = record
}

func (c *declarationCandidate) CommandEntryLifecycle(entry commandEntryRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	index, record, ok := c.commandEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.CommandEntries[index] = record
}

func (c *declarationCandidate) ActionEntry(parent acceptanceCommandRef, position declarationPosition) actionEntryRef {
	c.mustOpen()
	id := c.ids.AllocateActionEntryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.ActionEntries))
	if !parent.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptActionEntryRecord(id, parent.id, position)
	c.input.ActionEntries = append(c.input.ActionEntries, record)
	return result
}

func (c *declarationCandidate) ActionEntryOrigin(entry actionEntryRef, origin DeclarationOrigin, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !origin.valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.origin = origin
	c.input.ActionEntries[index] = record
}

func (c *declarationCandidate) ActionEntryLifecycle(entry actionEntryRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	index, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.ActionEntries[index] = record
}

func (c *declarationCandidate) ActionEntryReplacement(entry, replacement actionEntryRef, position declarationPosition) {
	c.mustOpen()
	if !entry.OwnedBy(c.owner) || !replacement.OwnedBy(c.owner) || entry.id == replacement.id {
		c.reject(position)
		return
	}
	index, record, ok := c.actionEntryRecord(entry)
	if !ok {
		c.reject(position)
		return
	}
	record.replacement = replacement.id
	c.input.ActionEntries[index] = record
}

func (c *declarationCandidate) Default(parent, target acceptanceCommandRef, position declarationPosition) defaultRef {
	c.mustOpen()
	id := c.ids.AllocateDefaultID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Defaults))
	if !parent.OwnedBy(c.owner) || !target.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptDefaultRecord(id, parent.id, target.id, position)
	c.input.Defaults = append(c.input.Defaults, record)
	return result
}

func (c *declarationCandidate) DefaultCondition(defaultRef defaultRef, condition condition, position declarationPosition) {
	c.mustOpen()
	if !defaultRef.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !condition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.defaultRecord(defaultRef)
	if !ok {
		c.reject(position)
		return
	}
	record.condition = condition
	c.input.Defaults[index] = record
}

func (c *declarationCandidate) CommandCondition(command acceptanceCommandRef, effect ConditionEffect, condition condition, position declarationPosition) {
	owned := command.OwnedBy(c.owner)
	target := commandConditionTarget(command.id)
	c.conditionPolicy(owned, target, effect, condition, position)
}

func (c *declarationCandidate) FlagCondition(flag acceptanceFlagRef, effect ConditionEffect, condition condition, position declarationPosition) {
	owned := flag.OwnedBy(c.owner)
	target := flagConditionTarget(flag.id)
	c.conditionPolicy(owned, target, effect, condition, position)
}

func (c *declarationCandidate) ArgumentFormCondition(form argumentFormRef, effect ConditionEffect, condition condition, position declarationPosition) {
	owned := form.OwnedBy(c.owner)
	target := argumentFormConditionTarget(form.id)
	c.conditionPolicy(owned, target, effect, condition, position)
}

func (c *declarationCandidate) ArgumentTermCondition(term argumentTermRef, effect ConditionEffect, condition condition, position declarationPosition) {
	owned := term.OwnedBy(c.owner)
	target := argumentTermConditionTarget(term.id)
	c.conditionPolicy(owned, target, effect, condition, position)
}

func (c *declarationCandidate) conditionPolicy(owned bool, target conditionTarget, effect ConditionEffect, condition condition, position declarationPosition) {
	c.mustOpen()
	if !owned {
		c.reject(position)
		return
	}
	if !target.Valid() {
		c.reject(position)
		return
	}
	if !condition.Valid() {
		c.reject(position)
		return
	}
	if effect != ConditionEffectAvailability && effect != ConditionEffectVisibility {
		c.reject(position)
		return
	}
	policy := acceptConditionPolicyRecord(target, effect, condition, position)
	c.input.ConditionPolicies = append(c.input.ConditionPolicies, policy)
}

func (c *declarationCandidate) ConditionPolicyProfile(index int, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if index < 0 || index >= len(c.input.ConditionPolicies) {
		c.reject(position)
		return
	}
	record := c.input.ConditionPolicies[index]
	command := c.grammarProfileCommand(profile)
	if !c.conditionTargetBelongsToCommand(record.target, command) {
		c.reject(position)
		return
	}
	record.profile = profile.id
	c.input.ConditionPolicies[index] = record
}

func (c *declarationCandidate) conditionTargetBelongsToCommand(target conditionTarget, command CommandID) bool {
	switch target.Kind() {
	case conditionTargetCommand:
		return target.Command() == command
	case conditionTargetFlag:
		for _, record := range c.input.Flags {
			if record.meta.id == target.Flag() {
				return record.command == command
			}
		}
	case conditionTargetArgumentForm:
		for _, record := range c.input.ArgumentForms {
			if record.meta.id == target.ArgumentForm() {
				return record.command == command
			}
		}
	case conditionTargetArgumentTerm:
		for _, term := range c.input.ArgumentTerms {
			if term.meta.id == target.ArgumentTerm() {
				for _, form := range c.input.ArgumentForms {
					if form.meta.id == term.form {
						return form.command == command
					}
				}
			}
		}
	case conditionTargetUnknown:
	}
	return false
}

func (c *declarationCandidate) Provider(parent acceptanceCommandRef, position declarationPosition) providerRef {
	c.mustOpen()
	id := c.ids.AllocateProviderID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Providers))
	if !parent.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptProviderRecord(id, parent.id, position)
	c.input.Providers = append(c.input.Providers, record)
	return result
}

func (c *declarationCandidate) ProviderDefinition(provider providerRef, definition providerDefinition, callback commandProviderFunc, position declarationPosition) {
	c.mustOpen()
	if !provider.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !definition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.providerRecord(provider)
	if !ok {
		c.reject(position)
		return
	}
	if c.callbacks != nil && callback != nil {
		if _, exists := c.callbacks.commandProviders[provider.id]; exists {
			panic("cli: duplicate static command provider callback custody")
		}
		c.callbacks.commandProviders[provider.id] = callback
	}
	record.definition = definition
	c.input.Providers[index] = record
}

func (c *declarationCandidate) Rule(command acceptanceCommandRef, position declarationPosition) ruleRef {
	c.mustOpen()
	id := c.ids.AllocateRuleID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Rules))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptRuleRecord(id, command.id, position)
	c.input.Rules = append(c.input.Rules, record)
	return result
}

func (c *declarationCandidate) RuleDefinition(rule ruleRef, definition ruleDefinition, position declarationPosition) {
	c.mustOpen()
	if !rule.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !definition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.ruleRecord(rule)
	if !ok {
		c.reject(position)
		return
	}
	record.definition = definition
	c.input.Rules[index] = record
}

func (c *declarationCandidate) AdvisoryDefinition(advisory advisoryRef, definition advisoryDefinition, position declarationPosition) {
	c.mustOpen()
	if !advisory.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !definition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.advisoryRecord(advisory)
	if !ok {
		c.reject(position)
		return
	}
	record.definition = definition
	c.input.Advisories[index] = record
}

func (c *declarationCandidate) NoticeSuppression(command acceptanceCommandRef, match noticeMatch, condition condition, position declarationPosition) int {
	c.mustOpen()
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return -1
	}
	if !match.Valid() {
		c.reject(position)
		return -1
	}
	if !condition.Valid() {
		c.reject(position)
		return -1
	}
	record := acceptNoticeSuppressionRecord(command.id, position, match, condition)
	c.input.NoticeSuppressions = append(c.input.NoticeSuppressions, record)
	index := len(c.input.NoticeSuppressions) - 1
	return index
}

func (c *declarationCandidate) NoticeSuppressionProfile(index int, profile grammarProfileRef, position declarationPosition) {
	c.mustOpen()
	if index < 0 || index >= len(c.input.NoticeSuppressions) {
		c.reject(position)
		return
	}
	if !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	record := c.input.NoticeSuppressions[index]
	if record.command != c.grammarProfileCommand(profile) {
		c.reject(position)
		return
	}
	record.profile = profile.id
	c.input.NoticeSuppressions[index] = record
}

func (c *declarationCandidate) Advisory(command acceptanceCommandRef, position declarationPosition) advisoryRef {
	c.mustOpen()
	id := c.ids.AllocateAdvisoryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.Advisories))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptAdvisoryRecord(id, command.id, position)
	c.input.Advisories = append(c.input.Advisories, record)
	return result
}

func (c *declarationCandidate) SignalPolicy(command acceptanceCommandRef, position declarationPosition) signalPolicyRef {
	c.mustOpen()
	id := c.ids.AllocateSignalPolicyID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.SignalPolicies))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptSignalPolicyRecord(id, command.id, position)
	c.input.SignalPolicies = append(c.input.SignalPolicies, record)
	return result
}

func (c *declarationCandidate) SignalPolicyDefinition(policy signalPolicyRef, definition signalPolicyDefinition, position declarationPosition) {
	c.mustOpen()
	if !policy.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !definition.Valid() {
		c.reject(position)
		return
	}
	index, record, ok := c.signalPolicyRecord(policy)
	if !ok {
		c.reject(position)
		return
	}
	if _, exists := record.Definition(); exists {
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: uint64(position),
		}
		c.preflight = append(c.preflight, candidateRejection)
		return
	}
	record.definition = definition
	c.input.SignalPolicies[index] = record
}

func (c *declarationCandidate) HelpGroup(record helpGroupRecord) {
	c.mustOpen()
	if !record.Valid() {
		c.reject(record.position)
		return
	}
	c.input.HelpGroups = append(c.input.HelpGroups, record)
}

func (c *declarationCandidate) SignalPolicyScope(command acceptanceCommandRef, profile grammarProfileRef, clearInherited bool, position declarationPosition) {
	c.mustOpen()
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	profileID := profile.id
	if profileID.present() && !profile.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !profileID.present() {
		profileID = GrammarProfileID(0)
	}
	policyScope := acceptSignalPolicyScope(command.id, profileID, clearInherited, position)
	c.input.SignalPolicyScopes = append(c.input.SignalPolicyScopes, policyScope)
}

func (c *declarationCandidate) DomainEntry(position declarationPosition) domainEntryRef {
	c.mustOpen()
	id := c.ids.AllocateDomainEntryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.DomainEntries))
	meta := acceptRecordMeta(id, position)
	record := domainEntryRecord{
		meta: meta,
	}
	c.input.DomainEntries = append(c.input.DomainEntries, record)
	return result
}

func (c *declarationCandidate) DomainValue(position declarationPosition, name string, value any, description string, hidden bool, lifecycle ReleaseLifecycle) domainEntryRef {
	c.mustOpen()
	id := c.ids.AllocateDomainEntryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.DomainEntries))
	payload := canonicalDomainEntry{
		value:       value,
		description: description,
	}
	meta := acceptRecordMeta(id, position)
	record := domainEntryRecord{
		meta:      meta,
		name:      name,
		payload:   payload,
		hidden:    hidden,
		lifecycle: lifecycle,
	}
	c.input.DomainEntries = append(c.input.DomainEntries, record)
	return result
}

func (c *declarationCandidate) DomainAlias(position declarationPosition, name string, canonical domainEntryRef, hidden bool, lifecycle ReleaseLifecycle) domainEntryRef {
	c.mustOpen()
	id := c.ids.AllocateDomainEntryID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.DomainEntries))
	if !canonical.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	payload := aliasDomainEntry{
		target: canonical.id,
	}
	meta := acceptRecordMeta(id, position)
	record := domainEntryRecord{
		meta:      meta,
		name:      name,
		payload:   payload,
		hidden:    hidden,
		lifecycle: lifecycle,
	}
	c.input.DomainEntries = append(c.input.DomainEntries, record)
	return result
}

func (c *declarationCandidate) DomainReplacement(source, target domainEntryRef, position declarationPosition) {
	c.mustOpen()
	if !source.OwnedBy(c.owner) || !target.OwnedBy(c.owner) || source.id == target.id {
		c.reject(position)
		return
	}
	index, record, ok := c.domainEntryRecord(source)
	if !ok {
		c.reject(position)
		return
	}
	record.replacement = target.id
	c.input.DomainEntries[index] = record
}

func (c *declarationCandidate) commandOrigin(command CommandID) DeclarationOrigin {
	for _, record := range c.input.Commands {
		if record.meta.id == command {
			return record.origin
		}
	}
	return DeclarationOriginApplication
}

func (c *declarationCandidate) ValueDomain(entries []domainEntryRef, presentation domainPresentation) valueDomainRef {
	c.mustOpen()
	ids := make([]ValueDomainEntryID, len(entries))
	for i, entry := range entries {
		if !entry.OwnedBy(c.owner) {
			c.reject(declarationPosition(i + 1))
			return issueValueDomainRef(c.owner, -1)
		}
		ids[i] = entry.id
	}
	index := len(c.input.ValueDomains)
	record := acceptValueDomainRecord(ids, nil)
	record.presentation = presentation
	c.input.ValueDomains = append(c.input.ValueDomains, record)
	if c.callbacks != nil {
		c.callbacks.valueDomains = append(c.callbacks.valueDomains, nil)
	}
	return issueValueDomainRef(c.owner, index)
}

func (c *declarationCandidate) ValueDomainByIndex(index int) valueDomainRef {
	c.mustOpen()
	if index < 0 || index >= len(c.input.ValueDomains) {
		c.reject(0)
		return issueValueDomainRef(c.owner, -1)
	}
	return issueValueDomainRef(c.owner, index)
}

func (c *declarationCandidate) DynamicValueDomain(definition dynamicDomainDefinition, callback dynamicDomainEvaluator, presentation domainPresentation) valueDomainRef {
	c.mustOpen()
	if !definition.Valid() {
		c.reject(0)
		return issueValueDomainRef(c.owner, -1)
	}
	if c.callbacks != nil {
		c.callbacks.valueDomains = append(c.callbacks.valueDomains, callback)
	}
	index := len(c.input.ValueDomains)
	record := acceptDynamicValueDomainRecord(definition, nil)
	record.presentation = presentation
	c.input.ValueDomains = append(c.input.ValueDomains, record)
	return issueValueDomainRef(c.owner, index)
}

func (c *declarationCandidate) ValueDomainEntries(domain valueDomainRef, entries []domainEntryRef, position declarationPosition) {
	c.mustOpen()
	if !domain.OwnedBy(c.owner, len(c.input.ValueDomains)) {
		c.reject(position)
		return
	}
	ids := make([]ValueDomainEntryID, len(entries))
	for index, entry := range entries {
		if !entry.OwnedBy(c.owner) {
			c.reject(position)
			return
		}
		ids[index] = entry.id
	}
	record := c.input.ValueDomains[domain.index]
	record = record.withEntries(ids)
	c.input.ValueDomains[domain.index] = record
}

func (c *declarationCandidate) ValueDomainUse(domain valueDomainRef, destination acceptanceDestinationRef, kind ValueDomainUseKind, position declarationPosition) {
	c.mustOpen()
	if !domain.OwnedBy(c.owner, len(c.input.ValueDomains)) || !destination.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	use := acceptValueDomainUseRecord(destination.id, kind)
	record := c.input.ValueDomains[domain.index]
	record.uses = append(append([]valueDomainUseRecord(nil), record.uses...), use)
	c.input.ValueDomains[domain.index] = record
}

func (c *declarationCandidate) EnvironmentInput(command acceptanceCommandRef, destination acceptanceDestinationRef, position declarationPosition, syntax environmentInputSyntax) environmentInputRef {
	c.mustOpen()
	id := c.ids.AllocateEnvironmentInputID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.EnvironmentInputs))
	if !command.OwnedBy(c.owner) || !destination.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	meta := acceptRecordMeta(id, position)
	record := environmentInputRecord{
		meta:         meta,
		command:      command.id,
		destination:  destination.id,
		selector:     syntax.selector,
		prefix:       syntax.prefix,
		contribution: syntax.contribution,
		delimiter:    syntax.delimiter,
		sensitive:    syntax.sensitive,
	}
	c.input.EnvironmentInputs = append(c.input.EnvironmentInputs, record)
	return result
}

func (c *declarationCandidate) EnvironmentInputLifecycle(input environmentInputRef, lifecycle ReleaseLifecycle, position declarationPosition) {
	c.mustOpen()
	if !input.OwnedBy(c.owner) || !c.validLifecycle(lifecycle) {
		c.reject(position)
		return
	}
	lifecycleID := uint32(input.id)
	if !c.claimLifecycle(lifecycleFamilyEnvironmentInput, lifecycleID, position) {
		return
	}
	index, record, ok := c.environmentInputRecord(input)
	if !ok {
		c.reject(position)
		return
	}
	record.lifecycle = lifecycle
	c.input.EnvironmentInputs[index] = record
}

func (c *declarationCandidate) claimLifecycle(family uint8, id uint32, position declarationPosition) bool {
	if c.lifecycleAssignments == nil {
		c.lifecycleAssignments = make(map[lifecycleAssignment]struct{})
	}
	key := lifecycleAssignment{
		family: family,
		id:     id,
	}
	if _, duplicate := c.lifecycleAssignments[key]; duplicate {
		c.reject(position)
		return false
	}
	c.lifecycleAssignments[key] = struct{}{}
	return true
}

func (c *declarationCandidate) validLifecycle(lifecycle ReleaseLifecycle) bool {
	if !c.hasApplication {
		return false
	}
	return validateLifecycle(c.application.release, lifecycle) == nil
}

func (c *declarationCandidate) GrammarProfile(command acceptanceCommandRef, position declarationPosition) grammarProfileRef {
	c.mustOpen()
	id := c.ids.AllocateGrammarProfileID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.GrammarProfiles))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptGrammarProfileRecord(id, command.id, position)
	c.input.GrammarProfiles = append(c.input.GrammarProfiles, record)
	return result
}

func (c *declarationCandidate) SignalEndpoint(command acceptanceCommandRef, position declarationPosition) signalEndpointRef {
	c.mustOpen()
	id := c.ids.AllocateSignalEndpointID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.SignalEndpoints))
	if !command.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptSignalEndpointRecord(id, command.id, position)
	c.input.SignalEndpoints = append(c.input.SignalEndpoints, record)
	return result
}

func (c *declarationCandidate) SignalEndpointBinding(endpoint signalEndpointRef, binding configurationBinding, adapt signalEndpointAdapter, position declarationPosition) {
	c.mustOpen()
	if !endpoint.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	if !binding.Valid() {
		c.reject(position)
		return
	}
	if adapt == nil {
		c.reject(position)
		return
	}
	index, record, ok := c.signalEndpointRecord(endpoint)
	if !ok {
		c.reject(position)
		return
	}
	if _, exists := record.Binding(); exists {
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: uint64(position),
		}
		c.preflight = append(c.preflight, candidateRejection)
		return
	}
	record.binding = binding
	record.adapt = adapt
	c.input.SignalEndpoints[index] = record
}

func (c *declarationCandidate) SignalCounter(policy signalPolicyRef, position declarationPosition) signalCounterRef {
	c.mustOpen()
	id := c.ids.AllocateSignalCounterID()
	result := issueIndexedStagingRef(c.owner, id, len(c.input.SignalCounters))
	if !policy.OwnedBy(c.owner) {
		c.reject(position)
		return result
	}
	record := acceptSignalCounterRecord(id, policy.id, position)
	c.input.SignalCounters = append(c.input.SignalCounters, record)
	c.SignalPolicyCounter(policy, result, position)
	return result
}

func (c *declarationCandidate) SignalPolicyCounter(policy signalPolicyRef, counter signalCounterRef, position declarationPosition) {
	c.mustOpen()
	if !policy.OwnedBy(c.owner) || !counter.OwnedBy(c.owner) {
		c.reject(position)
		return
	}
	index, record, ok := c.signalPolicyRecord(policy)
	if !ok {
		c.reject(position)
		return
	}
	if _, exists := record.Counter(); exists {
		candidateRejection := rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: uint64(position),
		}
		c.preflight = append(c.preflight, candidateRejection)
		return
	}
	record.counter = counter.id
	c.input.SignalPolicies[index] = record
}

func (c *declarationCandidate) DeclarationReplacement(source, target replacementRef, position declarationPosition) {
	c.mustOpen()
	if !source.OwnedBy(c.owner) || !target.OwnedBy(c.owner) || source.identity == target.identity {
		c.reject(position)
		return
	}
	record := acceptDeclarationReplacementRecord(source.identity, target.identity, position)
	c.input.Replacements = append(c.input.Replacements, record)
}

// stagingOwner is an opaque transaction-local ownership token for declaration
// references. It is implementation identity only and never becomes semantic
// identity.
type stagingOwner struct{ token *uint64 }

func allocateStagingOwner() stagingOwner {
	owner := stagingOwner{
		token: new(uint64),
	}
	return owner
}

func (o stagingOwner) Valid() bool { return o.token != nil }

// stagingRef is a transaction-local typed relationship reference. The semantic
// ID is application/operation scoped; the owner token prevents foreign or stale
// staging references from being accepted merely because numeric IDs coincide.
// recordCoordinate is an optional one-based transaction-local record coordinate.
// Zero means that no coordinate is known. Candidate record families are append-only
// while references are live, so the coordinate remains stable. Record lookup validates
// it against the semantic ID and falls back to ID lookup for reconstructed references.
type stagingRef[I interface{ present() bool }] struct {
	owner            stagingOwner
	id               I
	recordCoordinate uint32
}

func issueStagingRef[I interface{ present() bool }](owner stagingOwner, id I) stagingRef[I] {
	ref := stagingRef[I]{
		owner: owner,
		id:    id,
	}
	return ref
}

func issueIndexedStagingRef[I interface{ present() bool }](owner stagingOwner, id I, recordIndex int) stagingRef[I] {
	if recordIndex < 0 {
		panic("cli: staging record coordinate out of range")
	}
	coordinate := uint64(recordIndex) + 1
	if coordinate > uint64(^uint32(0)) {
		panic("cli: staging record coordinate out of range")
	}
	ref := stagingRef[I]{
		owner:            owner,
		id:               id,
		recordCoordinate: uint32(coordinate),
	}
	return ref
}

func (r stagingRef[I]) RecordIndex() (int, bool) {
	if !r.owner.Valid() {
		return 0, false
	}
	if !r.id.present() {
		return 0, false
	}
	if r.recordCoordinate == 0 {
		return 0, false
	}
	return int(r.recordCoordinate - 1), true
}

func (r stagingRef[I]) OwnedBy(owner stagingOwner) bool {
	owned := owner.Valid() && r.owner.token == owner.token && r.id.present()
	return owned
}

type (
	acceptanceCommandRef      = stagingRef[CommandID]
	acceptanceDestinationRef  = stagingRef[ValueID]
	acceptanceFlagRef         = stagingRef[FlagID]
	acceptanceFlagSpellingRef = stagingRef[FlagSpellingID]
	argumentFormRef           = stagingRef[ArgumentFormID]
	argumentTermRef           = stagingRef[ArgumentTermID]
	commandEntryRef           = stagingRef[CommandEntryID]
	actionEntryRef            = stagingRef[ActionEntryID]
	defaultRef                = stagingRef[CommandDefaultID]
	providerRef               = stagingRef[CommandProviderID]
	ruleRef                   = stagingRef[RuleID]
	advisoryRef               = stagingRef[advisoryID]
	signalPolicyRef           = stagingRef[SignalPolicyID]
	domainEntryRef            = stagingRef[ValueDomainEntryID]
	environmentInputRef       = stagingRef[EnvironmentInputID]
	grammarProfileRef         = stagingRef[GrammarProfileID]
	signalEndpointRef         = stagingRef[SignalEndpointID]
	signalCounterRef          = stagingRef[SignalCounterID]
)

type replacementRef struct {
	owner    stagingOwner
	identity declarationReplacementIdentity
}

func issueReplacementRef(owner stagingOwner, identity declarationReplacementIdentity) replacementRef {
	ref := replacementRef{
		owner:    owner,
		identity: identity,
	}
	return ref
}

func (r replacementRef) OwnedBy(owner stagingOwner) bool {
	owned := owner.Valid() && r.owner.token == owner.token && r.identity.Valid()
	return owned
}

func replacementCommandEntry(ref commandEntryRef) replacementRef {
	identity := commandEntryReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

func replacementFlag(ref acceptanceFlagRef) replacementRef {
	identity := flagReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

func replacementFlagSpelling(ref acceptanceFlagSpellingRef) replacementRef {
	identity := flagSpellingReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

func replacementArgumentForm(ref argumentFormRef) replacementRef {
	identity := argumentFormReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

func replacementArgumentTerm(ref argumentTermRef) replacementRef {
	identity := argumentTermReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

func replacementEnvironmentInput(ref environmentInputRef) replacementRef {
	identity := environmentInputReplacementIdentity(ref.id)
	return issueReplacementRef(ref.owner, identity)
}

type valueDomainRef struct {
	owner stagingOwner
	index int
}

func issueValueDomainRef(owner stagingOwner, index int) valueDomainRef {
	ref := valueDomainRef{
		owner: owner,
		index: index,
	}
	return ref
}

func (r valueDomainRef) OwnedBy(owner stagingOwner, count int) bool {
	return owner.Valid() && r.owner.token == owner.token && r.index >= 0 && r.index < count
}

// records holds frozen typed declaration payloads shared by two distinct
// publication owners: staticRecords and declarationDelta.
type records struct {
	commands           []commandRecord
	destinations       []destinationRecord
	flags              []flagRecord
	flagSpellings      []flagSpellingRecord
	argumentForms      []argumentFormRecord
	argumentTerms      []argumentTermRecord
	commandEntries     []commandEntryRecord
	actionEntries      []actionEntryRecord
	defaults           []defaultRecord
	providers          []providerRecord
	rules              []ruleRecord
	advisories         []advisoryRecord
	signalPolicies     []signalPolicyRecord
	domainEntries      []domainEntryRecord
	valueDomains       []valueDomainRecord
	environmentInputs  []environmentInputRecord
	grammarProfiles    []grammarProfileRecord
	signalEndpoints    []signalEndpointRecord
	signalCounters     []signalCounterRecord
	conditionPolicies  []conditionPolicyRecord
	noticeSuppressions []noticeSuppressionRecord
	signalPolicyScopes []signalPolicyScope
	helpGroups         []helpGroupRecord
	replacements       []declarationReplacementRecord
}

type declarationDelta struct{ records }

// freezeDeclarationDelta snapshots only the supplied declaration records. The
// input carrier is reused to keep the canonical family list in one place; the
// resulting delta is not StaticRecords and builds no whole-model indexes.
func freezeDeclarationDelta(input declarationRecordInput) declarationDelta {
	frozen := freezeRecords(input)
	delta := declarationDelta{
		records: frozen,
	}
	return delta
}

func freezeRecords(input declarationRecordInput) records {
	commands := cloneCommandRecords(input.Commands)
	destinations := cloneDestinationRecords(input.Destinations)
	flags := cloneFlagRecords(input.Flags)
	argumentForms := cloneArgumentFormRecords(input.ArgumentForms)
	argumentTerms := cloneArgumentTermRecords(input.ArgumentTerms)
	commandEntries := cloneCommandEntryRecords(input.CommandEntries)
	actionEntries := cloneActionEntryRecords(input.ActionEntries)
	defaults := cloneDefaultRecords(input.Defaults)
	providers := cloneProviderRecords(input.Providers)
	rules := cloneRuleRecords(input.Rules)
	advisories := cloneAdvisoryRecords(input.Advisories)
	signalPolicies := cloneSignalPolicyRecords(input.SignalPolicies)
	domainEntries := cloneDomainEntryRecords(input.DomainEntries)
	valueDomains := cloneValueDomainRecords(input.ValueDomains)
	grammarProfiles := cloneGrammarProfileRecords(input.GrammarProfiles)
	conditionPolicies := cloneConditionPolicyRecords(input.ConditionPolicies)
	noticeSuppressions := cloneNoticeSuppressionRecords(input.NoticeSuppressions)
	helpGroups := cloneHelpGroupRecords(input.HelpGroups)
	result := records{
		commands:           commands,
		destinations:       destinations,
		flags:              flags,
		flagSpellings:      append([]flagSpellingRecord(nil), input.FlagSpellings...),
		argumentForms:      argumentForms,
		argumentTerms:      argumentTerms,
		commandEntries:     commandEntries,
		actionEntries:      actionEntries,
		defaults:           defaults,
		providers:          providers,
		rules:              rules,
		advisories:         advisories,
		signalPolicies:     signalPolicies,
		domainEntries:      domainEntries,
		valueDomains:       valueDomains,
		environmentInputs:  append([]environmentInputRecord(nil), input.EnvironmentInputs...),
		grammarProfiles:    grammarProfiles,
		signalEndpoints:    append([]signalEndpointRecord(nil), input.SignalEndpoints...),
		signalCounters:     append([]signalCounterRecord(nil), input.SignalCounters...),
		conditionPolicies:  conditionPolicies,
		noticeSuppressions: noticeSuppressions,
		signalPolicyScopes: append([]signalPolicyScope(nil), input.SignalPolicyScopes...),
		helpGroups:         helpGroups,
		replacements:       append([]declarationReplacementRecord(nil), input.Replacements...),
	}

	return result
}

func cloneValueDomainRecords(records []valueDomainRecord) []valueDomainRecord {
	result := make([]valueDomainRecord, len(records))
	for i, record := range records {
		result[i] = record.snapshot()
	}
	return result
}

func (d records) Commands() []commandRecord {
	return cloneCommandRecords(d.commands)
}

func (d records) Destinations() []destinationRecord {
	return cloneDestinationRecords(d.destinations)
}

func (d records) Flags() []flagRecord { return cloneFlagRecords(d.flags) }

func (d records) FlagSpellings() []flagSpellingRecord {
	return append([]flagSpellingRecord(nil), d.flagSpellings...)
}

func (d records) ArgumentForms() []argumentFormRecord {
	return cloneArgumentFormRecords(d.argumentForms)
}

func (d records) ArgumentTerms() []argumentTermRecord {
	return cloneArgumentTermRecords(d.argumentTerms)
}

func (d records) CommandEntries() []commandEntryRecord {
	return cloneCommandEntryRecords(d.commandEntries)
}

func (d records) ActionEntries() []actionEntryRecord {
	return cloneActionEntryRecords(d.actionEntries)
}

func (d records) Defaults() []defaultRecord {
	return cloneDefaultRecords(d.defaults)
}

func (d records) Providers() []providerRecord {
	return cloneProviderRecords(d.providers)
}

func (d records) Rules() []ruleRecord { return cloneRuleRecords(d.rules) }

func (d records) Advisories() []advisoryRecord {
	return cloneAdvisoryRecords(d.advisories)
}

func (d records) SignalPolicies() []signalPolicyRecord {
	return cloneSignalPolicyRecords(d.signalPolicies)
}

func (d records) DomainEntries() []domainEntryRecord {
	return cloneDomainEntryRecords(d.domainEntries)
}

func (d records) ValueDomains() []valueDomainRecord {
	return cloneValueDomainRecords(d.valueDomains)
}

func (d declarationDelta) ValueDomain(index int) (valueDomainRecord, bool) {
	if index < 0 || index >= len(d.valueDomains) {
		return valueDomainRecord{}, false
	}
	return d.valueDomains[index].snapshot(), true
}

func (d records) EnvironmentInputs() []environmentInputRecord {
	return append([]environmentInputRecord(nil), d.environmentInputs...)
}

// flagSubject reads one diagnostic label at the caller's locked grammar frontier.
func (d records) flagSubject(grammar effectiveGrammar, destination ValueID) (string, bool) {
	for _, flag := range d.flags {
		if flag.destination != destination {
			continue
		}
		if text, ok := grammar.firstSpellingLocked(flag.command, flag.meta.id); ok {
			return text, true
		}
	}
	return "", false
}

func (d records) argumentSubject(destination ValueID) (string, bool) {
	for _, term := range d.argumentTerms {
		if term.destination != destination {
			continue
		}
		if term.name == "" {
			continue
		}
		return "<" + term.name + ">", true
	}
	return "", false
}

func (d records) hasEarlySelector(id ValueID) bool {
	for i := range d.grammarProfiles {
		if d.grammarProfiles[i].selector == id {
			return true
		}
	}
	for i := range d.flags {
		flag := &d.flags[i]
		if flag.localeSelector && flag.destination == id {
			return true
		}
	}
	return false
}

func (d records) GrammarProfiles() []grammarProfileRecord {
	return cloneGrammarProfileRecords(d.grammarProfiles)
}

func (d records) SignalEndpoints() []signalEndpointRecord {
	return append([]signalEndpointRecord(nil), d.signalEndpoints...)
}

func (d records) SignalCounters() []signalCounterRecord {
	return append([]signalCounterRecord(nil), d.signalCounters...)
}

func (d records) ConditionPolicies() []conditionPolicyRecord {
	return cloneConditionPolicyRecords(d.conditionPolicies)
}

func (d records) NoticeSuppressions() []noticeSuppressionRecord {
	return cloneNoticeSuppressionRecords(d.noticeSuppressions)
}

func (d records) SignalPolicyScopes() []signalPolicyScope {
	return append([]signalPolicyScope(nil), d.signalPolicyScopes...)
}

func (d records) HelpGroups() []helpGroupRecord {
	return cloneHelpGroupRecords(d.helpGroups)
}

func (d records) Replacements() []declarationReplacementRecord {
	return append([]declarationReplacementRecord(nil), d.replacements...)
}

func (d declarationDelta) Empty() bool {
	return len(d.commands) == 0 && len(d.destinations) == 0 && len(d.flags) == 0 &&
		len(d.flagSpellings) == 0 && len(d.argumentForms) == 0 && len(d.argumentTerms) == 0 &&
		len(d.commandEntries) == 0 && len(d.actionEntries) == 0 && len(d.defaults) == 0 &&
		len(d.providers) == 0 && len(d.rules) == 0 && len(d.advisories) == 0 &&
		len(d.signalPolicies) == 0 && len(d.domainEntries) == 0 && len(d.valueDomains) == 0 &&
		len(d.environmentInputs) == 0 && len(d.grammarProfiles) == 0 && len(d.signalEndpoints) == 0 &&
		len(d.signalCounters) == 0 && len(d.conditionPolicies) == 0 && len(d.noticeSuppressions) == 0 &&
		len(d.signalPolicyScopes) == 0 && len(d.helpGroups) == 0 && len(d.replacements) == 0
}

func cloneDialectMap[K comparable](source map[K]dialect) map[K]dialect {
	cloned := make(map[K]dialect, len(source))
	for id, dialect := range source {
		cloned[id] = cloneDialect(dialect)
	}
	return cloned
}

// grammarDelta is the immutable grammar contribution carried by an accepted
// provider publication. Grammar objects are retained verbatim, including the
// executable TokenLanguage carriers.
type grammarDelta struct {
	dialects        map[CommandID]dialect
	profileDialects map[GrammarProfileID]dialect
	profileCommands map[GrammarProfileID]CommandID
	profileOrder    []GrammarProfileID
	commandEntries  []commandEntryGrammar
	actionCommands  []actionCommandGrammar
	actionFlags     []semanticActionFlagGrammar
	flags           []flagGrammar
	argumentForms   []argumentFormGrammar
}

func freezeGrammarDelta(input grammarInput) grammarDelta {
	dialects := cloneDialectMap(input.Dialects)
	profileDialects := cloneDialectMap(input.ProfileDialects)
	flags := cloneFlagGrammars(input.Flags)
	argumentForms := cloneArgumentFormGrammars(input.ArgumentForms)
	delta := grammarDelta{
		dialects:        dialects,
		profileDialects: profileDialects,
		profileCommands: make(map[GrammarProfileID]CommandID, len(input.ProfileCommands)),
		profileOrder:    append([]GrammarProfileID(nil), input.ProfileOrder...),
		commandEntries:  append([]commandEntryGrammar(nil), input.CommandEntries...),
		actionCommands:  append([]actionCommandGrammar(nil), input.ActionCommands...),
		actionFlags:     append([]semanticActionFlagGrammar(nil), input.ActionFlags...),
		flags:           flags,
		argumentForms:   argumentForms,
	}
	maps.Copy(delta.profileCommands, input.ProfileCommands)
	return delta
}

func (d grammarDelta) Input() grammarInput {
	dialects := cloneDialectMap(d.dialects)
	profileDialects := cloneDialectMap(d.profileDialects)
	input := grammarInput{
		Dialects:        dialects,
		ProfileDialects: profileDialects,
		ProfileCommands: make(map[GrammarProfileID]CommandID, len(d.profileCommands)),
		ProfileOrder:    append([]GrammarProfileID(nil), d.profileOrder...),
		CommandEntries:  append([]commandEntryGrammar(nil), d.commandEntries...),
		ActionCommands:  append([]actionCommandGrammar(nil), d.actionCommands...),
		ActionFlags:     append([]semanticActionFlagGrammar(nil), d.actionFlags...),
		Flags:           append([]flagGrammar(nil), d.flags...),
		ArgumentForms:   append([]argumentFormGrammar(nil), d.argumentForms...),
	}
	maps.Copy(input.ProfileCommands, d.profileCommands)
	return input
}

func (d grammarDelta) Dialect(command CommandID) (dialect, bool) {
	dialect, ok := d.dialects[command]
	return cloneDialect(dialect), ok
}

func (d grammarDelta) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	dialect, ok := d.profileDialects[profile]
	return cloneDialect(dialect), ok
}

func (d grammarDelta) Profiles(command CommandID) []GrammarProfileID {
	var result []GrammarProfileID
	for _, profile := range d.profileOrder {
		if d.profileCommands[profile] == command {
			result = append(result, profile)
		}
	}
	return result
}

func (d grammarDelta) CommandEntries(parent CommandID) []commandEntryGrammar {
	var result []commandEntryGrammar
	for _, entry := range d.commandEntries {
		if entry.parent == parent {
			result = append(result, entry)
		}
	}
	return result
}

func (d grammarDelta) ActionCommands(parent CommandID) []actionCommandGrammar {
	var result []actionCommandGrammar
	for _, action := range d.actionCommands {
		if action.parent == parent {
			result = append(result, action)
		}
	}
	return result
}

func (d grammarDelta) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	var result []semanticActionFlagGrammar
	for _, action := range d.actionFlags {
		if action.parent == command {
			result = append(result, action)
		}
	}
	return result
}

func (d grammarDelta) Flags(command CommandID) []flagGrammar {
	var result []flagGrammar
	for _, flag := range d.flags {
		if flag.command == command {
			result = append(result, flag)
		}
	}
	return result
}

func (d grammarDelta) ArgumentForms(command CommandID) []argumentFormGrammar {
	var result []argumentFormGrammar
	for _, form := range d.argumentForms {
		if form.command == command {
			result = append(result, form)
		}
	}
	return result
}

func (d grammarDelta) Empty() bool {
	return len(d.dialects) == 0 && len(d.profileDialects) == 0 && len(d.profileOrder) == 0 &&
		len(d.commandEntries) == 0 && len(d.actionCommands) == 0 && len(d.actionFlags) == 0 &&
		len(d.flags) == 0 && len(d.argumentForms) == 0
}

// providerPublication is one immutable accepted provider settlement wave. The
// declaration and grammar deltas, provider-owned localization, and provider
// batch ownership are committed as one operation-local fact.
type providerPublication struct {
	declarations        declarationDelta
	grammar             grammarDelta
	commandLocalization map[CommandID]localizationSnapshot
	entryLocalization   map[CommandEntryID]localizationSnapshot
	providerEntries     map[CommandProviderID][]CommandEntryID
}

func freezeProviderPublication(declarations declarationDelta, grammar grammarDelta, commandLocalization map[CommandID]localizationSnapshot, entryLocalization map[CommandEntryID]localizationSnapshot, providerEntries map[CommandProviderID][]CommandEntryID) providerPublication {
	publication := providerPublication{
		declarations:        declarations,
		grammar:             grammar,
		commandLocalization: make(map[CommandID]localizationSnapshot, len(commandLocalization)),
		entryLocalization:   make(map[CommandEntryID]localizationSnapshot, len(entryLocalization)),
		providerEntries:     make(map[CommandProviderID][]CommandEntryID, len(providerEntries)),
	}
	maps.Copy(publication.commandLocalization, commandLocalization)
	maps.Copy(publication.entryLocalization, entryLocalization)
	for provider, owned := range providerEntries {
		publication.providerEntries[provider] = append([]CommandEntryID(nil), owned...)
	}
	return publication
}

// dynamicDomainPublication binds one validated frozen evaluation to local
// accepted entry identities. Prepared indexes replay that admission without
// invoking application code or deriving another effective definition.
type dynamicDomainPublication struct {
	domain    int
	entries   []domainEntryRecord
	receipt   *domainPreparation
	effective map[ValueID]destinationDefinition
	prepared  *preparedDomain
}

func freezeDynamicDomainPublication(domain int, receipt *domainPreparation, evaluation domainEvaluation, effective map[ValueID]destinationDefinition, entries []domainEntryRecord) dynamicDomainPublication {
	if domain < 0 {
		panic("semantic: invalid dynamic-domain publication")
	}
	if receipt == nil {
		panic("semantic: invalid dynamic-domain publication")
	}
	if evaluation.status != dynamicDomainOutcomeReady {
		panic("semantic: invalid dynamic-domain publication")
	}
	if !evaluation.language.Valid() {
		panic("semantic: invalid dynamic-domain publication")
	}
	if evaluation.language.DynamicDomain() {
		panic("semantic: invalid dynamic-domain publication")
	}
	result := dynamicDomainPublication{
		domain:    domain,
		entries:   append([]domainEntryRecord(nil), entries...),
		receipt:   receipt,
		effective: effective,
	}

	return result
}

// materializedValueDomainDefinition derives one effective destination
// definition from an accepted dynamic-domain language. It is deliberately pure:
// callers may discard and rebuild the result without changing semantic truth.
func materializedValueDomainDefinition(definition destinationDefinition, kind ValueDomainUseKind, language valueLanguage) (destinationDefinition, bool) {
	if !language.Valid() {
		return destinationDefinition{}, false
	}
	if language.DynamicDomain() {
		return destinationDefinition{}, false
	}
	switch definition.Kind() {
	case destinationKindScalar:
		if kind != ValueDomainUseDestination {
			return destinationDefinition{}, false
		}
		return definition.rebindLanguage(language), true
	case destinationKindSequence:
		if kind != ValueDomainUseSequenceElement {
			return destinationDefinition{}, false
		}
		return definition.rebindLanguage(language), true
	case destinationKindKeyed:
		keyed, ok := definition.KeyedLanguage()
		if !ok {
			return destinationDefinition{}, false
		}
		key := keyed.key
		value := keyed.value
		switch kind {
		case ValueDomainUseMapKey:
			key = language
		case ValueDomainUseMapValue:
			value = language
		default:
			return destinationDefinition{}, false
		}
		effective, ok := keyed.rebind(key, value)
		if !ok {
			return destinationDefinition{}, false
		}
		return definition.rebindKeyedLanguage(effective), true
	default:
		return destinationDefinition{}, false
	}
}

func snapshotPublicationInput(input declarationRecordInput) declarationRecordInput {
	commands := cloneCommandRecords(input.Commands)
	destinations := cloneDestinationRecords(input.Destinations)
	flags := cloneFlagRecords(input.Flags)
	argumentForms := cloneArgumentFormRecords(input.ArgumentForms)
	argumentTerms := cloneArgumentTermRecords(input.ArgumentTerms)
	commandEntries := cloneCommandEntryRecords(input.CommandEntries)
	actionEntries := cloneActionEntryRecords(input.ActionEntries)
	defaults := cloneDefaultRecords(input.Defaults)
	providers := cloneProviderRecords(input.Providers)
	rules := cloneRuleRecords(input.Rules)
	advisories := cloneAdvisoryRecords(input.Advisories)
	signalPolicies := cloneSignalPolicyRecords(input.SignalPolicies)
	domainEntries := cloneDomainEntryRecords(input.DomainEntries)
	grammarProfiles := cloneGrammarProfileRecords(input.GrammarProfiles)
	conditionPolicies := cloneConditionPolicyRecords(input.ConditionPolicies)
	noticeSuppressions := cloneNoticeSuppressionRecords(input.NoticeSuppressions)
	helpGroups := cloneHelpGroupRecords(input.HelpGroups)
	result := declarationRecordInput{
		IntrinsicActions:   input.IntrinsicActions,
		Commands:           commands,
		Destinations:       destinations,
		Flags:              flags,
		FlagSpellings:      append([]flagSpellingRecord(nil), input.FlagSpellings...),
		ArgumentForms:      argumentForms,
		ArgumentTerms:      argumentTerms,
		CommandEntries:     commandEntries,
		ActionEntries:      actionEntries,
		Defaults:           defaults,
		Providers:          providers,
		Rules:              rules,
		Advisories:         advisories,
		SignalPolicies:     signalPolicies,
		DomainEntries:      domainEntries,
		EnvironmentInputs:  append([]environmentInputRecord(nil), input.EnvironmentInputs...),
		GrammarProfiles:    grammarProfiles,
		SignalEndpoints:    append([]signalEndpointRecord(nil), input.SignalEndpoints...),
		SignalCounters:     append([]signalCounterRecord(nil), input.SignalCounters...),
		ConditionPolicies:  conditionPolicies,
		NoticeSuppressions: noticeSuppressions,
		SignalPolicyScopes: append([]signalPolicyScope(nil), input.SignalPolicyScopes...),
		HelpGroups:         helpGroups,
		Replacements:       append([]declarationReplacementRecord(nil), input.Replacements...),
	}
	result.ValueDomains = cloneValueDomainRecords(input.ValueDomains)
	return result
}

func publicationCounts(input declarationRecordInput) publicationRecordCounts {
	result := publicationRecordCounts{
		commands:           len(input.Commands),
		destinations:       len(input.Destinations),
		flags:              len(input.Flags),
		flagSpellings:      len(input.FlagSpellings),
		argumentForms:      len(input.ArgumentForms),
		argumentTerms:      len(input.ArgumentTerms),
		commandEntries:     len(input.CommandEntries),
		actionEntries:      len(input.ActionEntries),
		defaults:           len(input.Defaults),
		providers:          len(input.Providers),
		rules:              len(input.Rules),
		advisories:         len(input.Advisories),
		signalPolicies:     len(input.SignalPolicies),
		domainEntries:      len(input.DomainEntries),
		valueDomains:       len(input.ValueDomains),
		environmentInputs:  len(input.EnvironmentInputs),
		grammarProfiles:    len(input.GrammarProfiles),
		signalEndpoints:    len(input.SignalEndpoints),
		signalCounters:     len(input.SignalCounters),
		conditionPolicies:  len(input.ConditionPolicies),
		noticeSuppressions: len(input.NoticeSuppressions),
		signalPolicyScopes: len(input.SignalPolicyScopes),
		helpGroups:         len(input.HelpGroups),
		replacements:       len(input.Replacements),
	}

	return result
}

func publicationGrammarBaseCounts(grammar grammarModel) publicationGrammarCounts {
	result := publicationGrammarCounts{
		commandEntries: len(grammar.commandEntries),
		actionCommands: len(grammar.actionCommands),
		actionFlags:    len(grammar.actionFlags),
		flags:          len(grammar.flags),
		argumentForms:  len(grammar.argumentForms),
	}

	return result
}

func publicationTail[T any](values []T, offset int) []T {
	if offset < 0 || offset > len(values) {
		panic("application: invalid publication boundary")
	}
	return values[offset:]
}

func (c *declarationCandidate) declarationDelta() declarationDelta {
	base := c.base
	commands := publicationTail(c.input.Commands, base.commands)
	destinations := publicationTail(c.input.Destinations, base.destinations)
	flags := publicationTail(c.input.Flags, base.flags)
	flagSpellings := publicationTail(c.input.FlagSpellings, base.flagSpellings)
	argumentForms := publicationTail(c.input.ArgumentForms, base.argumentForms)
	argumentTerms := publicationTail(c.input.ArgumentTerms, base.argumentTerms)
	commandEntries := publicationTail(c.input.CommandEntries, base.commandEntries)
	actionEntries := publicationTail(c.input.ActionEntries, base.actionEntries)
	defaults := publicationTail(c.input.Defaults, base.defaults)
	providers := publicationTail(c.input.Providers, base.providers)
	rules := publicationTail(c.input.Rules, base.rules)
	advisories := publicationTail(c.input.Advisories, base.advisories)
	signalPolicies := publicationTail(c.input.SignalPolicies, base.signalPolicies)
	domainEntries := publicationTail(c.input.DomainEntries, base.domainEntries)
	valueDomains := publicationTail(c.input.ValueDomains, base.valueDomains)
	environmentInputs := publicationTail(c.input.EnvironmentInputs, base.environmentInputs)
	grammarProfiles := publicationTail(c.input.GrammarProfiles, base.grammarProfiles)
	signalEndpoints := publicationTail(c.input.SignalEndpoints, base.signalEndpoints)
	signalCounters := publicationTail(c.input.SignalCounters, base.signalCounters)
	conditionPolicies := publicationTail(c.input.ConditionPolicies, base.conditionPolicies)
	noticeSuppressions := publicationTail(c.input.NoticeSuppressions, base.noticeSuppressions)
	signalPolicyScopes := publicationTail(c.input.SignalPolicyScopes, base.signalPolicyScopes)
	helpGroups := publicationTail(c.input.HelpGroups, base.helpGroups)
	replacements := publicationTail(c.input.Replacements, base.replacements)
	input2 := declarationRecordInput{
		Commands:           commands,
		Destinations:       destinations,
		Flags:              flags,
		FlagSpellings:      flagSpellings,
		ArgumentForms:      argumentForms,
		ArgumentTerms:      argumentTerms,
		CommandEntries:     commandEntries,
		ActionEntries:      actionEntries,
		Defaults:           defaults,
		Providers:          providers,
		Rules:              rules,
		Advisories:         advisories,
		SignalPolicies:     signalPolicies,
		DomainEntries:      domainEntries,
		ValueDomains:       valueDomains,
		EnvironmentInputs:  environmentInputs,
		GrammarProfiles:    grammarProfiles,
		SignalEndpoints:    signalEndpoints,
		SignalCounters:     signalCounters,
		ConditionPolicies:  conditionPolicies,
		NoticeSuppressions: noticeSuppressions,
		SignalPolicyScopes: signalPolicyScopes,
		HelpGroups:         helpGroups,
		Replacements:       replacements,
	}
	return freezeDeclarationDelta(input2)
}

func (c *declarationCandidate) grammarDelta(grammar grammarModel) grammarDelta {
	base := c.baseGrammar
	commandEntries := publicationTail(grammar.commandEntries, base.commandEntries)
	actionCommands := publicationTail(grammar.actionCommands, base.actionCommands)
	actionFlags := publicationTail(grammar.actionFlags, base.actionFlags)
	flags := publicationTail(grammar.flags, base.flags)
	argumentForms := publicationTail(grammar.argumentForms, base.argumentForms)
	input := grammarInput{
		Dialects:        make(map[CommandID]dialect),
		ProfileDialects: make(map[GrammarProfileID]dialect),
		ProfileCommands: make(map[GrammarProfileID]CommandID),
		CommandEntries:  commandEntries,
		ActionCommands:  actionCommands,
		ActionFlags:     actionFlags,
		Flags:           flags,
		ArgumentForms:   argumentForms,
	}
	// Grammar mutation can target declarations that predate this publication.
	// Emit every command/profile dialect whose effective value differs from the
	// publication baseline, not only dialects belonging to newly declared rows.
	for _, command := range c.input.Commands {
		dialect, ok := grammar.Dialect(command.meta.id)
		if !ok {
			continue
		}
		baseDialect, baseOK := c.baseGrammarModel.Dialect(command.meta.id)
		if !baseOK || !baseDialect.Equal(dialect) {
			input.Dialects[command.meta.id] = dialect
		}
	}
	for _, profile := range c.input.GrammarProfiles {
		dialect, ok := grammar.ProfileDialect(profile.meta.id)
		if !ok {
			continue
		}
		baseDialect, baseOK := c.baseGrammarModel.ProfileDialect(profile.meta.id)
		if !baseOK || !baseDialect.Equal(dialect) {
			input.ProfileDialects[profile.meta.id] = dialect
			input.ProfileCommands[profile.meta.id] = profile.command
			input.ProfileOrder = append(input.ProfileOrder, profile.meta.id)
		}
	}
	return freezeGrammarDelta(input)
}

type valueProducerKey struct {
	destination ValueID
	index       int
}

type completionCallbacks struct {
	flags     map[FlagID]completionCallback
	arguments map[ArgumentTermID]completionCallback
}

type declarationCallbacks struct {
	valueProducers   map[valueProducerKey]valueProducer
	completions      completionCallbacks
	valueDomains     []dynamicDomainEvaluator
	commandProviders map[CommandProviderID]commandProviderFunc
}

func cloneDeclarationCallbacks(callbacks declarationCallbacks) declarationCallbacks {
	valueProducers := maps.Clone(callbacks.valueProducers)
	flagCallbacks := maps.Clone(callbacks.completions.flags)
	argumentCallbacks := maps.Clone(callbacks.completions.arguments)
	valueDomains := slices.Clone(callbacks.valueDomains)
	commandProviders := maps.Clone(callbacks.commandProviders)
	result := declarationCallbacks{
		valueProducers: valueProducers,
		completions: completionCallbacks{
			flags:     flagCallbacks,
			arguments: argumentCallbacks,
		},
		valueDomains:     valueDomains,
		commandProviders: commandProviders,
	}

	return result
}

func (c *declarationCallbacks) valueProducer(destination ValueID, index int) (valueProducer, bool) {
	if !destination.present() || index < 0 {
		return nil, false
	}
	producer, ok := c.valueProducers[valueProducerKey{
		destination: destination,
		index:       index,
	}]
	return producer, ok && producer != nil
}

func (c *declarationCallbacks) flagCompletion(id FlagID) (completionCallback, bool) {
	callback, ok := c.completions.flags[id]
	return callback, ok && callback.present()
}

func (c *declarationCallbacks) argumentCompletion(id ArgumentTermID) (completionCallback, bool) {
	callback, ok := c.completions.arguments[id]
	return callback, ok && callback.present()
}

func (c *declarationCallbacks) valueDomain(index int) (dynamicDomainEvaluator, bool) {
	if index < 0 || index >= len(c.valueDomains) {
		return nil, false
	}
	provider := c.valueDomains[index]
	return provider, provider != nil
}

func (c *declarationCallbacks) commandProvider(id CommandProviderID) (commandProviderFunc, bool) {
	provider, ok := c.commandProviders[id]
	return provider, ok && provider != nil
}

func (c *declarationCallbacks) merge(contribution declarationCallbacks) {
	if c == nil {
		panic("cli: nil operation callback custody")
	}
	if len(contribution.valueProducers) != 0 {
		if c.valueProducers == nil {
			c.valueProducers = make(map[valueProducerKey]valueProducer, len(contribution.valueProducers))
		}
		for key, callback := range contribution.valueProducers {
			if _, exists := c.valueProducers[key]; exists {
				panic("cli: duplicate value producer callback custody")
			}
			c.valueProducers[key] = callback
		}
	}
	if len(contribution.completions.flags) != 0 {
		if c.completions.flags == nil {
			c.completions.flags = make(map[FlagID]completionCallback, len(contribution.completions.flags))
		}
		for id, callback := range contribution.completions.flags {
			if _, exists := c.completions.flags[id]; exists {
				panic("cli: duplicate flag completion callback custody")
			}
			c.completions.flags[id] = callback
		}
	}
	if len(contribution.completions.arguments) != 0 {
		if c.completions.arguments == nil {
			c.completions.arguments = make(map[ArgumentTermID]completionCallback, len(contribution.completions.arguments))
		}
		for id, callback := range contribution.completions.arguments {
			if _, exists := c.completions.arguments[id]; exists {
				panic("cli: duplicate argument completion callback custody")
			}
			c.completions.arguments[id] = callback
		}
	}
	c.valueDomains = append(c.valueDomains, contribution.valueDomains...)
	if len(contribution.commandProviders) != 0 {
		if c.commandProviders == nil {
			c.commandProviders = make(map[CommandProviderID]commandProviderFunc, len(contribution.commandProviders))
		}
		for id, callback := range contribution.commandProviders {
			if _, exists := c.commandProviders[id]; exists {
				panic("cli: duplicate command provider callback custody")
			}
			c.commandProviders[id] = callback
		}
	}
}

func staticCallbacksValid(acceptance *declarationCandidate) bool {
	if acceptance == nil || acceptance.callbacks == nil {
		return false
	}
	callbacks := acceptance.callbacks

	var producerCount int
	for _, destination := range acceptance.input.Destinations {
		for index, producer := range destination.producers {
			if producer.kind == declaredProducerKindDefault {
				continue
			}
			producerCount++
			callback, ok := callbacks.valueProducer(destination.meta.id, index)
			if !ok || callback == nil {
				return false
			}
		}
	}
	if len(callbacks.valueProducers) != producerCount {
		return false
	}

	var flagCompletionCount int
	for _, flag := range acceptance.input.Flags {
		completion, ok := flag.Completion()
		if !ok || completion.kind == completionDeclarationKindNative {
			continue
		}
		flagCompletionCount++
		callback, ok := callbacks.flagCompletion(flag.meta.id)
		if !ok {
			return false
		}
		if !callback.validFor(completion.kind) {
			return false
		}
	}
	if len(callbacks.completions.flags) != flagCompletionCount {
		return false
	}

	var argumentCompletionCount int
	for _, term := range acceptance.input.ArgumentTerms {
		completion, ok := term.Completion()
		if !ok || completion.kind == completionDeclarationKindNative {
			continue
		}
		argumentCompletionCount++
		callback, ok := callbacks.argumentCompletion(term.meta.id)
		if !ok {
			return false
		}
		if !callback.validFor(completion.kind) {
			return false
		}
	}
	if len(callbacks.completions.arguments) != argumentCompletionCount {
		return false
	}

	if len(callbacks.valueDomains) != len(acceptance.input.ValueDomains) {
		return false
	}
	for index, domain := range acceptance.input.ValueDomains {
		_, dynamic := domain.DynamicDefinition()
		callback, present := callbacks.valueDomain(index)
		if dynamic != present {
			return false
		}
		if dynamic && callback == nil {
			return false
		}
	}

	if len(callbacks.commandProviders) != len(acceptance.input.Providers) {
		return false
	}
	for _, provider := range acceptance.input.Providers {
		callback, ok := callbacks.commandProvider(provider.meta.id)
		if !ok || callback == nil {
			return false
		}
	}

	return true
}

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
