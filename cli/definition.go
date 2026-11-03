package cli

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
