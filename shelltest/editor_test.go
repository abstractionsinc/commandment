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

// The trusted fixture records the real Readline buffer at Tab dispatch,
// then issues an actual application exchange. It is not a source of editor
// truth for the engine. In particular, it does not supply ScreenLines or
// report that the requested cursor placement succeeded.
func readlineDispatchTarget(t *testing.T, record, binding string) shelltest.Target[string] {
	t.Helper()
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		path := shellQuote(record)
		payload := terminalPrintf(wireRecordsRequest + "end\n")
		payload = strings.TrimSuffix(payload, "\n")
		activation := shellQuote(g.ActivationValue)
		application := shellQuote(g.ApplicationName)
		script := "__record_complete() {\n" +
			`  printf '%s\n%s' "${READLINE_LINE:0:READLINE_POINT}" "${READLINE_LINE:READLINE_POINT}" > ` + path + "\n" +
			"  " + payload + " | env " + g.ActivationEnvironment + "=" + activation + " " + application + " >/dev/null\n}\n" +
			`bind -x '"\t": __record_complete'` + "\n"
		return script, nil
	}
	provider := cli.Shell.Custom("readline-dispatch", generate)
	bash := bashRuntime(t)
	target := bashTarget(t, bash, provider)
	prepare := func(s shelltest.Setup) error {
		integration := s.IntegrationFile("completion.bash")
		path := shellQuote(integration)
		boundary := bashBoundary(t)
		helper := s.CompletionBoundary("\x1d")
		script := "PS1='audit> '\nsource " + path + "\n" + binding + "\n" + boundary
		rc := s.File("bashrc", script)
		s.Env("LANG", "C.UTF-8")
		s.Env("LC_ALL", "C.UTF-8")
		s.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		s.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(shelltest.Observation) (string, error) {
		return "observed", nil
	}
	target.Prepare = prepare
	target.Interpret = interpret
	return target
}

func assertReadlineDispatch(t *testing.T, input shelltest.Input, binding string) {
	t.Helper()
	directory := t.TempDir()
	record := filepath.Join(directory, "actual-editor-dispatch")
	app := completionApplication(t)
	target := readlineDispatchTarget(t, record, binding)
	shelltest.Complete(t, app, target, input)
	actual, err := os.ReadFile(record) //nolint:gosec // Test-owned native record.
	if err != nil {
		t.Fatalf("read actual editor dispatch: %v", err)
	}
	want := input.BeforeCursor + "\n" + input.AfterCursor
	if string(actual) != want {
		t.Fatalf("actual Readline dispatch = %q, want %q", actual, want)
	}
}

func TestNativeEditorDispatchPreservesRequestedSplit(t *testing.T) {
	t.Parallel()
	const edge = 160 - len("audit> ")
	padPrefix := strings.Repeat("x", edge-2) + "z"
	secondPrefix := strings.Repeat("y", 157)
	for _, tc := range []struct {
		name    string
		input   shelltest.Input
		binding string
	}{
		{
			name: "ascii",
			input: shelltest.Input{
				BeforeCursor: "alienctl re",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "empty-prefix",
			input: shelltest.Input{
				AfterCursor: "XYZ",
			},
			binding: "",
		},
		{
			name: "single-byte-prefix",
			input: shelltest.Input{
				BeforeCursor: "x",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "unicode-prefix",
			input: shelltest.Input{
				BeforeCursor: "\u0905",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "wide-prefix",
			input: shelltest.Input{
				BeforeCursor: "\u732b",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "wide-suffix",
			input: shelltest.Input{
				BeforeCursor: "abc",
				AfterCursor:  "\u732bXYZ",
			},
			binding: "",
		},
		{
			name: "wrapped",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", 165),
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "before-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-1),
			},
			binding: "",
		},
		{
			name: "exact-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge),
			},
			binding: "",
		},
		{
			name: "after-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge+1),
			},
			binding: "",
		},
		{
			name: "before-wrap-suffix",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-1),
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "exact-wrap-suffix",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge),
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "after-wrap-suffix",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge+1),
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "suffix-ends-at-wrap",
			input: shelltest.Input{
				BeforeCursor: "x",
				AfterCursor:  strings.Repeat("y", edge),
			},
			binding: "",
		},
		{
			name: "wide-suffix-at-prompt-edge",
			input: shelltest.Input{
				AfterCursor: "\u732bXYZ",
			},
			binding: "PS1='" + strings.Repeat("p", 159) + "'\n",
		},
		{
			name: "second-exact-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge+160),
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "wide-prefix-exact-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-2) + "\u732b",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "wide-prefix-skips-last-cell",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-1) + "\u732b",
				AfterCursor:  "XYZ",
			},
			binding: "",
		},
		{
			name: "wide-suffix-skips-last-cell",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-1),
				AfterCursor:  "\u732bXYZ",
			},
			binding: "",
		},
		{
			name: "wide-suffix-after-exact-wrap",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge),
				AfterCursor:  "\u732bXYZ",
			},
			binding: "",
		},
		{
			name: "literal-space-before-wide-suffix",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", edge-1),
				AfterCursor:  " \u732bXYZ",
			},
			binding: "",
		},
		{
			name: "no-suffix",
			input: shelltest.Input{
				BeforeCursor: "alienctl re",
			},
			binding: "",
		},
		{
			name:    "empty",
			input:   shelltest.Input{},
			binding: "",
		},
		{
			name: "literal-trailing-blank",
			input: shelltest.Input{
				BeforeCursor: "alienctl z ",
			},
			binding: "",
		},
		{
			name: "only-blanks",
			input: shelltest.Input{
				BeforeCursor: " ",
				AfterCursor:  "  ",
			},
			binding: "",
		},
		{
			name: "literal-suffix-blanks",
			input: shelltest.Input{
				BeforeCursor: "abc",
				AfterCursor:  "  ",
			},
			binding: "",
		},
		{
			name: "literal-padding-space",
			input: shelltest.Input{
				BeforeCursor: padPrefix + " \u732bXYZ",
			},
			binding: "",
		},
		{
			name: "non-input-padding",
			input: shelltest.Input{
				BeforeCursor: padPrefix + "\u732bXYZ",
			},
			binding: "",
		},
		{
			name: "two-wraps",
			input: shelltest.Input{
				BeforeCursor: padPrefix + "\u732b" + secondPrefix + " \u732bXYZ",
			},
			binding: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) { t.Parallel(); assertReadlineDispatch(t, tc.input, tc.binding) })
	}
}

