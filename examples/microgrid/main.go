// Command microgrid draws a line-art view of a battery and generator set
// microgrid: battery rack enclosures feeding a DC combiner, a PCS and a
// step-up transformer; generator sets, fuel cells and a solar array; and the
// switchgear where they all meet the utility and the customer.
//
//	go run ./examples/microgrid -o out
//
// It writes microgrid.svg and microgrid.png, plus a "-labeled" pair that
// names the equipment and numbers the cable interfaces between it, into the
// directory given by -o. Three more drawings are laid out for a slide, with
// a band left clear at the top for its heading: microgrid-cables picks the
// cable runs out in colour, and kit-feeder and kit-wiring look closely at
// two of the interfaces. Dimensions are in metres, with x to the east, y to
// the north and z up.
package main

import (
	"flag"
	"fmt"
	"html"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/fogleman/gg"
	"github.com/fogleman/ln/ln"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

type vec = ln.Vector

// Each layer is drawn with its own line weight.
const (
	outline = iota // edges of solids
	detail         // doors, louvres, module grids
	paving         // pads and roads on the ground
	feeder         // underground electrical runs, dashed
	numLayers
)

var styles = [numLayers]struct {
	name    string
	width   float64 // on a page 1920 units wide
	opacity float64
}{
	{"outline", 2.0, 1},
	{"detail", 1.0, 0.8},
	{"paving", 1.0, 0.5},
	{"feeder", 1.8, 1},
}

// A site is the model: solids that hide what is behind them, and the lines
// to draw, which are kept apart from the solids so they can be styled.
type site struct {
	eye    vec
	scene  ln.Scene
	layers [numLayers]ln.Paths
	cables []cable
}

// A cable is a run drawn as a coloured band, width page units wide, where
// the drawing is about the cable and not what it connects.
type cable struct {
	path   ln.Path
	width  float64
	colour string // orange if empty
}

// runWidth is the width of a run between equipment on the site.
const runWidth = 3.6

func (s *site) draw(layer int, paths ...ln.Path) {
	s.layers[layer] = append(s.layers[layer], paths...)
}

func (s *site) add(shape ln.Shape) {
	s.scene.Add(shape)
	s.draw(outline, shape.Paths()...)
}

func (s *site) box(x0, y0, z0, x1, y1, z1 float64) {
	s.add(ln.NewCube(vec{x0, y0, z0}, vec{x1, y1, z1}))
}

// drum adds a capped cylinder running between two points. The axis must not
// point straight down.
func (s *site) drum(from, to vec, radius float64) {
	axis := to.Sub(from)
	up := vec{0, 0, 1}
	m := ln.Translate(from)
	if a := math.Acos(axis.Normalize().Dot(up)); a > 1e-9 {
		m = ln.Rotate(axis.Cross(up), a).Translate(from)
	}
	d := &drum{radius, axis.Length(), m.Inverse().MulPosition(s.eye)}
	s.add(ln.NewTransformedShape(d, m))
}

// tree adds a conifer: a trunk and two overlapping tiers of foliage.
func (s *site) tree(x, y, height float64) {
	const trunk = 2.4
	crown := height - trunk
	s.drum(vec{x, y, 0}, vec{x, y, trunk}, 0.28)
	s.cone(vec{x, y, trunk}, 0.3*height, 0.62*crown)
	s.cone(vec{x, y, trunk + 0.38*crown}, 0.21*height, 0.62*crown)
}

// cone adds a cone standing on base.
func (s *site) cone(base vec, radius, height float64) {
	c := &cone{radius, height, s.eye.Sub(base)}
	s.add(ln.NewTransformedShape(c, ln.Translate(base)))
}

// panel draws a rectangle on a wall, divided by bars and slats.
func (s *site) panel(f face, bars, slats int) {
	s.draw(detail, f.border())
	s.draw(detail, f.bars(bars)...)
	s.draw(detail, f.slats(slats)...)
}

// pad draws the outline of a concrete pad on the ground.
func (s *site) pad(x0, y0, x1, y1 float64) {
	s.draw(paving, flat(x0, y0, x1, y1, 0).border())
}

// dash draws a run along the ground as dashes.
func (s *site) dash(points ...vec) {
	s.cables = append(s.cables, cable{ln.Path(points), runWidth, ""})
	s.draw(feeder, dashes(1.1, 0.8, points...)...)
}

// dashes cuts a line into dashes. They are cut in the model, not on the
// page, so they shorten with distance.
func dashes(on, off float64, points ...vec) ln.Paths {
	var paths ln.Paths
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		length := a.Distance(b)
		dir := b.Sub(a).DivScalar(length)
		for d := 0.0; d < length; d += on + off {
			end := math.Min(d+on, length)
			paths = append(paths, ln.Path{a.Add(dir.MulScalar(d)), a.Add(dir.MulScalar(end))})
		}
	}
	return paths
}

// A face is a rectangle, given by a corner and its two edges.
type face struct{ o, u, v vec }

// south is a wall facing south, west a wall facing west and flat a level
// surface.
func south(x0, x1, y, z0, z1 float64) face {
	return face{vec{x0, y, z0}, vec{x1 - x0, 0, 0}, vec{0, 0, z1 - z0}}
}

func west(x, y0, y1, z0, z1 float64) face {
	return face{vec{x, y0, z0}, vec{0, y1 - y0, 0}, vec{0, 0, z1 - z0}}
}

func flat(x0, y0, x1, y1, z float64) face {
	return face{vec{x0, y0, z}, vec{x1 - x0, 0, 0}, vec{0, y1 - y0, 0}}
}

func (f face) at(a, b float64) vec {
	return f.o.Add(f.u.MulScalar(a)).Add(f.v.MulScalar(b))
}

func (f face) border() ln.Path {
	return ln.Path{f.at(0, 0), f.at(1, 0), f.at(1, 1), f.at(0, 1), f.at(0, 0)}
}

// bars returns n evenly spaced lines across the face along v.
func (f face) bars(n int) ln.Paths {
	var paths ln.Paths
	for i := 1; i <= n; i++ {
		a := float64(i) / float64(n+1)
		paths = append(paths, ln.Path{f.at(a, 0), f.at(a, 1)})
	}
	return paths
}

// slats returns n evenly spaced lines across the face along u.
func (f face) slats(n int) ln.Paths {
	var paths ln.Paths
	for i := 1; i <= n; i++ {
		b := float64(i) / float64(n+1)
		paths = append(paths, ln.Path{f.at(0, b), f.at(1, b)})
	}
	return paths
}

// rim is how far outside a round solid its edges are drawn. The edges are
// polygons, and one drawn at the true radius would dip inside the solid
// between its corners and be hidden by it.
const rim = 1.004

// ring returns a circle around the z axis.
func ring(radius, z float64) ln.Path {
	var p ln.Path
	for i := 0; i <= 72; i++ {
		a := ln.Radians(float64(i * 5))
		p = append(p, vec{radius * math.Cos(a), radius * math.Sin(a), z})
	}
	return p
}

