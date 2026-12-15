package completion

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

// The application owns the replacement range. The actual Readline buffer,
// not the returned semantic candidate or a screen substring, is the oracle.
func testBashEditorEffects(t *testing.T, executable, version string) {
	t.Helper()
	observer := buildReadlineObserver(t)
	type config struct {
		Value string
		Tail  []string
	}
	for _, test := range []struct {
		name       string
		before     string
		after      string
		spacing    cli.CompletionSpacing
		wantBefore string
		wantAfter  string
		native     bool
		keep       string
	}{
		{
			name:       "midword-default",
			before:     "alienctl a",
			after:      "ZZ",
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
		},
		{
			name:       "midword-no-space",
			before:     "alienctl a",
			after:      "ZZ",
			spacing:    cli.CompletionSpacingNoSpace,
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
		},
		{
			name:       "end-default",
			before:     "alienctl a",
			wantBefore: "alienctl alpha ",
		},
		{
			name:       "end-append",
			before:     "alienctl a",
			spacing:    cli.CompletionSpacingAppendSpace,
			wantBefore: "alienctl alpha ",
		},
		{
			name:       "end-no-space",
			before:     "alienctl a",
			spacing:    cli.CompletionSpacingNoSpace,
			wantBefore: "alienctl alpha",
		},
		{
			name:       "midword-file",
			before:     "alienctl a",
			after:      "ZZ",
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
			native:     true,
		},
		{
			name:       "range-before-point",
			before:     "alienctl aKEEP",
			after:      "TAIL",
			wantBefore: "alienctl alphaKEEP",
			wantAfter:  "TAIL",
			keep:       "KEEP",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			complete := func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				start := 0
				if strings.HasPrefix(request.Text, "'") {
					start = 1
				}
				end := request.Cursor
				end -= len(test.keep)
				if end < start || end > len(request.Text) {
					t.Errorf("invalid observed word or cursor: %q at %d", request.Text, request.Cursor)
					return cli.CompletionContribution{}, nil
				}
				contribution := cli.CompletionContribution{
					Replace: &cli.CompletionRange{
						Start: start,
						End:   end,
					},
					Spacing: test.spacing,
				}
				if test.native {
					contribution.Native = &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					}
				} else {
					candidate := cli.CompletionCandidate{
						Value:       "alpha",
						SearchTerms: []string{request.Text[:request.Cursor]},
					}
					contribution.Candidates = []cli.CompletionCandidate{candidate}
				}
				return contribution, nil
			}
			definition := cli.Definition[config]{
				Name: "alienctl",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(&form.Config.Value, "value").CompleteBy(complete)
						form.Strings(&form.Config.Tail, "tail", cli.Count.ZeroOrMore())
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			record := filepath.Join(t.TempDir(), "editor")
			target := bashTarget(t, executable)
			target.Prepare = func(setup shelltest.Setup) error {
				integration := setup.IntegrationFile("completion.bash")
				var rc strings.Builder
				rc.WriteString("source " + bashQuote(integration) + "\n")
				if test.native {
					rc.WriteString(": > alpha\n")
				}
				rc.WriteString("bind -l >/dev/null\nenable -f " + bashQuote(observer) + " cli_editor_observation || exit 95\ncli_editor_observation || exit 96\n")
				startup := setup.File("bashrc", rc.String())
				boundary := setup.CompletionBoundary("\x1d")
				setup.Env("CLI_EDITOR_RECORD", record)
				setup.Env("SHELLTEST_BOUNDARY_HELPER", boundary)
				setup.Env("SHELL", "/bin/sh")
				setup.Env("LC_ALL", "C.UTF-8")
				setup.Args("--noprofile", "--rcfile", startup, "-i")
				return nil
			}
			input := shelltest.Input{
				BeforeCursor: test.before,
				AfterCursor:  test.after,
			}
			result := shelltest.Complete(t, app, target, input)
			requireRuntimeVersion(t, result, version)
			before := test.wantBefore
			if version == "3.2.57" && test.name == "end-no-space" {
				// This host cannot suppress its natural end-of-word separator.
				// The unrepresentable explicit effect must not be substituted.
				before = test.before
			}
			want := fmt.Sprintf("%d\n%s%s", len(before), before, test.wantAfter)
			actual, err := os.ReadFile(record) //nolint:gosec // Test-owned native record.
			if err != nil || string(actual) != want {
				t.Fatalf("actual Readline buffer and point = %q, %v; want %q", actual, err, want)
			}
		})
	}
}

func buildReadlineObserver(t *testing.T) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("native Readline observation requires a C compiler: ", err)
	}
	module := filepath.Join(t.TempDir(), "observation.so")
	args := []string{"-shared", "-fPIC", "-o", module, "testdata/readline_observation.c"}
	output, err := exec.CommandContext(t.Context(), compiler, args...).CombinedOutput() //nolint:gosec // Test-owned compiler and source.
	if err != nil {
		t.Fatalf("compile native Readline observer: %v\n%s", err, output)
	}
	return module
}
