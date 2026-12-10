// Command mkres draws Trans-lator's icon and builds the Windows resources,
// with no tools besides Go:
//
//	go run ./tools/mkres
//
// It writes assets/logo/trans-lator.ico (the badge), trans-lator-small.ico
// (the speech bubbles alone), trans-lator-256.png (also installer/logo.png), the addon's Media/icon.tga
// and Media/minimap.tga, and app/ + installer/rsrc_windows_amd64.syso (icons
// and version info, taken from app/version.go).
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"unicode/utf16"
)

// ---------------------------------------------------------------- drawing

type rgba struct{ r, g, b, a float64 }

func hex(s string) rgba {
	v, _ := strconv.ParseUint(s, 16, 32)
	return rgba{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255, 1}
}

func mix(a, b rgba, t float64) rgba {
	t = math.Max(0, math.Min(1, t))
	return rgba{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

var (
	blue  = hex("5bcefa")
	pink  = hex("f5a9b8")
	white = hex("ffffff")
	ink   = hex("15121e")
	discA = hex("2a2340")
	discB = hex("0e0c16")
)

// roundRect reports whether (x, y) is inside a rounded rectangle.
func roundRect(x, y, x0, y0, x1, y1, r float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

func triangle(x, y float64, p [3][2]float64) bool {
	s := func(a, b [2]float64) float64 { return (x-b[0])*(a[1]-b[1]) - (a[0]-b[0])*(y-b[1]) }
	d1, d2, d3 := s(p[0], p[1]), s(p[1], p[2]), s(p[2], p[0])
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

type bubble struct {
	x0, y0, x1, y1, r float64
	tail              [3][2]float64
}

func (b bubble) in(x, y, grow float64) bool {
	if roundRect(x, y, b.x0-grow, b.y0-grow, b.x1+grow, b.y1+grow, b.r+grow) {
		return true
	}
	t := b.tail
	if grow > 0 { // fatten the tail a little for the outline
		cx, cy := (t[0][0]+t[1][0]+t[2][0])/3, (t[0][1]+t[1][1]+t[2][1])/3
		for i := range t {
			dx, dy := t[i][0]-cx, t[i][1]-cy
			l := math.Hypot(dx, dy)
			t[i][0] += dx / l * grow * 1.6
			t[i][1] += dy / l * grow * 1.6
		}
	}
	return triangle(x, y, t)
}

// sample returns the colour of the icon at (x, y) in 0..1 units.
func sample(x, y float64, badge bool) rgba {
	out := rgba{}
	over := func(c rgba) { // c over out
		a := c.a + out.a*(1-c.a)
		if a == 0 {
			return
		}
		out = rgba{(c.r*c.a + out.r*out.a*(1-c.a)) / a, (c.g*c.a + out.g*out.a*(1-c.a)) / a, (c.b*c.a + out.b*out.a*(1-c.a)) / a, a}
	}
	back := bubble{0.17, 0.20, 0.62, 0.52, 0.10, [3][2]float64{{0.24, 0.50}, {0.36, 0.50}, {0.20, 0.65}}}
	front := bubble{0.36, 0.40, 0.83, 0.73, 0.10, [3][2]float64{{0.64, 0.71}, {0.76, 0.71}, {0.80, 0.86}}}
	outline := 0.028
	if badge {
		d := math.Hypot(x-0.5, y-0.5)
		if d <= 0.48 {
			over(mix(discA, discB, d/0.48*0.8+y*0.4))
		}
		if d <= 0.48 && d >= 0.425 { // ring: blue at the top, pink at the bottom
			over(mix(blue, pink, (y-0.05)/0.9))
		}
		// bubbles a little smaller inside the badge
		s := func(b bubble) bubble {
			k, c := 0.80, 0.5
			b.x0, b.y0, b.x1, b.y1, b.r = c+(b.x0-c)*k, c+(b.y0-c)*k+0.01, c+(b.x1-c)*k, c+(b.y1-c)*k+0.01, b.r*k
			for i := range b.tail {
				b.tail[i][0], b.tail[i][1] = c+(b.tail[i][0]-c)*k, c+(b.tail[i][1]-c)*k+0.01
			}
			return b
		}
		back, front, outline = s(back), s(front), outline*0.8
	}
	if back.in(x, y, outline) {
		over(ink)
	}
	if back.in(x, y, 0) {
		over(mix(hex("fbd0d9"), pink, (y-back.y0)/(back.y1-back.y0)))
	}
	if front.in(x, y, outline) {
		over(ink)
	}
	if front.in(x, y, 0) {
		over(mix(hex("a6e6ff"), blue, (y-front.y0)/(front.y1-front.y0)))
	}
	cy := (front.y0 + front.y1) / 2
	dr := (front.x1 - front.x0) * 0.075
	for i := 0; i < 3; i++ {
		cx := front.x0 + (front.x1-front.x0)*(0.27+0.23*float64(i))
		if math.Hypot(x-cx, y-cy) <= dr {
			over(white)
		}
	}
	return out
}

func draw(size int, badge bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 6 // supersampling per axis
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := sample((float64(px)+(float64(sx)+0.5)/ss)/float64(size), (float64(py)+(float64(sy)+0.5)/ss)/float64(size), badge)
					r, g, b, a = r+c.r*c.a, g+c.g*c.a, b+c.b*c.a, a+c.a
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / a * 255), uint8(g / a * 255), uint8(b / a * 255), uint8(a / (ss * ss) * 255)})
			}
		}
	}
	return img
}