// tangents returns the two directions, as angles around the z axis, in
// which a circle of the given radius is seen edge-on from the eye.
func tangents(eye vec, radius float64) []float64 {
	dist := math.Hypot(eye.X, eye.Y)
	if dist <= radius {
		return nil
	}
	towards := math.Atan2(eye.Y, eye.X)
	spread := math.Acos(radius / dist)
	return []float64{towards - spread, towards + spread}
}

// A drum is a cylinder with closed ends, standing on the origin along z.
// ln.Cylinder is an open tube, which shows what is behind it through its
// ends, and its outline is drawn without them.
type drum struct {
	radius, height float64
	eye            vec // viewpoint, which decides where the silhouette falls
}

func (d *drum) Compile() {}

func (d *drum) BoundingBox() ln.Box {
	return ln.Box{Min: vec{-d.radius, -d.radius, 0}, Max: vec{d.radius, d.radius, d.height}}
}

func (d *drum) Contains(v vec, f float64) bool {
	return math.Hypot(v.X, v.Y) <= d.radius+f && v.Z >= -f && v.Z <= d.height+f
}

func (d *drum) Intersect(r ln.Ray) ln.Hit {
	const eps = 1e-5
	o, dir := r.Origin, r.Direction
	best := ln.INF
	if a := dir.X*dir.X + dir.Y*dir.Y; a > 1e-12 {
		b := 2 * (o.X*dir.X + o.Y*dir.Y)
		c := o.X*o.X + o.Y*o.Y - d.radius*d.radius
		if q := b*b - 4*a*c; q >= 0 {
			for _, t := range []float64{(-b - math.Sqrt(q)) / (2 * a), (-b + math.Sqrt(q)) / (2 * a)} {
				if z := o.Z + t*dir.Z; t > eps && t < best && z > 0 && z < d.height {
					best = t
				}
			}
		}
	}
	if dir.Z != 0 {
		for _, z := range []float64{0, d.height} {
			t := (z - o.Z) / dir.Z
			x, y := o.X+t*dir.X, o.Y+t*dir.Y
			if t > eps && t < best && x*x+y*y < d.radius*d.radius {
				best = t
			}
		}
	}
	if best == ln.INF {
		return ln.NoHit
	}
	return ln.Hit{Shape: d, T: best}
}

func (d *drum) Paths() ln.Paths {
	r := d.radius * rim
	paths := ln.Paths{ring(r, 0), ring(r, d.height)}
	for _, a := range tangents(d.eye, d.radius) {
		x, y := r*math.Cos(a), r*math.Sin(a)
		paths = append(paths, ln.Path{{x, y, 0}, {x, y, d.height}})
	}
	return paths
}

// A cone stands on the origin with its point up. Like drum, it closes the
// base that ln.Cone leaves open.
type cone struct {
	radius, height float64
	eye            vec
}

func (c *cone) Compile() {}

func (c *cone) BoundingBox() ln.Box {
	return ln.Box{Min: vec{-c.radius, -c.radius, 0}, Max: vec{c.radius, c.radius, c.height}}
}

func (c *cone) Contains(v vec, f float64) bool {
	return v.Z >= -f && v.Z <= c.height+f && math.Hypot(v.X, v.Y) <= c.radius*(1-v.Z/c.height)+f
}

func (c *cone) Intersect(r ln.Ray) ln.Hit {
	const eps = 1e-5
	o, dir := r.Origin, r.Direction
	best := ln.INF
	// The side is where x²+y² = k(z-height)², with k the squared slope.
	k := c.radius * c.radius / (c.height * c.height)
	oz := o.Z - c.height
	a := dir.X*dir.X + dir.Y*dir.Y - k*dir.Z*dir.Z
	b := 2 * (o.X*dir.X + o.Y*dir.Y - k*oz*dir.Z)
	cc := o.X*o.X + o.Y*o.Y - k*oz*oz
	if q := b*b - 4*a*cc; q >= 0 && math.Abs(a) > 1e-12 {
		for _, t := range []float64{(-b - math.Sqrt(q)) / (2 * a), (-b + math.Sqrt(q)) / (2 * a)} {
			if z := o.Z + t*dir.Z; t > eps && t < best && z > 0 && z < c.height {
				best = t
			}
		}
	}
	if dir.Z != 0 {
		t := -o.Z / dir.Z
		x, y := o.X+t*dir.X, o.Y+t*dir.Y
		if t > eps && t < best && x*x+y*y < c.radius*c.radius {
			best = t
		}
	}
	if best == ln.INF {
		return ln.NoHit
	}
	return ln.Hit{Shape: c, T: best}
}

func (c *cone) Paths() ln.Paths {
	r := c.radius * rim
	paths := ln.Paths{ring(r, 0)}
	// Seen from the eye, the cone is edge-on along the tangents to its base
	// from the point where the line from the tip to the eye meets the ground.
	t := c.height / (c.height - c.eye.Z)
	foot := vec{c.eye.X * t, c.eye.Y * t, 0}
	for _, a := range tangents(foot, c.radius) {
		paths = append(paths, ln.Path{{r * math.Cos(a), r * math.Sin(a), 0}, {0, 0, c.height * rim}})
	}
	return paths
}

func (s *site) build() {
	// The site sits on a slab, like a tile cut out of the ground.
	s.box(siteWest, -6, -1.5, 142, 90, 0)
	s.solar()
	s.storage()
	s.conversion()
	s.generation()
	s.fuelCells()
	s.switchgear()
	s.facility()
	s.utility()
	s.feeders()
	s.grounds()
}

const siteWest = 21.0 // the western edge of the slab

// The solar array is six tables west of the yard, with its own inverter.
var pvRows = []float64{2.5, 9.5, 16.5, 23.5, 30.5, 37.5}

const pvX, pvLength = 29.0, 24.0

func (s *site) solar() {
	for _, y := range pvRows {
		s.pvTable(pvX, y)
	}
	s.pad(56.3, 20.2, 60.1, 24)
	s.box(57, 20.8, 0, 59.4, 23.4, 2.4)
	s.panel(west(57, 21.1, 23.1, 0.2, 2.2), 1, 0)
	s.panel(south(57.3, 59.1, 20.8, 1.2, 2.1), 0, 4)
}

// pvTable adds one table of panels, raised to the north so it faces south.
func (s *site) pvTable(x, y float64) {
	const (
		tilt  = 25.0 // degrees
		depth = 4.2  // along the slope
		low   = 0.8  // height of the front edge
		thick = 0.1
	)
	m := ln.Rotate(vec{1, 0, 0}, ln.Radians(-tilt)).Translate(vec{x, y, low})
	s.scene.Add(ln.NewTransformedShape(ln.NewCube(vec{0, 0, -thick}, vec{pvLength, depth, 0}), m))
	glass := face{vec{}, vec{pvLength, 0, 0}, vec{0, depth, 0}}
	s.draw(outline, glass.border().Transform(m))
	s.draw(detail, glass.bars(11).Transform(m)...)
	s.draw(detail, glass.slats(1).Transform(m)...)
	for px := 2.0; px < pvLength; px += 5 {
		for _, py := range []float64{0.9, 3.3} {
			top := m.MulPosition(vec{px, py, -thick})
			s.draw(detail, ln.Path{{top.X, top.Y, 0}, top})
		}
	}
}

