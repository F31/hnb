#!/usr/bin/env bash
set -euo pipefail

node="${1:-hnb-airgap-control-plane}"
if ! docker inspect "$node" >/dev/null 2>&1; then
  echo "kind node container not found: $node" >&2
  exit 2
fi

docker exec "$node" sh -c '
set -e
iptables -C OUTPUT -o lo -j ACCEPT 2>/dev/null || iptables -A OUTPUT -o lo -j ACCEPT
iptables -C OUTPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT 2>/dev/null || iptables -A OUTPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
for cidr in 172.20.0.0/16 10.244.0.0/16 10.96.0.0/12; do
  iptables -C OUTPUT -d "$cidr" -j ACCEPT 2>/dev/null || iptables -A OUTPUT -d "$cidr" -j ACCEPT
done
iptables -C OUTPUT -j DROP 2>/dev/null || iptables -A OUTPUT -j DROP
iptables -C FORWARD -s 10.244.0.0/16 -d 10.244.0.0/16 -j ACCEPT 2>/dev/null || iptables -A FORWARD -s 10.244.0.0/16 -d 10.244.0.0/16 -j ACCEPT
iptables -C FORWARD -s 10.244.0.0/16 -d 172.20.0.0/16 -j ACCEPT 2>/dev/null || iptables -A FORWARD -s 10.244.0.0/16 -d 172.20.0.0/16 -j ACCEPT
iptables -C FORWARD -s 10.244.0.0/16 -d 10.96.0.0/12 -j ACCEPT 2>/dev/null || iptables -A FORWARD -s 10.244.0.0/16 -d 10.96.0.0/12 -j ACCEPT
iptables -C FORWARD -s 10.244.0.0/16 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT 2>/dev/null || iptables -A FORWARD -s 10.244.0.0/16 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
iptables -C FORWARD -s 10.244.0.0/16 -j DROP 2>/dev/null || iptables -A FORWARD -s 10.244.0.0/16 -j DROP
iptables -S OUTPUT
iptables -S FORWARD | tail -8
env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY curl -sS -o /dev/null -w "public_ip:%{http_code}\n" --max-time 5 -k https://1.1.1.1 || echo public_ip:blocked
env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY curl -sS -o /dev/null -w "internal_harbor:%{http_code}\n" --max-time 5 -k https://172.20.0.3:8443/
'
