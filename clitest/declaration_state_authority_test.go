package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationEffectiveStateAcrossArtifacts(t *testing.T) {
	t.Parallel()
	type config struct{ Flag, Term, Env string }
	declare := func(root *cli.CommandBuilder[config]) {
		v := root.Values.String(&root.Config.Flag).Sensitive()
		root.Flags.ValueFor(v).Long("flag")
		root.Values.Environment(root.Values.String(&root.Config.Env), "TOOL_ENV").Sensitive()
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.Literal("use")
			form.String(&form.Config.Term, "term").Hidden()
		})
		root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Ignore())
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			declare(root)
			open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{
					Signal:   "interrupt",
					Classes:  cli.SignalClassInterrupt,
					Fidelity: cli.SignalSourceDeliveryFidelityExact,
				}},
				Open: open,
			}
			root.Signals.Source(source)
			command := cli.Command[config]{
				Name: "retired",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "1.0.0",
				},
				Declare: declare,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	s := schema.Schema()
	active := s.Commands[s.Root]
	if len(active.Children) != 1 {
		t.Fatalf("invalid active declaration inventory (check 1): len(active.Children) = %d, want %d", len(active.Children), 1)
	}
	if len(active.Flags) != 1 {
		t.Fatalf("invalid active declaration inventory (check 2): len(active.Flags) = %d, want %d", len(active.Flags), 1)
	}
	if len(active.ArgumentForms) != 1 {
		t.Fatalf("invalid active declaration inventory (check 3): len(active.ArgumentForms) = %d, want %d", len(active.ArgumentForms), 1)
	}
	if len(active.SignalPolicies) != 1 {
		t.Fatalf("invalid active declaration inventory (check 4): len(active.SignalPolicies) = %d, want %d", len(active.SignalPolicies), 1)
	}

	retired := s.Commands[active.Children[0]]
	if len(retired.Flags) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 1): len(retired.Flags) = %d, want %d", len(retired.Flags), 1)
	}
	if len(retired.ArgumentForms) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 2): len(retired.ArgumentForms) = %d, want %d", len(retired.ArgumentForms), 1)
	}
	if len(retired.SignalPolicies) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 3): len(retired.SignalPolicies) = %d, want %d", len(retired.SignalPolicies), 1)
	}
	if len(retired.CommandEntries) != 0 {
		t.Fatalf("invalid retired declaration inventory (check 4): len(retired.CommandEntries) = %d, want %d", len(retired.CommandEntries), 0)
	}

	flag, oldFlag := clitest.FlagByID(active.Flags[0]), clitest.FlagByID(retired.Flags[0])
	spelling, oldSpelling := clitest.FlagSpellingByID(s.Flags[active.Flags[0]].Spellings[0]), clitest.FlagSpellingByID(s.Flags[retired.Flags[0]].Spellings[0])
	form, oldForm := clitest.ArgumentFormByID(active.ArgumentForms[0]), clitest.ArgumentFormByID(retired.ArgumentForms[0])
	literal, oldLiteral := clitest.ArgumentTermByID(s.ArgumentForms[active.ArgumentForms[0]].Terms[0]), clitest.ArgumentTermByID(s.ArgumentForms[retired.ArgumentForms[0]].Terms[0])
	term, oldTerm := clitest.ArgumentTermByID(s.ArgumentForms[active.ArgumentForms[0]].Terms[1]), clitest.ArgumentTermByID(s.ArgumentForms[retired.ArgumentForms[0]].Terms[1])
	var activeEnv, retiredEnv cli.EnvironmentInputID
	for id, record := range s.EnvironmentInputs {
		switch record.Command {
		case active.ID:
			activeEnv = id
		case retired.ID:
			retiredEnv = id
		}
	}
	if activeEnv == 0 {
		t.Fatal("invalid environment inventory (check 1): activeEnv == 0 = true, want false")
	}
	if retiredEnv == 0 {
		t.Fatal("invalid environment inventory (check 2): retiredEnv == 0 = true, want false")
	}
	if len(s.EnvironmentInputs) != 2 {
		t.Fatalf("invalid environment inventory (check 3): len(s.EnvironmentInputs) = %d, want %d", len(s.EnvironmentInputs), 2)
	}

	env, oldEnv := clitest.EnvironmentInputByID(activeEnv), clitest.EnvironmentInputByID(retiredEnv)
	oldEntry := clitest.CommandEntryByID(active.CommandEntries[0])
	policy, oldPolicy := clitest.SignalPolicyByID(active.SignalPolicies[0]), clitest.SignalPolicyByID(retired.SignalPolicies[0])
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	r, err := reference.Reference()
	if err != nil {
		t.Fatal("invalid reference polarity premise (check 1): err is non-nil, want nil")
	}
	if !r.Flags[active.Flags[0]].Available {
		t.Fatal("invalid reference polarity premise (check 2): r.Flags[active.Flags[0]].Available = false, want true")
	}
	if r.Flags[retired.Flags[0]].Available {
		t.Fatal("invalid reference polarity premise (check 3): r.Flags[retired.Flags[0]].Available = true, want false")
	}
	if !r.ArgumentForms[active.ArgumentForms[0]].Visible {
		t.Fatal("invalid reference polarity premise (check 4): r.ArgumentForms[active.ArgumentForms[0]].Visible = false, want true")
	}
	if r.ArgumentForms[retired.ArgumentForms[0]].Visible {
		t.Fatal("invalid reference polarity premise (check 5): r.ArgumentForms[retired.ArgumentForms[0]].Visible = true, want false")
	}
	if r.ArgumentTerms[s.ArgumentForms[active.ArgumentForms[0]].Terms[1]].Visible {
		t.Fatal("invalid reference polarity premise (check 6): r.ArgumentTerms[s.ArgumentForms[active.ArgumentForms[0]].Terms[1]].Visible = true, want false")
	}

	expectations := []clitest.SchemaExpectation{
		flag.Sensitive(),
		oldFlag.Sensitive(),
		env.Sensitive(),
		oldEnv.Sensitive(),
		term.Hidden(),
		oldTerm.Hidden(),
	}
	schema.Require(t, expectations...)
	good := []clitest.EffectiveDeclarationExpectation{flag.Available(), flag.Visible(), oldFlag.Unavailable(), oldFlag.NotVisible(), spelling.Available(), spelling.Visible(), oldSpelling.Unavailable(), oldSpelling.NotVisible(), form.Available(), form.Visible(), oldForm.Unavailable(), oldForm.NotVisible(), literal.Available(), literal.Visible(), oldLiteral.Unavailable(), oldLiteral.NotVisible(), term.Available(), term.NotVisible(), oldTerm.Unavailable(), oldTerm.NotVisible(), env.Available(), oldEnv.Unavailable(), oldEntry.Unavailable(), oldEntry.NotVisible()}
	for _, expectation := range good {
		reference.Require(t, expectation)
	}
	reference.Require(t, policy.Available(), policy.Visible(), oldPolicy.Unavailable(), oldPolicy.NotVisible())
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--flag", "held", "use", "word"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	i, inspectErr := inspection.Inspection()
	if inspectErr != nil {
		t.Fatal("invalid inspection premise (check 1): inspectErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid inspection premise (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid inspection premise (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}

	// Inspection must retain concrete declaration records before effective
	// absence is asserted. The removed child might not belong to this graph.
	inspectionExpectations := []clitest.InspectionExpectation{
		flag.Available(),
		flag.Visible(),
		spelling.Available(),
		spelling.Visible(),
		form.Available(),
		form.Visible(),
		literal.Available(),
		literal.Visible(),
		term.Available(),
		term.NotVisible(),
		env.Available(),
		form.Selected(),
		term.Present(),
		literal.Present(),
	}
	inspection.Require(t, inspectionExpectations...)
}
