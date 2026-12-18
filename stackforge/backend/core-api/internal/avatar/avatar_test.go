package avatar

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"
	"testing"
)

func TestCatalogLoads(t *testing.T) {
	c := Kabuto()
	for _, s := range c.Slots() {
		for _, v := range s.Variants {
			if v.Label == "" {
				t.Errorf("%s.%s без подписи", s.ID, v.ID)
			}
		}
	}
}

func TestCodeRoundTrip(t *testing.T) {
	ch := Choice{Background: "sky", Helmet: "crimson", Lower: "menpo", Crest: "kuwagata"}
	got, ok := ParseCode(ch.Code())
	if !ok || got != ch {
		t.Fatalf("ParseCode(%q) = %+v, %v", ch.Code(), got, ok)
	}
	if _, ok := ParseCode("sky.crimson"); ok {
		t.Fatal("неполный код принят")
	}
}

func TestValidate(t *testing.T) {
	c := Kabuto()
	if err := c.Validate(Choice{Background: "sky", Helmet: "crimson", Lower: "none", Crest: "none"}); err != nil {
		t.Fatalf("валидный выбор отклонён: %v", err)
	}
	if err := c.Validate(Choice{Background: "sky", Helmet: "purple", Lower: "none", Crest: "none"}); err == nil {
		t.Fatal("несуществующий шлем принят")
	}
	for _, p := range c.Forbid() {
		if err := c.Validate(Choice{Background: p.Background, Helmet: p.Helmet, Lower: "none", Crest: "none"}); err == nil {
			t.Fatalf("запрещённая пара %+v принята", p)
		}
	}
}

func TestDefaultIsValidAndStable(t *testing.T) {
	c := Kabuto()
	seen := map[string]bool{}
	for id := int64(1); id <= 500; id++ {
		ch := c.Default(id)
		if err := c.Validate(ch); err != nil {
			t.Fatalf("аватар по умолчанию для %d невалиден: %v", id, err)
		}
		if c.Default(id) != ch {
			t.Fatalf("аватар по умолчанию для %d не стабилен", id)
		}
		seen[ch.Code()] = true
	}
	if len(seen) < 300 {
		t.Fatalf("на 500 пользователей всего %d разных аватаров", len(seen))
	}
	if got := c.Resolve("", 7); got != c.Default(7) {
		t.Fatal("пустой код не дал аватар по умолчанию")
	}
	if got := c.Resolve("sky.nope.none.none", 7); got != c.Default(7) {
		t.Fatal("устаревший код не дал аватар по умолчанию")
	}
}

func TestBeltFor(t *testing.T) {
	c := Kabuto()
	cases := []struct{ kyu, dan, want string }{
		{"Gi I", "", "gi"},
		{"Jin I", "", "jin"},
		{"Jin II", "", "jin"},
		{"Jin III", "", "jin iii"},
		{"Rei", "", "rei"},
		{"Rei", "Makoto II", "makoto"},
		{"Rei", "Meiyo II", "meiyo"},
		{"Rei", "Meiyo III", "meiyo iii"},
		{"Rei", "Chugi", "chugi"},
		{"", "", "gi"},
		{"???", "", "gi"},
	}
	for _, tc := range cases {
		if got := c.BeltFor(tc.kyu, tc.dan); got != tc.want {
			t.Errorf("BeltFor(%q, %q) = %q, ожидали %q", tc.kyu, tc.dan, got, tc.want)
		}
	}
}

// TestFrameFor — рамка по ступени ранга: 4–3 кю медная, 2–1 кю нефритовая,
// 4–5 дан золотая, 6 дан золотая с красным лаком;
// неизвестный пояс — рамка белого.
func TestFrameFor(t *testing.T) {
	c := Kabuto()
	want := map[string]string{"gi": "wood", "yu": "bamboo", "jin": "copper", "jin iii": "jade", "rei": "jade", "meiyo iii": "goldred", "makoto": "steel", "meiyo": "gold", "chugi": "dragon", "???": "wood"}
	for belt, frame := range want {
		if got := c.FrameFor(belt).ID; got != frame {
			t.Errorf("FrameFor(%q) = %q, ожидали %q", belt, got, frame)
		}
	}
}

func TestRenderFormats(t *testing.T) {
	r := NewRenderer(Kabuto(), 4)
	ch := Choice{Background: "dawn", Helmet: "indigo", Lower: "scarf", Crest: "mikazuki"}
	svg, err := r.Render(ch, FormatSVG)
	if err != nil || !strings.HasPrefix(string(svg), "<svg") || !strings.Contains(string(svg), `viewBox="0 0 32 32"`) {
		t.Fatalf("SVG: %v %q", err, svg[:min(len(svg), 80)])
	}
	for f, size := range map[Format]int{FormatPNG: 32, FormatPNG2x: 64} {
		body, err := r.Render(ch, f)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Fatalf("%s: %v, ожидали %d", f, b, size)
		}
	}
	// Кэш отдаёт тот же результат и не растёт выше предела.
	again, _ := r.Render(ch, FormatSVG)
	if !bytes.Equal(svg, again) {
		t.Fatal("повторная сборка отличается")
	}
	for _, crest := range []string{"none", "juji", "aoi", "kaen", "mitsumata"} {
		other := ch
		other.Crest = crest
		if _, err := r.Render(other, FormatSVG); err != nil {
			t.Fatal(err)
		}
	}
	if r.order.Len() > 4 {
		t.Fatalf("кэш вырос до %d", r.order.Len())
	}
}

