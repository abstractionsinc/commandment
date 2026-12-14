package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestPublicEmptyAndProtectedRedactedRawInput(t *testing.T) {
	t.Parallel()
	type config struct {
		Public, Secret string
		Tags           []string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.ValueFor(root.Values.String(&root.Config.Secret).Sensitive()).Long("secret")
			root.Flags.ValueFor(root.Values.Sequence(&root.Config.Tags, cli.Value.String()).Sensitive()).Long("tag")
		},
	}
	app := clitest.Compile(t, definition)
	const scalar = "protected-raw-scalar"
	const element = "protected-raw-element"
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "", "--secret", scalar, "--tag", element},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid raw-input premise: status (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid raw-input premise: status (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid raw-input premise: status (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}
	if len(i.Tokens) != 6 {
		t.Fatal("invalid raw-input premise: status (check 4): len(i.Tokens) != 6 = true, want false")
	}
	if i.Tokens[1].Redacted {
		t.Fatal("invalid raw-input premise: status (check 5): i.Tokens[1].Redacted = true, want false")
	}
	if i.Tokens[1].Text != "" {
		t.Fatal("invalid raw-input premise: status (check 6): i.Tokens[1].Text != \"\" = true, want false")
	}
	if !i.Tokens[3].Redacted {
		t.Fatal("invalid raw-input premise: status (check 7): i.Tokens[3].Redacted = false, want true")
	}
	if !i.Tokens[5].Redacted {
		t.Fatal("invalid raw-input premise: status (check 8): i.Tokens[5].Redacted = false, want true")
	}

	root := clitest.RootCommand()
	public := root.Flag("--public").Value().CandidateAt(0)
	secret := root.Flag("--secret").Value().CandidateAt(0)
	expectations := []clitest.InspectionExpectation{
		clitest.TokenAt(1).Text(""),
		public.InputText(""),
		secret.InputRedacted(),
		clitest.TokenAt(3).Redacted(),
		clitest.TokenAt(5).Redacted(),
	}
	proof.Require(t, expectations...)
}

func TestPublicEmptyAndProtectedSensitiveDeclarationLiteral(t *testing.T) {
	t.Parallel()
	type config struct{ Public, Secret string }
	const secret = "protected-literal-canary"
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			public := root.Values.String(&root.Config.Public)
			protected := root.Values.String(&root.Config.Secret).Sensitive()
			root.Values.Default(public, "")
			root.Values.Default(protected, secret)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("public") }).AvailableWhen(root.When.Equal(public, ""))
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("secret") }).AvailableWhen(root.When.Equal(protected, secret))
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	root := clitest.RootCommand()
	public := root.ValueAt(0).StaticDefault().Scalar()
	protected := root.ValueAt(1).StaticDefault().Scalar()
	publicOperand := root.ConditionAt(0).Expression().OperandAt(0).Literal()
	protectedOperand := root.ConditionAt(1).Expression().OperandAt(0).Literal()
	expectations := []clitest.SchemaExpectation{
		public.Text(""),
		protected.Sensitive(),
		publicOperand.Text(""),
		protectedOperand.Sensitive(),
	}
	schema.Require(t, expectations...)
}

func TestLongDeclarationLiteralMatchesExactly(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	prefix := strings.Repeat("a", 1024)
	actual := prefix + "x"
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Values.Default(value, actual)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("public") }).AvailableWhen(root.When.Equal(value, actual))
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	literal := root.ValueAt(0).StaticDefault().Scalar()
	operand := root.ConditionAt(0).Expression().OperandAt(0).Literal()
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	schema.Require(t, literal.Text(actual), operand.Text(actual))
	reference.Require(t, literal.Text(actual), operand.Text(actual))
}
