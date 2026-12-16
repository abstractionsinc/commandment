package cli

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"
)

// DiagnosticCode is the stable machine classification of a Commandment diagnostic. It
// identifies failure class, not the exact semantic subject; structured fields on Diagnostic
// carry declaration, Rule, source, provider, signal, and other identity.
type DiagnosticCode string

const (
	// DiagnosticInvalidDeclaration identifies the stable Commandment diagnostic class
	// `invalid-declaration`.
	DiagnosticInvalidDeclaration DiagnosticCode = "invalid-declaration"

	// DiagnosticBuilderMisuse identifies the stable Commandment diagnostic class `builder-misuse`.
	DiagnosticBuilderMisuse DiagnosticCode = "builder-misuse"
	// DiagnosticCompletionProtocolMismatch identifies the stable Commandment diagnostic class
	// `completion-protocol-mismatch`.
	DiagnosticCompletionProtocolMismatch DiagnosticCode = "completion-protocol-mismatch"

	// DiagnosticUnknownCommand identifies the stable Commandment diagnostic class
	// `unknown-command`.
	DiagnosticUnknownCommand DiagnosticCode = "unknown-command"
	// DiagnosticAmbiguousCommand identifies the stable Commandment diagnostic class
	// `ambiguous-command`.
	DiagnosticAmbiguousCommand DiagnosticCode = "ambiguous-command"

	// DiagnosticUnknownFlag identifies the stable Commandment diagnostic class `unknown-flag`.
	DiagnosticUnknownFlag DiagnosticCode = "unknown-flag"
	// DiagnosticAmbiguousFlag identifies the stable Commandment diagnostic class `ambiguous-flag`.
	DiagnosticAmbiguousFlag DiagnosticCode = "ambiguous-flag"
	// DiagnosticMisplacedFlag identifies the stable Commandment diagnostic class `misplaced-flag`.
	DiagnosticMisplacedFlag DiagnosticCode = "misplaced-flag"
	// DiagnosticRepeatedFlag identifies the stable Commandment diagnostic class `repeated-flag`.
	DiagnosticRepeatedFlag DiagnosticCode = "repeated-flag"
	// DiagnosticMissingValue identifies the stable Commandment diagnostic class `missing-value`.
	DiagnosticMissingValue DiagnosticCode = "missing-value"
	// DiagnosticInvalidValue identifies the stable Commandment diagnostic class `invalid-value`.
	DiagnosticInvalidValue DiagnosticCode = "invalid-value"

	// DiagnosticUnexpectedArgument identifies the stable Commandment diagnostic class
	// `unexpected-argument`.
	DiagnosticUnexpectedArgument DiagnosticCode = "unexpected-argument"
	// DiagnosticAmbiguousArgumentForm identifies the stable Commandment diagnostic class
	// `ambiguous-argument-form`.
	DiagnosticAmbiguousArgumentForm DiagnosticCode = "ambiguous-argument-form"
	// DiagnosticInvalidArgumentSyntax identifies the stable Commandment diagnostic class
	// `invalid-argument-syntax`.
	DiagnosticInvalidArgumentSyntax DiagnosticCode = "invalid-argument-syntax"

	// DiagnosticResponseFileAccessUnavailable identifies the stable Commandment diagnostic class
	// `response-file-access-unavailable`.
	DiagnosticResponseFileAccessUnavailable DiagnosticCode = "response-file-access-unavailable"
	// DiagnosticResponseFileLoadFailure identifies the stable Commandment diagnostic class
	// `response-file-load-failure`.
	DiagnosticResponseFileLoadFailure DiagnosticCode = "response-file-load-failure"
	// DiagnosticInvalidResponseFile identifies the stable Commandment diagnostic class
	// `invalid-response-file`.
	DiagnosticInvalidResponseFile DiagnosticCode = "invalid-response-file"
	// DiagnosticInvalidResponseFileSource identifies the stable Commandment diagnostic class
	// `invalid-response-file-source`.
	DiagnosticInvalidResponseFileSource DiagnosticCode = "invalid-response-file-source"
	// DiagnosticResponseFileCycle identifies the stable Commandment diagnostic class
	// `response-file-cycle`.
	DiagnosticResponseFileCycle DiagnosticCode = "response-file-cycle"
	// DiagnosticResponseFileLimitExceeded identifies the stable Commandment diagnostic class
	// `response-file-limit-exceeded`.
	DiagnosticResponseFileLimitExceeded DiagnosticCode = "response-file-limit-exceeded"
	// DiagnosticResponseFileCancellation identifies the stable Commandment diagnostic class
	// `response-file-cancellation`.
	DiagnosticResponseFileCancellation DiagnosticCode = "response-file-cancellation"

	// DiagnosticCommandProviderFailure identifies the stable Commandment diagnostic class
	// `command-provider-failure`.
	DiagnosticCommandProviderFailure DiagnosticCode = "command-provider-failure"
	// DiagnosticInvalidCommandBatch identifies the stable Commandment diagnostic class
	// `invalid-command-batch`.
	DiagnosticInvalidCommandBatch DiagnosticCode = "invalid-command-batch"
	// DiagnosticCommandTargetBlocked identifies the stable Commandment diagnostic class
	// `command-target-blocked`.
	DiagnosticCommandTargetBlocked DiagnosticCode = "command-target-blocked"
	// DiagnosticCommandProviderCancellation identifies the stable Commandment diagnostic class
	// `command-provider-cancellation`.
	DiagnosticCommandProviderCancellation DiagnosticCode = "command-provider-cancellation"

	// DiagnosticValueDomainProvisionFailure identifies the stable Commandment diagnostic class
	// `value-domain-provision-failure`.
	DiagnosticValueDomainProvisionFailure DiagnosticCode = "value-domain-provision-failure"
	// DiagnosticInvalidValueDomain identifies the stable Commandment diagnostic class
	// `invalid-value-domain`.
	DiagnosticInvalidValueDomain DiagnosticCode = "invalid-value-domain"
	// DiagnosticValueDomainProvisionCancellation identifies the stable Commandment diagnostic
	// class `value-domain-provision-cancellation`.
	DiagnosticValueDomainProvisionCancellation DiagnosticCode = "value-domain-provision-cancellation"
	// DiagnosticAmbiguousCommandDefault identifies the stable Commandment diagnostic class
	// `ambiguous-command-default`.
	DiagnosticAmbiguousCommandDefault DiagnosticCode = "ambiguous-command-default"
	// DiagnosticBlockedCommandDefault identifies the stable Commandment diagnostic class
	// `blocked-command-default`.
	DiagnosticBlockedCommandDefault DiagnosticCode = "blocked-command-default"
	// DiagnosticActionConflict identifies the stable Commandment diagnostic class
	// `action-conflict`.
	DiagnosticActionConflict DiagnosticCode = "action-conflict"
	// DiagnosticNotIntroducedValue identifies the stable Commandment diagnostic class
	// `not-introduced-value`.
	DiagnosticNotIntroducedValue DiagnosticCode = "not-introduced-value"
	// DiagnosticRemovedValue identifies the stable Commandment diagnostic class `removed-value`.
	DiagnosticRemovedValue DiagnosticCode = "removed-value"

	// DiagnosticMissingFact identifies the stable Commandment diagnostic class `missing-fact`.
	DiagnosticMissingFact DiagnosticCode = "missing-fact"
	// DiagnosticFactSupplyFailure identifies the stable Commandment diagnostic class
	// `fact-supply-failure`.
	DiagnosticFactSupplyFailure DiagnosticCode = "fact-supply-failure"
	// DiagnosticFactResolutionFailure identifies the stable Commandment diagnostic class
	// `fact-resolution-failure`.
	DiagnosticFactResolutionFailure DiagnosticCode = "fact-resolution-failure"

	// DiagnosticDefaultSupplyFailure identifies the stable Commandment diagnostic class
	// `default-supply-failure`.
	DiagnosticDefaultSupplyFailure DiagnosticCode = "default-supply-failure"
	// DiagnosticValueComputationFailure identifies the stable Commandment diagnostic class
	// `value-computation-failure`.
	DiagnosticValueComputationFailure DiagnosticCode = "value-computation-failure"
	// DiagnosticInputParserFailure identifies the stable Commandment diagnostic class
	// `input-parser-failure`.
	DiagnosticInputParserFailure DiagnosticCode = "input-parser-failure"

	// DiagnosticRuleViolation identifies the stable Commandment diagnostic class `rule-violation`.
	DiagnosticRuleViolation DiagnosticCode = "rule-violation"
	// DiagnosticRuleEvaluationFailure identifies the stable Commandment diagnostic class
	// `rule-evaluation-failure`.
	DiagnosticRuleEvaluationFailure DiagnosticCode = "rule-evaluation-failure"
	// DiagnosticInvalidRuleResult identifies the stable Commandment diagnostic class
	// `invalid-rule-result`.
	DiagnosticInvalidRuleResult DiagnosticCode = "invalid-rule-result"
	// DiagnosticAdvisoryEvaluationFailure identifies the stable Commandment diagnostic class
	// `advisory-evaluation-failure`.
	DiagnosticAdvisoryEvaluationFailure DiagnosticCode = "advisory-evaluation-failure"

	// DiagnosticNotIntroducedCommand identifies the stable Commandment diagnostic class
	// `not-introduced-command`.
	DiagnosticNotIntroducedCommand DiagnosticCode = "not-introduced-command"
	// DiagnosticNotIntroducedFlag identifies the stable Commandment diagnostic class
	// `not-introduced-flag`.
	DiagnosticNotIntroducedFlag DiagnosticCode = "not-introduced-flag"
	// DiagnosticNotIntroducedArgument identifies the stable Commandment diagnostic class
	// `not-introduced-argument`.
	DiagnosticNotIntroducedArgument DiagnosticCode = "not-introduced-argument"

	// DiagnosticRemovedCommand identifies the stable Commandment diagnostic class
	// `removed-command`.
	DiagnosticRemovedCommand DiagnosticCode = "removed-command"
	// DiagnosticRemovedFlag identifies the stable Commandment diagnostic class `removed-flag`.
	DiagnosticRemovedFlag DiagnosticCode = "removed-flag"
	// DiagnosticRemovedArgument identifies the stable Commandment diagnostic class
	// `removed-argument`.
	DiagnosticRemovedArgument DiagnosticCode = "removed-argument"

	// DiagnosticUnavailableCommand identifies the stable Commandment diagnostic class
	// `unavailable-command`.
	DiagnosticUnavailableCommand DiagnosticCode = "unavailable-command"
	// DiagnosticUnavailableFlag identifies the stable Commandment diagnostic class
	// `unavailable-flag`.
	DiagnosticUnavailableFlag DiagnosticCode = "unavailable-flag"
	// DiagnosticUnavailableArgument identifies the stable Commandment diagnostic class
	// `unavailable-argument`.
	DiagnosticUnavailableArgument DiagnosticCode = "unavailable-argument"

	// DiagnosticCompletionFailure identifies the stable Commandment diagnostic class
	// `completion-failure`.
	DiagnosticCompletionFailure DiagnosticCode = "completion-failure"
	// DiagnosticInvalidCompletionRequest identifies the stable Commandment diagnostic class
	// `invalid-completion-request`.
	DiagnosticInvalidCompletionRequest DiagnosticCode = "invalid-completion-request"
	// DiagnosticAmbiguousCompletionTarget identifies the stable Commandment diagnostic class
	// `ambiguous-completion-target`.
	DiagnosticAmbiguousCompletionTarget DiagnosticCode = "ambiguous-completion-target"
	// DiagnosticInvalidCompletionContribution identifies the stable Commandment diagnostic class
	// `invalid-completion-contribution`.
	DiagnosticInvalidCompletionContribution DiagnosticCode = "invalid-completion-contribution"
	// DiagnosticUnsupportedCompletionDelegation identifies the stable Commandment diagnostic class
	// `unsupported-completion-delegation`.
	DiagnosticUnsupportedCompletionDelegation DiagnosticCode = "unsupported-completion-delegation"
	// DiagnosticHelpRenderingFailure identifies the stable Commandment diagnostic class
	// `help-rendering-failure`.
	DiagnosticHelpRenderingFailure DiagnosticCode = "help-rendering-failure"
	// DiagnosticCompletionScriptGenerationFailure identifies the stable Commandment diagnostic
	// class `completion-script-generation-failure`.
	DiagnosticCompletionScriptGenerationFailure DiagnosticCode = "completion-script-generation-failure"
	// DiagnosticOutputWriteFailure identifies the stable Commandment diagnostic class
	// `output-write-failure`.
	DiagnosticOutputWriteFailure DiagnosticCode = "output-write-failure"

	// DiagnosticSubcommandRequired identifies the stable Commandment diagnostic class
	// `subcommand-required`.
	DiagnosticSubcommandRequired DiagnosticCode = "subcommand-required"
	// DiagnosticNotRunnableCommand identifies the stable Commandment diagnostic class
	// `not-runnable-command`.
	DiagnosticNotRunnableCommand DiagnosticCode = "not-runnable-command"

	// DiagnosticMiddlewareProtocolViolation identifies the stable Commandment diagnostic class
	// `middleware-protocol-violation`.
	DiagnosticMiddlewareProtocolViolation DiagnosticCode = "middleware-protocol-violation"

	// DiagnosticNoticeDeliveryFailure identifies the stable Commandment diagnostic class
	// `notice-delivery-failure`.
	DiagnosticNoticeDeliveryFailure DiagnosticCode = "notice-delivery-failure"

	// DiagnosticIncompatibleSignalSource identifies the stable Commandment diagnostic class
	// `incompatible-signal-source`.
	DiagnosticIncompatibleSignalSource DiagnosticCode = "incompatible-signal-source"
	// DiagnosticSignalSourceFailure identifies the stable Commandment diagnostic class
	// `signal-source-failure`.
	DiagnosticSignalSourceFailure DiagnosticCode = "signal-source-failure"
	// DiagnosticSignalActionFailure identifies the stable Commandment diagnostic class
	// `signal-action-failure`.
	DiagnosticSignalActionFailure DiagnosticCode = "signal-action-failure"
	// DiagnosticSignalOverflow identifies the stable Commandment diagnostic class
	// `signal-overflow`.
	DiagnosticSignalOverflow DiagnosticCode = "signal-overflow"
)