func TestNativeEditorDispatchPreservesLongEdit(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 160-len("audit> ")-1) + "\u732b" + strings.Repeat(strings.Repeat("x", 157)+"\u732b", 39) + "end"
	split := len(long) - len("end") - 10*(157+len("\u732b"))
	for _, tc := range []struct {
		name  string
		input shelltest.Input
	}{
		{
			name: "small",
			input: shelltest.Input{
				BeforeCursor: strings.Repeat("x", 160-len("audit> ")-1) + "\u732b" + strings.Repeat("x", 157) + "\u732bend",
			},
		},
		{
			name: "end",
			input: shelltest.Input{
				BeforeCursor: long,
			},
		},
		{
			name: "interior",
			input: shelltest.Input{
				BeforeCursor: long[:split],
				AfterCursor:  long[split:],
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { t.Parallel(); assertReadlineDispatch(t, tc.input, "") })
	}
}

// Observe the real Elvish buffer after inserting a marker at its native dot
// at Tab dispatch. The actual generated completer still runs, and the engine
// must establish the ordinary completion boundary. The marker is not an
// input/cursor assertion supplied to the engine.
func TestNativeElvishDispatchPreservesRequestedSplit(t *testing.T) {
	t.Parallel()
	pathValue := filepath.Join("bin", "shells", "elvish", "0.12.0", "elvish")
	executable := managedShellExecutable(t, pathValue)
	directory := t.TempDir()
	record := filepath.Join(directory, "editor-record")
	socket, database := elvishDaemon(t, executable)
	target := elvishTargetWithDaemon(t, executable, socket, database)
	target.Prepare = func(setup shelltest.Setup) error {
		setup.IntegrationFile("home/.elvish/lib/completion.elv")
		gateValue := setup.CompletionBoundary("\x1b[24~")
		gate := "'" + strings.ReplaceAll(gateValue, "'", "''") + "'"
		path := "'" + strings.ReplaceAll(record, "'", "''") + "'"
		script := "use completion\nedit:insert:binding[Tab] = { edit:insert-at-dot 'MARK'; printf '%s' $edit:current-command > " + path + "; edit:completion:start }\nedit:insert:binding[F12] = { " + gate + " }\nedit:completion:binding[F12] = { " + gate + " }\n"
		setup.File("home/.elvish/rc.elv", script)
		setup.Env("SHELL", "/bin/sh")
		setup.Args("-sock", socket, "-db", database)
		return nil
	}
	target.Interpret = func(observation shelltest.Observation) (string, error) { return observation.Version(), nil }
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
		AfterCursor:  "SUFFIX",
	}
	got := shelltest.CompleteForGenerationTarget(t, app, target, "0.12.0", input)
	if got != "0.12.0" {
		t.Fatalf("verified Elvish version = %q", got)
	}
	nativeFileText(t, record, "alienctl reMARKSUFFIX")
}
