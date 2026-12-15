package shelltest

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/abstractionsinc/commandment/cli"
)

const generationObservationSubject = "observe completion generation"

// helperDirectory is shared by integration admission and the runtime PATH.
const helperDirectory = "bin"

type generatedIntegration struct {
	script     string
	generation cli.ShellCompletionGeneration
	helper     string
	bootstrap  string
	armMarker  string
}

func generateIntegration(app cli.Application, provider cli.ShellCompletionProvider, generationTarget, workspace string) (generatedIntegration, error) {
	generate := app.ShellCompletionScript
	if generationTarget != "" {
		generate = func(shell cli.ShellCompletionProvider) (string, error) {
			return app.ShellCompletionScriptForVersion(shell, generationTarget)
		}
	}
	script, err := generate(provider)
	if err != nil {
		failure := &generationError{
			cause: err,
		}
		return generatedIntegration{}, failure
	}

	var generation cli.ShellCompletionGeneration
	var calls int
	observe := func(observed cli.ShellCompletionGeneration) (string, error) {
		calls++
		generation = observed
		return "", nil
	}
	observer := cli.Shell.Custom("shelltest-generation-observer", observe)
	if _, err := generate(observer); err != nil {
		failure := &generationObservationError{
			cause: err,
		}
		return generatedIntegration{}, failure
	}
	if calls != 1 {
		failure := &generationCountError{
			calls: calls,
		}
		return generatedIntegration{}, failure
	}
	if generation.TargetVersion != generationTarget {
		failure := &generationTargetError{
			observed: generation.TargetVersion,
			expected: generationTarget,
		}
		return generatedIntegration{}, failure
	}

	name := generation.ApplicationName
	if !validHelperComponent(name) {
		failure := &helperNameError{
			operation: invalidHelperName,
			name:      name,
		}
		return generatedIntegration{}, failure
	}
	if runtime.GOOS == windowsOS {
		if !validWindowsComponent(name) {
			failure := &helperNameError{
				operation: invalidWindowsHelperName,
				name:      name,
			}
			return generatedIntegration{}, failure
		}
	}
	if !validEnvironmentName(generation.ActivationEnvironment) {
		failure := &activationEnvironmentError{
			name: generation.ActivationEnvironment,
		}
		return generatedIntegration{}, failure
	}
	if generation.ActivationValue == "" {
		return generatedIntegration{}, errInvalidActivationValue
	}
	if strings.IndexByte(generation.ActivationValue, 0) >= 0 {
		return generatedIntegration{}, errInvalidActivationValue
	}

	bootstrapName := name + bootstrapSuffix
	armName := bootstrapName + ".arm"
	if err := probeHelperNames(workspace, name, bootstrapName, armName); err != nil {
		return generatedIntegration{}, err
	}

	helper := filepath.Join(helperDirectory, name)
	bootstrap := filepath.Join(helperDirectory, bootstrapName)
	armMarker := filepath.Join(helperDirectory, armName)
	result := generatedIntegration{
		script:     script,
		generation: generation,
		helper:     helper,
		bootstrap:  bootstrap,
		armMarker:  armMarker,
	}
	return result, nil
}

func validHelperComponent(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	return filepath.VolumeName(name) == ""
}

func validWindowsComponent(name string) bool {
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return false
	}
	if strings.ContainsAny(name, `<>:"|?*`) {
		return false
	}
	for _, r := range name {
		if r > 0 && r < 0x20 {
			return false
		}
	}
	base, _, _ := strings.Cut(name, ".")
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "COM\u00b9", "COM\u00b2", "COM\u00b3", "LPT\u00b9", "LPT\u00b2", "LPT\u00b3":
		return false
	default:
		return true
	}
}

func probeHelperNames(workspace string, names ...string) (result error) {
	const directory = ".shelltest-name-probe"
	defer func() {
		if err := removeWorkspaceDirectory(workspace, directory); err != nil && !errors.Is(err, os.ErrNotExist) {
			failure := helperNameError{
				operation: removeNameProbeDirectory,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	for _, name := range names {
		relative := filepath.Join(directory, name)
		source := strings.NewReader("")
		if err := createWorkspaceFile(workspace, relative, source); err != nil {
			failure := &helperNameError{
				operation: probeHelperName,
				name:      name,
				cause:     err,
			}
			return failure
		}
		if err := removeWorkspaceFile(workspace, relative); err != nil {
			failure := &helperNameError{
				operation: removeHelperNameProbe,
				name:      name,
				cause:     err,
			}
			return failure
		}
	}
	return nil
}

var errInvalidActivationValue = errors.New("shelltest: invalid completion activation value")

type generationError struct {
	cause error
}

func (e *generationError) Error() string {
	return failureText("production completion generation", "", e.cause)
}

func (e *generationError) Unwrap() error { return e.cause }

type generationObservationError struct {
	cause error
}

func (e *generationObservationError) Error() string {
	return failureText(generationObservationSubject, "", e.cause)
}

func (e *generationObservationError) Unwrap() error { return e.cause }

type generationCountError struct {
	calls int
}

func (e *generationCountError) Error() string {
	count := strconv.Itoa(e.calls)
	detail := "provider invocation count=" + count
	return failureText(generationObservationSubject, detail, nil)
}

type generationTargetError struct {
	observed string
	expected string
}

func (e *generationTargetError) Error() string {
	detail := strconv.Quote(e.observed)
	if e.expected != "" {
		expected := strconv.Quote(e.expected)
		detail += " != " + expected
	}
	return failureText("observed completion generation target mismatch", detail, nil)
}

type activationEnvironmentError struct {
	name string
}

func (e *activationEnvironmentError) Error() string {
	detail := strconv.Quote(e.name)
	return failureText("invalid completion activation environment", detail, nil)
}

type helperNameOperation string

const (
	invalidHelperName        helperNameOperation = "application command name cannot be materialized"
	invalidWindowsHelperName helperNameOperation = "application command name cannot be materialized on Windows"
	removeNameProbeDirectory helperNameOperation = "remove framework name probe directory"
	probeHelperName          helperNameOperation = "probe application helper name"
	removeHelperNameProbe    helperNameOperation = "remove application helper name probe"
)

type helperNameError struct {
	operation helperNameOperation
	name      string
	cause     error
}

func (e helperNameError) Error() string {
	var detail string
	if e.operation != removeNameProbeDirectory {
		detail = strconv.Quote(e.name)
	}
	return failureText(string(e.operation), detail, e.cause)
}

func (e helperNameError) Unwrap() error { return e.cause }