// SignalOverflowBoundary identifies the signal pipeline boundary at which bounded
// buffering overflowed. The zero value is unspecified.
type SignalOverflowBoundary uint8

const (
	// SignalOverflowBoundaryUnknown is the zero value and does not identify an overflow boundary.
	SignalOverflowBoundaryUnknown SignalOverflowBoundary = iota
	// SignalOverflowBoundarySource identifies overflow at the signal-source boundary.
	SignalOverflowBoundarySource
	// SignalOverflowBoundaryRouting identifies overflow while routing accepted signal events.
	SignalOverflowBoundaryRouting
	// SignalOverflowBoundaryEndpoint identifies overflow at a bounded signal endpoint.
	SignalOverflowBoundaryEndpoint
)

// SignalOverflowFailure records structured signal overflow state. EndpointID is
// meaningful for endpoint overflow; Capacity and Buffered report the bounded queue
// state observed at failure.
type SignalOverflowFailure struct {
	Boundary   SignalOverflowBoundary
	EndpointID SignalEndpointID
	Capacity   int
	Buffered   int
}

// RuleFailure is the complete Rule-specific structure for a Rule diagnostic. RuleID
// is exact Rule identity; RuleCode is classification only; Subjects and Operands
// retain canonical order. Evaluation failure does not invent ViolationKind, and
// redaction preserves safe Rule structure while suppressing protected literals.
type RuleFailure struct {
	RuleID        RuleID
	RuleKind      RuleKind
	RuleCode      RuleCode
	ViolationKind ViolationKind

	Subjects []ValueID
	Operands []ValueOperand

	Pattern string
	Count   CountRange
}

