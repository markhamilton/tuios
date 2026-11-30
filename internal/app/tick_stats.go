package app

import (
	"fmt"
	"os"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/config"
)

// tickStats is the idle-cost regression guard's counter. Ticks is every
// TickerMsg handled; Work is those that ran the full maintenance scans (the
// idle diet skips the rest); Render is those that drew a frame. At idle Work
// and Render must stay flat while Ticks climbs.
type tickStats struct {
	Ticks  uint64
	Work   uint64
	Render uint64
	// Motion is every motion clock frame handled (see motion.go). With nothing
	// moving it stays at zero, because the clock is never armed.
	Motion uint64
	// Rail is every rebuild of the rail's rows, a frame the render cache
	// could not serve. A quiet folder refresh that changed nothing adds none.
	Rail uint64
	// TickerWakes is every time a frame woke Bubble Tea's frame ticker from
	// idle to the frame rate, and TickerSleeps every time the ticker went
	// idle. See noteFrame and idleFrameTicker.
	TickerWakes  uint64
	TickerSleeps uint64
	// AgentsTicks is every minute tick of the open agents view, and Cockpit
	// every frame of it drawn afresh, which an unchanged view never is.
	AgentsTicks uint64
	Cockpit     uint64
	// Why counts the work ticks by the first term of the idle gate that held
	// for each, so a run over budget says which term kept the gate open.
	Why [tickWhyCount]uint64
}

// The terms of the idle gate, in the order tickNeedsWork asks them.
const (
	tickWhyFrameRate = iota
	tickWhyNotification
	tickWhyAgentAlert
	tickWhyProgramAlert
	tickWhyPointer
	tickWhyCockpitHold
	tickWhyGesture
	tickWhyZen
	tickWhyListing
	tickWhyExited
	tickWhyOutput
	tickWhyManipulated
	tickWhyTitle
	tickWhyOther
	tickWhyCount
)

// tickWhyNames are the names the counters have in the stats file.
var tickWhyNames = [tickWhyCount]string{
	"whyFrameRate", "whyNotification", "whyAgentAlert", "whyProgramAlert",
	"whyPointer", "whyCockpitHold", "whyGesture", "whyZen", "whyListing",
	"whyExited", "whyOutput", "whyManipulated", "whyTitle", "whyOther",
}

// tickWorkReason names the first term of the idle gate that holds now. It
// asks the terms in tickNeedsWork's and tickPolledWork's order, and only a
// work tick calls it.
func (m *OS) tickWorkReason() int {
	switch {
	case m.tickAtFrameRate():
		return tickWhyFrameRate
	case len(m.Notifications) > 0:
		return tickWhyNotification
	case len(m.pendingAgentAlerts) > 0:
		return tickWhyAgentAlert
	case m.programAlertHeld():
		return tickWhyProgramAlert
	case m.pointerMotionPending:
		return tickWhyPointer
	case m.cockpitHoldDue(time.Now()):
		return tickWhyCockpitHold
	case len(m.Animations) > 0 || m.Dragging || m.Resizing || m.staleAnnounceHold():
		return tickWhyGesture
	case m.Settings.ZenMode == config.ZenModeMouse && m.zenHidden != m.zenBordersHidden(false):
		return tickWhyZen
	case m.DaemonClient != nil && m.DaemonClient.CacheGen() != m.sidebarTitleGen:
		return tickWhyListing
	}
	for _, w := range m.Windows {
		switch {
		case w == nil:
		case w.ProcessExited():
			return tickWhyExited
		case w.HasNewOutput.Load() || w.HasGraphicsOutput.Load():
			return tickWhyOutput
		case w.IsBeingManipulated:
			return tickWhyManipulated
		case m.railTitleDrifted(w):
			return tickWhyTitle
		}
	}
	return tickWhyOther
}

// TickStats returns the maintenance-tick counters (ticks, work, renders). The
// idle benchmark and idle e2e read these to assert idle ticks stay cheap.
func (m *OS) TickStats() (ticks, work, render uint64) {
	return m.tickStats.Ticks, m.tickStats.Work, m.tickStats.Render
}

// DumpTickStats writes the tick counters to the file named by TUIOS_STATS_FILE,
// if set. Called once on clean exit so the idle e2e can read cumulative work
// and render counts from a real run without an internal probe. With the same
// variable set, SIGUSR1 writes them too (see dumpTickStatsOnSignal), which is
// how a test reads the counts at both ends of an idle window.
func (m *OS) DumpTickStats() {
	path := os.Getenv("TUIOS_STATS_FILE")
	if path == "" {
		return
	}
	st := m.tickStats
	line := fmt.Appendf(nil, "ticks=%d work=%d render=%d rail=%d motion=%d tickerWakes=%d tickerSleeps=%d agentsTicks=%d cockpit=%d",
		st.Ticks, st.Work, st.Render, st.Rail, st.Motion, st.TickerWakes, st.TickerSleeps, st.AgentsTicks, st.Cockpit)
	for i, n := range st.Why {
		if n > 0 {
			line = fmt.Appendf(line, " %s=%d", tickWhyNames[i], n)
		}
	}
	_ = os.WriteFile(path, append(line, '\n'), 0o600)
}

// tickStatsDumpMsg asks Update to write the tick counters now. See
// dumpTickStatsOnSignal.
type tickStatsDumpMsg struct{}
