package utils

import (
    "errors"
    "fmt"
    "os"
)

func GetEnv(key, def string) string {
    if value, ok := os.LookupEnv(key); ok {
        return value
    }
    return def
}

func GetChartPath(name string) (string, error) {
    chartsLocation := GetEnv("CHARTS_LOCATION", "./charts/")
    chartPath := chartsLocation + name
    if FileExists(chartPath) {
        return chartPath, nil
    }
    return "", fmt.Errorf(`unknown chart "%s"`, name)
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
