package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestTypedKeyAdmissionRespectsWholeReplacement(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	calls := 0
	testDefinition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(child *cli.CommandBuilder[config]) {
			domain := child.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
				b.Value("one", "1")
				return nil
			})
			labels := child.Values.Keyed(&child.Config.Labels, cli.Value.Keyed(domain, cli.Value.String()))
			child.Shortcut(cli.CommandShortcut{Name: "quick"}).Default(labels, map[string]string{"2": "bad"})
			child.Flags.Tokens(labels, cli.TokenLanguage[map[string]string]{Name: "whole", Count: cli.Count.Exactly(1), Parse: func(_ context.Context, _ []string) (map[string]string, error) {
				return map[string]string{"1": "ok"}, nil
			}, Format: func(map[string]string) []string { return []string{"one"} }}).Long("whole")
		}, Run: func(_ context.Context, c *config) error {
			calls++
			if c.Labels["1"] != "ok" || len(c.Labels) != 1 {
				t.Errorf("labels=%v", c.Labels)
			}
			return nil
		}})
	}}
	app := clitest.Compile(t, testDefinition)
	args := []string{"quick", "--whole", "one"}
	in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
	if err != nil {
		t.Fatal(err)
	}
	var suppressed bool
	for _, candidate := range in.ValueCandidates {
		if candidate.Disposition == cli.ValueCandidateDispositionSuppressed {
			suppressed = true
		}
	}
	if !suppressed {
		t.Fatal("lower typed entry must be suppressed")
	}
	if err = app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil || calls != 1 {
		t.Fatalf("replacement: calls=%d err=%v", calls, err)
	}
	err = app.Run(t.Context(), cli.RunRequest{Args: []string{"quick"}})
	if err == nil || calls != 1 {
		t.Fatalf("unsuppressed invalid key: calls=%d err=%v", calls, err)
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticInvalidValue {
		t.Fatalf("diagnostics=%+v", report)
	}
}
