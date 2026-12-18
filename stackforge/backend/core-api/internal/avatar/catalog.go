// Package avatar — аватар-конструктор «кабуто»: пользователь не загружает
// картинку, а собирает шлем из частей (фон, шлем, защита лица, гребень),
// вокруг которых рамка по рангу (рисует фронт поверх картинки, см.
// FrameFor). Части — маски 32×32 в
// shapes/*.txt, цвета — палитры в kabuto.json; картинка собирается
// программно (render.go), поэтому любая комбинация складывается без сдвигов.
//
// Не доменный модуль, плоский пакет, как auth: users хранит выбор (строку
// кода), profile рисует аватар конкретного пользователя.
package avatar

import (
	"embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image/color"
	"strings"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Grid — сторона сетки аватара в пикселях.
const Grid = 32

//go:embed kabuto.json shapes/*.txt
var files embed.FS

// Слоты в порядке снизу вверх.
const (
	SlotBackground = "background"
	SlotHelmet     = "helmet"
	SlotLower      = "lower"
	SlotCrest      = "crest"
)

var slotOrder = []string{SlotBackground, SlotHelmet, SlotLower, SlotCrest}

// Choice — выбор пользователя по слотам (id вариантов).
type Choice struct {
	Background string `json:"background"`
	Helmet     string `json:"helmet"`
	Lower      string `json:"lower"`
	Crest      string `json:"crest"`
}

// Code — компактная запись выбора для хранения и адресов: id через точку в
// порядке слотов. Хранятся имена, а не номера: перестановка вариантов в
// конфиге не меняет уже сохранённые аватары.
func (c Choice) Code() string {
	return strings.Join([]string{c.Background, c.Helmet, c.Lower, c.Crest}, ".")
}

func (c Choice) get(slot string) string {
	switch slot {
	case SlotBackground:
		return c.Background
	case SlotHelmet:
		return c.Helmet
	case SlotLower:
		return c.Lower
	default:
		return c.Crest
	}
}

func (c *Choice) set(slot, id string) {
	switch slot {
	case SlotBackground:
		c.Background = id
	case SlotHelmet:
		c.Helmet = id
	case SlotLower:
		c.Lower = id
	default:
		c.Crest = id
	}
}

// ParseCode — обратное к Code, без проверки по каталогу (см. Validate).
func ParseCode(code string) (Choice, bool) {
	parts := strings.Split(code, ".")
	if len(parts) != 4 {
		return Choice{}, false
	}
	return Choice{Background: parts[0], Helmet: parts[1], Lower: parts[2], Crest: parts[3]}, true
}

// Variant — вариант слота. Shape пустой — слой не рисуется ("без гребня").
// Palette — имя палитры или ссылка: "@helmet" — палитра выбранного шлема,
// "@crest" — палитра гребня этого шлема (CrestPalette). Так гребень и шарф
// всегда контрастны шлему по построению, а не по списку запретов.
type Variant struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Shape        string `json:"shape,omitempty"`
	Palette      string `json:"palette,omitempty"`
	CrestPalette string `json:"crest_palette,omitempty"`
}

// Slot — слой конструктора и его варианты.
type Slot struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Variants []Variant `json:"variants"`
}

// Pair — запрещённая пара фон/шлем: слишком мало контраста, шлем теряется.
// Список честный — его сверяет с цветами тест (TestForbidMatchesContrast).
type Pair struct {
	Background string `json:"background"`
	Helmet     string `json:"helmet"`
}

// Belt — ступень пояса по рангу и рамка аватара, которая ей положена.
type Belt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Frame string `json:"frame"`
}

// Frame — рамка вокруг аватара: картинка на фронте
// (public/avatar-frames), здесь только id и подпись.
type Frame struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type config struct {
	Version  int                  `json:"version"`
	Grid     int                  `json:"grid"`
	Void     string               `json:"void"`
	Palettes map[string][3]string `json:"palettes"`
	Slots    []Slot               `json:"slots"`
	Belts    []Belt               `json:"belts"`
	Frames   []Frame              `json:"frames"`
	Forbid   []Pair               `json:"forbid"`
}

// mask — маска 32×32: 0 прозрачно, 1 основной тон, 2 тень, 3 блик, 4 провал.
type mask [Grid][Grid]uint8

// Catalog — загруженный и проверенный конфиг с масками.
type Catalog struct {
	cfg      config
	void     color.NRGBA
	palettes map[string][3]color.NRGBA
	shapes   map[string]*mask
	variants map[string]map[string]Variant // слот → id → вариант
	belts    map[string]Belt
	frames   map[string]Frame
	forbid   map[Pair]bool
}

var kabuto = mustLoad()

// Kabuto — каталог платформы (единственный).
func Kabuto() *Catalog { return kabuto }

