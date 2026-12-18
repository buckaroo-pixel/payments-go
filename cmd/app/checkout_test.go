package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestCaptchaImage(t *testing.T) {
	raw, err := captchaPNG("0123")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 240 || img.Bounds().Dy() != 80 {
		t.Fatal(img.Bounds())
	}
	for i := 0; i < 4; i++ {
		ink := 0
		for x := 28 + i*52; x < 68+i*52; x++ {
			for y := 0; y < 80; y++ {
				red, _, _, _ := img.At(x, y).RGBA()
				if red < 0x8000 {
					ink++
				}
			}
		}
		if ink < 50 {
			t.Fatalf("missing digit %d", i)
		}
	}
}

func TestReceiptPDF(t *testing.T) {
	for _, method := range []string{"card", "sbp"} {
		var b bytes.Buffer
		if err := writePDF(&b, payment{ID: "abc", OrderID: "order-1", Amount: 150000, Currency: "RUB", Method: method, Status: "succeeded"}); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(b.Bytes()), []byte("%%EOF")) || !bytes.Contains(b.Bytes(), []byte("/FontFile2")) {
			t.Fatalf("invalid PDF or missing font for %s", method)
		}
	}
}
