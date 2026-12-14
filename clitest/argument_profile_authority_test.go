package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestArgumentFormProfileIdentity(t *testing.T) {
	t.Parallel()
	app := profiledArgumentApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	s := schema.Schema()
	r, err := reference.Reference()
	root := s.Commands[s.Root]
	if err != nil {
		t.Fatal("invalid form-profile premise: err is non-nil, want nil")
	}
	if root.Profiles == nil || len(root.Profiles.Cases) != 1 {
		t.Fatal("invalid form-profile premise: root.Profiles == nil || len(root.Profiles.Cases) != 1 = true, want false")
	}
	if len(root.ArgumentForms) != 1 {
		t.Fatalf("invalid form-profile premise: len(root.ArgumentForms) = %d, want %d", len(root.ArgumentForms), 1)
	}

	formID := root.ArgumentForms[0]
	active, fallback := root.Profiles.Cases[0], root.Profiles.Default
	if active == 0 || fallback == 0 || active == fallback || s.ArgumentForms[formID].Profile != fallback || r.ArgumentForms[formID].Profile != fallback {
		t.Fatal("invalid form-profile relation")
	}
	form := clitest.RootCommand().ArgumentFormAt(0)
	correct := form.GrammarProfile(clitest.RootCommand().GrammarProfile(""))
	schema.Require(t, correct)
	reference.Require(t, correct)
}

// Both profile proofs use the same declared fallback argument form.
func profiledArgumentApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Profile, Value string }
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("active", "active")
	})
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
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "active")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("active", func(*cli.CommandBuilder[config]) {})
				cases.Default(func(inactive *cli.CommandBuilder[config]) {
					inactive.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(&form.Config.Value, "value")
					})
				})
			})
		},
	}
	return clitest.Compile(t, definition)
}
