package framing

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadFrames(t *testing.T) {
	for _, fragmented := range []bool{false, true} {
		var r io.Reader = strings.NewReader("one\r\n\ntwo\nlast")
		if fragmented {
			r = iotest.OneByteReader(r)
		}
		f := NewLineFramer(struct {
			io.Reader
			io.Writer
		}{r, io.Discard}, 16)
		for _, want := range []string{"one", "", "two", "last"} {
			got, err := f.ReadFrame()
			if err != nil || string(got) != want {
				t.Fatalf("fragmented=%t: got %q, %v; want %q", fragmented, got, err, want)
			}
		}
		if _, err := f.ReadFrame(); err != io.EOF {
			t.Fatalf("expected EOF, got %v", err)
		}
	}
}

func TestIncomingLimit(t *testing.T) {
	f := NewLineFramer(bytes.NewBufferString("abc\nabcd\n"), 4)
	if got, err := f.ReadFrame(); err != nil || string(got) != "abc" {
		t.Fatalf("at limit: %q, %v", got, err)
	}
	if _, err := f.ReadFrame(); err == nil || err == io.EOF {
		t.Fatalf("expected size error, got %v", err)
	}
}

func TestWriteFrame(t *testing.T) {
	var out bytes.Buffer
	f := NewLineFramer(&out, 4)
	data := []byte("a\\nb!")
	if err := f.WriteFrame(data[:4]); err != nil {
		t.Fatal(err)
	}
	if string(data) != "a\\nb!" || out.String() != "a\\nb\n" {
		t.Fatalf("input %q, output %q", data, out.String())
	}
	out.Reset()
	for _, invalid := range []string{"a\nb", "a\rb"} {
		if err := f.WriteFrame([]byte(invalid)); err == nil || out.Len() != 0 {
			t.Fatalf("accepted %q", invalid)
		}
	}
}

func TestFrameErrors(t *testing.T) {
	want := errors.New("read error")
	f := NewLineFramer(struct {
		io.Reader
		io.Writer
	}{iotest.ErrReader(want), shortWriter{}}, 16)
	if _, err := f.ReadFrame(); err != want {
		t.Fatalf("got %v, want %v", err, want)
	}
	if err := f.WriteFrame([]byte("text")); err != io.ErrShortWrite {
		t.Fatalf("expected short write, got %v", err)
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) {
	return len(p) / 2, nil
}
