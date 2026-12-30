package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

// The AI model knows no transparency, and plain scaling mixes the colours hidden below transparent
// pixels into the edge of the picture. So colour and transparency go separate ways: the hidden colours
// are replaced by the nearest visible ones, both parts are enlarged on their own, and joined again.
type qualityMatte struct {
	pic *image.NRGBA    // original colours and transparency
	box image.Rectangle // the visible part and a margin; the AI only sees this
}

const (
	qualityMatteMargin  = 16
	qualityMatteVisible = 8 // Colours of nearly invisible pixels are not reliable.
)

// readQualityMatte returns nil for a picture without transparency.
func readQualityMatte(path string) (*qualityMatte, error) {
	if !mayHaveTransparency(path) {
		return nil, nil
	}
	im, e := readPNG(path)
	if e != nil {
		return nil, e
	}
	if o, ok := im.(interface{ Opaque() bool }); ok && o.Opaque() {
		return nil, nil
	}
	pic := plainNRGBA(im)
	box := image.Rectangle{}
	for y := 0; y < pic.Rect.Dy(); y++ {
		row := pic.Pix[y*pic.Stride:]
		first, last := -1, -1
		for x := 0; x < pic.Rect.Dx(); x++ {
			if row[x*4+3] > 0 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first >= 0 {
			box = box.Union(image.Rect(first, y, last+1, y+1))
		}
	}
	if box.Empty() {
		box = image.Rect(0, 0, 1, 1) // Nothing visible: nothing to improve.
	}
	return &qualityMatte{pic, box.Inset(-qualityMatteMargin).Intersect(pic.Rect)}, nil
}

// colours returns the opaque picture of the box, with every hidden colour taken from the nearest visible pixel.
func (m *qualityMatte) colours() *image.NRGBA {
	w, h := m.box.Dx(), m.box.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, m.pic, m.box.Min, draw.Src)
	known, queue := make([]bool, w*h), make([]int32, 0, w*h)
	for i := range known {
		if out.Pix[i*4+3] >= qualityMatteVisible {
			known[i] = true
			queue = append(queue, int32(i))
		}
		out.Pix[i*4+3] = 255
	}
	spread := func(from, to int) {
		if !known[to] {
			known[to] = true
			copy(out.Pix[to*4:to*4+3], out.Pix[from*4:from*4+3])
			queue = append(queue, int32(to))
		}
	}
	for n := 0; n < len(queue); n++ {
		i := int(queue[n])
		if x := i % w; x > 0 {
			spread(i, i-1)
		}
		if i%w < w-1 {
			spread(i, i+1)
		}
		if i >= w {
			spread(i, i-w)
		}
		if i < w*(h-1) {
			spread(i, i+w)
		}
	}
	return out
}

// enlarge writes the picture at the given scale without AI.
func (m *qualityMatte) enlarge(ctx context.Context, ff, dest, work string, scale int) error {
	colours, mask := filepath.Join(work, "matte-colour.png"), filepath.Join(work, "matte-mask.png")
	defer os.Remove(colours)
	defer os.Remove(mask)
	gray := image.NewGray(image.Rect(0, 0, m.box.Dx(), m.box.Dy()))
	for y := 0; y < m.box.Dy(); y++ {
		row := m.pic.Pix[m.pic.PixOffset(m.box.Min.X, m.box.Min.Y+y):]
		for x := 0; x < m.box.Dx(); x++ {
			gray.Pix[y*gray.Stride+x] = row[x*4+3]
		}
	}
	if e := writeQualityPNG(m.colours(), colours); e != nil {
		return e
	}
	if e := writeQualityPNG(gray, mask); e != nil {
		return e
	}
	at, all, part := m.box.Min.Mul(scale), m.pic.Rect.Size().Mul(scale), m.box.Size().Mul(scale)
	// Bicubic leaves no faint ring around a hard edge of the mask; lanczos would.
	join := fmt.Sprintf("[0:v]scale=%d:%d:flags=lanczos,format=rgba[c];[1:v]scale=%d:%d:flags=bicubic,format=gray[a];[c][a]alphamerge,pad=%d:%d:%d:%d:color=black@0,setsar=1",
		part.X, part.Y, part.X, part.Y, all.X, all.Y, at.X, at.Y)
	return qualityRun(ctx, ff, []string{"-v", "error", "-nostdin", "-xerror", "-y", "-protocol_whitelist", "file,pipe", "-i", colours, "-i", mask, "-filter_complex", join, "-frames:v", "1", "-threads", "1", "-update", "1", dest}, nil)
}

// qualityReference writes the picture at its new size without AI, and returns the part of the source that the AI improves.
func qualityReference(ctx context.Context, ff, source, dest, work string, scale, w, h int) (image.Rectangle, error) {
	all := image.Rect(0, 0, w/scale, h/scale)
	if scale == 1 || !mayHaveTransparency(source) {
		if e := qualityPNG(ctx, ff, source, dest, w, h); e != nil || scale > 1 {
			return all, e
		}
		m, e := readQualityMatte(dest)
		if e != nil || m == nil {
			return all, e
		}
		return m.box, nil
	}
	native := filepath.Join(work, "matte.png")
	defer os.Remove(native)
	if e := qualityPNG(ctx, ff, source, native, all.Dx(), all.Dy()); e != nil {
		return all, e
	}
	m, e := readQualityMatte(native)
	if e != nil {
		return all, e
	}
	if m == nil {
		return all, qualityPNG(ctx, ff, source, dest, w, h)
	}
	return m.box, m.enlarge(ctx, ff, dest, work, scale)
}

// qualityAIInput writes the picture for the AI: always opaque, and without empty margins.
func qualityAIInput(ctx context.Context, ff, source, dest string, w, h int) (image.Point, error) {
	if e := qualityPNG(ctx, ff, source, dest, w, h); e != nil {
		return image.Point{}, e
	}
	m, e := readQualityMatte(dest)
	if e != nil || m == nil {
		return image.Pt(w, h), e
	}
	return m.box.Size(), writeQualityPNG(m.colours(), dest)
}

// plainNRGBA returns the same picture with direct access to its bytes; it may share them with im.
func plainNRGBA(im image.Image) *image.NRGBA {
	switch v := im.(type) {
	case *image.NRGBA:
		return v
	case *image.RGBA:
		if v.Opaque() {
			return &image.NRGBA{Pix: v.Pix, Stride: v.Stride, Rect: v.Rect}
		}
	}
	out := image.NewNRGBA(im.Bounds())
	for y := out.Rect.Min.Y; y < out.Rect.Max.Y; y++ {
		for x := out.Rect.Min.X; x < out.Rect.Max.X; x++ {
			out.Set(x, y, im.At(x, y))
		}
	}
	return out
}

func writeQualityPNG(im image.Image, path string) error {
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	e = enc.Encode(f, im)
	if ce := f.Close(); e == nil {
		e = ce
	}
	return e
}

// mayHaveTransparency only reads the header: most pictures have no transparency channel.
func mayHaveTransparency(path string) bool {
	f, e := os.Open(path)
	if e != nil {
		return true
	}
	defer f.Close()
	start := make([]byte, 2)
	if _, e = io.ReadFull(f, start); e == nil && start[0] == 0xff && start[1] == 0xd8 {
		return false // JPEG
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return true
	}
	c, e := png.DecodeConfig(f)
	return e != nil || c.ColorModel != color.RGBAModel && c.ColorModel != color.GrayModel && c.ColorModel != color.RGBA64Model && c.ColorModel != color.Gray16Model
}
