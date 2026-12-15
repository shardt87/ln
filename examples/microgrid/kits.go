package main

import (
	"fmt"
	"math"

	"github.com/fogleman/ln/ln"
)

// The close-ups show the two interfaces where the equipment at both ends is
// built by the same company, which is where cable can arrive prefabricated:
// the generator feeder, and the wiring inside the switchgear.

// run adds a cable along points, its corners rounded to the given radius.
// Cables are drawn over one another in the order they are added, so the
// furthest from the eye goes first.
func (s *site) run(width, radius float64, colour string, points ...vec) {
	s.cables = append(s.cables, cable{fillet(points, radius), width, colour})
}

// fillet rounds the corners of a line.
func fillet(points []vec, radius float64) ln.Path {
	if radius <= 0 || len(points) < 3 {
		return ln.Path(points)
	}
	p := ln.Path{points[0]}
	for i := 1; i+1 < len(points); i++ {
		corner := points[i]
		in, out := points[i-1].Sub(corner), points[i+1].Sub(corner)
		r := math.Min(radius, math.Min(in.Length(), out.Length())/2)
		a, b := corner.Add(in.Normalize().MulScalar(r)), corner.Add(out.Normalize().MulScalar(r))
		const n = 10
		for j := 0; j <= n; j++ { // a curve from a to b that leans on the corner
			t := float64(j) / n
			p = append(p, a.MulScalar((1-t)*(1-t)).Add(corner.MulScalar(2*t*(1-t))).Add(b.MulScalar(t*t)))
		}
	}
	return append(p, points[len(points)-1])
}

// wheel returns a circle about a line through c that runs east.
func wheel(c vec, radius float64) ln.Path {
	var p ln.Path
	for i := 0; i <= 72; i++ {
		a := ln.Radians(float64(i * 5))
		p = append(p, vec{c.X, c.Y + radius*math.Cos(a), c.Z + radius*math.Sin(a)})
	}
	return p
}

// disc returns a level circle about c.
func disc(c vec, radius float64) ln.Path {
	return ring(radius, 0).Transform(ln.Translate(c))
}

// hide adds a solid that hides what is behind it and has no lines of its own.
func (s *site) hide(shape ln.Shape) {
	s.scene.Add(shape)
}

