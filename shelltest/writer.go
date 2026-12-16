package shelltest

import (
	"bytes"
	"errors"
	"io"
)

func writeAll(writer io.Writer, data []byte) error {
	for len(data) != 0 {
		written, err := writer.Write(data)
		if err != nil {
			return err //nolint:wrapcheck // Each caller owns the actual write operation context.
		}
		if written <= 0 || written > len(data) {
			return io.ErrShortWrite
		}
		data = data[written:]
	}
	return nil
}

type boundedWriter struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

var (
	_ io.Writer       = (*boundedWriter)(nil)
	_ io.StringWriter = (*boundedWriter)(nil)
)

func (w *boundedWriter) Write(data []byte) (int, error) {
	if err := w.checkLimit(len(data)); err != nil {
		return 0, err
	}
	return w.buffer.Write(data) //nolint:wrapcheck // bytes.Buffer preserves io.Writer semantics without external errors.
}

func (w *boundedWriter) WriteString(value string) (int, error) {
	if err := w.checkLimit(len(value)); err != nil {
		return 0, err
	}
	return w.buffer.WriteString(value) //nolint:wrapcheck // bytes.Buffer preserves io.StringWriter semantics without external errors.
}

func (w *boundedWriter) WriteByte(value byte) error {
	if err := w.checkLimit(1); err != nil {
		return err
	}
	return w.buffer.WriteByte(value) //nolint:wrapcheck // bytes.Buffer preserves io.ByteWriter semantics without external errors.
}

func (w *boundedWriter) checkLimit(size int) error {
	if w.exceeded {
		return errWriterLimitExceeded
	}
	used := w.buffer.Len()
	if size > w.limit-used {
		w.exceeded = true
		return errWriterLimitExceeded
	}
	return nil
}

func (w *boundedWriter) bytes() ([]byte, error) {
	if w.exceeded {
		return nil, errResponseTooLarge
	}
	data := w.buffer.Bytes()
	return data, nil
}

var (
	errWriterLimitExceeded = errors.New("shelltest: bounded writer limit exceeded")
	errResponseTooLarge    = errors.New("shelltest: shell completion response exceeds limit")
)
