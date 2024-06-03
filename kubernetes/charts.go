package kubernetes

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/codeclysm/extract/v3"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"gopkg.in/yaml.v2"
	"helm.sh/helm/v3/pkg/chart/loader"
)

var gitlabUrl = utils.GetEnv("GITLAB_URL", "https://gitlab.wikimedia.org")
var projectPathRegex = regexp.MustCompile(gitlabUrl + `/(.+)`)

var chartsLocation = utils.GetEnv("CHARTS_LOCATION", "/tmp/catalyst/charts")
var chartsFileMode = os.FileMode(0755)

type KnownCharts struct {
	Charts []Chart
	// Chart name -> Chart
	ByName map[string]*Chart
}

type Chart struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	GitRepo     string `yaml:"gitRepo" json:"gitRepo"`
	Directory   string `json:"directory"`
}

type ChartDetails struct {
	Chart
	DefaultValues map[string]interface{} `json:"defaultValues"`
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

	cc.ByName = map[string]*Chart{}
	for _, ch := range cc.Charts {
		cc.ByName[ch.Name] = &ch
	}

	err = os.MkdirAll(chartsLocation, chartsFileMode)
	if err != nil {
		return err
	}

	return nil
}

func (chart *Chart) GetDetails() (*ChartDetails, error) {
	chartPath, err := chart.Download()
	if err != nil {
		return nil, err
	}

	chrt, err := loader.Load(chartPath)
	if err != nil {
		return nil, err
	}

	chartDetails := &ChartDetails{
		Chart:         *chart,
		DefaultValues: chrt.Values,
	}
	return chartDetails, nil
}

func (chart *Chart) Download() (string, error) {
	chartDir, err := selectChartDir()
	if err != nil {
		return "", err
	}

	matches := projectPathRegex.FindStringSubmatch(chart.GitRepo)
	if len(matches) < 2 {
		return "", fmt.Errorf(
			"could not parse the repo URL for chart '%s'. Check the chart configuration",
			chart.Name,
		)
	}

	projectPath := url.QueryEscape(matches[1])
	trimmedRemoteDir := strings.TrimSpace(chart.Directory)
	chartQuery :=
		fmt.Sprintf(
			"%s/api/v4/projects/%s/repository/archive.tar.gz?path=%s",
			gitlabUrl,
			projectPath,
			trimmedRemoteDir,
		)
	resp, err := http.Get(chartQuery)
	if err != nil {
		return "", err
	}

	err = chart.extract(&resp.Body, chartDir)
	if err != nil {
		return "", err
	}

	// Remote chart dir and chart name may be different. In that case, rename the extracted chart
	// so it's accessible under the chart name
	if trimmedRemoteDir != chart.Name {
		err = chart.renameChartDir(chartDir, trimmedRemoteDir)
		if err != nil {
			return "", err
		}
	}

	return filepath.Join(chartDir, chart.Name), nil
}

func selectChartDir() (string, error) {
	chartDir := chartsLocation

	// Local charts are useful during development
	useLocalCharts := utils.GetEnv("USE_LOCAL_CHARTS", "false")
	if skipDownload, _ := strconv.ParseBool(useLocalCharts); !skipDownload {
		//NOTE: We always download the chart to make sure we have the latest version. Retrieved chart
		//tarballs should be tiny (just a few KB) so this shouldn't be a problem. In the future we might
		//still want to improve the approach, possibly a quick scrape of the remote Chart.yaml to compare
		//`version` and `appVersion`.
		//Even better, we could consider deploying our own chart repository. Among other possibilities
		//for a chart repo, we have:
		// * GitLab Pages: https://docs.gitlab.com/ee/user/project/pages/. Although it's possible it's
		//disabled in our GitLab instance, I haven't tried
		// * GitLab package registry: https://gitlab.wikimedia.org/help/user/packages/helm_repository/index.md
		// In beta, not reliable
		chartDir, err := os.MkdirTemp(chartsLocation, "remoteChart")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(chartDir)
	}

	return chartDir, nil
}

func (chart *Chart) extract(chartArchive *io.ReadCloser, dst string) error {
	// Removes one level of nesting from the tarball
	var unwrapChart = func(path string) string {
		pathParts := strings.Split(path, "/")
		pathParts = pathParts[1:]
		return strings.Join(pathParts, "/")
	}

	extractor := extract.Extractor{
		FS: fs{},
	}
	err := extractor.Gz(context.TODO(), *chartArchive, dst, unwrapChart)
	if err != nil {
		return fmt.Errorf(
			"failed to extract chart '%s' due to: '%w'. Is the chart config correct?",
			chart.Name,
			err,
		)
	}

	return nil
}

// Make sure the chart can be found under `chart.Name` in the temp chart dir
func (chart *Chart) renameChartDir(chartDir string, remoteDir string) error {
	// `remoteDir` can be blank if the chart is at the root of the remote repo. In that case we
	// would be trying to rename a directory into a subdir of itself, which would cause `os.Rename`
	// to break. We do the renaming a bit more complex to cover all the cases

	chartDirPath := strings.Split(chartDir, "/")
	chartDirName := chartDirPath[len(chartDirPath)-1]

	src := filepath.Join(chartDir, remoteDir)
	dst := filepath.Join("/tmp", chartDirName)
	err := os.Rename(src, dst)
	if err != nil {
		return err
	}

	err = os.MkdirAll(chartDir, chartsFileMode)
	if err != nil {
		return err
	}
	src = dst
	dst = filepath.Join(chartDir, chart.Name)
	err = os.Rename(src, dst)
	if err != nil {
		return err
	}

	return nil
}

type fs struct{}

func (f fs) Link(oldname, newname string) error {
	return os.Link(oldname, newname)
}

func (f fs) MkdirAll(path string, _ os.FileMode) error {
	return os.MkdirAll(path, chartsFileMode)
}

func (f fs) Symlink(oldname, newname string) error {
	return os.Symlink(oldname, newname)
}

func (f fs) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}
