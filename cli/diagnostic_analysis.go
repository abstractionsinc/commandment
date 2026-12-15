package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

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