func mustLoad() *Catalog {
	c, err := load()
	if err != nil {
		panic(fmt.Sprintf("avatar: каталог: %v", err))
	}
	return c
}

func load() (*Catalog, error) {
	raw, err := files.ReadFile("kabuto.json")
	if err != nil {
		return nil, err
	}
	var cfg config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("kabuto.json: %w", err)
	}
	if cfg.Grid != Grid {
		return nil, fmt.Errorf("сетка %d, ожидали %d", cfg.Grid, Grid)
	}
	c := &Catalog{
		cfg: cfg, palettes: map[string][3]color.NRGBA{}, shapes: map[string]*mask{},
		variants: map[string]map[string]Variant{}, belts: map[string]Belt{}, frames: map[string]Frame{}, forbid: map[Pair]bool{},
	}
	if c.void, err = parseHex(cfg.Void); err != nil {
		return nil, err
	}
	for name, hexes := range cfg.Palettes {
		var p [3]color.NRGBA
		for i, h := range hexes {
			if p[i], err = parseHex(h); err != nil {
				return nil, fmt.Errorf("палитра %s: %w", name, err)
			}
		}
		c.palettes[name] = p
	}

	if len(cfg.Slots) != len(slotOrder) {
		return nil, fmt.Errorf("слотов %d, ожидали %d", len(cfg.Slots), len(slotOrder))
	}
	for i, s := range cfg.Slots {
		if s.ID != slotOrder[i] {
			return nil, fmt.Errorf("слот %d: %q, ожидали %q", i, s.ID, slotOrder[i])
		}
		if len(s.Variants) == 0 {
			return nil, fmt.Errorf("слот %s без вариантов", s.ID)
		}
		byID := map[string]Variant{}
		for _, v := range s.Variants {
			if err := c.checkVariant(s.ID, v); err != nil {
				return nil, err
			}
			if _, dup := byID[v.ID]; dup {
				return nil, fmt.Errorf("%s.%s повторяется", s.ID, v.ID)
			}
			byID[v.ID] = v
		}
		c.variants[s.ID] = byID
	}
	for _, f := range cfg.Frames {
		c.frames[f.ID] = f
	}
	for _, b := range cfg.Belts {
		if _, ok := c.frames[b.Frame]; !ok {
			return nil, fmt.Errorf("пояс %s: нет рамки %q", b.ID, b.Frame)
		}
		c.belts[b.ID] = b
	}
	if _, ok := c.belts[defaultBelt]; !ok {
		return nil, fmt.Errorf("нет пояса по умолчанию %q", defaultBelt)
	}
	for _, p := range cfg.Forbid {
		if _, ok := c.variants[SlotBackground][p.Background]; !ok {
			return nil, fmt.Errorf("forbid: нет фона %q", p.Background)
		}
		if _, ok := c.variants[SlotHelmet][p.Helmet]; !ok {
			return nil, fmt.Errorf("forbid: нет шлема %q", p.Helmet)
		}
		c.forbid[p] = true
	}
	return c, nil
}

// checkVariant проверяет вариант и подгружает его маску.
func (c *Catalog) checkVariant(slot string, v Variant) error {
	if v.ID == "" || strings.Contains(v.ID, ".") || strings.Contains(v.ID, "-") {
		return fmt.Errorf("%s: плохой id %q", slot, v.ID)
	}
	if v.Shape == "" {
		return nil
	}
	if v.Palette != "@helmet" && v.Palette != "@crest" {
		if _, ok := c.palettes[v.Palette]; !ok {
			return fmt.Errorf("%s.%s: нет палитры %q", slot, v.ID, v.Palette)
		}
	}
	if v.CrestPalette != "" {
		if _, ok := c.palettes[v.CrestPalette]; !ok {
			return fmt.Errorf("%s.%s: нет палитры гребня %q", slot, v.ID, v.CrestPalette)
		}
	} else if slot == SlotHelmet {
		return fmt.Errorf("шлем %s без палитры гребня", v.ID)
	}
	if _, ok := c.shapes[v.Shape]; ok {
		return nil
	}
	m, err := loadShape(v.Shape)
	if err != nil {
		return fmt.Errorf("%s.%s: %w", slot, v.ID, err)
	}
	c.shapes[v.Shape] = m
	return nil
}

func loadShape(name string) (*mask, error) {
	raw, err := files.ReadFile("shapes/" + name + ".txt")
	if err != nil {
		return nil, err
	}
	rows := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(rows) != Grid {
		return nil, fmt.Errorf("маска %s: %d строк, ожидали %d", name, len(rows), Grid)
	}
	var m mask
	for y, row := range rows {
		if len(row) != Grid {
			return nil, fmt.Errorf("маска %s, строка %d: %d символов", name, y+1, len(row))
		}
		for x, ch := range row {
			switch ch {
			case '.':
			case '1', '2', '3', '4':
				m[y][x] = uint8(ch - '0')
			default:
				return nil, fmt.Errorf("маска %s, строка %d: символ %q", name, y+1, ch)
			}
		}
	}
	return &m, nil
}

