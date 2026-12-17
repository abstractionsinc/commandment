package cli

import (
	"slices"
	"strconv"
	"time"
)

// ArgumentTermKind classifies positional-term ownership grammar. Its zero value is the
// unknown/unset classification.
type ArgumentTermKind uint8

const (
	// ArgumentTermUnknown means no positional-term kind is specified.
	ArgumentTermUnknown ArgumentTermKind = iota
	// ArgumentTermValue is a scalar value-producing positional term.
	ArgumentTermValue
	// ArgumentTermSequence is a repeated/sequence value-producing term whose owned elements preserve
	// input order.
	ArgumentTermSequence
	// ArgumentTermLiteral is a required literal grammar term and creates no value destination.
	ArgumentTermLiteral
	// ArgumentTermTokens is a bounded token-language term described by TokenLanguage syntax.
	ArgumentTermTokens
	// ArgumentTermRemainder owns the remaining positional input at the form's transfer boundary.
	ArgumentTermRemainder
	// ArgumentTermPassThrough owns pass-through positional input at the form's transfer boundary.
	ArgumentTermPassThrough
)

// Schema is the detached static semantic projection of a compiled Application. It contains
// only statically compiled information: it does not execute command providers or
// invocation-scoped value-domain providers. Commandment-produced snapshots are referentially
// closed, share no caller-mutable state with the Application or other snapshots, and may be
// freely mutated by the caller without changing application semantics. Identity-bearing
// subjects live in maps, ordered relationships live in slices, and CommandOrder is the
// canonical whole-schema command traversal order.
type Schema struct {
	EvaluatedRelease string
	Localization     Localization

	Root         CommandID
	CommandOrder []CommandID
	Commands     map[CommandID]CommandSchema

	CommandEntries   map[CommandEntryID]CommandEntrySchema
	ActionEntries    map[ActionEntryID]ActionEntrySchema
	CommandDefaults  map[CommandDefaultID]CommandDefaultSchema
	CommandProviders map[CommandProviderID]CommandProviderSchema

	Flags              map[FlagID]FlagSchema
	FlagSpellings      map[FlagSpellingID]FlagSpellingSchema
	ArgumentForms      map[ArgumentFormID]ArgumentFormSchema
	ArgumentTerms      map[ArgumentTermID]ArgumentTermSchema
	Values             map[ValueID]ValueSchema
	Facts              map[ValueID]FactSchema
	EnvironmentInputs  map[EnvironmentInputID]EnvironmentInputSchema
	ValueDomains       []ValueDomainSchema
	ValueDomainEntries map[ValueDomainEntryID]ValueDomainEntrySchema

	SignalPolicies  map[SignalPolicyID]SignalPolicySchema
	SignalEndpoints map[SignalEndpointID]SignalEndpoint
}

// CommandID identifies one command in the compiled application artifact model. Static command IDs
// remain stable across detached artifacts from the same compiled Application.
type CommandID uint32

// CommandEntryID identifies one command-entry declaration in the compiled application artifact
// model. Zero means no such relationship.
type CommandEntryID uint32

// CommandDefaultID identifies one default-command declaration in the compiled application artifact
// model. Zero means no such relationship.
type CommandDefaultID uint32

// ActionEntryID identifies one intrinsic-action entry declaration in the compiled application
// artifact model. Zero means no such relationship.
type ActionEntryID uint32

// CommandProviderID identifies one command-provider declaration in the compiled application
// artifact model. Zero means no such relationship.
type CommandProviderID uint32

// FlagID identifies one flag declaration in the compiled application artifact model. Zero means no
// such relationship.
type FlagID uint32

// FlagSpellingID identifies one exact flag-spelling declaration in the compiled application
// artifact model. Zero means no such relationship.
type FlagSpellingID uint32

// ArgumentFormID identifies one argument-form declaration in the compiled application artifact
// model. Zero means no such relationship.
type ArgumentFormID uint32

// ArgumentTermID identifies one argument-term declaration in the compiled application artifact
// model. Zero means no such relationship.
type ArgumentTermID uint32

// EnvironmentInputID identifies one environment-input declaration in the compiled application
// artifact model. Zero means no such relationship.
type EnvironmentInputID uint32

// ValueDomainEntryID identifies one finite-domain entry declaration in the compiled application
// artifact model. Zero means no such relationship.
type ValueDomainEntryID uint32

// GrammarProfileID identifies one grammar-profile branch in the compiled application artifact
// model. Zero also denotes declarations common to every profile branch.
type GrammarProfileID uint32

// ValueCandidateID identifies one candidate within its owning detached invocation result. It is
// result-local identity; zero means no candidate relationship.
type ValueCandidateID uint32

// CommandEntryKind classifies how a command entry relates to its target command. Its zero value is
// the unknown/unset classification.
type CommandEntryKind uint8

const (
	// CommandEntryUnknown means no command-entry relationship kind is specified.
	CommandEntryUnknown CommandEntryKind = iota
	// CommandEntryCanonical identifies the canonical lexical entry of its target command.
	CommandEntryCanonical
	// CommandEntryAlias identifies an alternate lexical entry for its target command.
	CommandEntryAlias
	// CommandEntryShortcut identifies an entry that selects a target command and may inject declared
	// arguments/defaults.
	CommandEntryShortcut
)

// ActionEntryKind classifies the lexical shape of an intrinsic-action entry. Its zero value is the
// unknown/unset classification.
type ActionEntryKind uint8

const (
	// ActionEntryUnknown means no intrinsic-action entry kind is specified.
	ActionEntryUnknown ActionEntryKind = iota
	// ActionEntryFlag identifies an intrinsic action triggered by flag syntax.
	ActionEntryFlag
	// ActionEntryCommand identifies an intrinsic action triggered by command syntax.
	ActionEntryCommand
)

// NameMatchKind classifies the lexical name-match result. Its zero value is the unknown/unset
// classification.
type NameMatchKind uint8

const (
	// NameMatchKindUnknown means no name-match classification is available.
	NameMatchKindUnknown NameMatchKind = iota
	// NameMatchKindExact means the analyzed spelling exactly matched the declaration under its
	// normalization rules.
	NameMatchKindExact
	// NameMatchKindUniquePrefix means the spelling selected one declaration by an unambiguous accepted
	// prefix.
	NameMatchKindUniquePrefix
)

// CommandSelectionStepKind classifies the relationship that caused a command-selection step. Its
// zero value is the unknown/unset classification.
type CommandSelectionStepKind uint8

const (
	// CommandSelectionStepUnknown means no causal selection relationship is specified.
	CommandSelectionStepUnknown CommandSelectionStepKind = iota
	// CommandSelectionStepEntry records command selection through an explicit command entry.
	CommandSelectionStepEntry
	// CommandSelectionStepDefault records command selection through a default-command declaration.
	CommandSelectionStepDefault
)

// CommandSelectionStep records one causal command-selection relationship. Kind selects Entry versus
// Default; Input is the source origin when selection was input-caused, and Commands preserves the
// ordered command segment produced by the step.
type CommandSelectionStep struct {
	Kind CommandSelectionStepKind

	Entry   CommandEntryID
	Default CommandDefaultID
	Input   InputOriginID

	Commands []CommandID
}

// CommandSelection records canonical command selection: Root, Selected, canonical Path, and ordered
// causal Steps. It does not duplicate lexical spelling or match observations.
type CommandSelection struct {
	Root     CommandID
	Selected CommandID
	Path     []CommandID
	Steps    []CommandSelectionStep
}

// DefaultCommandSelectionOutcome classifies the aggregate default-command-selection outcome. Its
// zero value is the unknown/unset classification.
type DefaultCommandSelectionOutcome uint8

const (
	// DefaultCommandSelectionUnknown means the aggregate selection state is unavailable.
	DefaultCommandSelectionUnknown DefaultCommandSelectionOutcome = iota
	// DefaultCommandSelectionNotEvaluated means default selection was bypassed or had not been
	// semantically evaluated.
	DefaultCommandSelectionNotEvaluated
	// DefaultCommandSelectionNone means default selection was evaluated and no default applied.
	DefaultCommandSelectionNone
	// DefaultCommandSelectionSelected means exactly one applicable default selected a command.
	DefaultCommandSelectionSelected
	// DefaultCommandSelectionAmbiguous means multiple applicable defaults prevented a unique
	// selection.
	DefaultCommandSelectionAmbiguous
	// DefaultCommandSelectionBlocked means otherwise relevant default selection was prevented by
	// blocking semantics.
	DefaultCommandSelectionBlocked
)

// DefaultCommandSelection is the aggregate result of default-child selection at one
// command-selection point. Status distinguishes not evaluated from evaluated-with-none, selected,
// ambiguous, and blocked outcomes; the ID slices preserve candidate/applicable/blocked order.
type DefaultCommandSelection struct {
	Outcome DefaultCommandSelectionOutcome

	Candidates []CommandDefaultID
	Applicable []CommandDefaultID
	Blocked    []CommandDefaultID
	Selected   CommandDefaultID
}

// ValueID identifies one value destination in the compiled application artifact model. Zero means
// no such relationship.
type ValueID uint32

// ValueKind classifies the public value representation shape. Its zero value is the unknown/unset
// classification.
type ValueKind uint8

const (
	// ValueKindUnknown means no public value representation kind is specified.
	ValueKindUnknown ValueKind = iota
	// ValueKindBool represents a boolean value.
	ValueKindBool
	// ValueKindCount represents a count value.
	ValueKindCount
	// ValueKindInt represents a signed integer value.
	ValueKindInt
	// ValueKindUint represents an unsigned integer value.
	ValueKindUint
	// ValueKindString represents a string value.
	ValueKindString
	// ValueKindSequence represents an ordered sequence value.
	ValueKindSequence
	// ValueKindKeyed represents a keyed value with structural key/value entries.
	ValueKindKeyed
	// ValueKindCustom represents a named application-defined semantic value type.
	ValueKindCustom
)

// ValueType describes the public semantic type of a destination or literal. Kind selects the
// built-in shape; Name distinguishes named/custom public types when the kind requires it.
type ValueType struct {
	Kind ValueKind
	Name string
}

// DeclarationKind classifies the exact typed identity carried by DeclarationIdentity. Its zero
// value is the unknown/unset classification.
type DeclarationKind uint8

