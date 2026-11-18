package terminal

import (
	"regexp"
	"time"
)

// Reports still on the way when tuios exits.
//
// tuios asks its terminal for a report on every mouse motion (mode 1003), for
// focus changes, and for colour scheme changes. Bubble Tea stops reading input
// before it turns those reports off, and the terminal only stops sending them
// once it has read the request to stop. Over SSH that is a full round trip
// later. What the terminal sent in between waits in the tty. The shell then
// reads it as typed text, so a mouse move or a scroll during the exit puts a
// line of "[<35;42;7M" junk at the prompt. After Bubble Tea gives the terminal
// back its cooked mode, the tty also echoes each late report as it lands.
//
// SettleInput closes that gap. It takes the echo away again, asks the terminal
// to stop every report, and follows the request with DA1 (primary device
// attributes). The terminal answers requests in order, so every report it sent
// before it stopped arrives ahead of the DA1 answer. SettleInput reads and
// drops input up to and including that answer, and nothing after it.

// settleSequence turns off each report a tuios client turns on, then asks for
// DA1 as the fence.
const settleSequence = "\033[?1000l" + // Normal mouse tracking off
	"\033[?1002l" + // Button event tracking off
	"\033[?1003l" + // All motion tracking off
	"\033[?1004l" + // Focus reports off
	"\033[?1016l" + // SGR-pixel mouse reports off
	"\033[?2031l" + // Colour scheme reports off
	"\033[c" // DA1: the answer is the fence

// settleBudget bounds the wait for the DA1 answer. Every terminal answers DA1,
// so the wait is one round trip. The budget only matters for a terminal that
// went away.
const settleBudget = time.Second

// da1Answer matches a primary device attributes answer: CSI ? Ps ; ... c.
var da1Answer = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
