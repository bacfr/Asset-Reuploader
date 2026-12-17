package context

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/kartFr/Asset-Reuploader/internal/color"
)

type logHistory struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (h *logHistory) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.buffer.Write(p)
}

func (h *logHistory) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.buffer.String()
}

type logger struct {
	History *logHistory
	writer  io.Writer
}

func newLogger() *logger {
	history := &logHistory{}
	w := io.MultiWriter(
		history,
		color.Output,
	)

	return &logger{
		History: history,
		writer:  w,
	}
}

func (l *logger) Error(a ...any) {
	color.Error.Fprintln(l.writer, a...)
}

func (l *logger) Info(a ...any) {
	color.Info.Fprintln(l.writer, a...)
}

func (l *logger) Println(a ...any) {
	fmt.Fprintln(l.writer, a...)
}

func (l *logger) Success(a ...any) {
	color.Success.Fprintln(l.writer, a...)
}

func (l *logger) Warn(a ...any) {
	color.Warn.Fprintln(l.writer, a...)
}
