// Package framing separates messages in byte streams.
package framing

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// LineFramer reads LF or CRLF lines and writes LF-terminated frames.
type LineFramer struct {
	scanner *bufio.Scanner
	writer  io.Writer
}

// NewLineFramer limits incoming lines, including the delimiter, to maxLineBytes.
// Outgoing JSON may be larger than the original input after encoding.
func NewLineFramer(rw io.ReadWriter, maxLineBytes int) *LineFramer {
	scanner := bufio.NewScanner(rw)
	scanner.Buffer(nil, maxLineBytes)
	return &LineFramer{scanner: scanner, writer: rw}
}

// ReadFrame borrows the scanner buffer until the next call. As with ScanLines,
// a final non-empty line without a delimiter is returned before io.EOF.
func (f *LineFramer) ReadFrame() ([]byte, error) {
	if f.scanner.Scan() {
		return f.scanner.Bytes(), nil
	}
	if err := f.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

// WriteFrame writes a single line without modifying the caller's buffer.
func (f *LineFramer) WriteFrame(data []byte) error {
	if bytes.ContainsAny(data, "\r\n") {
		return errors.New("line frame contains a raw line break")
	}
	line := make([]byte, len(data)+1)
	copy(line, data)
	line[len(data)] = '\n'
	n, err := f.writer.Write(line)
	if err == nil && n != len(line) {
		return io.ErrShortWrite
	}
	return err
}
