package kubernetes

import (
	"context"
	"fmt"
	"github.com/codeclysm/extract/v3"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/release"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"regexp"
	"strconv"
	"strings"
)

var gitlabUrl = utils.GetEnv("GITLAB_URL", "https://gitlab.wikimedia.org")
var projectPathRegex = regexp.MustCompile(gitlabUrl + `/(.+)`)

//TODO: Charts should be stored in persistent storage: local volume or similar
var chartsLocation = utils.GetEnv("CHARTS_LOCATION", "/tmp/catalyst/charts")
var chartsFilemode = os.FileMode(0755)

type HelmClient struct {
	settings     *cli.EnvSettings
	actionConfig *action.Configuration
	knownCharts  KnownCharts
}

func NewHelmClient(knownCharts KnownCharts) *HelmClient {
	helmClient := new(HelmClient)

	helmClient.settings = cli.New()
	usr, _ := user.Current()
	helmClient.settings.KubeConfig = utils.GetEnv("K8S_CONFIG_PATH", usr.HomeDir+"/.kube/config")
	//TODO: `default` is temporary
	helmClient.settings.SetNamespace("default")

	helmClient.actionConfig = new(action.Configuration)
	err := helmClient.actionConfig.Init(
		helmClient.settings.RESTClientGetter(),
		helmClient.settings.Namespace(),
		os.Getenv("HELM_DRIVER"),
		log.Printf,
	)
	utils.HandleError(err)

	helmClient.knownCharts = knownCharts

	return helmClient
}

func (hc *HelmClient) DeployChart(env *model.Environment) error {
	chartName := env.ChartName

	// Local charts are useful during development
	useLocalCharts := utils.GetEnv("USE_LOCAL_CHARTS", "false")
	if skipDownload, _ := strconv.ParseBool(useLocalCharts); !skipDownload {
		err := hc.downloadChart(chartName)
		if err != nil {
			return err
		}
		log.Printf("Downloaded latest version of chart '%s'", chartName)
	}

	chrt, err := loader.Load(chartsLocation + "/" + chartName)
	if err != nil {
		return err
	}

	maps.Copy(chrt.Values, env.ValuesAsObject.ObjImpl)

	if hc.releaseExists(env.Name) {
		client := action.NewUpgrade(hc.actionConfig)
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(env.Name, chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Updated release "%s" for chart "%s"`, rel.Name, chartName)
	} else {
		client := action.NewInstall(hc.actionConfig)
		client.ReleaseName = env.Name
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Created release "%s" for chart "%s"`, rel.Name, chartName)
	}

	return nil
}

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
func (hc *HelmClient) downloadChart(chartName string) error {
	chartConfig := hc.knownCharts.ByName[chartName]
	matches := projectPathRegex.FindStringSubmatch(chartConfig.GitRepo)
	if len(matches) < 2 {
		return fmt.Errorf("could not parse the repo URL for chart '%s'. Check the chart configuration", chartName)
	}

	projectPath := url.QueryEscape(matches[1])
	chartQuery :=
		fmt.Sprintf(
			"%s/api/v4/projects/%s/repository/archive.tar.gz?path=%s",
			gitlabUrl,
			projectPath,
			strings.TrimSpace(chartConfig.Directory),
		)
	resp, err := http.Get(chartQuery)
	if err != nil {
		return err
	}

	return extractChart(chartConfig, &resp.Body)
}

func extractChart(chartConfig Chart, chartArchive *io.ReadCloser) error {
	chartDir := chartsLocation + "/" + chartConfig.Name
	err := os.RemoveAll(chartDir)
	if err != nil {
		return err
	}
	err = os.MkdirAll(chartDir, chartsFilemode)
	if err != nil {
		return err
	}

	// Removes one level of nesting from the tarball. Note the `path` doesn't include the remote
	// chart dir (if present), so this method cannot be used to strip the remote dir from the tarball
	var unwrapChart = func(path string) string {
		pathParts := strings.Split(path, "/")
		pathParts = pathParts[1:]
		return strings.Join(pathParts, "/")
	}

	extractor := extract.Extractor{
		FS: fs{},
	}
	dst := chartsLocation
	chartRemoteDir := strings.TrimSpace(chartConfig.Directory)
	if chartRemoteDir == "" {
		// In this case the chart will be at the root and can be moved directly into the destination
		dst = chartDir
	}
	err = extractor.Gz(context.TODO(), *chartArchive, dst, unwrapChart)
	if err != nil {
		return fmt.Errorf(
			"failed to extract chart '%s' due to: '%w'. Is the chart config correct?",
			chartConfig.Name,
			err,
		)
	}

	// If present, remote chart dir and chart name may be different
	if chartRemoteDir != "" && chartRemoteDir != chartConfig.Name {
		err = os.Rename(chartsLocation+"/"+chartRemoteDir, chartDir)
		if err != nil {
			return err
		}
	}

	return nil
}

func (hc *HelmClient) releaseExists(relName string) bool {
	_, err := hc.getRelease(relName)
	//TODO: Brittle, we should check the error
	return err == nil
}

func (hc *HelmClient) getRelease(relName string) (*release.Release, error) {
	getClient := action.NewGet(hc.actionConfig)
	rel, err := getClient.Run(relName)
	if err != nil {
		return nil, err
	}
	return rel, nil
}

type fs struct{}

func (f fs) Link(oldname, newname string) error {
	return os.Link(oldname, newname)
}

func (f fs) MkdirAll(path string, _ os.FileMode) error {
	return os.MkdirAll(path, chartsFilemode)
}

func (f fs) Symlink(oldname, newname string) error {
	return os.Symlink(oldname, newname)
}

func (f fs) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}
