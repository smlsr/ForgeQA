package sandbox

// limitBuffer keeps the first max bytes written and drops the rest, so a
// command that prints without end cannot exhaust memory.
type limitBuffer struct {
	buf []byte
	max int
}

func (l *limitBuffer) Write(p []byte) (int, error) {
	if room := l.max - len(l.buf); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		l.buf = append(l.buf, p[:room]...)
	}
	return len(p), nil
}

func (l *limitBuffer) Bytes() []byte { return l.buf }