// Контраст и читаемость (пункт 5 задачи): сравниваем цвета и картинки так,
// как их видит глаз на 28–32 px.

// distance — разница цветов «redmean» (евклидова в sRGB с весами
// восприятия): 0 — одинаковые, ~765 — чёрный и белый.
func distance(a, b color.NRGBA) float64 {
	rm := (float64(a.R) + float64(b.R)) / 2
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt((2+rm/256)*dr*dr + 4*dg*dg + (2+(255-rm)/256)*db*db)
}

// Порог контраста шлема с фоном: доля границы силуэта, где цвет шлема почти
// совпадает с фоном. Выше — шлем «растворяется», пара обязана быть в forbid.
const (
	edgeColorClose   = 110.0
	edgeLowShareMax  = 0.35
	crestContrastMin = 150.0
)

// lowContrastShare — доля пикселей границы силуэта шлема, где соседний
// пиксель фона близок по цвету.
func lowContrastShare(c *Catalog, bg, helmet string) float64 {
	img := c.Pixels(Choice{Background: bg, Helmet: helmet, Lower: "none", Crest: "none"})
	m := c.shapes["helmet"]
	var edge, low int
	for y := 0; y < Grid; y++ {
		for x := 0; x < Grid; x++ {
			if m[y][x] == 0 {
				continue
			}
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= Grid || ny >= Grid || m[ny][nx] != 0 {
					continue
				}
				edge++
				if distance(img.NRGBAAt(x, y), img.NRGBAAt(nx, ny)) < edgeColorClose {
					low++
				}
			}
		}
	}
	return float64(low) / float64(edge)
}

// TestForbidMatchesContrast — список запретов честный в обе стороны: каждая
// пара с плохим контрастом запрещена, и ни одна хорошая не запрещена зря.
func TestForbidMatchesContrast(t *testing.T) {
	c := Kabuto()
	for _, bg := range c.Slots()[0].Variants {
		for _, h := range c.Slots()[1].Variants {
			share := lowContrastShare(c, bg.ID, h.ID)
			forbidden := c.forbid[Pair{Background: bg.ID, Helmet: h.ID}]
			if share > edgeLowShareMax && !forbidden {
				t.Errorf(`низкий контраст (%.0f%% границы): добавьте в forbid {"background": %q, "helmet": %q}`, share*100, bg.ID, h.ID)
			}
			if share <= edgeLowShareMax && forbidden {
				t.Errorf("пара %s/%s запрещена зря: контраст в норме (%.0f%% границы)", bg.ID, h.ID, share*100)
			}
		}
	}
}

// TestCrestContrastsHelmet — гребень и шарф берут палитру гребня шлема; она
// обязана быть далека от основного тона шлема.
func TestCrestContrastsHelmet(t *testing.T) {
	c := Kabuto()
	for _, h := range c.Slots()[1].Variants {
		d := distance(c.palettes[h.Palette][0], c.palettes[h.CrestPalette][0])
		if d < crestContrastMin {
			t.Errorf("шлем %s: гребень %s слишком близок по цвету (%.0f < %.0f)", h.ID, h.CrestPalette, d, crestContrastMin)
		}
	}
}

// Похожесть вариантов на 28 px: картинку уменьшаем ближайшим соседом (так
// её и покажет браузер) и считаем долю заметно отличающихся пикселей.
const (
	pixelDiffMin     = 60.0
	variantDiffShare = 0.03 // 3% кадра 28×28 ≈ 24 пикселя
)

func downscale28(src *image.NRGBA) *image.NRGBA {
	const n = 28
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dst.SetNRGBA(x, y, src.NRGBAAt(x*Grid/n, y*Grid/n))
		}
	}
	return dst
}

func diffShare(a, b *image.NRGBA) float64 {
	n := a.Bounds().Dx()
	var diff int
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if distance(a.NRGBAAt(x, y), b.NRGBAAt(x, y)) > pixelDiffMin {
				diff++
			}
		}
	}
	return float64(diff) / float64(n*n)
}

// TestVariantsReadableAt28 — любые два варианта одного слота различимы на
// 28 px в одном и том же окружении; иначе выбор между ними бессмыслен.
func TestVariantsReadableAt28(t *testing.T) {
	c := Kabuto()
	base := Choice{Background: "sky", Helmet: "lacquer", Lower: "none", Crest: "kuwagata"}
	for _, s := range c.Slots() {
		imgs := map[string]*image.NRGBA{}
		ids := make([]string, 0, len(s.Variants))
		for _, v := range s.Variants {
			ch := base
			ch.set(s.ID, v.ID)
			if s.ID == SlotBackground && c.forbid[Pair{Background: v.ID, Helmet: ch.Helmet}] {
				ch.Helmet = "bone"
			}
			imgs[v.ID] = downscale28(c.Pixels(ch))
			ids = append(ids, v.ID)
		}
		sort.Strings(ids)
		closest, pair := 1.0, ""
		for i := range ids {
			for j := i + 1; j < len(ids); j++ {
				d := diffShare(imgs[ids[i]], imgs[ids[j]])
				if d < closest {
					closest, pair = d, ids[i]+"/"+ids[j]
				}
				if d < variantDiffShare {
					t.Errorf("%s: %s и %s на 28 px почти одинаковы (%.1f%% пикселей отличаются)", s.ID, ids[i], ids[j], d*100)
				}
			}
		}
		t.Logf("%s: ближайшая пара %s — отличается %.1f%% пикселей", s.ID, pair, closest*100)
	}
}
