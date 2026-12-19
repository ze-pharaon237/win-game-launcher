//go:build ignore

// mkicon fabrique les icônes de l'appli à partir de assets/logo.jpeg (néon sur fond sombre) :
// le fond est retiré (transparence), l'image recadrée sur la manette, puis réduite.
//
//	go run tools/mkicon/main.go
//
// Sorties : internal/ui/web/logo.png (en-tête et « À propos »), assets/winres/icon-*.png (icône de
// ngblays-game-launcher.exe et de la fenêtre, assemblée par go-winres dans make build),
// assets/ngblays-game-launcher.ico (mêmes images, pour l'installeur NSIS) et un aperçu sur damier,
// fond sombre et fond clair dans .cache/icon-preview.png.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
)

// Pixel en flottants, couleur prémultipliée par l'opacité.
type px struct{ r, g, b, a float64 }

type fimg struct {
	w, h int
	p    []px
}

func newF(w, h int) *fimg { return &fimg{w, h, make([]px, w*h)} }

func smooth(e0, e1, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

// cutout retire le fond sombre. Un néon sur fond presque noir se lit comme une couleur
// vive plus ou moins couverte : la teinte est poussée à pleine luminosité, et la
// luminosité d'origine devient l'opacité. Le halo du néon reste en dégradé transparent ;
// la lueur diffuse du fond (luminosité < 52) disparaît.
func cutout(src image.Image, r image.Rectangle) *fimg {
	out := newF(r.Dx(), r.Dy())
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			cr, cg, cb, _ := src.At(r.Min.X+x, r.Min.Y+y).RGBA()
			R, G, B := float64(cr>>8), float64(cg>>8), float64(cb>>8)
			m := math.Max(R, math.Max(G, B))
			a := smooth(52, 170, m)
			if a == 0 {
				continue
			}
			// Teinte à pleine luminosité, un peu plus saturée.
			k := 255 / m
			R, G, B = R*k, G*k, B*k
			l := (R + G + B) / 3
			R, G, B = l+(R-l)*1.12, l+(G-l)*1.12, l+(B-l)*1.12
			c := func(v float64) float64 { return math.Max(0, math.Min(255, v)) / 255 }
			out.p[y*out.w+x] = px{c(R) * a, c(G) * a, c(B) * a, a}
		}
	}
	return out
}

// resize réduit par moyenne des pixels couverts (filtre boîte exact), en prémultiplié.
func resize(s *fimg, w, h int) *fimg {
	out := newF(w, h)
	sx, sy := float64(s.w)/float64(w), float64(s.h)/float64(h)
	for Y := 0; Y < h; Y++ {
		y0, y1 := float64(Y)*sy, float64(Y+1)*sy
		for X := 0; X < w; X++ {
			x0, x1 := float64(X)*sx, float64(X+1)*sx
			var acc px
			var tot float64
			for y := int(y0); y < int(math.Ceil(y1)) && y < s.h; y++ {
				wy := math.Min(y1, float64(y+1)) - math.Max(y0, float64(y))
				for x := int(x0); x < int(math.Ceil(x1)) && x < s.w; x++ {
					wx := math.Min(x1, float64(x+1)) - math.Max(x0, float64(x))
					q, wt := s.p[y*s.w+x], wx*wy
					acc.r += q.r * wt
					acc.g += q.g * wt
					acc.b += q.b * wt
					acc.a += q.a * wt
					tot += wt
				}
			}
			out.p[Y*w+X] = px{acc.r / tot, acc.g / tot, acc.b / tot, acc.a / tot}
		}
	}
	return out
}

// boost rend les traits fins plus couvrants dans les petites tailles (16 à 48 px), où la
// réduction les rendrait presque transparents.
func boost(s *fimg, f float64) {
	for i, q := range s.p {
		if q.a == 0 {
			continue
		}
		na := math.Min(1, q.a*f)
		k := na / q.a
		s.p[i] = px{math.Min(na, q.r*k), math.Min(na, q.g*k), math.Min(na, q.b*k), na}
	}
}

func (s *fimg) nrgba() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	for i, q := range s.p {
		if q.a <= 0 {
			continue
		}
		u := func(v float64) uint8 { return uint8(math.Round(math.Min(1, v/q.a) * 255)) }
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = u(q.r), u(q.g), u(q.b), uint8(math.Round(q.a*255))
	}
	return img
}

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, img); err != nil {
		panic(err)
	}
	fmt.Println(path)
}

