package cli

import (
	"bufio"
	"context"
	"io"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// shellCompletionProvider is one snapshotted provider in the compiled catalog.
type shellCompletionProvider struct {
	name      string
	generator ShellCompletionGenerator
	family    ShellFamily
}

// shellCompletionIdentity is the accepted identity of the synthesized shell-completion declarations.
type shellCompletionIdentity struct {
	command     CommandID
	shell       ValueID
	shellTerm   ArgumentTermID
	version     ValueID
	versionFlag FlagID
}

type shellCompletionCatalog struct {
	valid     bool
	disabled  bool
	providers []shellCompletionProvider

	identity *shellCompletionIdentity
	accepted shellCompletionIdentity
}

// Valid reports whether the catalog was constructed successfully.
func (c shellCompletionCatalog) Valid() bool { return c.valid }

// Disabled reports whether the intrinsic is intentionally absent.
func (c shellCompletionCatalog) Disabled() bool { return c.valid && c.disabled }

// Provider resolves one compiled provider by its exact catalog name.
func (c shellCompletionCatalog) Provider(name string) (shellCompletionProvider, bool) {
	for _, provider := range c.providers {
		if provider.name == name {
			return provider, true
		}
	}
	return shellCompletionProvider{}, false
}

// Selected reports whether command is the synthesized shell-completion intrinsic.
func (c shellCompletionCatalog) Selected(command CommandID) bool {
	identity := c.publishedIdentity()
	return c.valid && !c.disabled && identity.command.present() && identity.command == command
}

// ShellDestination returns the synthesized shell-provider destination.
func (c shellCompletionCatalog) ShellDestination() ValueID {
	identity := c.publishedIdentity()
	return identity.shell
}

// VersionDestination returns the synthesized target-version destination.
func (c shellCompletionCatalog) VersionDestination() ValueID {
	identity := c.publishedIdentity()
	return identity.version
}

// VersionFlag returns the synthesized target-version flag.
func (c shellCompletionCatalog) VersionFlag() FlagID {
	identity := c.publishedIdentity()
	return identity.versionFlag
}

func (c shellCompletionCatalog) publishedIdentity() shellCompletionIdentity {
	if c.identity == nil {
		return shellCompletionIdentity{}
	}

	return *c.identity
}

func (c shellCompletionCatalog) publishIdentity() {
	if !c.valid {
		return
	}
	if c.disabled {
		return
	}
	if c.identity == nil {
		panic("cli: shell completion identity has no publication cell")
	}
	if c.identity.command.present() {
		panic("cli: shell completion identity already published")
	}
	if !c.accepted.command.present() {
		panic("cli: shell completion identity is incomplete")
	}
	if !c.accepted.shell.present() {
		panic("cli: shell completion identity is incomplete")
	}
	if !c.accepted.shellTerm.present() {
		panic("cli: shell completion identity is incomplete")
	}
	if !c.accepted.version.present() {
		panic("cli: shell completion identity is incomplete")
	}
	if !c.accepted.versionFlag.present() {
		panic("cli: shell completion identity is incomplete")
	}

	*c.identity = c.accepted
}

type shellCompletionDraft struct {
	catalog shellCompletionCatalog

	command     commandRef
	shell       destinationRef
	shellTerm   argumentTermDraftRef
	version     destinationRef
	versionFlag flagRef
	valid       bool
}

func stageShellCompletion(draft *declarationDraft, root commandRef, catalog shellCompletionCatalog) error {
	if draft == nil {
		return errInvalidAuthoringTransaction
	}
	if !catalog.Valid() {
		return errInvalidAuthoringTransaction
	}
	if draft.shellCompletion.valid {
		return errInvalidAuthoringTransaction
	}
	if _, ok := draft.commands.resolve(draft, root); !ok {
		return errInvalidAuthoringTransaction
	}
	staged := shellCompletionDraft{
		catalog: catalog,
		valid:   true,
	}
	if catalog.Disabled() {
		draft.shellCompletion = staged
		return nil
	}
	providers := catalog.providers
	if len(providers) == 0 {
		return errInvalidAuthoringTransaction
	}

	commandPosition := draft.nextPosition()
	command := commandDraft{
		position: commandPosition,
		parent: commandParent{
			staged: root,
		},
		name: "completion",
		description: Description{
			Short: "Generate shell completion source",
		},
		intrinsic: true,
	}
	commandRef := draft.commands.append(draft, command)

	position := draft.nextPosition()
	dialect := dialectDirectiveDraft{
		position:  position,
		command:   commandRef,
		kind:      dialectDirectiveFlagOrder,
		flagOrder: FlagOrderInterspersed,
		valid:     true,
	}
	draft.dialectDirectives.append(draft, dialect)

	assignment := Value.Assign[string]()
	domain := Value.Domain(assignment, func(builder *ValueDomainBuilder[string]) {
		for _, provider := range providers {
			builder.Value(provider.name, provider.name)
		}
	})
	shellNormalized, err := normalizeValueLanguage[string](domain)
	if err != nil {
		return errInvalidAuthoringTransaction
	}
	shellDefinition, shellDefinitionComplete, shellUses := shellNormalized.scalarDefinition()
	if !shellDefinitionComplete || !shellDefinition.Valid() {
		return errInvalidAuthoringTransaction
	}
	shellPosition := draft.nextPosition()
	shellDestination := destinationDraft{
		position:           shellPosition,
		command:            commandRef,
		kind:               destinationDeclarationValue,
		domainUses:         shellUses,
		definition:         shellDefinition,
		definitionComplete: true,
		intrinsic:          true,
		valid:              true,
	}
	shellRef := draft.destinations.append(draft, shellDestination)

	formPosition := draft.nextPosition()
	formDraft := argumentFormDraft{
		position: formPosition,
		command:  commandRef,
		valid:    true,
	}
	formRef := draft.argumentForms.append(draft, formDraft)
	termPosition := draft.nextPosition()
	count := Count.Exactly(1)
	shellTerm := argumentTermDraft{
		position:       termPosition,
		command:        commandRef,
		form:           formRef,
		destination:    shellRef,
		kind:           argumentTermValue,
		name:           "shell",
		count:          count,
		description:    "Shell completion provider",
		descriptionSet: true,
		valid:          true,
	}
	termRef := draft.argumentTerms.append(draft, shellTerm)

	versionText := Value.String()
	versionNormalized, err := normalizeValueLanguage[string](versionText)
	if err != nil {
		return errInvalidAuthoringTransaction
	}
	versionDefinition, versionDefinitionComplete, versionUses := versionNormalized.scalarDefinition()
	if !versionDefinitionComplete {
		return errInvalidAuthoringTransaction
	}
	if !versionDefinition.Valid() {
		return errInvalidAuthoringTransaction
	}
	if len(versionUses) != 0 {
		return errInvalidAuthoringTransaction
	}
	versionPosition := draft.nextPosition()
	versionDestination := destinationDraft{
		position:           versionPosition,
		command:            commandRef,
		kind:               destinationDeclarationValue,
		definition:         versionDefinition,
		definitionComplete: true,
		intrinsic:          true,
		valid:              true,
	}
	versionRef := draft.destinations.append(draft, versionDestination)

	flagPosition := draft.nextPosition()
	occurrences := Count.Optional()
	versionFlag := flagDraft{
		position:       flagPosition,
		command:        commandRef,
		destination:    versionRef,
		producer:       flagProducerScalar,
		occurrences:    occurrences,
		occurrencesSet: true,
		placement:      FlagPlacementCommand,
		placementSet:   true,
		valueName:      "VERSION",
		valueNameSet:   true,
		description:    "Target shell syntax version",
		descriptionSet: true,
		valid:          true,
	}
	flagRef := draft.flags.append(draft, versionFlag)
	spellingPosition := draft.nextPosition()
	versionSpelling := flagSpellingDraft{
		position: spellingPosition,
		flag:     flagRef,
		kind:     flagSpellingLong,
		text:     "--shell-version",
		valid:    true,
	}
	draft.flagSpellings.append(draft, versionSpelling)

	staged.command = commandRef
	staged.shell = shellRef
	staged.shellTerm = termRef
	staged.version = versionRef
	staged.versionFlag = flagRef
	draft.shellCompletion = staged
	return nil
}

func (s *staticAcceptance) shellCompletion() (shellCompletionCatalog, bool) {
	if s == nil {
		return shellCompletionCatalog{}, false
	}
	if s.plan.draft == nil {
		return shellCompletionCatalog{}, false
	}
	if !s.plan.draft.shellCompletion.valid {
		return shellCompletionCatalog{}, false
	}
	if !s.plan.draft.shellCompletion.catalog.Valid() {
		return shellCompletionCatalog{}, false
	}
	staged := s.plan.draft.shellCompletion
	catalog := staged.catalog
	if catalog.Disabled() {
		return catalog, true
	}
	commandIndex, commandOK := s.plan.indexes.commands[staged.command]
	shellIndex, shellOK := s.plan.indexes.destinations[staged.shell]
	termIndex, termOK := s.plan.indexes.argumentTerms[staged.shellTerm]
	versionIndex, versionOK := s.plan.indexes.destinations[staged.version]
	flagIndex, flagOK := s.plan.indexes.flags[staged.versionFlag]
	if !commandOK {
		return shellCompletionCatalog{}, false
	}
	if !shellOK {
		return shellCompletionCatalog{}, false
	}
	if !termOK {
		return shellCompletionCatalog{}, false
	}
	if !versionOK {
		return shellCompletionCatalog{}, false
	}
	if !flagOK {
		return shellCompletionCatalog{}, false
	}
	command, commandOK := s.command(commandIndex)
	shell, shellOK := s.destination(shellIndex)
	termSlot, termOK := s.slot(termIndex)
	version, versionOK := s.destination(versionIndex)
	flagSlot, flagOK := s.slot(flagIndex)
	if !commandOK {
		return shellCompletionCatalog{}, false
	}
	if !shellOK {
		return shellCompletionCatalog{}, false
	}
	if !termOK {
		return shellCompletionCatalog{}, false
	}
	if !versionOK {
		return shellCompletionCatalog{}, false
	}
	if !flagOK {
		return shellCompletionCatalog{}, false
	}
	shellTermID := termSlot.argumentTerm.id
	if !shellTermID.present() {
		return shellCompletionCatalog{}, false
	}
	versionFlagID := flagSlot.flag.id
	if !versionFlagID.present() {
		return shellCompletionCatalog{}, false
	}
	catalog.accepted = shellCompletionIdentity{
		command:     command.id,
		shell:       shell.id,
		shellTerm:   shellTermID,
		version:     version.id,
		versionFlag: versionFlagID,
	}
	return catalog, true
}

// ShellFamily identifies the runtime shell family participating in Completion. Built-in
// integrations use the six well-known constants below; custom semantic clients may use another
// nonempty family name without creating a second completion protocol.
type ShellFamily string

const (
	ShellFamilyBash       ShellFamily = "bash"
	ShellFamilyZsh        ShellFamily = "zsh"
	ShellFamilyFish       ShellFamily = "fish"
	ShellFamilyPowerShell ShellFamily = "powershell"
	ShellFamilyElvish     ShellFamily = "elvish"
	ShellFamilyNushell    ShellFamily = "nushell"
)

// ShellCompletion configures the Definition-owned public shell-completion exporter.
// The zero value enables Bash, Zsh, Fish, PowerShell, Elvish, and Nushell in that
// canonical order. When Shells is nonnil, it is the complete authoritative catalog,
// must be nonempty, and defaults are not appended. Entries must be nonnil valid
// providers with unique exact names. Custom names are opaque and must be nonempty valid
// UTF-8, must not begin with "-", and must not contain NUL, CR, LF, Unicode whitespace,
// or Unicode control characters; names are neither case-folded nor Unicode-normalized.
// To replace a built-in, omit that built-in and provide a custom provider with the same
// exact name; duplicate names are invalid. Disabled is the sole disabled representation,
// removes the intrinsic completion command, and requires Shells to be nil. Direct
// generation through Application remains available independently of this catalog.
type ShellCompletion struct {
	Disabled bool
	Shells   []ShellCompletionProvider
}

// ShellCompletionProvider is one immutable shell artifact provider declaration.
// Built-ins are used as method values such as cli.Shell.Bash; custom providers are
// created with cli.Shell.Custom.
type ShellCompletionProvider func() shellCompletionDescriptor

// ShellCompletionGenerator generates one shell completion integration source artifact.
// A generator retained by a compiled descriptor must be deterministic for the same
// generation value and safe for concurrent calls.
type ShellCompletionGenerator func(ShellCompletionGeneration) (string, error)

// ShellCompletionOptions configures artifact syntax and description requests.
// Its zero value selects the canonical artifact with descriptions enabled.
type ShellCompletionOptions struct {
	TargetVersion    string
	OmitDescriptions bool
}

// ShellCompletionGeneration is the complete public generation context available
// to built-in and custom shell providers. TargetVersion selects artifact syntax
// only and is never the discovered runtime shell version. ActivationEnvironment
// and ActivationValue are opaque process-adapter activation values that generated
// source must embed verbatim.
type ShellCompletionGeneration struct {
	ApplicationName       string
	TargetVersion         string
	ActivationEnvironment string
	ActivationValue       string
	OmitDescriptions      bool
}

type shellCompletionDescriptor struct {
	name             string
	generator        ShellCompletionGenerator
	family           ShellFamily
	versionSensitive bool
}

func (d shellCompletionDescriptor) valid() bool {
	return validShellCompletionProviderName(d.name) && d.generator != nil
}

type shellNamespace struct {
	_ [0]func()
}

// Shell is the sealed namespace of built-in shell-completion providers.
var Shell shellNamespace

func (shellNamespace) Bash() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyBash, false)
}

