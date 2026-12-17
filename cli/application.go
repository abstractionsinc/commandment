package cli

import "context"

// Application is an immutable compiled Commandment program. Its zero value is
// invalid; construct one with Compile. A compiled Application is reusable, and
// each Run, Inspect, Complete, Schema, or Reference operation owns independent
// operation state over the same accepted declarations.
type Application struct {
	_ [0]func()

	identity        *applicationIdentity
	program         program
	callbacks       declarationCallbacks
	shellCompletion shellCompletionCatalog
	signalSources   []compiledSignalSource
}

func (a Application) valid() bool {
	if a.identity == nil {
		return false
	}
	return a.program.Valid()
}

func (a Application) mustStaticProgram() program {
	if !a.valid() {
		panic("cli: invalid Application")
	}
	return a.program
}

func requireContext(ctx context.Context) context.Context {
	if ctx == nil {
		panic("cli: nil context")
	}
	return ctx
}

func (a Application) availableSignalSources(includeProcess bool) []compiledSignalSource {
	sources := freezeCompiledSignalSources(a.signalSources)
	return availableSignalSources(sources, includeProcess)
}

// ProcessRequest supplies host-scoped runtime inputs for Application.RunProcess without replacing
// process argv, environment, working directory, response-file access, streams, or signal handling.
type ProcessRequest struct {
	Defaults []DefaultProvider
	Notify   NoticeHandler
}

// RunFromProcess runs the application using the current process integration and the same
// invocation lifecycle as Run.
func (a Application) RunFromProcess(ctx context.Context) error {
	return a.RunProcess(ctx, ProcessRequest{})
}

// RunProcess runs the application using the current process integration together with the
// host-scoped defaults and notice handler in request.
func (a Application) RunProcess(ctx context.Context, request ProcessRequest) error {
	ctx = requireContext(ctx)
	return runApplicationFromProcess(ctx, a, request)
}

// Run executes one invocation using the explicit host state in request.
func (a Application) Run(ctx context.Context, request RunRequest) error {
	ctx = requireContext(ctx)
	a.mustStaticProgram()
	signalSources := a.availableSignalSources(false)
	return runApplication(ctx, a, signalSources, request)
}

// Complete analyzes one completion request against the application and returns its detached completion result.
func (a Application) Complete(ctx context.Context, request CompletionRequest) (Completion, error) {
	ctx = requireContext(ctx)
	result, err := completeApplication(ctx, a, request)
	canonicalizeCompletionResult(&result)
	return result, err
}

// ShellCompletionScript returns the canonical generated source artifact for shell with
// an empty ShellCompletionGeneration.TargetVersion. The provider need not belong to the
// Definition-owned shell-completion catalog.
func (a Application) ShellCompletionScript(shell ShellCompletionProvider) (string, error) {
	return a.ShellCompletionScriptWithOptions(shell, ShellCompletionOptions{})
}

// ShellCompletionScriptWithOptions generates an integration with the selected
// syntax target and description policy, independently of the Definition catalog.
func (a Application) ShellCompletionScriptWithOptions(shell ShellCompletionProvider, options ShellCompletionOptions) (string, error) {
	if shell == nil {
		return "", errInvalidShellCompletionProvider
	}
	model := a.mustStaticProgram()
	application := model.Application()
	descriptor := shell()
	return descriptor.generate(application.name, options)
}

// ShellCompletionScriptForVersion returns the generated source artifact targeting a
// nonempty shell syntax version. The provider need not belong to the Definition-owned
// shell-completion catalog. Version-insensitive built-ins reject a target instead of
// ignoring it. Version-sensitive built-ins interpret the target according to their
// documented support contract. Custom generators receive version verbatim as
// ShellCompletionGeneration.TargetVersion and own its interpretation and validation.
func (a Application) ShellCompletionScriptForVersion(shell ShellCompletionProvider, version string) (string, error) {
	if version == "" {
		return "", errInvalidShellCompletionProvider
	}
	return a.ShellCompletionScriptWithOptions(shell, ShellCompletionOptions{TargetVersion: version})
}

// Inspect analyzes one explicit invocation request without executing application handlers.
func (a Application) Inspect(ctx context.Context, request InspectionRequest) (Inspection, error) {
	ctx = requireContext(ctx)
	inspection, err := inspectApplication(ctx, a, request)
	return inspection, preserveIndependentCallerCancellation(ctx, err)
}

// Schema returns the detached static schema of the application.
func (a Application) Schema() Schema {
	program := a.mustStaticProgram()
	schema, _ := program.schema()
	return *schema
}

// Reference returns a detached public reference projection of the application according to options.
func (a Application) Reference(options ReferenceOptions) (Reference, error) {
	model := a.mustStaticProgram()
	return model.reference(options)
}

// applicationMetadata is the canonical application-root metadata partition.
// It is application-lifetime immutable state owned by the application declarations, not
// a facade sidecar or detached artifact authority.
type applicationMetadata struct {
	name                  string
	description           Description
	examples              []Example
	release               ReleaseScheme
	localization          localizationSnapshot
	frameworkLocalization localizationSnapshot
}

// Definition describes an application before compilation. Compile snapshots its metadata and
// invokes Declare with a fresh callback-scoped CommandBuilder whose Config is the application
// configuration instance. RequireSubcommand declares whether root selection must continue to a
// child command; the zero value does not describe a valid named application.
type Definition[C any] struct {
	Name string

	Description Description
	Release     ReleaseScheme
	Examples    []Example

	Help            HelpConfig
	Version         VersionConfig
	ShellCompletion ShellCompletion

	Declare func(*CommandBuilder[C])

	Localization          Localization
	FrameworkTranslations []TranslationBundle

	Middleware        []Middleware[C]
	RequireSubcommand bool
	Run               Handler[C]
}

type applicationIdentity struct {
	_ byte
}

type operationIdentity struct {
	_ byte
}

type identityScope struct {
	application *applicationIdentity
	operation   *operationIdentity
}

func (s identityScope) valid() bool {
	return s.application != nil
}

func (s identityScope) includes(other identityScope) bool {
	if !s.valid() || !other.valid() || other.application != s.application {
		return false
	}
	if other.operation == nil {
		return true
	}
	return s.operation == other.operation
}
