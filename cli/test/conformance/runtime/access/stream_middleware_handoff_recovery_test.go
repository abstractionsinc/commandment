package conformance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSelectedPathExecutionAccessStreamsAndMiddlewareResultHandoff(t *testing.T) {
	t.Parallel()
	type facilities struct {
		Stdin     io.Reader
		Stdout    io.Writer
		Stderr    io.Writer
		Selection cli.CommandSelection
	}
	type rootConfig struct{ facilities }
	type childConfig struct{ facilities }
	var order []string
	var parent, child *facilities
	downstream := errors.New("handler failure")
	outer := errors.New("child middleware failure")
	stdin := strings.NewReader("input")
	stdout, stderr := &strings.Builder{}, &strings.Builder{}
	check := func(at string, f *facilities) {
		t.Helper()
		if f.Stdin != stdin || f.Stdout != stdout || f.Stderr != stderr {
			t.Errorf("%s stream identities = (%p, %p, %p), want supplied handles", at, f.Stdin, f.Stdout, f.Stderr)
		}
	}
	declare := func(root *cli.CommandBuilder[rootConfig]) {
		root.Access.Stdin(&root.Config.Stdin)
		root.Access.Stdout(&root.Config.Stdout)
		root.Access.Stderr(&root.Config.Stderr)
		root.Access.CommandSelection(&root.Config.Selection)
		root.Subcommands.Command(cli.Command[childConfig]{
			Name: "child",
			Declare: func(c *cli.CommandBuilder[childConfig]) {
				c.Access.Stdin(&c.Config.Stdin)
				c.Access.Stdout(&c.Config.Stdout)
				c.Access.Stderr(&c.Config.Stderr)
				c.Access.CommandSelection(&c.Config.Selection)
			},
			Middleware: []cli.Middleware[childConfig]{func(ctx context.Context, c *childConfig, next cli.MiddlewareNext) error {
				order = append(order, "child-enter")
				child = &c.facilities
				check("child middleware", child)
				err := next(ctx)
				if !errors.Is(err, downstream) {
					t.Errorf("child continuation error = %v, want handler failure", err)
				}
				order = append(order, "child-exit")
				return outer // must not erase the separately admitted handler error
			}},
			Run: func(_ context.Context, c *childConfig) error {
				order = append(order, "child-handler")
				if child != &c.facilities {
					t.Error("child middleware and handler received different config instances")
				}
				check("child handler", &c.facilities)
				return downstream
			},
		})
		root.Subcommands.Command(cli.Command[struct{}]{
			Name: "other",
			Run: func(context.Context, *struct{}) error {
				t.Error("unselected sibling handler executed")
				return nil
			},
		})
	}
	definition := cli.Definition[rootConfig]{
		Name:    "tool",
		Declare: declare,
		Middleware: []cli.Middleware[rootConfig]{func(ctx context.Context, c *rootConfig, next cli.MiddlewareNext) error {
			order = append(order, "root-enter")
			parent = &c.facilities
			check("root middleware", parent)
			err := next(ctx)
			if !errors.Is(err, downstream) || !errors.Is(err, outer) {
				t.Errorf("root continuation dropped downstream/middleware causes: %v", err)
			}
			order = append(order, "root-exit")
			return err
		}},
	}
	app := clitest.Compile(t, definition)
	if _, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"child"}}); err != nil {
		t.Fatalf("Inspect must not execute middleware: %v", err)
	}
	if len(order) != 0 || parent != nil || child != nil {
		t.Fatalf("Inspect entered application execution: order=%q parent=%p child=%p", order, parent, child)
	}
	request := cli.RunRequest{
		Args: []string{"child"}, Stdin: stdin, Stdout: stdout, Stderr: stderr,
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, downstream) || !errors.Is(err, outer) {
		t.Fatalf("Run error = %v, want both admitted handler and divergent middleware causes", err)
	}
	if want := []string{"root-enter", "child-enter", "child-handler", "child-exit", "root-exit"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("middleware enter/exit/handler order = %#v, want %#v", order, want)
	}
	if parent == nil || child == nil || parent == child {
		t.Fatalf("selected path must have distinct live configuration instances: root=%p child=%p", parent, child)
	}
	if !reflect.DeepEqual(parent.Selection.Path, child.Selection.Path) || len(child.Selection.Path) != 2 ||
		child.Selection.Path[0] != child.Selection.Root || child.Selection.Path[1] != child.Selection.Selected ||
		child.Selection.Path[0] == child.Selection.Path[1] {
		t.Fatalf("root/child selected-path Access = root %#v child %#v", parent.Selection, child.Selection)
	}
}

func TestCommandMiddlewareNestsCanonicalSelectionForAliasAndDefault(t *testing.T) {
	t.Parallel()
	type config struct{}
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "explicit", args: []string{"child"}},
		{name: "alias", args: []string{"c"}},
		{name: "default", args: nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var order []string
			definition := cli.Definition[config]{
				Name: "middleware-order",
				Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
					order = append(order, "root-enter")
					err := next(ctx)
					order = append(order, "root-exit")
					return err
				}},
				Declare: func(root *cli.CommandBuilder[config]) {
					declaration := root.Subcommands.Command(cli.Command[config]{
						Name:    "child",
						Aliases: []cli.CommandAlias{{Name: "c"}},
						Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
							order = append(order, "child-enter")
							err := next(ctx)
							order = append(order, "child-exit")
							return err
						}},
						Run: func(context.Context, *config) error {
							order = append(order, "handler")
							return nil
						},
					})
					declaration.Default()
				},
			}
			app := clitest.Compile(t, definition)
			if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
				t.Fatalf("Run(%v) error = %v", test.args, err)
			}
			want := []string{"root-enter", "child-enter", "handler", "child-exit", "root-exit"}
			if fmt.Sprint(order) != fmt.Sprint(want) {
				t.Fatalf("middleware order = %v, want %v", order, want)
			}
		})
	}
}
