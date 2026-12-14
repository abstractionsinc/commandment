package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValueProducerSensitivity(t *testing.T) {
	t.Parallel()
	const flagCanary = "PRODUCER_FLAG_SECRET_7219"
	const defaultCanary = "PRODUCER_DEFAULT_SECRET_8327"
	type configuration struct{ Explicit, Default, Ordinary string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Explicit).Long("explicit").Sensitive()
			fallback := root.Values.String(&root.Config.Default)
			root.Values.Default(fallback, defaultCanary).Sensitive()
			root.Flags.ValueFor(fallback).Long("default")
			root.Flags.String(&root.Config.Ordinary).Long("ordinary")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--explicit", flagCanary, "--ordinary", "ordinary"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid producer premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid producer premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid producer premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	schema := app.Schema()
	root := schema.Commands[schema.Root]
	for _, expected := range []struct {
		name      string
		kind      cli.ValueProducerKind
		sensitive bool
	}{
		{
			name:      "--explicit",
			kind:      cli.ValueProducerKindFlag,
			sensitive: true,
		},
		{
			name:      "--default",
			kind:      cli.ValueProducerKindStaticDefault,
			sensitive: true,
		},
		{
			name: "--ordinary",
			kind: cli.ValueProducerKindFlag,
		},
	} {
		var destination cli.ValueID
		for _, flagID := range root.Flags {
			flag := schema.Flags[flagID]
			for _, spellingID := range flag.Spellings {
				if schema.FlagSpellings[spellingID].Spelling.Text == expected.name {
					destination = flag.Destination
				}
			}
		}
		value, exists := inspection.Values[destination]
		if destination == 0 {
			t.Fatal("invalid producer identity/count premise for (check 1): destination == 0 = true, want false")
		}
		if !exists {
			t.Fatal("invalid producer identity/count premise for (check 2): exists = false, want true")
		}
		if len(value.Producers) != 1 {
			t.Fatal("invalid producer identity/count premise for (check 3): len(value.Producers) != 1 = true, want false")
		}

		producer := value.Producers[0]
		if producer.Kind != expected.kind {
			t.Fatal("invalid producer premise for (check 1): producer.Kind != expected.kind = true, want false")
		}
		if producer.Outcome != cli.ValueProducerOutcomeContributed {
			t.Fatal("invalid producer premise for (check 2): producer.Outcome != cli.ValueProducerOutcomeContributed = true, want false")
		}
		if producer.Sensitive != expected.sensitive {
			t.Fatal("invalid producer premise for (check 3): producer.Sensitive != expected.sensitive = true, want false")
		}
	}
	command := clitest.RootCommand()
	explicit := command.Flag("--explicit").Value().ProducerAt(0)
	fallback := command.Flag("--default").Value().ProducerAt(0)
	ordinary := command.Flag("--ordinary").Value().ProducerAt(0)
	expectations := []clitest.InspectionExpectation{
		explicit.Sensitive(),
		fallback.Sensitive(),
		explicit.Kind(cli.ValueProducerKindFlag),
		fallback.Kind(cli.ValueProducerKindStaticDefault),
		ordinary.Kind(cli.ValueProducerKindFlag),
	}
	proof.Require(t, expectations...)
}
