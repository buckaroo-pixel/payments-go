package avatar

import (
	"fmt"
	"image"
)

// Package avatar: образ Stacky (AI-тьютор платформы, см. CLAUDE.md,
// «Stacky») — НЕ часть конструктора кабуто: своя фиксированная маска в том
// же формате 32×32, что и настоящие шлемы (shapes/stacky_dome.txt,
// stacky_crest.txt, stacky_visor.txt — купол, гребень-кувагата, забрало
// отдельными слоями, как слоты конструктора), но не выбирается и не
// собирается из частей каталога — состав и палитры (indigo/rose/ember, уже
// существующие в kabuto.json) зашиты здесь, фронту ничего подбирать не
// нужно.
var stackyLayers = []struct {
	shape   *mask
	palette string
}{
	{mustLoadShape("stacky_dome"), "indigo"},
	{mustLoadShape("stacky_visor"), "ember"},
	{mustLoadShape("stacky_crest"), "rose"},
}

func mustLoadShape(name string) *mask {
	m, err := loadShape(name)
	if err != nil {
		panic(fmt.Sprintf("avatar: stacky: %v", err))
	}
	return m
}

// stackyPixels — собранный образ Stacky, один раз на процесс: состав
// фиксирован, перерисовывать не от чего.
var stackyPixels = buildStackyPixels()

func buildStackyPixels() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, Grid, Grid))
	for _, layer := range stackyLayers {
		paintMask(img, layer.shape, kabuto.palettes[layer.palette], kabuto.void)
	}
	return img
}

// StackySVG — фиксированный образ Stacky, SVG.
func StackySVG() []byte { return imageToSVG(stackyPixels) }

// StackyPNG — фиксированный образ Stacky, PNG (scale 1 → 32px, 2 → 64px).
func StackyPNG(scale int) ([]byte, error) { return imageToPNG(stackyPixels, scale) }
