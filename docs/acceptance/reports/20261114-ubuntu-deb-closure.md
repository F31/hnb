# 2026-11-14 Ubuntu 24.04 offline .deb closure check

## Scope

Installed the candidate air-gap `.deb` set in a fresh `ubuntu:24.04` container
with **no network** and no host package cache. This tests package closure and
configure-time dependencies; it is not a full host install, kubeadm init,
kernel/runtime conformance or air-gap production certificate.

- Package directory: `/root/hnb-cloud/airgap-0.1.10/source`
- Packages: 117 `.deb` files
- Container: `ubuntu:24.04`
- Network: `--network none`
- Pre-existing image: `sha256:2198e4c6…`
- Result: `dpkg_exit:0`, `dpkg --audit` clean, 147 installed packages

Staged components installed at expected versions:

- kubeadm v1.36.6
- kubelet v1.36.6
- kubectl client v1.36.6
- containerd 2.2.1
- crictl v1.36.0
- conntrack v1.4.8
- socat 1.8.0.0
- ebtables 1.8.10
- ethtool 6.7
- iptables 1.8.10
- curl 8.5.0
- tar 1.35
- util-linux/mount 2.39.3
- OpenSSL 3.0.13
- GnuPG 2.4.4

Reproduction:

```bash
make production-deb-closure DEB_DIR=/root/hnb-cloud/airgap-0.1.10/source
```

The script is `scripts/production/verify-ubuntu-deb-closure.sh`.

## Limits

- Container is not a real Ubuntu 24.04 host: no systemd service start, kernel
  modules, kubeadm init/join, CRI runtime or node-level networking.
- Base container image already carried some packages; the check proves the
  staged set can be installed/configured offline, not that every byte came only
  from the bundle.
- No host systemd/containerd service start or Kubernetes node readiness validation.
- Not a restricted-network installer run, production lock, SBOM, CVE or
  conformance result.
