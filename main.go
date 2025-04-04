package main

import (
	"fmt"

	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/kubernetes"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/setup"
	"gitlab.wikimedia.org/repos/test-platform/catalyst/catalyst-api/utils"
)

var Singletons *setup.Singletons

func main() {
	Singletons = &setup.Singletons{}
	var helmClientProvider setup.BackendDepProvider = func(s *setup.Singletons) any {
		return kubernetes.NewHelmClient(kubernetes.NewHelmWrapper(), s.KnownCharts)
	}
	var kubernetesClientProvider setup.BackendDepProvider = func(_ *setup.Singletons) any {
		return kubernetes.NewKubernetesClient(kubernetes.NewKubeWrapper())
	}

	setup.WireUpCatalyst(
		Singletons,
		setup.BackendDependencies{
			Helm: helmClientProvider,
			K8s:  kubernetesClientProvider,
		},
	)

	port := utils.GetEnv("PORT", "8080")
	fmt.Println("catalyst-api server is running on port " + port)
	Singletons.Router.RunRouter("0.0.0.0:" + port)
}
