package core

import (
	"errors"
	"strconv"
)

// readLength reads an integer length prefix starting at data[pos] until '\r',
// then skips the trailing '\n'. Returns the parsed value and the next read position.
func readLength(data []byte, pos int) (int64, int, error) {
	start := pos
	for pos < len(data) && data[pos] != '\r' {
		pos++
	}
	if pos >= len(data) || pos+1 >= len(data) || data[pos+1] != '\n' {
		return 0, 0, errors.New("incomplete length prefix")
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
	if pos >= len(data) || pos+1 >= len(data) || data[pos+1] != '\n' {
		return "", 0, errors.New("incomplete simple string")
	}
	return string(data[1:pos]), pos + 2, nil
}

func readError(data []byte) (string, int, error) {
	return readSimpleString(data)
}

func readInt(data []byte) (int64, int, error) {
	pos := 1
	for pos < len(data) && data[pos] != '\r' {
		pos++
	}
	if pos >= len(data) || pos+1 >= len(data) || data[pos+1] != '\n' {
		return 0, 0, errors.New("incomplete integer")
	}

	value, err := strconv.ParseInt(string(data[1:pos]), 10, 64)
	if err != nil {
		return 0, 0, err
	}
	return value, pos + 2, nil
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

	end := pos + int(length)
	if end+2 > len(data) {
		return nil, 0, errors.New("incomplete bulk string")
	}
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

	elems := make([]interface{}, 0, count)
	for i := int64(0); i < count; i++ {
		if pos >= len(data) {
			return nil, 0, errors.New("incomplete array")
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
		return nil, 0, errors.New("no data here from decode one")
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
