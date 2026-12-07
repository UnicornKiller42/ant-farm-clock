//go:build js

package main

import (
	"syscall/js"
	"time"

	"antfarmclock/clock"
)

// keep holds the callbacks so the Go garbage collector cannot free them
// while JavaScript is still calling them.
var keep []js.Func

func main() {
	sim := clock.NewSim(func() (int, int) {
		hour, minute, _ := time.Now().Clock()
		return hour, minute
	})

	step := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 1 {
			return nil
		}
		sim.Step(args[0].Float())
		return nil
	})
	snapshot := js.FuncOf(func(_ js.Value, _ []js.Value) any {
		return snapValue(sim.Snap())
	})
	setTime := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 2 {
			return false
		}
		return sim.SetTime(args[0].Int(), args[1].Int()) == nil
	})
	stepMinute := js.FuncOf(func(_ js.Value, args []js.Value) any {
		delta := 1
		if len(args) >= 1 {
			delta = args[0].Int()
		}
		return sim.StepMinute(delta) == nil
	})
	followNow := js.FuncOf(func(_ js.Value, _ []js.Value) any {
		sim.FollowNow()
		return nil
	})
	keep = []js.Func{step, snapshot, setTime, stepMinute, followNow}
	js.Global().Set("antfarm", js.ValueOf(map[string]any{
		"step":       step,
		"snapshot":   snapshot,
		"setTime":    setTime,
		"stepMinute": stepMinute,
		"followNow":  followNow,
	}))
	select {}
}

func snapValue(s clock.Snap) js.Value {
	grains := make([]any, len(s.Grains))
	for i, g := range s.Grains {
		grains[i] = map[string]any{
			"id":      g.ID,
			"x":       g.X,
			"y":       g.Y,
			"w":       g.W,
			"h":       g.H,
			"carried": g.Carried,
			"digit":   g.Digit,
			"segment": g.Segment,
		}
	}
	ants := make([]any, len(s.Ants))
	for i, a := range s.Ants {
		ants[i] = map[string]any{
			"x":        a.X,
			"y":        a.Y,
			"angle":    a.Angle,
			"leg":      a.Leg,
			"carrying": a.Carry,
		}
	}
	tunnel := make([]any, len(s.Tunnel))
	for i, p := range s.Tunnel {
		tunnel[i] = map[string]any{"x": p[0], "y": p[1]}
	}
	return js.ValueOf(map[string]any{
		"grains":    grains,
		"ants":      ants,
		"tunnel":    tunnel,
		"settled":   s.Settled,
		"hour":      s.Hour,
		"minute":    s.Minute,
		"text":      s.Text,
		"following": s.Following,
	})
}
