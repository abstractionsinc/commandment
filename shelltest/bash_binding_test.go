package shelltest_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func bashPresentation(t testing.TB) string {
	t.Helper()
	return bashBoundary(t, "-DSHELLTEST_PRESENTATION")
}

// Bash bind -x clears the visible edit. A native Readline callback preserves it.
func bashBoundary(t testing.TB, flags ...string) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("Bash boundary fixture requires a C compiler: ", err)
	}
	directory := t.TempDir()
	module := filepath.Join(directory, "boundary.so")
	source := "testdata/readline_boundary.c"
	args := []string{"-shared", "-fPIC", "-o", module, source}
	if runtime.GOOS == "darwin" {
		args = []string{"-bundle", "-undefined", "dynamic_lookup", "-o", module, source}
	}
	args = append(args, flags...)
	ctx := t.Context()
	command := exec.CommandContext(ctx, compiler, args...) //nolint:gosec // Compiler and arguments are test-owned.
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build Bash boundary fixture: %v\n%s", err, output)
	}
	path := shellQuote(module)
	return "bind -l >/dev/null\nenable -f " + path + " shelltest_boundary || exit 95\nshelltest_boundary || exit 96\n"
}
