package resp

import (
	"bufio"
	"io"
	"strconv"
)

// Writer encodes replies. It tracks the negotiated protocol version so that
// RESP3-only types (map, set, double, boolean, null) degrade gracefully to
// RESP2 equivalents when the client speaks RESP2.
type Writer struct {
	w     *bufio.Writer
	proto int // 2 or 3
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{w: bufio.NewWriter(w), proto: 2}
}

func (wr *Writer) SetProto(v int) { wr.proto = v }
func (wr *Writer) Proto() int     { return wr.proto }
func (wr *Writer) Flush() error   { return wr.w.Flush() }

func (wr *Writer) writeCRLF()              { wr.w.WriteString("\r\n") }
func (wr *Writer) writePrefix(b byte, s string) { wr.w.WriteByte(b); wr.w.WriteString(s); wr.writeCRLF() }

// Simple writes a +simple string.
func (wr *Writer) Simple(s string) { wr.writePrefix(SimpleString, s) }

// Error writes a -error. The caller supplies the full message including code.
func (wr *Writer) Error(s string) { wr.writePrefix(Error, s) }

// Int writes an :integer.
func (wr *Writer) Int(n int64) { wr.writePrefix(Integer, strconv.FormatInt(n, 10)) }

// Bulk writes a $bulk string.
func (wr *Writer) Bulk(s string) {
	wr.w.WriteByte(BulkString)
	wr.w.WriteString(strconv.Itoa(len(s)))
	wr.writeCRLF()
	wr.w.WriteString(s)
	wr.writeCRLF()
}

// BulkBytes is Bulk for []byte.
func (wr *Writer) BulkBytes(b []byte) {
	wr.w.WriteByte(BulkString)
	wr.w.WriteString(strconv.Itoa(len(b)))
	wr.writeCRLF()
	wr.w.Write(b)
	wr.writeCRLF()
}

// NullBulk writes a nil reply ($-1 in RESP2, _ in RESP3).
func (wr *Writer) NullBulk() {
	if wr.proto >= 3 {
		wr.w.WriteByte(Null)
		wr.writeCRLF()
		return
	}
	wr.w.WriteString("$-1\r\n")
}

// NullArray writes a nil array (*-1 in RESP2, _ in RESP3).
func (wr *Writer) NullArray() {
	if wr.proto >= 3 {
		wr.w.WriteByte(Null)
		wr.writeCRLF()
		return
	}
	wr.w.WriteString("*-1\r\n")
}

// ArrayHeader writes the *N header; caller writes N elements after.
func (wr *Writer) ArrayHeader(n int) {
	wr.w.WriteByte(Array)
	wr.w.WriteString(strconv.Itoa(n))
	wr.writeCRLF()
}

// StringArray writes an array of bulk strings.
func (wr *Writer) StringArray(items []string) {
	wr.ArrayHeader(len(items))
	for _, s := range items {
		wr.Bulk(s)
	}
}

// MapHeader writes a %N map header in RESP3, or a flattened *2N array in RESP2.
func (wr *Writer) MapHeader(n int) {
	if wr.proto >= 3 {
		wr.w.WriteByte(Map)
		wr.w.WriteString(strconv.Itoa(n))
		wr.writeCRLF()
		return
	}
	wr.ArrayHeader(n * 2)
}

// SetHeader writes a ~N set header in RESP3, or *N array in RESP2.
func (wr *Writer) SetHeader(n int) {
	if wr.proto >= 3 {
		wr.w.WriteByte(Set)
		wr.w.WriteString(strconv.Itoa(n))
		wr.writeCRLF()
		return
	}
	wr.ArrayHeader(n)
}

// PushHeader writes a >N push header in RESP3, or *N array in RESP2.
func (wr *Writer) PushHeader(n int) {
	if wr.proto >= 3 {
		wr.w.WriteByte(Push)
		wr.w.WriteString(strconv.Itoa(n))
		wr.writeCRLF()
		return
	}
	wr.ArrayHeader(n)
}

// Double writes a ,double in RESP3, or a bulk string in RESP2.
func (wr *Writer) Double(s string) {
	if wr.proto >= 3 {
		wr.writePrefix(Double, s)
		return
	}
	wr.Bulk(s)
}

// Bool writes a #t/#f in RESP3, or :1/:0 in RESP2.
func (wr *Writer) Bool(b bool) {
	if wr.proto >= 3 {
		if b {
			wr.w.WriteString("#t\r\n")
		} else {
			wr.w.WriteString("#f\r\n")
		}
		return
	}
	if b {
		wr.Int(1)
	} else {
		wr.Int(0)
	}
}

// Verbatim writes a verbatim string in RESP3, falling back to bulk in RESP2.
func (wr *Writer) Verbatim(format, s string) {
	if wr.proto >= 3 {
		payload := format + ":" + s
		wr.w.WriteByte(Verbatim)
		wr.w.WriteString(strconv.Itoa(len(payload)))
		wr.writeCRLF()
		wr.w.WriteString(payload)
		wr.writeCRLF()
		return
	}
	wr.Bulk(s)
}
