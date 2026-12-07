package clock

import (
	"math"
	"sort"
)

const (
	antCount    = 20
	jobSpeed    = 640.0
	wanderSpeed = 70.0
	arriveDist  = 1.8
)

// Lower tunnels the colony patrols once the digits are built.
var tunnel = [][2]float64{
	{90, 410},
	{180, 362},
	{280, 424},
	{390, 368},
	{500, 442},
	{620, 378},
	{730, 448},
	{840, 396},
}

type phase uint8

const (
	phNeedIn phase = iota
	phInbound
	phPlaced
	phNeedOut
	phOutbound
)

type antState uint8

const (
	stIdle antState = iota
	stToEdge
	stInbound
	stToGrain
	stOutbound
	stWander
)

// AntView is one ant as the page and the tests see it.
type AntView struct {
	X, Y     float64
	Leg      float64
	Carrying bool
}

// GrainDraw is a sand grain that should be painted.
type GrainDraw struct {
	ID      string
	X, Y    float64
	W, H    float64
	Carried bool
	Digit   int
	Segment int
}

// AntDraw is an ant that should be painted.
type AntDraw struct {
	X, Y  float64
	Angle float64
	Leg   float64
	Carry bool
}

// Snap is a full frame of the farm.
type Snap struct {
	Grains  []GrainDraw
	Ants    []AntDraw
	Tunnel  [][2]float64
	Settled bool
	Hour    int
	Minute  int
	// Text is the digital readout, "HH:MM", empty until the clock has been read.
	Text string
	// Following is true when the colony tracks the local clock instead of a set time.
	Following bool
}

type grain struct {
	piece Piece
	phase phase
	x, y  float64
	owner int
}

type ant struct {
	x, y      float64
	angle     float64
	leg       float64
	state     antState
	grainID   string
	carrying  bool
	edge      int
	index     int
	wanderI   int
	wanderFwd bool
}

// Sim is the colony that builds and repairs the time.
type Sim struct {
	clock        func() (int, int)
	grains       map[string]*grain
	ants         []*ant
	hour, minute int
	have         bool
	held         bool
}

// NewSim starts every ant just outside an edge of the farm.
// clock is read each step and should return the local hour and minute.
func NewSim(clock func() (int, int)) *Sim {
	s := &Sim{
		clock:  clock,
		grains: make(map[string]*grain),
		ants:   make([]*ant, antCount),
	}
	for i := 0; i < antCount; i++ {
		edge := -1
		x := -18.0
		angle := 0.0
		if i%2 == 1 {
			edge = 1
			x = CanvasW + 18
			angle = math.Pi
		}
		s.ants[i] = &ant{
			x:         x,
			y:         128 + float64((i/2)%10)*13,
			angle:     angle,
			leg:       float64(i) * 0.35,
			edge:      edge,
			index:     i,
			wanderI:   i % len(tunnel),
			wanderFwd: i%2 == 0,
		}
	}
	return s
}

// Step moves the colony forward by dt seconds and notices a new minute
// when the colony is following the local clock.
func (s *Sim) Step(dt float64) {
	if dt <= 0 {
		return
	}
	var h, m int
	if s.held && s.have {
		h, m = s.hour, s.minute
	} else if s.clock == nil {
		return
	} else {
		h, m = s.clock()
	}
	s.sync(h, m)
	s.assign()
	for _, a := range s.ants {
		s.moveAnt(a, dt)
	}
}

// SetTime holds the colony at hour:minute until FollowNow is called.
// The ants carry grains to that time and stay there even as the local clock moves.
func (s *Sim) SetTime(hour, minute int) error {
	if !validTime(hour, minute) {
		return ErrBadTime
	}
	s.held = true
	s.sync(hour, minute)
	return nil
}

// StepMinute holds the colony at the current target plus delta minutes.
// The time wraps around the day: 23:59 plus one minute is 00:00.
func (s *Sim) StepMinute(delta int) error {
	h, m := s.hour, s.minute
	if !s.have {
		if s.clock == nil {
			return ErrBadTime
		}
		h, m = s.clock()
	}
	if !validTime(h, m) {
		return ErrBadTime
	}
	const day = 24 * 60
	total := (h*60 + m + delta) % day
	if total < 0 {
		total += day
	}
	return s.SetTime(total/60, total%60)
}

// FollowNow makes the colony track the local clock again.
func (s *Sim) FollowNow() {
	s.held = false
	if s.clock != nil {
		h, m := s.clock()
		s.sync(h, m)
	}
}

// Following reports whether the colony is tracking the local clock.
func (s *Sim) Following() bool {
	return !s.held
}

// Settled reports whether the sand shows exactly the current minute
// and nobody is still carrying a grain.
func (s *Sim) Settled() bool {
	if !s.have {
		return false
	}
	want, err := Layout(s.hour, s.minute)
	if err != nil || len(s.grains) != len(want) {
		return false
	}
	for _, p := range want {
		g := s.grains[p.ID]
		if g == nil || g.phase != phPlaced {
			return false
		}
	}
	for _, a := range s.ants {
		if a.carrying {
			return false
		}
	}
	return true
}

