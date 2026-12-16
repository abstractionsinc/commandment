package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestEnvironmentInputAbsenceAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Environment(root.Values.String(&root.Config.Mode), "MODE")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	present := root.Environment("MODE")
	absent := root.Environment("OTHER")
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw := schema.Schema()
	if len(raw.EnvironmentInputs) != 1 {
		t.Fatal("fixture must declare one environment input")
	}
	{
		i, err := inspection.Inspection()
		if err != nil {
			t.Fatal("complete inspection required (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("complete inspection required (check 2): i.Truncated = true, want false")
		}
	}

	schema.Require(t, present.Exists(), absent.DoesNotExist())
	reference.Require(t, present.Exists(), absent.DoesNotExist())
	inspection.Require(t, present.Exists(), absent.DoesNotExist())
}

type conditionEnvironmentConfig struct {
	Profile  string
	Mode     string
	Tags     []string
	Advanced bool
}

// One compiled declaration exercises the public environment-input and
// condition-policy artefacts through Schema, Reference and Inspection. The
// expectations resolve declarations by name and by index rather than by
// internal coordinates.
func TestEnvironmentInputAndConditionArtifacts(t *testing.T) {
	t.Parallel()

	type config = conditionEnvironmentConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("fast", "fast")
			})
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "fast")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			mode := root.Values.String(&root.Config.Mode)
			modeFlag := root.Flags.ValueFor(mode)
			modeFlag.Long("mode")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Values.Environment(tags, "TOOL_TAGS").Elements(",")
			root.Values.Environment(mode, "TOOL_MODE")
			root.VisibleWhen(root.When.Equal(mode, "on"))
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("fast", func(active *cli.CommandBuilder[config]) {
					advanced := active.Flags.Bool(&active.Config.Advanced)
					advanced.Long("advanced")
					advanced.VisibleWhen(active.When.Equal(mode, "on"))
				})
			})
		},
	}
	app := clitest.Compile(t, definition)

	mode := clitest.RootCommand().Environment("TOOL_MODE")
	tags := clitest.RootCommand().Environment("TOOL_TAGS")
	schema := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		clitest.RootCommand().EnvironmentInputsExactly(mode, tags),
		clitest.RootCommand().EnvironmentAt(0).Exists(),
		clitest.RootCommand().EnvironmentAt(1).Exists(),
		mode.Exists(),
		mode.NotPrefix(),
		mode.Origin(cli.DeclarationOriginApplication),
		mode.NotReplaced(),
		tags.Exists(),
		tags.Delimiter(","),
		tags.NotPrefix(),
		tags.Origin(cli.DeclarationOriginApplication),
		clitest.RootCommand().ConditionAt(0).Exists(),
		clitest.RootCommand().ConditionAt(0).Effect(cli.ConditionEffectVisibility),
		clitest.RootCommand().ConditionAt(0).Expression().Kind(cli.ConditionExpressionEqual),
		clitest.RootCommand().ConditionAt(0).Expression().Destination(mode.Value()),
		clitest.RootCommand().ConditionAt(1).Effect(cli.ConditionEffectVisibility),
		clitest.RootCommand().ConditionAt(1).Target(clitest.RootCommand().Flag("--advanced")),
		clitest.RootCommand().ConditionAt(1).Expression().Kind(cli.ConditionExpressionEqual),
	}
	schema.Require(t, schemaExpectations...)

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		clitest.RootCommand().EnvironmentInputsExactly(mode, tags),
		clitest.RootCommand().EnvironmentAt(0).Exists(),
		clitest.RootCommand().EnvironmentAt(1).Exists(),
		mode.Exists(),
		mode.NotPrefix(),
		mode.Origin(cli.DeclarationOriginApplication),
		tags.Delimiter(","),
		clitest.RootCommand().ConditionAt(0).Expression().Kind(cli.ConditionExpressionEqual),
		clitest.RootCommand().ConditionAt(0).Expression().Destination(mode.Value()),
		clitest.RootCommand().ConditionAt(0).Expression().OperandAt(0).Literal().Text("on"),
		clitest.RootCommand().ConditionAt(1).Target(clitest.RootCommand().Flag("--advanced")),
	}
	reference.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "on"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.RootCommand().EnvironmentInputsExactly(mode, tags),
		mode.Exists(),
		mode.NotPrefix(),
		tags.Exists(),
		tags.Delimiter(","),
		clitest.RootCommand().ConditionAt(0).Expression().Kind(cli.ConditionExpressionEqual),
		clitest.RootCommand().ConditionAt(0).Expression().Destination(mode.Value()),
		clitest.RootCommand().ConditionAt(1).Expression().Kind(cli.ConditionExpressionEqual),
		clitest.RootCommand().ConditionAt(1).Target(clitest.RootCommand().Flag("--advanced")),
	}
	inspection.Require(t, inspectionExpectations...)
}
