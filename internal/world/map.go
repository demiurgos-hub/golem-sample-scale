// Package world is the immutable public map and geometry shared with the load client.
// Positions here are in tiles. Golem (including its backends) uses world units.
package world

import (
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand"
)

const (
	Size = 1024
	Unit = 16
	Seed = 42
)

const (
	Sand byte = iota
	Road
	Bridge
	Water
	Rock
	Cactus
	Wall
	Fence
	Post
	Saloon
	Jail
	Inn
	Parcel
)

type V struct{ X, Y float64 }

func (a V) Add(b V) V       { return V{a.X + b.X, a.Y + b.Y} }
func (a V) Sub(b V) V       { return V{a.X - b.X, a.Y - b.Y} }
func (a V) Mul(k float64) V { return V{a.X * k, a.Y * k} }
func (a V) Dot(b V) float64 { return a.X*b.X + a.Y*b.Y }
func (a V) Len() float64    { return math.Sqrt(a.Dot(a)) }
func (a V) Unit() V {
	if n := a.Len(); n > 0 {
		return a.Mul(1 / n)
	}
	return V{}
}
func (a V) Cell() V                  { return V{math.Floor(a.X) + .5, math.Floor(a.Y) + .5} }
func (a V) Wire() (float32, float32) { return float32(a.X * Unit), float32(a.Y * Unit) }
func Center(x, y int) V              { return V{float64(x) + .5, float64(y) + .5} }

type Map struct {
	Tiles                   []byte
	Towns, Crossings, Roads []V
	Hash                    string
}

func (m *Map) At(x, y int) byte {
	if x < 0 || y < 0 || x >= Size || y >= Size {
		return Rock
	}
	return m.Tiles[y*Size+x]
}
func (m *Map) Open(p V) bool {
	return p.X >= 0 && p.Y >= 0 && p.X < Size && p.Y < Size && m.At(int(p.X), int(p.Y)) < Water
}
func (m *Map) InTown(p V) bool {
	for _, t := range m.Towns {
		// Include the western road entrance and the eastern saloon wall.
		dx, dy := int(p.X)-int(t.X), int(p.Y)-int(t.Y)
		if dx >= -20 && dx <= 10 && dy >= -13 && dy <= 13 {
			return true
		}
	}
	return false
}
func (m *Map) Fits(p V, r float64) bool {
	for _, dx := range [2]float64{-r, r} {
		for _, dy := range [2]float64{-r, r} {
			if !m.Open(p.Add(V{dx, dy})) {
				return false
			}
		}
	}
	return true
}
func (m *Map) Near(r *rand.Rand, p V, d int) V {
	for range 24 {
		q := p.Add(V{float64(r.Intn(2*d+1) - d), float64(r.Intn(2*d+1) - d)}).Cell()
		if m.Open(q) {
			return q
		}
	}
	return p.Cell()
}

