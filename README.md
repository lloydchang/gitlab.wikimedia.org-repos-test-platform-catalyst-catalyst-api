# API backend for the Catalyst project

https://gitlab.wikimedia.org/repos/test-platform/catalyst

## Local development 

### Development Kubernetes Cluster 

1. Copy kubeconfig:
    1. SSH onto k3s-dev: `ssh k3s-dev.catalyst-qte.eqiad1.wikimedia.cloud`
    2. Copy kubeconfig: `sudo cat /etc/rancher/k3s/k3s.yaml`
    3. Paste into `~/.kube/config` on your local computer.

2. Set up port-forwarding:
    1. `ssh -fL 6443:localhost:6443 k3s-dev.catalyst-qte.eqiad1.wikimedia.cloud -N`
    2. Test with `kubectl get nodes`. 

*Note: Port-forwarding will need to be re-run after each machine restart.*

## Catalyst design diagram

The following diagram shows the three layers Catalyst is structured around:

![alt arch](docs/Catalyst.png "Catalyst")

## BDD tests

The `bdd` directory contains suites of functional BDD tests. These tests run against Catalyst's
REST API and verify the different use cases/workflows for a client of the API, treating Catalyst as
a black box.

Backend dependencies (e.g. Kubernetes) are mocked, with the exception of DB persistence which needs
to be provided externally to the test code. Generated mocks can be recreated with `make mocks`.

The testing framework used is [Ginkgo](https://github.com/onsi/ginkgo), supplemented by matcher library
[Gomega](https://github.com/onsi/gomega) and mocking library [gomock](https://github.com/uber-go/mock).

### Running the tests

The project's `Makefile` provides a target to run all the BDD tests. It will provision a local MariaDB
instance and inject the test code with the necessary configuration to connect to it. You can run
this target using command: `make bdd`.

It is also possible to start the MariDB instance directly with: `make db`. This can be useful to
quickly get a DB for local development for example.

If you want to clean up the DB, you can do that with: `make db-clean` or simply: `make clean`.