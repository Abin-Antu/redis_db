package core

import (
	"errors"
	"strconv"
)

func readSimpleString(data []byte) (string, int, error) {
	// skip data[0] becuse it indicates simple sting it , already cheecked it
	pos := 1

	for ; data[pos] != '\r'; pos++ {

	}
	return string(data[1:pos]), pos + 2, nil
}

func readError(data []byte) (string, int, error) {
	return readSimpleString(data)
}

func readInt(data []byte) (int64, int, error) {
	pos :=1
	var value int64 =0
	for ; data[pos] != '\r';pos ++{		
	}
	
	value,err := strconv.ParseInt(string(data[1:pos]),10,64)
	if err != nil{
		return 0 ,0,err
		
	}
	return value , pos+2,err
}

func readBulkString(data []byte) (string, int, error) {
	panic("not implemented")
}

func readArray(data []byte) (interface{}, int, error) {
	panic("not implemented")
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