func pngBytes(img image.Image) []byte {
	var buf bytes.Buffer
	e := png.Encoder{CompressionLevel: png.BestCompression}
	if err := e.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

type iconImage struct {
	size int
	data []byte // PNG
}

func iconSet(sizes []int, badge bool) []iconImage {
	var out []iconImage
	for _, s := range sizes {
		out = append(out, iconImage{s, pngBytes(draw(s, badge))})
	}
	return out
}

func writeICO(path string, imgs []iconImage) {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(len(imgs))})
	off := 6 + 16*len(imgs)
	for _, im := range imgs {
		w := byte(im.size)
		if im.size >= 256 {
			w = 0
		}
		buf.Write([]byte{w, w, 0, 0})
		binary.Write(&buf, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&buf, binary.LittleEndian, [2]uint32{uint32(len(im.data)), uint32(off)})
		off += len(im.data)
	}
	for _, im := range imgs {
		buf.Write(im.data)
	}
	must(os.WriteFile(path, buf.Bytes(), 0o644))
}

// writeTGA writes an uncompressed 32-bit TGA (bottom-up), as WoW expects.
func writeTGA(path string, img *image.NRGBA) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var buf bytes.Buffer
	buf.Write([]byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, byte(w), byte(w >> 8), byte(h), byte(h >> 8), 32, 8})
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	buf.Write(make([]byte, 8))
	buf.WriteString("TRUEVISION-XFILE.\x00")
	must(os.WriteFile(path, buf.Bytes(), 0o644))
}

// ---------------------------------------------------------------- resources

func u16z(s string) []byte {
	var buf bytes.Buffer
	for _, c := range utf16.Encode([]rune(s)) {
		binary.Write(&buf, binary.LittleEndian, c)
	}
	buf.Write([]byte{0, 0})
	return buf.Bytes()
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// verNode builds one VS_VERSIONINFO-style node.
func verNode(key string, value []byte, valueLen uint16, text bool, children ...[]byte) []byte {
	b := make([]byte, 6)
	b = append(b, u16z(key)...)
	b = pad4(b)
	b = append(b, value...)
	for _, c := range children {
		b = pad4(b)
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], valueLen)
	if text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}
	return b
}

func versionInfo(ver [4]uint16, strs [][2]string) []byte {
	var fixed bytes.Buffer
	ms := uint32(ver[0])<<16 | uint32(ver[1])
	ls := uint32(ver[2])<<16 | uint32(ver[3])
	binary.Write(&fixed, binary.LittleEndian, []uint32{0xFEEF04BD, 0x00010000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0})
	var kids [][]byte
	for _, kv := range strs {
		v := u16z(kv[1])
		kids = append(kids, verNode(kv[0], v, uint16(len(v)/2), true))
	}
	table := verNode("040904b0", nil, 0, true, kids...)
	sfi := verNode("StringFileInfo", nil, 0, true, table)
	tr := []byte{0x09, 0x04, 0xb0, 0x04}
	vfi := verNode("VarFileInfo", nil, 0, true, verNode("Translation", tr, 4, false))
	return verNode("VS_VERSION_INFO", fixed.Bytes(), uint16(fixed.Len()), false, sfi, vfi)
}

