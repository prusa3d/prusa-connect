package xbuddy

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
)

// A CORE One's chamber block lands at the chamber's two paths. The frame is
// the firmware's own shape (Prusa-Firmware-Buddy, src/connect/render.cpp): the
// reading with one decimal, the target whole, and the fans and the light
// beside them.
func TestAChamberBlockLandsAtTheChamberPaths(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"PRINTING","temp_bed":100.0,"chamber":{"temp":38.4,"target_temp":45,`+
		`"fan_1_rpm":3200,"fan_2_rpm":3100,"fan_pwm_target":-1,"led_intensity":100}}`)
	printer.awaitDialogTree(t, map[string]string{
		chamberTempPath: "38.4", chamberTargetPath: "45",
		"/chamber/fan_pwm_target": "-1", "/chamber/fan_1_rpm": "3200", "/chamber/fan_2_rpm": "3100",
		"/chamber/led_intensity": "100",
	})

	// A reduced frame has no chamber block, and the reading stands.
	printer.text(t, `{"state":"PRINTING","progress":12}`)
	printer.awaitDialogTree(t, map[string]string{"/job/progress": "12"})

	if held := printer.dialogValue(chamberTempPath); held != "38.4" {
		t.Errorf("%s reads %s after frames with no chamber block, want 38.4", chamberTempPath, held)
	}
}

// A target of 0 is no target, and stays 0 as the bed's does. A reading of 0 is
// the firmware's stand-in for no reading, so the node goes.
func TestAChamberZeroIsNoTargetAndNoReading(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","chamber":{"temp":24.0,"target_temp":40}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "24.0", chamberTargetPath: "40"})

	printer.text(t, `{"state":"IDLE","chamber":{"temp":0.0,"target_temp":0}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "null", chamberTargetPath: "0"})
}

// An XL with its enclosure on reports the enclosure's air at the chamber's
// reading, and no target, because it does not heat the enclosure.
func TestAnEnclosureBlockIsTheChamberReading(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","enclosure":{"temp":31,"fan_rpm":1500,"time_in_use":3600}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "31"})

	if got := printer.dialogPatchCount(chamberTargetPath); got != 0 {
		t.Errorf("an enclosure block wrote %d patches at %s, and it carries no target", got, chamberTargetPath)
	}
}

