// Package pipe connects a producer that writes to a consumer that reads, without buffering the whole output.
package pipe

import (
	"fmt"
	"io"
	"runtime/debug"
)

type reader struct {
	*io.PipeReader
	done chan struct{}
}

// NewReader runs write in a new goroutine and returns a reader over what it writes.
// Read returns io.EOF after write returns nil, and write's error after it returns one.
// A panic in write does not crash the process: Read reports it as an error that includes the panic value and the stack.
// The caller must Close the reader. Close makes any further Write in write fail and waits for write to return.
func NewReader(write func(w io.Writer) error) io.ReadCloser {
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var err error
		defer func() {
			// The request goroutine's recovery does not cover this goroutine, so a panic is recovered here.
			if p := recover(); p != nil {
				err = fmt.Errorf("pipe: write panicked: %v\n%s", p, debug.Stack())
			}
			// CloseWithError(nil) makes Read return io.EOF.
			_ = pw.CloseWithError(err)
		}()
		err = write(pw)
	}()
	return &reader{
		PipeReader: pr,
		done:       done,
	}
}

func (r *reader) Close() error {
	// Closing the read side makes every pending and further Write return io.ErrClosedPipe.
	_ = r.PipeReader.Close()
	<-r.done
	return nil
}
