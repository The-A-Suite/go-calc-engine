package csv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Text encodings supported by Open/Read and Save/Write/Marshal.
const (
	EncodingAuto    = "auto"
	EncodingUTF8    = "utf-8"
	EncodingUTF8BOM = "utf-8-bom"
	EncodingUTF16LE = "utf-16le"
	EncodingUTF16BE = "utf-16be"
	EncodingLatin1  = "latin-1"
)

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}
)

func normalizeEncoding(s string, forWrite bool) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		if forWrite {
			return EncodingUTF8, nil
		}
		return EncodingAuto, nil
	case "utf-8", "utf8":
		return EncodingUTF8, nil
	case "utf-8-bom", "utf8-bom", "utf-8-sig", "utf8-sig":
		return EncodingUTF8BOM, nil
	case "utf-16", "utf-16le", "utf16", "utf16le":
		return EncodingUTF16LE, nil
	case "utf-16be", "utf16be":
		return EncodingUTF16BE, nil
	case "latin-1", "latin1", "iso-8859-1", "iso8859-1", "iso88591":
		return EncodingLatin1, nil
	default:
		return "", fmt.Errorf("csv: unknown encoding %q", s)
	}
}

// decodeBytes decodes data using enc (or auto-detection for ""/"auto").
func decodeBytes(data []byte, enc string) (text, detected string, err error) {
	canonical, err := normalizeEncoding(enc, false)
	if err != nil {
		return "", "", err
	}
	if canonical == EncodingAuto {
		e, t := decodeAuto(data)
		return t, e, nil
	}
	switch canonical {
	case EncodingUTF8, EncodingUTF8BOM:
		data = bytes.TrimPrefix(data, bomUTF8)
		return string(data), canonical, nil
	case EncodingUTF16LE:
		if bytes.HasPrefix(data, bomUTF16BE) {
			return "", "", fmt.Errorf("csv: data has a UTF-16BE BOM but encoding is utf-16le")
		}
		data = bytes.TrimPrefix(data, bomUTF16LE)
		if len(data)%2 != 0 {
			return "", "", fmt.Errorf("csv: odd byte count for utf-16le data")
		}
		return decodeUTF16(data, binary.LittleEndian), canonical, nil
	case EncodingUTF16BE:
		if bytes.HasPrefix(data, bomUTF16LE) {
			return "", "", fmt.Errorf("csv: data has a UTF-16LE BOM but encoding is utf-16be")
		}
		data = bytes.TrimPrefix(data, bomUTF16BE)
		if len(data)%2 != 0 {
			return "", "", fmt.Errorf("csv: odd byte count for utf-16be data")
		}
		return decodeUTF16(data, binary.BigEndian), canonical, nil
	case EncodingLatin1:
		return decodeLatin1(data), canonical, nil
	default:
		return "", "", fmt.Errorf("csv: unknown encoding %q", enc)
	}
}

// decodeAuto detects the encoding from a BOM, UTF-16 zero-byte patterns, valid
// UTF-8, or falls back to Latin-1.
func decodeAuto(data []byte) (enc, text string) {
	switch {
	case bytes.HasPrefix(data, bomUTF8):
		return EncodingUTF8BOM, string(data[len(bomUTF8):])
	case bytes.HasPrefix(data, bomUTF16LE):
		if len(data) >= 4 && data[2] == 0 && data[3] == 0 {
			// UTF-32LE BOM (FF FE 00 00); not supported, keep reading as bytes.
			break
		}
		return EncodingUTF16LE, decodeUTF16(data[len(bomUTF16LE):], binary.LittleEndian)
	case bytes.HasPrefix(data, bomUTF16BE):
		return EncodingUTF16BE, decodeUTF16(data[len(bomUTF16BE):], binary.BigEndian)
	}
	if enc, ok := guessUTF16(data); ok {
		if enc == EncodingUTF16LE {
			return enc, decodeUTF16(data, binary.LittleEndian)
		}
		return enc, decodeUTF16(data, binary.BigEndian)
	}
	if utf8.Valid(data) {
		return EncodingUTF8, string(data)
	}
	return EncodingLatin1, decodeLatin1(data)
}

// guessUTF16 detects BOM-less UTF-16 from zero bytes in the high-byte
// positions of ASCII-heavy text.
func guessUTF16(data []byte) (string, bool) {
	if len(data) < 4 || len(data)%2 != 0 {
		return "", false
	}
	n := len(data)
	if n > 512 {
		n = 512
	}
	pairs := n / 2
	oddZero, evenZero := 0, 0
	for i := 0; i < pairs*2; i += 2 {
		if data[i] == 0 {
			evenZero++
		}
		if data[i+1] == 0 {
			oddZero++
		}
	}
	if oddZero*2 > pairs && evenZero*4 < pairs {
		return EncodingUTF16LE, true
	}
	if evenZero*2 > pairs && oddZero*4 < pairs {
		return EncodingUTF16BE, true
	}
	return "", false
}

func decodeUTF16(data []byte, order binary.ByteOrder) string {
	n := len(data) / 2
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = order.Uint16(data[i*2:])
	}
	return string(utf16.Decode(units))
}

func decodeLatin1(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for _, c := range data {
		b.WriteRune(rune(c))
	}
	return b.String()
}

// encodeString encodes text using the write encoding.
func encodeString(text, encoding string) ([]byte, error) {
	canonical, err := normalizeEncoding(encoding, true)
	if err != nil {
		return nil, err
	}
	switch canonical {
	case EncodingUTF8:
		return []byte(text), nil
	case EncodingUTF8BOM:
		out := make([]byte, 0, len(bomUTF8)+len(text))
		out = append(out, bomUTF8...)
		out = append(out, text...)
		return out, nil
	case EncodingUTF16LE, EncodingUTF16BE:
		units := utf16.Encode([]rune(text))
		out := make([]byte, 2+len(units)*2)
		if canonical == EncodingUTF16LE {
			copy(out, bomUTF16LE)
			for i, u := range units {
				binary.LittleEndian.PutUint16(out[2+i*2:], u)
			}
		} else {
			copy(out, bomUTF16BE)
			for i, u := range units {
				binary.BigEndian.PutUint16(out[2+i*2:], u)
			}
		}
		return out, nil
	case EncodingLatin1:
		out := make([]byte, 0, len(text))
		for _, r := range text {
			if r > 0xFF {
				return nil, fmt.Errorf("csv: character %q cannot be encoded as %s", r, EncodingLatin1)
			}
			out = append(out, byte(r))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("csv: unknown encoding %q", encoding)
	}
}