// feederKit is interface 6 close up: a generator set, the incoming end of
// the switchgear, and between them a feeder that arrived cut to length and
// marked at both ends, on the reel in the foreground.
func feederKit(eye vec) (*site, view) {
	s := &site{eye: eye}

	const (
		width   = 7.0   // of a cable, in page units
		spacing = 0.28  // between cables
		level   = 0.25  // height of the cables in the tray
		genX    = 7.3   // where the feeder leaves the generator set
		runY    = 2.2   // the tray's run from west to east
		gearX   = 11.62 // where the feeder reaches the switchgear
	)

	// The generator set, radiator to the west.
	const (
		gx1, gy0, gy1 = 8.6, 5.0, 8.0
		base, top     = 0.6, 3.4
	)
	s.pad(-0.5, gy0-0.5, gx1+0.5, gy1+0.5)
	s.box(-0.1, gy0-0.1, 0, gx1+0.1, gy1+0.1, base)
	s.box(0, gy0, base, gx1, gy1, top)
	s.panel(west(0, gy0+0.35, gy1-0.35, base+0.4, top-0.3), 0, 9) // radiator grille
	for i := 0; i < 3; i++ {                                      // service doors
		x := 0.7 + 1.9*float64(i)
		s.panel(south(x, x+1.7, gy0, base+0.2, top-0.3), 0, 0)
		s.panel(south(x+0.25, x+1.45, gy0, 2.15, 2.9), 0, 5)
		s.draw(detail, ln.Path{{x + 1.55, gy0, 1.5}, {x + 1.55, gy0, 1.8}})
	}
	s.box(0.4, gy0+0.4, top, 2.9, gy1-0.4, top+0.4) // radiator hood and its fans
	for _, x := range []float64{1.05, 2.25} {
		s.draw(detail, disc(vec{x, 6.5, top + 0.4}, 0.52), disc(vec{x, 6.5, top + 0.4}, 0.14))
	}
	s.drum(vec{3.9, 6.5, top + 0.55}, vec{6.6, 6.5, top + 0.55}, 0.42) // silencer
	for _, x := range []float64{4.3, 6.0} {
		s.box(x, 6.2, top, x+0.2, 6.8, top+0.16)
	}
	s.drum(vec{7.6, 6.5, top}, vec{7.6, 6.5, top + 0.9}, 0.2) // exhaust

	// Its connection box, open at the front, with a bus for each phase.
	const boxW, boxFront, boxBottom, boxTop = 0.8, 4.4, 0.8, 2.5
	for _, x := range []float64{genX - boxW, genX + boxW - 0.04} {
		s.box(x, boxFront, boxBottom, x+0.04, gy0, boxTop)
	}
	s.box(genX-boxW, boxFront, boxTop-0.04, genX+boxW, gy0, boxTop)

	// The switchgear: four sections, the first with its cable compartment open.
	const (
		sx0, sy0, sy1 = gearX - 0.47, 5.6, 7.4
		section       = 0.9
		sections      = 4
		sx1           = sx0 + sections*section
		sTop          = 2.4
		compartment   = 1.3 // its height
		landing       = 0.6 // and its depth
	)
	s.pad(sx0-0.5, sy0-0.5, sx1+0.5, sy1+0.5)
	s.box(sx0+section, sy0, 0, sx1, sy1, sTop)
	s.box(sx0, sy0, compartment, sx0+section, sy1, sTop)
	s.box(sx0, sy0+landing, 0, sx0+section, sy1, compartment)
	s.box(sx0, sy0, 0, sx0+0.04, sy0+landing, compartment)
	s.box(sx0-0.06, sy0-0.06, sTop, sx1+0.06, sy1+0.06, sTop+0.08)                       // roof
	s.box(sx0-0.86, sy0-0.03, 0.05, sx0, sy0, compartment-0.05)                          // compartment door, folded back
	s.draw(detail, west(sx0, sy0+0.12, sy1-0.12, 0.12, sTop-0.12).border())              // end panel
	s.draw(detail, south(sx0-0.78, sx0-0.08, sy0-0.03, 0.13, compartment-0.13).border()) // door stiffener
	for i := 0; i < sections; i++ {
		x := sx0 + section*float64(i)
		s.draw(detail, south(x+0.06, x+section-0.06, sy0, compartment+0.08, sTop-0.08).border()) // instrument door
		s.draw(detail, south(x+0.2, x+0.7, sy0, 1.88, 2.2).border())                             // relay
		s.draw(detail, south(x+0.26, x+0.5, sy0, 2, 2.13).border())
		for _, lx := range []float64{0.22, 0.42, 0.62} { // lamps and switches
			s.draw(detail, south(x+lx, x+lx+0.1, sy0, 1.55, 1.68).border())
		}
		if i > 0 {
			s.draw(detail, south(x+0.06, x+section-0.06, sy0, 0.08, compartment-0.08).border()) // breaker door
			s.panel(south(x+0.18, x+section-0.18, sy0, 0.2, 0.52), 0, 3)
			s.draw(detail, ln.Path{{x + 0.74, sy0, 0.7}, {x + 0.74, sy0, 0.95}})
		}
	}

	// The tray: two rails on sleepers, rungs between them.
	const half, rail = 0.46, 0.04
	rails := [][4]float64{
		{genX - half, runY - half, genX - half, gy0},          // west of the first leg
		{genX + half, runY + half, genX + half, gy0},          // east of it
		{genX - half, runY - half, gearX + half, runY - half}, // south of the run
		{genX + half, runY + half, gearX - half, runY + half}, // north of it
		{gearX - half, runY + half, gearX - half, sy0},        // west of the last leg
		{gearX + half, runY - half, gearX + half, sy0},        // east of it
	}
	for _, r := range rails {
		s.box(r[0]-rail/2, r[1]-rail/2, 0.1, r[2]+rail/2, r[3]+rail/2, 0.2)
	}
	const rung = 0.16
	for y := runY + half + 0.3; y < gy0; y += 0.4 {
		s.draw(detail, ln.Path{{genX - half, y, rung}, {genX + half, y, rung}})
	}
	for x := genX - half + 0.3; x < gearX+half; x += 0.4 {
		s.draw(detail, ln.Path{{x, runY - half, rung}, {x, runY + half, rung}})
	}
	for y := runY + half + 0.3; y < sy0; y += 0.4 {
		s.draw(detail, ln.Path{{gearX - half, y, rung}, {gearX + half, y, rung}})
	}
	for _, y := range []float64{3.3, 4.5} { // sleepers
		s.box(genX-half-0.1, y-0.05, 0, genX+half+0.1, y+0.05, 0.1)
		s.box(gearX-half-0.1, y-0.05, 0, gearX+half+0.1, y+0.05, 0.1)
	}
	for _, x := range []float64{genX, 8.75, 10.2, gearX} {
		s.box(x-0.05, runY-half-0.1, 0, x+0.05, runY+half+0.1, 0.1)
	}

	// The feeder: one cable for each phase. Round each corner the cable on
	// the inside turns first, so the three keep their spacing.
	v := view{spread: 1}
	for k := 1; k >= -1; k-- {
		d := float64(k) * spacing
		gx, gy, sx := genX+d, 4.72, gearX-d
		sy := sy0 + 0.14
		// Lugs and the buses they bolt to.
		s.box(gx-0.04, gy-0.02, 1.75, gx+0.04, gy+0.02, 2.05)
		s.box(gx-0.06, gy+0.02, 1.92, gx+0.06, gy0, 2.08)
		s.box(sx-0.04, sy-0.02, 0.9, sx+0.04, sy+0.02, 1.16)
		s.box(sx-0.06, sy+0.02, 1.04, sx+0.06, sy0+landing, 1.16)
		s.run(width, 0.32, "",
			vec{gx, gy, 1.75}, vec{gx, gy, level}, vec{gx, runY + d, level},
			vec{sx, runY + d, level}, vec{sx, sy, level}, vec{sx, sy, 0.9})

		// A marker on each end, staggered so they can be read.
		name := fmt.Sprintf("L%d", k+2)
		gy, sy = 4.25-0.55*float64(k+1), 5.0-0.6*float64(1-k)
		v.tags = append(v.tags,
			tag{text: name, at: vec{gx, gy, level}, along: vec{gx, gy + 1, level}},
			tag{text: name, at: vec{sx, sy, level}, along: vec{sx, sy + 1, level}})
	}

	// The reel the three lengths arrive on.
	const reelX, reelY, reelZ, flange = 1.5, 2.1, 0.97, 0.95
	c := vec{reelX, reelY, reelZ}
	s.drum(c, c.Add(vec{0.06, 0, 0}), flange)
	s.drum(c.Add(vec{1.06, 0, 0}), c.Add(vec{1.12, 0, 0}), flange)
	s.hide(ln.NewTransformedShape(&drum{radius: 0.62, height: 1}, ln.Rotate(vec{0, 1, 0}, ln.Radians(-90)).Translate(c.Add(vec{0.06, 0, 0}))))
	for i := 9; i >= 0; i-- {
		s.cables = append(s.cables, cable{wheel(c.Add(vec{0.11 + 0.1*float64(i), 0, 0}), 0.66), width, ""})
	}
	s.draw(detail, wheel(c.Add(vec{-0.002, 0, 0}), 0.16), wheel(c.Add(vec{-0.002, 0, 0}), 0.62))
	for i := 0; i < 6; i++ {
		a := ln.Radians(float64(i * 60))
		dir := vec{0, math.Cos(a), math.Sin(a)}
		s.draw(detail, ln.Path{c.Add(dir.MulScalar(0.16)).Add(vec{-0.002, 0, 0}), c.Add(dir.MulScalar(0.62)).Add(vec{-0.002, 0, 0})})
	}
	for _, y := range []float64{reelY - 0.45, reelY + 0.45} { // chocks
		s.box(reelX-0.1, y-0.12, 0, reelX+1.22, y+0.12, 0.09)
	}

	v.tags = append(v.tags,
		tag{text: "G-01", at: vec{6, gy0, 3.0}, along: vec{7, gy0, 3.0}},
		tag{text: "SWG-01", at: vec{sx0, sy0 + 0.9, 1.85}, along: vec{sx0, sy0 + 1.9, 1.85}})
	v.markers = []marker{{6, vec{9.4, runY, level}}}
	v.callouts = []callout{
		{names.genset, vec{1.2, 7.2, top + 0.4}, 0, -52},
		{names.switchgear, vec{sx1 - 0.5, sy0 + 0.9, sTop + 0.08}, 70, -34},
		{"Lugs fitted, ready\nto land on the bus", vec{gearX, sy0 + 0.14, 1.05}, 262, 86},
		{"Marked at\nboth ends", vec{gearX + spacing, 4.4, level}, 190, 80},
		{"Cut to length\nfor this run", vec{10.4, runY - spacing, level}, 60, 130},
		{"One reel for\neach genset", vec{reelX + 1.12, reelY - 0.3, 0.5}, 150, 40},
	}
	v.legend = caption(6, 60, 226, 600)
	return s, v
}

