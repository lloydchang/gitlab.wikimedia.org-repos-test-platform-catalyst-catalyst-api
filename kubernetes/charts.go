package kubernetes

import (
	"gopkg.in/yaml.v2"
	"os"
)

type KnownCharts struct {
	Charts []Chart
	// Chart name -> Chart
	ByName map[string]Chart
}

type Chart struct {
	Name        string
	Description string
	GitRepo     string `yaml:"gitRepo"`
	Directory   string
}

func (cc *KnownCharts) Load() error {
	chCfg, err := os.ReadFile("charts.yaml")
	if err != nil {
		return err
	}

	err = yaml.Unmarshal(chCfg, cc)
	if err != nil {
		return err
	}

	cc.ByName = map[string]Chart{}
	for _, ch := range cc.Charts {
		cc.ByName[ch.Name] = ch
	}

	return nil
}
