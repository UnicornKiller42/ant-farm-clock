package clock

import "testing"

func TestAntsStartOutsideTheFarm(t *testing.T) {
	s := NewSim(func() (int, int) { return 12, 34 })
	ants := s.Ants()
	if len(ants) == 0 {
		t.Fatal("no ants")
	}
	for i, a := range ants {
		if a.X >= 0 && a.X <= CanvasW {
			t.Errorf("ant %d starts inside the farm at x=%.1f", i, a.X)
		}
	}
}

func TestLegsWiggleWhileWalking(t *testing.T) {
	s := NewSim(func() (int, int) { return 12, 34 })
	before := s.Ants()[0].Leg
	s.Step(0.1)
	after := s.Ants()[0].Leg
	if after == before {
		t.Fatal("leg phase did not advance")
	}
}

func TestAntsCarryGrainsInFromTheEdges(t *testing.T) {
	s := NewSim(func() (int, int) { return 12, 0 })
	sawCarry := false
	sawInside := false
	for i := 0; i < 240; i++ {
		s.Step(1.0 / 60)
		for _, a := range s.Ants() {
			if !a.Carrying {
				continue
			}
			sawCarry = true
			if a.X > 0 && a.X < CanvasW {
				sawInside = true
			}
		}
		if sawCarry && sawInside {
			return
		}
	}
	t.Fatalf("ants carrying inside the farm: carry=%v inside=%v", sawCarry, sawInside)
}

func TestAntsFinishTheCurrentTime(t *testing.T) {
	times := [][2]int{{0, 0}, {12, 34}, {23, 59}}
	for _, tm := range times {
		tm := tm
		s := NewSim(func() (int, int) { return tm[0], tm[1] })
		mustSettle(t, s, 10)
		h, m, ok := s.VisibleTime()
		if !ok || h != tm[0] || m != tm[1] {
			t.Fatalf("built %02d:%02d, visible %02d:%02d ok=%v", tm[0], tm[1], h, m, ok)
		}
		assertPlacedMatches(t, s, tm[0], tm[1])
	}
}

func TestDigitalReadoutTracksTheMinute(t *testing.T) {
	cur := [2]int{9, 5}
	s := NewSim(func() (int, int) { return cur[0], cur[1] })
	if got := s.Snap().Text; got != "" {
		t.Fatalf("readout %q before the clock is read", got)
	}
	s.Step(1.0 / 60)
	if s.Settled() {
		t.Fatal("the sand was already finished on the first step")
	}
	if got := s.Snap().Text; got != "09:05" {
		t.Fatalf("readout %q while the ants are still building, want 09:05", got)
	}
	cur = [2]int{9, 6}
	s.Step(1.0 / 60)
	if s.Settled() {
		t.Fatal("the sand settled in the same step as the minute change")
	}
	if got := s.Snap().Text; got != "09:06" {
		t.Fatalf("readout %q just after the minute changed, want 09:06", got)
	}
}

func TestReadoutMatchesSettledSand(t *testing.T) {
	for _, tm := range [][2]int{{0, 0}, {9, 5}, {23, 59}} {
		tm := tm
		s := NewSim(func() (int, int) { return tm[0], tm[1] })
		mustSettle(t, s, 10)
		h, m, ok := s.VisibleTime()
		if !ok {
			t.Fatalf("%02d:%02d sand is not a readable time", tm[0], tm[1])
		}
		want, err := Format(h, m)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Snap().Text; got != want {
			t.Fatalf("readout %q, sand shows %q", got, want)
		}
	}
}

func TestMinuteChangeRewritesTheDigits(t *testing.T) {
	cur := [2]int{23, 59}
	s := NewSim(func() (int, int) { return cur[0], cur[1] })
	mustSettle(t, s, 10)
	cur = [2]int{0, 0}
	s.Step(1.0 / 60)
	if s.Settled() {
		t.Fatal("clock stayed settled across the minute change")
	}
	mustSettle(t, s, 10)
	h, m, ok := s.VisibleTime()
	if !ok || h != 0 || m != 0 {
		t.Fatalf("after midnight visible %02d:%02d ok=%v", h, m, ok)
	}
	assertPlacedMatches(t, s, 0, 0)
}

func TestSharedGrainsStayPutWhenTheMinuteChanges(t *testing.T) {
	cur := [2]int{11, 11}
	s := NewSim(func() (int, int) { return cur[0], cur[1] })
	mustSettle(t, s, 10)
	rm, add, err := Changed(11, 11, 11, 17)
	if err != nil {
		t.Fatal(err)
	}
	cur = [2]int{11, 17}
	s.Step(1.0 / 60)
	placed := map[string]bool{}
	for _, id := range s.PlacedIDs() {
		placed[id] = true
	}
	leaving := map[string]bool{}
	for _, p := range rm {
		leaving[p.ID] = true
	}
	before, err := Layout(11, 11)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range before {
		if leaving[p.ID] {
			continue
		}
		if !placed[p.ID] {
			t.Errorf("shared grain %s was picked up", p.ID)
		}
	}
	for _, p := range add {
		if placed[p.ID] {
			t.Errorf("new grain %s was placed instantly", p.ID)
		}
	}
	mustSettle(t, s, 10)
	assertPlacedMatches(t, s, 11, 17)
}