type res struct {
	typ, id uint16
	data    []byte
}

func groupIcon(imgs []iconImage, firstID uint16) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(len(imgs))})
	for i, im := range imgs {
		w := byte(im.size)
		if im.size >= 256 {
			w = 0
		}
		buf.Write([]byte{w, w, 0, 0})
		binary.Write(&buf, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&buf, binary.LittleEndian, uint32(len(im.data)))
		binary.Write(&buf, binary.LittleEndian, firstID+uint16(i))
	}
	return buf.Bytes()
}

// writeSyso writes a COFF object with a .rsrc section, as windres does.
func writeSyso(path string, rs []res) {
	const lang = 0x0409
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].typ != rs[j].typ {
			return rs[i].typ < rs[j].typ
		}
		return rs[i].id < rs[j].id
	})
	var types []uint16
	byType := map[uint16][]int{}
	for i, r := range rs {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], i)
	}
	dirSize := func(n int) int { return 16 + 8*n }
	// layout: root, type dirs, name dirs (one per resource, each with one language), data entries, data
	off := dirSize(len(types))
	typeDir := map[uint16]int{}
	for _, t := range types {
		typeDir[t] = off
		off += dirSize(len(byType[t]))
	}
	nameDir := make([]int, len(rs))
	for _, t := range types {
		for _, i := range byType[t] {
			nameDir[i] = off
			off += dirSize(1)
		}
	}
	entry := make([]int, len(rs))
	for _, t := range types {
		for _, i := range byType[t] {
			entry[i] = off
			off += 16
		}
	}
	dataOff := make([]int, len(rs))
	for _, t := range types {
		for _, i := range byType[t] {
			off = (off + 7) &^ 7
			dataOff[i] = off
			off += len(rs[i].data)
		}
	}
	sec := make([]byte, (off+3)&^3)
	le := binary.LittleEndian
	dir := func(at, n int) { le.PutUint16(sec[at+14:], uint16(n)) }
	ent := func(at, k int, id uint32, target uint32) {
		le.PutUint32(sec[at+16+8*k:], id)
		le.PutUint32(sec[at+16+8*k+4:], target)
	}
	dir(0, len(types))
	var relocs []uint32
	for k, t := range types {
		ent(0, k, uint32(t), 0x80000000|uint32(typeDir[t]))
		dir(typeDir[t], len(byType[t]))
		for j, i := range byType[t] {
			ent(typeDir[t], j, uint32(rs[i].id), 0x80000000|uint32(nameDir[i]))
			dir(nameDir[i], 1)
			ent(nameDir[i], 0, lang, uint32(entry[i]))
			le.PutUint32(sec[entry[i]:], uint32(dataOff[i])) // RVA, relocated
			le.PutUint32(sec[entry[i]+4:], uint32(len(rs[i].data)))
			relocs = append(relocs, uint32(entry[i]))
			copy(sec[dataOff[i]:], rs[i].data)
		}
	}
	var buf bytes.Buffer
	rawPtr := 20 + 40
	relPtr := rawPtr + len(sec)
	symPtr := relPtr + 10*len(relocs)
	binary.Write(&buf, le, uint16(0x8664))
	binary.Write(&buf, le, uint16(1))
	binary.Write(&buf, le, uint32(0))
	binary.Write(&buf, le, uint32(symPtr))
	binary.Write(&buf, le, uint32(1))
	binary.Write(&buf, le, uint16(0))
	binary.Write(&buf, le, uint16(0))
	buf.WriteString(".rsrc\x00\x00\x00")
	binary.Write(&buf, le, []uint32{0, 0, uint32(len(sec)), uint32(rawPtr), uint32(relPtr), 0})
	binary.Write(&buf, le, uint16(len(relocs)))
	binary.Write(&buf, le, uint16(0))
	binary.Write(&buf, le, uint32(0x40300040)) // initialised data, 4-byte aligned, readable
	buf.Write(sec)
	for _, r := range relocs {
		binary.Write(&buf, le, r)
		binary.Write(&buf, le, uint32(0)) // symbol 0: the section
		binary.Write(&buf, le, uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}
	buf.WriteString(".rsrc\x00\x00\x00")
	binary.Write(&buf, le, uint32(0))
	binary.Write(&buf, le, uint16(1))
	binary.Write(&buf, le, uint16(0))
	buf.Write([]byte{3, 0}) // static, no aux
	binary.Write(&buf, le, uint32(4))
	must(os.WriteFile(path, buf.Bytes(), 0o644))
}

