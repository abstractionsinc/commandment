package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A rejected ordinary fixed tail must not become the accepted-fact source for
// an independent candidate continuation. The candidate keeps the quiescent
// common-prefix fact outcome while its own tail expansion fails.
func TestCompleteRejectedOrdinaryTailUsesCommonPrefixAuthority(t *testing.T) {
	t.Parallel()
	type root struct{}
	type parent struct{ Gate, Mode, Name string }
	type child struct{ File string }
	var gate cli.Destination[parent, string]
	facts, loads, callbacks := 0, 0, 0
	var events []string
	cause := errors.New("nested response failure")
	definition := cli.Definition[root]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(r *cli.CommandBuilder[root]) {
			r.Subcommands.Command(cli.Command[parent]{
				Name: "serve",
				Declare: func(p *cli.CommandBuilder[parent]) {
					p.Dialect.ResponseFiles(true)
					p.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					gate = p.Facts.Require(&p.Config.Gate)
					mode := p.Values.String(&p.Config.Mode)
					flag := p.Flags.ValueFor(mode)
					flag.Long("mode")
					flag.AvailableWhen(p.When.Equal(gate, "yes"))
					p.Arguments.Form(func(f *cli.ArgumentFormBuilder[parent]) {
						f.String(&f.Config.Name, "name").CompleteBy(func(_ context.Context, cfg *parent, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							callbacks++
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: cfg.Mode}}}, nil
						}).From(mode)
					})
					p.Subcommands.Command(cli.Command[child]{
						Name: "alpha",
						Declare: func(c *cli.CommandBuilder[child]) {
							c.Dialect.ResponseFiles(false)
							c.Arguments.Form(func(f *cli.ArgumentFormBuilder[child]) {
								f.String(&f.Config.File, "file")
							})
						},
					}).VisibleWhen(p.When.Equal(gate, "yes"))
					p.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args:   []string{"quick", "a"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 1},
		Facts: []cli.FactProvider{cli.FactsFor[parent](func(_ context.Context, supplied *cli.FactSupply[parent]) error {
			facts++
			events = append(events, "fact")
			supplied.Set(gate, "yes")
			return nil
		})},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			loads++
			events = append(events, "load:"+request.Path)
			if request.Path == "bad" {
				return cli.ResponseFile{}, cause
			}
			return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("--mode argument @bad")}, nil
		}},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t, clitest.CompletionPartial(), clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()))
	result, err := proof.Completion()
	if !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want nested response cause", err)
	}
	if !completionItemPresent(result.Items, "alpha") {
		t.Fatalf("items = %+v, want independent candidate alpha", result.Items)
	}
	if facts != 1 || loads != 2 || callbacks != 0 {
		t.Fatalf("facts=%d loads=%d callbacks=%d events=%v", facts, loads, callbacks, events)
	}
}

// A descendant candidate keeps one common-prefix fact outcome and one exact
// acquisition even when an unrelated tail occurrence fails.
func TestCompleteRejectedDescendantTailDoesNotReplayFact(t *testing.T) {
	t.Parallel()
	type parent struct{ Name string }
	type child struct{ Gate, Mode, Name string }
	var gate cli.Destination[child, string]
	var events []string
	facts, loads := 0, 0
	cause := errors.New("nested failure")
	definition := cli.Definition[parent]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(p *cli.CommandBuilder[parent]) {
			p.Subcommands.Command(cli.Command[parent]{
				Name: "serve",
				Declare: func(s *cli.CommandBuilder[parent]) {
					s.Dialect.ResponseFiles(true)
					s.Arguments.Form(func(f *cli.ArgumentFormBuilder[parent]) {
						f.String(&f.Config.Name, "name")
					})
					s.Subcommands.Command(cli.Command[child]{
						Name: "alpha",
						Declare: func(c *cli.CommandBuilder[child]) {
							c.Dialect.ResponseFiles(true)
							c.Dialect.FlagOrder(cli.FlagOrderInterspersed)
							gate = c.Facts.Require(&c.Config.Gate)
							flag := c.Flags.String(&c.Config.Mode)
							flag.Long("mode")
							flag.AvailableWhen(c.When.Equal(gate, "yes"))
							c.Arguments.Form(func(f *cli.ArgumentFormBuilder[child]) {
								f.String(&f.Config.Name, "name")
							})
						},
					})
					s.Subcommands.Command(cli.Command[struct{ File string }]{
						Name: "alpine",
						Declare: func(c *cli.CommandBuilder[struct{ File string }]) {
							c.Dialect.ResponseFiles(false)
							c.Arguments.Form(func(f *cli.ArgumentFormBuilder[struct{ File string }]) {
								f.String(&f.Config.File, "file")
							})
						},
					})
					s.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args:   []string{"quick", "al"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 2},
		Facts: []cli.FactProvider{cli.FactsFor[child](func(_ context.Context, supplied *cli.FactSupply[child]) error {
			facts++
			events = append(events, "fact")
			supplied.Set(gate, "yes")
			return nil
		})},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			loads++
			events = append(events, "load:"+request.Path)
			if request.Path == "bad" {
				return cli.ResponseFile{}, cause
			}
			return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("alpha --mode argument @bad")}, nil
		}},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t, clitest.CompletionPartial(), clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()))
	result, err := proof.Completion()
	if !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want nested failure cause", err)
	}
	if !completionItemPresent(result.Items, "alpine") {
		t.Fatalf("items = %+v, want independent candidate alpine", result.Items)
	}
	if facts != 1 || loads != 2 {
		t.Fatalf("facts=%d loads=%d events=%v", facts, loads, events)
	}
	if !slices.Contains(events, "load:bad") {
		t.Fatalf("events = %v, want failed nested load", events)
	}
}

func completionItemPresent(items []cli.CompletionItem, value string) bool {
	for _, item := range items {
		if item.Value == value {
			return true
		}
	}
	return false
}