func parseHex(s string) (color.NRGBA, error) {
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err != nil || len(s) != 7 {
		return color.NRGBA{}, fmt.Errorf("цвет %q", s)
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}, nil
}

// Version — версия конфига: входит в ETag и адреса, чтобы правка частей
// сбрасывала кэши.
func (c *Catalog) Version() int { return c.cfg.Version }

// Slots — слоты и варианты в порядке слоёв (экран конструктора).
func (c *Catalog) Slots() []Slot { return c.cfg.Slots }

// Forbid — запрещённые пары фон/шлем.
func (c *Catalog) Forbid() []Pair { return c.cfg.Forbid }

// Validate проверяет выбор: все id есть в каталоге, пара фон/шлем не
// запрещена.
func (c *Catalog) Validate(ch Choice) error {
	for _, slot := range slotOrder {
		if _, ok := c.variants[slot][ch.get(slot)]; !ok {
			return apperr.Invalid(fmt.Sprintf("нет варианта %q в слоте %s", ch.get(slot), slot))
		}
	}
	if c.forbid[Pair{Background: ch.Background, Helmet: ch.Helmet}] {
		return apperr.Invalid("шлем теряется на этом фоне — выберите другой фон или цвет шлема")
	}
	return nil
}

// Known — все id выбора есть в каталоге (запреты не проверяются):
// предпросмотр конструктора рисует и запрещённую пару — вариант на экране
// показан неактивным, но виден.
func (c *Catalog) Known(ch Choice) bool {
	for _, slot := range slotOrder {
		if _, ok := c.variants[slot][ch.get(slot)]; !ok {
			return false
		}
	}
	return true
}

// Resolve — сохранённый код или аватар по умолчанию: пустой, устаревший
// (вариант убрали из конфига) или запрещённый код не ломает картинку.
func (c *Catalog) Resolve(code string, userID int64) Choice {
	if ch, ok := ParseCode(code); ok && c.Validate(ch) == nil {
		return ch
	}
	return c.Default(userID)
}

// Default — аватар по умолчанию: детерминированно по id пользователя, чтобы
// у каждого с первого дня был свой шлем, а не пустое место или инициалы.
func (c *Catalog) Default(userID int64) Choice {
	h := fnv.New64a()
	fmt.Fprintf(h, "kabuto:%d", userID)
	seed := h.Sum64()
	var ch Choice
	for _, s := range c.cfg.Slots {
		n := uint64(len(s.Variants))
		ch.set(s.ID, s.Variants[seed%n].ID)
		seed /= n
	}
	// Запрещённая пара — сдвигаем фон, пока не найдётся разрешённый.
	bgs := c.cfg.Slots[0].Variants
	for i := 0; c.forbid[Pair{Background: ch.Background, Helmet: ch.Helmet}] && i < len(bgs); i++ {
		for j, v := range bgs {
			if v.ID == ch.Background {
				ch.Background = bgs[(j+1)%len(bgs)].ID
				break
			}
		}
	}
	return ch
}

// BeltFor — ступень рамки по рангу: ступень дан-лестницы, если дан есть,
// иначе ступень кю. Сначала ищется точная ступень с номером («Jin III» →
// "jin iii"), если у неё своя рамка; иначе — добродетель без номера
// («Jin II» → "jin"). Неизвестная ступень — белый пояс.
func (c *Catalog) BeltFor(kyuVirtue, danVirtue string) string {
	v := kyuVirtue
	if danVirtue != "" {
		v = danVirtue
	}
	words := strings.Fields(strings.ToLower(v))
	if len(words) == 0 {
		return defaultBelt
	}
	if full := strings.Join(words, " "); len(words) > 1 {
		if _, ok := c.belts[full]; ok {
			return full
		}
	}
	if _, ok := c.belts[words[0]]; ok {
		return words[0]
	}
	return defaultBelt
}

// defaultBelt — пояс неизвестной ступени ранга.
const defaultBelt = "gi"

// FrameFor — рамка аватара для пояса (см. BeltFor); неизвестный пояс —
// рамка белого.
func (c *Catalog) FrameFor(belt string) Frame {
	b, ok := c.belts[belt]
	if !ok {
		b = c.belts[defaultBelt]
	}
	return c.frames[b.Frame]
}

// BeltLabel — подпись пояса («Белый пояс»).
func (c *Catalog) BeltLabel(belt string) string {
	if b, ok := c.belts[belt]; ok {
		return b.Label
	}
	return c.belts[defaultBelt].Label
}
