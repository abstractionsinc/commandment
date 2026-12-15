package cli

import "slices"

type dialectDirectiveDefinition struct {
	kind          dialectDirectiveKind
	flagOrder     FlagOrder
	clustering    ShortFlagClustering
	matching      NameMatching
	normalization NameNormalization
	dashless      DashlessFlagMode
	tokens        []string
	enabled       bool
	placement     FlagPlacement
}

func staticDialectDirectiveDefinition(value dialectDirectiveDraft) (dialectDirectiveDefinition, bool) {
	if !value.valid {
		return dialectDirectiveDefinition{}, false
	}
	directive := dialectDirectiveDefinition{
		kind:          value.kind,
		flagOrder:     value.flagOrder,
		clustering:    value.clustering,
		matching:      value.matching,
		normalization: value.normalization,
		dashless:      value.dashless,
		tokens:        value.tokens,
		enabled:       value.enabled,
		placement:     value.placement,
	}

	return directive, true
}

// FlagOrder selects whether flags must precede positional arguments or may be interspersed with
// them.
type FlagOrder uint8

func (o FlagOrder) valid() bool {
	return o == FlagOrderBeforeArguments || o == FlagOrderInterspersed
}

const (
	// FlagOrderUnknown is the unspecified flag-order value.
	FlagOrderUnknown FlagOrder = iota

	// FlagOrderBeforeArguments requires flags to appear before positional arguments in a command.
	//
	FlagOrderBeforeArguments

	// FlagOrderInterspersed allows flags and positional arguments to be interspersed.
	FlagOrderInterspersed
)

// ShortFlagClustering selects whether adjacent short flag spellings may be parsed as a cluster.
type ShortFlagClustering uint8

func (c ShortFlagClustering) valid() bool {
	return c == ShortFlagClusteringDisabled || c == ShortFlagClusteringEnabled
}

const (
	// ShortFlagClusteringUnknown is the unspecified short-flag clustering mode.
	ShortFlagClusteringUnknown ShortFlagClustering = iota

	// ShortFlagClusteringDisabled requires short flags to be parsed individually.
	ShortFlagClusteringDisabled

	// ShortFlagClusteringEnabled allows adjacent short flag spellings to be parsed as one cluster.
	ShortFlagClusteringEnabled
)

// NameMatching selects how command or flag names are matched after normalization.
type NameMatching uint8

func (m NameMatching) valid() bool {
	return m == NameMatchingExact || m == NameMatchingUniquePrefix
}

const (
	// NameMatchingUnknown is the unspecified name-matching mode.
	NameMatchingUnknown NameMatching = iota

	// NameMatchingExact requires the normalized input to equal the normalized declared name.
	NameMatchingExact

	// NameMatchingUniquePrefix accepts a normalized input prefix only when it selects one declared
	// name uniquely.
	NameMatchingUniquePrefix
)

// NameNormalization selects how command or flag names are normalized before matching.
type NameNormalization uint8

func (n NameNormalization) valid() bool {
	return n == NameNormalizationExact || n == NameNormalizationASCIICaseFold
}

const (
	// NameNormalizationUnknown is the unspecified name-normalization mode.
	NameNormalizationUnknown NameNormalization = iota
	// NameNormalizationExact preserves declared name text for matching.
	NameNormalizationExact
	// NameNormalizationASCIICaseFold matches names after ASCII case folding.
	NameNormalizationASCIICaseFold
)

// DashlessFlagMode selects whether command grammar recognizes dashless short-flag clusters.
type DashlessFlagMode uint8

func (m DashlessFlagMode) valid() bool {
	return m == DashlessFlagModeDisabled || m == DashlessFlagModeInitialCluster
}

const (
	// DashlessFlagModeUnknown is the unspecified dashless-flag mode.
	DashlessFlagModeUnknown DashlessFlagMode = iota

	// DashlessFlagModeDisabled disables dashless short-flag recognition.
	DashlessFlagModeDisabled

	// DashlessFlagModeInitialCluster allows an initial cluster of short flags without the usual
	// leading dash.
	DashlessFlagModeInitialCluster
)

// FlagPlacement selects whether a flag belongs only to its declaring command or is visible
// throughout that command subtree.
type FlagPlacement uint8

const (
	// FlagPlacementUnknown is the unspecified flag-placement value.
	FlagPlacementUnknown FlagPlacement = iota

	// FlagPlacementCommand limits the flag spelling to its declaring command.
	FlagPlacementCommand

	// FlagPlacementSubtree makes the flag spelling available throughout the declaring command subtree.
	FlagPlacementSubtree
)

