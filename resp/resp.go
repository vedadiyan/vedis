package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Type bytes for RESP values.
const (
	SimpleString = '+'
	Error        = '-'
	Integer      = ':'
	BulkString   = '$'
	Array        = '*'
	// RESP3 additions
	Null      = '_'
	Double    = ','
	Boolean   = '#'
	BigNumber = '('
	BulkError = '!'
	Verbatim  = '='
	Map       = '%'
	Set       = '~'
	Push      = '>'
)

var ErrProtocol = errors.New("protocol error")

// Value is a parsed RESP value from the client. Commands always arrive as an
// array of bulk strings, so for input we mostly care about [][]byte.
type Reader struct {
	r *bufio.Reader
}

func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReader(r)}
}

// ReadCommand reads one command as a slice of string arguments. It accepts both
// the RESP array form (*N ... $L ...) and the legacy inline form.
func (rd *Reader) ReadCommand() ([]string, error) {
	b, err := rd.r.ReadByte()
	if err != nil {
		return nil, err
	}
	if b != Array {
		// Inline command: read the rest of the line and split on spaces.
		if err := rd.r.UnreadByte(); err != nil {
			return nil, err
		}
		line, err := rd.readLine()
		if err != nil {
			return nil, err
		}
		return splitInline(string(line)), nil
	}

	n, err := rd.readInteger()
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, nil
	}
	args := make([]string, 0, n)
	for i := int64(0); i < n; i++ {
		typ, err := rd.r.ReadByte()
		if err != nil {
			return nil, err
		}
		if typ != BulkString {
			return nil, fmt.Errorf("%w: expected bulk string, got %q", ErrProtocol, typ)
		}
		length, err := rd.readInteger()
		if err != nil {
			return nil, err
		}
		if length < 0 {
			args = append(args, "")
			continue
		}
		buf := make([]byte, length+2) // include trailing CRLF
		if _, err := io.ReadFull(rd.r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:length]))
	}
	return args, nil
}

func (rd *Reader) readLine() ([]byte, error) {
	line, err := rd.r.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	// Trim trailing \r\n or \n.
	n := len(line)
	if n >= 2 && line[n-2] == '\r' {
		return line[:n-2], nil
	}
	return line[:n-1], nil
}

func (rd *Reader) readInteger() (int64, error) {
	line, err := rd.readLine()
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(string(line), 10, 64)
}

func splitInline(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		out = append(out, s[start:i])
	}
	return out
}
