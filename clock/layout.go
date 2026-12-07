package clock

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ErrBadTime is returned when an hour or minute is outside a clock face.
var ErrBadTime = errors.New("time out of range")

// Format renders a local hour and minute the same way the sand digits do:
// two digits, a colon, two digits, from 00:00 through 23:59.
func Format(hour, minute int) (string, error) {
	if !validTime(hour, minute) {
		return "", ErrBadTime
	}
	return fmt.Sprintf("%02d:%02d", hour, minute), nil
}

// Parse reads a clock time written as H:MM or HH:MM, from 00:00 through 23:59.
// Spaces around the text are ignored. Minutes must be two digits.
func Parse(text string) (hour, minute int, err error) {
	text = strings.TrimSpace(text)
	parts := strings.Split(text, ":")
	if len(parts) != 2 || !clockDigits(parts[0]) || !clockDigits(parts[1]) {
		return 0, 0, ErrBadTime
	}
	if len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return 0, 0, ErrBadTime
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || !validTime(h, m) {
		return 0, 0, ErrBadTime
	}
	return h, m, nil
}

func clockDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Piece is one grain of sand that can belong to a digit or the colon.
type Piece struct {
	ID      string
	X, Y    float64
	W, H    float64
	Digit   int
	Segment int
	Grain   int
}

const (
	// CanvasW and CanvasH are the farm's drawing surface, in pixels.
	CanvasW = 960.0
	CanvasH = 540.0
	// GrainsPerSegment is how many sand grains make one bar of a digit.
	GrainsPerSegment = 3
	// DigitW and DigitH are the box each digit is built inside.
	DigitW = 88.0
	DigitH = 156.0

	digitGap = 18.0
	colonW   = 36.0
	digitTop = 104.0
)

// masks bits 0..6 are segments a, b, c, d, e, f, g.
var masks = [10]uint8{
	0b0111111, // 0
	0b0000110, // 1
	0b1011011, // 2
	0b1001111, // 3
	0b1100110, // 4
	0b1101101, // 5
	0b1111101, // 6
	0b0000111, // 7
	0b1111111, // 8
	0b1101111, // 9
}

type grainGeom struct {
	x, y float64
	w, h float64
}

// DigitOrigin is the top-left of digit 0..3 (hour tens, hour ones, minute tens, minute ones).
func DigitOrigin(digit int) (x, y float64) {
	total := 4*DigitW + 4*digitGap + colonW
	x0 := (CanvasW - total) / 2
	switch digit {
	case 0:
		return x0, digitTop
	case 1:
		return x0 + DigitW + digitGap, digitTop
	case 2:
		return x0 + 2*(DigitW+digitGap) + colonW + digitGap, digitTop
	case 3:
		return x0 + 3*(DigitW+digitGap) + colonW + digitGap, digitTop
	default:
		return 0, 0
	}
}

// Layout reports the sand grains that form hour:minute, sorted by ID.
func Layout(hour, minute int) ([]Piece, error) {
	if !validTime(hour, minute) {
		return nil, ErrBadTime
	}
	digits := [4]int{hour / 10, hour % 10, minute / 10, minute % 10}
	pieces := make([]Piece, 0, 4*7*GrainsPerSegment+2)
	for i, value := range digits {
		pieces = appendDigit(pieces, i, value)
	}
	pieces = append(pieces, colonPieces()...)
	sort.Slice(pieces, func(i, j int) bool { return pieces[i].ID < pieces[j].ID })
	return pieces, nil
}

// Changed reports grains that must leave and grains that must arrive
// when the clock moves from one minute to another. Both slices are sorted by ID.
// Grains shared by the two times, including the colon, are left alone.
func Changed(fromH, fromM, toH, toM int) (remove, add []Piece, err error) {
	from, err := Layout(fromH, fromM)
	if err != nil {
		return nil, nil, err
	}
	to, err := Layout(toH, toM)
	if err != nil {
		return nil, nil, err
	}
	toIDs := make(map[string]struct{}, len(to))
	for _, p := range to {
		toIDs[p.ID] = struct{}{}
	}
	fromIDs := make(map[string]struct{}, len(from))
	for _, p := range from {
		fromIDs[p.ID] = struct{}{}
		if _, ok := toIDs[p.ID]; !ok {
			remove = append(remove, p)
		}
	}
	for _, p := range to {
		if _, ok := fromIDs[p.ID]; !ok {
			add = append(add, p)
		}
	}
	return remove, add, nil
}

func validTime(hour, minute int) bool {
	return hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59
}

func appendDigit(dst []Piece, index, value int) []Piece {
	ox, oy := DigitOrigin(index)
	mask := masks[value]
	for seg := 0; seg < 7; seg++ {
		if mask&(1<<uint(seg)) == 0 {
			continue
		}
		for g, geom := range segmentGrains(seg) {
			dst = append(dst, Piece{
				ID:      fmt.Sprintf("d%d-s%d-g%d", index, seg, g),
				X:       ox + geom.x,
				Y:       oy + geom.y,
				W:       geom.w,
				H:       geom.h,
				Digit:   index,
				Segment: seg,
				Grain:   g,
			})
		}
	}
	return dst
}

func colonPieces() []Piece {
	left, _ := DigitOrigin(1)
	colonLeft := left + DigitW + digitGap
	cx := colonLeft + colonW/2
	_, top := DigitOrigin(0)
	ys := [2]float64{48, 108}
	out := make([]Piece, 2)
	for i, y := range ys {
		out[i] = Piece{
			ID:      fmt.Sprintf("colon-g%d", i),
			X:       cx,
			Y:       top + y,
			W:       14,
			H:       14,
			Digit:   -1,
			Segment: -1,
			Grain:   i,
		}
	}
	return out
}

func segmentGrains(seg int) [GrainsPerSegment]grainGeom {
	const (
		hw, hh = 18.0, 14.0
		vw, vh = 14.0, 18.0
	)
	var base [GrainsPerSegment]grainGeom
	switch seg {
	case 0:
		base = horiz(16, hw, hh)
	case 6:
		base = horiz(78, hw, hh)
	case 3:
		base = horiz(138, hw, hh)
	case 5:
		base = vert(21, 32, vw, vh)
	case 1:
		base = vert(67, 32, vw, vh)
	case 4:
		base = vert(21, 92, vw, vh)
	case 2:
		base = vert(67, 92, vw, vh)
	}
	nudge := [GrainsPerSegment][2]float64{{0.4, -0.3}, {-0.3, 0.4}, {0.2, 0.2}}
	for i := range base {
		base[i].x += nudge[i][0]
		base[i].y += nudge[i][1]
	}
	return base
}

func horiz(y, w, h float64) [GrainsPerSegment]grainGeom {
	xs := [GrainsPerSegment]float64{28, 45, 62}
	var g [GrainsPerSegment]grainGeom
	for i, x := range xs {
		g[i] = grainGeom{x, y, w, h}
	}
	return g
}

func vert(x, y0, w, h float64) [GrainsPerSegment]grainGeom {
	var g [GrainsPerSegment]grainGeom
	for i := 0; i < GrainsPerSegment; i++ {
		g[i] = grainGeom{x, y0 + float64(i)*18, w, h}
	}
	return g
}
