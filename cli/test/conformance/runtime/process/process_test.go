package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/cli/test/conformance/runtime/process/testdata/processspec"
	"github.com/abstractionsinc/commandment/clitest"
)

func selectedProcessBuildEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"GOCACHE",
		"GOMODCACHE",
		"GOPATH",
		"GOROOT",
		"GOTOOLCHAIN",
		"GOENV",
		"TMPDIR",
		"TMP",
		"TEMP",
		"CC",
		"CXX",
		"CGO_ENABLED",
		"GOOS",
		"GOARCH",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
		"PATHEXT",
	}
	env := make([]string, 0, len(keys)+2)
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	env = append(env, "GOWORK=off", "GOPROXY=off")
	return env
}

func selectedProcessHostEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"TMPDIR",
		"TMP",
		"TEMP",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
	}
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func buildProcessFixture(t testing.TB, target, name string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	binaryName := name
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	executable := filepath.Join(t.TempDir(), binaryName)
	// #nosec G204 G702 -- Build a fixed package-local fixture command with the local Go toolchain.
	command := exec.CommandContext(ctx, "go", "build", "-o", executable, target)
	command.Env = selectedProcessBuildEnv()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build %s: %v, context %v, output %s", target, err, ctx.Err(), output)
	}
	return executable
}

func runProcessHost(t testing.TB, executable, dir string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// #nosec G204 G702 -- Execute only the test-built fixture binary with controlled scenario arguments.
	command := exec.CommandContext(ctx, executable, args...)
	if dir != "" {
		command.Dir = dir
	}
	command.Env = selectedProcessHostEnv()
	command.WaitDelay = time.Second
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("processhost %v failed: %v, context %v, stderr %s", args, err, ctx.Err(), stderr.String())
	}
	return stdout.Bytes()
}

func TestProcessResponseFileAccessPreservesProcessContract(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	dir := t.TempDir()
	childDir := filepath.Join(dir, "nested")
	if err := os.Mkdir(childDir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(childDir, "args.txt")
	if err := os.WriteFile(path, []byte("--flag value"), 0o600); err != nil {
		t.Fatal(err)
	}
	data := runProcessHost(t, executable, dir, "response-file")
	var flag string
	if err := json.Unmarshal(data, &flag); err != nil {
		t.Fatalf("decode response-file flag: %v", err)
	}
	if flag != "value" {
		t.Fatalf("response-file flag %q, want value", flag)
	}
}

func TestRunFromProcessReturnsOrdinaryExecutionFailure(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, "", "execution-failure")
	var got struct {
		HasError        bool   `json:"has_error"`
		MatchesSentinel bool   `json:"matches_sentinel"`
		ErrorText       string `json:"error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode execution-failure fact: %v", err)
	}
	if !got.HasError || !got.MatchesSentinel {
		t.Fatalf("RunFromProcess() has_error=%t matches_sentinel=%t error=%q, want ordinary execution cause", got.HasError, got.MatchesSentinel, got.ErrorText)
	}
}

func TestRunFromProcessSuppliesCurrentWorkingDirectory(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	dir := t.TempDir()
	data := runProcessHost(t, executable, dir, "cwd")
	var got struct {
		InitialCWD  string `json:"initial_cwd"`
		ObservedCWD string `json:"observed_cwd"`
		HasError    bool   `json:"has_error"`
		ErrorText   string `json:"error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode cwd fact: %v", err)
	}
	if got.HasError {
		t.Fatalf("RunFromProcess() error = %s", got.ErrorText)
	}
	if got.ObservedCWD != got.InitialCWD {
		t.Fatalf("working directory = %q, want accepted snapshot %q", got.ObservedCWD, got.InitialCWD)
	}
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	resolvedObserved, err := filepath.EvalSymlinks(got.ObservedCWD)
	if err != nil {
		t.Fatalf("resolve observed cwd: %v", err)
	}
	if resolvedObserved != resolvedDir {
		t.Fatalf("resolved working directory = %q, want %q", resolvedObserved, resolvedDir)
	}
}

