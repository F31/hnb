# 容量模型

`hnbctl capacity` 给出的是**规划估算**：它把渲染后的清单请求量加上系统预留与余量，和**运维声明的**节点容量比较。它不观测真实节点，也不构成安装授权。

- 实现：`cmd/hnbctl/internal/toolkit/capacity.go`
- 常量与理由码：[`capacity-model.yaml`](capacity-model.yaml)（`hnb.capacity-model/v1`）
- 报告格式：`capacity-report/v1`（JSON，stdout）

## 用法

```bash
# 1. 渲染清单（chart 默认值或你的 values）
helm template hnb deploy/charts/hnb -f my-values.yaml > /tmp/rendered.yaml

# 2. 声明节点（运维填写，不是采集）
cat > /tmp/nodes.yaml <<'EOF'
- name: cp-1
  failureDomain: az-a
  controlPlane: true
  cpuMilli: 16000
  memoryMi: 65536
  diskGi: 500
EOF

# 3. 规划
hnbctl capacity --profile LiteHA --manifest /tmp/rendered.yaml --nodes /tmp/nodes.yaml \
  --cache-source external --backup-source external
```

`--nodes` 用 `KnownFields(true)` 解析：**多写一个字段就报错**，避免拼错的键被静默忽略。退出码非 0 表示 `fitsDeclaredCapacity=false`，理由码在报告里。

## 公式

设某个 workload 每 Pod 请求为 `p`、副本数为 `r`：

```text
requests.cpu    = Σ (p.cpu    × r)
requests.memory = Σ (p.memory × r)
requests.disk   = Σ PVC 请求（按 Gi 向上取整）+ Σ volumeClaimTemplates 请求 × r

onNodeDisk = requests.disk
           + (cacheSource  == local ? 20Gi × 节点数 : 0)
           + (backupSource == local ? requests.disk : 0)

required.cpu    = ceil(requests.cpu    × multiplier / 100) + Σ reserve.cpu
required.memory = ceil(requests.memory × multiplier / 100) + Σ reserve.memory
required.disk   = ceil(onNodeDisk      × multiplier / 100) + Σ reserve.disk
```

`multiplier` 在 delivery 是 **130**、startup 是 **110**（报告中 `headroomPercent` 分别显示 30 / 10，同一个东西的两种写法）。单个 Pod 还必须能落在**某一台**节点减去该节点预留之后的空间里，否则报 `POD_EXCEEDS_SINGLE_NODE_CAPACITY`。

## 默认值

| 项 | delivery（默认） | startup |
| --- | --- | --- |
| 每节点系统预留 CPU | 1000m | 500m |
| 每节点系统预留内存 | 2048Mi | 1024Mi |
| 每节点系统预留磁盘 | 20Gi | 10Gi |
| 余量乘数 | 130% | 110% |
| 下载缓存 | 20Gi × 节点数 | 同 |

每节点可用 `reserveCpuMilli` / `reserveMemoryMi` / `reserveDiskGi` 覆盖，但必须小于该节点声明值。声明节点还必须**严格大于** 1000m CPU 与 2048Mi 内存、磁盘 ≥ 10Gi，上界均为 1e9。

`startup` 是给评估/起步主机用的瘦身规划（10% 余量 + 更小的预留），**永远不是生产认证**。

## 理由码

| 码 | 含义 |
| --- | --- |
| `POD_EXCEEDS_SINGLE_NODE_CAPACITY` | 单个 Pod 减去节点预留后放不进任何已声明节点 |
| `EXTERNAL_PVC_CAPACITY_UNVERIFIED` | Pod 挂载了清单里未定义的 PVC，容量未知 |
| `MINIMAL_OPTIONAL_PACK_ENABLED` | Minimal 渲染里出现了可选 Pack（edge/karmada/gslb provider） |
| `HA_FAILURE_DOMAINS_INSUFFICIENT` | 非 Minimal 档位的控制面故障域少于 3 个 |
| `HA_PROFILE_UNCERTIFIED` | 没有 HA 档位被认证；每个非 Minimal 规划都会带这条 |
| `DECLARED_CAPACITY_INSUFFICIENT` | 声明总量低于 required |
| `INSTALL_AUTHORIZATION_DENIED` | 提供了证据配置，但 EvidenceGate 拒绝 |
| `OFFLINE_MATERIAL_UNVERIFIED` | 证据通过，但未声明已校验离线物料 |
| `INSTALL_CAPACITY_BLOCKED` | 证据与物料都没问题，但容量放不下 |

注意 `HA_PROFILE_UNCERTIFIED` 是**刻意永远存在**的：仓库里没有任何 HA 档位完成认证，报告不应该在规划通过时暗示它已认证。理由码排序去重后输出。

## 安装授权不是容量结论

`installAuthorized` 只有在同时满足以下条件时才为 `true`：

1. 传入了 `--evidence` 且 `EvidenceGate` 无拒绝项（`Certified` 由实际门禁推导，不由调用方声明）；
2. `--material-verified` 显式声明离线闭包已校验；
3. 容量确实放得下（`reasons` 为空）。

只满足容量 → `INSTALL_CAPACITY_BLOCKED` 不会出现，但 `installAuthorized` 仍为 `false`；只满足证据 → 报 `DECLARED_CAPACITY_INSUFFICIENT`。**容量报告自己永远不能把安装变合法。**

## 模型不覆盖什么

- `DaemonSet`、`CronJob`、`List`：直接报错而不是当成 1 个 Pod 计入。带 DaemonSet 的渲染结果目前无法用这个模型规划。
- 可重启 init container（sidecar）：拒绝，因为调度语义不同。
- 真实节点状态、实际利用率、HPA/VPA：模型只看请求量，容量结论与运行时压力无关。
- 网络、IOPS、镜像拉取时间：不在模型内。下载缓存是固定 20Gi/节点 的预算，不按镜像清单推导。

## 与容量信封的关系

`scripts/capacity_envelope.py` 与 [`docs/acceptance/capacity-envelope-template.md`](acceptance/capacity-envelope-template.md) 处理的是**实测**信封（压测报告 + 证据），当前状态 **NOT PUBLISHED**。本模型回答"这套声明够不够放"，不回答"这套配置能扛多少 QPS"。两者不能互相替代。
