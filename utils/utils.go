package utils

import (
	"errors"
	"os"
	"strconv"
)

func GetEnv(key, def string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return def
}

func FileExists(file string) bool {
	_, err := os.Stat(file)
	return !errors.Is(err, os.ErrNotExist)
}

func HandleError(err error) {
	if err != nil {
		panic(err)
	}
}

func ParseUint(val string) (uint, error) {
	val64, err := strconv.ParseUint(val, 10, 64)
	if err != nil {
		return 0, err
	}
	return uint(val64), nil
}