func TestRunFromProcessRejectsUnavailableHostWorkingDirectory(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	tempRoot := t.TempDir()
	data := runProcessHost(t, executable, "", "unavailable-cwd", tempRoot)
	var got struct {
		Removed       bool   `json:"removed"`
		RemoveError   string `json:"remove_error"`
		HandlerCalled bool   `json:"handler_called"`
		HasError      bool   `json:"has_error"`
		IsNotExist    bool   `json:"is_not_exist"`
		ErrorText     string `json:"error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode unavailable-cwd fact: %v", err)
	}
	if !got.Removed {
		t.Fatalf("host platform could not remove active working directory: %s", got.RemoveError)
	}
	if !got.HasError {
		t.Fatal("RunFromProcess() admitted an unavailable host working directory")
	}
	if got.HandlerCalled {
		t.Fatal("RunFromProcess() entered handler after working-directory capture failed")
	}
	if !got.IsNotExist {
		t.Fatalf("RunFromProcess() error = %s, want unavailable directory cause", got.ErrorText)
	}
	if !strings.Contains(got.ErrorText, "capture process working directory") {
		t.Fatalf("RunFromProcess() error = %s, want working-directory capture failure", got.ErrorText)
	}
}

func TestRunFromProcessSuppliesSignalIntegrationToSharedRunPipeline(t *testing.T) {
	t.Parallel()
	definition := processspec.SignalPipelineDefinition(nil)
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Exists())

	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, "", "signal-pipeline")
	var got struct {
		HandlerCalled bool   `json:"handler_called"`
		HasError      bool   `json:"has_error"`
		ErrorText     string `json:"error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode signal-pipeline fact: %v", err)
	}
	if got.HasError {
		t.Fatalf("RunFromProcess() error = %s", got.ErrorText)
	}
	if !got.HandlerCalled {
		t.Fatal("RunFromProcess() did not reach ordinary shared Run execution")
	}
}

func TestRunApplicationFromProcessPreservesProcessContract(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, "", "application-contract")
	var got struct {
		Calls     int    `json:"calls"`
		HasError  bool   `json:"has_error"`
		ErrorText string `json:"error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode application-contract fact: %v", err)
	}
	if got.HasError {
		t.Fatalf("RunFromProcess() error = %s", got.ErrorText)
	}
	if got.Calls != 1 {
		t.Fatalf("handler calls = %d, want 1", got.Calls)
	}
}

func TestProcessSignalSourceDescriptionSupportsSharedRunPlanner(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	cases := []string{"interrupt"}
	if runtime.GOOS != "windows" {
		cases = append(cases, "terminate", "shutdown")
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := runProcessHost(t, executable, "", "signal-planner", name)
			var got struct {
				HasError        bool     `json:"has_error"`
				ErrorText       string   `json:"error_text"`
				DiagnosticCodes []string `json:"diagnostic_codes"`
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("decode signal-planner fact: %v", err)
			}
			if len(got.DiagnosticCodes) != 0 {
				t.Fatalf("RunFromProcess() diagnostics = %v, want empty", got.DiagnosticCodes)
			}
			if got.HasError {
				t.Fatalf("RunFromProcess() error = %s", got.ErrorText)
			}
		})
	}
}

func TestProcessAdapterDoesNotPreexpandRejectedInput(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, t.TempDir(), "response-file-rejected")
	var got struct {
		DisabledHasError       bool     `json:"disabled_has_error"`
		DisabledErrorText      string   `json:"disabled_error_text"`
		DisabledLiteral        string   `json:"disabled_literal"`
		EnabledHasError        bool     `json:"enabled_has_error"`
		EnabledErrorText       string   `json:"enabled_error_text"`
		EnabledRuns            int      `json:"enabled_runs"`
		EnabledDiagnosticCodes []string `json:"enabled_diagnostic_codes"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode response-file-rejected fact: %v", err)
	}
	if got.DisabledHasError || got.DisabledLiteral != "@does-not-exist.txt" {
		t.Fatalf("disabled response expansion: has_error=%t error=%q literal=%q", got.DisabledHasError, got.DisabledErrorText, got.DisabledLiteral)
	}
	if !got.EnabledHasError || got.EnabledRuns != 0 {
		t.Fatalf("failed response-file input admitted handler: has_error=%t runs=%d error=%q", got.EnabledHasError, got.EnabledRuns, got.EnabledErrorText)
	}
	wantCode := string(cli.DiagnosticResponseFileLoadFailure)
	if !slices.Contains(got.EnabledDiagnosticCodes, wantCode) {
		t.Fatalf("diagnostics = %v, want %q", got.EnabledDiagnosticCodes, wantCode)
	}
}