// The battery rack enclosures are four containers in a two by two block.
// Their DC cables leave by the aisle between the columns.
var (
	bessColumns = []float64{64, 81}
	bessRows    = []float64{14.5, 21.5}
)

const (
	bessLength, bessWidth, bessHeight = 12.2, 2.44, 2.9
	cooler                            = 0.9 // depth of the unit on a container's west end
	aisle                             = 78.15
)

func (s *site) storage() {
	const h = bessHeight
	for _, x := range bessColumns {
		for _, y := range bessRows {
			s.pad(x-1.6, y-0.7, x+bessLength+0.7, y+bessWidth+0.7)
			s.box(x, y, 0, x+bessLength, y+bessWidth, h)
			s.panel(south(x+0.3, x+bessLength-0.3, y, 0.25, h-0.2), 5, 0) // cabinet doors
			s.box(x-cooler, y+0.3, 0.4, x, y+bessWidth-0.3, 2.5)
			s.panel(west(x-cooler, y+0.55, y+bessWidth-0.55, 0.7, 2.2), 0, 5)
			for i := 0; i < 3; i++ { // roof hatches
				x0 := x + 1 + 3.7*float64(i)
				s.draw(detail, flat(x0, y+0.5, x0+2.8, y+bessWidth-0.5, h).border())
			}
		}
	}
}

// The conversion train stands along the front of the yard: the DC combiner
// at the foot of the battery aisle, then the PCS and the step-up
// transformer. Its cables run along one line.
const (
	combinerX = aisle - 1.2 // each is the western end of its equipment
	pcsX      = 87.0
	xfmrX     = 100.5
	trainY    = 5.3
)

func (s *site) conversion() {
	s.pad(combinerX-0.7, 3.9, combinerX+3.1, 6.7)
	s.box(combinerX, 4.6, 0, combinerX+2.4, 6, 2.2)
	s.panel(south(combinerX+0.2, combinerX+2.2, 4.6, 0.2, 2), 1, 0)

	// The PCS is two inverter cabinets on a skid.
	s.pad(pcsX-0.7, 3.6, pcsX+7.1, 7.6)
	s.box(pcsX, 4.3, 0, pcsX+6.4, 6.9, 0.3)
	for _, x := range []float64{pcsX + 0.3, pcsX + 3.4} {
		s.box(x, 4.5, 0.3, x+2.7, 6.7, 2.6)
		s.panel(south(x+0.2, x+1.3, 4.5, 0.5, 2.4), 0, 0) // door
		s.panel(south(x+1.5, x+2.5, 4.5, 1.3, 2.4), 0, 4) // louvre
	}
	s.panel(west(pcsX+0.3, 4.8, 6.4, 1.3, 2.4), 0, 4)

	s.transformer(xfmrX, 4.7)
}

// transformer adds an oil-filled transformer, with the south-west corner of
// its tank at (x, y).
func (s *site) transformer(x, y float64) {
	s.pad(x-1.8, y-1.2, x+4, y+3.4)
	s.box(x, y, 0, x+2.2, y+2.2, 2.6) // tank
	for _, rx := range []float64{x - 0.9, x + 2.2} {
		s.box(rx, y+0.2, 0.5, rx+0.9, y+2, 2.4) // radiators
		s.draw(detail, south(rx, rx+0.9, y+0.2, 0.5, 2.4).bars(2)...)
		s.draw(detail, flat(rx, y+0.2, rx+0.9, y+2, 2.4).slats(5)...)
	}
	s.draw(detail, west(x-0.9, y+0.2, y+2, 0.5, 2.4).bars(5)...)
	for i := 0; i < 3; i++ { // bushings
		bx := x + 0.5 + 0.6*float64(i)
		s.drum(vec{bx, y + 0.6, 2.6}, vec{bx, y + 0.6, 3.5}, 0.11)
	}
	s.drum(vec{x + 0.1, y + 1.7, 3.2}, vec{x + 2.1, y + 1.7, 3.2}, 0.3) // conservator
	for _, sx := range []float64{x + 0.5, x + 1.7} {
		s.draw(detail, ln.Path{{sx, y + 1.7, 2.6}, {sx, y + 1.7, 2.95}})
	}
}

// The generators are three enclosed sets side by side, radiators to the south.
var genColumns = []float64{106, 113, 120}

const genY, genWidth, genLength = 5.0, 3.0, 9.0

func (s *site) generation() {
	const base, h = 0.7, 3.6
	for _, x := range genColumns {
		y := genY
		s.pad(x-0.9, y-0.9, x+genWidth+0.9, y+genLength+0.9)
		s.box(x-0.12, y-0.12, 0, x+genWidth+0.12, y+genLength+0.12, base) // fuel tank in the base
		s.box(x, y, base, x+genWidth, y+genLength, h)
		s.panel(south(x+0.35, x+genWidth-0.35, y, base+0.4, h-0.3), 0, 7)                 // radiator grille
		s.panel(west(x, y+1.4, y+genLength-1, base+0.25, h-0.35), 2, 0)                   // service doors
		s.box(x+0.5, y+0.5, h, x+genWidth-0.5, y+2.4, h+0.5)                              // radiator hood
		s.drum(vec{x + genWidth/2, y + 6.4, h}, vec{x + genWidth/2, y + 6.4, h + 2}, 0.3) // exhaust
	}
}

// The fuel cells are two rows of modules east of the generators.
var fuelRows = []float64{5, 8.7}

const fuelX, fuelLength, fuelWidth = 126.0, 9.0, 1.3

func (s *site) fuelCells() {
	const h = 2.1
	s.pad(fuelX-1.3, fuelRows[0]-0.8, fuelX+fuelLength+0.7, fuelRows[1]+fuelWidth+0.8)
	for _, y := range fuelRows {
		s.box(fuelX, y, 0, fuelX+fuelLength, y+fuelWidth, h)
		s.panel(south(fuelX+0.15, fuelX+fuelLength-0.15, y, 0.2, h-0.2), 7, 0)
		s.draw(detail, flat(fuelX, y, fuelX+fuelLength, y+fuelWidth, h).bars(7)...)
	}
}

// The switchgear house is where every source, the utility and the customer
// meet.
const swgrX0, swgrY0, swgrX1, swgrY1 = 98.0, 26.0, 114.0, 30.6