// InputRejectionDiagnostic is the normalized parser-rejection structure retained by a
// Diagnostic. Code is the parser-local semantic classification, Expected preserves parser
// order, and Spans is the complete globalized parser range when one was supplied.
type InputRejectionDiagnostic struct {
	Code     InputRejectionCode
	Expected []string
	Spans    []InputSpan
}

// Diagnostic is one structured Commandment failure or analysis finding. Code classifies the
// failure while typed identity/provenance fields identify its exact subject. InputRedacted and
// Sensitive distinguish protected presentation from safe structured facts; Message, Reason,
// and Hint are presentation rather than semantic identity.
type Diagnostic struct {
	Code DiagnosticCode

	Rule         *RuleFailure
	Rejection    *InputRejectionDiagnostic
	AdvisoryCode AdvisoryCode

	Message string
	Reason  string
	Hint    string

	Subject     string
	CommandPath []string

	Command     CommandID
	Declaration DeclarationIdentity
	Provider    CommandProviderID
	Default     CommandDefaultID

	ProviderOutput *CommandProviderOutputLocator
	Replacement    *DeclarationReplacement

	InputSource InputSourceID
	Span        *InputSpan
	Origins     []InputOriginID

	Input         string
	InputRedacted bool
	Suggestions   []string
	Usage         []string

	Sensitive bool

	ExitCode     int
	ProducerKind ValueProducerKind
	Tier         ResolutionTier
	Disposition  ValueCandidateDisposition

	RepairIndexes []int

	SignalAction   *SignalActionFailure
	SignalOverflow *SignalOverflowFailure
	NoticeDelivery *NoticeDeliveryFailure
}

// DiagnosticReport is a detached, source-closed collection of Commandment diagnostics.
// Diagnostics are in deterministic order; Sources, Origins, and Repairs contain the complete
// report-local relationships they reference. The zero value is an empty report. Truncated is
// true when eligible diagnostic or recoverable analysis work was omitted, or bounded error
// discovery could not examine all remaining occurrences. It does not prove that an
// unexamined occurrence contains a diagnostic.
// Human publication is a separate writer-aware concern owned by WriteError. Error() / %v remain
// concise ordinary Go identity; %+v on exact Commandment Diagnostic owners is a bounded
// deterministic developer/debug projection. The caller retains destination and process-policy
// ownership.
type DiagnosticReport struct {
	Diagnostics []Diagnostic

	Sources map[InputSourceID]InputSource
	Origins map[InputOriginID]InputOrigin

	Repairs []InputRepair

	Truncated bool
}

// Diagnostics extracts structured Commandment diagnostic payload from err, including wrapped
// or joined Commandment failures, and rebases their report-local provenance into one coherent
// report. Discovery examines at most 4,096 non-nil occurrences using a deterministic fair
// branch schedule. Nil or a fully examined error without diagnostic payload or omitted
// analysis work returns the zero report. Incomplete discovery sets Truncated even when
// no diagnostic was discovered.
func Diagnostics(err error) DiagnosticReport {
	return diagnosticReportFromError(err)
}

// A diagnosticFieldError retains the exact rejected metadata coordinate.
// Its closed caller vocabulary consists of the five diagnostic metadata fields.
type diagnosticFieldError struct {
	field string
	value string
}

func (e diagnosticFieldError) Error() string {
	quoted := strconv.Quote(e.value)
	return "invocation: invalid diagnostic " + e.field + " " + quoted
}

// A diagnosticReplacementError links a rejected replacement to its invalid
// declaration identity without discarding the underlying identity failure.
type diagnosticReplacementError struct{ cause error }

func (e diagnosticReplacementError) Error() string {
	return "invocation: invalid diagnostic replacement target: " + e.cause.Error()
}

func (e diagnosticReplacementError) Unwrap() error { return e.cause }

var (
	errDiagnosticNegativeProviderOutputIndex           = errors.New("invocation: negative provider-output index")
	errDiagnosticInvalidProviderOutputCommandEntryKind = errors.New("invocation: invalid provider-output command-entry kind")
	errDiagnosticInvalidSignalActionFailure            = errors.New("invocation: invalid diagnostic signal action failure")
	errDiagnosticInvalidSignalOverflowFailure          = errors.New("invocation: invalid diagnostic signal overflow failure")
	errDiagnosticEndpointOverflowMissingIdentity       = errors.New("invocation: endpoint overflow lacks endpoint identity")
	errDiagnosticInvalidNoticeDeliveryFailure          = errors.New("invocation: invalid diagnostic notice delivery failure")
	errDiagnosticInvalidRuleIdentityKind               = errors.New("invocation: invalid diagnostic Rule identity/kind")
	errDiagnosticInvalidZeroRuleSubject                = errors.New("invocation: invalid zero Rule subject")
	errDiagnosticInvalidRuleOperandLiteral             = errors.New("invocation: invalid Rule operand literal")
	errDiagnosticInvalidRuleCount                      = errors.New("invocation: invalid Rule count")
	errDiagnosticDeclarationIdentityValueWithoutKind   = errors.New("invocation: diagnostic declaration identity has value without kind")
	errDiagnosticDeclarationIdentitySubjectCount       = errors.New("invocation: diagnostic declaration identity must name exactly one subject")
)

// sourceID and originID name records in a payload or detached report. A
// nonnil allocation scope qualifies the original input record's identity;
// independent payload-local records have no scope.
type (
	sourceID uint32
	originID uint32
)

type analysisPosition struct {
	Offset int
	Line   int
	Column int
}

type span struct {
	Source sourceID
	Entry  int
	Start  analysisPosition
	End    analysisPosition
}

type source struct {
	scope           *inputCounters
	ID              sourceID
	Kind            InputKind
	Revision        string
	Key             string
	Location        string
	Sensitive       bool
	CommandShortcut CommandEntryID
	Entries         []string
	FlatText        *string
}

type origin struct {
	scope     *inputCounters
	ID        originID
	Span      span
	Parents   []originID
	Sensitive bool
}

type replacementPart struct {
	Literal   *string
	Copy      *span
	Sensitive bool
}

type replacement []replacementPart

type textEdit struct {
	Span        span
	Replacement replacement
}

type entryEdit struct {
	Start   int
	End     int
	Entries []replacement
}

type repairSource struct {
	Source sourceID

	TextEdits  []textEdit
	EntryEdits []entryEdit
}

type repair struct {
	Title            string
	PreservesMeaning bool
	Sensitive        bool
	Sources          []repairSource
}

// analysisDiagnosticRuleKind is the projection-layer spelling of the public RuleKind
// vocabulary. It is a detached transport value, not a second Rule authority.
type analysisDiagnosticRuleKind string