// saveICO écrit un fichier .ico avec les tailles données (du plus grand au plus petit) :
// 256 px en PNG, les autres en BMP 32 bits (avec transparence), lisibles partout.
func saveICO(path string, icons map[int]*image.NRGBA, sizes []int) {
	var entries [][]byte
	for _, n := range sizes {
		img := icons[n]
		var buf bytes.Buffer
		if n >= 256 {
			if err := png.Encode(&buf, img); err != nil {
				panic(err)
			}
		} else {
			// BITMAPINFOHEADER : hauteur doublée (image + masque), lignes de bas en haut, BGRA.
			le := func(v any) { binary.Write(&buf, binary.LittleEndian, v) }
			le(uint32(40))
			le(int32(n))
			le(int32(2 * n))
			le(uint16(1))
			le(uint16(32))
			le(uint32(0))
			le(uint32(0))
			le([4]int32{})
			for y := n - 1; y >= 0; y-- {
				for x := 0; x < n; x++ {
					o := img.PixOffset(x, y)
					p := img.Pix[o : o+4]
					buf.Write([]byte{p[2], p[1], p[0], p[3]})
				}
			}
			// Masque ET (1 bit par pixel, lignes alignées sur 4 octets) : vide, la transparence
			// vient du canal alpha.
			buf.Write(make([]byte, ((n+31)/32)*4*n))
		}
		entries = append(entries, buf.Bytes())
	}
	var out bytes.Buffer
	w := func(v any) { binary.Write(&out, binary.LittleEndian, v) }
	w([3]uint16{0, 1, uint16(len(sizes))}) // ICONDIR : réservé, type icône, nombre d'images
	offset := 6 + 16*len(sizes)
	for i, n := range sizes {
		side := uint8(n) // 0 veut dire 256
		w([4]uint8{side, side, 0, 0})
		w([2]uint16{1, 32})
		w([2]uint32{uint32(len(entries[i])), uint32(offset)})
		offset += len(entries[i])
	}
	for _, e := range entries {
		out.Write(e)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		panic(err)
	}
	fmt.Println(path)
}

// bounds : cadre des pixels lumineux (traits du néon), sans le halo.
func bounds(img image.Image) image.Rectangle {
	b := img.Bounds()
	var r image.Rectangle // vide : Union le remplace par le premier pixel
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if max(cr, cg, cb)>>8 > 90 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// square : carré centré sur le cadre, avec une marge en part du côté.
func square(c image.Rectangle, margin float64) image.Rectangle {
	side := int(math.Round(float64(max(c.Dx(), c.Dy())) * (1 + 2*margin)))
	cx, cy := (c.Min.X+c.Max.X)/2, (c.Min.Y+c.Max.Y)/2
	return image.Rect(cx-side/2, cy-side/2, cx-side/2+side, cy-side/2+side)
}

func main() {
	f, err := os.Open("assets/logo.jpeg")
	if err != nil {
		panic(err)
	}
	src, err := jpeg.Decode(f)
	f.Close()
	if err != nil {
		panic(err)
	}
	content := bounds(src)
	fmt.Println("traits :", content)

	big := cutout(src, square(content, .05))    // grandes tailles : place pour le halo
	tight := cutout(src, square(content, .015)) // petites tailles : la manette remplit l'icône

	if err := os.MkdirAll("assets/winres", 0o755); err != nil {
		panic(err)
	}
	save("internal/ui/web/logo.png", resize(big, 160, 160).nrgba()) // affiché à 96 px au plus
	icons := map[int]*image.NRGBA{}
	for _, n := range []int{256, 128, 64, 48, 32, 24, 16} {
		var img *fimg
		switch {
		case n >= 64:
			img = resize(big, n, n)
		default:
			img = resize(tight, n, n)
			boost(img, map[int]float64{48: 1.3, 32: 1.55, 24: 1.8, 16: 2.1}[n])
		}
		icons[n] = img.nrgba()
		save(fmt.Sprintf("assets/winres/icon-%d.png", n), icons[n])
	}
	saveICO("assets/ngblays-game-launcher.ico", icons, []int{256, 128, 64, 48, 32, 24, 16})

	// Aperçu : 256 px sur damier, fond sombre et fond clair, puis les petites tailles
	// agrandies ×4 (pixels visibles) sur fond sombre et clair.
	pv := image.NewNRGBA(image.Rect(0, 0, 256*3+40, 256+20+64*4*2+40))
	draw.Draw(pv, pv.Bounds(), image.NewUniform(color.NRGBA{40, 40, 40, 255}), image.Point{}, draw.Src)
	for i, bg := range []color.NRGBA{{}, {16, 17, 21, 255}, {243, 243, 243, 255}} {
		r := image.Rect(10+i*(256+10), 10, 10+i*(256+10)+256, 266)
		if i == 0 {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					v := uint8(200)
					if ((x-r.Min.X)/16+(y-r.Min.Y)/16)%2 == 0 {
						v = 255
					}
					pv.Set(x, y, color.NRGBA{v, v, v, 255})
				}
			}
		} else {
			draw.Draw(pv, r, image.NewUniform(bg), image.Point{}, draw.Src)
		}
		draw.Draw(pv, r, icons[256], image.Point{}, draw.Over)
	}
	for row, bg := range []color.NRGBA{{16, 17, 21, 255}, {243, 243, 243, 255}} {
		x := 10
		y0 := 286 + row*(64*4+10)
		for _, n := range []int{64, 48, 32, 24, 16} {
			s := 4
			if n == 64 {
				s = 2
			}
			r := image.Rect(x, y0, x+n*s, y0+n*s)
			draw.Draw(pv, r, image.NewUniform(bg), image.Point{}, draw.Src)
			up := image.NewNRGBA(image.Rect(0, 0, n*s, n*s))
			for yy := 0; yy < n*s; yy++ {
				for xx := 0; xx < n*s; xx++ {
					up.Set(xx, yy, icons[n].At(xx/s, yy/s))
				}
			}
			draw.Draw(pv, r, up, image.Point{}, draw.Over)
			x += n*s + 10
		}
	}
	save(".cache/icon-preview.png", pv)
}
