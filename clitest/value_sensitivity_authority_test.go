package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclaredAndEffectiveSensitivityUseDifferentAuthorities(t *testing.T) {
	t.Parallel()
	type config struct{ Declared, Spelling, Public string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "sensitivity",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.ValueFor(root.Values.String(&root.Config.Declared).Sensitive()).Long("declared")
			root.Flags.String(&root.Config.Spelling).Long("spelling").Sensitive()
			root.Flags.String(&root.Config.Public).Long("public")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--declared", "secret-d", "--spelling", "secret-s", "--public", "ordinary"},
	}
	proof := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	raw, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid producer premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid producer premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid producer premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
	}

	// The flag spelling is sensitive, but its destination declaration is not.
	// Effective protection follows the candidate, not just the declaration.
	values := s.Commands[s.CommandOrder[0]].Values
	if len(values) != 3 {
		t.Fatal("invalid sensitivity premise (check 1): len(values) != 3 = true, want false")
	}
	if !s.Values[values[0]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 2): s.Values[values[0]].Sensitive = false, want true")
	}
	if s.Values[values[1]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 3): s.Values[values[1]].Sensitive = true, want false")
	}
	if s.Values[values[2]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 4): s.Values[values[2]].Sensitive = true, want false")
	}
	if !raw.Values[values[0]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 5): raw.Values[values[0]].Sensitive = false, want true")
	}
	if !raw.Values[values[1]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 6): raw.Values[values[1]].Sensitive = false, want true")
	}
	if raw.Values[values[2]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 7): raw.Values[values[2]].Sensitive = true, want false")
	}

	root := clitest.RootCommand()
	declared, spelling, public := root.Flag("--declared").Value(), root.Flag("--spelling").Value(), root.Flag("--public").Value()
	schema.Require(t, declared.DeclaredSensitive())
	reference.Require(t, declared.DeclaredSensitive())
	proof.Require(t, declared.Sensitive(), spelling.Sensitive(), spelling.Redacted(), public.Text("ordinary"))
}

// Sensitivity is a destination and candidate observation policy. A sensitive
// canonical representation is present but structurally redacted, so exact
// equality cannot recover the protected text.
func TestValueSensitivityRedactsObservations(t *testing.T) {
	t.Parallel()
	app := valueSensitiveApplication(t)
	value := clitest.RootCommand().Flag("--secret").Value()
	schema := clitest.Schema(app)
	schema.Require(t, value.DeclaredSensitive())
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--secret", "private-value"},
	}
	proof := clitest.Inspect(ctx, app, request)
	candidate := value.CandidateAt(0)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		value.Resolved(),
		value.Sensitive(),
		value.Redacted(),
		candidate.Sensitive(),
		candidate.InputRedacted(),
		candidate.Redacted(),
	}
	proof.Require(t, inspectionExpectations...)
}

func valueSensitiveApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Secret string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
		},
	}
	return clitest.Compile(t, definition)
}
