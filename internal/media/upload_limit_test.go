package media_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/media/derive"
)

// pngHeader returns a PNG whose IHDR declares w x h and that has no pixel data. The decoder reads
// only the header to learn the size, so this is enough to exercise the limit without allocating.
func pngHeader(w, h uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8], ihdr[9] = 8, 6 // bit depth, RGBA
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	buf.Write(chunk)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return buf.Bytes()
}

func TestUpload_RefusesAnOversizedHeaderBeforeDecoding(t *testing.T) {
	e := newEnv(t, nil)
	_, err := e.svc.Upload(context.Background(), "u1", "Huge", "huge.png", pngHeader(6000, 6000))
	if !errors.Is(err, derive.ErrSourceSize) {
		t.Fatalf("upload = %v, want ErrSourceSize", err)
	}
	counts, err := e.content.Count(context.Background(), "media", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Total != 0 {
		t.Errorf("%d records stored for a refused upload, want 0", counts.Total)
	}
}
