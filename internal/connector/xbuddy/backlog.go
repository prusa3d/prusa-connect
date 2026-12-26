package xbuddy

import (
	"slices"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

const (
	// jobState is the one path a telemetry frame reaches beyond its own keys:
	// the job's state, which reportJobState writes on every frame once a job is
	// named.
	jobState = 1

	// chamberReadings is what the chamber queues outside its block: its target
	// (chamberTargetPath). Its temperature has a slot of its own.
	chamberReadings = 1
)

// telemetryFrame is the most state patches one telemetry frame puts on the
// queue for a printer with the given number of heads: every top-level path,
// the job's state, the chamber's target and block, and every reading the tree
// shape carries for each head. The chamber's temperature and a head's activity
// and feeder are reserved paths and take no room on the queue.
func telemetryFrame(heads int) int {
	chamber := len(chamberPaths) + chamberReadings

	return len(telemetryPaths) + jobState + chamber + heads*len(treeTelemetryMembers)
}

// mostHeads is the most heads any model in headCounts is built with. A model
// this driver has no figures for is sized as that one.
func mostHeads() int {
	most := 1
	for _, sizes := range headCounts {
		most = max(most, slices.Max(sizes))
	}

	return most
}

// patchBacklogFor bounds the inbox for this model. The pump can hold another
// inbox of patches and one extra slot in its current batch.
//
// report puts a whole telemetry frame on the queue at once, faster than the
// host takes it off, so the queue holds one full frame of the model's own with
// a quarter on top. An INDX with eight heads sends more than patchBacklog in
// one frame.
//
// It is never smaller than patchBacklog. A printer with one head gets
// patchBacklog, which bounds how stale its tree can grow when the host is
// behind. A model with no figures is sized as the model with the most heads: a
// larger queue costs memory for a few dozen patches, and a smaller one drops
// telemetry on every frame.
func patchBacklogFor(model string) int {
	heads, known := headsOf(model)
	if !known {
		heads = mostHeads()
	}

	frame := telemetryFrame(heads)

	return max(patchBacklog, frame+frame/4)
}

// slotTurn is where patchPump stands in its turns between the slots and the queue.
type slotTurn struct {
	last string // the slot path sent last in this round, empty between rounds
	// run[next:filled] is what is still to send of the queued patches taken after a round. It is made once, for
	// a session that needs it, with room for a full queue and one slot.
	run          []connectorapi.StatePatch
	next, filled int
}

// push adds a patch to the run.
func (t *slotTurn) push(patch connectorapi.StatePatch) {
	t.run[t.filled] = patch
	t.filled++
}

// pop removes the next patch of the run, and keeps no reference to its value.
func (t *slotTurn) pop() (connectorapi.StatePatch, bool) {
	if t.next == t.filled {
		return connectorapi.StatePatch{}, false
	}

	patch := t.run[t.next]
	t.run[t.next] = connectorapi.StatePatch{}
	t.next++

	return patch, true
}

// patchPump is the only writer to patches, and therefore the only thing that
// closes it. Closing from Close while a reader was writing is the race this
// shape removes rather than guards.
//
// A dialog slot goes before everything else. The other slots can refill on
// every frame, so they take turns with the queue. See Session.takeReserved.
func (s *Session) patchPump() {
	defer close(s.patches)

	var turn slotTurn

	for {
		patch, waiting := s.takeReserved(&turn)
		if !waiting {
			patch, waiting = turn.pop()
		}

		if !waiting {
			select {
			case <-s.done:
				return
			case <-s.filled:
				continue
			case patch = <-s.inbox:
			}
		}

		if !s.send(patch) {
			return
		}
	}
}

// takeReserved removes the next patch that goes from a slot: the dialog first,
// in the order dialogPaths gives, so one dialog reaches the host the same way
// twice.
//
// The other slots go in rounds, in path order, and each at most once in a
// round. After a round, a run of queued patches is taken off the queue and goes
// before the next one, so a slot that refills cannot hold back another
// slot or the queue. Taking them together matters: a full queue drops its oldest
// patch, and a slow host reading its head could meet the same path every time.
//
// This does not promise every queued path. A host that stays behind still loses
// what a full queue drops, and a printer whose slots do not refill gets no run.
func (s *Session) takeReserved(turn *slotTurn) (connectorapi.StatePatch, bool) {
	s.reservedMu.Lock()
	defer s.reservedMu.Unlock()

	if len(s.reserved) == 0 && turn.last == "" {
		return connectorapi.StatePatch{}, false
	}

	for _, path := range dialogPaths {
		patch, waiting := s.reserved[path]
		if !waiting {
			continue
		}

		delete(s.reserved, path)

		return patch, true
	}

	if turn.next < turn.filled {
		return connectorapi.StatePatch{}, false
	}

	path := s.slotAfter(turn.last)
	if path == "" && turn.last != "" {
		turn.last = ""
		s.takeRun(turn)

		if turn.filled > 0 {
			return connectorapi.StatePatch{}, false
		}

		path = s.slotAfter("")
	}

	patch, waiting := s.reserved[path]
	if waiting {
		turn.last = path
		delete(s.reserved, path)
	}

	return patch, waiting
}

// slotAfter is the first path after last that has a patch waiting, or empty. The
// caller holds reservedMu.
func (s *Session) slotAfter(last string) string {
	first := ""
	for path := range s.reserved {
		if path > last && (first == "" || path < first) {
			first = path
		}
	}

	return first
}

// takeRun moves the oldest queued patches into the turn's run, which is empty. What waits in a slot for the same
// path, such as a removal an INFO wrote, goes in just before the queued patch, so the newer
// value does not go first. It never waits. The caller holds reservedMu.
func (s *Session) takeRun(turn *slotTurn) {
	turn.next, turn.filled = 0, 0

	// What arrives from here on waits for the next run.
	queued := len(s.inbox)
	if queued > 0 && turn.run == nil {
		turn.run = make([]connectorapi.StatePatch, cap(s.inbox)+1)
	}

	// A queued patch can bring its slot, so it needs room for two.
	for ; queued > 0 && turn.filled+1 < len(turn.run); queued-- {
		select {
		case patch := <-s.inbox:
			if slot, waiting := s.reserved[patch.Path]; waiting {
				delete(s.reserved, patch.Path)
				turn.push(slot)
			}

			turn.push(patch)
		default:
			return
		}
	}
}

// send hands one patch to the host, and reports false when the session ended first.
func (s *Session) send(patch connectorapi.StatePatch) bool {
	select {
	case s.patches <- patch:
		return true
	case <-s.done:
		return false
	}
}
