package server

// Framer separates messages on one connection. One reader and one writer
// may run concurrently. ReadFrame returns io.EOF at the end of the stream.
// Its bytes are valid until the next read. WriteFrame leaves its input intact.
type Framer interface {
	ReadFrame() ([]byte, error)
	WriteFrame(data []byte) error
}