const (
	diagnosticRuleCustom       analysisDiagnosticRuleKind = "custom"
	diagnosticRuleRequire      analysisDiagnosticRuleKind = "require"
	diagnosticRuleForbid       analysisDiagnosticRuleKind = "forbid"
	diagnosticRuleNotEmpty     analysisDiagnosticRuleKind = "not-empty"
	diagnosticRuleIn           analysisDiagnosticRuleKind = "in"
	diagnosticRuleNotIn        analysisDiagnosticRuleKind = "not-in"
	diagnosticRuleEqual        analysisDiagnosticRuleKind = "equal"
	diagnosticRuleNotEqual     analysisDiagnosticRuleKind = "not-equal"
	diagnosticRuleBetween      analysisDiagnosticRuleKind = "between"
	diagnosticRuleAtLeast      analysisDiagnosticRuleKind = "at-least"
	diagnosticRuleAtMost       analysisDiagnosticRuleKind = "at-most"
	diagnosticRuleGreaterThan  analysisDiagnosticRuleKind = "greater-than"
	diagnosticRuleLessThan     analysisDiagnosticRuleKind = "less-than"
	diagnosticRuleMatch        analysisDiagnosticRuleKind = "match"
	diagnosticRuleItemCount    analysisDiagnosticRuleKind = "item-count"
	diagnosticRuleContains     analysisDiagnosticRuleKind = "contains"
	diagnosticRuleEachIn       analysisDiagnosticRuleKind = "each-in"
	diagnosticRuleUnique       analysisDiagnosticRuleKind = "unique"
	diagnosticRuleEntryCount   analysisDiagnosticRuleKind = "entry-count"
	diagnosticRuleHasKeys      analysisDiagnosticRuleKind = "has-keys"
	diagnosticRuleKeysIn       analysisDiagnosticRuleKind = "keys-in"
	diagnosticRuleSubsetOf     analysisDiagnosticRuleKind = "subset-of"
	diagnosticRuleDisjoint     analysisDiagnosticRuleKind = "disjoint"
	diagnosticRuleKeysSubsetOf analysisDiagnosticRuleKind = "keys-subset-of"
	diagnosticRuleKeysDisjoint analysisDiagnosticRuleKind = "keys-disjoint"
	diagnosticRuleExactlyOne   analysisDiagnosticRuleKind = "exactly-one"
	diagnosticRuleAllOrNone    analysisDiagnosticRuleKind = "all-or-none"
	diagnosticRuleAtMostOne    analysisDiagnosticRuleKind = "at-most-one"
	diagnosticRuleAtLeastOne   analysisDiagnosticRuleKind = "at-least-one"
)

type analysisDiagnosticValueType struct {
	Kind string
	Name string
}

type diagnosticValueLiteral struct {
	Type analysisDiagnosticValueType
	Text string

	Sensitive bool
	Redacted  bool
}

type diagnosticRuleOperand struct {
	Sensitive bool
	Literal   *diagnosticValueLiteral
}

type analysisDiagnosticRuleFailure struct {
	ID            uint32
	Kind          analysisDiagnosticRuleKind
	Code          string
	ViolationKind analysisDiagnosticViolationKind

	Subjects []uint32
	Operands []diagnosticRuleOperand

	Pattern string

	CountMinimum   int
	CountMaximum   int
	CountUnbounded bool
	CountValid     bool
}

type analysisDiagnosticViolationKind string

const (
	diagnosticViolationInvalid   analysisDiagnosticViolationKind = "invalid"
	diagnosticViolationConflict  analysisDiagnosticViolationKind = "conflict"
	diagnosticViolationDuplicate analysisDiagnosticViolationKind = "duplicate"
)

type analysisDiagnosticProducerKind string

const (
	diagnosticProducerKindFlag              analysisDiagnosticProducerKind = "flag"
	diagnosticProducerKindArgument          analysisDiagnosticProducerKind = "argument"
	diagnosticProducerKindRemainder         analysisDiagnosticProducerKind = "remainder"
	diagnosticProducerKindPassThrough       analysisDiagnosticProducerKind = "pass-through"
	diagnosticProducerKindShortcutDefault   analysisDiagnosticProducerKind = "shortcut-default"
	diagnosticProducerKindEnvironment       analysisDiagnosticProducerKind = "environment"
	diagnosticProducerKindInvocationDefault analysisDiagnosticProducerKind = "invocation-default"
	diagnosticProducerKindComputedDefault   analysisDiagnosticProducerKind = "computed-default"
	diagnosticProducerKindStaticDefault     analysisDiagnosticProducerKind = "static-default"
	diagnosticProducerKindInitial           analysisDiagnosticProducerKind = "initial"
	diagnosticProducerKindSuppliedFact      analysisDiagnosticProducerKind = "supplied-fact"
	diagnosticProducerKindResolvedFact      analysisDiagnosticProducerKind = "resolved-fact"
	diagnosticProducerKindDerived           analysisDiagnosticProducerKind = "derived"
)

type analysisDiagnosticResolutionTier string

const (
	diagnosticResolutionTierExplicit          analysisDiagnosticResolutionTier = "explicit"
	diagnosticResolutionTierShortcutDefault   analysisDiagnosticResolutionTier = "shortcut-default"
	diagnosticResolutionTierEnvironment       analysisDiagnosticResolutionTier = "environment"
	diagnosticResolutionTierInvocationDefault analysisDiagnosticResolutionTier = "invocation-default"
	diagnosticResolutionTierComputedDefault   analysisDiagnosticResolutionTier = "computed-default"
	diagnosticResolutionTierStaticDefault     analysisDiagnosticResolutionTier = "static-default"
	diagnosticResolutionTierInitial           analysisDiagnosticResolutionTier = "initial"
)

type analysisDiagnosticDisposition string

const (
	diagnosticDispositionEffective   analysisDiagnosticDisposition = "effective"
	diagnosticDispositionNoEffect    analysisDiagnosticDisposition = "no-effect"
	diagnosticDispositionSuppressed  analysisDiagnosticDisposition = "suppressed"
	diagnosticDispositionConflicting analysisDiagnosticDisposition = "conflicting"
	diagnosticDispositionRejected    analysisDiagnosticDisposition = "rejected"
	diagnosticDispositionUnresolved  analysisDiagnosticDisposition = "unresolved"
)

// A diagnostic owns one exact declaration tag and ID, not the many mutually
// exclusive public projection fields. Validation rejects incomplete identities.
// The public DeclarationIdentity is constructed only at the projection boundary.
type diagnosticDeclaration struct {
	kind DeclarationKind
	id   uint32
}

type diagnosticProviderOutput struct {
	Index int
	Kind  CommandEntryKind

	Key      string
	Location string
	Redacted bool
}

type diagnosticReplacement struct {
	Target diagnosticDeclaration

	Presentation string

	TargetDeprecatedDuringMigration bool
}

// diagnosticSignalActionKind is the detached projection spelling of the
// public signal action vocabulary. It transports already-finalized failure
// context without becoming signal routing authority.
type diagnosticSignalActionKind string

const (
	diagnosticSignalActionIgnore  diagnosticSignalActionKind = "ignore"
	diagnosticSignalActionCancel  diagnosticSignalActionKind = "cancel"
	diagnosticSignalActionHandle  diagnosticSignalActionKind = "handle"
	diagnosticSignalActionForward diagnosticSignalActionKind = "forward"
	diagnosticSignalActionSend    diagnosticSignalActionKind = "send"
	diagnosticSignalActionAbort   diagnosticSignalActionKind = "abort"
	diagnosticSignalActionReraise diagnosticSignalActionKind = "reraise"
	diagnosticSignalActionEmit    diagnosticSignalActionKind = "emit"
)

type diagnosticSignalAction struct {
	Kind diagnosticSignalActionKind
	Name string

	EndpointID SignalEndpointID

	Signal         Signal
	SignalValue    ValueID
	SignalRedacted bool

	Delayed bool

	Delay         time.Duration
	DelayValue    ValueID
	DelayRedacted bool

	ExitCode int

	Sensitive bool
}

type diagnosticSignalEvent struct {
	Signal Signal
	Origin SignalOrigin
	Sender *SignalSender
	Phase  SignalPhase

	ObservedAt      time.Time
	FirstObservedAt time.Time
	LastObservedAt  time.Time

	FirstOccurrence int
	LastOccurrence  int
	BatchSize       int
}

type diagnosticSignalActionFailure struct {
	CommandPath []string
	PolicyID    SignalPolicyID
	Index       int
	Action      diagnosticSignalAction
	Event       diagnosticSignalEvent
	Phase       SignalPhase
}

type diagnosticSignalOverflowBoundary string

const (
	diagnosticSignalOverflowSource   diagnosticSignalOverflowBoundary = "source"
	diagnosticSignalOverflowRouting  diagnosticSignalOverflowBoundary = "routing"
	diagnosticSignalOverflowEndpoint diagnosticSignalOverflowBoundary = "endpoint"
)

