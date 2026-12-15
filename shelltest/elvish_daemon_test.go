package shelltest_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// elvishDaemon owns the actual daemon of one managed shell invocation.
// These releases normally start a detached daemon on a shared socket. The
// fixture waits for its native result; the editor uses the private socket.
func elvishDaemon(t *testing.T, executable string) (string, string) {
	t.Helper()
	const (
		daemonAllowance   = 5 * time.Second
		readinessInterval = 10 * time.Millisecond
	)
	// Use a short absolute path: the Unix socket has a native length limit.
	directory, err := os.MkdirTemp("", "cm-elvish-") //nolint:usetesting // The full test name can exceed the native Unix socket path limit.
	if err != nil {
		t.Fatal(err)
	}
	removeDirectory := func() {
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(removeDirectory)
	socket := filepath.Join(directory, "socket")
	database := filepath.Join(directory, "db")
	log := filepath.Join(directory, "log")
	cmd := exec.Command(executable, "-daemon", "-sock", socket, "-db", database, "-logprefix", log) //nolint:gosec,noctx // The selected managed fixture owns the daemon and its actual wait.
	environment := os.Environ()
	environment = append(environment, "HOME="+directory)
	cmd.Env = environment
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var exit error
	wait := func() {
		exit = cmd.Wait()
		close(done)
	}
	go wait()
	settle := func() {
		timer := time.NewTimer(daemonAllowance)
		defer timer.Stop()
		select {
		case <-done:
			if exit != nil {
				t.Errorf("managed Elvish daemon exit: %v", exit)
			}
		case <-timer.C:
			t.Error("managed Elvish daemon did not exit after the editor closed")
			if err := cmd.Process.Kill(); err != nil {
				if !errors.Is(err, os.ErrProcessDone) {
					t.Error(err)
				}
			}
			<-done
		}
	}
	t.Cleanup(settle)
	timer := time.NewTimer(daemonAllowance)
	defer timer.Stop()
	ticker := time.NewTicker(readinessInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			t.Fatalf("managed Elvish daemon exited before readiness: %v", exit)
		case <-timer.C:
			t.Fatal("managed Elvish daemon socket did not become ready")
		case <-ticker.C:
			info, err := os.Lstat(socket)
			if err != nil {
				continue
			}
			mode := info.Mode()
			if mode&os.ModeSocket != 0 {
				return socket, database
			}
		}
	}
}
