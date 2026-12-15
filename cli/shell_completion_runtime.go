package cli

import (
	"bufio"
	"context"
	"io"
	"runtime"
	"slices"
	"strings"
)

func stripCompletionActivation(environment Env, name string) Env {
	result := make(Env, 0, len(environment))
	for _, entry := range environment {
		matches := entry.Name == name
		if !matches && runtime.GOOS == "windows" {
			matches = strings.EqualFold(entry.Name, name)
		}
		if matches {
			continue
		}
		result = append(result, entry)
	}
	return result
}

// The process adapter supplies the bounded native acquisition capability
// directly. The public response-file host contract remains unchanged.
func serveCompletion(ctx context.Context, app Application, activationName, activationValue string, args []string, stdin io.Reader, stdout io.Writer, options ProcessRequest) error {
	if activationValue != shellCompletionActivationValue {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid completion process activation",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, errInvalidShellCompletionAdapter)
	}
	if len(args) != 0 {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "completion process arguments are not permitted",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, errInvalidShellCompletionAdapter)
	}

	reader := bufio.NewReader(stdin)
	codec, err := readCodecPrelude(reader)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid completion request codec prelude",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}

	request, err := codec.decode(reader)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionProtocolMismatch),
				Message:          "invalid shell completion adapter request",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}

	environment, workingDirectory, responseFiles, err := captureProcessHost()
	if err != nil {
		return err
	}
	semanticRequest := request.completionRequest()
	semanticRequest.Env = stripCompletionActivation(environment, activationName)
	semanticRequest.WorkingDirectory = workingDirectory
	semanticRequest.ResponseFiles = responseFiles
	semanticRequest.Defaults = slices.Clone(options.Defaults)
	limit := responseFileAcquisitionLimit(semanticRequest.Limits.ResponseFiles)
	load := func(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
		return processResponseFileLoadBounded(ctx, request, limit)
	}
	semanticRequest.ResponseFiles.Load = load

	result, completionErr := app.Complete(ctx, semanticRequest)
	response := projectShellResponse(result, completionErr != nil, request.capabilities)
	encodeErr := request.responseCodec.encode(stdout, response)
	if encodeErr != nil {
		failure := &shellProtocolError{
			operation: shellEncodeResponse,
			cause:     encodeErr,
		}
		return failure
	}
	return nil
}

func readCodecPrelude(reader *bufio.Reader) (shellCodec, error) {
	const maxPreludeBytes = len("records\n")

	line := make([]byte, 0, maxPreludeBytes)
	for len(line) < maxPreludeBytes {
		value, err := reader.ReadByte()
		if err != nil {
			return "", errInvalidShellCompletionAdapter
		}
		line = append(line, value)
		if value != '\n' {
			continue
		}

		switch string(line) {
		case "records\n":
			return shellCodecRecords, nil
		case "json\n":
			return shellCodecJSON, nil
		default:
			return "", errInvalidShellCompletionAdapter
		}
	}
	return "", errInvalidShellCompletionAdapter
}