func (shellNamespace) Zsh() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyZsh, false)
}

func (shellNamespace) Fish() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyFish, false)
}

func (shellNamespace) PowerShell() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyPowerShell, false)
}

func (shellNamespace) Elvish() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyElvish, true)
}

func (shellNamespace) Nushell() shellCompletionDescriptor {
	return builtInShellCompletionDescriptor(ShellFamilyNushell, true)
}

// Custom returns a provider for the exact opaque catalog name backed by generator.
// The name must be nonempty valid UTF-8, must not begin with "-", and must not contain
// NUL, CR, LF, Unicode whitespace, or Unicode control characters. Names are neither
// case-folded nor Unicode-normalized. An invalid name or nil generator produces an
// invalid provider that Compile and direct generation reject.
func (shellNamespace) Custom(name string, generator ShellCompletionGenerator) ShellCompletionProvider {
	if !validShellCompletionProviderName(name) {
		return func() shellCompletionDescriptor { return shellCompletionDescriptor{} }
	}
	if generator == nil {
		return func() shellCompletionDescriptor { return shellCompletionDescriptor{} }
	}
	return func() shellCompletionDescriptor {
		descriptor := shellCompletionDescriptor{
			name:      name,
			generator: generator,
		}
		return descriptor
	}
}

func builtInShellCompletionDescriptor(family ShellFamily, versionSensitive bool) shellCompletionDescriptor {
	descriptor := shellCompletionDescriptor{
		name:             string(family),
		family:           family,
		versionSensitive: versionSensitive,
	}
	descriptor.generator = func(generation ShellCompletionGeneration) (string, error) {
		return generateBuiltInShellCompletionScript(family, generation)
	}
	return descriptor
}

