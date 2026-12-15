//go:build !windows

package shelltest_test

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/right_prompt_record.zsh
var rightPromptRecordSource string

//go:embed testdata/right_prompt_redraw.zsh
var rightPromptRedrawSource string

// Native ZLE owns the right prompt and editor buffer. A disjoint right
// display may redraw without invalidating the edit, but an edit projected
// through occupied startup cells cannot establish the required proof.
func TestNativeEditorSeparatesRightPromptFromInput(t *testing.T) {
	t.Parallel()
	relative := filepath.Join("bin", "shells", "zsh", "5.9.2", "bin", "zsh")
	executable := managedShellExecutable(t, relative)
	binDirectory := filepath.Dir(executable)
	install := filepath.Dir(binDirectory)
	if dev := os.Getenv("COMMANDMENT_DEV_RUNTIME_ROOT"); dev != "" {
		relativePath := filepath.Join(dev, relative)
		installDirectory := filepath.Dir(relativePath)
		install = filepath.Dir(installDirectory)
	}
	modulePattern := filepath.Join(install, "lib", "zsh", "*")
	modules, err := filepath.Glob(modulePattern)
	if err != nil || len(modules) == 0 {
		t.Fatalf("native Zsh module roots unavailable: %v", err)
	}
	dir := t.TempDir()
	record := filepath.Join(dir, "native-tab")
	target := rightPromptTarget(executable, modules, record)
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
		AfterCursor:  "XYZ",
	}
	got := shelltest.Complete(t, app, target, input)
	nativeFileText(t, record, "alienctl re\nXYZ")
	if !strings.Contains(got, "5678") {
		t.Fatalf("right display did not redraw: %q", got)
	}
}

func rightPromptTarget(executable string, modules []string, record string) shelltest.Target[string] {
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		quotedRecord := shellQuote(record)
		requestPrintf := terminalPrintf(wireRecordsRequest + "end\n")
		requestCommand := strings.TrimSuffix(requestPrintf, "\n")
		quotedActivationValue := shellQuote(g.ActivationValue)
		quotedApplication := shellQuote(g.ApplicationName)
		pairs := []string{
			"@SHELLTEST_RECORD@", quotedRecord,
			"@SHELLTEST_REQUEST_COMMAND@", requestCommand,
			"@SHELLTEST_ACTIVATION_NAME@", g.ActivationEnvironment,
			"@SHELLTEST_ACTIVATION_VALUE@", quotedActivationValue,
			"@SHELLTEST_APPLICATION@", quotedApplication,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(rightPromptRecordSource)
		return script, nil
	}
	provider := cli.Shell.Custom("native-zle-dispatch", generate)
	parseVersion := func(output string) (string, error) {
		fields := strings.Fields(output)
		if len(fields) < 2 || fields[0] != "zsh" {
			return "", fmt.Errorf("unexpected Zsh version: %q", output)
		}
		return fields[1], nil
	}
	rt := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		var env strings.Builder
		env.WriteString("module_path=(")
		for _, module := range modules {
			env.WriteString(shellQuote(module) + " ")
		}
		env.WriteString("$module_path)\n")
		text := env.String()
		setup.File("zdotdir/.zshenv", text)
		integration := setup.IntegrationFile("completion.zsh")
		quotedIntegration := shellQuote(integration)
		pairs := []string{
			"@SHELLTEST_INTEGRATION@", quotedIntegration,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(rightPromptRedrawSource)
		setup.Env("SHELL", "/bin/sh")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.File("zdotdir/.zshrc", script)
		setup.Args("-i")
		return nil
	}
	interpret := func(observation shelltest.Observation) (string, error) {
		if lines := observation.ScreenLines(); lines != nil {
			text := strings.Join(lines, "\n")
			return text, nil
		}
		return "", errors.New("right-prompt presentation unavailable")
	}
	target := shelltest.Target[string]{
		Provider:  provider,
		Runtime:   rt,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}
