# 2026-11-15 G3 node detail and real Operation approval

## Scope

- Environment: cloud cluster `host-cluster` (`00000000-0000-4000-8000-00000000000a`)
- Node: `10-60-131-187` (control-plane, virtualized VPC host)
- Evidence level: functional / lab
- Production authorization: **false**
- Offline install certification: **false**

## Node detail

The BFF node list projection now exposes:

- `createdAt`;
- structured `cpuMillis` / `memoryBytes` from `runtime_target_nodes.capacity`;
- control-plane role fallback from node labels;
- OS/architecture fallback from node labels.

The Node detail page maps this Read Model without fixtures. Observed result for
`10-60-131-187`:

```text
status: running
role: control-plane
CPU: 2 cores (2000m)
memory: 3.72 GiB (3999055872 bytes)
OS: linux (node label fallback)
architecture: amd64
kubelet: v1.36.6
createdAt: 2026-11-12T23:53:49Z
```

Live Node enrichment now succeeds through the tunnel proxy fanout:

```text
management IP: 10.60.131.187
cluster IP:    10.60.131.187
OS:            Ubuntu 24.04 LTS
kernel:        6.8.0-138-generic
```

The proxy path was repaired by adding a tunnel-server `/proxy/{clusterID}`
endpoint and an apiserver fanout across the `tunnel-server-headless` endpoints;
the real Console verified the values above.

Still not implemented:

- disk and NIC inventory requires a host/node inventory source;
- live Pod tab uses the tunnel proxy; disk/NIC/monitoring tabs remain hidden until host metrics exist.

## Live node Pod tab

The Pod tab now loads from the real cluster through the tunnel proxy:

```text
GET /api/v1/proxy/{cluster}/api/v1/pods
  ?fieldSelector=spec.nodeName=10-60-131-187
result: HTTP 200, 43 pods
```

Real-backend Playwright `web/e2e/real-node-pods.spec.ts` verified against the
cloud cluster (2026-11-16):

- first page renders 10 rows and total count 43;
- name search returns the requested Pod;
- next-page navigation renders page 2;
- `查看 YAML` opens the Pod detail dialog with the selected Pod document.

The YAML dialog content is the Kubernetes API JSON document; JSON is valid
YAML. It is not a kubectl-style re-serialization.

## Real Operation approval

Submitted typed `ManageNode` intents through the real cloud BFF/platform-api.
Operations entered `pending_approval`; the real Console OperationDetail page
was used to approve them.

Cordon:

```text
operation: 6157d8b6-99d2-46cd-b0e3-8b84d8412c95
result: succeeded
node.unschedulable: true
```

Uncordon:

```text
operation: 1d2081ba-a07e-4183-beec-6b53f8741afd
result: succeeded
node.unschedulable: false (restored)
```

Real-backend Playwright:

```text
web/e2e/real-node-approval.spec.ts
1 passed per operation
```

The test logs in to the real Console, opens the OperationDetail route, clicks
`批准`, polls the real API, and verifies the terminal success state after reload.

A temporary least-privilege `kube-system/hnb-node-manager` kubeconfig
SecretReference was registered for this imported host-cluster target; the SA
token TTL remains 24h and must not be treated as a production credential.

## Rendering fixes verified

- Shell plugin routes are now injected into the router, so direct
  `/resource/operations/:id` navigation no longer resolves to 404.
- OperationDetail tolerates `allowedActions=null` after terminal success.
- OperationDetail status/type/target/intent labels use existing i18n keys.

## Limitations

- No real worker add/remove/replace or rolling upgrade was executed.
- No real OS/kubelet upgrade.
- No disk/NIC inventory; Pod inventory is live via proxy.
- No cross-zone or production HA evidence.
- The 3-node cluster remains a single failure domain.
