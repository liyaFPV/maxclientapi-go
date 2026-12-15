package maxclientapi

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/gorilla/websocket"
	"github.com/pierrec/lz4/v4"
	"github.com/vmihailenco/msgpack/v5"
)

// MAX web: 10-byte header followed by MessagePack, optionally LZ4-block compressed.
const maxPacketSize = 4 << 20

type maxInt64 int64

func init() {
	// Extension 1 wraps a MessagePack integer in the official web client.
	msgpack.RegisterExtDecoder(1, maxInt64(0), func(d *msgpack.Decoder, v reflect.Value, size int) error {
		if size < 1 || size > 9 {
			return errors.New("invalid MAX integer extension")
		}
		b := make([]byte, size)
		if err := d.ReadFull(b); err != nil {
			return err
		}
		var n int64
		if err := msgpack.Unmarshal(b, &n); err != nil {
			return err
		}
		v.SetInt(n)
		return nil
	})
}

func encodePacket(cmd, seq, opcode int, payload interface{}) ([]byte, error) {
	b, err := msgpack.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if len(b) > maxPacketSize {
		return nil, errors.New("MAX packet too large")
	}
	packet := make([]byte, 10+len(b))
	packet[0] = 10
	packet[1] = byte(cmd)
	binary.BigEndian.PutUint16(packet[2:4], uint16(seq))
	binary.BigEndian.PutUint16(packet[4:6], uint16(opcode))
	packet[7] = byte(len(b) >> 16)
	packet[8] = byte(len(b) >> 8)
	packet[9] = byte(len(b))
	copy(packet[10:], b)
	return packet, nil
}

func decodePacket(packet []byte) (map[string]interface{}, error) {
	if len(packet) < 10 || packet[0] != 10 {
		return nil, errors.New("invalid MAX binary header")
	}
	n := int(packet[7])<<16 | int(packet[8])<<8 | int(packet[9])
	if n != len(packet)-10 || n > maxPacketSize {
		return nil, errors.New("invalid MAX packet length")
	}
	b := packet[10:]
	if packet[6] > 0 {
		capacity := n * int(packet[6])
		if capacity > maxPacketSize {
			return nil, errors.New("MAX decompressed packet too large")
		}
		out := make([]byte, capacity)
		count, err := lz4.UncompressBlock(b, out)
		if err != nil {
			return nil, fmt.Errorf("MAX LZ4: %w", err)
		}
		b = out[:count]
	}
	var payload interface{}
	if len(b) > 0 {
		if err := msgpack.Unmarshal(b, &payload); err != nil {
			return nil, fmt.Errorf("MAX MessagePack: %w", err)
		}
	}
	return map[string]interface{}{"cmd": int(packet[1]), "seq": int(binary.BigEndian.Uint16(packet[2:4])), "opcode": int(binary.BigEndian.Uint16(packet[4:6])), "payload": payload}, nil
}

func readPacket(ws *websocket.Conn) (map[string]interface{}, error) {
	kind, b, err := ws.ReadMessage()
	if err != nil {
		return nil, err
	}
	if kind == websocket.BinaryMessage {
		return decodePacket(b)
	}
	// Legacy JSON endpoints are still accepted when reading.
	var data map[string]interface{}
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	return data, nil
}