func (s *site) switchgear() {
	const h = 3.7
	x0, y0, x1, y1 := swgrX0, swgrY0, swgrX1, swgrY1
	s.pad(x0-1.6, y0-1.5, x1+1, y1+1)
	s.box(x0, y0, 0, x1, y1, h)
	s.box(x0-0.3, y0-0.3, h, x1+0.3, y1+0.3, h+0.2) // roof
	for _, x := range []float64{x0 + 1.4, x1 - 3.2} {
		s.panel(south(x, x+1.8, y0, 0, 2.3), 1, 0) // double doors
	}
	for _, x := range []float64{x0 + 4, x1 - 6} {
		s.panel(south(x, x+2, y0, 1.5, 2.7), 0, 4) // louvres
	}
	for _, y := range []float64{y0 + 0.5, y0 + 2.9} { // air conditioners
		s.box(x0-0.6, y, 0.7, x0, y+1.2, 2.9)
		s.panel(west(x0-0.6, y+0.15, y+1.05, 1, 2), 0, 3)
	}
}

// The customer's facility is a warehouse-like block with an office wing.
const (
	facilityY = 48.0  // its south wall
	serviceX  = 105.0 // where its feeder arrives, clear of the dock doors
)

func (s *site) facility() {
	const h = 10.0
	s.box(72, facilityY, 0, 134, 82, h)
	s.draw(detail, flat(72.7, facilityY+0.7, 133.3, 81.3, h).border()) // parapet
	for i := 0; i < 4; i++ {                                           // dock doors
		x := 78 + 7*float64(i)
		s.panel(south(x, x+4.5, facilityY, 0, 4.8), 0, 5)
	}
	s.panel(south(74.2, 75.4, facilityY, 0, 2.3), 0, 0)
	s.panel(west(72, 52, 78, 6.4, 8.2), 12, 0) // high windows
	for _, y := range []float64{56, 71} {      // rooftop air handlers
		for i := 0; i < 4; i++ {
			x := 82 + 13*float64(i)
			s.box(x, y, h, x+3.2, y+2.4, h+1.6)
			s.panel(south(x+0.3, x+2.9, y, h+0.3, h+1.3), 0, 3)
		}
	}
	// Office wing.
	const wing = 5.5
	s.box(112, 40, 0, 134, facilityY, wing)
	s.draw(detail, flat(112.6, 40.6, 133.4, facilityY, wing).border())
	for _, z := range []float64{1, 3.4} {
		s.panel(south(113.5, 132.5, 40, z, z+1.4), 9, 0)
		s.panel(west(112, 41, 47, z, z+1.4), 2, 0)
	}
}

// The utility supply arrives on a pole line from the west and ends at a
// riser pole, where it goes underground.
var poleXs = []float64{32, 58}

const poleY, poleTop, poleSpan = 54.0, 12.0, 26.0

func (s *site) utility() {
	phases := []vec{{0, -1.1, -0.05}, {0, 0, 0.35}, {0, 1.1, -0.05}} // conductor positions about the pole top
	for i, x := range poleXs {
		top := vec{x, poleY, poleTop}
		s.drum(vec{x, poleY, 0}, top, 0.17)
		s.box(x-0.1, poleY-1.3, poleTop-0.6, x+0.1, poleY+1.3, poleTop-0.4) // crossarm
		for _, p := range phases {
			s.draw(detail, ln.Path{top.Add(vec{0, p.Y, p.Z - 0.35}), top.Add(p)}) // insulator
			// The span arriving from the west. The first one starts at a
			// pole beyond the edge of the slab, and is cut off there.
			previous, from := x-poleSpan, (siteWest-(x-poleSpan))/poleSpan
			if i > 0 {
				previous, from = poleXs[i-1], 0
			}
			s.draw(detail, span(vec{previous, poleY, poleTop}.Add(p), top.Add(p), 0.9, from))
		}
	}
	riser := poleXs[len(poleXs)-1]
	s.box(riser-0.4, poleY-0.3, 8, riser+0.4, poleY+0.3, 9) // recloser
	// Trees along the northern boundary, behind the line.
	for _, t := range [][3]float64{{23.5, 87, 7}, {25, 79, 8}, {34, 85, 9.5}, {39, 77, 7.5}, {58, 85, 9}, {64, 78, 8}} {
		s.tree(t[0], t[1], t[2])
	}
}

// span returns the part of a sagging conductor from a to b that lies
// beyond the given fraction of the way along.
func span(a, b vec, sag, from float64) ln.Path {
	const n = 24
	var p ln.Path
	for i := 0; i <= n; i++ {
		t := from + (1-from)*float64(i)/n
		v := a.Add(b.Sub(a).MulScalar(t))
		v.Z -= 4 * sag * t * (1 - t)
		p = append(p, v)
	}
	return p
}

// Where the underground runs go. The markers are placed on the same lines.
const (
	genBus     = 19.5 // the generators' run along the yard
	mvRunX     = xfmrX + 1.1
	genEntryX  = 110.0
	solarRunY  = 32.5
	utilityRun = 40.0
	utilityX   = 102.5
	fuelEntryY = 27.5
)

// feeders draws the underground runs that tie everything to the switchgear.
func (s *site) feeders() {
	g := func(x, y float64) vec { return vec{x, y, 0} }

	// Batteries: DC from each container to the aisle, down it to the
	// combiner, along the train, then medium voltage to the switchgear.
	for _, y := range bessRows {
		s.dash(g(bessColumns[0]+bessLength, y+bessWidth/2), g(bessColumns[1]-cooler, y+bessWidth/2))
	}
	s.dash(g(aisle, bessRows[1]+bessWidth/2), g(aisle, 6))
	s.dash(g(combinerX+2.4, trainY), g(pcsX, trainY))
	s.dash(g(pcsX+6.4, trainY), g(xfmrX-0.9, trainY))
	s.dash(g(mvRunX, 6.9), g(mvRunX, swgrY0))

	// Generators: north to a common run, then into the switchgear.
	for _, x := range genColumns {
		s.dash(g(x+genWidth/2, genY+genLength+0.12), g(x+genWidth/2, genBus))
	}
	s.dash(g(genColumns[len(genColumns)-1]+genWidth/2, genBus), g(genColumns[0]+genWidth/2, genBus))
	s.dash(g(genEntryX, genBus), g(genEntryX, swgrY0))

	// Fuel cells: a header across the row ends, north past the
	// generators, then into the east end of the switchgear.
	header := fuelX - 0.7
	for _, y := range fuelRows {
		s.dash(g(fuelX, y+fuelWidth/2), g(header, y+fuelWidth/2))
	}
	s.dash(g(header, fuelRows[0]+fuelWidth/2), g(header, fuelEntryY), g(swgrX1, fuelEntryY))

	// Solar: each table to a collector, then by way of the inverter round
	// the north of the yard.
	const collector = 55.0
	for _, y := range pvRows {
		s.dash(g(pvX+pvLength, y+1.9), g(collector, y+1.9))
	}
	s.dash(g(collector, pvRows[0]+1.9), g(collector, pvRows[len(pvRows)-1]+1.9))
	s.dash(g(collector, 22.1), g(57, 22.1))
	s.dash(g(58.2, 23.4), g(58.2, solarRunY), g(swgrX0+2, solarRunY), g(swgrX0+2, swgrY1))

	// Out of the switchgear: to the utility's riser pole and to the customer.
	riser := poleXs[len(poleXs)-1]
	s.dash(g(utilityX, swgrY1), g(utilityX, utilityRun), g(riser, utilityRun), g(riser, poleY))
	s.dash(g(serviceX, swgrY1), g(serviceX, facilityY))
}