// wiringKit is interface 7 close up: a control compartment with its door
// open, and in front of it the wires for one terminal strip, each cut to
// length and marked at both ends.
func wiringKit(eye vec) (*site, view) {
	s := &site{eye: eye}

	const (
		width  = 4.6 // of a wire, in page units
		x0, x1 = 0.15, 0.95
		y0, y1 = 0.35, 0.65
		h, t   = 1.2, 0.02
		back   = y1 - t // the mounting plate
	)
	// The enclosure, open at the front.
	s.box(x0, back, 0, x1, y1, h)
	s.box(x0, y0, 0, x0+t, back, h)
	s.box(x1-t, y0, 0, x1, back, h)
	s.box(x0, y0, h-t, x1, back, h)
	s.box(x0, y0, 0, x1, back, t)

	// Its door, swung wide on the western edge.
	hinge := ln.Rotate(vec{0, 0, 1}, ln.Radians(150)).Translate(vec{x0, y0, 0})
	s.add(ln.NewTransformedShape(ln.NewCube(vec{0, -t, 0}, vec{x1 - x0, 0, h}), hinge))
	inside := face{vec{0.07, 0.001, 0.08}, vec{x1 - x0 - 0.14, 0, 0}, vec{0, 0, h - 0.16}}
	s.draw(detail, inside.border().Transform(hinge))
	for _, z := range []float64{0.78, 0.5} { // the backs of two door-mounted meters
		s.add(ln.NewTransformedShape(ln.NewCube(vec{0.22, 0, z}, vec{0.42, 0.07, z + 0.2}), hinge))
		s.add(ln.NewTransformedShape(ln.NewCube(vec{0.5, 0, z}, vec{0.62, 0.05, z + 0.12}), hinge))
	}

	// Wire duct, with slotted sides.
	duct := func(xa, xb, za, zb float64) {
		s.box(xa, back-0.07, za, xb, back, zb)
		if xb-xa > zb-za {
			s.draw(detail, south(xa, xb, back-0.07, za, zb).bars(int((xb-xa)/0.025))...)
		} else {
			s.draw(detail, south(xa, xb, back-0.07, za, zb).slats(int((zb-za)/0.025))...)
		}
	}
	const dx0, dx1 = x0 + t + 0.05, x1 - t - 0.05
	ducts := []float64{0.2, 0.52, 0.84} // the bottom of each level duct
	for _, z := range ducts {
		duct(dx0, dx1, z, z+0.06)
	}
	duct(x0+t, dx0, 0.2, 1.12)
	duct(dx1, x1-t, 0.2, 1.12)

	// A wire from a device into the duct above or below it. Each leaves the
	// device's front edge and turns in through the side of the duct.
	stub := func(x, y, from, to float64) {
		mid := (from + to) / 2
		s.run(width, 0.012, "", vec{x, y, from}, vec{x, y, mid}, vec{x, back - 0.075, to})
	}

	// Top row: two protection relays and a power supply.
	for _, r := range [][2]float64{{0.26, 0.47}, {0.5, 0.71}, {0.75, 0.86}} {
		s.box(r[0], back-0.14, 0.94, r[1], back, 1.13)
		s.draw(detail, south(r[0]+0.03, r[1]-0.03, back-0.14, 1.02, 1.1).border())
		for x := r[0] + 0.035; x < r[1]-0.02; x += 0.035 {
			stub(x, back-0.145, 0.94, 0.885)
		}
	}
	// Middle row: auxiliary relays on a rail.
	for x := 0.26; x < 0.82; x += 0.085 {
		s.box(x, back-0.11, 0.62, x+0.07, back, 0.78)
		s.draw(detail, south(x+0.012, x+0.058, back-0.11, 0.69, 0.75).border())
		stub(x+0.02, back-0.115, 0.78, 0.855)
		stub(x+0.05, back-0.115, 0.78, 0.855)
		stub(x+0.02, back-0.115, 0.62, 0.565)
		stub(x+0.05, back-0.115, 0.62, 0.565)
	}
	// Bottom row: the terminal strip the kit in front is for.
	const blocks, strip0, pitch = 20, 0.26, 0.03
	stripFront := back - 0.08
	s.box(strip0, stripFront, 0.32, strip0+blocks*pitch, back, 0.46)
	s.draw(detail, south(strip0, strip0+blocks*pitch, stripFront, 0.32, 0.46).bars(blocks-1)...)
	s.draw(detail, flat(strip0, stripFront, strip0+blocks*pitch, back, 0.46).bars(blocks-1)...)
	s.draw(detail, south(strip0, strip0+blocks*pitch, stripFront, 0.32, 0.46).slats(1)...)
	for i := 0; i < blocks; i += 2 {
		x := strip0 + pitch*(float64(i)+0.5)
		stub(x, stripFront-0.005, 0.46, 0.535)
		stub(x+pitch, stripFront-0.005, 0.32, 0.245)
	}
	s.box(0.3, back-0.03, 0.08, 0.8, back, 0.11) // earth bar

	// The loom across the hinge to the door.
	door := func(x, y, z float64) vec { return hinge.MulPosition(vec{x, y, z}) }
	s.run(width+1.5, 0.05, "",
		door(0.32, 0.075, 0.78), door(0.32, 0.075, 0.64), door(0.06, 0.05, 0.6),
		vec{x0 + t + 0.03, y0 + 0.08, 0.58}, vec{x0 + t + 0.03, back - 0.075, 0.6})

	// The kit: six wires for the strip, tied in a bundle with their ends
	// fanned out.
	const (
		wires        = 6
		kx0, kx1, ky = 0.42, 1.84, -0.28
		fan, tight   = 0.125, 0.021
		lie          = 0.006 // height of a wire lying on the floor
	)
	v := view{spread: 1}
	smooth := func(u float64) float64 {
		u = math.Max(0, math.Min(1, (u-0.2)/0.6))
		return u * u * (3 - 2*u)
	}
	mid := (kx0 + kx1) / 2
	for i := wires - 1; i >= 0; i-- {
		off := float64(i) - float64(wires-1)/2
		var p ln.Path
		for x := kx0; x <= kx1+1e-9; x += 0.01 {
			u := math.Abs(x-mid) / (mid - kx0)
			p = append(p, vec{x, ky + off*(tight+(fan-tight)*smooth(u)), lie})
		}
		y := p[0].Y
		s.cables = append(s.cables,
			cable{ln.Path{{kx0 - 0.04, y, lie}, {kx0, y, lie}}, 2.2, "#8C8C8C"}, // ferrules
			cable{ln.Path{{kx1, y, lie}, {kx1 + 0.04, y, lie}}, 2.2, "#8C8C8C"},
			cable{p, width, ""})
		name := fmt.Sprintf("X1-%02d", i+1)
		v.tags = append(v.tags,
			tag{text: name, at: vec{kx0 + 0.11, y, lie}, along: vec{kx0 + 1, y, lie}},
			tag{text: name, at: vec{kx1 - 0.11, y, lie}, along: vec{kx1 + 1, y, lie}})
	}
	for _, x := range []float64{mid - 0.1, mid + 0.1} { // ties
		reach := tight*float64(wires-1)/2 + 0.012
		s.cables = append(s.cables, cable{ln.Path{{x, ky - reach, lie}, {x, ky + reach, lie}}, 4, ink})
	}

	v.tags = append(v.tags, tag{text: "X1", at: vec{strip0 + blocks*pitch/2, stripFront, 0.39}, along: vec{strip0 + 1, stripFront, 0.39}})
	v.markers = []marker{{7, vec{x1, y0, h}}}
	v.callouts = []callout{
		{names.compartment, vec{x1, y0 + 0.15, 0.95}, 110, 30},
		{"Terminal strip X1", vec{strip0 + blocks*pitch - 0.02, stripFront, 0.4}, 190, -10},
		{"Each wire cut\nto its length", vec{mid, ky, lie}, 70, 105},
		{"Wire ID on\nboth ends", vec{kx1 - 0.015, ky - 2.5*fan, lie}, 80, 46},
	}
	v.legend = caption(7, 672, 222, 540)
	return s, v
}