const (
	// DeclarationKindUnknown means DeclarationIdentity carries no exact declaration kind.
	DeclarationKindUnknown DeclarationKind = iota
	// DeclarationKindCommandEntry means DeclarationIdentity carries a CommandEntryID.
	DeclarationKindCommandEntry
	// DeclarationKindActionEntry means DeclarationIdentity carries an ActionEntryID.
	DeclarationKindActionEntry
	// DeclarationKindFlag means DeclarationIdentity carries a FlagID.
	DeclarationKindFlag
	// DeclarationKindFlagSpelling means DeclarationIdentity carries a FlagSpellingID.
	DeclarationKindFlagSpelling
	// DeclarationKindArgumentForm means DeclarationIdentity carries an ArgumentFormID.
	DeclarationKindArgumentForm
	// DeclarationKindArgumentTerm means DeclarationIdentity carries an ArgumentTermID.
	DeclarationKindArgumentTerm
	// DeclarationKindEnvironmentInput means DeclarationIdentity carries an EnvironmentInputID.
	DeclarationKindEnvironmentInput
	// DeclarationKindValueDomainEntry means DeclarationIdentity carries a ValueDomainEntryID.
	DeclarationKindValueDomainEntry
	// DeclarationKindCommand means DeclarationIdentity carries a CommandID.
	DeclarationKindCommand
)

// DeclarationIdentity is the closed heterogeneous carrier for exact declaration identity. It is not
// a universal declaration-ID namespace: exactly one typed ID field is nonzero and must agree with
// Kind. Presentation strings never substitute for this machine identity.
type DeclarationIdentity struct {
	Kind DeclarationKind

	Command      CommandID
	CommandEntry CommandEntryID
	ActionEntry  ActionEntryID

	Flag         FlagID
	FlagSpelling FlagSpellingID

	ArgumentForm ArgumentFormID
	ArgumentTerm ArgumentTermID

	EnvironmentInput EnvironmentInputID
	ValueDomainEntry ValueDomainEntryID
}

// DeclarationReplacement describes one direct source-to-target migration relationship. Target is
// authoritative exact identity; Presentation is derived display text and is not replacement
// authority. TargetDeprecatedDuringMigration is the relationship-specific static fact about the
// target during the source migration interval; chains remain ordinary direct relationships.
type DeclarationReplacement struct {
	Target DeclarationIdentity

	Presentation string

	TargetDeprecatedDuringMigration bool
}

// Reachability classifies a static reachability conclusion independently of lifecycle. Its zero
// value is the unknown/unset classification.
type Reachability uint8

const (
	// ReachabilityUnknown means static analysis has no reachability conclusion for the effect.
	ReachabilityUnknown Reachability = iota
	// ReachabilityReachable means the semantic effect is statically reachable.
	ReachabilityReachable
	// ReachabilityUnreachable means the semantic effect is independently impossible.
	ReachabilityUnreachable
	// ReachabilityInherited means the effect is unreachable only because an enclosing semantic effect
	// is unreachable.
	ReachabilityInherited
)

// CommandDialect describes the effective lexical grammar attached to a command or grammar profile,
// including matching, normalization, flag placement syntax, end-of-options markers, and
// response-file recognition.
type CommandDialect struct {
	FlagOrder FlagOrder

	ShortFlagClustering ShortFlagClustering

	FlagMatching    NameMatching
	CommandMatching NameMatching

	FlagNormalization    NameNormalization
	CommandNormalization NameNormalization

	DashlessFlags DashlessFlagMode

	EndOfOptions  []string
	ResponseFiles bool
}

// GrammarProfile describes one statically compiled mutually exclusive grammar branch. A
// profile changes Commandment grammar/declarations for its command without changing that
// command's semantic identity, handler, middleware, lifecycle, or presentation identity.
type GrammarProfile struct {
	ID GrammarProfileID

	Value  string
	Origin DeclarationOrigin

	Reachability Reachability
	Dialect      CommandDialect
}

// GrammarProfileSet describes a command's finite grammar-profile switch. Selector chooses among
// Cases, Default is the fallback branch, Profiles resolves branch IDs, and DefaultRedundant records
// the static fact that the default can never affect selection. Zero profile IDs on declarations
// mean common to every branch.
type GrammarProfileSet struct {
	Selector ValueID

	Cases    []GrammarProfileID
	Default  GrammarProfileID
	Profiles map[GrammarProfileID]GrammarProfile

	DefaultRedundant bool
}

// HelpCommandGroupEntryKind classifies the declaration relationship stored in a help command-group
// entry. Its zero value is the unknown/unset classification.
type HelpCommandGroupEntryKind uint8

const (
	// HelpCommandGroupEntryUnknown means no help-group entry relationship is specified.
	HelpCommandGroupEntryUnknown HelpCommandGroupEntryKind = iota
	// HelpCommandGroupEntryCommandEntry relates the help row to an exact CommandEntry declaration.
	HelpCommandGroupEntryCommandEntry
	// HelpCommandGroupEntryCommandProvider relates the help row to a command-provider slot; provider
	// output itself is not materialized by Schema.
	HelpCommandGroupEntryCommandProvider
)

// HelpCommandGroupEntrySchema is one ordered member of a static command help group. Kind determines
// whether CommandEntry or Provider is authoritative; Profile records profile ownership.
type HelpCommandGroupEntrySchema struct {
	Kind HelpCommandGroupEntryKind

	CommandEntry CommandEntryID
	Provider     CommandProviderID
	Profile      GrammarProfileID
}

// HelpCommandGroupSchema describes one static command help group. Entries preserve the group's
// deterministic declaration/rendering relationship order.
type HelpCommandGroupSchema struct {
	Kind    HelpGroupKind
	Title   string
	Order   HelpGroupOrder
	Profile GrammarProfileID
	Entries []HelpCommandGroupEntrySchema
}

// HelpFlagGroupSchema describes one static flag help group. Flags is the deterministic ordered
// relationship to the group's flag declarations.
type HelpFlagGroupSchema struct {
	Kind    HelpGroupKind
	Title   string
	Order   HelpGroupOrder
	Profile GrammarProfileID
	Flags   []FlagID
}

// HelpSchema is the static help-group projection owned by a command. It records grouping and
// ordering relationships without becoming a separate declaration registry.
type HelpSchema struct {
	CommandGroups []HelpCommandGroupSchema
	FlagGroups    []HelpFlagGroupSchema
}

// CommandShortcutDefaultSchema describes one default injected by a command shortcut. A nonzero
// Destination selects the typed semantic Value branch; a nonempty Spelling selects the lexical
// Values branch. The branches are mutually exclusive.
type CommandShortcutDefaultSchema struct {
	Destination ValueID
	Value       ValueDefault

	Spelling string
	Values   []ValueLiteral
}

