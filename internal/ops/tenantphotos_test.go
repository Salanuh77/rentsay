package ops

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestSanitizePropertyPhotos(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.White)
	var j, p bytes.Buffer
	if e := jpeg.Encode(&j, img, nil); e != nil {
		t.Fatal(e)
	}
	if e := png.Encode(&p, img); e != nil {
		t.Fatal(e)
	}
	exif := []byte("Exif\x00\x00Private Camera GPS Test")
	tagged := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
	tagged = append(tagged, exif...)
	tagged = append(tagged, j.Bytes()[2:]...)
	for _, c := range []struct {
		mime string
		src  []byte
	}{{"image/jpeg", tagged}, {"image/png", p.Bytes()}} {
		clean, e := sanitizePhoto(c.src, c.mime)
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(clean, exif) {
			t.Fatal("metadata survived")
		}
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(clean))
		if e != nil || cfg.Width != 3 || cfg.Height != 2 {
			t.Fatal("wrong derivative")
		}
	}
	var oversize bytes.Buffer
	_ = png.Encode(&oversize, image.NewGray(image.Rect(0, 0, 4097, 1)))
	for _, b := range [][]byte{[]byte("not an image"), p.Bytes()[:24], oversize.Bytes(), j.Bytes()} {
		if _, e := sanitizePhoto(b, "image/png"); e == nil {
			t.Fatal("invalid file accepted")
		}
	}
}
