package main

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// matteFixture is a red square with a half transparent border on hidden green, off centre in a large empty picture.
func matteFixture(t *testing.T) (string, *image.NRGBA) {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			c := color.NRGBA{G: 255}
			if (image.Pt(x, y)).In(image.Rect(60, 40, 80, 60)) {
				c = color.NRGBA{R: 200, A: 128}
			}
			if (image.Pt(x, y)).In(image.Rect(61, 41, 79, 59)) {
				c = color.NRGBA{R: 200, A: 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	p := filepath.Join(t.TempDir(), "cutout.png")
	if e := writeQualityPNG(im, p); e != nil {
		t.Fatal(e)
	}
	return p, im
}

func TestQualityMatte(t *testing.T) {
	p, im := matteFixture(t)
	m, e := readQualityMatte(p)
	if e != nil || m == nil {
		t.Fatal(m, e)
	}
	if want := image.Rect(60-16, 40-16, 80+16, 60+16); m.box != want {
		t.Fatalf("box %v, want %v", m.box, want)
	}
	colours := m.colours()
	if !colours.Opaque() {
		t.Fatal("the AI must not see transparency")
	}
	for i := 0; i < len(colours.Pix); i += 4 {
		if colours.Pix[i] != 200 || colours.Pix[i+1] != 0 {
			t.Fatal("hidden colour left at", i/4)
		}
	}
	if im.NRGBAAt(0, 0).G != 255 || m.pic.NRGBAAt(60, 40) != im.NRGBAAt(60, 40) {
		t.Fatal("source changed")
	}
	// A fully opaque picture takes the old way, with or without a transparency channel.
	for i := 3; i < len(im.Pix); i += 4 {
		im.Pix[i] = 255
	}
	writeQualityPNG(im, p)
	if m, e = readQualityMatte(p); e != nil || m != nil {
		t.Fatal("opaque picture", m, e)
	}
	// Nothing visible at all.
	writeQualityPNG(image.NewNRGBA(image.Rect(0, 0, 50, 40)), p)
	if m, e = readQualityMatte(p); e != nil || m == nil || m.box.Empty() || !m.colours().Opaque() {
		t.Fatal("empty picture", m, e)
	}
}

func TestQualityMayHaveTransparency(t *testing.T) {
	p, im := matteFixture(t)
	if !mayHaveTransparency(p) || !mayHaveTransparency(p+"missing") {
		t.Fatal("transparency missed")
	}
	for i := 3; i < len(im.Pix); i += 4 {
		im.Pix[i] = 255
	}
	writeQualityPNG(im, p) // Go writes an opaque picture without the channel.
	jpeg := filepath.Join(t.TempDir(), "a.jpg")
	os.WriteFile(jpeg, []byte{0xff, 0xd8, 0xff, 0xe0}, 0600)
	if mayHaveTransparency(p) || mayHaveTransparency(jpeg) {
		t.Fatal("needless work for an opaque picture")
	}
}

// The whole way of a cut-out picture, with a stand-in or, when available, the real AI.
func TestQualityTransparentPicture(t *testing.T) {
	ff := testQualityFF(t)
	p, im := matteFixture(t)
	ctx, engine := context.Background(), os.Getenv("CLIPCATCH_AI_ENGINE_TEST")
	for _, mode := range []string{"resize", "ai"} {
		for _, scale := range []int{1, 2, 4} {
			work, out := t.TempDir(), filepath.Join(t.TempDir(), "out.png")
			w, h, prepared := 120, 90, ""
			if engine == "" && mode == "ai" {
				in, ai := filepath.Join(work, "in"), filepath.Join(work, "ai")
				os.Mkdir(in, 0700)
				os.Mkdir(ai, 0700)
				size, e := qualityAIInput(ctx, ff, p, filepath.Join(in, "frame.png"), w, h)
				if e != nil || size != image.Pt(52, 52) {
					t.Fatal(size, e)
				}
				if e = batchFakeInfer(ctx, "", in, ai); e != nil {
					t.Fatal(e)
				}
				prepared = filepath.Join(ai, "frame.png")
			}
			o := qualityOptions{Mode: mode, Scale: scale, Strength: 1}
			if e := renderQualityImagePrepared(ctx, ff, engine, p, out, work, o, w*scale, h*scale, prepared); e != nil {
				t.Fatal(mode, scale, e)
			}
			got, e := readPNG(out)
			if e != nil || got.Bounds() != image.Rect(0, 0, w*scale, h*scale) {
				t.Fatal(mode, scale, got.Bounds(), e)
			}
			pic := plainNRGBA(got)
			for y := 0; y < h*scale; y++ {
				for x := 0; x < w*scale; x++ {
					c, src := pic.NRGBAAt(x, y), im.NRGBAAt(x/scale, y/scale)
					if scale == 1 && c.A != src.A {
						t.Fatal("transparency changed without scaling", x, y, c.A, src.A)
					}
					if near := image.Pt(x/scale, y/scale).In(image.Rect(57, 37, 83, 63)); !near && c.A != 0 {
						t.Fatal(mode, scale, "ring around the picture", x, y, c)
					}
					if c.A >= qualityMatteVisible && (c.G > 40 || c.R < 150) {
						t.Fatal(mode, scale, "hidden colour in the edge", x, y, c)
					}
				}
			}
			if c := pic.NRGBAAt(70*scale, 50*scale); c.A != 255 {
				t.Fatal(mode, scale, "centre", c)
			}
		}
	}
}
