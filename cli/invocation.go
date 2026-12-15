package cli

import (
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// errInvalidEnvironmentEntry is the fixed parse failure for a missing '='.
var errInvalidEnvironmentEntry = errors.New("cli: malformed environment entry")

// Env is an explicit environment snapshot for an invocation. Entry order is
// preserved; use EnvFromMap when a deterministic name-sorted projection of a map
// is desired.
type Env []EnvEntry

// EnvEntry is one environment name/value pair supplied to invocation analysis.
type EnvEntry struct {
	Name  string
	Value string
}

// EnvFromEnviron converts name=value entries to Env in input order. It returns an
// error when any entry has no '=' separator.
func EnvFromEnviron(entries []string) (Env, error) {
	environment := make(Env, 0, len(entries))
	for _, entry := range entries {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			return nil, errInvalidEnvironmentEntry
		}
		environment = append(environment, EnvEntry{
			Name:  name,
			Value: value,
		})
	}
	return environment, nil
}

// EnvFromMap converts a map to Env in deterministic lexical name order.
func EnvFromMap(values map[string]string) Env {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	environment := make(Env, 0, len(names))
	for _, name := range names {
		environment = append(environment, EnvEntry{
			Name:  name,
			Value: values[name],
		})
	}
	return environment
}

// RunRequest supplies one explicit in-process execution. Its slices and host
// capabilities belong to that operation; absent optional capabilities remain
// absent rather than being read implicitly from the process. WorkingDirectory,
// environment, streams, signals, notice delivery, locale, and analysis limits
// are therefore caller-owned invocation inputs.
type RunRequest struct {
	Args []string
	Env  Env

	// WorkingDirectory is the invocation-relative working-directory value. An empty
	// value remains empty; Run does not read the process working directory.
	WorkingDirectory string
	ResponseFiles    ResponseFileAccess
	Defaults         []DefaultProvider
	Facts            []FactProvider

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	Signals SignalHost
	Notify  NoticeHandler

	Locale Locale
	Limits AnalysisLimits
}

// InspectionRequest supplies the explicit host and input state used to analyze
// an invocation without executing it. SignalHostCapabilities carries only
// invocation-owned host capability facts; no live signal runtime is started.
type InspectionRequest struct {
	Args []string
	Env  Env

	// WorkingDirectory is the invocation-relative working-directory value. An empty
	// value remains empty; Inspect does not read the process working directory.
	WorkingDirectory string
	ResponseFiles    ResponseFileAccess
	Defaults         []DefaultProvider
	Facts            []FactProvider

	SignalHostCapabilities SignalHostCapabilities

	Locale Locale
	Limits AnalysisLimits
}

func cloneCommandSelection(selection CommandSelection) CommandSelection {
	selection.Path = append([]CommandID(nil), selection.Path...)
	selection.Steps = append([]CommandSelectionStep(nil), selection.Steps...)
	for index := range selection.Steps {
		selection.Steps[index].Commands = append([]CommandID(nil), selection.Steps[index].Commands...)
	}
	return selection
}

var errInvalidInvocationProvider = errors.New("cli: invalid invocation provider")

var errInvalidEnvironment = errors.New("invalid prepared environment input")

// invocationInput is the detached cross-frontend semantic input retained for one invocation.
// Frontend-only process, completion, and inspection capabilities remain with their frontend owners.
type invocationInput struct {
	frontendExport   CommandID // Run-owned exact frontend export identity.
	args             []string
	environment      []EnvEntry
	workingDirectory string
	responseFiles    ResponseFileAccess
	defaults         []DefaultProvider
	facts            []FactProvider
	locale           Locale
	limits           AnalysisLimits
}

func (p typedDefaultProvider[C]) validDefaultProvider() bool { return p.provide != nil }

func (p typedFactProvider[C]) validFactProvider() bool { return p.provide != nil }

func snapshotInvocationInput(input invocationInput) (invocationInput, error) {
	normalized, err := normalizeAnalysisLimits(input.limits)
	if err != nil {
		return invocationInput{}, err
	}
	defaultSnapshot := append([]DefaultProvider(nil), input.defaults...)
	factSnapshot := append([]FactProvider(nil), input.facts...)
	if !validDefaultProviderList(defaultSnapshot) {
		return invocationInput{}, errInvalidInvocationProvider
	}
	if !validFactProviderList(factSnapshot) {
		return invocationInput{}, errInvalidInvocationProvider
	}
	input.args = append([]string(nil), input.args...)
	input.environment = append([]EnvEntry(nil), input.environment...)
	input.defaults = defaultSnapshot
	input.facts = factSnapshot
	input.limits = normalized
	return input, nil
}

func validDefaultProviderList(providers []DefaultProvider) bool {
	for _, provider := range providers {
		if provider == nil {
			return false
		}
		state, ok := provider.(defaultProviderRunner)
		if !ok || !state.validDefaultProvider() {
			return false
		}
	}
	return true
}

func validFactProviderList(providers []FactProvider) bool {
	for _, provider := range providers {
		if provider == nil {
			return false
		}
		state, ok := provider.(factProviderRunner)
		if !ok || !state.validFactProvider() {
			return false
		}
	}
	return true
}

func validEnvironmentEntry(entry EnvEntry) bool {
	if entry.Name == "" || strings.ContainsAny(entry.Name, "=\x00") {
		return false
	}
	return !strings.ContainsRune(entry.Value, '\x00')
}

type invocation struct {
	// factEvaluations is the operation-owned fact-provider evaluation store. It
	// is keyed by the exact command declaration, provider and established fact
	// configuration observation, so equivalent branch views reuse one evaluation
	// while different observations evaluate independently.
	factEvaluations map[factEvaluationKey][]factEvaluation
	supplyMessage   string

	// Operation-owned validated domain snapshots keyed by declaration birth and
	// the exact authorized observation. Branch-local entry identities and
	// publication remain per view.
	domainEvaluations domainEvaluations

	// responseFailureMu protects operation-owned failure wrappers keyed by exact
	// acquisition or lexical admission. The receipt itself never stores a
	// branch-local failure.
	responseFailureMu sync.Mutex
	responseFailures  map[responseFailureEvent]error
	inputOccurrence   atomic.Uint64
	scope             identityScope

	program   program
	callbacks declarationCallbacks
	input     invocationInput

	signalDescription signalDescription
	presentation      *frameworkPresentationState

	publication publicationBarrier
	analysis    *branch
}

// beginInvocation creates the stable operation shell without starting semantic analysis.
func beginInvocation(base program, callbacks declarationCallbacks, identity *applicationIdentity, signalDescription signalDescription, input invocationInput) (*invocation, error) {
	if !base.Valid() {
		panic("invocation: invalid application declarations")
	}
	if identity == nil {
		panic("invocation: invalid application identity")
	}
	for _, entry := range input.environment {
		if !validEnvironmentEntry(entry) {
			return nil, errInvalidEnvironment
		}
	}

	application := base.Application()
	presentation := prepareFrameworkPresentationState(application.frameworkLocalization, application.name)
	operation := &invocation{
		scope: identityScope{
			application: identity,
			operation:   &operationIdentity{},
		},
		program:           base,
		supplyMessage:     "invocation value supply failed",
		callbacks:         callbacks,
		input:             input,
		signalDescription: signalDescription,
		presentation:      presentation,
	}

	return operation, nil
}

func (op *invocation) DiagnosticLimit() int { return op.input.limits.Diagnostics }