func (s *site) grounds() {
	s.pad(61.5, 0, 136, 36) // equipment yard
	for _, y := range []float64{42.5, 46.5} {
		s.draw(paving, ln.Path{{siteWest, y, 0}, {112, y, 0}}) // access road
	}
}

// A camera looks at a target from a compass bearing and a height above the
// horizon, both in degrees. The bearing is measured from south towards west.
type camera struct {
	eye    vec
	matrix ln.Matrix
}

func newCamera(target vec, bearing, elevation, distance float64) camera {
	b, e := ln.Radians(bearing), ln.Radians(elevation)
	away := vec{-math.Sin(b) * math.Cos(e), -math.Cos(b) * math.Cos(e), math.Sin(e)}
	eye := target.Add(away.MulScalar(distance))
	m := ln.LookAt(eye, target, vec{0, 0, 1}).Perspective(30, 1, distance/10, distance*10)
	return camera{eye, m}
}

// inView projects a point and reports whether it can be seen. Unlike
// ln.ClipFilter it does not clip to the view; the drawing is fitted to the
// page once it is known how far it extends.
type inView struct {
	camera
	scene *ln.Scene
}

func (f inView) Filter(v vec) (vec, bool) {
	return f.matrix.MulPositionW(v), f.scene.Visible(f.eye, v)
}

// The annotations follow a typical battery and generator set microgrid. The
// numbers are its cable interfaces, in the order power flows through them.

// The names of the equipment that carries a maker's name. They are generic
// here; a file added to the package can set them in its init.
var names = struct {
	gensets, genset string // on the site, and close up
	switchgear      string
	compartment     string // the control compartment of the switchgear
}{"Generator sets", "Generator set", "Switchgear", "Control\ncompartment"}

// A callout names a point on the model. A leader runs from the point to an
// offset from it, in page units, and the text carries on from there: to the
// side if the leader goes sideways, otherwise centred above or below it.
type callout struct {
	text   string // lines separated by \n
	at     vec
	dx, dy float64
}

// A marker is a numbered badge at a point on the model.
type marker struct {
	n  int
	at vec
}

// A tag is a small label such as the one on the end of a cable. It sits on
// its point, turned to lie along the line towards along, or, if dx or dy is
// set, level at that offset in page units with a leader back to the point.
type tag struct {
	text   string
	at     vec
	along  vec
	dx, dy float64
	angle  float64 // degrees on the page, worked out when rendering
}

// A view is what is written on a drawing of a model.
type view struct {
	callouts []callout
	markers  []marker
	tags     []tag
	note     bool    // whether interface 9 gets its note in the corner
	legend   legend  // drawn if it has rows
	spread   float64 // scales the callouts' offsets
}

// A legend is a box that says what the numbers on a drawing stand for.
type legend struct {
	title   string
	rows    []legendRow
	x, y, w float64 // its top left corner and its width, in page units
}

type legendRow struct {
	n            int
	text, detail string // the detail goes on a second line, smaller
}

const (
	legendSize  = 20.0
	legendSmall = 16.0                           // the size of a row's detail
	legendPad   = 14.0                           // inside the box
	legendTitle = 32.0                           // the height of the title's line
	legendIn    = legendPad + 2*badgeRadius + 12 // where the text starts
)

func (r legendRow) height() float64 {
	if r.detail != "" {
		return 54
	}
	return 34
}

func (l legend) height() float64 {
	h := 2 * legendPad
	if l.title != "" {
		h += legendTitle
	}
	for _, r := range l.rows {
		h += r.height()
	}
	return h
}

// What is known about the cable at an interface: what it is, and a line of
// detail. The table is empty here, which leaves the cable lists off the
// drawings; a file added to the package can fill it in its init.
type cableNote struct{ kind, detail string }

var cables = map[int]cableNote{}

// siteLegend lists the cable at each interface, top right of a slide.
func siteLegend() legend {
	const w = 400
	l := legend{title: "Cable at each interface", x: pageWidth - 60 - w, y: 60, w: w}
	for n := 1; n < noteNumber; n++ {
		if c, ok := cables[n]; ok {
			l.rows = append(l.rows, legendRow{n: n, text: c.kind})
		}
	}
	return l
}

// caption is a legend of one line, for a close-up of a single interface.
func caption(n int, x, y, w float64) legend {
	c, ok := cables[n]
	if !ok {
		return legend{}
	}
	return legend{rows: []legendRow{{n, c.kind, c.detail}}, x: x, y: y, w: w}
}

// siteView is what is written on the site. The offsets are set by eye for
// the default camera, so that each leader crosses as little of the drawing
// as it can.
func siteView() view {
	return view{
		callouts: []callout{
			{"Solar", vec{41, 4.4, 1.7}, 0, 142},
			{"Battery rack enclosures", vec{66.5, bessRows[0], 1}, 0, 247},
			{"DC combiner", vec{aisle, 4.6, 1.1}, 0, 170},
			{"PCS / inverter", vec{pcsX + 1.65, 4.5, 1.3}, 0, 160},
			{"Step-up XFMR", vec{xfmrX + 1.1, 4.7, 1.3}, 0, 160},
			{names.gensets, vec{genColumns[1] + genWidth/2, genY, 2.2}, 0, 166},
			{"Fuel cell", vec{fuelX + fuelLength/2, fuelRows[0], 1.2}, 0, 132},
			{names.switchgear, vec{112.5, 28.3, 3.9}, 314, -45},
			{"Customer", vec{130, 72, 10}, 110, -30},
			{"Utility", vec{poleXs[0], poleY, poleTop + 0.35}, 0, -125},
		},
		markers: []marker{
			{1, vec{bessColumns[0] + bessLength/2, bessRows[0], bessHeight / 2}}, // battery racks to rack DC disconnect, inside
			{2, vec{aisle, 11, 0}},                              // racks to DC combiner
			{3, vec{(combinerX + 2.4 + pcsX) / 2, trainY, 0}},   // DC combiner to PCS
			{4, vec{(pcsX + 6.4 + xfmrX - 0.9) / 2, trainY, 0}}, // PCS to step-up transformer
			{5, vec{mvRunX, 18, 0}},                             // transformer to switchgear
			{6, vec{genEntryX, (genBus + swgrY0) / 2, 0}},       // generator sets to switchgear
			{7, vec{(swgrX0 + swgrX1) / 2, swgrY0, 2.1}},        // switchgear internal wiring
			{8, vec{serviceX, 41, 0}},                           // switchgear to customer
			{8, vec{80, utilityRun, 0}},                         // switchgear to utility
		},
		note:   true,
		spread: 1,
	}
}