// Dialect declares command grammar such as flag ordering, name matching and normalization,
// end-of-options tokens, response files, and default flag placement. It is valid only during the
// owning command declaration callback; its zero value and retained, concurrent, or post-callback
// use are invalid.
type Dialect struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// FlagOrder sets the command dialect's positional relationship between flags and arguments.
func (d *Dialect) FlagOrder(order FlagOrder) {
	directive := dialectDirectiveDraft{
		kind:      dialectDirectiveFlagOrder,
		flagOrder: order,
		valid:     true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// ShortFlagClustering sets whether short flag spellings may cluster.
func (d *Dialect) ShortFlagClustering(clustering ShortFlagClustering) {
	directive := dialectDirectiveDraft{
		kind:       dialectDirectiveShortFlagClustering,
		clustering: clustering,
		valid:      true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// FlagMatching sets how normalized flag names are matched.
func (d *Dialect) FlagMatching(matching NameMatching) {
	directive := dialectDirectiveDraft{
		kind:     dialectDirectiveFlagMatching,
		matching: matching,
		valid:    true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// CommandMatching sets how normalized command names are matched.
func (d *Dialect) CommandMatching(matching NameMatching) {
	directive := dialectDirectiveDraft{
		kind:     dialectDirectiveCommandMatching,
		matching: matching,
		valid:    true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// FlagNormalization sets name normalization for flags before matching.
func (d *Dialect) FlagNormalization(normalization NameNormalization) {
	directive := dialectDirectiveDraft{
		kind:          dialectDirectiveFlagNormalization,
		normalization: normalization,
		valid:         true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// CommandNormalization sets name normalization for commands before matching.
func (d *Dialect) CommandNormalization(normalization NameNormalization) {
	directive := dialectDirectiveDraft{
		kind:          dialectDirectiveCommandNormalization,
		normalization: normalization,
		valid:         true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// DashlessFlags sets the command's dashless short-flag policy.
func (d *Dialect) DashlessFlags(mode DashlessFlagMode) {
	directive := dialectDirectiveDraft{
		kind:     dialectDirectiveDashlessFlags,
		dashless: mode,
		valid:    true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// EndOfOptions replaces the dialect's recognized end-of-options tokens with tokens in the supplied
// order.
func (d *Dialect) EndOfOptions(tokens ...string) {
	directive := dialectDirectiveDraft{
		kind:   dialectDirectiveEndOfOptions,
		tokens: append([]string(nil), tokens...),
		valid:  true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// ResponseFiles enables or disables response-file expansion for the command dialect.
func (d *Dialect) ResponseFiles(enabled bool) {
	directive := dialectDirectiveDraft{
		kind:    dialectDirectiveResponseFiles,
		enabled: enabled,
		valid:   true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

// DefaultFlagPlacement sets the placement used by flags that do not declare an explicit placement
// option.
func (d *Dialect) DefaultFlagPlacement(placement FlagPlacement) {
	directive := dialectDirectiveDraft{
		kind:      dialectDirectiveDefaultFlagPlacement,
		placement: placement,
		valid:     true,
	}
	stageDialectDirective(d.session, d.profile, directive)
}

type dialectDirectiveKind uint8

const (
	dialectDirectiveInvalid dialectDirectiveKind = iota
	dialectDirectiveFlagOrder
	dialectDirectiveShortFlagClustering
	dialectDirectiveFlagMatching
	dialectDirectiveCommandMatching
	dialectDirectiveFlagNormalization
	dialectDirectiveCommandNormalization
	dialectDirectiveDashlessFlags
	dialectDirectiveEndOfOptions
	dialectDirectiveResponseFiles
	dialectDirectiveDefaultFlagPlacement
)

func stageDialectDirective(session *declarationSession, profile grammarProfileCaseRef, directive dialectDirectiveDraft) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		record := dialectDirectiveDraft{
			position:      position,
			command:       command,
			profile:       profile,
			kind:          directive.kind,
			flagOrder:     directive.flagOrder,
			clustering:    directive.clustering,
			matching:      directive.matching,
			normalization: directive.normalization,
			dashless:      directive.dashless,
			tokens:        append([]string(nil), directive.tokens...),
			enabled:       directive.enabled,
			placement:     directive.placement,
			valid:         directive.valid,
		}
		draft.dialectDirectives.append(draft, record)
	})
}

func (p declarationPlan) dialect(initial dialectInput, commandIndex, profileIndex int) (dialectInput, error) {
	source := p.draft
	result := initial
	var endOfOptionsConfigured bool
	for index := range len(p.records) {
		record := p.records[index]
		if record.kind != declarationRecordDialectDirective {
			continue
		}
		if record.commandIndex != commandIndex {
			continue
		}
		if record.profileIndex != profileIndex {
			continue
		}
		directive, ok := staticDialectDirectiveDefinition(source.dialectDirectives.entries[record.familyIndex].value)
		if !ok {
			return dialectInput{}, errStaticDeclarationRejected
		}
		result, endOfOptionsConfigured, ok = applyDialectDirective(result, directive, endOfOptionsConfigured)
		if !ok {
			return dialectInput{}, errStaticDeclarationRejected
		}
	}
	if !validDialectInput(result) {
		return dialectInput{}, errStaticDeclarationRejected
	}
	return result, nil
}

// NameNormalization is the private lexical normalization policy used by
// compiled grammar. It is locale-independent and narrower than completion matching.

// NameMatching is the private command/flag recognition policy.

// dialect is the fully inherited grammar dialect for one command. Acceptance
// owns inheritance; invocation analysis consumes only this frozen effective value.
type dialect struct {
	commandMatching      NameMatching
	commandNormalization NameNormalization
	flagMatching         NameMatching
	flagNormalization    NameNormalization
	flagOrder            FlagOrder
	shortClustering      ShortFlagClustering
	dashlessFlags        DashlessFlagMode
	defaultFlagPlacement FlagPlacement
	endOfOptions         []string
	responseFiles        bool
}

type dialectInput struct {
	CommandMatching      NameMatching
	CommandNormalization NameNormalization
	FlagMatching         NameMatching
	FlagNormalization    NameNormalization
	FlagOrder            FlagOrder
	ShortClustering      ShortFlagClustering
	// DashlessFlags is the already-resolved effective dashless recognition
	// mode for this command. Public declaration inheritance and the root
	// initial value are resolved by the owning cli acceptance boundary before
	// this private semantic value is constructed.
	DashlessFlags        DashlessFlagMode
	DefaultFlagPlacement FlagPlacement
	EndOfOptions         []string

	// ResponseFiles is the already-resolved effective recognition state for
	// this command. Public declaration inheritance and the root initial value
	// are resolved by the owning cli acceptance boundary before this private
	// semantic value is constructed.
	ResponseFiles bool
}

func validDialectInput(input dialectInput) bool {
	if input.CommandMatching == NameMatchingUnknown {
		return false
	}
	if input.CommandNormalization == NameNormalizationUnknown {
		return false
	}
	if input.FlagMatching == NameMatchingUnknown {
		return false
	}
	if input.FlagNormalization == NameNormalizationUnknown {
		return false
	}
	if input.FlagOrder == FlagOrderUnknown {
		return false
	}
	if input.ShortClustering == ShortFlagClusteringUnknown {
		return false
	}
	if input.DashlessFlags == DashlessFlagModeUnknown {
		return false
	}
	if input.DefaultFlagPlacement == FlagPlacementUnknown {
		return false
	}
	return !slices.Contains(input.EndOfOptions, "")
}

func acceptDialect(input dialectInput) dialect {
	end := append([]string(nil), input.EndOfOptions...)
	result := dialect{
		commandMatching:      input.CommandMatching,
		commandNormalization: input.CommandNormalization,
		flagMatching:         input.FlagMatching,
		flagNormalization:    input.FlagNormalization,
		flagOrder:            input.FlagOrder,
		shortClustering:      input.ShortClustering,
		dashlessFlags:        input.DashlessFlags,
		defaultFlagPlacement: input.DefaultFlagPlacement,
		endOfOptions:         end,
		responseFiles:        input.ResponseFiles,
	}

	return result
}

func (d dialect) EndOfOptions() []string { return append([]string(nil), d.endOfOptions...) }

func (d dialect) project() (CommandDialect, error) {
	if !dialectValid(d) {
		return CommandDialect{}, errInvalidModelTopology
	}
	endOfOptions := slices.Clone(d.endOfOptions)
	projected := CommandDialect{
		FlagOrder:            d.flagOrder,
		ShortFlagClustering:  d.shortClustering,
		FlagMatching:         d.flagMatching,
		CommandMatching:      d.commandMatching,
		FlagNormalization:    d.flagNormalization,
		CommandNormalization: d.commandNormalization,
		DashlessFlags:        d.dashlessFlags,
		EndOfOptions:         endOfOptions,
		ResponseFiles:        d.responseFiles,
	}
	return projected, nil
}

// Equal reports semantic equality of two fully resolved dialects.
func (d dialect) Equal(other dialect) bool {
	return d.commandMatching == other.commandMatching &&
		d.commandNormalization == other.commandNormalization &&
		d.flagMatching == other.flagMatching &&
		d.flagNormalization == other.flagNormalization &&
		d.flagOrder == other.flagOrder &&
		d.shortClustering == other.shortClustering &&
		d.dashlessFlags == other.dashlessFlags &&
		d.defaultFlagPlacement == other.defaultFlagPlacement &&
		slices.Equal(d.endOfOptions, other.endOfOptions) &&
		d.responseFiles == other.responseFiles
}
