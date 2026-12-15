package cli

import (
	"io"
	"os"

	"golang.org/x/term"
)

// Description contains short and long presentation text for an application, command, flag, action
// entry, or other authoring subject.
type Description struct {
	Short string

	Long string
}

// Example describes one consumer-facing command-line example and its optional explanatory text.
type Example struct {
	Description string
	CommandLine string
}

// presentation is declaration-owned immutable source presentation. Hidden is
// policy metadata; examples remain opaque strings rather than executable input.
type presentation struct {
	description Description
	examples    []Example
	hidden      bool
}

func snapshotPresentation(description Description, examples []Example, hidden bool) presentation {
	snapshot := presentation{
		description: description,
		examples:    append([]Example(nil), examples...),
		hidden:      hidden,
	}
	return snapshot
}

func (p presentation) snapshot() presentation {
	p.examples = append([]Example(nil), p.examples...)
	return p
}

func (p presentation) Examples() []Example {
	return append([]Example(nil), p.examples...)
}

const (
	fallbackWidth        = 80
	maximumTerminalWidth = 120
)

type spanRole uint8

const (
	spanOrdinary spanRole = iota
	spanHeading
	spanError
	spanWarning
	spanLiteral
)

type presentationSpan struct {
	Text string
	Role spanRole
}

type presentationEntry struct {
	Label       string
	Description string
	Lists       []presentationList
}

type presentationList struct {
	Label string
	Items []string
}

// Each rendered block has one shape-specific payload; only renderer operations
// interpret the private IR. The same ordered document is preserved.
type (
	blockPayload         interface{ isBlockPayload() }
	paragraphBlock       struct{ Spans []presentationSpan }
	sectionBlock         struct{ Title string }
	usageLinesBlock      struct{ Lines []string }
	entryListBlock       struct{ Entries []presentationEntry }
	diagnosticGroupBlock struct {
		Title string
		Items []string
	}
	hintBlock        struct{ Spans []presentationSpan }
	literalLineBlock struct{ Lines []string }
)

func (paragraphBlock) isBlockPayload()       {}
func (sectionBlock) isBlockPayload()         {}
func (usageLinesBlock) isBlockPayload()      {}
func (entryListBlock) isBlockPayload()       {}
func (diagnosticGroupBlock) isBlockPayload() {}
func (hintBlock) isBlockPayload()            {}
func (literalLineBlock) isBlockPayload()     {}

type document struct {
	Blocks []blockPayload
}

// TextFormat is the effective, writer-independent layout and styling input
// for one Help rendering invocation. Direct positive widths are not terminal-capped.
type TextFormat struct {
	Width int
	ANSI  bool
}

// A plain, nonterminal publication uses the same stable fallback width.
func textFormatForWriter(writer io.Writer) TextFormat {
	format := TextFormat{
		Width: fallbackWidth,
	}
	fdw, ok := writer.(interface{ Fd() uintptr })
	if !ok {
		return format
	}
	descriptor := fdw.Fd()
	fd := int(descriptor)
	if !term.IsTerminal(fd) {
		return format
	}
	width, _, err := term.GetSize(fd)
	if err != nil || width <= 0 {
		return format
	}
	format.Width = min(width, maximumTerminalWidth)
	format.ANSI = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	return format
}

func effectiveTextFormat(format TextFormat) TextFormat {
	if format.Width <= 0 {
		format.Width = fallbackWidth
	}
	return format
}
