package shelltest

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/abstractionsinc/commandment/cli"
)

const (
	hexNibbleBits  = 4
	hexAlphaOffset = 10
)

func decodeRecordsRequest(data []byte) (adapterRequest, error) {
	request := adapterRequest{
		matching: prefixMatching,
	}
	const (
		initialRecord = iota
		responseRecord
		shellRecord
		inputRecord
		wordRecord
		matchingRecord
		capabilityRecord
		nativeRecord
	)
	var stage int
	for len(data) != 0 {
		line, remaining, ok := bytes.Cut(data, []byte{'\n'})
		if !ok {
			return adapterRequest{}, errInvalidAdapterProtocol
		}
		data = remaining
		kind, fields, fieldCount, ok := splitRecord(line)
		if !ok {
			return adapterRequest{}, errInvalidAdapterProtocol
		}
		if kind == "end" {
			if fieldCount != 0 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if len(data) != 0 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if stage < wordRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			return request, nil
		}

		switch kind {
		case "response-encoding":
			if stage != initialRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if fieldCount != 1 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = responseRecord
			value, err := unescapeField(fields[0])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.responseCodec = parseCodec(value)
			if request.responseCodec == unknownCodec {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
		case "shell":
			if stage != initialRecord && stage != responseRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			const shellRecordFields = 2
			if fieldCount != shellRecordFields {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = shellRecord
			family, err := unescapeField(fields[0])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if family == "" {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			version, err := unescapeField(fields[1])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.shell = cli.CompletionShell{
				Family:  cli.ShellFamily(family),
				Version: version,
			}
		case "input":
			if stage != shellRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			const inputRecordFields = 5
			if fieldCount != inputRecordFields {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = inputRecord
			values, err := unescapeFields(fields[:fieldCount])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			var ok bool
			request.input.Topology, ok = parseTopology(values[0])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.input.ExactArgvPrefix, ok = parseArgvPrefix(values[1])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.input.Cursor.Word, ok = parseIndex(values[2])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.input.Cursor.Byte, ok = parseIndex(values[3])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.input.Cursor.Space, ok = parseCursorSpace(values[4])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
		case "word":
			if stage != inputRecord && stage != wordRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			const wordRecordFields = 3
			if fieldCount != wordRecordFields {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if len(request.input.Words) >= adapterWordLimit {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = wordRecord
			values, err := unescapeFields(fields[:fieldCount])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			index, ok := parseIndex(values[0])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if index != len(request.input.Words) {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			fidelity, ok := parseFidelity(values[2])
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			word := cli.CompletionObservedWord{
				Value:    values[1],
				Fidelity: fidelity,
			}
			request.input.Words = append(request.input.Words, word)
		case "matching":
			if stage != wordRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if fieldCount != 1 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = matchingRecord
			value, err := unescapeField(fields[0])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			request.matching, ok = parseMatching(value)
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
		case "capability":
			if stage < wordRecord || stage > capabilityRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if fieldCount != 1 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = capabilityRecord
			value, err := unescapeField(fields[0])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			applyCapability(&request.capabilities, value)
		case "native-capability":
			if stage < wordRecord || stage > nativeRecord {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			if fieldCount != 1 {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			stage = nativeRecord
			value, err := unescapeField(fields[0])
			if err != nil {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
			applyNativeCapability(&request.capabilities.Native, value)
		default:
			return adapterRequest{}, errInvalidAdapterProtocol
		}
	}
	return adapterRequest{}, errInvalidAdapterProtocol
}

func splitRecord(line []byte) (string, [5][]byte, int, bool) {
	var fields [5][]byte
	if len(line) == 0 {
		return "", fields, 0, false
	}
	if bytes.IndexByte(line, 0) >= 0 {
		return "", fields, 0, false
	}
	kindBytes, remaining, found := bytes.Cut(line, []byte{'\t'})
	if !found {
		return string(line), fields, 0, true
	}
	kind := string(kindBytes)
	if kind == "" {
		return "", fields, 0, false
	}
	var count int
	for {
		if count == len(fields) {
			return "", fields, 0, false
		}
		field, rest, found := bytes.Cut(remaining, []byte{'\t'})
		fields[count] = field
		count++
		if !found {
			break
		}
		remaining = rest
	}
	return kind, fields, count, true
}

func unescapeFields(fields [][]byte) ([]string, error) {
	values := make([]string, len(fields))
	for index, field := range fields {
		value, err := unescapeField(field)
		if err != nil {
			return nil, err
		}
		values[index] = value
	}
	return values, nil
}

func (r adapterResponse) encodeRecords(writer *boundedWriter) error {
	spacing, ok := spacingToken(r.spacing)
	if !ok {
		return errInvalidAdapterProtocol
	}
	failed := strconv.FormatBool(r.failed)
	if err := writeRecord(writer, "result", failed); err != nil {
		return err
	}
	argument := strconv.Itoa(r.replace.Argument)
	start := strconv.Itoa(r.replace.Start)
	end := strconv.Itoa(r.replace.End)
	if err := writeRecord(writer, "replace", argument, start, end); err != nil {
		return err
	}
	if err := writeRecord(writer, "spacing", spacing); err != nil {
		return err
	}
	for index, item := range r.items {
		id := strconv.Itoa(index)
		spacing, ok := spacingToken(item.spacing)
		if !ok {
			return errInvalidAdapterProtocol
		}
		present := item.replacement != nil
		hasReplacement := strconv.FormatBool(present)
		if err := writeRecord(writer, "item", id, item.value, hasReplacement, spacing); err != nil {
			return err
		}
		for i, value := range item.replacement {
			position := strconv.Itoa(i)
			if err := writeRecord(writer, "item-replacement", id, position, value); err != nil {
				return err
			}
		}
		if item.displayText != "" {
			if err := writeRecord(writer, "item-display", id, item.displayText); err != nil {
				return err
			}
		}
		if item.description != "" {
			if err := writeRecord(writer, "item-description", id, item.description); err != nil {
				return err
			}
		}
		if item.detail != "" {
			if err := writeRecord(writer, "item-detail", id, item.detail); err != nil {
				return err
			}
		}
		if item.kind != cli.CompletionCandidateUnknown {
			kind, ok := candidateKindToken(item.kind)
			if !ok {
				return errInvalidAdapterProtocol
			}
			if err := writeRecord(writer, "item-kind", id, kind); err != nil {
				return err
			}
		}
		if item.group != "" {
			if err := writeRecord(writer, "item-group", id, item.group); err != nil {
				return err
			}
		}
		for i, matchRange := range item.matchRanges {
			match := strconv.Itoa(i)
			start := strconv.Itoa(matchRange.Start)
			end := strconv.Itoa(matchRange.End)
			if err := writeRecord(writer, "item-match-range", id, match, start, end); err != nil {
				return err
			}
		}
		for i, character := range item.commitCharacters {
			commit := strconv.Itoa(i)
			if err := writeRecord(writer, "item-commit-character", id, commit, character); err != nil {
				return err
			}
		}
	}
	for index, group := range r.groups {
		id := strconv.Itoa(index)
		if err := writeRecord(writer, "group", id, group.ID, group.Label); err != nil {
			return err
		}
	}
	for index, message := range r.messages {
		id := strconv.Itoa(index)
		kind, ok := messageKindToken(message.Kind)
		if !ok {
			return errInvalidAdapterProtocol
		}
		if err := writeRecord(writer, "message", id, kind, message.Text); err != nil {
			return err
		}
	}
	for index, native := range r.native {
		id := strconv.Itoa(index)
		kind, ok := nativeKindToken(native.Kind)
		if !ok {
			return errInvalidAdapterProtocol
		}
		if err := writeRecord(writer, "native", id, kind); err != nil {
			return err
		}
		for _, extension := range native.Extensions {
			if err := writeRecord(writer, "native-extension", id, extension); err != nil {
				return err
			}
		}
		if native.Directory != "" {
			if err := writeRecord(writer, "native-directory", id, native.Directory); err != nil {
				return err
			}
		}
	}
	if r.delegation != nil {
		argument := strconv.Itoa(r.delegation.Cursor.Argument)
		offset := strconv.Itoa(r.delegation.Cursor.Byte)
		if err := writeRecord(writer, "delegation", argument, offset); err != nil {
			return err
		}
		for index, arg := range r.delegation.Args {
			id := strconv.Itoa(index)
			if err := writeRecord(writer, "delegation-arg", id, arg); err != nil {
				return err
			}
		}
	}
	return writeRecord(writer, "end")
}

func writeRecord(writer *boundedWriter, kind string, fields ...string) error {
	if _, err := writer.WriteString(kind); err != nil {
		return err
	}
	for _, field := range fields {
		if err := writer.WriteByte('\t'); err != nil {
			return err
		}
		if err := writeField(writer, field); err != nil {
			return err
		}
	}
	return writer.WriteByte('\n')
}

// Write printable runs directly to the bounded frame. Escaping does not
// allocate an unbounded temporary record or field.
func writeField(writer *boundedWriter, value string) error {
	var start int
	for i := range len(value) {
		c := value[i]
		if c >= 0x20 && c <= 0x7e && c != '\\' {
			continue
		}
		if c == 0 {
			return errInvalidAdapterProtocol
		}
		if _, err := writer.WriteString(value[start:i]); err != nil {
			return err
		}
		var escaped string
		switch c {
		case '\\':
			escaped = "\\\\"
		case '\t':
			escaped = "\\t"
		case '\n':
			escaped = "\\n"
		case '\r':
			escaped = "\\r"
		default:
			const hex = "0123456789ABCDEF"
			encoded := [4]byte{'\\', 'x', hex[c>>4], hex[c&0x0f]}
			if _, err := writer.Write(encoded[:]); err != nil {
				return err
			}
			start = i + 1
			continue
		}
		if _, err := writer.WriteString(escaped); err != nil {
			return err
		}
		start = i + 1
	}
	_, err := writer.WriteString(value[start:])
	return err
}

func unescapeField(input []byte) (string, error) {
	var out strings.Builder
	out.Grow(len(input))
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c < 0x20 || c > 0x7e {
			return "", errInvalidAdapterProtocol
		}
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		i++
		if i >= len(input) {
			return "", errInvalidAdapterProtocol
		}
		switch input[i] {
		case '\\':
			out.WriteByte('\\')
		case 't':
			out.WriteByte('\t')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 'x':
			if i+2 >= len(input) {
				return "", errInvalidAdapterProtocol
			}
			hi, ok := upperHex(input[i+1])
			if !ok {
				return "", errInvalidAdapterProtocol
			}
			lo, ok := upperHex(input[i+2])
			if !ok {
				return "", errInvalidAdapterProtocol
			}
			value := hi<<hexNibbleBits | lo
			if value == 0 {
				return "", errInvalidAdapterProtocol
			}
			out.WriteByte(value)
			i += 2
		default:
			return "", errInvalidAdapterProtocol
		}
	}
	return out.String(), nil
}

func upperHex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'A' && c <= 'F':
		return c - 'A' + hexAlphaOffset, true
	default:
		return 0, false
	}
}

func spacingToken(value cli.CompletionSpacing) (string, bool) {
	switch value {
	case cli.CompletionSpacingDefault:
		return "default", true
	case cli.CompletionSpacingAppendSpace:
		return "append-space", true
	case cli.CompletionSpacingNoSpace:
		return "no-space", true
	default:
		return "", false
	}
}

func candidateKindToken(value cli.CompletionCandidateKind) (string, bool) {
	switch value {
	case cli.CompletionCandidateValue, cli.CompletionCandidateCommand, cli.CompletionCandidateCommandAlias, cli.CompletionCandidateCommandShortcut, cli.CompletionCandidateAction, cli.CompletionCandidateFlag, cli.CompletionCandidateKeyword, cli.CompletionCandidateFile, cli.CompletionCandidateDirectory, cli.CompletionCandidateExecutable, cli.CompletionCandidateResource, cli.CompletionCandidateNamespace, cli.CompletionCandidateUser, cli.CompletionCandidateHost, cli.CompletionCandidateEnvironmentVariable, cli.CompletionCandidateURL:
		return string(value), true
	default:
		return "", false
	}
}

func messageKindToken(value cli.CompletionMessageKind) (string, bool) {
	switch value {
	case cli.CompletionMessageInformation:
		return "information", true
	case cli.CompletionMessageWarning:
		return "warning", true
	case cli.CompletionMessageError:
		return "error", true
	default:
		return "", false
	}
}

func nativeKindToken(value cli.CompletionNativeKind) (string, bool) {
	switch value {
	case cli.CompletionNativePaths:
		return "paths", true
	case cli.CompletionNativeFiles:
		return "files", true
	case cli.CompletionNativeDirectories:
		return "directories", true
	case cli.CompletionNativeExecutables:
		return "executables", true
	case cli.CompletionNativeUsers:
		return "users", true
	case cli.CompletionNativeHosts:
		return "hosts", true
	case cli.CompletionNativeEnvironmentVariables:
		return "environment-variables", true
	default:
		return "", false
	}
}
