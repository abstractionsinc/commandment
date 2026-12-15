//go:build linux

package conformance

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

func inspectFIFOResponseLimit(t *testing.T, limits cli.ResponseFileLimits, reason string) {
	t.Helper()
	pipe := filepath.Join(t.TempDir(), "response.pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		// #nosec G304 -- This FIFO is created under the test's private directory.
		fd, err := os.OpenFile(pipe, os.O_WRONLY, 0)
		if err != nil {
			written <- err
			return
		}
		_, err = fd.WriteString("12345")
		if closeErr := fd.Close(); err == nil {
			err = closeErr
		}
		written <- err
	}()
	app := responseFileSequenceApp(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	request := cli.InspectionRequest{Args: []string{"@" + pipe}, Limits: cli.AnalysisLimits{
		ResponseFiles: limits,
	}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, req cli.ResponseFileRequest) (cli.ResponseFile, error) {
		// A host-loader reading a real non-regular stream delivers the complete
		// snapshot; the public analysis boundary still enforces the selected
		// positive quota before admitting any input tokens.
		// #nosec G304 -- req.Path is the private FIFO fixture.
		fd, openErr := os.Open(req.Path)
		if openErr != nil {
			return cli.ResponseFile{}, fmt.Errorf("open response FIFO: %w", openErr)
		}
		body, readErr := io.ReadAll(fd)
		if closeErr := fd.Close(); readErr == nil {
			readErr = closeErr
		}
		if readErr != nil {
			return cli.ResponseFile{}, readErr
		}
		return cli.ResponseFile{
			Key:     req.Path,
			Content: body,
		}, nil
	}}}
	_, err := app.Inspect(ctx, request)
	requireResponseLimitReason(t, err, reason)
	select {
	case err := <-written:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("FIFO host did not finish writing")
	}
}

func TestProcessResponseFileBoundedNonregularStream(t *testing.T) {
	t.Parallel()
	inspectFIFOResponseLimit(t, cli.ResponseFileLimits{
		SourceBytes: 4,
	}, "source-bytes")
}

func TestProcessResponseFileTotalSourcePositiveBoundedNonregularStream(t *testing.T) {
	t.Parallel()
	inspectFIFOResponseLimit(t, cli.ResponseFileLimits{
		TotalSourceBytes: 4,
	}, "total-source-bytes")
}