type diagnosticSignalOverflowFailure struct {
	Boundary   diagnosticSignalOverflowBoundary
	EndpointID SignalEndpointID
	Capacity   int
	Buffered   int
}

type analysisDiagnosticNoticePhase string

const (
	diagnosticNoticePhaseAnalysis  analysisDiagnosticNoticePhase = "analysis"
	diagnosticNoticePhaseExecution analysisDiagnosticNoticePhase = "execution"
	diagnosticNoticePhaseCleanup   analysisDiagnosticNoticePhase = "cleanup"
)

type diagnosticNoticeDeliveryFailure struct {
	Index       int
	Phase       analysisDiagnosticNoticePhase
	Code        string
	CommandPath []string
}

type diagnostic struct {
	Code string

	Rule         *analysisDiagnosticRuleFailure
	Rejection    *inputRejectionDiagnostic
	AdvisoryCode string

	Message string
	Reason  string
	Hint    string

	FrameworkMessage bool
	FrameworkReason  bool
	FrameworkHint    bool

	Subject     string
	CommandPath []string

	Command     CommandID
	Declaration diagnosticDeclaration
	Provider    CommandProviderID
	Default     CommandDefaultID

	ProviderOutput *diagnosticProviderOutput
	Replacement    *diagnosticReplacement

	Source  sourceID
	Span    *span
	Origins []originID

	Input         string
	InputRedacted bool
	Expected      []string
	Suggestions   []string
	Usage         []string
	Sensitive     bool

	ExitCode     int
	ProducerKind analysisDiagnosticProducerKind
	Tier         analysisDiagnosticResolutionTier
	Disposition  analysisDiagnosticDisposition

	RepairIndexes []int

	SignalAction   *diagnosticSignalActionFailure
	SignalOverflow *diagnosticSignalOverflowFailure
	NoticeDelivery *diagnosticNoticeDeliveryFailure
}

type inputRejectionDiagnostic struct {
	Code     InputRejectionCode
	Expected []string
	Spans    []span
}

// payload is one frontend-owned diagnostic namespace before standalone report
// extraction. Sources and Origins may contain unrelated operation state;
// extraction retains only the transitive closure needed by diagnostics/repairs.
type payload struct {
	Diagnostics  []diagnostic
	Sources      map[sourceID]source
	Origins      map[originID]origin
	Repairs      []repair
	Truncated    bool
	Presentation *frameworkPresentationState
}

type report struct {
	Diagnostics  []diagnostic
	Sources      map[sourceID]source
	Origins      map[originID]origin
	Repairs      []repair
	Truncated    bool
	presentation *frameworkPresentationState
}

// ResolveFrameworkText resolves a Commandment-owned finite source phrase
// through the operation-local framework presentation context carried by this
// report. Reports without such context preserve source text.
func (r report) ResolveFrameworkText(source string) string {
	if r.presentation == nil {
		return source
	}
	return r.presentation.Resolve(source)
}

func (r report) ApplicationName() string {
	if r.presentation == nil {
		return ""
	}
	return r.presentation.ApplicationName()
}

// An evaluation identity names the originating callback, not its observing context.
type diagnosticOccurrence interface{ diagnosticOccurrence() }

func (*conversionReceipt) diagnosticOccurrence() {}
func (*producerReceipt) diagnosticOccurrence()   {}

type diagnosticFailureError struct {
	payload    payload
	cause      error
	evaluation diagnosticOccurrence
}

func (*diagnosticFailureError) diagnosticOccurrence() {}

func (f *diagnosticFailureError) occurrence() diagnosticOccurrence {
	if f.evaluation != nil {
		return f.evaluation
	}
	return f
}

func (f *diagnosticFailureError) Error() string {
	if len(f.payload.Diagnostics) != 0 && f.payload.Diagnostics[0].Code != "" {
		return "commandment: " + f.payload.Diagnostics[0].Code
	}
	return "commandment: frontend failure"
}

// Format preserves concise ordinary formatting while reserving %+v for the
// bounded deterministic developer/debug Diagnostic projection. End-user
// publication is owned exclusively by WriteError.
func (f *diagnosticFailureError) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('+') && writeDiagnosticDebug(state, f) {
		return
	}
	text := f.Error()
	formatErrorString(state, verb, text)
}

func formatErrorString(state fmt.State, verb rune, text string) {
	format := fmt.FormatString(state, verb)
	_, _ = fmt.Fprintf(state, format, text)
}

func (f *diagnosticFailureError) Unwrap() error { return f.cause }

// ownsDiagnosticPresentation reports whether err itself is the private
// Commandment Diagnostic error that owns canonical human publication. It
// deliberately does not unwrap arbitrary application errors.
func ownsDiagnosticPresentation(err error) bool {
	_, ok := err.(*diagnosticFailureError) //nolint:errorlint // Exact top-level ownership classification is intentional.
	return ok
}

// retainDiagnosticFailure retains a frontend-owned diagnostic payload with an
// optional underlying cause. Producers transfer their detached payload. Once
// retained, its diagnostic and provenance records are immutable; the report
// builder makes detached public projections.
func retainDiagnosticFailure(payload payload, cause error) *diagnosticFailureError {
	failure := &diagnosticFailureError{
		payload: payload,
		cause:   cause,
	}
	return failure
}

// extract returns the deterministic source-closed report from every frontend
// payload reachable through ordinary wrapping or errors.Join. Ordinary errors
// contribute no synthetic diagnostics.
func extract(err error) (report, error) {
	if err == nil {
		return report{}, nil
	}
	payloads, incomplete := collectPayloads(err)
	result, err := buildDiagnosticReport(payloads)
	result.Truncated = result.Truncated || incomplete
	return result, err
}

// buildDiagnosticReport rebases already-known payloads. It does not discover
// errors or infer analysis omission from the shape of a causal error tree.
func buildDiagnosticReport(payloads []payload) (report, error) {
	if len(payloads) == 0 {
		return report{}, nil
	}
	builder := newReportBuilder()
	return builder.build(payloads)
}

func collectPayloads(err error) ([]payload, bool) {
	const maximumDiagnosticOccurrences = 4096
	type occurrence struct {
		failure     *diagnosticFailureError
		firstChild  int
		lastChild   int
		nextSibling int
		expansion   int
	}
	// Index zero is the virtual root. Child links retain canonical order
	// independently of the discovery schedule.
	nodes := []occurrence{{}}
	expanded := make(map[*diagnosticFailureError]int)
	visit := func(current error, parent int) errorVisit {
		index := len(nodes)
		node := occurrence{
			expansion: index,
		}
		decision := errorVisitDescend
		if failure, ok := current.(*diagnosticFailureError); ok { //nolint:errorlint // Exact diagnostic identity.
			node.failure = failure
			if prior, duplicate := expanded[failure]; duplicate {
				node.expansion = prior
				decision = errorVisitSkip
			} else {
				expanded[failure] = index
			}
		}
		nodes = append(nodes, node)
		if last := nodes[parent].lastChild; last != 0 {
			nodes[last].nextSibling = index
		} else {
			nodes[parent].firstChild = index
		}
		nodes[parent].lastChild = index
		return decision
	}
	truncated := walkErrorBranches(err, maximumDiagnosticOccurrences, errorTraversalDiscovery, visit)
	var result []payload
	seen := make(map[*diagnosticFailureError]struct{})
	stack := []int{nodes[0].firstChild}
	for len(stack) != 0 {
		index := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if index == 0 {
			continue
		}
		node := nodes[index]
		stack = append(stack, node.nextSibling)
		if node.failure != nil {
			if _, duplicate := seen[node.failure]; duplicate {
				continue
			}
			seen[node.failure] = struct{}{}
			result = append(result, node.failure.payload)
		}
		stack = append(stack, nodes[node.expansion].firstChild)
	}
	return result, truncated
}

func exactErrorIdentity(left, right error) bool {
	if left == nil || right == nil {
		return false
	}
	return exactInterfaceIdentity(left, right)
}

