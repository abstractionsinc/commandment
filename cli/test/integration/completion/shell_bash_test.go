package completion

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func testBash(t *testing.T, matrix []completionMatrixRow) {
	t.Helper()
	t.Run("3.2.57", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "3.2.57")
		testBashEditorEffects(t, runtimePath, "3.2.57")
		result := shelltest.Complete(t, compileShellCommandApplication(t), bashTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl ana",
		})
		requireRuntimeVersion(t, result, "3.2.57")
		requireScreenContains(t, result, "analyze")
	})

	t.Run("4.0.38", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "4.0.38")
		testBashEditorEffects(t, runtimePath, "4.0.38")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashOrdering), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl order-",
		})
		requireRuntimeVersion(t, result, "4.0.38")
		requireScreenOrder(t, result, "order-alpha", "order-zeta")
	})

	t.Run("4.4.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "4.4.0")
		testBashEditorEffects(t, runtimePath, "4.4.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashOrdering), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl order-",
		})
		requireRuntimeVersion(t, result, "4.4.0")
		requireScreenOrder(t, result, "order-zeta", "order-alpha")
	})

	t.Run("5.3.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "5.3.0")
		testBashEditorEffects(t, runtimePath, "5.3.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashSpecimens), bashTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl crop",
		})
		requireRuntimeVersion(t, result, "5.3.0")
		requireScreenContains(t, result, `crop\ circle`)

		// The client must skip an unrepresentable replacement without losing the
		// independently representable candidate from the same response.
		result = shelltest.Complete(t, compileShellValueApplication(t, completeBashReplacementDegradation), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl pick-",
		})
		requireRuntimeVersion(t, result, "5.3.0")
		requireScreenContains(t, result, "pick-valid")
		requireScreenExcludes(t, result, "pick-invalid")
	})
}

func completeBashSpecimens(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:       "cow",
				Description: "bovine specimen",
				GroupID:     "lifeforms",
			},
			{
				Value:       "crop circle",
				Description: "field anomaly",
				GroupID:     "evidence",
			},
			{
				Value:       "lambda-signal",
				Description: "signal specimen",
				GroupID:     "signals",
			},
		},
		Groups: []cli.CompletionGroup{
			{
				ID:    "lifeforms",
				Label: "Lifeforms",
			},
			{
				ID:    "evidence",
				Label: "Evidence",
			},
			{
				ID:    "signals",
				Label: "Signals",
			},
		},
	}
	return contribution, nil
}

func completeBashOrdering(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:    "order-zeta",
				Priority: 100,
			},
			{
				Value:    "order-alpha",
				Priority: 1,
			},
		},
	}
	return contribution, nil
}

func bashTarget(t *testing.T, executable string) shelltest.Target[shellObservation] {
	t.Helper()
	return bashTargetWithBinding(t, executable, "")
}

func bashListingTarget(t *testing.T, executable string) shelltest.Target[shellObservation] {
	t.Helper()
	return bashTargetWithBinding(t, executable, `bind '"\C-i": possible-completions'`+"\n")
}

func bashTargetWithBinding(t *testing.T, executable, binding string) shelltest.Target[shellObservation] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		_, suffix, ok := strings.Cut(output, "version ")
		if !ok {
			return "", errors.New("Bash version marker missing")
		}
		fields := strings.Fields(suffix)
		if len(fields) == 0 {
			return "", errors.New("Bash version token missing")
		}
		return strings.TrimSuffix(fields[0], "(1)-release"), nil
	}
	runtime := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		integrationPath := bashQuote(integration)
		boundary := bashBoundary(t)
		script := "source " + integrationPath + "\n" + binding + boundary
		rc := setup.File("bashrc", script)
		setup.Env("SHELL", "/bin/sh")
		helper := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	target := shelltest.Target[shellObservation]{
		Provider:  cli.Shell.Bash,
		Runtime:   runtime,
		Prepare:   prepare,
		Interpret: interpretShellObservation,
	}
	return target
}

func bashQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func completeBashReplacementDegradation(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	return cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{Value: "pick-invalid", Replacement: []string{"pick-invalid-one", "pick-invalid-two"}},
			{Value: "pick-valid", Replacement: []string{"pick-valid"}},
		},
	}, nil
}
