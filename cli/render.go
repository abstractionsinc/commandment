package cli

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
)

const (
	blockIndentWidth             = 2
	c1ControlStart               = 0x80
	c1ControlEnd                 = 0x9f
	wideEntryWidth               = 96
	mediumEntryWidth             = 60
	wideEntryLabelCap            = 34
	mediumEntryLabelCap          = 28
	minimumEntryDescriptionWidth = 24
	entryDescriptionIndentWidth  = 4
	singleByteMaxRune            = '\u00ff'
)

func render(ctx context.Context, document document, format TextFormat) (string, error) {
	format = effectiveTextFormat(format)
	var out strings.Builder
	for _, block := range document.Blocks {
		if ctx.Err() != nil {
			return "", context.Cause(ctx) //nolint:wrapcheck // Render retains the originating cancellation cause.
		}
		renderBlock(&out, block, format)
	}
	return out.String(), nil
}

func renderBlock(out *strings.Builder, rendered blockPayload, format TextFormat) {
	switch content := rendered.(type) {
	case paragraphBlock:
		spans := renderSpans(content.Spans, format)
		writeWrapped(out, spans, format.Width, "", "")
	case sectionBlock:
		ensureSectionBreak(out)
		title := escapeTerminalInlineControls(content.Title)
		styledTitle := styleText(title, spanHeading, format)
		out.WriteString(styledTitle)
		out.WriteString(":\n")
	case usageLinesBlock:
		for _, line := range content.Lines {
			escapedLine := escapeTerminalInlineControls(line)
			text := styleText(escapedLine, spanLiteral, format)
			writeWrapped(out, text, max(1, format.Width-blockIndentWidth), "  ", "  ")
		}
	case entryListBlock:
		renderEntries(out, content.Entries, format)
	case diagnosticGroupBlock:
		if content.Title != "" {
			title := escapeTerminalInlineControls(content.Title)
			styledTitle := styleText(title, spanError, format)
			out.WriteString(styledTitle)
			out.WriteByte('\n')
		}
		for _, item := range content.Items {
			itemText := escapeTerminalControls(item)
			writeWrapped(out, itemText, max(1, format.Width-blockIndentWidth), "  ", "  ")
		}
	case hintBlock:
		spans := renderSpans(content.Spans, format)
		writeWrapped(out, spans, format.Width, "", "")
	case literalLineBlock:
		for _, line := range content.Lines {
			escapedLine := escapeTerminalInlineControls(line)
			literalLine := styleText(escapedLine, spanLiteral, format)
			out.WriteString(literalLine)
			out.WriteByte('\n')
		}
	}
}

func ensureSectionBreak(out *strings.Builder) {
	if out.Len() == 0 {
		return
	}
	text := out.String()
	if !strings.HasSuffix(text, "\n") {
		out.WriteByte('\n')
	}
	current := out.String()
	if !strings.HasSuffix(current, "\n\n") {
		out.WriteByte('\n')
	}
}

func renderEntries(out *strings.Builder, entries []presentationEntry, format TextFormat) {
	var maxLabel int
	for _, entry := range entries {
		label := escapeTerminalInlineControls(entry.Label)
		labelWidth := displayWidth(label)
		maxLabel = max(maxLabel, labelWidth)
	}
	var leftCap int
	switch {
	case format.Width >= wideEntryWidth:
		leftCap = wideEntryLabelCap
	case format.Width >= mediumEntryWidth:
		leftCap = mediumEntryLabelCap
	}
	column := leftCap != 0 && maxLabel <= leftCap && format.Width-maxLabel-entryDescriptionIndentWidth >= minimumEntryDescriptionWidth
	for _, entry := range entries {
		plainLabel := escapeTerminalInlineControls(entry.Label)
		label := styleText(plainLabel, spanLiteral, format)
		description := escapeTerminalControls(entry.Description)
		if !column || description == "" {
			writeWrapped(out, label, max(1, format.Width-blockIndentWidth), "  ", "  ")
			listPrefix := strings.Repeat(" ", entryDescriptionIndentWidth)
			if description != "" {
				writeWrapped(out, description, max(1, format.Width-entryDescriptionIndentWidth), listPrefix, listPrefix)
			}
			renderEntryLists(out, entry.Lists, format, listPrefix)
			continue
		}
		padding := maxLabel - displayWidth(plainLabel)
		prefix := "  " + label + strings.Repeat(" ", padding) + "  "
		continuation := strings.Repeat(" ", maxLabel+entryDescriptionIndentWidth)
		width := max(1, format.Width-maxLabel-entryDescriptionIndentWidth)
		for paragraph := range strings.SplitSeq(description, "\n") {
			writeWrapped(out, paragraph, width, prefix, continuation)
			prefix = continuation
		}
		renderEntryLists(out, entry.Lists, format, continuation)
	}
}

