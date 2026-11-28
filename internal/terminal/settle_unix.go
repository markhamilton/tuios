//go:build unix

package terminal

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// SettleInput drops the reports the terminal sent before it stopped sending
// them (see settle.go). Call it as soon as Bubble Tea's Run returns, before
// any other cleanup, so the tty has no time to echo late reports.
func SettleInput() {
	settleInput(os.Stdin, os.Stdout, settleBudget)
}

// settleInput is SettleInput on the given terminal. It reports whether the
// DA1 answer came back inside the budget.
func settleInput(in, out *os.File, budget time.Duration) bool {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) || !term.IsTerminal(int(out.Fd())) {
		return false
	}
	// Raw mode takes the echo away while the reports drain.
	state, err := term.MakeRaw(fd)
	if err != nil {
		return false
	}
	defer func() { _ = term.Restore(fd, state) }()
	if _, err := out.WriteString(settleSequence); err != nil {
		return false
	}
	return drainThroughDA1(fd, budget)
}

// drainThroughDA1 reads and drops input up to and including a DA1 answer.
// It reports false when the budget runs out first.
//
// It reads one byte at a time: a tty cannot take bytes back, so a larger read
// would also drop what was typed after the answer. The drain is a few reports
// long, so the extra reads cost nothing.
//
// The reads do not block. select(2) can say the tty has a byte that is gone
// by the time of the read, because Bubble Tea's reader was still on its way
// out and took it. A blocking read then waits for a key that never comes, and
// tuios does not exit.
func drainThroughDA1(fd int, budget time.Duration) bool {
	if flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0); err == nil && flags&unix.O_NONBLOCK == 0 {
		if unix.SetNonblock(fd, true) == nil {
			defer func() { _ = unix.SetNonblock(fd, false) }()
		}
	}
	deadline := time.Now().Add(budget)
	var got []byte
	buf := make([]byte, 1)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		// select(2), not poll(2): Darwin's poll does not report a tty as
		// readable (see pollReadable in internal/app).
		var rfds unix.FdSet
		rfds.Set(fd)
		tv := unix.NsecToTimeval(left.Nanoseconds())
		n, err := unix.Select(fd+1, &rfds, nil, nil, &tv)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 {
			return false
		}
		k, err := unix.Read(fd, buf)
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil || k <= 0 {
			return false
		}
		got = append(got, buf[0])
		if buf[0] == 'c' && da1Answer.Match(got) {
			return true
		}
		// Keep a tail long enough to hold an answer split across reads.
		if len(got) > 256 {
			got = append(got[:0], got[len(got)-64:]...)
		}
	}
}
