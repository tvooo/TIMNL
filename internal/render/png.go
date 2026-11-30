package render

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
)

// encodeGray2 writes 2-bit greyscale levels (0–3) as a PNG. Go's encoder
// only writes sub-8-bit depths as palette PNGs; TRMNL firmware expects
// plain greyscale.
func encodeGray2(levels []byte, width, height int) ([]byte, error) {
	stride := (width + 3) / 4
	// Each scanline: filter byte (0 = none), then pixels packed MSB first
	raw := make([]byte, (stride+1)*height)
	for y := range height {
		row := raw[y*(stride+1)+1:]
		for x := range width {
			row[x/4] |= levels[y*width+x] << (6 - 2*(x%4))
		}
	}
	var idat bytes.Buffer
	zw, err := zlib.NewWriterLevel(&idat, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(height))
	ihdr[8] = 2 // bit depth; colour type 0 (greyscale) and the rest are zero

	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	for _, c := range []struct {
		typ  string
		data []byte
	}{{"IHDR", ihdr}, {"IDAT", idat.Bytes()}, {"IEND", nil}} {
		binary.Write(&out, binary.BigEndian, uint32(len(c.data)))
		crc := crc32.NewIEEE()
		crc.Write([]byte(c.typ))
		crc.Write(c.data)
		out.WriteString(c.typ)
		out.Write(c.data)
		binary.Write(&out, binary.BigEndian, crc.Sum32())
	}
	return out.Bytes(), nil
}
