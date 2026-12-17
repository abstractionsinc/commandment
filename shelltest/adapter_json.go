package shelltest

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"

	"github.com/abstractionsinc/commandment/cli"
)

func decodeJSONRequest(data []byte) (adapterRequest, error) {
	reader := bytes.NewReader(data)
	decoder := jsontext.NewDecoder(reader)
	request := adapterRequest{
		matching: prefixMatching,
	}
	if _, err := readJSONToken(decoder, jsontext.KindBeginObject); err != nil {
		return adapterRequest{}, err
	}

	var shellSeen, inputSeen bool
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := readJSONString(decoder)
		if err != nil {
			return adapterRequest{}, err
		}
		switch name {
		case "shell":
			shellSeen = true
			shell, err := decodeJSONShell(decoder)
			if err != nil {
				return adapterRequest{}, err
			}
			request.shell = shell
		case "input":
			inputSeen = true
			input, err := decodeJSONInput(decoder)
			if err != nil {
				return adapterRequest{}, err
			}
			request.input = input
		case "response_encoding":
			value, err := readJSONString(decoder)
			if err != nil {
				return adapterRequest{}, err
			}
			request.responseCodec = parseCodec(value)
			if request.responseCodec == unknownCodec {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
		case "matching":
			value, err := readJSONString(decoder)
			if err != nil {
				return adapterRequest{}, err
			}
			var ok bool
			request.matching, ok = parseMatching(value)
			if !ok {
				return adapterRequest{}, errInvalidAdapterProtocol
			}
		case "capabilities":
			apply := func(token string) {
				applyCapability(&request.capabilities, token)
			}
			if err := decodeCapabilityTokens(decoder, apply); err != nil {
				return adapterRequest{}, err
			}
		case "native_capabilities":
			apply := func(token string) {
				applyNativeCapability(&request.capabilities.Native, token)
			}
			if err := decodeCapabilityTokens(decoder, apply); err != nil {
				return adapterRequest{}, err
			}
		default:
			return adapterRequest{}, errInvalidAdapterProtocol
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return adapterRequest{}, errInvalidAdapterProtocol
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return adapterRequest{}, errInvalidAdapterProtocol
	}
	if !shellSeen {
		return adapterRequest{}, errInvalidAdapterProtocol
	}
	if !inputSeen {
		return adapterRequest{}, errInvalidAdapterProtocol
	}
	return request, nil
}

func decodeJSONShell(decoder *jsontext.Decoder) (cli.CompletionShell, error) {
	if _, err := readJSONToken(decoder, jsontext.KindBeginObject); err != nil {
		return cli.CompletionShell{}, err
	}
	var shell cli.CompletionShell
	var versionSeen bool
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := readJSONString(decoder)
		if err != nil {
			return cli.CompletionShell{}, err
		}
		switch name {
		case "family":
			family, err := readJSONString(decoder)
			if err != nil {
				return cli.CompletionShell{}, err
			}
			shell.Family = cli.ShellFamily(family)
		case "version":
			versionSeen = true
			shell.Version, err = readJSONString(decoder)
			if err != nil {
				return cli.CompletionShell{}, err
			}
		default:
			return cli.CompletionShell{}, errInvalidAdapterProtocol
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return cli.CompletionShell{}, errInvalidAdapterProtocol
	}
	if !versionSeen {
		return cli.CompletionShell{}, errInvalidAdapterProtocol
	}
	if shell.Family == "" {
		return cli.CompletionShell{}, errInvalidAdapterProtocol
	}
	return shell, nil
}

func decodeJSONInput(decoder *jsontext.Decoder) (cli.CompletionInputObservation, error) {
	input := cli.CompletionInputObservation{
		Topology: cli.CompletionArgvTopologyUncertain,
	}
	if _, err := readJSONToken(decoder, jsontext.KindBeginObject); err != nil {
		return cli.CompletionInputObservation{}, err
	}
	var cursorSeen bool
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := readJSONString(decoder)
		if err != nil {
			return cli.CompletionInputObservation{}, err
		}
		switch name {
		case "words":
			words, err := decodeJSONWords(decoder)
			if err != nil {
				return cli.CompletionInputObservation{}, err
			}
			input.Words = words
		case "cursor":
			cursorSeen = true
			cursor, err := decodeJSONCursor(decoder)
			if err != nil {
				return cli.CompletionInputObservation{}, err
			}
			input.Cursor = cursor
		case "topology":
			value, err := readJSONString(decoder)
			if err != nil {
				return cli.CompletionInputObservation{}, err
			}
			var ok bool
			input.Topology, ok = parseTopology(value)
			if !ok {
				return cli.CompletionInputObservation{}, errInvalidAdapterProtocol
			}
		case "exact_argv_prefix":
			value, err := readJSONPrefix(decoder)
			if err != nil {
				return cli.CompletionInputObservation{}, err
			}
			input.ExactArgvPrefix = value
		default:
			return cli.CompletionInputObservation{}, errInvalidAdapterProtocol
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return cli.CompletionInputObservation{}, errInvalidAdapterProtocol
	}
	if !cursorSeen {
		return cli.CompletionInputObservation{}, errInvalidAdapterProtocol
	}
	if len(input.Words) == 0 {
		return cli.CompletionInputObservation{}, errInvalidAdapterProtocol
	}
	return input, nil
}

func decodeJSONWords(decoder *jsontext.Decoder) ([]cli.CompletionObservedWord, error) {
	if _, err := readJSONToken(decoder, jsontext.KindBeginArray); err != nil {
		return nil, err
	}
	var words []cli.CompletionObservedWord
	for decoder.PeekKind() != jsontext.KindEndArray {
		if len(words) >= adapterWordLimit {
			return nil, errInvalidAdapterProtocol
		}
		word, err := decodeJSONWord(decoder)
		if err != nil {
			return nil, err
		}
		words = append(words, word)
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, errInvalidAdapterProtocol
	}
	return words, nil
}

func decodeJSONWord(decoder *jsontext.Decoder) (cli.CompletionObservedWord, error) {
	word := cli.CompletionObservedWord{
		Fidelity: cli.CompletionInputFidelityLexical,
	}
	if _, err := readJSONToken(decoder, jsontext.KindBeginObject); err != nil {
		return cli.CompletionObservedWord{}, err
	}
	var valueSeen bool
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := readJSONString(decoder)
		if err != nil {
			return cli.CompletionObservedWord{}, err
		}
		switch name {
		case "value":
			valueSeen = true
			word.Value, err = readJSONString(decoder)
			if err != nil {
				return cli.CompletionObservedWord{}, err
			}
		case "fidelity":
			value, err := readJSONString(decoder)
			if err != nil {
				return cli.CompletionObservedWord{}, err
			}
			var ok bool
			word.Fidelity, ok = parseFidelity(value)
			if !ok {
				return cli.CompletionObservedWord{}, errInvalidAdapterProtocol
			}
		default:
			return cli.CompletionObservedWord{}, errInvalidAdapterProtocol
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return cli.CompletionObservedWord{}, errInvalidAdapterProtocol
	}
	if !valueSeen {
		return cli.CompletionObservedWord{}, errInvalidAdapterProtocol
	}
	return word, nil
}

func decodeJSONCursor(decoder *jsontext.Decoder) (cli.CompletionObservedCursor, error) {
	cursor := cli.CompletionObservedCursor{
		Space: cli.CompletionCursorSpaceObservedWordBytes,
	}
	if _, err := readJSONToken(decoder, jsontext.KindBeginObject); err != nil {
		return cli.CompletionObservedCursor{}, err
	}
	var wordSeen, byteSeen bool
	for decoder.PeekKind() != jsontext.KindEndObject {
		name, err := readJSONString(decoder)
		if err != nil {
			return cli.CompletionObservedCursor{}, err
		}
		switch name {
		case "word":
			wordSeen = true
			cursor.Word, err = readJSONIndex(decoder)
			if err != nil {
				return cli.CompletionObservedCursor{}, err
			}
		case "byte":
			byteSeen = true
			cursor.Byte, err = readJSONIndex(decoder)
			if err != nil {
				return cli.CompletionObservedCursor{}, err
			}
		case "space":
			value, err := readJSONString(decoder)
			if err != nil {
				return cli.CompletionObservedCursor{}, err
			}
			var ok bool
			cursor.Space, ok = parseCursorSpace(value)
			if !ok {
				return cli.CompletionObservedCursor{}, errInvalidAdapterProtocol
			}
		default:
			return cli.CompletionObservedCursor{}, errInvalidAdapterProtocol
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return cli.CompletionObservedCursor{}, errInvalidAdapterProtocol
	}
	if !wordSeen {
		return cli.CompletionObservedCursor{}, errInvalidAdapterProtocol
	}
	if !byteSeen {
		return cli.CompletionObservedCursor{}, errInvalidAdapterProtocol
	}
	return cursor, nil
}

func decodeCapabilityTokens(decoder *jsontext.Decoder, apply func(string)) error {
	if _, err := readJSONToken(decoder, jsontext.KindBeginArray); err != nil {
		return err
	}
	for decoder.PeekKind() != jsontext.KindEndArray {
		value, err := readJSONString(decoder)
		if err != nil {
			return err
		}
		apply(value)
	}
	if _, err := decoder.ReadToken(); err != nil {
		return errInvalidAdapterProtocol
	}
	return nil
}

// readJSONToken admits exactly one token of the required wire kind.
func readJSONToken(decoder *jsontext.Decoder, kind jsontext.Kind) (jsontext.Token, error) {
	token, err := decoder.ReadToken()
	if err != nil {
		return jsontext.Token{}, errInvalidAdapterProtocol
	}
	if token.Kind() != kind {
		return jsontext.Token{}, errInvalidAdapterProtocol
	}
	return token, nil
}

func readJSONString(decoder *jsontext.Decoder) (string, error) {
	token, err := readJSONToken(decoder, jsontext.KindString)
	if err != nil {
		return "", err
	}
	return token.String(), nil
}

func readJSONPrefix(decoder *jsontext.Decoder) (int, error) {
	token, err := readJSONToken(decoder, jsontext.KindNumber)
	if err != nil {
		return 0, err
	}
	text := token.String()
	value, ok := parseArgvPrefix(text)
	if !ok {
		return 0, errInvalidAdapterProtocol
	}
	return value, nil
}

func readJSONIndex(decoder *jsontext.Decoder) (int, error) {
	token, err := readJSONToken(decoder, jsontext.KindNumber)
	if err != nil {
		return 0, err
	}
	text := token.String()
	value, ok := parseIndex(text)
	if !ok {
		return 0, errInvalidAdapterProtocol
	}
	return value, nil
}

type jsonResponse struct {
	Failed        bool               `json:"failed"`
	Replace       jsonReplace        `json:"replace"`
	Spacing       string             `json:"spacing"`
	Items         []jsonItem         `json:"items"`
	Groups        []jsonGroup        `json:"groups,omitempty"`
	Messages      []jsonMessage      `json:"messages,omitempty"`
	Native        []string           `json:"native,omitempty"`
	NativeFilters []jsonNativeFilter `json:"native_filters,omitempty"`
	Delegation    *jsonDelegation    `json:"delegation,omitempty"`
}

type jsonNativeFilter struct {
	Index      int      `json:"index"`
	Extensions []string `json:"extensions,omitempty"`
	Directory  string   `json:"directory,omitempty"`
}

type (
	jsonReplace struct {
		Argument int `json:"argument"`
		Start    int `json:"start"`
		End      int `json:"end"`
	}
	jsonRange struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}
	jsonItem struct {
		Value            string      `json:"value"`
		Replacement      []string    `json:"replacement,omitempty"`
		Spacing          string      `json:"spacing"`
		DisplayText      string      `json:"display_text,omitempty"`
		Description      string      `json:"description,omitempty"`
		Detail           string      `json:"detail,omitempty"`
		Kind             string      `json:"kind,omitempty"`
		Group            string      `json:"group,omitempty"`
		MatchRanges      []jsonRange `json:"match_ranges,omitempty"`
		CommitCharacters []string    `json:"commit_characters,omitempty"`
	}
)

type (
	jsonGroup struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	jsonMessage struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	jsonDelegation struct {
		Args   []string   `json:"args"`
		Cursor jsonCursor `json:"cursor"`
	}
	jsonCursor struct {
		Argument int `json:"argument"`
		Byte     int `json:"byte"`
	}
)

func (r adapterResponse) encodeJSON(writer *boundedWriter) error {
	spacing, ok := spacingToken(r.spacing)
	if !ok {
		return errInvalidAdapterProtocol
	}
	replace := jsonReplace{
		Argument: r.replace.Argument,
		Start:    r.replace.Start,
		End:      r.replace.End,
	}
	items := make([]jsonItem, len(r.items))
	wire := jsonResponse{
		Failed:  r.failed,
		Replace: replace,
		Spacing: spacing,
		Items:   items,
	}
	for index, item := range r.items {
		spacing, ok := spacingToken(item.spacing)
		if !ok {
			return errInvalidAdapterProtocol
		}
		var kind string
		if item.kind != cli.CompletionCandidateUnknown {
			kind, ok = candidateKindToken(item.kind)
			if !ok {
				return errInvalidAdapterProtocol
			}
		}
		wireItem := jsonItem{
			Value:            item.value,
			Replacement:      item.replacement,
			Spacing:          spacing,
			DisplayText:      item.displayText,
			Description:      item.description,
			Detail:           item.detail,
			Kind:             kind,
			Group:            item.group,
			CommitCharacters: item.commitCharacters,
		}
		if len(item.matchRanges) != 0 {
			wireItem.MatchRanges = make([]jsonRange, len(item.matchRanges))
		}
		for index, matchRange := range item.matchRanges {
			wireItem.MatchRanges[index] = jsonRange{
				Start: matchRange.Start,
				End:   matchRange.End,
			}
		}
		wire.Items[index] = wireItem
	}
	if len(r.groups) != 0 {
		wire.Groups = make([]jsonGroup, len(r.groups))
	}
	for index, group := range r.groups {
		wire.Groups[index] = jsonGroup{
			ID:    group.ID,
			Label: group.Label,
		}
	}
	if len(r.messages) != 0 {
		wire.Messages = make([]jsonMessage, len(r.messages))
	}
	for index, message := range r.messages {
		kind, ok := messageKindToken(message.Kind)
		if !ok {
			return errInvalidAdapterProtocol
		}
		wire.Messages[index] = jsonMessage{
			Kind: kind,
			Text: message.Text,
		}
	}
	if len(r.native) != 0 {
		wire.Native = make([]string, len(r.native))
	}
	for index, native := range r.native {
		token, ok := nativeKindToken(native.Kind)
		if !ok {
			return errInvalidAdapterProtocol
		}
		wire.Native[index] = token
		if len(native.Extensions) != 0 || native.Directory != "" {
			wire.NativeFilters = append(wire.NativeFilters, jsonNativeFilter{Index: index, Extensions: native.Extensions, Directory: native.Directory})
		}
	}
	if r.delegation != nil {
		cursor := jsonCursor{
			Argument: r.delegation.Cursor.Argument,
			Byte:     r.delegation.Cursor.Byte,
		}
		wire.Delegation = &jsonDelegation{
			Args:   r.delegation.Args,
			Cursor: cursor,
		}
	}
	// The strict encoder is the UTF-8 authority for every projected field.
	// Retain the existing nil-slice and JavaScript-separator wire spelling.
	escaping := jsontext.EscapeForJS(true)
	encoder := jsontext.NewEncoder(writer, escaping)
	nilSlices := json.FormatNilSliceAsNull(true)
	if err := json.MarshalEncode(encoder, &wire, nilSlices); err != nil {
		if writer.exceeded {
			message := err.Error()
			detail := boundedFailureDetail(message)
			failure := adapterEncodingError{
				cause:      err,
				diagnostic: detail,
			}
			return failure
		}
		detail := errInvalidAdapterProtocol.Error()
		cause := errors.Join(errInvalidAdapterProtocol, err)
		failure := adapterEncodingError{
			diagnostic: detail,
			cause:      cause,
		}
		return failure
	}
	return nil
}

type adapterEncodingError struct {
	diagnostic string
	cause      error
}

func (e adapterEncodingError) Error() string {
	return failureText("encode shell completion JSON", e.diagnostic, nil)
}

func (e adapterEncodingError) Unwrap() error { return e.cause }
