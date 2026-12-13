package pic

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"runtime"
	"testing"
)

// hugePNG is a valid PNG declaring w×h pixels with almost no pixel data: a decoder that
// trusts it allocates w*h*4 bytes before noticing.
func hugePNG(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6 // 8-bit RGBA
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	var z bytes.Buffer // a few rows of zeros: enough to make the decoder allocate the image
	zw := zlib.NewWriter(&z)
	zw.Write(make([]byte, 4096))
	zw.Close()
	binary.Write(&b, binary.BigEndian, uint32(z.Len()))
	chunk = append([]byte("IDAT"), z.Bytes()...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestDecodeRejectsHuge(t *testing.T) {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := Decode(hugePNG(30000, 30000))
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("30000x30000 accepted")
	}
	if d := after.TotalAlloc - before.TotalAlloc; d > 64<<20 {
		t.Fatalf("allocated %d MiB before rejecting", d>>20)
	}
}

func TestDecodeSmall(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	img, err := Decode(b.Bytes())
	if err != nil || img.Bounds().Size() != image.Pt(3, 2) {
		t.Fatalf("got %v, %v", img, err)
	}
}

func TestThumb(t *testing.T) {
	if got := Thumb(image.NewRGBA(image.Rect(0, 0, 400, 200)), 100).Bounds().Size(); got != image.Pt(200, 100) {
		t.Fatalf("got %v", got)
	}
	small := image.NewRGBA(image.Rect(0, 0, 40, 20))
	if Thumb(small, 100) != image.Image(small) {
		t.Fatal("small image must be returned as is")
	}
}
