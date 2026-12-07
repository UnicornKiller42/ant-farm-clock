package clock

import (
	"fmt"
	"sort"
	"testing"
)

func TestFormatHoursAndMinutes(t *testing.T) {
	cases := []struct {
		hour, minute int
		want         string
	}{
		{0, 0, "00:00"},
		{9, 5, "09:05"},
		{12, 34, "12:34"},
		{23, 59, "23:59"},
	}
	for _, c := range cases {
		got, err := Format(c.hour, c.minute)
		if err != nil {
			t.Fatalf("Format(%d, %d): %v", c.hour, c.minute, err)
		}
		if got != c.want {
			t.Errorf("Format(%d, %d) = %q, want %q", c.hour, c.minute, got, c.want)
		}
	}
	for _, c := range [][2]int{{-1, 0}, {24, 0}, {0, -1}, {0, 60}} {
		if _, err := Format(c[0], c[1]); err == nil {
			t.Errorf("Format(%d, %d) accepted an impossible time", c[0], c[1])
		}
	}
}

func TestParseHoursAndMinutes(t *testing.T) {
	cases := []struct {
		text         string
		hour, minute int
	}{
		{"00:00", 0, 0},
		{"9:05", 9, 5},
		{"09:05", 9, 5},
		{" 12:34 ", 12, 34},
		{"23:59", 23, 59},
	}
	for _, c := range cases {
		h, m, err := Parse(c.text)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.text, err)
		}
		if h != c.hour || m != c.minute {
			t.Errorf("Parse(%q) = %02d:%02d, want %02d:%02d", c.text, h, m, c.hour, c.minute)
		}
	}
	for _, text := range []string{"", "12", "12:3", "12:345", "24:00", "12:60", "-1:00", "+9:05", "1e:00", "ab:cd", "12-34"} {
		if _, _, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) accepted an impossible time", text)
		}
	}
}

func TestLayoutRejectsOutOfRange(t *testing.T) {
	cases := [][2]int{{-1, 0}, {24, 0}, {0, -1}, {0, 60}, {24, 60}}
	for _, c := range cases {
		if _, err := Layout(c[0], c[1]); err == nil {
			t.Errorf("Layout(%d, %d) accepted an impossible time", c[0], c[1])
		}
		if _, _, err := Changed(c[0], c[1], 0, 0); err == nil {
			t.Errorf("Changed(%d, %d, 0, 0) accepted an impossible time", c[0], c[1])
		}
		if _, _, err := Changed(0, 0, c[0], c[1]); err == nil {
			t.Errorf("Changed(0, 0, %d, %d) accepted an impossible time", c[0], c[1])
		}
	}
}

func TestLayoutSegmentMasks(t *testing.T) {
	want := map[int][]int{
		0: {0, 1, 2, 3, 4, 5},
		1: {1, 2},
		2: {0, 1, 3, 4, 6},
		3: {0, 1, 2, 3, 6},
		4: {1, 2, 5, 6},
		5: {0, 2, 3, 5, 6},
		6: {0, 2, 3, 4, 5, 6},
		7: {0, 1, 2},
		8: {0, 1, 2, 3, 4, 5, 6},
		9: {0, 1, 2, 3, 5, 6},
	}
	for digit, segs := range want {
		ps, err := Layout(10, digit)
		if err != nil {
			t.Fatalf("Layout(10, %d): %v", digit, err)
		}
		got := map[int]int{}
		for _, p := range ps {
			if p.Digit != 3 {
				continue
			}
			got[p.Segment]++
			if p.Grain < 0 || p.Grain >= GrainsPerSegment {
				t.Errorf("digit %d grain index %d", digit, p.Grain)
			}
			wantID := fmt.Sprintf("d3-s%d-g%d", p.Segment, p.Grain)
			if p.ID != wantID {
				t.Errorf("id %q, want %q", p.ID, wantID)
			}
		}
		if len(got) != len(segs) {
			t.Errorf("digit %d segments %v, want %v", digit, got, segs)
		}
		for _, seg := range segs {
			if got[seg] != GrainsPerSegment {
				t.Errorf("digit %d segment %d has %d grains, want %d", digit, seg, got[seg], GrainsPerSegment)
			}
		}
	}
}

