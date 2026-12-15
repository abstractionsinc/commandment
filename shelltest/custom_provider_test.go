package shelltest_test

import (
	_ "embed"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestBashClassProviderProjectsNativeCapabilities(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	provider := cli.Shell.Custom("external-bash", bashClassGenerator)
	app := completionApplication(t)
	source, err := app.ShellCompletionScript(provider)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		`records\n`, `shell\tbash`, `input\tuncertain`, `matching\tprefix`,
		`native-capability\tpaths`, `native-capability\tfiles`, `native-capability\tdirectories`,
		`native-capability\texecutables`, `native-capability\tusers`, `native-capability\thosts`,
		`native-capability\tenvironment-variables`,
	} {
		if !strings.Contains(source, required) {
			t.Fatalf("external Bash-class adapter missing shell-adapter capability %q", required)
		}
	}
	target := bashTarget(t, bash, provider)
	completionInput := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, completionInput)
	if !strings.Contains(got, "remote") {
		t.Fatalf("settled external Bash-class screen does not contain remote: %q", got)
	}
}

func TestCustomProviderDrivesRealShellAdapterProcessRoundTrip(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	provider := cli.Shell.Custom("xonsh", xonshClassGenerator)
	app := completionApplication(t)
	source, err := app.ShellCompletionScript(provider)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{`records\n`, `shell\txonsh`, `input\tuncertain`, `matching\tprefix`} {
		if !strings.Contains(source, required) {
			t.Fatalf("external Xonsh-class adapter missing shell-adapter material %q", required)
		}
	}
	target := bashTarget(t, bash, provider)
	completionInput := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, completionInput)
	if !strings.Contains(got, "remote") {
		t.Fatalf("settled external custom-provider screen does not contain remote: %q", got)
	}
}

func bashClassGenerator(generation cli.ShellCompletionGeneration) (string, error) {
	return customAdapterSource(generation, "bash", nativeCapabilityRecords)
}

func xonshClassGenerator(generation cli.ShellCompletionGeneration) (string, error) {
	return customAdapterSource(generation, "xonsh", "")
}

const nativeCapabilityRecords = `native-capability\tpaths\n` +
	`native-capability\tfiles\n` +
	`native-capability\tdirectories\n` +
	`native-capability\texecutables\n` +
	`native-capability\tusers\n` +
	`native-capability\thosts\n` +
	`native-capability\tenvironment-variables\n`

//go:embed testdata/custom_adapter.bash
var customAdapterTemplate string

func customAdapterSource(generation cli.ShellCompletionGeneration, shell, native string) (string, error) {
	if generation.ApplicationName == "" {
		return "", errors.New("incomplete shell-completion generation context")
	}
	if generation.ActivationEnvironment == "" {
		return "", errors.New("incomplete shell-completion generation context")
	}
	if generation.ActivationValue == "" {
		return "", errors.New("incomplete shell-completion generation context")
	}
	request := `records\n` +
		`response-encoding\trecords\n` +
		`shell\t` + shell + `\t1.0\n` +
		`input\tuncertain\t0\t0\t2\tobserved-word-bytes\n` +
		`word\t0\tre\tlexical\n` +
		`matching\tprefix\n` + native + `end\n`
	application := shellQuote(generation.ApplicationName)
	activation := strconv.Quote(generation.ActivationValue)
	helper := strconv.Quote(generation.ApplicationName)
	render := strings.NewReplacer("@REQUEST@", request, "@ENVIRONMENT@", generation.ActivationEnvironment, "@VALUE@", activation, "@HELPER@", helper, "@APPLICATION@", application)
	source := render.Replace(customAdapterTemplate)
	return source, nil
}