func validShellCompletionProviderName(name string) bool {
	if name == "" {
		return false
	}
	if !utf8.ValidString(name) {
		return false
	}
	if name[0] == '-' {
		return false
	}
	for _, r := range name {
		if r == 0 || r == '\r' || r == '\n' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func snapshotShellCompletion(config ShellCompletion) (shellCompletionCatalog, error) {
	if config.Disabled {
		if config.Shells != nil {
			return shellCompletionCatalog{}, errInvalidShellCompletionProvider
		}
		disabledCatalog := shellCompletionCatalog{
			valid:    true,
			disabled: true,
		}
		return disabledCatalog, nil
	}
	providers := config.Shells
	if providers == nil {
		// Each catalog owns a fresh provider collection, not a shared mutable slice.
		providers = []ShellCompletionProvider{
			Shell.Bash,
			Shell.Zsh,
			Shell.Fish,
			Shell.PowerShell,
			Shell.Elvish,
			Shell.Nushell,
		}
	} else if len(providers) == 0 {
		return shellCompletionCatalog{}, errInvalidShellCompletionProvider
	}
	compiled := make([]shellCompletionProvider, len(providers))
	seen := make(map[string]struct{}, len(providers))
	for i, provider := range providers {
		if provider == nil {
			return shellCompletionCatalog{}, errInvalidShellCompletionProvider
		}
		descriptor := provider()
		if !descriptor.valid() {
			return shellCompletionCatalog{}, errInvalidShellCompletionProvider
		}
		if _, exists := seen[descriptor.name]; exists {
			return shellCompletionCatalog{}, errInvalidShellCompletionProvider
		}
		seen[descriptor.name] = struct{}{}
		compiled[i] = shellCompletionProvider{
			name:      descriptor.name,
			generator: descriptor.generator,
			family:    descriptor.family,
		}
	}
	catalog := shellCompletionCatalog{
		valid:     true,
		providers: compiled,
		identity:  &shellCompletionIdentity{},
	}
	return catalog, nil
}

func stripCompletionActivation(environment Env, name string) Env {
	result := make(Env, 0, len(environment))
	for _, entry := range environment {
		matches := entry.Name == name
		if !matches && runtime.GOOS == "windows" {
			matches = strings.EqualFold(entry.Name, name)
		}
		if matches {
			continue
		}
		result = append(result, entry)
	}
	return result
}

// The process adapter supplies the bounded native acquisition capability
// directly. The public response-file host contract remains unchanged.
func serveCompletion(ctx context.Context, app Application, activationName, activationValue string, args []string, stdin io.Reader, stdout io.Writer, options ProcessRequest) error {
	if activationValue != shellCompletionActivationValue {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid completion process activation",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, errInvalidShellCompletionAdapter)
	}
	if len(args) != 0 {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "completion process arguments are not permitted",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, errInvalidShellCompletionAdapter)
	}

	reader := bufio.NewReader(stdin)
	codec, err := readCodecPrelude(reader)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid completion request codec prelude",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}

	request, err := codec.decode(reader)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid shell completion adapter request",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}

	environment, workingDirectory, responseFiles, err := captureProcessHost()
	if err != nil {
		return err
	}
	semanticRequest := request.completionRequest()
	semanticRequest.Env = stripCompletionActivation(environment, activationName)
	semanticRequest.WorkingDirectory = workingDirectory
	semanticRequest.ResponseFiles = responseFiles
	semanticRequest.Defaults = slices.Clone(options.Defaults)
	limit := responseFileAcquisitionLimit(semanticRequest.Limits.ResponseFiles)
	load := func(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
		return processResponseFileLoadBounded(ctx, request, limit)
	}
	semanticRequest.ResponseFiles.Load = load

	result, completionErr := app.Complete(ctx, semanticRequest)
	response := projectShellResponse(result, completionErr != nil, request.capabilities)
	encodeErr := request.responseCodec.encode(stdout, response)
	if encodeErr != nil {
		failure := &shellProtocolError{
			operation: shellEncodeResponse,
			cause:     encodeErr,
		}
		return failure
	}
	return nil
}

func readCodecPrelude(reader *bufio.Reader) (shellCodec, error) {
	const maxPreludeBytes = len("records\n")

	line := make([]byte, 0, maxPreludeBytes)
	for len(line) < maxPreludeBytes {
		value, err := reader.ReadByte()
		if err != nil {
			return "", errInvalidShellCompletionAdapter
		}
		line = append(line, value)
		if value != '\n' {
			continue
		}

		switch string(line) {
		case "records\n":
			return shellCodecRecords, nil
		case "json\n":
			return shellCodecJSON, nil
		default:
			return "", errInvalidShellCompletionAdapter
		}
	}
	return "", errInvalidShellCompletionAdapter
}
