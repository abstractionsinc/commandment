package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func shortcutHelpFlagSpellings(page cli.HelpPage) []string {
	spellings := make([]string, 0)
	for _, group := range page.FlagGroups {
		for _, flag := range group.Flags {
			for _, spelling := range flag.FlagSpellings {
				if value, ok := page.FlagSpellings[spelling]; ok {
					spellings = append(spellings, value.Spelling.Text)
				}
			}
		}
	}
	return spellings
}

// Help lookup through a generated shortcut resolves the canonical target and
// does not apply the shortcut's fixed input. Profile selection from explicit
// input remains effective, exact response admission admits Help, and a budget
// beyond the route stops preview without a Help frame.
func TestHelpShortcutProfileGeneratedAndAcquiredPreview(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type rootConfig struct{ Tier string }
	type childConfig struct{ Local, Residual string }

	var page cli.HelpPage
	helpCalls, providerCalls := 0, 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				helpCalls++
				page = observed
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Dialect.ResponseFiles(true)
			language := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("prod", "prod")
				domain.Value("dev", "dev")
			})
			tier := root.Values.Value(&root.Config.Tier, language)
			root.Values.Default(tier, "dev")
			root.Flags.ValueFor(tier).Occurrences(cli.Count.Optional()).Long("tier")
			declare := func(flagName string) func(*cli.CommandBuilder[rootConfig]) {
				return func(profile *cli.CommandBuilder[rootConfig]) {
					profile.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
						providerCalls++
						batch.Command(cli.Command[childConfig]{
							Name: "remote",
							Declare: func(child *cli.CommandBuilder[childConfig]) {
								child.Flags.String(&child.Config.Local).Long(flagName)
								child.Arguments.String(&child.Config.Residual, "residual").Optional()
								child.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"fixed"}})
							},
						})
						return nil
					})
				}
			}
			root.Profiles.Switch(tier, func(cases *cli.GrammarProfileCases[rootConfig, string]) {
				cases.Case("prod", declare("prod-only"))
				cases.Case("dev", declare("dev-only"))
			})
		},
	}
	app := clitest.Compile(t, definition)

	run := func(args []string, content string, limits cli.ResponseFileLimits, response bool) ([]string, []string, error) {
		t.Helper()
		page = cli.HelpPage{}
		helpCalls, providerCalls = 0, 0
		var loads []string
		request := cli.RunRequest{
			Args:   args,
			Stdout: io.Discard,
			Limits: cli.AnalysisLimits{ResponseFiles: limits},
		}
		if response {
			request.ResponseFiles = cli.ResponseFileAccess{Load: func(_ context.Context, file cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, file.Path)
				return cli.ResponseFile{Key: file.Path, Content: []byte(content)}, nil
			}}
		}
		err := app.Run(t.Context(), request)
		return shortcutHelpFlagSpellings(page), loads, err
	}

	assertNoShortcutInput := func(t *testing.T, args []string, access cli.ResponseFileAccess, limits cli.ResponseFileLimits) {
		t.Helper()
		request := cli.InspectionRequest{
			Args:          args,
			ResponseFiles: access,
			Limits:        cli.AnalysisLimits{ResponseFiles: limits},
		}
		inspection, err := app.Inspect(t.Context(), request)
		if err != nil {
			t.Fatalf("Inspect(%v): %v", args, err)
		}
		for _, source := range inspection.Sources {
			if source.Kind == cli.InputKindShortcut {
				t.Fatalf("Inspect(%v) applied shortcut input: %+v", args, source)
			}
		}
	}

	t.Run("canonical lookup", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"help", "quick"}, "", cli.ResponseFileLimits{}, false)
		if err != nil || helpCalls != 1 || providerCalls == 0 || !slices.Equal(page.SelectedPath, []string{"remote"}) ||
			!slices.Equal(page.RequestedPath, []string{"quick"}) ||
			!slices.Equal(flags, []string{"--dev-only"}) || len(loads) != 0 {
			t.Fatalf("help quick: err=%v help=%d provider=%d path=%v requested=%v flags=%v loads=%v", err, helpCalls, providerCalls, page.SelectedPath, page.RequestedPath, flags, loads)
		}
		assertNoShortcutInput(t, []string{"help", "quick"}, cli.ResponseFileAccess{}, cli.ResponseFileLimits{})
	})

	t.Run("direct preview suppresses fixed input", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--help"}, "", cli.ResponseFileLimits{}, false)
		if err != nil || helpCalls != 1 || providerCalls == 0 || !slices.Equal(page.SelectedPath, []string{"remote"}) ||
			!slices.Equal(page.RequestedPath, []string{"quick"}) ||
			!slices.Equal(flags, []string{"--dev-only"}) || len(loads) != 0 {
			t.Fatalf("quick --help: err=%v help=%d provider=%d path=%v requested=%v flags=%v loads=%v", err, helpCalls, providerCalls, page.SelectedPath, page.RequestedPath, flags, loads)
		}
		assertNoShortcutInput(t, []string{"quick", "--help"}, cli.ResponseFileAccess{}, cli.ResponseFileLimits{})
	})

	t.Run("explicit profile remains effective", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"--tier", "prod", "quick", "--help"}, "", cli.ResponseFileLimits{}, false)
		if err != nil || helpCalls != 1 || providerCalls == 0 ||
			!slices.Equal(flags, []string{"--prod-only"}) || len(loads) != 0 {
			t.Fatalf("--tier prod quick --help: err=%v help=%d provider=%d flags=%v loads=%v", err, helpCalls, providerCalls, flags, loads)
		}
		assertNoShortcutInput(t, []string{"--tier", "prod", "quick", "--help"}, cli.ResponseFileAccess{}, cli.ResponseFileLimits{})
	})

	content := "--tier prod quick --help"
	exact := cli.ResponseFileLimits{TotalTokens: 4, TokenBytes: 6}
	t.Run("acquired exact admission suppresses fixed input", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"@route"}, content, exact, true)
		if err != nil || helpCalls != 1 || providerCalls == 0 ||
			!slices.Equal(page.SelectedPath, []string{"remote"}) || !slices.Equal(page.RequestedPath, []string{"quick"}) ||
			!slices.Equal(flags, []string{"--prod-only"}) || !slices.Equal(loads, []string{"route"}) {
			t.Fatalf("acquired exact: err=%v help=%d provider=%d path=%v flags=%v loads=%v", err, helpCalls, providerCalls, page.SelectedPath, flags, loads)
		}
		assertNoShortcutInput(t, []string{"@route"}, cli.ResponseFileAccess{Load: func(_ context.Context, file cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{Key: file.Path, Content: []byte(content)}, nil
		}}, exact)
	})

	t.Run("acquired beyond route budget stops preview", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		limits := cli.ResponseFileLimits{TotalTokens: 3, TokenBytes: 6}
		flags, loads, err := run([]string{"@route"}, content, limits, true)
		diagnostics := cli.Diagnostics(err).Diagnostics
		if err == nil || helpCalls != 0 || len(page.SelectedPath) != 0 || len(flags) != 0 ||
			!slices.Equal(loads, []string{"route"}) || len(diagnostics) != 1 ||
			diagnostics[0].Code != cli.DiagnosticResponseFileLimitExceeded {
			t.Fatalf("acquired beyond: err=%v help=%d flags=%v loads=%v diagnostics=%v", err, helpCalls, flags, loads, diagnostics)
		}
	})

	t.Run("action conflict retains ordinary outcome", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"--tier", "prod", "quick", "--help", "--help"}, "", cli.ResponseFileLimits{}, false)
		diagnostics := cli.Diagnostics(err).Diagnostics
		if err == nil || helpCalls != 0 || len(flags) != 0 || len(loads) != 0 || len(diagnostics) == 0 {
			t.Fatalf("action conflict: err=%v help=%d flags=%v loads=%v diagnostics=%v", err, helpCalls, flags, loads, diagnostics)
		}
		for _, diagnostic := range diagnostics {
			if diagnostic.Code != cli.DiagnosticActionConflict {
				t.Fatalf("action conflict diagnostic = %v, want %v", diagnostic.Code, cli.DiagnosticActionConflict)
			}
		}
	})
}