func mustSettle(t *testing.T, s *Sim, seconds float64) {
	t.Helper()
	dt := 1.0 / 60
	steps := int(seconds / dt)
	for i := 0; i < steps; i++ {
		s.Step(dt)
		if s.Settled() {
			t.Logf("settled in %.2fs", float64(i+1)*dt)
			return
		}
	}
	t.Fatalf("ants had not finished after %.0fs (%d grains placed)", seconds, len(s.PlacedIDs()))
}

func assertPlacedMatches(t *testing.T, s *Sim, hour, minute int) {
	t.Helper()
	want, err := Layout(hour, minute)
	if err != nil {
		t.Fatal(err)
	}
	got := s.PlacedIDs()
	if len(got) != len(want) {
		t.Fatalf("%02d:%02d placed %d grains, layout has %d", hour, minute, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i].ID {
			t.Fatalf("placed[%d]=%s, want %s", i, got[i], want[i].ID)
		}
	}
}

func TestNewSimFollowsTheLiveClock(t *testing.T) {
	s := NewSim(func() (int, int) { return 8, 15 })
	if !s.Following() {
		t.Fatal("a new farm should follow the current time")
	}
	if s.Snap().Following != s.Following() {
		t.Fatal("snapshot following did not match the farm")
	}
}

func TestSetTimeIgnoresTheLiveClock(t *testing.T) {
	cur := [2]int{8, 15}
	s := NewSim(func() (int, int) { return cur[0], cur[1] })
	s.Step(1.0 / 60)
	if err := s.SetTime(14, 30); err != nil {
		t.Fatal(err)
	}
	if s.Following() || s.Snap().Following {
		t.Fatal("the farm still followed the current time after a time was set")
	}
	if got := s.Snap().Text; got != "14:30" {
		t.Fatalf("readout %q just after setting 14:30", got)
	}
	cur = [2]int{8, 16}
	for i := 0; i < 30; i++ {
		s.Step(1.0 / 60)
	}
	if got := s.Snap().Text; got != "14:30" {
		t.Fatalf("readout %q after the live clock moved, want 14:30", got)
	}
	mustSettle(t, s, 10)
	h, m, ok := s.VisibleTime()
	if !ok || h != 14 || m != 30 {
		t.Fatalf("built set time, visible %02d:%02d ok=%v", h, m, ok)
	}
	assertPlacedMatches(t, s, 14, 30)
}

func TestSetTimeRejectsImpossibleTimes(t *testing.T) {
	s := NewSim(func() (int, int) { return 8, 15 })
	s.Step(1.0 / 60)
	if err := s.SetTime(24, 0); err == nil {
		t.Fatal("SetTime accepted 24:00")
	}
	if !s.Following() {
		t.Fatal("a rejected time stopped the farm from following the clock")
	}
	if got := s.Snap().Text; got != "08:15" {
		t.Fatalf("readout %q after a rejected time, want 08:15", got)
	}
}

func TestStepMinuteWrapsTheDayAndHoldsTheTime(t *testing.T) {
	s := NewSim(func() (int, int) { return 23, 59 })
	s.Step(1.0 / 60)
	if err := s.StepMinute(1); err != nil {
		t.Fatal(err)
	}
	if s.Following() {
		t.Fatal("stepping a minute left the farm on the current time")
	}
	if got := s.Snap().Text; got != "00:00" {
		t.Fatalf("readout %q after 23:59 plus one minute, want 00:00", got)
	}
	if err := s.StepMinute(-1); err != nil {
		t.Fatal(err)
	}
	if got := s.Snap().Text; got != "23:59" {
		t.Fatalf("readout %q after midnight minus one minute, want 23:59", got)
	}
}

func TestFollowNowReturnsToTheLiveClock(t *testing.T) {
	cur := [2]int{8, 15}
	s := NewSim(func() (int, int) { return cur[0], cur[1] })
	if err := s.SetTime(14, 30); err != nil {
		t.Fatal(err)
	}
	mustSettle(t, s, 10)
	s.FollowNow()
	if !s.Following() || !s.Snap().Following {
		t.Fatal("the farm did not return to the current time")
	}
	if s.Settled() {
		t.Fatal("the sand stayed on the set time in the same step as returning to now")
	}
	if got := s.Snap().Text; got != "08:15" {
		t.Fatalf("readout %q after returning to now, want 08:15", got)
	}
	mustSettle(t, s, 10)
	h, m, ok := s.VisibleTime()
	if !ok || h != 8 || m != 15 {
		t.Fatalf("after now visible %02d:%02d ok=%v", h, m, ok)
	}
	assertPlacedMatches(t, s, 8, 15)
	cur = [2]int{8, 16}
	s.Step(1.0 / 60)
	if got := s.Snap().Text; got != "08:16" {
		t.Fatalf("readout %q after the minute changed, want 08:16", got)
	}
	mustSettle(t, s, 10)
	assertPlacedMatches(t, s, 8, 16)
}
