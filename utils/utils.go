package utils

import (
	"errors"
	"os"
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