// Interface 9 runs everywhere, so it gets a note in the corner of the page
// in place of a marker. The note is set in from the bottom right corner.
const (
	noteNumber        = 9
	noteTitle         = "Controls, communications & grounding"
	noteDetail        = "300/600 V / 24 VDC  •  control & instrumentation cable  •  bare Cu grounding"
	noteW, noteH      = 624.0, 68.0
	noteRight         = 60.0
	noteBottom        = 46.0
	noteBadge, noteIn = 32.0, 60.0 // how far in the badge and the text sit
)

// A frame is the part of the page a drawing is fitted to.
type frame struct {
	x0, y0, x1, y1 float64
	side           float64 // where the drawing sits if it is narrower: 0 left, 0.5 centre, 1 right
}

// A drawing is the model as seen by the camera, in page coordinates.
type drawing struct {
	width, height float64
	layers        [numLayers]ln.Paths
	cables        []cable
	view          view // each at holds the page position
}

// render projects the site and scales it to fit the frame.
func (s *site) render(cam camera, v view, width, height float64, fit frame, step float64) drawing {
	s.scene.Compile()
	seen := inView{cam, &s.scene}
	d := drawing{width: width, height: height}
	var all ln.Paths
	for i, paths := range s.layers {
		d.layers[i] = paths.Chop(step).Filter(seen).Simplify(1e-6)
		all = append(all, d.layers[i]...)
	}
	for _, c := range s.cables {
		for _, p := range c.path.Chop(step).Filter(seen) {
			d.cables = append(d.cables, cable{p.Simplify(1e-6), c.width, c.colour})
			all = append(all, p)
		}
	}
	box := all.BoundingBox()
	size, mid := box.Size(), box.Center()
	scale := math.Min((fit.x1-fit.x0)/size.X, (fit.y1-fit.y0)/size.Y)
	// Page coordinates run down from the top left corner.
	toPage := ln.Translate(vec{-mid.X, -mid.Y, 0}).Scale(vec{scale, -scale, 0}).
		Translate(vec{fit.x0 + size.X*scale/2 + (fit.x1-fit.x0-size.X*scale)*fit.side, (fit.y0 + fit.y1) / 2, 0})
	for i := range d.layers {
		d.layers[i] = d.layers[i].Transform(toPage)
	}
	for i := range d.cables {
		d.cables[i].path = d.cables[i].path.Transform(toPage)
	}
	onPage := func(p vec) vec { return toPage.MulPosition(cam.matrix.MulPositionW(p)) }
	d.view.note = v.note
	d.view.legend = v.legend
	for _, c := range v.callouts {
		c.at, c.dx, c.dy = onPage(c.at), c.dx*v.spread, c.dy*v.spread
		d.view.callouts = append(d.view.callouts, c)
	}
	for _, m := range v.markers {
		m.at = onPage(m.at)
		d.view.markers = append(d.view.markers, m)
	}
	for _, t := range v.tags {
		a, b := onPage(t.at), onPage(t.along)
		if t.dx == 0 && t.dy == 0 {
			t.angle = ln.Degrees(math.Atan2(b.Y-a.Y, b.X-a.X))
			if t.angle > 90 || t.angle < -90 {
				t.angle += 180 // keep the text the right way up
			}
		}
		t.at = a
		d.view.tags = append(d.view.tags, t)
	}
	return d
}

// Colours and sizes of the annotations, in page units.
const (
	ink         = "#141414"
	inkLevel    = 0x14 / 255.0 // the same grey, for where opacity is needed
	badgeGreen  = "#2E7D32"
	noteGrey    = "#F4F4F4"
	detailGrey  = "#595959"
	cableOrange = "#F0801A"
	casing      = 1.3 // the dark edge on each side of a cable
	nameSize    = 22.0
	lineHeight  = 1.25 * nameSize
	badgeRadius = 13.0
	badgeSize   = 16.0
	detailSize  = 15.0
	tagSize     = 15.0
	tagHeight   = 24.0
)

// end is the far end of a callout's leader.
func (c callout) end() (x, y float64) {
	return c.at.X + c.dx, c.at.Y + c.dy
}

// A textLine is one line of a callout. Its baseline starts at, is centred
// on or ends at (x, y), as align is 0, 0.5 or 1.
type textLine struct {
	text        string
	x, y, align float64
}

func (c callout) lines() []textLine {
	const gap = 9.0 // between the leader and the text
	parts := strings.Split(c.text, "\n")
	spread := float64(len(parts)-1) * lineHeight
	x, y := c.end()
	var align, first float64 // first is the middle of the first line
	switch {
	case c.dx > 0:
		align, x, first = 0, x+gap, y-spread/2
	case c.dx < 0:
		align, x, first = 1, x-gap, y-spread/2
	case c.dy > 0:
		align, first = 0.5, y+gap+lineHeight/2
	default:
		align, first = 0.5, y-gap-lineHeight/2-spread
	}
	var lines []textLine
	for i, text := range parts {
		lines = append(lines, textLine{text, x, first + float64(i)*lineHeight + baseline(nameSize), align})
	}
	return lines
}

// baseline is how far below its middle a line of text is set. Capitals and
// figures are about 0.7 of the font size tall.
func baseline(size float64) float64 {
	return 0.35 * size
}

// width is how wide the tag's box is. Bold text runs to about 0.6 of its
// size for each character.
func (t tag) width() float64 {
	return 0.6*tagSize*float64(len(t.text)) + 14
}

// colourOf is the colour a cable is drawn in.
func colourOf(c cable) string {
	if c.colour != "" {
		return c.colour
	}
	return cableOrange
}

// What goes on a drawing when it is written out.
type options struct {
	annotated   bool // names, numbers and tags
	cabled      bool // runs as coloured bands in place of dashes
	transparent bool // no white behind a PNG
}

