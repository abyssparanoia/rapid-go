package pipe

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// within runs fn on another goroutine and fails the test if it does not return in time,
// so a hanging implementation fails the case instead of running into the global test timeout.
// fn must not call t's methods; it reports through variables the caller asserts on afterwards.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		fn()
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return", what)
	}
}

func TestNewReader(t *testing.T) {
	t.Parallel()

	errProducer := errors.New("producer failed")

	tests := map[string]struct {
		write           func(w io.Writer) error
		want            string
		wantErr         error
		wantErrContains []string
	}{
		"all data arrives": {
			write: func(w io.Writer) error {
				for i := range 1000 {
					if _, err := fmt.Fprintf(w, "line %d\n", i); err != nil {
						return err
					}
				}
				return nil
			},
			want: func() string {
				var b strings.Builder
				for i := range 1000 {
					fmt.Fprintf(&b, "line %d\n", i)
				}
				return b.String()
			}(),
		},
		"producer that writes nothing gives EOF": {
			write: func(io.Writer) error {
				return nil
			},
			want: "",
		},
		"write error reaches the reader": {
			write: func(w io.Writer) error {
				if _, err := io.WriteString(w, "partial"); err != nil {
					return err
				}
				return errProducer
			},
			want:    "partial",
			wantErr: errProducer,
		},
		"error before writing reaches the reader": {
			write: func(io.Writer) error {
				return errProducer
			},
			want:    "",
			wantErr: errProducer,
		},
		"panic reaches the reader with its value and stack": {
			write: func(w io.Writer) error {
				if _, err := io.WriteString(w, "partial"); err != nil {
					return err
				}
				panic("producer panicked")
			},
			want:            "partial",
			wantErrContains: []string{"producer panicked", "runtime/debug.Stack"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := NewReader(tc.write)

			var (
				got      []byte
				readErr  error
				closeErr error
			)
			within(t, "Read", func() {
				got, readErr = io.ReadAll(r)
			})
			within(t, "Close", func() {
				closeErr = r.Close()
			})

			require.NoError(t, closeErr)
			require.Equal(t, tc.want, string(got))
			switch {
			case tc.wantErr != nil:
				require.ErrorIs(t, readErr, tc.wantErr)
			case tc.wantErrContains != nil:
				require.Error(t, readErr)
				for _, s := range tc.wantErrContains {
					require.ErrorContains(t, readErr, s)
				}
			default:
				require.NoError(t, readErr)
			}
		})
	}
}

func TestReader_Close(t *testing.T) {
	t.Parallel()

	type testcase struct {
		// write is the producer. It returns the error its Write got (if any) and its own result.
		// A producer that waits on release blocks until the runner closes it.
		write func(w io.Writer, release <-chan struct{}) (error, error)
		// read, if set, runs before Close.
		read     func(r io.Reader) (string, error)
		wantRead string
		// blocksClose means the producer is still blocked on release when Close is called,
		// so Close must not return until release is closed.
		blocksClose  bool
		wantWriteErr error
		// afterClose, if set, runs after Close has returned.
		afterClose        func(r io.ReadCloser) error
		wantAfterCloseErr error
	}

	// writeUntilClosedThenWait writes until Close makes Write fail, then blocks on release and returns the Write error.
	writeUntilClosedThenWait := func(w io.Writer, release <-chan struct{}) (error, error) {
		for {
			if _, err := io.WriteString(w, "data"); err != nil {
				<-release
				return err, err
			}
		}
	}
	writeOnce := func(w io.Writer, _ <-chan struct{}) (error, error) {
		_, err := io.WriteString(w, "data")
		return err, err
	}

	tests := map[string]testcase{
		"close mid-stream waits for the producer": {
			write: writeUntilClosedThenWait,
			read: func(r io.Reader) (string, error) {
				buf := make([]byte, 4)
				_, err := io.ReadFull(r, buf)
				return string(buf), err
			},
			wantRead:     "data",
			blocksClose:  true,
			wantWriteErr: io.ErrClosedPipe,
		},
		"close without any read stops the producer blocked on its first write": {
			write:        writeOnce,
			wantWriteErr: io.ErrClosedPipe,
		},
		"close after reading to EOF": {
			write: writeOnce,
			read: func(r io.Reader) (string, error) {
				b, err := io.ReadAll(r)
				return string(b), err
			},
			wantRead: "data",
		},
		"second close returns nil": {
			write:        writeOnce,
			wantWriteErr: io.ErrClosedPipe,
			afterClose: func(r io.ReadCloser) error {
				return r.Close()
			},
		},
		"read after close returns ErrClosedPipe": {
			write:        writeOnce,
			wantWriteErr: io.ErrClosedPipe,
			afterClose: func(r io.ReadCloser) error {
				_, err := r.Read(make([]byte, 1))
				return err
			},
			wantAfterCloseErr: io.ErrClosedPipe,
		},
		"close waits for a producer that ignores the write error": {
			write: func(w io.Writer, release <-chan struct{}) (error, error) {
				writeErr, _ := writeUntilClosedThenWait(w, release)
				return writeErr, nil
			},
			read: func(r io.Reader) (string, error) {
				buf := make([]byte, 4)
				_, err := io.ReadFull(r, buf)
				return string(buf), err
			},
			wantRead:     "data",
			blocksClose:  true,
			wantWriteErr: io.ErrClosedPipe,
		},
		"close returns after the producer panics": {
			write: func(io.Writer, <-chan struct{}) (error, error) {
				panic("producer panicked")
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			release := make(chan struct{})
			if !tc.blocksClose {
				close(release)
			}
			// Close waits for write to return, so finished and writeErr are safe to read after Close
			// without further synchronization (the race detector reports it if Close does not wait).
			var (
				finished bool
				writeErr error
			)
			r := NewReader(func(w io.Writer) error {
				defer func() { finished = true }()
				var err error
				writeErr, err = tc.write(w, release)
				return err
			})

			if tc.read != nil {
				var (
					got     string
					readErr error
				)
				within(t, "Read", func() {
					got, readErr = tc.read(r)
				})
				require.NoError(t, readErr)
				require.Equal(t, tc.wantRead, got)
			}

			closed := make(chan error, 1)
			go func() {
				closed <- r.Close()
			}()
			if tc.blocksClose {
				require.Never(t, func() bool { return len(closed) > 0 }, 50*time.Millisecond, 5*time.Millisecond,
					"Close returned while the producer was still running")
				close(release)
			}
			var closeErr error
			within(t, "Close", func() {
				closeErr = <-closed
			})
			require.NoError(t, closeErr)
			require.True(t, finished, "Close returned before the producer finished")
			// A nil target asserts that writeErr is nil.
			require.ErrorIs(t, writeErr, tc.wantWriteErr)

			if tc.afterClose != nil {
				var afterCloseErr error
				within(t, "the call after Close", func() {
					afterCloseErr = tc.afterClose(r)
				})
				require.ErrorIs(t, afterCloseErr, tc.wantAfterCloseErr)
			}
		})
	}
}