func river(y int) int { return 512 + int(37*math.Sin(float64(y)*.027)+23*math.Cos(float64(y)*.011)) }
func Generate(seed int64) *Map {
	r := rand.New(rand.NewSource(seed))
	m := &Map{Tiles: make([]byte, Size*Size)}
	rect := func(x, y, w, h int, t byte) {
		for j := max(0, y); j < min(y+h, Size); j++ {
			for i := max(0, x); i < min(x+w, Size); i++ {
				m.Tiles[j*Size+i] = t
			}
		}
	}
	for range 5400 {
		x, y := r.Intn(Size), r.Intn(Size)
		for range 4 {
			rect(x, y, r.Intn(4)+1, r.Intn(3)+1, Rock)
			x += r.Intn(5) - 2
			y += r.Intn(5) - 2
		}
	}
	for range 17000 {
		rect(r.Intn(Size), r.Intn(Size), 1, 1, Cactus)
	}
	for _, x := range []int{116, 308, 706, 894} {
		rect(x-1, 0, 3, Size, Road)
	}
	for y := range Size {
		rect(river(y)-3, y, 7, 1, Water)
	}
	for i := range 8 {
		y := 64 + 128*i
		x := river(y)
		// Keep the banks parallel just around a bridge.
		for j := y - 9; j <= y+9; j++ {
			rect(river(j)-3, j, 7, 1, Sand)
			rect(x-3, j, 7, 1, Water)
		}
		rect(0, y-1, Size, 3, Road)
		rect(x-4, y-1, 9, 3, Bridge)
		m.Crossings = append(m.Crossings, Center(x, y))
		tx := []int{x - 14, 116, 706, x - 14, 308, 894, x - 14, 116}[i]
		m.Towns = append(m.Towns, Center(tx, y))
		rect(tx-19, y-13, 29, 27, Sand)
		rect(tx-20, y-1, 30, 3, Road)
		rect(tx-3, y-10, 3, 22, Road)
		rect(tx-17, y-11, 23, 2, Road)
		rect(tx-17, y-11, 2, 21, Road)
		rect(tx-17, y+9, 23, 2, Road)
		rect(tx+4, y-11, 2, 22, Road)
		for _, b := range []struct {
			x, y int
			t    byte
		}{{-10, -5, Jail}, {0, -5, Post}, {-11, 6, Inn}, {8, -5, Saloon}} {
			bx, by := tx+b.x, y+b.y
			rect(bx-2, by-1, 5, 3, Wall)
			rect(bx, by, 1, 1, b.t)
		}
		rect(tx+3, y-3, 1, 1, Parcel)
		rect(tx-13, y-3, 3, 1, Fence)
		rect(tx-7, y+4, 4, 1, Fence)
		rect(tx+1, y+4, 2, 1, Fence)
		for _, c := range [][2]int{{-6, -3}, {-13, 3}, {-5, 6}, {7, 3}, {-1, 5}, {-15, -7}, {3, -7}, {9, -2}, {8, 8}} {
			rect(tx+c[0], y+c[1], 1, 1, Cactus)
		}
		rect(tx-15, y+5, 2, 4, Rock)
		rect(tx+1, y+6, 3, 2, Rock)
		rect(tx+6, y+5, 4, 3, Rock)
		rect(tx+7, y+4, 2, 1, Rock)
		rect(tx-7, y-8, 3, 3, Rock)
	}
	// Eliminate isolated pockets, so any sampled walkable home or goal is reachable.
	start := int(m.Towns[0].Y)*Size + int(m.Towns[0].X)
	queue := make([]int, 1, Size*Size)
	queue[0] = start
	seen := make([]bool, len(m.Tiles))
	seen[start] = true
	for h := 0; h < len(queue); h++ {
		a := queue[h]
		for _, b := range [4]int{a - 1, a + 1, a - Size, a + Size} {
			if b < 0 || b >= len(seen) || seen[b] || m.Tiles[b] >= Water || (a/Size != b/Size && (a-b == 1 || b-a == 1)) {
				continue
			}
			seen[b] = true
			queue = append(queue, b)
		}
	}
	for i, t := range m.Tiles {
		if t < Water && !seen[i] {
			m.Tiles[i] = Rock
		} else if t == Road {
			m.Roads = append(m.Roads, Center(i%Size, i/Size))
		}
	}
	m.Hash = fmt.Sprintf("%x", sha256.Sum256(m.Tiles))
	return m
}

// WallHit traverses grid crossings in time order. A corner cannot see
// diagonally between two solid faces. Infinity means the segment is clear.
func (m *Map) WallHit(a, b V) float64 {
	if !m.Open(a) {
		return 0
	}
	d := b.Sub(a)
	axis := func(x, v float64) (int, float64, float64) {
		if v == 0 {
			return 0, math.Inf(1), math.Inf(1)
		}
		if v < 0 {
			return -1, (math.Floor(x) - x) / v, -1 / v
		}
		return 1, (math.Floor(x) + 1 - x) / v, 1 / v
	}
	sx, tx, dx := axis(a.X, d.X)
	sy, ty, dy := axis(a.Y, d.Y)
	x, y := int(a.X), int(a.Y)
	for min(tx, ty) <= 1 {
		t := min(tx, ty)
		if tx == ty && (m.At(x+sx, y) >= Water || m.At(x, y+sy) >= Water) {
			return t
		}
		if tx == t {
			x += sx
			tx += dx
		}
		if ty == t {
			y += sy
			ty += dy
		}
		if m.At(x, y) >= Water {
			return t
		}
	}
	return math.Inf(1)
}
