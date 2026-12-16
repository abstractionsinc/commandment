package clitest_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

func isCommandmentPrivateImport(importPath string) bool {
	return strings.HasPrefix(importPath, "github.com/abstractionsinc/commandment/cli/internal/")
}

func TestCommandmentPrivateImportGuardrailTracksLivePrivateNamespace(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		importPath string
		private    bool
	}{
		{
			name:       "live private application",
			importPath: "github.com/abstractionsinc/commandment/cli/internal/application",
			private:    true,
		},
		{
			name:       "live private invocation",
			importPath: "github.com/abstractionsinc/commandment/cli/internal/invocation",
			private:    true,
		},
		{
			name:       "public cli",
			importPath: "github.com/abstractionsinc/commandment/cli",
			private:    false,
		},
		{
			name:       "public clitest",
			importPath: "github.com/abstractionsinc/commandment/clitest",
			private:    false,
		},
		{
			name:       "retired root internal namespace",
			importPath: "github.com/abstractionsinc/commandment/internal/application",
			private:    false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := isCommandmentPrivateImport(test.importPath); got != test.private {
				t.Fatalf("isCommandmentPrivateImport(%q) = %t, want %t", test.importPath, got, test.private)
			}
		})
	}
}

func TestProductionClitestImportsNoCommandmentInternalPackages(t *testing.T) {
	t.Parallel()
	entries, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range entries {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			if isCommandmentPrivateImport(importPath) {
				t.Fatalf("production clitest file %s imports private authority %s", path, importPath)
			}
		}
	}
}