func TestLayoutLeadingZero(t *testing.T) {
	ps, err := Layout(9, 5)
	if err != nil {
		t.Fatal(err)
	}
	got := [4]map[int]bool{}
	for i := range got {
		got[i] = map[int]bool{}
	}
	for _, p := range ps {
		if p.Digit < 0 {
			continue
		}
		got[p.Digit][p.Segment] = true
	}
	// 09:05 -> digits 0, 9, 0, 5
	if !sameSegs(got[0], []int{0, 1, 2, 3, 4, 5}) || !sameSegs(got[2], []int{0, 1, 2, 3, 4, 5}) {
		t.Fatalf("leading zeros missing: %#v %#v", got[0], got[2])
	}
	if !sameSegs(got[1], []int{0, 1, 2, 3, 5, 6}) {
		t.Fatalf("hour ones: %#v", got[1])
	}
	if !sameSegs(got[3], []int{0, 2, 3, 5, 6}) {
		t.Fatalf("minute ones: %#v", got[3])
	}
}

func TestLayoutGrainsStayInsideDigit(t *testing.T) {
	ps, err := Layout(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) == 0 {
		t.Fatal("no pieces")
	}
	for _, p := range ps {
		if p.Digit < 0 {
			continue
		}
		ox, oy := DigitOrigin(p.Digit)
		if p.X-p.W/2 < ox-0.01 || p.X+p.W/2 > ox+DigitW+0.01 || p.Y-p.H/2 < oy-0.01 || p.Y+p.H/2 > oy+DigitH+0.01 {
			t.Errorf("%s grain extends outside digit box: origin (%.1f,%.1f) center (%.1f,%.1f) size %.1fx%.1f", p.ID, ox, oy, p.X, p.Y, p.W, p.H)
		}
	}
}

func TestPieceCentersAreSeparated(t *testing.T) {
	ps, err := Layout(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			dx := ps[i].X - ps[j].X
			dy := ps[i].Y - ps[j].Y
			if dx*dx+dy*dy < 10*10 {
				t.Errorf("%s and %s are closer than 10px", ps[i].ID, ps[j].ID)
			}
		}
	}
}

func TestLayoutIsDeterministicAndSorted(t *testing.T) {
	a, err := Layout(23, 59)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Layout(23, 59)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatalf("len %d vs %d", len(a), len(b))
	}
	ids := make([]string, len(a))
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("piece %d differs", i)
		}
		ids[i] = a[i].ID
	}
	if !sort.StringsAreSorted(ids) {
		t.Fatal("layout is not sorted by id")
	}
}

func TestColonAlwaysPresentAndStable(t *testing.T) {
	var first []Piece
	for i, tm := range [][2]int{{0, 0}, {11, 11}, {23, 59}} {
		ps, err := Layout(tm[0], tm[1])
		if err != nil {
			t.Fatal(err)
		}
		var colons []Piece
		for _, p := range ps {
			if p.Digit == -1 {
				colons = append(colons, p)
			}
		}
		if len(colons) != 2 {
			t.Fatalf("%02d:%02d has %d colon grains", tm[0], tm[1], len(colons))
		}
		r1x, _ := DigitOrigin(1)
		r1x += DigitW
		l2x, top := DigitOrigin(2)
		for _, p := range colons {
			if p.X <= r1x || p.X >= l2x {
				t.Errorf("colon %s x=%.1f not between hours and minutes (%.1f, %.1f)", p.ID, p.X, r1x, l2x)
			}
			if p.Y < top || p.Y > top+DigitH {
				t.Errorf("colon %s y=%.1f outside digit band", p.ID, p.Y)
			}
		}
		if i == 0 {
			first = colons
			continue
		}
		if len(first) != len(colons) || first[0] != colons[0] || first[1] != colons[1] {
			t.Fatalf("colon moved between times")
		}
	}
	rm, add, err := Changed(0, 0, 23, 59)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range append(append([]Piece{}, rm...), add...) {
		if p.Digit < 0 {
			t.Fatalf("colon grain %s changed", p.ID)
		}
	}
}