func exactInterfaceIdentity(left, right any) bool {
	var equal bool
	func() {
		defer func() { _ = recover() }()
		equal = left == right
	}()
	return equal
}

func validateDiagnosticMetadata(diagnostic diagnostic) error {
	if diagnostic.Rule != nil {
		if err := validateDiagnosticRuleFailure(*diagnostic.Rule); err != nil {
			return err
		}
	}
	if diagnostic.ProducerKind != "" && !diagnostic.ProducerKind.valid() {
		failure := diagnosticFieldError{
			field: "producer kind",
			value: string(diagnostic.ProducerKind),
		}
		return failure
	}
	if diagnostic.Tier != "" && !diagnostic.Tier.valid() {
		failure := diagnosticFieldError{
			field: "resolution tier",
			value: string(diagnostic.Tier),
		}
		return failure
	}
	if diagnostic.Disposition != "" && !diagnostic.Disposition.valid() {
		failure := diagnosticFieldError{
			field: "candidate disposition",
			value: string(diagnostic.Disposition),
		}
		return failure
	}
	if err := validateDiagnosticDeclarationIdentity(diagnostic.Declaration); err != nil {
		return err
	}
	if diagnostic.Replacement != nil {
		if err := validateDiagnosticDeclarationIdentity(diagnostic.Replacement.Target); err != nil {
			failure := diagnosticReplacementError{
				cause: err,
			}
			return failure
		}
	}
	if diagnostic.ProviderOutput != nil {
		if diagnostic.ProviderOutput.Index < 0 {
			return errDiagnosticNegativeProviderOutputIndex
		}
		switch diagnostic.ProviderOutput.Kind {
		case CommandEntryCanonical,
			CommandEntryAlias,
			CommandEntryShortcut:
		default:
			return errDiagnosticInvalidProviderOutputCommandEntryKind
		}
	}
	if diagnostic.SignalAction != nil {
		if err := validateDiagnosticSignalActionFailure(*diagnostic.SignalAction); err != nil {
			return err
		}
	}
	if diagnostic.SignalOverflow != nil {
		if !diagnostic.SignalOverflow.Boundary.valid() {
			return errDiagnosticInvalidSignalOverflowFailure
		}
		if diagnostic.SignalOverflow.Capacity < 0 {
			return errDiagnosticInvalidSignalOverflowFailure
		}
		if diagnostic.SignalOverflow.Buffered < 0 {
			return errDiagnosticInvalidSignalOverflowFailure
		}
		if diagnostic.SignalOverflow.Boundary == diagnosticSignalOverflowEndpoint &&
			!diagnostic.SignalOverflow.EndpointID.present() {
			return errDiagnosticEndpointOverflowMissingIdentity
		}
	}
	if diagnostic.NoticeDelivery != nil {
		if diagnostic.NoticeDelivery.Index < 0 {
			return errDiagnosticInvalidNoticeDeliveryFailure
		}
		if !diagnostic.NoticeDelivery.Phase.valid() {
			return errDiagnosticInvalidNoticeDeliveryFailure
		}
		if diagnostic.NoticeDelivery.Code == "" {
			return errDiagnosticInvalidNoticeDeliveryFailure
		}
	}
	return nil
}

func validateDiagnosticSignalActionFailure(failure diagnosticSignalActionFailure) error {
	event := failure.Event
	action := failure.Action
	if !failure.PolicyID.present() {
		return errDiagnosticInvalidSignalActionFailure
	}
	if failure.Index < 0 {
		return errDiagnosticInvalidSignalActionFailure
	}
	if !failure.Phase.valid() {
		return errDiagnosticInvalidSignalActionFailure
	}
	if !event.Phase.valid() {
		return errDiagnosticInvalidSignalActionFailure
	}
	if !event.Origin.valid() {
		return errDiagnosticInvalidSignalActionFailure
	}
	if !event.Signal.valid() {
		return errDiagnosticInvalidSignalActionFailure
	}
	if event.FirstOccurrence < 0 {
		return errDiagnosticInvalidSignalActionFailure
	}
	if event.LastOccurrence < 0 {
		return errDiagnosticInvalidSignalActionFailure
	}
	if event.BatchSize < 0 {
		return errDiagnosticInvalidSignalActionFailure
	}
	if !action.Kind.valid() {
		return errDiagnosticInvalidSignalActionFailure
	}
	return nil
}

func validateDiagnosticRuleFailure(rule analysisDiagnosticRuleFailure) error {
	if rule.ID == 0 {
		return errDiagnosticInvalidRuleIdentityKind
	}
	if !rule.Kind.valid() {
		return errDiagnosticInvalidRuleIdentityKind
	}
	if rule.ViolationKind != "" && !rule.ViolationKind.valid() {
		failure := diagnosticFieldError{
			field: "violation kind",
			value: string(rule.ViolationKind),
		}
		return failure
	}
	if slices.Contains(rule.Subjects, 0) {
		return errDiagnosticInvalidZeroRuleSubject
	}
	for _, operand := range rule.Operands {
		if operand.Literal == nil {
			continue
		}
		literal := operand.Literal
		if !literal.Type.valid() {
			return errDiagnosticInvalidRuleOperandLiteral
		}
		if literal.Redacted && literal.Text != "" {
			return errDiagnosticInvalidRuleOperandLiteral
		}
	}
	if rule.CountValid {
		if rule.CountMinimum < 0 {
			return errDiagnosticInvalidRuleCount
		}
		if !rule.CountUnbounded && rule.CountMaximum < rule.CountMinimum {
			return errDiagnosticInvalidRuleCount
		}
	}
	return nil
}

func (v analysisDiagnosticValueType) valid() bool {
	switch v.Kind {
	case "bool", "count", "int", "uint", "string", "sequence", "keyed":
		return v.Name == ""
	case "custom":
		return true
	default:
		return false
	}
}

func (k diagnosticSignalActionKind) valid() bool {
	switch k {
	case diagnosticSignalActionIgnore,
		diagnosticSignalActionCancel,
		diagnosticSignalActionHandle,
		diagnosticSignalActionForward,
		diagnosticSignalActionSend,
		diagnosticSignalActionAbort,
		diagnosticSignalActionReraise,
		diagnosticSignalActionEmit:
		return true
	default:
		return false
	}
}

func (b diagnosticSignalOverflowBoundary) valid() bool {
	switch b {
	case diagnosticSignalOverflowSource, diagnosticSignalOverflowRouting, diagnosticSignalOverflowEndpoint:
		return true
	default:
		return false
	}
}

func (p analysisDiagnosticNoticePhase) valid() bool {
	switch p {
	case diagnosticNoticePhaseAnalysis, diagnosticNoticePhaseExecution, diagnosticNoticePhaseCleanup:
		return true
	default:
		return false
	}
}

func (k analysisDiagnosticRuleKind) valid() bool {
	switch k {
	case diagnosticRuleCustom,
		diagnosticRuleRequire,
		diagnosticRuleForbid,
		diagnosticRuleNotEmpty,
		diagnosticRuleIn,
		diagnosticRuleNotIn,
		diagnosticRuleEqual,
		diagnosticRuleNotEqual,
		diagnosticRuleBetween,
		diagnosticRuleAtLeast,
		diagnosticRuleAtMost,
		diagnosticRuleGreaterThan,
		diagnosticRuleLessThan,
		diagnosticRuleMatch,
		diagnosticRuleItemCount,
		diagnosticRuleContains,
		diagnosticRuleEachIn,
		diagnosticRuleUnique,
		diagnosticRuleEntryCount,
		diagnosticRuleHasKeys,
		diagnosticRuleKeysIn,
		diagnosticRuleSubsetOf,
		diagnosticRuleDisjoint,
		diagnosticRuleKeysSubsetOf,
		diagnosticRuleKeysDisjoint,
		diagnosticRuleExactlyOne,
		diagnosticRuleAllOrNone,
		diagnosticRuleAtMostOne,
		diagnosticRuleAtLeastOne:
		return true
	default:
		return false
	}
}

