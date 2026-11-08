//go:build linux

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestProcessResponseFileBoundedNonregularStream(t *testing.T) {
	t.Parallel()
	pipe := filepath.Join(t.TempDir(), "response.pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	writer := make(chan error, 1)
	go func() {
		// #nosec G304 -- the FIFO is a private test fixture under t.TempDir.
		// #nosec G304 -- the named pipe is created under this test's private temporary directory.
		file, err := os.OpenFile(pipe, os.O_WRONLY, 0)
		if err != nil {
			writer <- err
			return
		}
		_, err = file.WriteString("12345")
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		writer <- err
	}()
	load := responseFileLoad(ResponseFileAccess{Load: func(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
		return processResponseFileLoadBounded(ctx, request, 4)
	}}, 4)
	_, err := load(context.Background(), pipe, "")
	if !errors.Is(err, errResponseFileSourceBytesExceeded) {
		t.Fatalf("nonregular stream read=%v, want bounded overrun", err)
	}
	if err := <-writer; err != nil {
		t.Fatal(err)
	}
}

func TestProcessResponseFileTotalSourcePositiveBoundedNonregularStream(t *testing.T) {
	t.Parallel()
	pipe := filepath.Join(t.TempDir(), "total-response.pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	writer := make(chan error, 1)
	go func() {
		// #nosec G304 -- the named pipe is created under this test's private temporary directory.
		file, err := os.OpenFile(pipe, os.O_WRONLY, 0)
		if err != nil {
			writer <- err
			return
		}
		_, err = file.WriteString("12345")
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		writer <- err
	}()
	limits := ResponseFileLimits{TotalSourceBytes: 4}
	session, err := prepareResponseFileSession(limits)
	if err != nil {
		t.Fatal(err)
	}
	load := responseFileLoad(ResponseFileAccess{Load: func(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
		return processResponseFileLoadBounded(ctx, request, responseFileAcquisitionLimit(limits))
	}}, responseFileAcquisitionLimit(limits))
	_, err = session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: pipe}, nil)
	var failure *responseFileError
	if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != "total-source-bytes" || session.includeCount != 0 {
		t.Fatalf("error=%v session=%+v", err, session)
	}
	if err := <-writer; err != nil {
		t.Fatal(err)
	}
}
