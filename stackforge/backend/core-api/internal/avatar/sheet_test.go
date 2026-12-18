package avatar

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// TestSheet — контрольный лист для художника: AVATAR_SHEET=/tmp/sheet.png
// go test -run Sheet ./internal/avatar/ — все варианты каждого слота
// строкой, крупно (×8) и в реальных 32 px под ним. Без переменной ничего
// не делает (и не пропускается: пропуск роняет CI).
func TestSheet(t *testing.T) {
	path := os.Getenv("AVATAR_SHEET")
	if path == "" {
		return
	}
	c := Kabuto()
	base := Choice{Background: "sky", Helmet: "crimson", Lower: "none", Crest: "kuwagata"}
	var rows [][]*image.NRGBA
	for _, s := range c.Slots() {
		var row []*image.NRGBA
		for _, v := range s.Variants {
			ch := base
			ch.set(s.ID, v.ID)
			if c.Validate(ch) != nil {
				ch.Helmet = "lacquer"
			}
			row = append(row, c.Pixels(ch))
		}
		rows = append(rows, row)
	}
	const scale, gap = 8, 16
	cell := Grid*scale + gap
	sheet := image.NewNRGBA(image.Rect(0, 0, maxRow(rows)*cell+gap, len(rows)*(cell+Grid+gap)+gap))
	for i := range sheet.Pix {
		sheet.Pix[i] = 246
	}
	for j, row := range rows {
		for i, a := range row {
			x0, y0 := gap+i*cell, gap+j*(cell+Grid+gap)
			for y := 0; y < Grid*scale; y++ {
				for x := 0; x < Grid*scale; x++ {
					sheet.SetNRGBA(x0+x, y0+y, a.NRGBAAt(x/scale, y/scale))
				}
			}
			for y := 0; y < Grid; y++ {
				for x := 0; x < Grid; x++ {
					if col := a.NRGBAAt(x, y); col.A != 0 {
						sheet.SetNRGBA(x0+x, y0+Grid*scale+8+y, col)
					} else {
						sheet.SetNRGBA(x0+x, y0+Grid*scale+8+y, color.NRGBA{A: 0})
					}
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}

// maxRow — длина самой длинной строки листа.
func maxRow(rows [][]*image.NRGBA) int {
	n := 0
	for _, r := range rows {
		n = max(n, len(r))
	}
	return n
}
