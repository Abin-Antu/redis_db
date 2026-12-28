package core

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrIncomplete indicates that decoding needs more bytes.
var ErrIncomplete = errors.New("incomplete RESP value")

// readLength reads an integer length prefix starting at data[pos] until '\r',
// then skips the trailing '\n'. Returns the parsed value and the next read position.
func readLength(data []byte, pos int) (int64, int, error) {
	start := pos
	for pos < len(data) && data[pos] != '\r' {
		pos++
	}
	if pos+1 >= len(data) {
		return 0, 0, fmt.Errorf("%w: length prefix", ErrIncomplete)
	}
	if data[pos+1] != '\n' {
		return 0, 0, errors.New("length prefix missing CRLF")
	}

	n, err := strconv.ParseInt(string(data[start:pos]), 10, 64)
	if err != nil {
		return 0, 0, err
	}
	return n, pos + 2, nil
}

func readSimpleString(data []byte) (string, int, error) {
	// skip data[0] because it indicates simple string; already checked
	pos := 1
	for pos < len(data) && data[pos] != '\r' {
		pos++
	}
	if pos+1 >= len(data) {
		return "", 0, fmt.Errorf("%w: simple string", ErrIncomplete)
	}
	if data[pos+1] != '\n' {
		return "", 0, errors.New("simple string missing CRLF")
	}
	return string(data[1:pos]), pos + 2, nil
}

func readError(data []byte) (string, int, error) {
	return readSimpleString(data)
}

func readInt(data []byte) (int64, int, error) {
	return readLength(data, 1)
}

// Bulk string: $<len>\r\n<data>\r\n
// Null bulk string: $-1\r\n
func readBulkString(data []byte) (interface{}, int, error) {
	length, pos, err := readLength(data, 1)
	if err != nil {
		return nil, 0, err
	}

	// null bulk string
	if length == -1 {
		return nil, pos, nil
	}
	if length < 0 {
		return nil, 0, errors.New("invalid bulk string length")
	}

	if length > int64(len(data)-pos-2) {
		return nil, 0, fmt.Errorf("%w: bulk string", ErrIncomplete)
	}
	end := pos + int(length)
	if data[end] != '\r' || data[end+1] != '\n' {
		return nil, 0, errors.New("bulk string missing CRLF")
	}

	return string(data[pos:end]), end + 2, nil
}

// Array: *<count>\r\n<elem>...
// Null array: *-1\r\n
func readArray(data []byte) (interface{}, int, error) {
	count, pos, err := readLength(data, 1)
	if err != nil {
		return nil, 0, err
	}

	// null array
	if count == -1 {
		return nil, pos, nil
	}
	if count < 0 {
		return nil, 0, errors.New("invalid array length")
	}

	elems := make([]interface{}, 0)
	for i := int64(0); i < count; i++ {
		if pos >= len(data) {
			return nil, 0, fmt.Errorf("%w: array", ErrIncomplete)
		}
		elem, n, err := DecodeOne(data[pos:])
		if err != nil {
			return nil, 0, err
		}
		elems = append(elems, elem)
		pos += n
	}
	return elems, pos, nil
}

func DecodeOne(data []byte) (interface{}, int, error) {
	if len(data) == 0 {
		return nil, 0, ErrIncomplete
	}
	switch data[0] {
	case '+':
		return readSimpleString(data)
	case '-':
		return readError(data)
	case ':':
		return readInt(data)
	case '$':
		return readBulkString(data)
	case '*':
		return readArray(data)
	}
	return nil, 0, errors.ErrUnsupported
}

func Decode(data []byte) (interface{}, error) {
	if len(data) == 0 {
		return nil, errors.New("no data")
	}
	value, _, err := DecodeOne(data)
	return value, err
}
