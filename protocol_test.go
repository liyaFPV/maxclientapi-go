package maxclientapi

import (
	"github.com/pierrec/lz4/v4"
	"testing"
)

func TestBinaryPacket(t *testing.T) {
	b, err := encodePacket(0, 7, 288, map[string]interface{}{"trackId": "test"})
	if err != nil {
		t.Fatal(err)
	}
	if b[0] != 10 || b[1] != 0 || b[3] != 7 || b[4] != 1 || b[5] != 32 {
		t.Fatal("wrong wire header")
	}
	d, err := decodePacket(b)
	if err != nil {
		t.Fatal(err)
	}
	if d["opcode"] != 288 || d["seq"] != 7 || d["payload"].(map[string]interface{})["trackId"] != "test" {
		t.Fatal("wrong decoded packet")
	}
	for _, bad := range [][]byte{nil, b[:9], append(append([]byte{}, b...), 0)} {
		if _, err := decodePacket(bad); err == nil {
			t.Fatal("accepted invalid frame")
		}
	}
}

func TestCompressedPacket(t *testing.T) {
	text := ""
	for i := 0; i < 1000; i++ {
		text += "repeat"
	}
	b, err := encodePacket(1, 1, 6, map[string]string{"data": text})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, lz4.CompressBlockBound(len(b)-10))
	n, err := lz4.CompressBlock(b[10:], out, nil)
	if err != nil || n == 0 {
		t.Fatalf("compress: %v", err)
	}
	header := append([]byte{}, b[:10]...)
	header[6] = byte((len(b) - 10 + n - 1) / n)
	header[7] = byte(n >> 16)
	header[8] = byte(n >> 8)
	header[9] = byte(n)
	d, err := decodePacket(append(header, out[:n]...))
	if err != nil {
		t.Fatal(err)
	}
	if d["payload"].(map[string]interface{})["data"] != text {
		t.Fatal("wrong decompression")
	}
}

func TestIntegerExtension(t *testing.T) {
	// fixext1, type 1, nested integer 42.
	packet := []byte{10, 1, 0, 1, 0, 6, 0, 0, 0, 3, 0xd4, 1, 42}
	d, err := decodePacket(packet)
	if err != nil {
		t.Fatal(err)
	}
	if d["payload"] != maxInt64(42) {
		t.Fatal("wrong extension value")
	}
}