func (k analysisDiagnosticViolationKind) valid() bool {
	switch k {
	case diagnosticViolationInvalid, diagnosticViolationConflict, diagnosticViolationDuplicate:
		return true
	default:
		return false
	}
}

func (k analysisDiagnosticProducerKind) valid() bool {
	switch k {
	case diagnosticProducerKindFlag,
		diagnosticProducerKindArgument,
		diagnosticProducerKindRemainder,
		diagnosticProducerKindPassThrough,
		diagnosticProducerKindShortcutDefault,
		diagnosticProducerKindEnvironment,
		diagnosticProducerKindInvocationDefault,
		diagnosticProducerKindComputedDefault,
		diagnosticProducerKindStaticDefault,
		diagnosticProducerKindInitial,
		diagnosticProducerKindSuppliedFact,
		diagnosticProducerKindResolvedFact,
		diagnosticProducerKindDerived:
		return true
	default:
		return false
	}
}

func (t analysisDiagnosticResolutionTier) valid() bool {
	switch t {
	case diagnosticResolutionTierExplicit,
		diagnosticResolutionTierShortcutDefault,
		diagnosticResolutionTierEnvironment,
		diagnosticResolutionTierInvocationDefault,
		diagnosticResolutionTierComputedDefault,
		diagnosticResolutionTierStaticDefault,
		diagnosticResolutionTierInitial:
		return true
	default:
		return false
	}
}

func (d analysisDiagnosticDisposition) valid() bool {
	switch d {
	case diagnosticDispositionEffective,
		diagnosticDispositionNoEffect,
		diagnosticDispositionSuppressed,
		diagnosticDispositionConflicting,
		diagnosticDispositionRejected,
		diagnosticDispositionUnresolved:
		return true
	default:
		return false
	}
}

func validateDiagnosticDeclarationIdentity(identity diagnosticDeclaration) error {
	if identity.kind == DeclarationKindUnknown {
		if identity.id != 0 {
			return errDiagnosticDeclarationIdentityValueWithoutKind
		}
		return nil
	}
	if identity.id == 0 {
		return errDiagnosticDeclarationIdentitySubjectCount
	}
	switch identity.kind {
	case DeclarationKindCommandEntry, DeclarationKindActionEntry, DeclarationKindFlag,
		DeclarationKindFlagSpelling, DeclarationKindArgumentForm, DeclarationKindArgumentTerm,
		DeclarationKindEnvironmentInput, DeclarationKindValueDomainEntry:
		return nil
	default:
		kindText := fmt.Sprint(identity.kind)
		failure := diagnosticFieldError{
			field: "declaration kind",
			value: kindText,
		}
		return failure
	}
}

// The materialization owner seals one diagnostic carrier with its failed
// outcome. Response promotion and repeated consumers retain this exact error.
// Apply the diagnostic budget only when publishing the invocation's failures.
func (op *invocation) materializationDiagnosticFailure(model *model, item diagnostic, cause error) error {
	if item.Command.present() {
		item.CommandPath = model.pathNames(item.Command)
	}
	presentation := op.FrameworkPresentation()
	failure := payload{
		Presentation: presentation,
		Diagnostics:  []diagnostic{item},
	}
	return retainDiagnosticFailure(failure, cause)
}

// establishedGrammarFailures publishes accepted materialization, prerequisite,
// and grammar observations without demanding more work after a terminal failure.
func (op *invocation) establishedGrammarFailures(grammar *grammarResult) error {
	providerOutcomes := op.analysis.providers.outcomes()
	materialization := op.materializationFailure(providerOutcomes)
	state := op.analysis
	dependencySnapshot := state.dependencySnapshot()
	dependencies := state.settledValueFailures(op, state.model, dependencySnapshot)
	var grammarFailure error
	if grammar != nil {
		grammarFailure = grammarResultFailure(op, *grammar)
	}
	return joinOrdered(materialization, dependencies, grammarFailure)
}

func (op *invocation) budgetFailure(failure error) error {
	presentation := op.FrameworkPresentation()
	limit := op.DiagnosticLimit()
	budget := diagnosticBudget{
		owner: presentation,
		limit: limit,
	}
	return budget.retain(failure)
}

func (op *invocation) retainDiagnosticFailure(failure payload, cause error) error {
	limit := op.DiagnosticLimit()
	retained, omitted := diagnosticRetention(limit, 0, len(failure.Diagnostics))
	failure.Diagnostics = failure.Diagnostics[:retained]
	failure.Truncated = failure.Truncated || omitted
	return retainDiagnosticFailure(failure, cause)
}

func diagnosticRetention(limit, used, available int) (int, bool) {
	remaining := max(limit-used, 0)
	retained := min(available, remaining)
	return retained, retained < available
}

// Diagnostic admission counts exact owned occurrences, not host causes.
// Recovery and publication use independent admissions: recovery bounds work;
// publication selects the canonical order and records participant indexes.
type diagnosticRange struct {
	start, end int
}

type diagnosticAdmission struct {
	count  int
	ranges map[diagnosticOccurrence]diagnosticRange
}

func (a *diagnosticAdmission) admit(limit, available int) (diagnosticRange, bool) {
	retained, omitted := diagnosticRetention(limit, a.count, available)
	span := diagnosticRange{
		start: a.count,
		end:   a.count + retained,
	}
	a.count = span.end
	return span, omitted
}

func (a *diagnosticAdmission) observe(limit int, failure *diagnosticFailureError) (diagnosticRange, bool, bool) {
	if span, ok := a.ranges[failure.occurrence()]; ok {
		return span, true, false
	}
	span, omitted := a.admit(limit, len(failure.payload.Diagnostics))
	if a.ranges == nil {
		a.ranges = make(map[diagnosticOccurrence]diagnosticRange)
	}
	a.ranges[failure.occurrence()] = span
	return span, false, omitted
}

type diagnosticBudget struct {
	owner       *frameworkPresentationState
	limit       int
	payloads    []payload
	admission   diagnosticAdmission
	evaluations map[diagnosticOccurrence]*diagnosticFailureError
}

func (b *diagnosticBudget) retain(failure error) error {
	b.evaluations = reconcileFailures(b.owner, failure)
	_, retained := b.retainOwned(failure)
	return retained
}

// Translate failures into the existing artifact namespace. Accepted input
// identities converge; disjoint records allocate after the accepted IDs.
func (b *diagnosticBudget) reportAfter(operation *invocation, sources map[InputSourceID]InputSource, origins map[InputOriginID]InputOrigin) DiagnosticReport {
	if len(b.payloads) == 0 {
		diagnosticReport := DiagnosticReport{
			Sources: sources,
			Origins: origins,
		}
		return diagnosticReport
	}
	builder := newReportBuilder()
	builder.retainInput(operation.analysis, sources, origins)
	owned, err := builder.build(b.payloads)
	if err != nil {
		errorText := err.Error()
		panic("cli: invalid invocation diagnostic payload: " + errorText)
	}
	report := owned.public()
	if sources == nil && len(report.Sources) != 0 {
		sources = make(map[InputSourceID]InputSource, len(report.Sources))
	}
	if origins == nil && len(report.Origins) != 0 {
		origins = make(map[InputOriginID]InputOrigin, len(report.Origins))
	}
	maps.Copy(sources, report.Sources)
	maps.Copy(origins, report.Origins)
	report.Sources, report.Origins = sources, origins
	return report
}

