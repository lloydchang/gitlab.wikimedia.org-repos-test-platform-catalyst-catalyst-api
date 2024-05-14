package kubernetes

import (
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/utils"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/cli"
	"helm.sh/helm/v3/pkg/release"
)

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
		// The helm client can become quite verbose, disable logging for now
		func(format string, v ...interface{}) {},
	)
	utils.HandleError(err)

	helmClient.knownCharts = knownCharts

	return helmClient
}

func (hc *HelmClient) GetRelease(relName string, getResourceInfo bool) (*release.Release, error) {
	statusClient := action.NewStatus(hc.actionConfig)
	statusClient.ShowResources = getResourceInfo
	rel, err := statusClient.Run(relName)
	if err != nil {
		return nil, err
	}
	return rel, nil
}

func (hc *HelmClient) DeployChart(env *model.Environment) error {
	var err error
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
		chartDir, err = os.MkdirTemp(chartsLocation, "remoteChart")
		if err != nil {
			return err
		}
		defer os.RemoveAll(chartDir)

		chart := hc.knownCharts.ByName[env.ChartName]
		err = chart.Download(chartDir)
		if err != nil {
			return err
		}

		log.Printf("Downloaded latest version of chart '%s'", env.ChartName)
	}

	chrt, err := loader.Load(filepath.Join(chartDir, env.ChartName))
	if err != nil {
		return err
	}

	// Apply overrides from environment to the chart values
	if len(env.ValuesAsObject.ObjImpl) > 0 {
		chartValues := model.Object{
			ObjImpl: chrt.Values,
			Err:     nil,
		}
		chartValues.DeepMerge(env.ValuesAsObject)
	}

	if hc.releaseExists(env.ReleaseName) {
		//TODO: If the release is in an inconsistent state ("pending-install", etc), we need to recover
		client := action.NewUpgrade(hc.actionConfig)
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(env.ReleaseName, chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Updated release "%s" for chart "%s"`, rel.Name, env.ChartName)
	} else {
		client := action.NewInstall(hc.actionConfig)
		client.ReleaseName = env.ReleaseName
		client.Namespace = hc.settings.Namespace()
		rel, err := client.Run(chrt, chrt.Values)
		if err != nil {
			return err
		}
		log.Printf(`Created release "%s" for chart "%s"`, rel.Name, env.ChartName)
	}

	return nil
}

func (hc *HelmClient) DeleteRelease(relName string, getResourceInfo bool) (*release.UninstallReleaseResponse, error) {
	_, err := hc.GetRelease(relName, true)
	if err != nil {
		return nil, err
	}
	uninstallClient := action.NewUninstall(hc.actionConfig)
	uninstallClient.KeepHistory = true
	uninstallRel, err := uninstallClient.Run(relName)
	if err != nil {
		return nil, err
	}
	return uninstallRel, nil
}

func (hc *HelmClient) releaseExists(relName string) bool {
	_, err := hc.GetRelease(relName, false)
	//TODO: Brittle, we should check the error
	return err == nil
}
