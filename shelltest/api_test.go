package shelltest_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestExportedSurfaceIsExact(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	exports := make(map[string]struct{})
	methods := make(map[string][]string)
	fields := make(map[string][]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Clean(name)
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			switch value := declaration.(type) {
			case *ast.GenDecl:
				for _, spec := range value.Specs {
					typeSpec, ok := spec.(*ast.TypeSpec)
					if !ok || !typeSpec.Name.IsExported() {
						continue
					}
					exports[typeSpec.Name.Name] = struct{}{}
					if structure, ok := typeSpec.Type.(*ast.StructType); ok {
						for _, field := range structure.Fields.List {
							for _, name := range field.Names {
								if name.IsExported() {
									fields[typeSpec.Name.Name] = append(fields[typeSpec.Name.Name], name.Name)
								}
							}
						}
					}
				}
			case *ast.FuncDecl:
				if !value.Name.IsExported() {
					continue
				}
				if value.Recv == nil {
					exports[value.Name.Name] = struct{}{}
					continue
				}
				receiver := receiverName(value.Recv.List[0].Type)
				if ast.IsExported(receiver) {
					methods[receiver] = append(methods[receiver], value.Name.Name)
				}
			}
		}
	}
	keys := maps.Keys(exports)
	gotExports := slices.Sorted(keys)
	wantExports := []string{
		"Complete", "CompleteForGenerationTarget", "Input", "InterpretFunc", "Observation",
		"PrepareFunc", "Runtime", "RuntimeVersionParser", "Setup", "Target",
	}
	if !slices.Equal(gotExports, wantExports) {
		t.Fatalf("exported declarations = %#v, want %#v", gotExports, wantExports)
	}
	wantFields := map[string][]string{
		"Runtime": {"Executable", "ParseVersion", "VersionArgs"},
		"Target":  {"Interpret", "Prepare", "Provider", "Runtime"},
		"Input":   {"AfterCursor", "BeforeCursor"},
	}
	for name := range fields {
		slices.Sort(fields[name])
	}
	for name := range wantFields {
		slices.Sort(wantFields[name])
	}
	if !equalStringSliceMaps(fields, wantFields) {
		t.Fatalf("exported fields = %#v, want %#v", fields, wantFields)
	}
	for name := range methods {
		slices.Sort(methods[name])
	}
	wantMethods := map[string][]string{
		"Observation": {"EditorInput", "ScreenLines", "Version"},
		"Setup":       {"Args", "CompletionBoundary", "Env", "Executable", "File", "IntegrationFile", "Version"},
	}
	for name := range wantMethods {
		slices.Sort(wantMethods[name])
	}
	if !equalStringSliceMaps(methods, wantMethods) {
		t.Fatalf("exported methods = %#v, want %#v", methods, wantMethods)
	}
}

func equalStringSliceMaps(left, right map[string][]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, leftValues := range left {
		rightValues, ok := right[key]
		if !ok || !slices.Equal(leftValues, rightValues) {
			return false
		}
	}
	return true
}

func receiverName(expr ast.Expr) string {
	switch value := expr.(type) {
	case *ast.Ident:
		return value.Name
	case *ast.StarExpr:
		return receiverName(value.X)
	case *ast.IndexExpr:
		return receiverName(value.X)
	case *ast.IndexListExpr:
		return receiverName(value.X)
	default:
		return ""
	}
}

func TestExportedSignaturesMatchAcceptedGrammar(t *testing.T) {
	t.Parallel()
	var _ shelltest.RuntimeVersionParser = func(string) (string, error) { return "", nil }
	var _ shelltest.PrepareFunc = func(shelltest.Setup) error { return nil }
	var _ shelltest.InterpretFunc[int] = func(shelltest.Observation) (int, error) { return 0, nil }
	requireSignature[func(testing.TB, cli.Application, shelltest.Target[int], shelltest.Input) int](shelltest.Complete[int])
	requireSignature[func(testing.TB, cli.Application, shelltest.Target[int], string, shelltest.Input) int](shelltest.CompleteForGenerationTarget[int])
	requireSignature[func(shelltest.Setup) string](shelltest.Setup.Executable)
	requireSignature[func(shelltest.Setup) string](shelltest.Setup.Version)
	requireSignature[func(shelltest.Setup, string) string](shelltest.Setup.IntegrationFile)
	requireSignature[func(shelltest.Setup, string) string](shelltest.Setup.CompletionBoundary)
	requireSignature[func(shelltest.Setup, string, string) string](shelltest.Setup.File)
	requireSignature[func(shelltest.Setup, string, string)](shelltest.Setup.Env)
	requireSignature[func(shelltest.Setup, ...string)](shelltest.Setup.Args)
	requireSignature[func(shelltest.Observation) string](shelltest.Observation.Version)
	requireSignature[func(shelltest.Observation) (shelltest.Input, bool)](shelltest.Observation.EditorInput)
	requireSignature[func(shelltest.Observation) []string](shelltest.Observation.ScreenLines)

	_ = shelltest.Runtime{
		Executable:   "runtime",
		VersionArgs:  []string{"--version"},
		ParseVersion: func(string) (string, error) { return "1", nil },
	}
	_ = shelltest.Target[int]{
		Provider:  cli.Shell.Bash,
		Runtime:   shelltest.Runtime{},
		Prepare:   nil,
		Interpret: nil,
	}
	_ = shelltest.Input{
		BeforeCursor: "before",
		AfterCursor:  "after",
	}
}

func requireSignature[T any](_ T) {}
