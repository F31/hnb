#!/usr/bin/env bash
set -euo pipefail

pkg_dir="${1:-}"
if [[ -z "$pkg_dir" || ! -d "$pkg_dir" ]]; then
  echo "usage: $0 <directory containing *.deb> [ubuntu:24.04]" >&2
  exit 2
fi
image="${2:-ubuntu:24.04}"
abs_dir="$(cd "$pkg_dir" && pwd)"
deb_count="$(find "$abs_dir" -maxdepth 1 -type f -name '*.deb' | wc -l | tr -d ' ')"
if [[ "$deb_count" -eq 0 ]]; then
  echo "no .deb packages found in $abs_dir" >&2
  exit 2
fi
command -v docker >/dev/null || { echo "docker is required" >&2; exit 2; }
docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image" >/dev/null

echo "ubuntu_deb_closure image=$image packages=$deb_count network=none"
docker run --rm --network none --privileged -v "$abs_dir:/pkg:ro" "$image" bash -c '
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
printf "#!/bin/sh\nexit 101\n" > /usr/sbin/policy-rc.d
chmod +x /usr/sbin/policy-rc.d
dpkg -i /pkg/*.deb >/tmp/dpkg.log 2>&1 || {
  echo "dpkg failed; last log lines:" >&2
  tail -80 /tmp/dpkg.log >&2
  exit 1
}
dpkg --audit
for cmd in "kubeadm version -o short" "kubelet --version" "containerd --version" "crictl --version" "conntrack --version" "socat -V" "ebtables --version" "ethtool --version" "iptables --version" "curl --version" "tar --version" "mount --version" "openssl version" "gpg --version"; do
  sh -c "$cmd" >/dev/null 2>&1 || { echo "missing command: $cmd" >&2; exit 1; }
done
echo "dpkg_exit:0 installed_packages:$(dpkg-query -W -f="\${Package}\n" | wc -l | tr -d " ")"
'