func (d drawing) writeSVG(name string, o options) error {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" width="%g" height="%g">`+"\n",
		d.width, d.height, d.width, d.height)
	fmt.Fprintf(&b, `<g fill="none" stroke="%s" stroke-linecap="round" stroke-linejoin="round">`+"\n", ink)
	for i, paths := range d.layers {
		if i == feeder && o.cabled {
			continue
		}
		fmt.Fprintf(&b, `<path id="%s" stroke-width="%g" stroke-opacity="%g" d="%s"/>`+"\n",
			styles[i].name, styles[i].width, styles[i].opacity, svgPath(paths...))
	}
	b.WriteString("</g>\n")
	if o.cabled {
		b.WriteString(`<g id="cables" fill="none" stroke-linejoin="round">` + "\n")
		for _, c := range d.cables {
			p := svgPath(c.path)
			fmt.Fprintf(&b, `<path stroke="%s" stroke-width="%g" d="%s"/>`, ink, c.width+2*casing, p)
			fmt.Fprintf(&b, `<path stroke="%s" stroke-width="%g" d="%s"/>`+"\n", colourOf(c), c.width, p)
		}
		b.WriteString("</g>\n")
	}
	if o.annotated {
		const font = `font-family="Arial, Helvetica, sans-serif"`
		badge := func(n int, x, y float64) {
			fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="%g" fill="%s" stroke="#fff" stroke-width="2"/>`, x, y, badgeRadius, badgeGreen)
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" fill="#fff" font-size="%g" font-weight="bold" text-anchor="middle">%d</text>`+"\n",
				x, y+baseline(badgeSize), badgeSize, n)
		}

		fmt.Fprintf(&b, `<g id="tags" %s font-size="%g" font-weight="bold" text-anchor="middle" stroke="%s" stroke-width="1.2">`+"\n", font, tagSize, ink)
		for _, t := range d.view.tags {
			x, y, w := t.at.X+t.dx, t.at.Y+t.dy, t.width()
			if t.dx != 0 || t.dy != 0 {
				fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f"/>`, t.at.X, t.at.Y, x, y)
			}
			fmt.Fprintf(&b, `<g transform="rotate(%.2f %.2f %.2f)">`, t.angle, x, y)
			fmt.Fprintf(&b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%g" rx="4" fill="#fff"/>`, x-w/2, y-tagHeight/2, w, tagHeight)
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" fill="%s" stroke="none">%s</text></g>`+"\n", x, y+baseline(tagSize), ink, html.EscapeString(t.text))
		}
		b.WriteString("</g>\n")

		fmt.Fprintf(&b, `<g id="names" %s font-size="%g" font-weight="bold" stroke="%s" stroke-width="1.2" fill="%s">`+"\n", font, nameSize, ink, ink)
		anchors := map[float64]string{0: "start", 0.5: "middle", 1: "end"}
		for _, c := range d.view.callouts {
			x, y := c.end()
			fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f"/>`, c.at.X, c.at.Y, x, y)
			fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="3.5" stroke="none"/>`+"\n", c.at.X, c.at.Y)
			for _, l := range c.lines() {
				fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" text-anchor="%s" stroke="none">%s</text>`+"\n",
					l.x, l.y, anchors[l.align], html.EscapeString(l.text))
			}
		}
		b.WriteString("</g>\n")

		fmt.Fprintf(&b, `<g id="interfaces" %s>`+"\n", font)
		for _, m := range d.view.markers {
			badge(m.n, m.at.X, m.at.Y)
		}
		if d.view.note {
			x, y := d.width-noteRight-noteW, d.height-noteBottom-noteH
			fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" rx="10" fill="%s" stroke="%s" stroke-width="1.2"/>`+"\n",
				x, y, noteW, noteH, noteGrey, ink)
			badge(noteNumber, x+noteBadge, y+noteH/2)
			fmt.Fprintf(&b, `<text x="%g" y="%.2f" fill="%s" font-size="%g" font-weight="bold">%s</text>`+"\n",
				x+noteIn, y+noteH/2-11+baseline(nameSize-2), ink, nameSize-2, html.EscapeString(noteTitle))
			fmt.Fprintf(&b, `<text x="%g" y="%.2f" fill="%s" font-size="%g">%s</text>`+"\n",
				x+noteIn, y+noteH/2+14+baseline(detailSize), detailGrey, detailSize, html.EscapeString(noteDetail))
		}
		if l := d.view.legend; len(l.rows) > 0 {
			fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" rx="10" fill="%s" stroke="%s" stroke-width="1.2"/>`+"\n",
				l.x, l.y, l.w, l.height(), noteGrey, ink)
			y := l.y + legendPad
			if l.title != "" {
				fmt.Fprintf(&b, `<text x="%g" y="%.2f" fill="%s" font-size="%g" font-weight="bold">%s</text>`+"\n",
					l.x+legendPad, y+legendTitle/2-3+baseline(legendSize), ink, legendSize, html.EscapeString(l.title))
				y += legendTitle
			}
			for _, r := range l.rows {
				mid := y + r.height()/2
				badge(r.n, l.x+legendPad+badgeRadius, mid)
				if r.detail != "" {
					fmt.Fprintf(&b, `<text x="%g" y="%.2f" fill="%s" font-size="%g">%s</text>`+"\n",
						l.x+legendIn, mid+14+baseline(legendSmall), detailGrey, legendSmall, html.EscapeString(r.detail))
					mid -= 11
				}
				fmt.Fprintf(&b, `<text x="%g" y="%.2f" fill="%s" font-size="%g" font-weight="bold">%s</text>`+"\n",
					l.x+legendIn, mid+baseline(legendSize), ink, legendSize, html.EscapeString(r.text))
				y += r.height()
			}
		}
		b.WriteString("</g>\n")
	}
	b.WriteString("</svg>\n")
	return os.WriteFile(name, []byte(b.String()), 0o644)
}

// svgPath writes paths as the data of one SVG path.
func svgPath(paths ...ln.Path) string {
	var b strings.Builder
	for _, p := range paths {
		for j, v := range p {
			cmd := "L"
			if j == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&b, "%s%.2f %.2f", cmd, v.X, v.Y)
		}
	}
	return b.String()
}

