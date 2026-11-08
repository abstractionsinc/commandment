package cli

import (
	"strings"
	"testing"

	"github.com/creack/pty"
)

func TestTextFormatForWriterReprobesTerminalAndHonorsStyleControls(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	plainFormat := TextFormat{
		Width: 80,
	}
	if got := textFormatForWriter(&strings.Builder{}); got != plainFormat {
		t.Fatalf("nonterminal format = %#v", got)
	}
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("PTY unavailable: %v", err)
	}
	t.Cleanup(func() {
		if err := slave.Close(); err != nil {
			t.Errorf("close PTY slave: %v", err)
		}
		if err := master.Close(); err != nil {
			t.Errorf("close PTY master: %v", err)
		}
	})
	if err := pty.Setsize(slave, &pty.Winsize{Cols: 200, Rows: 24}); err != nil {
		t.Skipf("cannot set PTY size: %v", err)
	}
	cappedFormat := TextFormat{
		Width: 120,
		ANSI:  true,
	}
	if got := textFormatForWriter(slave); got != cappedFormat {
		t.Fatalf("automatic width cap/style = %#v", got)
	}
	if err := pty.Setsize(slave, &pty.Winsize{Cols: 44, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if got := textFormatForWriter(slave); got.Width != 44 || !got.ANSI {
		t.Fatalf("reprobed terminal format = %#v", got)
	}
	t.Setenv("NO_COLOR", "1")
	if got := textFormatForWriter(slave); got.ANSI {
		t.Fatal("NO_COLOR did not disable framework-generated style")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if got := textFormatForWriter(slave); got.ANSI {
		t.Fatal("TERM=dumb did not disable framework-generated style")
	}
}

func TestDirectTextFormatIsNotCappedAndLiteralLinesRemainLiteral(t *testing.T) {
	t.Parallel()
	positive := TextFormat{
		Width: 200,
	}
	if got := effectiveTextFormat(positive); got.Width != 200 {
		t.Fatalf("positive direct width was terminal-capped: %#v", got)
	}
	for _, width := range []int{0, -1, -200} {
		direct := TextFormat{
			Width: width,
		}
		if got := effectiveTextFormat(direct); got.Width != 80 {
			t.Fatalf("invalid direct width %d normalized to %#v", width, got)
		}
	}
	line := strings.Repeat("literal ", 30)
	document := document{
		Blocks: []block{{
			payload: literalLineBlock{
				Lines: []string{line},
			},
		}},
	}
	narrow := TextFormat{
		Width: 12,
	}
	text, err := render(t.Context(), document, narrow)
	if err != nil || text != line+"\n" {
		t.Fatalf("literal line was wrapped: text=%q err=%v", text, err)
	}
}