// Help lookup through a shortcut resolves conditions and externally supplied
// values without applying the shortcut's fallback default. A failed supply is
// an ordinary Help failure, and a later repeated Help remains an action
// conflict rather than a shortcut effect.
func TestHelpShortcutConditionAndSuppliedValuePreview(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct {
		Tier, Gate, Local, Extra string
	}

	var page cli.HelpPage
	var gate cli.Destination[childConfig, string]
	supplyCalls := 0
	supplyCause := errors.New("supply failed")
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						language := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
							domain.Value("prod", "prod")
							domain.Value("dev", "dev")
						})
						tier := child.Values.Value(&child.Config.Tier, language)
						child.Values.Default(tier, "dev")
						child.Flags.ValueFor(tier).Occurrences(cli.Count.Optional()).Long("tier")
						gate = child.Values.String(&child.Config.Gate)
						prodOnly := child.Flags.String(&child.Config.Local)
						prodOnly.Long("prod-only")
						prodOnly.VisibleWhen(child.When.Equal(tier, "prod"))
						extra := child.Flags.String(&child.Config.Extra)
						extra.Long("extra")
						extra.VisibleWhen(child.When.Equal(gate, "on"))
						shortcut := child.Shortcut(cli.CommandShortcut{Name: "quick"})
						shortcut.Default(tier, "prod")
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	run := func(args []string, gateValue string, fail, response bool) ([]string, []string, error) {
		t.Helper()
		page = cli.HelpPage{}
		supplyCalls = 0
		loads := make([]string, 0)
		supply := cli.DefaultsFor[childConfig](func(_ context.Context, supplied *cli.DefaultSupply[childConfig]) error {
			supplyCalls++
			if fail {
				return supplyCause
			}
			supplied.Set(gate, gateValue)
			return nil
		})
		request := cli.RunRequest{
			Args:     args,
			Stdout:   io.Discard,
			Defaults: []cli.DefaultProvider{supply},
		}
		if response {
			request.ResponseFiles = cli.ResponseFileAccess{Load: func(_ context.Context, file cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, file.Path)
				return cli.ResponseFile{Key: file.Path, Content: []byte("quick --help")}, nil
			}}
		}
		err := app.Run(t.Context(), request)
		return shortcutHelpFlagSpellings(page), loads, err
	}

	t.Run("shortcut default stays suppressed", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--help"}, "on", false, false)
		if err != nil || supplyCalls == 0 || !slices.Equal(flags, []string{"--tier", "--extra"}) || len(loads) != 0 {
			t.Fatalf("quick --help: err=%v supply=%d flags=%v loads=%v", err, supplyCalls, flags, loads)
		}
	})

	t.Run("canonical lookup matches supplied condition", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"help", "quick"}, "on", false, false)
		if err != nil || supplyCalls == 0 || !slices.Equal(page.SelectedPath, []string{"remote"}) ||
			!slices.Equal(page.RequestedPath, []string{"quick"}) ||
			!slices.Equal(flags, []string{"--tier", "--extra"}) || len(loads) != 0 {
			t.Fatalf("help quick: err=%v supply=%d path=%v requested=%v flags=%v loads=%v", err, supplyCalls, page.SelectedPath, page.RequestedPath, flags, loads)
		}
	})

	t.Run("explicit profile adds profile output", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--tier", "prod", "--help"}, "on", false, false)
		if err != nil || supplyCalls == 0 || !slices.Equal(flags, []string{"--tier", "--prod-only", "--extra"}) || len(loads) != 0 {
			t.Fatalf("quick --tier prod --help: err=%v supply=%d flags=%v loads=%v", err, supplyCalls, flags, loads)
		}
	})

	t.Run("unsatisfied supplied condition hides output", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--help"}, "off", false, false)
		if err != nil || supplyCalls == 0 || !slices.Equal(flags, []string{"--tier"}) || len(loads) != 0 {
			t.Fatalf("gate off: err=%v supply=%d flags=%v loads=%v", err, supplyCalls, flags, loads)
		}
	})

	t.Run("supply failure prevents rendering", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--help"}, "on", true, false)
		diagnostics := cli.Diagnostics(err).Diagnostics
		if err == nil || !errors.Is(err, supplyCause) || supplyCalls == 0 || len(page.SelectedPath) != 0 ||
			len(flags) != 0 || len(loads) != 0 || len(diagnostics) != 1 ||
			diagnostics[0].Code != cli.DiagnosticDefaultSupplyFailure {
			t.Fatalf("supply failure: err=%v supply=%d flags=%v loads=%v diagnostics=%v", err, supplyCalls, flags, loads, diagnostics)
		}
	})

	t.Run("acquired preview shares supplied condition", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"@route"}, "on", false, true)
		if err != nil || supplyCalls == 0 || !slices.Equal(flags, []string{"--tier", "--extra"}) || !slices.Equal(loads, []string{"route"}) {
			t.Fatalf("acquired: err=%v supply=%d flags=%v loads=%v", err, supplyCalls, flags, loads)
		}
	})

	t.Run("action conflict before supplied rendering", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		flags, loads, err := run([]string{"quick", "--help", "--help"}, "on", false, false)
		diagnostics := cli.Diagnostics(err).Diagnostics
		if err == nil || supplyCalls != 0 || len(flags) != 0 || len(loads) != 0 || len(diagnostics) == 0 {
			t.Fatalf("action conflict: err=%v supply=%d flags=%v loads=%v diagnostics=%v", err, supplyCalls, flags, loads, diagnostics)
		}
		for _, diagnostic := range diagnostics {
			if diagnostic.Code != cli.DiagnosticActionConflict {
				t.Fatalf("action conflict diagnostic = %v, want %v", diagnostic.Code, cli.DiagnosticActionConflict)
			}
		}
	})
}