// writePNG draws the page at k pixels per page unit.
func (d drawing) writePNG(name string, o options, k float64) error {
	dc := gg.NewContext(int(d.width*k), int(d.height*k))
	if !o.transparent {
		dc.SetRGB(1, 1, 1)
		dc.Clear()
	}
	trace := func(p ln.Path) {
		dc.NewSubPath()
		for _, v := range p {
			dc.LineTo(v.X*k, v.Y*k)
		}
	}
	dc.SetLineCap(gg.LineCapRound)
	dc.SetLineJoin(gg.LineJoinRound)
	for i, paths := range d.layers {
		if i == feeder && o.cabled {
			continue
		}
		dc.SetRGBA(inkLevel, inkLevel, inkLevel, styles[i].opacity)
		dc.SetLineWidth(styles[i].width * k)
		for _, p := range paths {
			trace(p)
		}
		dc.Stroke()
	}
	if o.cabled {
		dc.SetLineCap(gg.LineCapButt)
		for _, c := range d.cables {
			trace(c.path)
			dc.SetHexColor(ink)
			dc.SetLineWidth((c.width + 2*casing) * k)
			dc.StrokePreserve()
			dc.SetHexColor(colourOf(c))
			dc.SetLineWidth(c.width * k)
			dc.Stroke()
		}
		dc.SetLineCap(gg.LineCapRound)
	}
	if !o.annotated {
		return dc.SavePNG(name)
	}

	regular, err := truetype.Parse(goregular.TTF)
	if err != nil {
		return err
	}
	bold, err := truetype.Parse(gobold.TTF)
	if err != nil {
		return err
	}
	face := func(f *truetype.Font, size float64) {
		dc.SetFontFace(truetype.NewFace(f, &truetype.Options{Size: size * k}))
	}
	badge := func(n int, x, y float64) {
		dc.DrawCircle(x*k, y*k, badgeRadius*k)
		dc.SetHexColor(badgeGreen)
		dc.FillPreserve()
		dc.SetRGB(1, 1, 1)
		dc.SetLineWidth(2 * k)
		dc.Stroke()
		face(bold, badgeSize)
		dc.DrawStringAnchored(fmt.Sprint(n), x*k, (y+baseline(badgeSize))*k, 0.5, 0)
	}

	face(bold, tagSize)
	dc.SetLineWidth(1.2 * k)
	for _, t := range d.view.tags {
		x, y, w := t.at.X+t.dx, t.at.Y+t.dy, t.width()
		dc.SetHexColor(ink)
		if t.dx != 0 || t.dy != 0 {
			dc.DrawLine(t.at.X*k, t.at.Y*k, x*k, y*k)
			dc.Stroke()
		}
		dc.Push()
		dc.RotateAbout(ln.Radians(t.angle), x*k, y*k)
		dc.DrawRoundedRectangle((x-w/2)*k, (y-tagHeight/2)*k, w*k, tagHeight*k, 4*k)
		dc.SetRGB(1, 1, 1)
		dc.FillPreserve()
		dc.SetHexColor(ink)
		dc.Stroke()
		dc.DrawStringAnchored(t.text, x*k, (y+baseline(tagSize))*k, 0.5, 0)
		dc.Pop()
	}

	dc.SetHexColor(ink)
	dc.SetLineWidth(1.2 * k)
	face(bold, nameSize)
	for _, c := range d.view.callouts {
		x, y := c.end()
		dc.DrawLine(c.at.X*k, c.at.Y*k, x*k, y*k)
		dc.Stroke()
		dc.DrawCircle(c.at.X*k, c.at.Y*k, 3.5*k)
		dc.Fill()
		for _, l := range c.lines() {
			dc.DrawStringAnchored(l.text, l.x*k, l.y*k, l.align, 0)
		}
	}

	for _, m := range d.view.markers {
		badge(m.n, m.at.X, m.at.Y)
	}
	if d.view.note {
		x, y := d.width-noteRight-noteW, d.height-noteBottom-noteH
		dc.DrawRoundedRectangle(x*k, y*k, noteW*k, noteH*k, 10*k)
		dc.SetHexColor(noteGrey)
		dc.FillPreserve()
		dc.SetHexColor(ink)
		dc.SetLineWidth(1.2 * k)
		dc.Stroke()
		badge(noteNumber, x+noteBadge, y+noteH/2)
		dc.SetHexColor(ink)
		face(bold, nameSize-2)
		dc.DrawString(noteTitle, (x+noteIn)*k, (y+noteH/2-11+baseline(nameSize-2))*k)
		dc.SetHexColor(detailGrey)
		face(regular, detailSize)
		dc.DrawString(noteDetail, (x+noteIn)*k, (y+noteH/2+14+baseline(detailSize))*k)
	}
	if l := d.view.legend; len(l.rows) > 0 {
		dc.DrawRoundedRectangle(l.x*k, l.y*k, l.w*k, l.height()*k, 10*k)
		dc.SetHexColor(noteGrey)
		dc.FillPreserve()
		dc.SetHexColor(ink)
		dc.SetLineWidth(1.2 * k)
		dc.Stroke()
		y := l.y + legendPad
		if l.title != "" {
			face(bold, legendSize)
			dc.DrawString(l.title, (l.x+legendPad)*k, (y+legendTitle/2-3+baseline(legendSize))*k)
			y += legendTitle
		}
		for _, r := range l.rows {
			mid := y + r.height()/2
			badge(r.n, l.x+legendPad+badgeRadius, mid)
			if r.detail != "" {
				dc.SetHexColor(detailGrey)
				face(regular, legendSmall)
				dc.DrawString(r.detail, (l.x+legendIn)*k, (mid+14+baseline(legendSmall))*k)
				mid -= 11
			}
			dc.SetHexColor(ink)
			face(bold, legendSize)
			dc.DrawString(r.text, (l.x+legendIn)*k, (mid+baseline(legendSize))*k)
			y += r.height()
		}
	}
	return dc.SavePNG(name)
}

// A page is 16:9. The whole of it is used for a drawing on its own; one for
// a slide leaves a band clear at the top for the slide's heading.
const pageWidth, pageHeight = 1920.0, 1080.0

var (
	whole   = frame{60, 60, pageWidth - 60, pageHeight - 60, 0.5}
	onSlide = frame{56, 214, pageWidth - 56, pageHeight - 36, 0.5}
)

// An extra is a further drawing, of a model of its own.
type extra struct {
	name     string
	build    func(eye vec) (*site, view)
	target   vec     // what the camera looks at
	distance float64 // and from how far
	step     float64 // how finely lines are cut to test what is hidden
	side     float64 // where the drawing sits in its frame
}

// The two close-ups. Another file in the package can add drawings to these.
var extras = []extra{
	{"kit-feeder", feederKit, vec{8.5, 4.5, 1}, 70, 0.006, 0.5},
	{"kit-wiring", wiringKit, vec{1, 0, 0.4}, 9, 0.0015, 0},
}

func main() {
	out := flag.String("o", ".", "directory to write the drawings to")
	bearing := flag.Float64("bearing", 32, "camera bearing in degrees, from south towards west")
	elevation := flag.Float64("elevation", 30, "camera height above the horizon in degrees")
	distance := flag.Float64("distance", 450, "camera distance to the site in metres; further away flattens the perspective")
	transparent := flag.Bool("transparent", false, "leave the PNG backgrounds transparent instead of white")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	write := func(d drawing, name string, o options) {
		base := filepath.Join(*out, name)
		o.transparent = *transparent
		if err := d.writeSVG(base+".svg", o); err != nil {
			log.Fatal(err)
		}
		if err := d.writePNG(base+".png", o, 2); err != nil {
			log.Fatal(err)
		}
		fmt.Println("wrote", base+".svg", "and", base+".png")
	}

	// The site. The step is how finely lines are cut to test what is hidden;
	// 4 cm is under half a page unit at this scale.
	cam := newCamera(vec{(siteWest + 142) / 2, 42, 0}, *bearing, *elevation, *distance)
	s := &site{eye: cam.eye}
	s.build()
	d := s.render(cam, siteView(), pageWidth, pageHeight, whole, 0.04)
	write(d, "microgrid", options{})
	write(d, "microgrid-labeled", options{annotated: true})

	// The same site with the cable picked out, sized for a slide.
	v := siteView()
	v.spread = 0.88
	v.legend = siteLegend()
	write(s.render(cam, v, pageWidth, pageHeight, onSlide, 0.04), "microgrid-cables", options{annotated: true, cabled: true})

	// The close-ups, from the same direction and much nearer.
	for _, k := range extras {
		cam := newCamera(k.target, *bearing, *elevation, k.distance)
		s, v := k.build(cam.eye)
		fit := onSlide
		fit.side = k.side
		write(s.render(cam, v, pageWidth, pageHeight, fit, k.step), k.name, options{annotated: true, cabled: true})
	}
}
