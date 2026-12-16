//go:build linux

package shelltest_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func responseFileApplication(t *testing.T) cli.Application {
	t.Helper()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "remote-root",
			})
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "scope",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.Subcommands.Command(cli.Command[struct{}]{
						Name: "remote-nested",
					})
				},
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func responseFileRequest(path string) string {
	return "records\nshell\tbash\t5.2\ninput\texact\t2\t1\t2\targument-bytes\nword\t0\t@" + path + "\texact\nword\t1\tre\texact\nend\n"
}

// Observe the framework's native descriptor through procfs, not a private
// loader method. No other reader or writer opens this path in this test.
func responseFileOpen(path string) (bool, error) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return false, fmt.Errorf("enumerate native descriptors: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		link := filepath.Join("/proc/self/fd", name)
		target, err := os.Readlink(link)
		if err == nil && target == path {
			return true, nil
		}
	}
	return false, nil
}

func awaitResponseFile(ctx context.Context, path string) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		opened, err := responseFileOpen(path)
		if err != nil || opened {
			return err
		}
		select {
		case <-ctx.Done():
			cause := context.Cause(ctx)
			return fmt.Errorf("await response file: %w", cause)
		case <-ticker.C:
		}
	}
}

func TestNativeRegularResponseFileResolution(t *testing.T) {
	t.Parallel()
	large := strings.Repeat(" ", 256*1024) + "@inner\n"
	for _, tc := range []struct{ name, content, want string }{
		{
			name:    "nested-regular",
			content: "@inner\n",
			want:    "remote-nested",
		},
		{
			name:    "large-regular",
			content: large,
			want:    "remote-nested",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "source")
			inner := filepath.Join(dir, "inner")
			if err := os.WriteFile(inner, []byte("scope\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			record := t.TempDir()
			request := responseFileRequest(path)
			requests := []string{request}
			target := wireTarget(t, requests, record)
			app := responseFileApplication(t)
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			shelltest.Complete(t, app, target, input)
			if out := wireResponse(t, record, 0); !strings.Contains(out, "item\t0\t"+tc.want+"\t") {
				t.Fatalf("response file semantics lost: %q", out)
			}
		})
	}
}

func TestNativeFIFOResponseFileResolution(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, content, want string }{
		{
			name:    "nested-fifo",
			content: "@inner\n",
			want:    "remote-nested",
		},
		{
			name:    "empty-fifo",
			content: "",
			want:    "remote-root",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "source")
			inner := filepath.Join(dir, "inner")
			if err := os.WriteFile(inner, []byte("scope\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := unix.Mkfifo(path, 0o600); err != nil {
				t.Fatal(err)
			}
			record := t.TempDir()
			request := responseFileRequest(path)
			requests := []string{request}
			target := wireTarget(t, requests, record)
			app := responseFileApplication(t)
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			parent := t.Context()
			ctx, cancel := context.WithTimeout(parent, 30*time.Second)
			done := make(chan error, 1)
			go func() {
				if err := awaitResponseFile(ctx, path); err != nil {
					done <- err
					return
				}
				fd, err := unix.Open(path, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
				if err != nil {
					done <- err
					return
				}
				file := os.NewFile(uintptr(fd), path)
				_, writeErr := file.WriteString(tc.content)
				closeErr := file.Close()
				done <- errors.Join(writeErr, closeErr)
			}()
			defer func() {
				cancel()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			shelltest.Complete(t, app, target, input)
			if out := wireResponse(t, record, 0); !strings.Contains(out, "item\t0\t"+tc.want+"\t") {
				t.Fatalf("response file semantics lost: %q", out)
			}
		})
	}
}
