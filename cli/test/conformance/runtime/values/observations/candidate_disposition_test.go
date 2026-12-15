package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValueCandidateDispositionsDistinguishNoEffectRejectedAndUnresolved(t *testing.T) {
	t.Parallel()
	t.Run("no effect empty sequence segment", func(t *testing.T) {
		t.Parallel()
		type config struct{ Tags []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
				root.Values.Environment(tags, "TOOL_TAGS").Elements(",")
				root.Values.Default(tags, []string{"fallback"})
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Environment("TOOL_TAGS").Value()
		empty, fallback := value.CandidateAt(0), value.CandidateAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Env: cli.Env{{Name: "TOOL_TAGS", Value: ""}},
		}).Require(t,
			clitest.InspectionReady(),
			value.Resolved(),
			value.CandidatesExactly(empty, fallback),
			empty.Disposition(cli.ValueCandidateDispositionNoEffect),
			empty.ElementCount(0),
			fallback.Disposition(cli.ValueCandidateDispositionEffective),
			fallback.ElementCount(1),
			fallback.ElementAt(0).Text("fallback"),
		)
	})

	t.Run("rejected invalid typed input", func(t *testing.T) {
		t.Parallel()
		type config struct{ Count int }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Int(&root.Config.Count).Long("count")
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Flag("--count").Value()
		candidate := value.CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--count", "not-an-int"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
			value.Failed(),
			value.CandidatesExactly(candidate),
			candidate.Disposition(cli.ValueCandidateDispositionRejected),
		)
	})

	t.Run("unresolved candidate after sibling key failure", func(t *testing.T) {
		t.Parallel()
		type config struct{ Labels map[int]string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				language := cli.Value.Keyed(cli.Value.Int(), cli.Value.String())
				labels := root.Values.Keyed(&root.Config.Labels, language)
				root.Flags.Keyed(labels).Long("label")
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Flag("--label").Value()
		unresolved, rejected := value.CandidateAt(0), value.CandidateAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--label", "1=one", "--label", "bad=two"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
			value.Failed(),
			value.CandidatesExactly(unresolved, rejected),
			unresolved.Disposition(cli.ValueCandidateDispositionUnresolved),
			rejected.Disposition(cli.ValueCandidateDispositionRejected),
		)
	})
}
