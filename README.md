# API backend for the Catalyst project

https://gitlab.wikimedia.org/repos/qte/catalyst

## Local development 

### Development Kubernetes Cluster 

1. Copy kubeconfig:
    1. SSH onto k3s-dev: `ssh k3s-dev.catalyst-qte.eqiad1.wikimedia.cloud`
    2. Copy kubeconfig: `sudo cat /etc/rancher/k3s/k3s.yaml`
    3. Paste into `~/.kube/config` on your local computer.

2. Set up port-forwarding:
    1. `ssh -fL 6443:localhost:6443 k3s-dev.catalyst-qte.eqiad1.wikimedia.cloud -N`
    2. Test with `kubectl get nodes`. 

* Note: Port-forwarding will need to be re-ran after each machine restart. * 