// ---------------------------------------------------------------- main

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	src, err := os.ReadFile(filepath.Join(root, "app", "version.go"))
	must(err)
	m := regexp.MustCompile(`appVersion = "(\d+)\.(\d+)\.(\d+)"`).FindStringSubmatch(string(src))
	if m == nil {
		panic("no appVersion in app/version.go")
	}
	var ver [4]uint16
	for i := 0; i < 3; i++ {
		n, _ := strconv.Atoi(m[i+1])
		ver[i] = uint16(n)
	}
	version := fmt.Sprintf("%d.%d.%d", ver[0], ver[1], ver[2])

	badge := iconSet([]int{16, 20, 24, 32, 40, 48, 64, 128, 256}, true)
	small := iconSet([]int{24, 32, 48, 64, 96, 128}, false)
	logo := filepath.Join(root, "assets", "logo")
	must(os.MkdirAll(logo, 0o755))
	writeICO(filepath.Join(logo, "trans-lator.ico"), badge)
	writeICO(filepath.Join(logo, "trans-lator-small.ico"), small)
	must(os.WriteFile(filepath.Join(logo, "trans-lator-256.png"), badge[len(badge)-1].data, 0o644))
	must(os.WriteFile(filepath.Join(root, "installer", "logo.png"), badge[len(badge)-1].data, 0o644))
	media := filepath.Join(root, "addon", "Trans-lator", "Media")
	tga := draw(64, true)
	writeTGA(filepath.Join(media, "icon.tga"), tga)
	writeTGA(filepath.Join(media, "minimap.tga"), tga)

	icons := func(rs []res, set []iconImage, first uint16) []res {
		for i, im := range set {
			rs = append(rs, res{3, first + uint16(i), im.data})
		}
		return rs
	}
	copyright := "(c) 2026 Trans-lator. MIT License."
	var app []res
	app = icons(app, badge, 1)
	app = icons(app, small, uint16(1+len(badge)))
	app = append(app,
		res{14, 1, groupIcon(badge, 1)},
		res{14, 2, groupIcon(small, uint16(1+len(badge)))},
		res{16, 1, versionInfo(ver, [][2]string{
			{"CompanyName", "Trans-lator"}, {"FileDescription", "Trans-lator - WoW chat translator"},
			{"FileVersion", version}, {"InternalName", "Trans-lator"}, {"LegalCopyright", copyright},
			{"OriginalFilename", "Trans-lator.exe"}, {"ProductName", "Trans-lator"}, {"ProductVersion", version},
		})})
	writeSyso(filepath.Join(root, "app", "rsrc_windows_amd64.syso"), app)

	var inst []res
	inst = icons(inst, badge, 1)
	inst = append(inst,
		res{14, 1, groupIcon(badge, 1)},
		res{16, 1, versionInfo(ver, [][2]string{
			{"CompanyName", "Trans-lator"}, {"FileDescription", "Trans-lator Setup"},
			{"FileVersion", version}, {"InternalName", "Trans-lator-Setup"}, {"LegalCopyright", copyright},
			{"OriginalFilename", "Trans-lator-Setup.exe"}, {"ProductName", "Trans-lator"}, {"ProductVersion", version},
		})})
	writeSyso(filepath.Join(root, "installer", "rsrc_windows_amd64.syso"), inst)
	fmt.Println("icons and resources written for version", version)
}
