package avatar

import (
	"bytes"
	"container/list"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sync"
)

// Pixels — собранный аватар: слои снизу вверх (фон, шлем, защита лица,
// гребень). Рамки по рангу в картинке нет — её кладёт фронт поверх (см.
// FrameFor), поэтому картинка от ранга не зависит. Выбор должен пройти
// Known.
func (c *Catalog) Pixels(ch Choice) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, Grid, Grid))
	helmet := c.variants[SlotHelmet][ch.Helmet]
	for _, slot := range slotOrder {
		c.paint(img, c.variants[slot][ch.get(slot)], helmet)
	}
	return img
}

// paint накладывает слой варианта; палитру-ссылку разрешает через шлем.
func (c *Catalog) paint(img *image.NRGBA, v Variant, helmet Variant) {
	if v.Shape == "" {
		return
	}
	name := v.Palette
	switch name {
	case "@helmet":
		name = helmet.Palette
	case "@crest":
		name = helmet.CrestPalette
	}
	paintMask(img, c.shapes[v.Shape], c.palettes[name], c.void)
}

// paintMask накладывает одну маску+палитру на изображение — общий слой
// рисования для конструктора (Catalog.paint, выбор по слотам) и для
// фиксированных образов вне конструктора (см. stacky.go).
func paintMask(img *image.NRGBA, m *mask, pal [3]color.NRGBA, void color.NRGBA) {
	for y := 0; y < Grid; y++ {
		for x := 0; x < Grid; x++ {
			switch idx := m[y][x]; idx {
			case 0:
			case 4:
				img.SetNRGBA(x, y, void)
			default:
				img.SetNRGBA(x, y, pal[idx-1])
			}
		}
	}
}

// SVG — аватар векторами: строка за строкой, соседние пиксели одного цвета
// сливаются в один прямоугольник. crispEdges — без сглаживания на границах,
// на экране 32 и 64 px картинка остаётся пиксельной.
func (c *Catalog) SVG(ch Choice) []byte { return imageToSVG(c.Pixels(ch)) }

// imageToSVG — растр в SVG, общая часть для Catalog.SVG (конструктор) и
// StackySVG (фиксированный образ Stacky вне конструктора, см. stacky.go).
func imageToSVG(img *image.NRGBA) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, Grid, Grid)
	for y := 0; y < Grid; y++ {
		for x := 0; x < Grid; {
			col := img.NRGBAAt(x, y)
			run := 1
			for x+run < Grid && img.NRGBAAt(x+run, y) == col {
				run++
			}
			if col.A != 0 {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="1" fill="#%02x%02x%02x"/>`, x, y, run, col.R, col.G, col.B)
			}
			x += run
		}
	}
	b.WriteString(`</svg>`)
	return b.Bytes()
}

// PNG — аватар растром в целом масштабе (1 → 32 px, 2 → 64 px): только
// увеличение ближайшим соседом, никогда не уменьшение.
func (c *Catalog) PNG(ch Choice, scale int) ([]byte, error) { return imageToPNG(c.Pixels(ch), scale) }

// imageToPNG — общая часть для Catalog.PNG и StackyPNG (см. stacky.go).
func imageToPNG(src *image.NRGBA, scale int) ([]byte, error) {
	if scale < 1 || scale > 4 {
		return nil, fmt.Errorf("масштаб %d вне 1..4", scale)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, Grid*scale, Grid*scale))
	for y := 0; y < Grid*scale; y++ {
		for x := 0; x < Grid*scale; x++ {
			dst.SetNRGBA(x, y, src.NRGBAAt(x/scale, y/scale))
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, dst); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Renderer — сборка с кэшем готовых картинок в памяти процесса. Картинка
// зависит только от (версия каталога, код, формат) — кэш не нужно
// сбрасывать, и его не жалко потерять при рестарте (на диск не пишем, см.
// 12-factor в CLAUDE.md). Основной кэш — HTTP (ETag, Cache-Control).
type Renderer struct {
	cat   *Catalog
	mu    sync.Mutex
	max   int
	order *list.List
	items map[string]*list.Element
}

type cached struct {
	key  string
	body []byte
}

// NewRenderer — кэш на max картинок (LRU).
func NewRenderer(cat *Catalog, max int) *Renderer {
	return &Renderer{cat: cat, max: max, order: list.New(), items: map[string]*list.Element{}}
}

// Catalog — каталог, по которому рисует рендерер.
func (r *Renderer) Catalog() *Catalog { return r.cat }

// Format — формат картинки.
type Format string

const (
	FormatSVG   Format = "svg"
	FormatPNG   Format = "png"
	FormatPNG2x Format = "png2x"
)

// Key — ключ картинки: он же ETag.
func (r *Renderer) Key(ch Choice, f Format) string {
	return fmt.Sprintf("v%d-%s-%s", r.cat.Version(), ch.Code(), f)
}

// Render отдаёт картинку из кэша или собирает её.
func (r *Renderer) Render(ch Choice, f Format) ([]byte, error) {
	key := r.Key(ch, f)
	r.mu.Lock()
	if el, ok := r.items[key]; ok {
		r.order.MoveToFront(el)
		body := el.Value.(*cached).body
		r.mu.Unlock()
		return body, nil
	}
	r.mu.Unlock()

	var body []byte
	var err error
	switch f {
	case FormatSVG:
		body = r.cat.SVG(ch)
	case FormatPNG:
		body, err = r.cat.PNG(ch, 1)
	case FormatPNG2x:
		body, err = r.cat.PNG(ch, 2)
	default:
		err = fmt.Errorf("формат %q", f)
	}
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if el, ok := r.items[key]; ok {
		return el.Value.(*cached).body, nil
	}
	r.items[key] = r.order.PushFront(&cached{key: key, body: body})
	for r.order.Len() > r.max {
		last := r.order.Back()
		r.order.Remove(last)
		delete(r.items, last.Value.(*cached).key)
	}
	return body, nil
}
