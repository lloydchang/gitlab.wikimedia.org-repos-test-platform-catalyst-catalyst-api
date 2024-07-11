package bdd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var baseApiUrl string

func Get(apiPath string) (*http.Response, error) {
	return http.Get(baseApiUrl + apiPath)
}

func Post(apiPath string, body any) (*http.Response, error) {
	jsonBody, _ := json.Marshal(body)
	return http.Post(baseApiUrl+apiPath, "application/json", bytes.NewBuffer(jsonBody))
}

func ExtractBody(res *http.Response, buf any) {
	GinkgoHelper()

	resBody, err := io.ReadAll(res.Body)
	defer res.Body.Close()
	Expect(err).ShouldNot(HaveOccurred())

	err = json.Unmarshal(resBody, buf)
	Expect(err).ShouldNot(HaveOccurred())
}