func TestSameMinuteChangesNothing(t *testing.T) {
	rm, add, err := Changed(12, 34, 12, 34)
	if err != nil {
		t.Fatal(err)
	}
	if len(rm) != 0 || len(add) != 0 {
		t.Fatalf("remove %d add %d, want none", len(rm), len(add))
	}
}

func TestMinuteStepTouchesOnlyTheOnesDigit(t *testing.T) {
	rm, add, err := Changed(12, 30, 12, 31)
	if err != nil {
		t.Fatal(err)
	}
	if len(rm) == 0 && len(add) == 0 {
		t.Fatal("expected a change")
	}
	for _, p := range append(append([]Piece{}, rm...), add...) {
		if p.Digit != 3 {
			t.Errorf("piece %s belongs to digit %d, want only the minute ones", p.ID, p.Digit)
		}
	}
}

func TestSharedSegmentsStay(t *testing.T) {
	// 1 is segments b,c (1,2). 7 is a,b,c (0,1,2). b and c stay; a arrives.
	rm, add, err := Changed(11, 11, 11, 17)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rm {
		if p.Digit != 3 {
			t.Errorf("removed %s from digit %d", p.ID, p.Digit)
		}
		if p.Segment == 1 || p.Segment == 2 {
			t.Errorf("removed segment %d which 1 and 7 share", p.Segment)
		}
	}
	added := map[int]bool{}
	for _, p := range add {
		if p.Digit != 3 {
			t.Errorf("added %s to digit %d", p.ID, p.Digit)
		}
		added[p.Segment] = true
	}
	if len(added) != 1 || !added[0] {
		t.Fatalf("added segments %v, want only the top bar", added)
	}
}

func TestChangedMatchesSetDifference(t *testing.T) {
	from, err := Layout(23, 59)
	if err != nil {
		t.Fatal(err)
	}
	to, err := Layout(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	rm, add, err := Changed(23, 59, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	fromI := map[string]Piece{}
	toI := map[string]Piece{}
	for _, p := range from {
		fromI[p.ID] = p
	}
	for _, p := range to {
		toI[p.ID] = p
	}
	if !idsEqual(rm, subtract(fromI, toI)) {
		t.Fatalf("remove set = %v", idsOf(rm))
	}
	if !idsEqual(add, subtract(toI, fromI)) {
		t.Fatalf("add set = %v", idsOf(add))
	}
	seen := map[int]bool{}
	for _, p := range append(append([]Piece{}, rm...), add...) {
		if p.Digit >= 0 {
			seen[p.Digit] = true
		}
	}
	for d := 0; d < 4; d++ {
		if !seen[d] {
			t.Errorf("rollover left digit %d untouched", d)
		}
	}
	if !sort.StringsAreSorted(idsOf(rm)) || !sort.StringsAreSorted(idsOf(add)) {
		t.Fatal("change lists are not sorted")
	}
}

func sameSegs(got map[int]bool, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for _, s := range want {
		if !got[s] {
			return false
		}
	}
	return true
}

func idsOf(ps []Piece) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

func subtract(a, b map[string]Piece) []string {
	var ids []string
	for id := range a {
		if _, ok := b[id]; !ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func idsEqual(ps []Piece, ids []string) bool {
	if len(ps) != len(ids) {
		return false
	}
	for i := range ids {
		if ps[i].ID != ids[i] {
			return false
		}
	}
	return true
}
