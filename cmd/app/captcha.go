package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/big"
	"net/http"
	"time"
)

func captchaPNG(code string) ([]byte, error) {
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 50, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	img := image.NewRGBA(image.Rect(0, 0, 240, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 240; x++ {
			c := color.RGBA{236, 246, 233, 255}
			if (x+y*2)%23 == 0 {
				c = color.RGBA{195, 220, 202, 255}
			}
			img.Set(x, y, c)
		}
	}
	d := font.Drawer{Dst: img, Face: face, Src: image.NewUniform(color.RGBA{20, 74, 57, 255})}
	for i, ch := range code {
		d.Dot = fixed.P(28+i*52, 54+int(ch)%11)
		d.DrawString(string(ch))
	}
	var b bytes.Buffer
	err = png.Encode(&b, img)
	return b.Bytes(), err
}

func (a *app) captcha(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		a.internal(w, err)
		return
	}
	code := fmt.Sprintf("%04d", n.Int64())
	img, err := captchaPNG(code)
	if err != nil {
		a.internal(w, err)
		return
	}
	token := id()
	if err := a.redis.Set(ctx, "captcha:"+token, code, 3*time.Minute).Err(); err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]any{"id": token, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(img), "expires_in": 180})
}

func (a *app) verifyCaptcha(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID     string
		Answer string
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.Decode(&struct{}{}) != io.EOF || body.ID == "" || body.Answer == "" {
		problem(w, 400, "expected id and answer")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	code, err := a.redis.GetDel(ctx, "captcha:"+body.ID).Result()
	if errors.Is(err, redis.Nil) || err == nil && code != body.Answer {
		problem(w, 422, "invalid or expired captcha")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	token := id()
	if err := a.redis.Set(ctx, "verified:"+token, "1", 10*time.Minute).Err(); err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]any{"captcha_token": token, "expires_in": 600})
}