func renderEntryLists(out *strings.Builder, lists []presentationList, format TextFormat, prefix string) {
	if len(lists) == 0 {
		return
	}
	prefixWidth := displayWidth(prefix)
	width := max(1, format.Width-prefixWidth)
	itemPrefix := prefix + strings.Repeat(" ", blockIndentWidth)
	itemPrefixWidth := displayWidth(itemPrefix)
	itemWidth := max(1, format.Width-itemPrefixWidth)
	for _, list := range lists {
		if list.Label != "" {
			labelText := escapeTerminalControls(list.Label) + ":"
			writeWrapped(out, labelText, width, prefix, prefix)
		}
		for _, item := range list.Items {
			itemText := escapeTerminalControls(item)
			indent := strings.Repeat(" ", blockIndentWidth)
			metadataPrefix := itemPrefix + indent
			metadataPrefixWidth := displayWidth(metadataPrefix)
			metadataWidth := max(1, format.Width-metadataPrefixWidth)
			first := true
			for paragraph := range strings.SplitSeq(itemText, "\n") {
				if first {
					writeWrapped(out, paragraph, itemWidth, itemPrefix, itemPrefix)
					first = false
					continue
				}
				writeWrapped(out, paragraph, metadataWidth, metadataPrefix, metadataPrefix)
			}
		}
	}
}

func renderSpans(spans []presentationSpan, format TextFormat) string {
	var out strings.Builder
	for _, span := range spans {
		text := escapeTerminalControls(span.Text)
		styled := styleText(text, span.Role, format)
		out.WriteString(styled)
	}
	return out.String()
}

func displayWidth(text string) int {
	if !strings.Contains(text, "\x1b[") {
		return runewidth.StringWidth(text)
	}
	var plain strings.Builder
	for i := 0; i < len(text); {
		if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '[' {
			i += 2
			for i < len(text) {
				b := text[i]
				i++
				if b >= 0x40 && b <= 0x7e {
					break
				}
			}
			continue
		}
		plain.WriteByte(text[i])
		i++
	}
	plainText := plain.String()
	return runewidth.StringWidth(plainText)
}

func styleText(text string, role spanRole, format TextFormat) string {
	if !format.ANSI || text == "" {
		return text
	}
	var code string
	switch role {
	case spanHeading:
		code = "1"
	case spanError:
		code = "31;1"
	case spanWarning:
		code = "33;1"
	case spanLiteral:
		code = "36"
	default:
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func escapeTerminalControls(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out strings.Builder
	for _, r := range text {
		outsideC1Range := r < c1ControlStart || r > c1ControlEnd
		printable := !unicode.IsControl(r) && outsideC1Range
		if r == '\n' || r == '\t' || printable {
			out.WriteRune(r)
			continue
		}
		if r <= singleByteMaxRune {
			fmt.Fprintf(&out, "\\x%02x", r)
		} else {
			fmt.Fprintf(&out, "\\u%04x", r)
		}
	}
	return out.String()
}

func escapeTerminalInlineControls(text string) string {
	var out strings.Builder
	for _, r := range text {
		outsideC1Range := r < c1ControlStart || r > c1ControlEnd
		printable := !unicode.IsControl(r) && outsideC1Range
		if printable {
			out.WriteRune(r)
			continue
		}
		if r <= singleByteMaxRune {
			fmt.Fprintf(&out, "\\x%02x", r)
		} else {
			fmt.Fprintf(&out, "\\u%04x", r)
		}
	}
	return out.String()
}

func writeWrapped(out *strings.Builder, text string, width int, firstPrefix, continuationPrefix string) {
	if width < 1 {
		width = 1
	}
	first := true
	for paragraph := range strings.SplitSeq(text, "\n") {
		if !first && paragraph == "" {
			out.WriteByte('\n')
			continue
		}
		first = false
		var lineWidth int
		out.WriteString(firstPrefix)
		for word := range strings.FieldsSeq(paragraph) {
			wordWidth := displayWidth(word)
			var separator int
			if lineWidth > 0 {
				separator = 1
			}
			if lineWidth > 0 && lineWidth+separator+wordWidth > width {
				out.WriteByte('\n')
				out.WriteString(continuationPrefix)
				lineWidth = 0
				separator = 0
			}
			if separator != 0 {
				out.WriteByte(' ')
				lineWidth++
			}
			out.WriteString(word)
			lineWidth += wordWidth
		}
		out.WriteByte('\n')
	}
}