// VisibleTime decodes the digits whose grains are all in place.
// It returns ok only when every digit is a complete, recognizable numeral.
func (s *Sim) VisibleTime() (hour, minute int, ok bool) {
	var counts [4][7]int
	for _, g := range s.grains {
		if g.phase != phPlaced || g.piece.Digit < 0 {
			continue
		}
		counts[g.piece.Digit][g.piece.Segment]++
	}
	var digits [4]int
	for d := 0; d < 4; d++ {
		var mask uint8
		for seg := 0; seg < 7; seg++ {
			switch counts[d][seg] {
			case 0:
			case GrainsPerSegment:
				mask |= 1 << uint(seg)
			default:
				return 0, 0, false
			}
		}
		value, known := decodeMask(mask)
		if !known {
			return 0, 0, false
		}
		digits[d] = value
	}
	return digits[0]*10 + digits[1], digits[2]*10 + digits[3], true
}

// PlacedIDs lists grains sitting in the sand, sorted by ID.
func (s *Sim) PlacedIDs() []string {
	ids := make([]string, 0, len(s.grains))
	for id, g := range s.grains {
		if g.phase == phPlaced {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// Ants returns a copy of the colony.
func (s *Sim) Ants() []AntView {
	out := make([]AntView, len(s.ants))
	for i, a := range s.ants {
		out[i] = AntView{X: a.x, Y: a.y, Leg: a.leg, Carrying: a.carrying}
	}
	return out
}

// Snap returns everything the page needs to draw one frame.
func (s *Sim) Snap() Snap {
	text := ""
	if s.have {
		text, _ = Format(s.hour, s.minute)
	}
	snap := Snap{
		Settled:   s.Settled(),
		Hour:      s.hour,
		Minute:    s.minute,
		Text:      text,
		Following: s.Following(),
		Tunnel:    append([][2]float64(nil), tunnel...),
	}
	for _, g := range s.grains {
		if g.phase == phNeedIn {
			continue
		}
		snap.Grains = append(snap.Grains, GrainDraw{
			ID:      g.piece.ID,
			X:       g.x,
			Y:       g.y,
			W:       g.piece.W,
			H:       g.piece.H,
			Carried: g.phase == phInbound || g.phase == phOutbound,
			Digit:   g.piece.Digit,
			Segment: g.piece.Segment,
		})
	}
	sort.Slice(snap.Grains, func(i, j int) bool { return snap.Grains[i].ID < snap.Grains[j].ID })
	snap.Ants = make([]AntDraw, len(s.ants))
	for i, a := range s.ants {
		snap.Ants[i] = AntDraw{X: a.x, Y: a.y, Angle: a.angle, Leg: a.leg, Carry: a.carrying}
	}
	return snap
}

func (s *Sim) sync(hour, minute int) {
	if s.have && s.hour == hour && s.minute == minute {
		return
	}
	if !validTime(hour, minute) {
		return
	}
	wantList, err := Layout(hour, minute)
	if err != nil {
		return
	}
	want := make(map[string]Piece, len(wantList))
	for _, p := range wantList {
		want[p.ID] = p
	}
	var gone []string
	for id, g := range s.grains {
		if _, keep := want[id]; keep {
			s.keepGrain(g)
			delete(want, id)
			continue
		}
		if s.discardGrain(g) {
			gone = append(gone, id)
		}
	}
	for _, id := range gone {
		delete(s.grains, id)
	}
	for id, p := range want {
		s.grains[id] = &grain{piece: p, phase: phNeedIn, x: p.X, y: p.Y, owner: -1}
	}
	s.hour, s.minute = hour, minute
	s.have = true
}

func (s *Sim) keepGrain(g *grain) {
	switch g.phase {
	case phNeedOut:
		s.releaseOwner(g)
		g.phase = phPlaced
		g.x, g.y = g.piece.X, g.piece.Y
	case phOutbound:
		if g.owner >= 0 {
			a := s.ants[g.owner]
			a.state = stInbound
			a.carrying = true
			g.phase = phInbound
		} else {
			g.phase = phNeedIn
			g.owner = -1
		}
	}
}

func (s *Sim) discardGrain(g *grain) bool {
	switch g.phase {
	case phNeedIn:
		if g.owner >= 0 {
			a := s.ants[g.owner]
			if a.grainID == g.piece.ID && !a.carrying {
				a.grainID = ""
				a.carrying = false
				a.state = stWander
			}
		}
		return true
	case phInbound:
		if g.owner >= 0 {
			a := s.ants[g.owner]
			a.state = stOutbound
			a.carrying = true
		}
		g.phase = phOutbound
	case phPlaced:
		g.phase = phNeedOut
	}
	return false
}

func (s *Sim) releaseOwner(g *grain) {
	if g.owner < 0 {
		return
	}
	a := s.ants[g.owner]
	if a.grainID == g.piece.ID {
		a.grainID = ""
		a.carrying = false
		a.state = stWander
	}
	g.owner = -1
}

func (s *Sim) assign() {
	ids := make([]string, 0)
	for id, g := range s.grains {
		if g.owner >= 0 {
			continue
		}
		if g.phase == phNeedIn || g.phase == phNeedOut {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		outI := s.grains[ids[i]].phase == phNeedOut
		outJ := s.grains[ids[j]].phase == phNeedOut
		if outI != outJ {
			return outI
		}
		return ids[i] < ids[j]
	})
	n := 0
	for _, a := range s.ants {
		free := a.state == stIdle || a.state == stWander
		if !free {
			continue
		}
		if n >= len(ids) {
			if a.state == stIdle {
				a.state = stWander
			}
			continue
		}
		id := ids[n]
		n++
		g := s.grains[id]
		g.owner = a.index
		a.grainID = id
		a.carrying = false
		if g.phase == phNeedOut {
			a.state = stToGrain
		} else {
			a.state = stToEdge
		}
	}
}

func (s *Sim) moveAnt(a *ant, dt float64) {
	a.leg += dt * 18
	if a.state == stIdle {
		return
	}
	tx, ty, speed := 0.0, 0.0, jobSpeed
	switch a.state {
	case stWander:
		tx, ty = tunnel[a.wanderI][0], tunnel[a.wanderI][1]
		speed = wanderSpeed
	case stToEdge, stOutbound:
		tx, ty = a.edgePoint()
	case stInbound, stToGrain:
		g := s.grains[a.grainID]
		if g == nil {
			a.state = stWander
			a.grainID = ""
			a.carrying = false
			return
		}
		tx, ty = g.piece.X, g.piece.Y
	default:
		return
	}
	reached := approach(a, tx, ty, speed, dt)
	if a.carrying && !reached {
		if g := s.grains[a.grainID]; g != nil {
			g.x, g.y = a.x, a.y
		}
	}
	if !reached {
		return
	}
	switch a.state {
	case stWander:
		a.advanceWander()
	case stToEdge:
		s.beginInbound(a)
	case stInbound:
		s.placeGrain(a)
	case stToGrain:
		s.beginOutbound(a)
	case stOutbound:
		s.finishOutbound(a)
	}
}

func (s *Sim) beginInbound(a *ant) {
	g := s.grains[a.grainID]
	if g == nil || g.phase != phNeedIn {
		a.state = stWander
		a.grainID = ""
		a.carrying = false
		return
	}
	g.phase = phInbound
	a.state = stInbound
	a.carrying = true
	g.x, g.y = a.x, a.y
}

func (s *Sim) beginOutbound(a *ant) {
	g := s.grains[a.grainID]
	if g == nil {
		a.state = stWander
		a.grainID = ""
		a.carrying = false
		return
	}
	g.phase = phOutbound
	a.state = stOutbound
	a.carrying = true
	g.x, g.y = a.x, a.y
}

func (s *Sim) placeGrain(a *ant) {
	g := s.grains[a.grainID]
	if g == nil {
		a.state = stWander
		a.grainID = ""
		a.carrying = false
		return
	}
	g.phase = phPlaced
	g.x, g.y = g.piece.X, g.piece.Y
	g.owner = -1
	a.carrying = false
	a.grainID = ""
	a.state = stWander
}

func (s *Sim) finishOutbound(a *ant) {
	if a.grainID != "" {
		delete(s.grains, a.grainID)
	}
	a.carrying = false
	a.grainID = ""
	a.state = stWander
}

func (a *ant) edgePoint() (float64, float64) {
	x := -18.0
	if a.edge > 0 {
		x = CanvasW + 18
	}
	y := 128 + float64(a.index%10)*13
	return x, y
}

func (a *ant) advanceWander() {
	last := len(tunnel) - 1
	if a.wanderFwd {
		if a.wanderI >= last {
			a.wanderFwd = false
			if a.wanderI > 0 {
				a.wanderI--
			}
			return
		}
		a.wanderI++
		return
	}
	if a.wanderI <= 0 {
		a.wanderFwd = true
		if a.wanderI < last {
			a.wanderI++
		}
		return
	}
	a.wanderI--
}

func approach(a *ant, tx, ty, speed, dt float64) bool {
	dx := tx - a.x
	dy := ty - a.y
	dist := math.Hypot(dx, dy)
	if dist <= arriveDist {
		if dist > 0.01 {
			a.angle = math.Atan2(dy, dx)
		}
		a.x, a.y = tx, ty
		return true
	}
	step := speed * dt
	if step > dist {
		step = dist
	}
	a.x += dx / dist * step
	a.y += dy / dist * step
	a.angle = math.Atan2(dy, dx)
	return false
}

func decodeMask(mask uint8) (int, bool) {
	for value, bits := range masks {
		if bits == mask {
			return value, true
		}
	}
	return 0, false
}
