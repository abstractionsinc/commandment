package shelltest_test

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/application_panic.bash
var applicationPanicSource string

type panicConfig struct {
	Value string
}

func panicApplication(t *testing.T, complete func(context.Context, *panicConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error)) cli.Application {
	t.Helper()
	definition := cli.Definition[panicConfig]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[panicConfig]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func panicTarget(t *testing.T, startup string) shelltest.Target[string] {
	t.Helper()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	prepare := func(s shelltest.Setup) error {
		source := s.IntegrationFile("completion.bash")
		path := shellQuote(source)
		boundary := bashBoundary(t)
		helper := s.CompletionBoundary("\x1d")
		pairs := []string{
			"@SHELLTEST_QUOTED_INTEGRATION@", path,
			"@SHELLTEST_STARTUP@", startup,
			"@SHELLTEST_BOUNDARY@", boundary,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(applicationPanicSource)
		rc := s.File("bashrc", script)
		s.Env("LANG", "C.UTF-8")
		s.Env("LC_ALL", "C.UTF-8")
		s.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		s.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(shelltest.Observation) (string, error) {
		t.Error("failed operation interpreted")
		return "", nil
	}
	target.Prepare = prepare
	target.Interpret = interpret
	return target
}

func TestApplicationPanicPreservesIdentity(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("independent application panic sentinel")
	complete := func(context.Context, *panicConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		panic(sentinel)
	}
	app := panicApplication(t, complete)
	target := panicTarget(t, "")
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		shelltest.Complete(t, app, target, input)
	}()
	if recovered != any(sentinel) {
		t.Fatalf("application panic %v, want original sentinel", recovered)
	}
}