// CommandEntrySchema describes one exact command-entry declaration: canonical entry, alias, or
// shortcut. ID is stable for the compiled Application; Parent owns the entry. TargetPath is the
// canonical command relationship, shortcut Args/AppendArgs/Defaults preserve declared input order,
// and Replacement points from this declaration to its direct replacement. A zero-value record is
// not a published declaration.
type CommandEntrySchema struct {
	ID     CommandEntryID
	Parent CommandID
	Kind   CommandEntryKind
	Origin DeclarationOrigin

	DeclarationIndex int
	Profile          GrammarProfileID

	Name       string
	TargetPath []CommandID

	Description Description
	Examples    []Example

	Args       []string
	AppendArgs []string
	Defaults   []CommandShortcutDefaultSchema

	Hidden bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ActionEntrySchema describes one exact intrinsic-action entry declaration. Kind selects flag
// versus command shape, Action is the intrinsic action triggered by the entry, and Replacement
// points from this declaration to its direct replacement. A zero-value record is not a published
// declaration.
type ActionEntrySchema struct {
	ID     ActionEntryID
	Parent CommandID
	Kind   ActionEntryKind
	Action InvocationAction
	Origin DeclarationOrigin

	DeclarationIndex int

	Long    string
	Short   rune
	Literal string
	Name    string

	Placement FlagPlacement

	Description Description
	Hidden      bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// CommandDefaultSchema describes one static default-child selection declaration. Condition and
// Reachability describe the declaration's static applicability; aggregate runtime/default-selection
// outcomes are represented separately by DefaultCommandSelection.
type CommandDefaultSchema struct {
	ID     CommandDefaultID
	Parent CommandID
	Target CommandID
	Origin DeclarationOrigin

	DeclarationIndex int
	Profile          GrammarProfileID

	Condition    *ConditionExpression
	Reachability Reachability
}

// CommandProviderSchema describes one statically declared command-provider slot. The provider
// itself is not executed by Schema; Dependencies are the values required before materialization,
// and Profile records branch ownership. Accepted provider output receives operation-local identity
// only when a materializing operation commits it.
type CommandProviderSchema struct {
	Discovery bool

	ID     CommandProviderID
	Parent CommandID

	DeclarationIndex int
	Profile          GrammarProfileID

	Dependencies []ValueID
}

// CommandSchema is the canonical static record for one command. CanonicalEntry, Parent, Children,
// and the owner-local ID slices form the command/declaration graph; Children and declaration slices
// preserve their contractual order. Access is the statically declared execution-access projection.
// Provider output and invocation-scoped dynamic declarations are absent from Schema until another
// operation materializes them.
type CommandSchema struct {
	ID             CommandID
	CanonicalEntry CommandEntryID
	Parent         CommandID
	Children       []CommandID

	Origin DeclarationOrigin

	Name        string
	Path        []string
	Description Description
	Examples    []Example

	Hidden             bool
	Runnable           bool
	RequiresSubcommand bool
	LifecycleState     LifecycleState

	Dialect  *CommandDialect
	Profiles *GrammarProfileSet
	Help     HelpSchema
	Access   ExecutionAccess

	Flags         []FlagID
	Facts         []ValueID
	ArgumentForms []ArgumentFormID
	Values        []ValueID

	Conditions         []ConditionSchema
	Rules              []RuleSchema
	Advisories         []AdvisorySchema
	NoticeSuppressions []NoticeSuppressionSchema
	SignalPolicies     []SignalPolicyID

	Completion CompletionDeclarationCapabilities

	CommandEntries   []CommandEntryID
	ActionEntries    []ActionEntryID
	CommandDefaults  []CommandDefaultID
	CommandProviders []CommandProviderID
}

// FlagSpellingKind classifies one flag spelling as long, short, or exact literal syntax. Its zero
// value is the unknown/unset classification.
type FlagSpellingKind uint8

const (
	// FlagSpellingUnknown means no flag-spelling syntax kind is specified.
	FlagSpellingUnknown FlagSpellingKind = iota
	// FlagSpellingLong represents long-name flag syntax.
	FlagSpellingLong
	// FlagSpellingShort represents short-rune flag syntax.
	FlagSpellingShort
	// FlagSpellingLiteral represents an exact literal flag spelling.
	FlagSpellingLiteral
)

// FlagSpelling describes the lexical syntax of one flag spelling. FixedValue and ImplicitValue are
// detached structural typed contributions; Sensitive marks the spelling/value relationship for safe presentation
// and redaction.
type FlagSpelling struct {
	Kind FlagSpellingKind

	Text string

	ValueMode  FlagValueMode
	ValueForms []FlagValueForm

	Sensitive bool

	FixedValue    *ValueDefault
	ImplicitValue *ValueDefault
}

// FlagSchema describes one exact semantic flag declaration. Spellings is the ordered relationship
// to independently identified spelling declarations; Destination identifies the value it
// contributes to. Lifecycle and Replacement belong to the flag declaration itself, while
// spelling-local lifecycle/replacement lives on FlagSpellingSchema.
type FlagSchema struct {
	ID      FlagID
	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Destination ValueID
	Spellings   []FlagSpellingID

	ValueName string

	Description string
	Type        ValueType

	Occurrences         CountRange
	ValuesPerOccurrence CountRange
	Placement           FlagPlacement

	Required       bool
	Hidden         bool
	Sensitive      bool
	LocaleSelector bool

	Completion CompletionDeclarationCapabilities

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// FlagSpellingSchema describes one exact spelling declaration of a flag. ID independently
// identifies the spelling, Flag identifies its owning semantic flag, and Replacement is
// deliberately spelling-local and therefore narrower than flag replacement.
type FlagSpellingSchema struct {
	ShadowInherited bool

	ID     FlagSpellingID
	Flag   FlagID
	Origin DeclarationOrigin

	Spelling FlagSpelling
	Hidden   bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// FactSchema describes a statically declared fact destination. HasResolver distinguishes
// unresolved-required facts from resolver-backed facts; Dependencies are the resolver's declared
// value dependencies, and ResolverSensitive records sensitivity of resolver-produced data.
type FactSchema struct {
	ID ValueID

	HasResolver       bool
	ResolverSensitive bool
	Dependencies      []ValueID
}

// TokenLanguageSyntax is the detached structural syntax description for a bounded token language.
// Fragments preserve the authored fragment order.
type TokenLanguageSyntax struct {
	Fragments []string
}

// ArgumentFormSchema describes one exact positional argument form. Terms is the ordered ownership
// grammar for that form; Reachability is static analysis separate from lifecycle, and Replacement
// is the declaration's direct migration relationship.
type ArgumentFormSchema struct {
	ID      ArgumentFormID
	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Terms []ArgumentTermID

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
	Reachability   Reachability
}

// ArgumentTermSchema describes one exact positional term within an argument form. Kind selects
// its ownership grammar, Destination is present only for value-producing terms, Count and the
// grammar booleans describe token ownership, and Sensitive/SourceSensitive preserve
// Commandment redaction requirements. TokenLanguage and Completion are optional capability
// projections for the term.
type ArgumentTermSchema struct {
	Delegated         bool
	PreferSubcommands bool
	WrapperHelp       ValueID
	WrapperSpellings  []string

	ID     ArgumentTermID
	Form   ArgumentFormID
	Origin DeclarationOrigin

	Kind        ArgumentTermKind
	Destination ValueID

	Name    string
	Literal string

	Description string
	Type        ValueType
	Count       CountRange

	Optional        bool
	Greedy          bool
	Minimal         bool
	EndOfOptions    bool
	Hidden          bool
	Sensitive       bool
	SourceSensitive bool
	HyphenValues    HyphenValueMode

	TokenLanguage *TokenLanguageSyntax
	Completion    CompletionDeclarationCapabilities

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ValueDestinationKind classifies a value destination by storage/production role. Its zero value is
// the unknown/unset classification.
type ValueDestinationKind uint8

const (
	// ValueDestinationUnknown means no destination role is specified.
	ValueDestinationUnknown ValueDestinationKind = iota
	// ValueDestinationScalar is a scalar destination populated directly by contributions.
	ValueDestinationScalar
	// ValueDestinationSequence is an ordered sequence destination whose contributions compose in
	// semantic order.
	ValueDestinationSequence
	// ValueDestinationKeyed is a keyed destination with structural key/value contribution semantics.
	ValueDestinationKeyed
	// ValueDestinationOpaque is an application-defined destination without a public ValueType
	// representation.
	ValueDestinationOpaque
	// ValueDestinationDerived is a required derived destination computed from declared dependencies.
	ValueDestinationDerived
	// ValueDestinationOptionalDerived is a derived destination that may validly remain absent.
	ValueDestinationOptionalDerived
	// ValueDestinationFactRequired is a fact that must be supplied by the applicable invocation
	// contract.
	ValueDestinationFactRequired
	// ValueDestinationFactResolved is a typed invocation fact established by a declared resolver and dependencies.
	ValueDestinationFactResolved
)

// ValueSchema describes one statically declared destination and its production contract. Kind
// distinguishes scalar/sequence/keyed/opaque/derived/fact roles; HasType separates
// destinations with a public ValueType from opaque destinations. EnvironmentInputs and
// Dependencies are identity relationships. The Has* fields preserve absence versus an explicit
// zero/empty default, and sensitivity flags describe Commandment redaction of the
// corresponding production path.
type ValueSchema struct {
	ID      ValueID
	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Kind    ValueDestinationKind
	HasType bool
	Type    ValueType

	Required  bool
	Derived   bool
	Sensitive bool

	EnvironmentInputs []EnvironmentInputID

	HasStaticDefault   bool
	StaticDefault      ValueDefault
	HasComputedDefault bool
	HasInitialValue    bool

	ComputedDefaultSensitive bool
	DerivationSensitive      bool
	Dependencies             []ValueID
}

// EnvironmentInputSchema describes one host-environment contribution declaration. Name or prefix
// matching contributes to Destination using Contribution and optional Delimiter; Sensitive marks
// the host value as sensitive. It is static declaration data only and does not read the process
// environment.
type EnvironmentInputSchema struct {
	ID          EnvironmentInputID
	Command     CommandID
	Destination ValueID
	Origin      DeclarationOrigin
	Profile     GrammarProfileID

	Name   string
	Prefix bool

	Contribution ValueCandidateContribution
	Delimiter    string
	Sensitive    bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ValueDomainEntryKind classifies a finite-domain entry as canonical or alias. Its zero value is
// the unknown/unset classification.
type ValueDomainEntryKind uint8

const (
	// ValueDomainEntryUnknown means no finite-domain entry kind is specified.
	ValueDomainEntryUnknown ValueDomainEntryKind = iota
	// ValueDomainEntryCanonical is a canonical finite-domain value and may own description metadata.
	ValueDomainEntryCanonical
	// ValueDomainEntryAlias is an alternate name whose Canonical relationship identifies the canonical
	// entry.
	ValueDomainEntryAlias
)

// ValueDomainUseKind classifies which component of a destination consumes a finite value domain.
// Its zero value is the unknown/unset classification.
type ValueDomainUseKind uint8

const (
	// ValueDomainUseUnknown means no finite-domain consumer role is specified.
	ValueDomainUseUnknown ValueDomainUseKind = iota
	// ValueDomainUseDestination applies the domain to the destination value itself.
	ValueDomainUseDestination
	// ValueDomainUseSequenceElement applies the domain to each ordered sequence element.
	ValueDomainUseSequenceElement
	// ValueDomainUseMapKey applies the domain to keyed-value keys.
	ValueDomainUseMapKey
	// ValueDomainUseMapValue applies the domain to keyed-value values.
	ValueDomainUseMapValue
)

// ValueDomainUse identifies one semantic use of a finite value domain. Kind determines whether
// Destination itself, a sequence element, map key, or map value consumes the domain.
type ValueDomainUse struct {
	Destination ValueID
	Kind        ValueDomainUseKind
}

// ValueDomainSchema describes one static finite value domain without inventing a domain ID. Uses
// identifies every semantic consumer and Entries is the deterministic ordered relationship to exact
// ValueDomainEntryID declarations.
type ValueDomainSchema struct {
	Uses    []ValueDomainUse
	Entries []ValueDomainEntryID
}

// ValueDomainEntrySchema describes one exact finite-domain value or alias. Canonical entries own
// Description; aliases point to their canonical entry by ID and own no independent description.
// Hidden is presentation state, not availability, and Replacement is the direct declaration
// migration relationship.
type ValueDomainEntrySchema struct {
	ID     ValueDomainEntryID
	Kind   ValueDomainEntryKind
	Origin DeclarationOrigin

	Name      string
	Canonical ValueDomainEntryID

	Description Description
	Hidden      bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ConditionEffect classifies whether a condition controls availability or visibility. Its zero
// value is the unknown/unset classification.
type ConditionEffect uint8

const (
	// ConditionEffectUnknown means no condition effect is specified.
	ConditionEffectUnknown ConditionEffect = iota
	// ConditionEffectAvailability controls whether the target declaration can participate
	// semantically.
	ConditionEffectAvailability
	// ConditionEffectVisibility controls target presentation visibility without substituting for
	// availability.
	ConditionEffectVisibility
)

// ConditionExpressionKind classifies the operation represented by a ConditionExpression node. Its
// zero value is the unknown/unset classification.
type ConditionExpressionKind uint8

const (
	// ConditionExpressionUnknown means no condition operation is specified.
	ConditionExpressionUnknown ConditionExpressionKind = iota
	// ConditionExpressionResolved tests whether Destination has resolved semantic state.
	ConditionExpressionResolved
	// ConditionExpressionEqual compares Destination with the declared operand.
	ConditionExpressionEqual
	// ConditionExpressionNotEqual tests inequality with the declared operand.
	ConditionExpressionNotEqual
	// ConditionExpressionIn tests membership in the declared operand set.
	ConditionExpressionIn
	// ConditionExpressionNotIn tests non-membership in the declared operand set.
	ConditionExpressionNotIn
	// ConditionExpressionGreaterThan tests Destination against an exclusive lower bound.
	ConditionExpressionGreaterThan
	// ConditionExpressionAtLeast tests Destination against an inclusive lower bound.
	ConditionExpressionAtLeast
	// ConditionExpressionLessThan tests Destination against an exclusive upper bound.
	ConditionExpressionLessThan
	// ConditionExpressionAtMost tests Destination against an inclusive upper bound.
	ConditionExpressionAtMost
	// ConditionExpressionMatch tests Destination against Pattern.
	ConditionExpressionMatch
	// ConditionExpressionCommandSelected tests whether the Rule's owning command is selected.
	ConditionExpressionCommandSelected
	// ConditionExpressionContributedBy tests Destination provenance against Sources.
	ConditionExpressionContributedBy
	// ConditionExpressionAll requires every child condition to hold.
	ConditionExpressionAll
	// ConditionExpressionAny requires at least one child condition to hold.
	ConditionExpressionAny
	// ConditionExpressionNot negates its child condition.
	ConditionExpressionNot
)

// ValueLiteral is a detached typed literal used by static semantic artifacts. Sensitive marks
// content requiring Commandment redaction discipline; Redacted states that Text is already a
// safe redacted representation rather than the underlying sensitive value.
type ValueLiteral struct {
	Type ValueType
	Text string

	Sensitive bool
	Redacted  bool
}

// ValueDefault is the detached structural representation of one present concrete typed contribution (a default, fixed value, or implicit value).
// Presence is owned by the containing semantic record. HasRepresentation distinguishes a
// representable contribution from an intentionally unavailable representation; Scalar, Sequence, and
// Keyed are mutually shaped by destination type. Sensitive and Redacted preserve safe-display state.
type ValueDefault struct {
	Sensitive         bool
	HasRepresentation bool
	Redacted          bool

	Scalar   *ValueLiteral
	Sequence *ValueSequenceLiteral
	Keyed    *ValueKeyedLiteral
}

// ValueSequenceLiteral is an ordered detached sequence literal. Elements preserves semantic element
// order.
type ValueSequenceLiteral struct {
	ElementType ValueType
	Elements    []ValueLiteral
}

// ValueKeyedLiteral is a detached keyed literal with explicit key and value types. Entries
// preserves deterministic semantic entry order rather than map iteration order.
type ValueKeyedLiteral struct {
	KeyType   ValueType
	ValueType ValueType
	Entries   []ValueKeyedEntry
}

// ValueKeyedEntry is one ordered key/value pair in a ValueKeyedLiteral.
type ValueKeyedEntry struct {
	Key   ValueLiteral
	Value ValueLiteral
}

// ConditionExpression is a detached condition tree. Kind determines which of Destination, Pattern,
// Operands, Sources, or Children are meaningful. Sensitive marks the condition as containing or
// depending on sensitive semantic data.
type ConditionExpression struct {
	Kind          ConditionExpressionKind
	Destination   ValueID
	Pattern       string
	Operands      []ValueOperand
	ProducerKinds []ValueProducerKind
	Children      []ConditionExpression

	Sensitive bool
}

// ConditionSchema attaches one availability or visibility condition to an exact
// DeclarationIdentity. Reachability is the static conclusion for this condition effect and remains
// distinct from declaration lifecycle.
type ConditionSchema struct {
	Target DeclarationIdentity
	Effect ConditionEffect

	Expression   ConditionExpression
	Reachability Reachability
	Profile      GrammarProfileID
}

// RuleKind classifies the built-in or custom validation semantics of a RuleSchema. Its zero value
// is the unknown/unset classification.
type RuleKind uint8

func (k RuleKind) valid() bool { return k >= RuleCustom && k <= RuleAtLeastOne }

const (
	// RuleUnknown means no rule semantics are specified.
	RuleUnknown RuleKind = iota
	// RuleCustom means validation is performed by the declared custom rule callback.
	RuleCustom
	// RuleRequire means the subject is required.
	RuleRequire
	// RuleForbid means the subject is forbidden.
	RuleForbid
	// RuleNotEmpty means the subject must not be empty.
	RuleNotEmpty
	// RuleIn means the subject must be in the operand set.
	RuleIn
	// RuleNotIn means the subject must not be in the operand set.
	RuleNotIn
	// RuleEqual means the subject must equal the operand.
	RuleEqual
	// RuleNotEqual means the subject must differ from the operand.
	RuleNotEqual
	// RuleBetween means the subject must lie within the declared bounds.
	RuleBetween
	// RuleAtLeast means the subject must be at least the lower bound.
	RuleAtLeast
	// RuleAtMost means the subject must be at most the upper bound.
	RuleAtMost
	// RuleGreaterThan means the subject must exceed the operand.
	RuleGreaterThan
	// RuleLessThan means the subject must be below the operand.
	RuleLessThan
	// RuleMatch means the subject must match Pattern.
	RuleMatch
	// RuleItemCount means a sequence-like subject must satisfy the inclusive Count range.
	RuleItemCount
	// RuleContains means the subject must contain the operand.
	RuleContains
	// RuleEachIn means every element must belong to the operand set.
	RuleEachIn
	// RuleUnique means the subject elements must be unique.
	RuleUnique
	// RuleEntryCount means a keyed subject must satisfy the inclusive Count range.
	RuleEntryCount
	// RuleHasKeys means the keyed subject must contain the required keys.
	RuleHasKeys
	// RuleKeysIn means every key must belong to the operand set.
	RuleKeysIn
	// RuleSubsetOf means the subject set must be a subset of the operand set.
	RuleSubsetOf
	// RuleDisjoint means the subject set must be disjoint from the operand set.
	RuleDisjoint
	// RuleKeysSubsetOf means the keyed subject's keys must be a subset of the operand set.
	RuleKeysSubsetOf
	// RuleKeysDisjoint means the keyed subject's keys must be disjoint from the operand set.
	RuleKeysDisjoint
	// RuleExactlyOne means exactly one subject in the declared group must satisfy the group condition.
	RuleExactlyOne
	// RuleAllOrNone means either all grouped subjects or none of them must satisfy the group
	// condition.
	RuleAllOrNone
	// RuleAtMostOne means no more than one grouped subject may satisfy the group condition.
	RuleAtMostOne
	// RuleAtLeastOne means at least one grouped subject must satisfy the group condition.
	RuleAtLeastOne
)

// ValueOperand is one present detached semantic operand. Literal is present only when Commandment
// owns a canonical detached literal representation; Sensitive remains meaningful independently of
// literal representability.
type ValueOperand struct {
	Sensitive bool
	Literal   *ValueLiteral
}

// RuleSchema is the static declaration projection of one validation rule. Subjects and Dependencies
// are semantic destination relationships; Operands, Pattern, and Count are kind-specific rule
// metadata. Activation and Reachability describe conditional/static applicability, and Sensitive
// governs safe rule presentation.
type RuleSchema struct {
	ID               RuleID
	DeclarationIndex int
	Profile          GrammarProfileID

	Kind RuleKind
	Code RuleCode

	Subjects     []ValueID
	Dependencies []ValueID
	Operands     []ValueOperand
	Pattern      string
	Count        CountRange

	Activation   *ConditionExpression
	Reachability Reachability
	Sensitive    bool
}

// AdvisoryKind classifies how an advisory is produced or activated. Its zero value is the
// unknown/unset classification.
type AdvisoryKind uint8

func (k AdvisoryKind) valid() bool {
	return k >= AdvisoryKindAlways && k <= AdvisoryKindDetector
}

const (
	// AdvisoryKindUnknown means no advisory production kind is specified.
	AdvisoryKindUnknown AdvisoryKind = iota
	// AdvisoryKindAlways is an unconditional declared advisory.
	AdvisoryKindAlways
	// AdvisoryKindConditional is a declared advisory gated by Activation.
	AdvisoryKindConditional
	// AdvisoryKindDetector is an advisory produced by a detector during a materializing analysis
	// operation; Schema records the declaration without executing it.
	AdvisoryKindDetector
)

// AdvisorySchema is the static declaration projection of one advisory. It embeds the advisory's
// public presentation/identity data and adds owning command, declaration/profile ownership,
// activation, reachability, subjects, and dependencies. Detector advisories record dependencies
// without executing their detector in Schema.
type AdvisorySchema struct {
	Advisory

	Command          CommandID
	Origin           DeclarationOrigin
	DeclarationIndex int
	Profile          GrammarProfileID
	Kind             AdvisoryKind

	Activation   *ConditionExpression
	Reachability Reachability

	Subjects         []ValueID
	MessageArguments []AdvisoryMessageArgument
	Dependencies     []ValueID
}

// NoticeSuppressionSchema describes one static notice-suppression declaration. Match identifies the
// structured notice class/subject to suppress, Condition gates suppression, and Reachability
// records the static applicability conclusion; Schema does not deliver or suppress runtime notices.
type NoticeSuppressionSchema struct {
	Command          CommandID
	Origin           DeclarationOrigin
	DeclarationIndex int
	Profile          GrammarProfileID

	Match     NoticeMatch
	Condition ConditionExpression

	Reachability Reachability
}

// SignalPolicyID identifies one signal-policy declaration in the compiled application artifact
// model. Zero means no such relationship.
type SignalPolicyID uint32

// SignalCounterID identifies one signal occurrence counter in the compiled application artifact
// model. Zero means no such relationship.
type SignalCounterID uint32

// SignalEndpointID identifies one signal endpoint in the compiled application artifact model. Zero
// means no such relationship.
type SignalEndpointID uint32

// SignalEndpoint describes one statically declared application signal-delivery endpoint. Policies
// lists policies sharing the endpoint, and Capacity is endpoint-local pending application-delivery
// capacity; it does not describe source, controller, host, or callback buffering.
type SignalEndpoint struct {
	ID       SignalEndpointID
	Command  CommandID
	Origin   DeclarationOrigin
	Capacity int
	Policies []SignalPolicyID
}

// SignalSelectorKind classifies the signal set selected by a policy. Its zero value is the
// unknown/unset classification.
type SignalSelectorKind uint8

const (
	// SignalSelectorUnknown means no signal selector is specified.
	SignalSelectorUnknown SignalSelectorKind = iota
	// SignalSelectorInterrupt selects the framework's interrupt signal class.
	SignalSelectorInterrupt
	// SignalSelectorTerminate selects the framework's termination signal class.
	SignalSelectorTerminate
	// SignalSelectorListed selects the explicitly listed signal set, subject to selector exclusions.
	SignalSelectorListed
	// SignalSelectorAsynchronous selects the framework's supported asynchronous signal class.
	SignalSelectorAsynchronous
	// SignalSelectorShutdown selects the framework's shutdown signal class.
	SignalSelectorShutdown
)

// SignalSelector is the detached match predicate for a signal policy. Kind selects the selector
// family; inclusion/exclusion slices constrain signals, origins, senders, and phases without
// subscribing to a host source.
type SignalSelector struct {
	Kind SignalSelectorKind

	Signals         []Signal
	ExcludedSignals []Signal

	Origins         []SignalOrigin
	ExcludedOrigins []SignalOrigin
	ExcludedSender  string

	Phases []SignalPhase
}

// SignalOccurrenceRange is the inclusive occurrence interval in which a signal policy matches.
// Maximum uses the signal authoring contract's unbounded representation when applicable.
type SignalOccurrenceRange struct {
	Minimum int
	Maximum int
}

// SignalActionKind classifies one declared signal-policy action. Its zero value is the
// unknown/unset classification.
type SignalActionKind uint8

const (
	// SignalActionUnknown means no signal action is specified.
	SignalActionUnknown SignalActionKind = iota
	// SignalActionIgnore performs no application or host action for this policy action step.
	SignalActionIgnore
	// SignalActionCancel requests cancellation of the admitted run according to signal runtime
	// semantics.
	SignalActionCancel
	// SignalActionHandle invokes the declared application signal handler action.
	SignalActionHandle
	// SignalActionForward forwards the matched signal through the declared host-facing forwarding
	// behavior.
	SignalActionForward
	// SignalActionSend sends the configured signal, including dynamic signal selection when declared.
	SignalActionSend
	// SignalActionAbort terminates the signal action sequence with the declared abort/exit behavior.
	SignalActionAbort
	// SignalActionReraise re-raises the matched signal through the host integration when supported.
	SignalActionReraise
	// SignalActionEmit emits the signal event to the declared SignalEndpoint.
	SignalActionEmit
)

// SignalAction is one declared action in a signal policy's ordered action sequence. Kind determines
// which endpoint, signal, delay, or exit fields are meaningful. SignalRedacted and DelayRedacted
// distinguish safe redacted projections from underlying values, and Sensitive governs safe
// presentation of the action.
type SignalAction struct {
	Kind SignalActionKind
	Name string

	EndpointID SignalEndpointID

	Signal         Signal
	SignalValueID  ValueID
	SignalRedacted bool

	Delayed bool

	Delay         time.Duration
	DelayValueID  ValueID
	DelayRedacted bool

	ExitCode int

	Sensitive bool
}

// SignalPolicySchema is the static semantic projection of one signal policy. CounterID owns
// occurrence counting for the policy; Selector, Occurrence, and Aggregation define matching,
// Actions preserves execution order, and required source/host capabilities state environmental
// prerequisites. Deferred and ContinueMatching affect dispatch/matching semantics; Schema records
// them without subscribing or executing actions.
type SignalPolicySchema struct {
	ID        SignalPolicyID
	CounterID SignalCounterID

	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Selector    SignalSelector
	Occurrence  SignalOccurrenceRange
	Aggregation SignalAggregation

	Deferred         bool
	ContinueMatching bool

	Hint string

	Actions []SignalAction

	RequiredSourceCapabilities SignalSourceCapabilities
	RequiredHostCapabilities   SignalHostCapabilities

	Sensitive bool

	Activation   *ConditionExpression
	Reachability Reachability
}

// CompletionDeclarationCapabilities describes completion behavior attached to a declaration.
// Dynamic and Delegated are distinct completion modes; SourceSensitive marks completion that
// depends on sensitive source material, Dependencies is the declared value dependency order, and
// Native is present only for native-shell delegation intent. The zero value means no declared
// completion capability.
type CompletionDeclarationCapabilities struct {
	Dynamic          bool
	Delegated        bool
	DelegatedResults bool

	SourceSensitive bool

	Dependencies []ValueID

	Native *CompletionNativeIntent
}

func (p *projectionSource) newSchema() *Schema {
	localization := publicLocalization(p.application.localization)
	commandOrder := slices.Clone(p.commandOrder)
	result := &Schema{
		Localization:       localization,
		Root:               p.root,
		CommandOrder:       commandOrder,
		Commands:           make(map[CommandID]CommandSchema, len(p.records.commands)),
		CommandEntries:     make(map[CommandEntryID]CommandEntrySchema, len(p.records.commandEntries)),
		ActionEntries:      make(map[ActionEntryID]ActionEntrySchema, len(p.records.actionEntries)),
		CommandDefaults:    make(map[CommandDefaultID]CommandDefaultSchema, len(p.records.defaults)),
		CommandProviders:   make(map[CommandProviderID]CommandProviderSchema, len(p.records.providers)),
		Flags:              make(map[FlagID]FlagSchema, len(p.records.flags)),
		FlagSpellings:      make(map[FlagSpellingID]FlagSpellingSchema, len(p.records.flagSpellings)),
		ArgumentForms:      make(map[ArgumentFormID]ArgumentFormSchema, len(p.records.argumentForms)),
		ArgumentTerms:      make(map[ArgumentTermID]ArgumentTermSchema, len(p.records.argumentTerms)),
		Values:             make(map[ValueID]ValueSchema, len(p.records.destinations)),
		Facts:              make(map[ValueID]FactSchema),
		EnvironmentInputs:  make(map[EnvironmentInputID]EnvironmentInputSchema, len(p.records.environmentInputs)),
		ValueDomains:       make([]ValueDomainSchema, 0, len(p.records.valueDomains)),
		ValueDomainEntries: make(map[ValueDomainEntryID]ValueDomainEntrySchema, len(p.records.domainEntries)),
		SignalPolicies:     make(map[SignalPolicyID]SignalPolicySchema, len(p.records.signalPolicies)),
		SignalEndpoints:    make(map[SignalEndpointID]SignalEndpoint, len(p.records.signalEndpoints)),
	}
	result.EvaluatedRelease = p.application.release.current()
	return result
}

func (p *projectionSource) projectSchema() (*Schema, error) {
	result := p.newSchema()
	if err := p.projectCommands(result); err != nil {
		return nil, err
	}
	if err := p.projectCommandEntries(result); err != nil {
		return nil, err
	}
	if err := p.projectActionsAndGrammar(result); err != nil {
		return nil, err
	}
	if err := p.projectValuesAndDomains(result); err != nil {
		return nil, err
	}
	if err := p.projectStaticRelations(result); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *projectionSource) lifecycleState(lifecycle ReleaseLifecycle) (LifecycleState, error) {
	state, err := evaluateLifecycle(p.application.release, lifecycle, "")
	if err != nil {
		return LifecycleStateUnknown, err
	}
	switch state {
	case LifecycleStateNotIntroduced, LifecycleStateCurrent, LifecycleStateDeprecated, LifecycleStateRemoved:
		return state, nil
	default:
		return LifecycleStateUnknown, errInvalidModelTopology
	}
}

func (p *projectionSource) projectCommands(result *Schema) error {
	for _, id := range p.commandOrder {
		flags := slices.Clone(p.flagsByCommand[id])
		entries := slices.Clone(p.entriesByParent[id])
		if err := p.projectCommand(result, id, flags, entries); err != nil {
			return err
		}
	}
	return nil
}

func (p *projectionSource) projectCommand(result *Schema, id CommandID, flags []FlagID, entries []CommandEntryID) error {
	record, _ := p.command(id)
	path, err := p.commandPath(id)
	if err != nil {
		return err
	}
	name := p.application.name
	var canonicalEntry CommandEntryID
	state := LifecycleStateCurrent
	if id != p.root {
		entryID, ok := p.canonicalEntries[id]
		if !ok {
			return errInvalidModelTopology
		}
		entry, _ := p.commandEntry(entryID)
		grammar := p.entryGrammar[entryID]
		canonicalEntry = entryID
		name = grammar.name
		state, err = p.lifecycleState(entry.lifecycle)
		if err != nil {
			return err
		}
	}
	dialect, _ := p.grammar.Dialect(id)
	publicDialect, err := dialect.project()
	if err != nil {
		return err
	}
	profiles, present, err := p.projectGrammarProfileSet(id)
	if err != nil {
		return err
	}
	var profileSet *GrammarProfileSet
	if present {
		profileSet = &profiles
	}
	presentation := record.presentation
	children := slices.Clone(p.childrenByCommand[id])
	origin := p.declarationOrigin(id)
	examples := presentation.Examples()
	runnable := record.execution.Runnable()
	access := record.access.project()
	help := p.projectHelp(id)
	argumentForms := slices.Clone(p.formsByCommand[id])
	signalPolicies := slices.Clone(p.signalPoliciesByCommand[id])
	actionEntries := slices.Clone(p.actionEntriesByParent[id])
	commandDefaults := slices.Clone(p.defaultsByParent[id])
	commandProviders := slices.Clone(p.providersByParent[id])
	result.Commands[id] = CommandSchema{
		ID:                 id,
		CanonicalEntry:     canonicalEntry,
		Parent:             record.parent,
		Children:           children,
		Origin:             origin,
		Name:               name,
		Path:               path,
		Description:        presentation.description,
		Examples:           examples,
		Hidden:             presentation.hidden,
		Runnable:           runnable,
		RequiresSubcommand: record.requireSubcommand,
		LifecycleState:     state,
		Access:             access,
		Dialect:            &publicDialect,
		Profiles:           profileSet,
		Help:               help,
		Flags:              flags,
		ArgumentForms:      argumentForms,
		SignalPolicies:     signalPolicies,
		CommandEntries:     entries,
		ActionEntries:      actionEntries,
		CommandDefaults:    commandDefaults,
		CommandProviders:   commandProviders,
	}
	return nil
}

func (p *projectionSource) projectCommandEntries(result *Schema) error {
	for _, record := range p.records.commandEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.entryGrammar[record.meta.id]
		origin := p.declarationOrigin(record.target)
		examples := record.presentation.Examples()
		public := CommandEntrySchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Kind:             grammar.kind,
			Origin:           origin,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Name:             grammar.name,
			Description:      record.presentation.description,
			Examples:         examples,
			Hidden:           record.presentation.hidden,
			Release:          record.lifecycle,
			LifecycleState:   state,
		}
		if record.shortcut != nil {
			public.Args = slices.Clone(record.shortcut.args)
			public.AppendArgs = slices.Clone(record.shortcut.appendArgs)
			public.Defaults, err = projectShortcutDefaults(record.shortcut, p.destination)
			if err != nil {
				return err
			}
		}
		public.TargetPath = p.pathCommandIDs(record.target)
		result.CommandEntries[record.meta.id] = public
	}
	return nil
}

func (p *projectionSource) pathCommandIDs(target CommandID) []CommandID {
	var reverse []CommandID
	for target.present() {
		reverse = append(reverse, target)
		if target == p.root {
			break
		}
		record, ok := p.command(target)
		if !ok {
			return nil
		}
		parent, ok := record.Parent()
		if !ok {
			return nil
		}
		target = parent
	}
	result := make([]CommandID, len(reverse))
	for index := range reverse {
		result[len(reverse)-1-index] = reverse[index]
	}
	return result
}

func projectShortcutDefaults(shortcut *shortcutDefinition, destination func(ValueID) (destinationRecord, bool)) ([]CommandShortcutDefaultSchema, error) {
	var result []CommandShortcutDefaultSchema
	for _, value := range shortcut.defaults {
		if !value.Valid() {
			return nil, errInvalidModelTopology
		}
		var projected CommandShortcutDefaultSchema
		switch payload := value.payload.(type) {
		case shortcutDestinationDefault:
			record, ok := destination(payload.destination)
			if !ok {
				return nil, errInvalidModelTopology
			}
			sensitive := record.sensitive || value.sensitive
			projectedValue, err := projectValueDefaultRecord(record, payload.value, sensitive)
			if err != nil {
				return nil, err
			}
			projected.Destination = payload.destination
			projected.Value = projectedValue
		case shortcutFlagDefault:
			projected.Spelling = payload.spelling
			sensitive := value.sensitive
			for _, text := range payload.values {
				literal := ValueLiteral{
					Type: ValueType{
						Kind: ValueKindString,
					},
					Text:      text,
					Sensitive: sensitive,
				}
				if sensitive {
					literal.Text = ""
					literal.Redacted = true
				}
				projected.Values = append(projected.Values, literal)
			}
		default:
			return nil, errInvalidModelTopology
		}
		result = append(result, projected)
	}
	return result, nil
}

func (p *projectionSource) projectGrammarProfileSet(command CommandID) (GrammarProfileSet, bool, error) {
	ids := p.profilesByCommand[command]
	if len(ids) == 0 {
		return GrammarProfileSet{}, false, nil
	}
	set := GrammarProfileSet{
		Profiles: make(map[GrammarProfileID]GrammarProfile, len(ids)),
	}
	var selectorLanguage valueLanguage
	var selectorLanguageLoaded bool
	var defaultReachability Reachability
	for _, id := range ids {
		record, ok := p.grammarProfile(id)
		if !ok {
			return GrammarProfileSet{}, false, errInvalidModelTopology
		}
		selector, _ := record.Selector()
		if set.Selector == 0 {
			set.Selector = selector
		} else if set.Selector != selector {
			return GrammarProfileSet{}, false, errInvalidModelTopology
		}
		dialect, _ := record.Dialect()
		publicDialect, err := dialect.project()
		if err != nil {
			return GrammarProfileSet{}, false, err
		}
		var value string
		if !record.defaultCase {
			if !selectorLanguageLoaded {
				destination, _ := p.destination(selector)
				definition, _ := destination.Definition()
				selectorLanguage, _ = definition.Language()
				selectorLanguageLoaded = true
			}
			raw, _ := record.Value()
			value, err = selectorLanguage.Format(raw)
			if err != nil {
				return GrammarProfileSet{}, false, errInvalidModelTopology
			}
		}
		reachability := p.analysis.GrammarProfile(record.meta.id)
		item := GrammarProfile{
			ID:           record.meta.id,
			Value:        value,
			Origin:       DeclarationOriginApplication,
			Reachability: reachability,
			Dialect:      publicDialect,
		}
		set.Profiles[item.ID] = item
		if record.defaultCase {
			if set.Default != 0 {
				return GrammarProfileSet{}, false, errInvalidModelTopology
			}
			set.Default = item.ID
			defaultReachability = reachability
		} else {
			set.Cases = append(set.Cases, item.ID)
		}
	}
	if set.Selector == 0 {
		return GrammarProfileSet{}, false, errInvalidModelTopology
	}
	if set.Default != 0 {
		set.DefaultRedundant = defaultReachability == ReachabilityUnreachable
	}
	return set, true, nil
}

func (p *projectionSource) projectHelp(command CommandID) HelpSchema {
	var result HelpSchema
	for _, position := range p.helpGroupsByCommand[command] {
		group := p.records.helpGroups[position]
		switch group.Family() {
		case helpGroupFamilyUnknown:
			panic("cli: accepted help group has unknown family")
		case helpGroupFamilyCommand:
			projected := HelpCommandGroupSchema{
				Kind:    HelpGroupDeclared,
				Title:   group.title,
				Order:   group.order,
				Profile: group.profile,
			}
			for _, entry := range group.commandEntries() {
				item := HelpCommandGroupEntrySchema{
					Profile: group.profile,
				}
				switch entry.kind {
				case HelpCommandGroupEntryCommandEntry:
					item.Kind = HelpCommandGroupEntryCommandEntry
					item.CommandEntry = entry.CommandEntry()
				case HelpCommandGroupEntryCommandProvider:
					item.Kind = HelpCommandGroupEntryCommandProvider
					item.Provider = entry.Provider()
				default:
					continue
				}
				projected.Entries = append(projected.Entries, item)
			}
			result.CommandGroups = append(result.CommandGroups, projected)
		case helpGroupFamilyFlag:
			members := group.flags()
			flags := append([]FlagID(nil), members...)
			projected := HelpFlagGroupSchema{
				Kind:    HelpGroupDeclared,
				Title:   group.title,
				Order:   group.order,
				Profile: group.profile,
				Flags:   flags,
			}
			result.FlagGroups = append(result.FlagGroups, projected)
		}
	}
	return result
}

func (p *projectionSource) projectActionsAndGrammar(result *Schema) error {
	for _, record := range p.records.actionEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		public := ActionEntrySchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Origin:           record.origin,
			DeclarationIndex: int(record.meta.position),
			Description:      record.presentation.description,
			Hidden:           record.presentation.hidden,
			Release:          record.lifecycle,
			LifecycleState:   state,
		}
		if grammar, ok := p.actionCommandGrammar[record.meta.id]; ok {
			public.Kind = ActionEntryCommand
			public.Action = invocationAction(grammar.action)
			public.Name = grammar.name
			public.Placement = FlagPlacementUnknown
		} else if grammar, ok := p.actionFlagGrammar[record.meta.id]; ok {
			public.Kind = ActionEntryFlag
			public.Action = invocationAction(grammar.action)
			public.Placement = grammar.placement
			switch grammar.kind {
			case FlagSpellingLong:
				public.Long = grammar.text
			case FlagSpellingShort:
				runes := []rune(grammar.text)
				if len(runes) != 2 || runes[0] != '-' {
					return errInvalidModelTopology
				}
				public.Short = runes[1]
			case FlagSpellingLiteral:
				public.Literal = grammar.text
			default:
				return errInvalidModelTopology
			}
		} else {
			return errInvalidModelTopology
		}
		result.ActionEntries[record.meta.id] = public
	}

	for _, record := range p.records.flags {
		destination, _ := p.destination(record.destination)
		definition, _ := destination.Definition()
		valueType, hasValueType := definition.ValueType()
		if !hasValueType {
			return errInvalidModelTopology
		}
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		completion, present := record.Completion()
		publicCompletion, err := projectCompletion(completion, present)
		if err != nil {
			return err
		}
		grammar := p.flagGrammar[record.meta.id]
		origin := p.declarationOrigin(record.command)
		spellings := slices.Clone(p.spellingsByFlag[record.meta.id])
		occurrences := countRange(grammar.occurrences)
		valuesPerOccurrence := countRange(grammar.valuesPerOccurrence)
		result.Flags[record.meta.id] = FlagSchema{
			ID:                  record.meta.id,
			Command:             record.command,
			Origin:              origin,
			Profile:             record.meta.profile,
			Destination:         record.destination,
			Spellings:           spellings,
			ValueName:           record.valueName,
			Description:         record.presentation.description.Short,
			Type:                valueType,
			Occurrences:         occurrences,
			ValuesPerOccurrence: valuesPerOccurrence,
			Placement:           grammar.placement,
			Required:            record.required,
			Hidden:              record.presentation.hidden,
			Sensitive:           destination.sensitive,
			LocaleSelector:      record.localeSelector,
			Completion:          publicCompletion,
			Release:             record.lifecycle,
			LifecycleState:      state,
		}
	}
	for _, record := range p.records.flagSpellings {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.spellingGrammar[record.meta.id]
		flag, ok := p.flag(record.flag)
		if !ok {
			return errInvalidModelTopology
		}
		destination, ok := p.destination(flag.destination)
		if !ok {
			return errInvalidModelTopology
		}
		publicSpelling, err := projectFlagSpelling(grammar, destination)
		if err != nil {
			return err
		}
		origin := p.declarationOrigin(flag.command)
		result.FlagSpellings[record.meta.id] = FlagSpellingSchema{
			ShadowInherited: grammar.shadowInherited,

			ID:             record.meta.id,
			Flag:           record.flag,
			Origin:         origin,
			Spelling:       publicSpelling,
			Hidden:         record.hidden,
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}

	for _, record := range p.records.argumentForms {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		origin := p.declarationOrigin(record.command)
		terms := slices.Clone(p.termsByForm[record.meta.id])
		reachability := p.analysis.ArgumentForm(record.meta.id)
		result.ArgumentForms[record.meta.id] = ArgumentFormSchema{
			ID:             record.meta.id,
			Command:        record.command,
			Origin:         origin,
			Profile:        record.meta.profile,
			Terms:          terms,
			Release:        record.lifecycle,
			LifecycleState: state,
			Reachability:   reachability,
		}
	}
	for _, record := range p.records.argumentTerms {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.termGrammar[record.meta.id]
		form, ok := p.argumentForm(record.form)
		if !ok {
			return errInvalidModelTopology
		}
		origin := p.declarationOrigin(form.command)
		kind := grammar.Kind()
		literal := grammar.Literal()
		count := countRange(grammar.count)
		endOfOptions := grammar.EndOfOptions()
		hyphenValues := grammar.HyphenValues()
		wrapper, spellings, _ := grammar.WrapperHelp()
		public := ArgumentTermSchema{
			Delegated:         grammar.Delegated(),
			PreferSubcommands: grammar.PreferSubcommands(),
			WrapperHelp:       wrapper,
			WrapperSpellings:  spellings,

			ID:              record.meta.id,
			Form:            record.form,
			Origin:          origin,
			Kind:            kind,
			Name:            record.name,
			Literal:         literal,
			Description:     record.presentation.description.Short,
			Count:           count,
			EndOfOptions:    endOfOptions,
			Hidden:          record.presentation.hidden,
			SourceSensitive: record.sourceSensitive,
			HyphenValues:    hyphenValues,
			Release:         record.lifecycle,
			LifecycleState:  state,
		}
		public.Optional = grammar.count.minimum == 0
		public.Greedy = grammar.allocation == argumentAllocationGreedy
		public.Minimal = grammar.allocation == argumentAllocationMinimal
		if destinationID, present := record.Destination(); present {
			destination, _ := p.destination(destinationID)
			definition, _ := destination.Definition()
			valueType, ok := definition.ValueType()
			if !ok {
				return errInvalidModelTopology
			}
			public.Destination = destinationID
			public.Type = valueType
			public.Sensitive = destination.sensitive
			if public.Kind == ArgumentTermValue && valueType.Kind == ValueKindSequence {
				public.Kind = ArgumentTermSequence
			}
		}
		if grammar.TokenName() != "" {
			syntax := grammar.TokenSyntax()
			public.TokenLanguage = &TokenLanguageSyntax{
				Fragments: syntax,
			}
		}
		completion, present := record.Completion()
		public.Completion, err = projectCompletion(completion, present)
		if err != nil {
			return err
		}
		result.ArgumentTerms[record.meta.id] = public
	}
	return nil
}

func projectDestinationSchemaRecord(record destinationRecord, environmentInputs []EnvironmentInputID, origin DeclarationOrigin) (ValueSchema, FactSchema, bool, error) {
	definition, ok := record.Definition()
	if !ok {
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	kind := definition.Kind()
	valueType, hasValueType := definition.ValueType()
	isFact := kind == destinationKindFactRequired || kind == destinationKindFactResolved
	fact := FactSchema{}
	if isFact {
		fact.ID = record.meta.id
		for _, producer := range record.producers {
			if producer.kind == declaredProducerKindFact {
				fact.HasResolver = true
				fact.ResolverSensitive = producer.source.sensitive
				producerDependencies := producer.requirements()
				fact.Dependencies = dependencyIDs(producerDependencies)
			}
		}
	}
	publicKind, ok := projectValueDestinationKind(kind)
	if !ok {
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	value := ValueSchema{
		ID:                record.meta.id,
		Command:           record.command,
		Origin:            origin,
		Profile:           record.meta.profile,
		Kind:              publicKind,
		HasType:           hasValueType,
		Sensitive:         record.sensitive,
		EnvironmentInputs: append([]EnvironmentInputID(nil), environmentInputs...),
	}
	if hasValueType {
		value.Type = valueType
	}
	switch kind {
	case destinationKindDerived, destinationKindOptionalDerived:
		value.Derived = true
	case destinationKindScalar, destinationKindSequence, destinationKindKeyed, destinationKindOpaque, destinationKindFactRequired, destinationKindFactResolved:
	default:
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	for _, producer := range record.producers {
		switch producer.kind {
		case declaredProducerKindFact:
			if !isFact {
				return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
			}
			factDependencies := producer.requirements()
			dependencies := dependencyIDs(factDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		case declaredProducerKindDefault:
			staticValue, present := producer.Static()
			if !present {
				return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
			}
			sensitive := record.sensitive
			if !sensitive {
				sensitive = producer.source.sensitive
			}
			projected, err := projectValueDefaultRecord(record, staticValue, sensitive)
			if err != nil {
				return ValueSchema{}, FactSchema{}, false, err
			}
			value.HasStaticDefault = true
			value.StaticDefault = projected
		case declaredProducerKindComputedDefault, declaredProducerKindOptionalComputedDefault:
			value.HasComputedDefault = true
			value.ComputedDefaultSensitive = value.ComputedDefaultSensitive || producer.source.sensitive
			computedDependencies := producer.requirements()
			dependencies := dependencyIDs(computedDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		case declaredProducerKindDerived, declaredProducerKindOptionalDerived:
			value.Derived = true
			value.DerivationSensitive = value.DerivationSensitive || producer.source.sensitive
			derivedDependencies := producer.requirements()
			dependencies := dependencyIDs(derivedDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		default:
			return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
		}
	}
	return value, fact, isFact, nil
}

func (p *projectionSource) projectValuesAndDomains(result *Schema) error {
	for _, record := range p.records.destinations {
		environmentInputs := p.environmentByDestination[record.meta.id]
		origin := p.declarationOrigin(record.command)
		value, fact, isFact, err := projectDestinationSchemaRecord(record, environmentInputs, origin)
		if err != nil {
			return err
		}
		result.Values[record.meta.id] = value
		command := result.Commands[record.command]
		if isFact {
			result.Facts[record.meta.id] = fact
			command.Facts = append(command.Facts, record.meta.id)
		} else {
			command.Values = append(command.Values, record.meta.id)
		}
		result.Commands[record.command] = command
	}

	for _, record := range p.records.environmentInputs {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		contribution, ok := valueCandidateContribution(record.contribution)
		if !ok {
			return errInvalidModelTopology
		}
		result.EnvironmentInputs[record.meta.id] = EnvironmentInputSchema{
			ID:             record.meta.id,
			Command:        record.command,
			Destination:    record.destination,
			Origin:         DeclarationOriginApplication,
			Profile:        record.meta.profile,
			Name:           record.selector,
			Prefix:         record.prefix,
			Contribution:   contribution,
			Delimiter:      record.delimiter,
			Sensitive:      record.sensitive,
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}
	domainEntryCommands := make(map[ValueDomainEntryID]CommandID)
	for _, record := range p.records.valueDomains {
		entries := record.Entries()
		public := ValueDomainSchema{
			Entries: entries,
		}
		uses := record.uses
		for _, use := range uses {
			public.Uses = append(public.Uses, ValueDomainUse{
				Destination: use.destination,
				Kind:        use.kind,
			})
		}
		var owner CommandID
		for _, use := range uses {
			destination, ok := p.destination(use.destination)
			if !ok {
				continue
			}
			if owner == 0 {
				owner = destination.command
			} else if owner != destination.command {
				owner = 0
				break
			}
		}
		if owner != 0 {
			for _, entryID := range entries {
				domainEntryCommands[entryID] = owner
			}
		}
		result.ValueDomains = append(result.ValueDomains, public)
	}
	for _, record := range p.records.domainEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		origin := DeclarationOriginApplication
		if owner, ok := domainEntryCommands[record.meta.id]; ok {
			origin = p.declarationOrigin(owner)
		}
		entryKind := record.Kind()
		kind := valueDomainEntryKind(entryKind)
		canonical := record.Canonical()
		description := record.Description()
		result.ValueDomainEntries[record.meta.id] = ValueDomainEntrySchema{
			ID:        record.meta.id,
			Kind:      kind,
			Origin:    origin,
			Name:      record.name,
			Canonical: canonical,
			Description: Description{
				Short: description,
			},
			Hidden:         record.hidden,
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}
	return nil
}

func (p *projectionSource) projectStaticRelations(result *Schema) error {
	for _, record := range p.records.defaults {
		reachability := p.analysis.Default(record.meta.id)
		public := CommandDefaultSchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Target:           record.target,
			Origin:           DeclarationOriginApplication,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Reachability:     reachability,
		}
		if condition, present := record.Condition(); present {
			projected, err := p.projectConditionExpression(condition)
			if err != nil {
				return err
			}
			public.Condition = &projected
		}
		result.CommandDefaults[record.meta.id] = public
	}
	for _, record := range p.records.providers {
		dependencies := dependencyIDs(record.definition.dependencies)
		result.CommandProviders[record.meta.id] = CommandProviderSchema{
			Discovery: record.definition.discovery,

			ID:               record.meta.id,
			Parent:           record.parent,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Dependencies:     dependencies,
		}
	}
	if err := p.projectPolicies(result); err != nil {
		return err
	}
	if err := p.projectSignals(result); err != nil {
		return err
	}
	return p.projectReplacements(result)
}

func (p *projectionSource) destinationSensitive(id ValueID) (bool, error) {
	record, ok := p.destination(id)
	if !ok {
		return false, errInvalidModelTopology
	}
	return record.sensitive, nil
}

func (p *projectionSource) projectConditionTarget(target conditionTarget) (DeclarationIdentity, CommandID, error) {
	switch target.Kind() {
	case conditionTargetFlag:
		id := target.Flag()
		record, ok := p.flag(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: id,
		}
		return identity, record.command, nil
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentForm,
			ArgumentForm: id,
		}
		return identity, record.command, nil
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		form, ok := p.argumentForm(record.form)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: id,
		}
		return identity, form.command, nil
	case conditionTargetCommand:
		commandID := target.Command()
		if _, ok := p.command(commandID); !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:    DeclarationKindCommand,
			Command: commandID,
		}
		return identity, commandID, nil
	default:
		return DeclarationIdentity{}, 0, errInvalidModelTopology
	}
}

func (p *projectionSource) projectPolicies(result *Schema) error {
	for _, commandID := range p.commandOrder {
		command := result.Commands[commandID]
		for _, position := range p.conditionPoliciesByCommand[commandID] {
			record := p.records.conditionPolicies[position]
			identity, owner, err := p.projectConditionTarget(record.target)
			if err != nil {
				return errInvalidModelTopology
			}
			if owner != commandID {
				return errInvalidModelTopology
			}
			expression, err := p.projectConditionExpression(record.condition)
			if err != nil {
				return err
			}
			effect, ok := projectConditionEffect(record.effect)
			if !ok {
				return errInvalidModelTopology
			}
			reachability := p.analysis.Condition(record.target, record.effect, record.position)
			condition := ConditionSchema{
				Target:       identity,
				Effect:       effect,
				Expression:   expression,
				Reachability: reachability,
				Profile:      record.profile,
			}
			command.Conditions = append(command.Conditions, condition)
		}
		for _, id := range p.rulesByCommand[commandID] {
			position, ok := p.rules[id]
			if !ok {
				return errInvalidModelTopology
			}
			projected, err := p.projectRule(p.records.rules[position])
			if err != nil {
				return err
			}
			command.Rules = append(command.Rules, projected)
		}
		for _, id := range p.advisoriesByCommand[commandID] {
			position, ok := p.advisories[id]
			if !ok {
				return errInvalidModelTopology
			}
			projected, err := p.projectAdvisory(p.records.advisories[position])
			if err != nil {
				return err
			}
			command.Advisories = append(command.Advisories, projected)
		}
		for _, position := range p.noticeSuppressionsByCommand[commandID] {
			record := p.records.noticeSuppressions[position]
			expression, err := p.projectConditionExpression(record.condition)
			if err != nil {
				return err
			}
			match, ok := projectNoticeMatch(record.match)
			if !ok {
				return errInvalidModelTopology
			}
			reachability := p.analysis.NoticeSuppression(record.command, record.position)
			suppression := NoticeSuppressionSchema{
				Command:          record.command,
				Origin:           DeclarationOriginApplication,
				DeclarationIndex: int(record.position),
				Profile:          record.profile,
				Match:            match,
				Condition:        expression,
				Reachability:     reachability,
			}
			command.NoticeSuppressions = append(command.NoticeSuppressions, suppression)
		}
		result.Commands[commandID] = command
	}
	return nil
}

func (p *projectionSource) projectRule(record ruleRecord) (RuleSchema, error) {
	definition := record.definition
	kind := definition.Kind()
	if !kind.valid() {
		return RuleSchema{}, errInvalidModelTopology
	}
	code := definition.Code()
	subjects := append([]ValueID(nil), definition.subjects...)
	dependencies := dependencyIDs(definition.dependencies)
	reachability := p.analysis.Rule(record.meta.id)
	result := RuleSchema{
		ID:               record.meta.id,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Kind:             kind,
		Code:             RuleCode(code),
		Subjects:         subjects,
		Dependencies:     dependencies,
		Reachability:     reachability,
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
			return RuleSchema{}, errInvalidModelTopology
		}
		destination, ok := p.destination(subjects[0])
		if !ok {
			return RuleSchema{}, errInvalidModelTopology
		}
		result.Sensitive = destination.sensitive
		for _, operand := range operands {
			projected, err := projectValueOperandRecord(destination, operand)
			if err != nil {
				return RuleSchema{}, err
			}
			result.Operands = append(result.Operands, projected)
		}
	}
	for _, subject := range subjects {
		sensitive, err := p.destinationSensitive(subject)
		if err != nil {
			return RuleSchema{}, err
		}
		result.Sensitive = result.Sensitive || sensitive
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectPolicyConditionExpression(activation)
		if err != nil {
			return RuleSchema{}, err
		}
		result.Activation = &projected
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

func (p *projectionSource) projectAdvisory(record advisoryRecord) (AdvisorySchema, error) {
	definition := record.definition
	kind := definition.Kind()
	if !kind.valid() {
		return AdvisorySchema{}, errInvalidModelTopology
	}
	severity, ok := projectNoticeSeverity(definition.severity)
	if !ok {
		return AdvisorySchema{}, errInvalidModelTopology
	}
	code := AdvisoryCode(definition.code)
	reachability := p.analysis.Advisory(record.meta.id)
	subjects := append([]ValueID(nil), definition.subjects...)
	dependencyRequirements := definition.dependencies()
	dependencies := dependencyIDs(dependencyRequirements)
	result := AdvisorySchema{
		Code:             code,
		Severity:         severity,
		Message:          definition.message,
		Reason:           definition.reason,
		Hint:             definition.hint,
		Command:          record.command,
		Origin:           DeclarationOriginApplication,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Kind:             kind,
		Reachability:     reachability,
		Subjects:         subjects,
		MessageArguments: append([]AdvisoryMessageArgument(nil), definition.messageArguments...),
		Dependencies:     dependencies,
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectConditionExpression(activation)
		if err != nil {
			return AdvisorySchema{}, err
		}
		result.Activation = &projected
	}
	return result, nil
}

func (p *projectionSource) projectSignals(result *Schema) error {
	for _, record := range p.records.signalEndpoints {
		command, ok := result.Commands[record.command]
		if !ok {
			return errInvalidModelTopology
		}
		policies := slices.Clone(p.endpointPolicies[record.meta.id])
		result.SignalEndpoints[record.meta.id] = SignalEndpoint{
			ID:       record.meta.id,
			Command:  record.command,
			Origin:   command.Origin,
			Capacity: SignalBacklogCapacity,
			Policies: policies,
		}
	}
	for _, record := range p.records.signalPolicies {
		command := result.Commands[record.command]
		projected, err := p.projectSignalPolicy(record, command.Origin)
		if err != nil {
			return err
		}
		result.SignalPolicies[record.meta.id] = projected
	}
	return nil
}

func (p *projectionSource) projectReplacements(result *Schema) error {
	for _, relation := range p.records.replacements {
		replacement, err := p.projectRelation(relation)
		if err != nil {
			return err
		}
		if err := result.setReplacement(relation.source, replacement); err != nil {
			return err
		}
	}
	for _, record := range p.records.commandEntries {
		target, present := record.Replacement()
		if !present {
			continue
		}
		replacement, err := p.explicitCommandReplacement(record, target)
		if err != nil {
			return err
		}
		value := result.CommandEntries[record.meta.id]
		value.Replacement = replacement
		result.CommandEntries[record.meta.id] = value
	}
	for _, record := range p.records.actionEntries {
		replacement, present, err := p.actionEntryReplacement(record)
		if err != nil {
			return err
		}
		if present {
			value := result.ActionEntries[record.meta.id]
			value.Replacement = replacement
			result.ActionEntries[record.meta.id] = value
		}
	}
	for _, record := range p.records.domainEntries {
		replacement, present, err := p.domainEntryReplacement(record)
		if err != nil {
			return err
		}
		if present {
			value := result.ValueDomainEntries[record.meta.id]
			value.Replacement = replacement
			result.ValueDomainEntries[record.meta.id] = value
		}
	}
	return nil
}

func (p *projectionSource) actionEntry(id ActionEntryID) (actionEntryRecord, bool) {
	index, ok := p.actionEntries[id]
	if !ok {
		return actionEntryRecord{}, false
	}
	return p.records.actionEntries[index], true
}

func (p *projectionSource) domainEntry(id ValueDomainEntryID) (domainEntryRecord, bool) {
	index, ok := p.domainEntries[id]
	if !ok {
		return domainEntryRecord{}, false
	}
	return p.records.domainEntries[index], true
}

func (s *Schema) setReplacement(source declarationReplacementIdentity, replacement *DeclarationReplacement) error {
	switch source.Kind() {
	case declarationReplacementKindCommandEntry:
		id := source.CommandEntry()
		value, ok := s.CommandEntries[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.CommandEntries[id] = value
	case declarationReplacementKindFlag:
		id := source.Flag()
		value, ok := s.Flags[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.Flags[id] = value
	case declarationReplacementKindFlagSpelling:
		id := source.FlagSpelling()
		value, ok := s.FlagSpellings[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.FlagSpellings[id] = value
	case declarationReplacementKindArgumentForm:
		id := source.ArgumentForm()
		value, ok := s.ArgumentForms[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.ArgumentForms[id] = value
	case declarationReplacementKindArgumentTerm:
		id := source.ArgumentTerm()
		value, ok := s.ArgumentTerms[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.ArgumentTerms[id] = value
	case declarationReplacementKindEnvironmentInput:
		id := source.EnvironmentInput()
		value, ok := s.EnvironmentInputs[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.EnvironmentInputs[id] = value
	default:
		return errInvalidModelTopology
	}
	return nil
}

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

func projectSignalAction(action signalActionDefinition, destinationSensitive func(ValueID) (bool, error)) (SignalAction, error) {
	actionKind := action.Kind()
	kind, ok := projectSignalActionKind(actionKind)
	if !ok {
		return SignalAction{}, errInvalidModelTopology
	}
	name := action.Name()
	signal := action.Signal()
	delayed := action.Delayed()
	delay := action.Delay()
	exitCode := action.ExitCode()
	result := SignalAction{
		Kind:      kind,
		Name:      name,
		Signal:    signal,
		Delayed:   delayed,
		Delay:     delay,
		ExitCode:  exitCode,
		Sensitive: action.sensitive,
	}
	if endpoint, present := action.Endpoint(); present {
		result.EndpointID = endpoint
	}
	if destination, present := action.SignalValue(); present {
		result.SignalValueID = destination
		sensitive, err := destinationSensitive(destination)
		if err != nil {
			return SignalAction{}, err
		}
		result.SignalRedacted = sensitive
		result.Sensitive = result.Sensitive || sensitive
	}
	if destination, present := action.DelayValue(); present {
		result.DelayValueID = destination
		sensitive, err := destinationSensitive(destination)
		if err != nil {
			return SignalAction{}, err
		}
		result.DelayRedacted = sensitive
		result.Sensitive = result.Sensitive || sensitive
	}
	return result, nil
}

func projectSignalSelector(selector signalSelectorDefinition) (SignalSelector, error) {
	selectorKind := selector.Kind()
	kind, ok := projectSignalSelectorKind(selectorKind)
	if !ok {
		return SignalSelector{}, errInvalidModelTopology
	}
	var signals []Signal
	if listed, ok := selector.payload.(listedSignalSelector); ok {
		signals = append([]Signal(nil), listed.signals...)
	}
	excludedSignals := append([]Signal(nil), selector.excludedSignals...)
	origins := append([]SignalOrigin(nil), selector.origins...)
	excludedOrigins := append([]SignalOrigin(nil), selector.excludedOrigins...)
	phases := append([]SignalPhase(nil), selector.phases...)
	result := SignalSelector{
		Kind:            kind,
		Signals:         signals,
		ExcludedSignals: excludedSignals,
		Origins:         origins,
		ExcludedOrigins: excludedOrigins,
		ExcludedSender:  selector.excludedSender,
		Phases:          phases,
	}
	return result, nil
}

func projectSignalSelectorKind(kind signalSelectorKind) (SignalSelectorKind, bool) {
	switch kind {
	case signalSelectorKindInterrupt:
		return SignalSelectorInterrupt, true
	case signalSelectorKindTerminate:
		return SignalSelectorTerminate, true
	case signalSelectorKindListed:
		return SignalSelectorListed, true
	case signalSelectorKindAsynchronous:
		return SignalSelectorAsynchronous, true
	case signalSelectorKindShutdown:
		return SignalSelectorShutdown, true
	default:
		return SignalSelectorUnknown, false
	}
}

func projectSignalActionKind(kind signalActionKind) (SignalActionKind, bool) {
	switch kind {
	case signalActionKindIgnore:
		return SignalActionIgnore, true
	case signalActionKindCancel:
		return SignalActionCancel, true
	case signalActionKindHandle:
		return SignalActionHandle, true
	case signalActionKindForward:
		return SignalActionForward, true
	case signalActionKindSend:
		return SignalActionSend, true
	case signalActionKindAbort:
		return SignalActionAbort, true
	case signalActionKindReraise:
		return SignalActionReraise, true
	case signalActionKindEmit:
		return SignalActionEmit, true
	default:
		return SignalActionUnknown, false
	}
}

func (p *projectionSource) projectSignalPolicy(record signalPolicyRecord, origin DeclarationOrigin) (SignalPolicySchema, error) {
	definition, present := record.Definition()
	if !present {
		return SignalPolicySchema{}, errInvalidModelTopology
	}
	selector, err := projectSignalSelector(definition.selector)
	if err != nil {
		return SignalPolicySchema{}, err
	}
	occurrence := SignalOccurrenceRange{
		Minimum: definition.occurrence.minimum,
		Maximum: definition.occurrence.maximum,
	}
	reachability := p.analysis.SignalPolicy(record.meta.id)
	result := SignalPolicySchema{
		ID:                         record.meta.id,
		Command:                    record.command,
		Origin:                     origin,
		Profile:                    record.meta.profile,
		Selector:                   selector,
		Occurrence:                 occurrence,
		Aggregation:                definition.aggregation,
		Deferred:                   definition.deferred,
		ContinueMatching:           definition.continueMatching,
		Hint:                       definition.hint,
		RequiredSourceCapabilities: definition.requiredSource,
		RequiredHostCapabilities:   definition.requiredHost,
		Reachability:               reachability,
	}
	if counter, present := record.Counter(); present {
		result.CounterID = counter
	}
	for _, action := range definition.actions {
		projected, err := projectSignalAction(action, p.destinationSensitive)
		if err != nil {
			return SignalPolicySchema{}, err
		}
		result.Actions = append(result.Actions, projected)
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectConditionExpression(activation)
		if err != nil {
			return SignalPolicySchema{}, err
		}
		result.Activation = &projected
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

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
	case completionDeclarationKindDelegatedResult:
		r.Dynamic = true
		r.DelegatedResults = true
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
