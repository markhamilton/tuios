//go:build unix

package terminal

import (
	"os"
	"strings"
	"testing"
	"time"

	xpty "github.com/charmbracelet/x/xpty"
	"golang.org/x/term"
)

// settlePty opens a pty in raw mode and drains what tuios writes to it.
func settlePty(t *testing.T) *xpty.UnixPty {
	t.Helper()
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if _, err := term.MakeRaw(int(p.Slave().Fd())); err != nil {
		t.Fatalf("raw: %v", err)
	}
	go func() {
		buf := make([]byte, 256)
		for {
			if _, err := p.Master().Read(buf); err != nil {
				return
			}
		}
	}()
	return p
}

// TestSettleInputDropsReportsUpToDA1 is the exit with the mouse moving: the
// motion reports and the DA1 answer go, and what was typed after stays.
func TestSettleInputDropsReportsUpToDA1(t *testing.T) {
	p := settlePty(t)
	slave := p.Slave()
	junk := "\x1b[<35;10;5M\x1b[<35;11;5M\x1b[<64;11;5M\x1b[I\x1b[?62;22c"
	if _, err := p.Master().WriteString(junk + "ls"); err != nil {
		t.Fatal(err)
	}
	if !settleInput(slave, slave, time.Second) {
		t.Fatal("settleInput did not see the DA1 answer")
	}
	buf := make([]byte, 64)
	_ = slave.SetReadDeadline(time.Now().Add(time.Second))
	n, err := slave.Read(buf)
	if err != nil && n == 0 {
		t.Fatalf("read after settle: %v", err)
	}
	if got := string(buf[:n]); got != "ls" {
		t.Fatalf("input after settle = %q, want %q", got, "ls")
	}
}

// TestSettleInputGivesUpAtBudget is a terminal that never answers DA1.
func TestSettleInputGivesUpAtBudget(t *testing.T) {
	p := settlePty(t)
	slave := p.Slave()
	if _, err := p.Master().WriteString("\x1b[<35;10;5M"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if settleInput(slave, slave, 100*time.Millisecond) {
		t.Fatal("settleInput saw a DA1 answer that was never sent")
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("settleInput took %v with a 100ms budget", took)
	}
}

// TestSettleInputSkipsNonTerminal keeps a piped tuios from waiting.
func TestSettleInputSkipsNonTerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if settleInput(r, w, time.Second) {
		t.Fatal("settleInput ran on a pipe")
	}
}

// TestSettleSequenceTurnsReportsOffBeforeDA1 pins the order the fence relies on.
func TestSettleSequenceTurnsReportsOffBeforeDA1(t *testing.T) {
	da1 := strings.Index(settleSequence, "\x1b[c")
	if da1 < 0 || da1 != len(settleSequence)-len("\x1b[c") {
		t.Fatalf("DA1 is not last in %q", settleSequence)
	}
	for _, mode := range []string{"1000", "1002", "1003", "1004", "1016", "2031"} {
		if i := strings.Index(settleSequence, "\x1b[?"+mode+"l"); i < 0 || i > da1 {
			t.Errorf("mode %s is not turned off before DA1", mode)
		}
	}
}