// Return whether an owned occurrence changed; identity comparison alone
// cannot establish that a noncomparable application cause was unchanged.
func (b *diagnosticBudget) retainOwned(failure error) (bool, error) {
	switch owned := failure.(type) { //nolint:errorlint // Exact owned carrier classification.
	case *orderedError:
		var branches []error
		for index, branch := range owned.errors {
			branchChanged, retained := b.retainOwned(branch)
			if !branchChanged {
				if branches != nil {
					branches[index] = branch
				}
				continue
			}
			if branches == nil {
				branches = slices.Clone(owned.errors)
			}
			branches[index] = retained
		}
		if branches != nil {
			return true, joinOrdered(branches...)
		}
	case inputParserFailureError:
		if owned.key != nil || owned.evaluation != nil {
			owned.key = nil
			owned.evaluation = nil
			return true, owned
		}
	case *inputRejectionError:
		if owned.key != nil {
			detached := *owned
			detached.key = nil
			return true, &detached
		}
	case *diagnosticFailureError:
		if owned.payload.Presentation != b.owner {
			return false, failure
		}
		if canonical := b.evaluations[owned.occurrence()]; canonical != nil {
			owned = canonical
		}
		span, repeated, omitted := b.admission.observe(b.limit, owned)
		if repeated {
			return true, nil
		}
		admitted := owned.payload
		admitted.Diagnostics = admitted.Diagnostics[:span.end-span.start]
		admitted.Truncated = admitted.Truncated || omitted
		b.payloads = append(b.payloads, admitted)
		// A grammar failure can retain an already-owned value diagnostic as
		// its cause. Select those nested owned occurrences in the same budget.
		// Do not call application-owned Unwrap methods or cross a foreign
		// presentation boundary.
		changed, cause := b.retainOwned(owned.cause)
		// The published error needs the application cause, not the operation's
		// memo key or the frozen evaluation record. Keep the parser-failure
		// boundary while releasing its private evaluation coordinate.
		if omitted || changed || owned.evaluation != nil {
			failure := retainDiagnosticFailure(admitted, cause)
			return true, failure
		}
	}
	return false, failure
}

// reconcileFailures collects the observing payloads that actually
// reach publication. A speculative evaluation that did not reach the error
// tree has no diagnostic authority. Reconcile before budgeting so a later
// observer can restrict a singular field or require redaction of an earlier one.
func collectEvaluationFailures(owner *frameworkPresentationState, failure error) map[diagnosticOccurrence][]*diagnosticFailureError {
	groups := make(map[diagnosticOccurrence][]*diagnosticFailureError)
	seen := make(map[*diagnosticFailureError]struct{})
	var visit func(error)
	visit = func(err error) {
		switch node := err.(type) { //nolint:errorlint // Only owned carriers participate.
		case *orderedError:
			for _, child := range node.errors {
				visit(child)
			}
		case *diagnosticFailureError:
			if node.payload.Presentation != owner {
				return
			}
			if _, exists := seen[node]; exists {
				return
			}
			seen[node] = struct{}{}
			if node.evaluation != nil {
				groups[node.evaluation] = append(groups[node.evaluation], node)
			}
			visit(node.cause)
		}
	}
	visit(failure)
	return groups
}

func reconcileFailures(owner *frameworkPresentationState, failure error) map[diagnosticOccurrence]*diagnosticFailureError {
	groups := collectEvaluationFailures(owner, failure)
	var result map[diagnosticOccurrence]*diagnosticFailureError
	for evaluation, group := range groups {
		if len(group) <= 1 {
			continue
		}
		contexts := make([]payload, len(group))
		for i, observer := range group {
			contexts[i] = observer.payload
		}
		report, err := buildDiagnosticReport(contexts)
		if err != nil {
			errorText := err.Error()
			panic("cli: invalid evaluation failure provenance: " + errorText)
		}
		// Raw callback failures carry a single diagnostic, possibly omitted
		// by the local bound. No rejection or repair is an evaluation failure.
		if len(report.Diagnostics) == 0 {
			continue
		}
		item := report.Diagnostics[0]
		for _, other := range report.Diagnostics[1:] {
			if item.Declaration != other.Declaration {
				item.Declaration = diagnosticDeclaration{}
				item.Replacement = nil
			}
			if item.Subject != other.Subject {
				item.Subject = ""
			}
			if item.Source != other.Source {
				item.Source = 0
			}
			if item.Span == nil || other.Span == nil || *item.Span != *other.Span {
				item.Span = nil
			}
			if item.Command != other.Command {
				item.Command = 0
				item.CommandPath = nil
			}
			if !slices.Equal(item.CommandPath, other.CommandPath) {
				item.CommandPath = nil
			}
			if item.ProducerKind != other.ProducerKind {
				item.ProducerKind = ""
			}
			if item.Tier != other.Tier {
				item.Tier = ""
			}
			if item.Disposition != other.Disposition {
				item.Disposition = ""
			}
			if item.Input != other.Input {
				item.Input = ""
			}
			if !slices.Equal(item.Expected, other.Expected) {
				item.Expected = nil
			}
			if !slices.Equal(item.Suggestions, other.Suggestions) {
				item.Suggestions = nil
			}
			item.Sensitive = item.Sensitive || other.Sensitive
			item.InputRedacted = item.InputRedacted || other.InputRedacted
			for _, origin := range other.Origins {
				if !slices.Contains(item.Origins, origin) {
					item.Origins = append(item.Origins, origin)
				}
			}
		}
		if item.Sensitive {
			item.Input = ""
			item.InputRedacted = true
			item.Expected = nil
			item.Suggestions = nil
		}
		failurePayload := payload{
			Diagnostics:  []diagnostic{item},
			Sources:      report.Sources,
			Origins:      report.Origins,
			Presentation: report.presentation,
			Truncated:    report.Truncated,
		}
		canonical := retainDiagnosticFailure(failurePayload, group[0].cause)
		canonical.evaluation = evaluation
		if result == nil {
			result = make(map[diagnosticOccurrence]*diagnosticFailureError)
		}
		result[evaluation] = canonical
	}
	return result
}

func (b *branch) diagnosticPayload(operation *invocation, truncated bool) payload {
	presentation := operation.FrameworkPresentation()
	payload := payload{
		Sources:      make(map[sourceID]source),
		Origins:      make(map[originID]origin),
		Truncated:    truncated,
		Presentation: presentation,
	}
	env := operation.input.environment
	for _, inputSource := range b.sourcesSnapshot() {
		id := sourceID(inputSource.id.value)
		sourceKind := inputSource.Kind()
		sourceRevision := inputSource.Revision()
		sourceKey := inputSource.Key()
		sourceLocation := inputSource.Location()
		commandShortcut := inputSource.CommandShortcut()
		projected := source{
			scope:           inputSource.scope,
			ID:              id,
			Kind:            sourceKind,
			Revision:        sourceRevision,
			Key:             sourceKey,
			Location:        sourceLocation,
			Sensitive:       inputSource.sensitive,
			CommandShortcut: commandShortcut,
		}
		if text, ok := inputSource.FlatText(); ok {
			projected.FlatText = new(text)
		}
		switch inputSource.id {
		case b.provenance.argumentSource.id:
			// Origins and the revision address the original invocation input,
			// not the branch's expanded grammar tokens.
			projected.Entries = slices.Clone(operation.input.args)
		case b.provenance.environmentSource.id:
			projected.Entries = make([]string, len(env))
			for i, entry := range env {
				projected.Entries[i] = entry.Name + "=" + entry.Value
			}
		default:
			if inputSource.Kind() == InputKindShortcut {
				projected.Entries = slices.Clone(b.provenance.shortcutInputEntries[inputSource.id])
			}
		}
		payload.Sources[id] = projected
	}
	for _, inputOrigin := range b.originsSnapshot() {
		id := originID(inputOrigin.id.value)
		originSpan := inputOrigin.span
		parents := make([]originID, len(inputOrigin.parents))
		for i, parent := range inputOrigin.parents {
			parents[i] = originID(parent.value)
		}
		spanValue := span{
			Source: sourceID(originSpan.Source.value),
			Entry:  originSpan.Entry,
			Start: analysisPosition{
				Offset: originSpan.Start,
			},
			End: analysisPosition{
				Offset: originSpan.End,
			},
		}
		payload.Origins[id] = origin{
			scope:     inputOrigin.scope,
			ID:        id,
			Span:      spanValue,
			Parents:   parents,
			Sensitive: inputOrigin.sensitive,
		}
	}
	return payload
}
