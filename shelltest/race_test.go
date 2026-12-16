//go:build race

package shelltest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// The root test process owns the detector reports of its descendants. An
// expected operation failure can otherwise conceal a real child data race.
// Copied helpers can exit during package initialization, before TestMain.
func runPackageTests(m *testing.M) int {
	return runWithChildRaceReports(m)
}

func runWithChildRaceReports(m *testing.M) int {
	directoryValue := os.TempDir()
	parent, err := filepath.Abs(directoryValue)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	directory, err := os.MkdirTemp(parent, "shelltest-race-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(directory) }()
	// Descendants inherit a private detector-only destination and a distinct
	// immediate detector exit, not an expected operation-failure status.
	// The already-started root has its own actual testing race outcome.
	// Exact replacement-environment helper tests retain their own environment.
	existing := os.Getenv("GORACE")
	path := filepath.Join(directory, "report")
	destination := filepath.ToSlash(path)
	options := existing + fmt.Sprintf(" halt_on_error=1 exitcode=66 log_path=%q", destination)
	if err := os.Setenv("GORACE", options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	status := m.Run()
	if !checkChildRaceReports(directory) {
		return 1
	}
	return status
}

func checkChildRaceReports(directory string) bool {
	return childRaceReportsClean(directory, os.Stderr)
}

func selectedRaceBuildEnv() []string {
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

func selectedRaceHostEnv() []string {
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

// A clean destination is the only successful report classification. In
// particular, an actual detector report does not become clean when delivery
// retains only a prefix, or creates an empty artifact.
func TestDescendantRaceReportCollection(t *testing.T) {
	t.Parallel()
	t.Run("actual-detector", func(t *testing.T) {
		t.Parallel()
		buildCtx, buildCancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer buildCancel()
		binaryName := "racewriter"
		if runtime.GOOS == "windows" {
			binaryName += ".exe"
		}
		executable := filepath.Join(t.TempDir(), binaryName)
		// #nosec G204 G702 -- Build the fixed package-local racewriter fixture with the local Go toolchain.
		buildCmd := exec.CommandContext(buildCtx, "go", "build", "-race", "-o", executable, "./testdata/racewriter")
		buildCmd.Env = selectedRaceBuildEnv()
		if output, err := buildCmd.CombinedOutput(); err != nil {
			t.Fatalf("build racewriter: %v, context %v, output %s", err, buildCtx.Err(), output)
		}

		directory := t.TempDir()
		parent := t.Context()
		ctx, cancel := context.WithTimeout(parent, 20*time.Second)
		defer cancel()
		cmd := exec.Command(executable) //nolint:gosec,noctx // The independent capture owns cancellation.
		reportPath := filepath.Join(directory, "report")
		hostEnv := selectedRaceHostEnv()
		cmd.Env = append(hostEnv, "GORACE=halt_on_error=1 exitcode=66 log_path="+filepath.ToSlash(reportPath))
		result := captureBoundedOutput(ctx, cmd, time.Second)
		status, ok := errors.AsType[*exec.ExitError](result.exit)
		if !ok || status.ExitCode() != 66 || result.transport != nil {
			t.Fatalf("actual detector exit: %v, transport=%v, output=%q", result.exit, result.transport, result.output)
		}
		entries, err := os.ReadDir(directory)
		if err != nil || len(entries) != 1 {
			t.Fatalf("actual detector artifacts: %v %v", entries, err)
		}
		nameValue := entries[0].Name()
		path := filepath.Join(directory, nameValue)
		data, err := os.ReadFile(path) //nolint:gosec // Test-owned actual detector artifact.
		if err != nil || !bytes.Contains(data, []byte("WARNING: DATA RACE")) {
			t.Fatalf("actual detector report absent: %v %q", err, data)
		}
		if childRaceReportsClean(directory, io.Discard) {
			t.Fatal("actual detector report accepted")
		}
		for _, length := range []int64{8, 0} {
			if err := os.Truncate(path, length); err != nil {
				t.Fatal(err)
			}
			if childRaceReportsClean(directory, io.Discard) {
				t.Fatalf("incomplete actual detector report accepted: %d bytes", length)
			}
		}
	})
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{
			name: "clean",
		},
		{
			name: "empty",
			data: []byte{},
		},
		{
			name: "partial",
			data: []byte("WARNING: DATA RA"),
		},
		{
			name: "full",
			data: []byte("WARNING: DATA RACE\n"),
		},
		{
			name: "unknown",
			data: []byte("unknown detector output"),
		},
		{
			name: "oversized",
			data: make([]byte, 128<<10),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			if tc.data != nil {
				firstReportPath := filepath.Join(directory, "report.1")
				if err := os.WriteFile(firstReportPath, tc.data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if clean := childRaceReportsClean(directory, io.Discard); clean != (tc.data == nil) {
				t.Fatalf("detector evidence classified as clean=%t", clean)
			}
		})
	}
	t.Run("nonregular", func(t *testing.T) {
		t.Parallel()
		directory := t.TempDir()
		removedReportPath := filepath.Join(directory, "report.1")
		if err := os.Mkdir(removedReportPath, 0o700); err != nil {
			t.Fatal(err)
		}
		if childRaceReportsClean(directory, io.Discard) {
			t.Fatal("nonregular detector artifact accepted")
		}
	})
	t.Run("missing-destination", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		missingPath := filepath.Join(dir, "missing")
		if childRaceReportsClean(missingPath, io.Discard) {
			t.Fatal("missing detector destination accepted")
		}
	})
}

// The private directory is reserved exclusively for detector artifacts. A
// readable prefix, empty report, unexpected entry or failed read is not clean
// evidence. No report grammar can make such an artifact a successful run.
// Native owners must settle relevant producers before this final scan.
func childRaceReportsClean(directory string, diagnostics io.Writer) bool {
	root, err := os.Open(directory) //nolint:gosec // The race-test process owns this directory.
	if err != nil {
		_, _ = fmt.Fprintln(diagnostics, err)
		return false
	}
	// Only the first artifact is needed to reject the descendant detector result. Bound both
	// enumeration and diagnostic retention; do not follow a nonregular entry.
	entries, readErr := root.ReadDir(1)
	closeErr := root.Close()
	if len(entries) == 0 && errors.Is(readErr, io.EOF) && closeErr == nil {
		return true
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) || closeErr != nil {
		failure := errors.Join(readErr, closeErr)
		_, _ = fmt.Fprintln(diagnostics, failure)
	}
	for _, entry := range entries {
		nameValue := entry.Name()
		_, _ = fmt.Fprintf(diagnostics, "shelltest descendant detector artifact %s:\n", nameValue)
		info, err := entry.Info()
		if err != nil {
			_, _ = fmt.Fprintf(diagnostics, "unreadable or nonregular detector artifact: %v\n", err)
			continue
		}
		mode := info.Mode()
		if !mode.IsRegular() {
			_, _ = fmt.Fprintf(diagnostics, "unreadable or nonregular detector artifact: %v\n", err)
			continue
		}
		name := entry.Name()
		path := filepath.Join(directory, name)
		file, err := os.Open(path) //nolint:gosec // Private detector destination, after producer settlement.
		if err != nil {
			_, _ = fmt.Fprintln(diagnostics, err)
			continue
		}
		const diagnosticLimit = 64 << 10
		reader := io.LimitReader(file, diagnosticLimit+1)
		data, readErr := io.ReadAll(reader)
		if len(data) > diagnosticLimit {
			data = data[:diagnosticLimit]
			_, _ = fmt.Fprintln(diagnostics, "detector diagnostic truncated")
		}
		_, _ = fmt.Fprintf(diagnostics, "%s\n", data)
		closeErr := file.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			_, _ = fmt.Fprintln(diagnostics, err)
		}
	}
	return false
}