// A block that is not an object, or a value that is not a number, is skipped
// and leaves the session serving.
func TestAMalformedChamberBlockIsSkipped(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","chamber":"hot"}`)
	printer.text(t, `{"state":"IDLE","chamber":{"temp":"warm","target_temp":35}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTargetPath: "35"})

	if got := printer.dialogPatchCount(chamberTempPath); got != 0 {
		t.Errorf("%d patches arrived at %s from blocks with no numeric reading", got, chamberTempPath)
	}
}

// An XL whose enclosure is switched off stops sending the block. The next full
// frame, the one with temp_bed, has none, and the reading goes. A reduced frame
// in between leaves it standing.
func TestAnEnclosureSwitchedOffTakesItsReadingAway(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","temp_bed":25.0,"enclosure":{"temp":31,"fan_rpm":1500,"time_in_use":3600}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "31"})

	printer.text(t, `{"state":"IDLE","progress":0}`)
	printer.text(t, `{"state":"IDLE","temp_bed":24.0}`)
	printer.awaitDialogTree(t, map[string]string{
		bedPath: "24.0", chamberTempPath: "null",
		"/enclosure/fan_rpm": "null", "/enclosure/filter_time_used_s": "null",
	})
}

func TestEnclosureShutdownSurvivesDroppedPatches(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := queuedSession(t)
		readings := map[string]string{}

		on := telemetry(t, []byte(`{"state":"IDLE","temp_bed":25,`+
			`"enclosure":{"temp":31,"fan_rpm":1500,"time_in_use":3600}}`))
		off := telemetry(t, []byte(`{"state":"IDLE","temp_bed":24}`))
		feed(session, on)
		drainReadings(session, readings)
		require.Equal(t, "31", readings[chamberTempPath])
		require.Equal(t, "1500", readings[enclosureFanPath])
		require.Equal(t, "3600", readings[filterTimePath])

		// The host stops reading long enough to lose the only full frame without an enclosure.
		feed(session, off)

		reduced := telemetry(t, []byte(`{"state":"IDLE","progress":0}`))
		for range backloggedFrames {
			feed(session, reduced)
		}

		require.Positive(t, session.Dropped())
		drainReadings(session, readings)
		require.Equal(t, "null", readings[chamberTempPath])
		require.Equal(t, "null", readings[enclosureFanPath])
		require.Equal(t, "null", readings[filterTimePath])

		feed(session, on)
		drainReadings(session, readings)
		require.Equal(t, "1500", readings[enclosureFanPath])
		feed(session, off)
		drainReadings(session, readings)
		require.Equal(t, "null", readings[enclosureFanPath])

		clear(readings)
		feed(session, off)
		drainReadings(session, readings)
		require.NotContains(t, readings, enclosureFanPath)
		require.NotContains(t, readings, filterTimePath)
		require.NotContains(t, readings, chamberTempPath)
	})
}

// drainReadings takes every patch the session wrote, and a path written twice keeps its last value, which is
// what the host keeps. It runs in a synctest bubble, as toolPatches does.
func drainReadings(s *Session, readings map[string]string) {
	for {
		synctest.Wait()

		select {
		case patch := <-s.State():
			readings[patch.Path] = string(patch.Value)
		default:
			return
		}
	}
}

// A removal waits in a slot, so a backlog cannot lose it, and a delivered one is not sent again.
func TestARemovalSurvivesABacklogAndIsSentOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := queuedSession(t)
		readings := map[string]string{}
		send := func(frame string) { feed(session, telemetry(t, []byte(frame))) }
		backlog := func() {
			for range backloggedFrames {
				send(`{"state":"IDLE","progress":0}`)
			}
		}

		send(`{"state":"IDLE","temp_bed":25,"enclosure":{"temp":31,"fan_rpm":1500,"time_in_use":3600}}`)
		drainReadings(session, readings)

		send(`{"state":"IDLE","temp_bed":25,"enclosure":{"temp":0}}`)
		backlog()
		require.Positive(t, session.Dropped())
		drainReadings(session, readings)
		require.Equal(t, "null", readings[chamberTempPath])

		// A later drop does not send the delivered removal again, and a new 0 is not lost.
		clear(readings)
		send(`{"state":"IDLE","temp_bed":24}`)
		send(`{"state":"IDLE","temp_bed":24,"enclosure":{"fan_rpm":0}}`)
		backlog()
		drainReadings(session, readings)
		require.NotContains(t, readings, chamberTempPath)
		require.Equal(t, "0", readings[enclosureFanPath])
		require.Equal(t, "null", readings[filterTimePath])
	})
}

// A host that stays behind still hears every slot while tool and enclosure slots refill on each frame. It also
// hears the newest queued values of this small frame.
func TestRefilledSlotsDoNotHoldTheQueueOrEachOther(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := queuedSession(t)

		const slot = `"slot":{"active":1,"1":{"material":"PLA","temp":215,"fan_print":0,"fan_hotend":8000}}`

		before := telemetry(t, []byte(`{"state":"IDLE","progress":0,"temp_bed":25,`+
			`"enclosure":{"temp":31,"fan_rpm":1500,"time_in_use":3600},`+slot+`}`))
		after := telemetry(t, []byte(`{"state":"PRINTING","progress":10,"temp_bed":90,`+
			`"enclosure":{"temp":35,"fan_rpm":1200,"time_in_use":3900},`+slot+`}`))
		readings := map[string]string{}

		// The host takes one patch for each frame, far fewer than one frame writes.
		for frame := range 500 {
			if frame < 100 {
				feed(session, before)
			} else {
				feed(session, after)
			}

			synctest.Wait()

			patch := <-session.State()
			readings[patch.Path] = string(patch.Value)
		}

		require.Subset(t, readings, map[string]string{
			"/state": `"PRINTING"`, "/job/progress": "10", bedPath: "90",
			chamberTempPath: "35", enclosureFanPath: "1200", filterTimePath: "3900",
		})
	})
}

// The XL frame reports two heads. A slow host still receives the state, progress and bed temperature
// even when every frame fills the enclosure slots.
func TestAHostBehindAFullXLFrameStillHearsTheNewestValues(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		identity := queuedIdentity
		identity.Model = "XL"
		session := newSession(settings{identity: identity, storage: defaultStorage})
		t.Cleanup(func() { _ = session.Close() })

		// The recorded frame carries the tools. The rest of a full frame goes in front of them.
		tools := string(fixtureFrame(t, "telemetry-xl.json", nil))[1:]
		full := func(values string) inboundMessage {
			return telemetry(t, []byte(`{`+values+`,"target_bed":90,"speed":100,"flow":100,`+
				`"enclosure":{"temp":35,"fan_rpm":1200,"time_in_use":3900},`+tools))
		}
		before := full(`"state":"IDLE","progress":0,"temp_bed":25`)
		after := full(`"state":"PRINTING","progress":10,"temp_bed":90`)
		readings := map[string]string{}

		// The host takes 15 patches for each frame, fewer than one frame writes.
		for frame := range 350 {
			if frame < 100 {
				feed(session, before)
			} else {
				feed(session, after)
			}

			synctest.Wait()

			for range 15 {
				patch := <-session.State()
				readings[patch.Path] = string(patch.Value)

				synctest.Wait()
			}
		}

		require.Subset(t, readings, map[string]string{"/state": `"PRINTING"`, "/job/progress": "10", bedPath: "90"})
	})
}

// The XL can report the fan and filter while it has no temperature estimate.
func TestEnclosureCountersWithoutTemperature(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","temp_bed":25,"enclosure":{"temp":0,"fan_rpm":0,"time_in_use":0}}`)
	printer.awaitDialogTree(t, map[string]string{
		chamberTempPath: "null", "/enclosure/fan_rpm": "0", "/enclosure/filter_time_used_s": "0",
	})

	printer.text(t, `{"state":"IDLE","progress":0}`)
	printer.text(t, `{"state":"IDLE","temp_bed":26,"enclosure":{"fan_rpm":1500,"time_in_use":null}}`)
	printer.text(t, `{"state":"IDLE","enclosure":{"fan_rpm":-1,"time_in_use":12.5}}`)
	printer.text(t, `{"state":"IDLE","enclosure":{"fan_rpm":4294967296,"time_in_use":4294967296}}`)
	printer.text(t, `{"state":"IDLE","progress":1}`)
	printer.awaitDialogTree(t, map[string]string{"/job/progress": "1"})

	if got := printer.dialogValue("/enclosure/fan_rpm"); got != "1500" {
		t.Errorf("fan speed after a negative reading is %q, want 1500", got)
	}

	if got := printer.dialogValue("/enclosure/filter_time_used_s"); got != "0" {
		t.Errorf("filter time after a reduced frame and invalid counters is %q, want 0", got)
	}

	// A filter change sets the time back to 0, also in a frame with no temperature.
	printer.text(t, `{"state":"IDLE","enclosure":{"time_in_use":7200}}`)
	printer.awaitDialogTree(t, map[string]string{"/enclosure/filter_time_used_s": "7200"})
	printer.text(t, `{"state":"IDLE","enclosure":{"time_in_use":0}}`)
	printer.awaitDialogTree(t, map[string]string{"/enclosure/filter_time_used_s": "0"})

	printer.text(t, `{"state":"IDLE","temp_bed":24}`)
	printer.awaitDialogTree(t, map[string]string{
		"/enclosure/fan_rpm": "null", "/enclosure/filter_time_used_s": "null",
	})
}

// A machine with no chamber gets no chamber node from its full frames.
func TestAFullFrameWithNoChamberWritesNothingThere(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","temp_bed":25.0}`)
	printer.text(t, `{"state":"IDLE","temp_bed":26.0}`)
	printer.awaitDialogTree(t, map[string]string{bedPath: "26.0"})

	for _, path := range []string{chamberTempPath, enclosureFanPath, filterTimePath} {
		if got := printer.dialogPatchCount(path); got != 0 {
			t.Errorf("%d patches arrived at %s from a machine with no chamber", got, path)
		}
	}
}

// A null in the block is no value, so it writes nothing.
func TestANullInTheChamberBlockIsSkipped(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	printer.text(t, `{"state":"IDLE","chamber":{"temp":24.0,"target_temp":40}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "24.0", chamberTargetPath: "40"})

	printer.text(t, `{"state":"IDLE","chamber":{"temp":25.0,"target_temp":null}}`)
	printer.awaitDialogTree(t, map[string]string{chamberTempPath: "25.0"})

	if held := printer.dialogValue(chamberTargetPath); held != "40" {
		t.Errorf("%s reads %s after a null target, want 40", chamberTargetPath, held)
	}
}
