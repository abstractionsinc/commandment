package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

type failingCompletionRequestReader struct {
	input io.Reader
	cause error
}

func (reader *failingCompletionRequestReader) Read(destination []byte) (int, error) {
	count, err := reader.input.Read(destination)
	if err == io.EOF {
		return 0, reader.cause
	}
	return count, err //nolint:wrapcheck // Reader adapter forwards the exact injected error for the identity test.
}

func TestShellCompletionAdapterRequestReaderErrorIdentity(t *testing.T) {
	t.Parallel()
	failure := errors.New("completion request source failed")
	for _, test := range []struct {
		name   string
		input  string
		decode func(io.Reader) (shellCompletionAdapterRequest, error)
	}{
		{
			name:   "JSON",
			input:  `{"shell":{"family":"probe","version":"1"},"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}}}`,
			decode: decodeShellCompletionAdapterJSONRequest,
		},
		{
			name:   "Records",
			input:  "shell\tprobe\t1\ninput\tuncertain\t0\t0\t0\tobserved-word-bytes\nword\t0\tx\tlexical\nend\n",
			decode: decodeShellCompletionAdapterRecordsRequest,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			reader := &failingCompletionRequestReader{input: strings.NewReader(test.input), cause: failure}
			_, err := test.decode(reader)
			if !errors.Is(err, failure) || !errors.Is(err, errInvalidShellCompletionAdapter) {
				t.Fatalf("read error = %v; want both I/O cause and adapter error", err)
			}
		})
	}
}
