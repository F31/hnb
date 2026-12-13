# 统一底座、四档预设与能力组装

Change：`deliver-lightweight-platform-product-loop`。
Requirement：GOV-002、PREADY-002/003/007、PSHAPE-002、PUPG-006。

本文固定产品/实现映射和后续契约断言，不代表全部生命周期已经实现或认证。
部署组件和资源的事实源仍是 `deploy/charts/hnb/overlays` 与固定版本 manifest，
本文不复制组件清单或另建容量数字。

## 四档预设

| 产品名称 | 现有配置/锁标识 | 默认 overlay 叠加 | 定位 | 功能目录 |
|---|---|---|---|---|
| Minimal | `Minimal` | `minimal.yaml` | 演示/评估，默认单实例、不承诺 HA | 全部已发布能力，按实际条件选装 |
| Lite | `LiteHA` | Minimal + `lite-ha.yaml` | 最小生产的推荐拓扑与保障目标 | 同一目录 |
| Standard | `StandardHA` | Lite + `standard-ha.yaml` | 常用生产容量及维护余量 | 同一目录 |
| Pro | `Enterprise` | Standard + `enterprise.yaml` | 高级/企业场景的推荐组合和保障目标 | 同一目录，不强制全装 |

名称不是认证。当前真实 HA/容量证据仍见 `docs/acceptance/registry.yaml` 和两个依赖
change 的未完成演练；增加副本或 `controlPlaneDomains` 声明不构成已达生产目标。
Startup 是未认证的稀疏初始组合，不是第五档，也不能自动冒充完整 Minimal。
`Fused3` 是 LiteHA 的 3 台 control-plane+workload 融合拓扑变体，不是新的能力档位；
未完成独立 3 AZ、节点故障和资源竞争验收前，保持 blocked/candidate。

## 候选档位：ManagementFleet（未认证）

ManagementFleet 是「只跑管理面、业务集群作为导入 RuntimeTarget」的候选档位，
不是第五档生产预设。它的 backing 属于档位定义，不是部署者偏好：

- `infrastructure.postgresql.mode` 与 `infrastructure.nats.mode` 必须都是 `external`；
  hnbctl 结构校验会拒绝 bundled 或混合模式，chart 的 `profile-gate.yaml` 也会以
  `MANAGEMENT_FLEET_REQUIRES_EXTERNAL_BACKING` 拒绝非 external backing。
- `overlays/management-fleet.yaml` 关闭内置 `postgresql`、`nats`、`cluster-agent` 和
  `hnb-core-provider`；管理面组件保持 3 副本。
- 目标侧组件不是「默认关闭」而是**不可启用**：`profile-gate.yaml` 以
  `MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT` 拒绝在 ManagementFleet 中启用
  `cluster-agent`（集群内 agent）或 `hnb-core-provider`（network/gateway/storage
  provider 角色）。直接 `--set cluster-agent.enabled=true` 会让渲染失败，而不是
  悄悄把目标侧负载装进管理集群。
- 同一渲染测试还断言 fleet 里没有 DaemonSet，并保留
  `kubernetes-provider` / `runtime-target-lifecycle-provider`——业务集群以导入
  RuntimeTarget 的方式被管理，而不是靠本地 agent。
- `edge-provider`、`karmada-provider`、`gslb-controller` 属于可选管理侧 Pack，
  不是目标侧 agent/CNI；它们是否启用由 Pack 资质与证据决定，不由此门禁放行。
- 结构完整不等于可安装：`CurrentEvidence` 仍把 ManagementFleet 标为 blocked，
  `EvidenceGate` 要求真实外部 PG/NATS、多目标 fleet failover 与 no-workload-host
  证据（9.6）。渲染门禁只证明「清单里没有目标侧组件」，不能替代对已安装集群的
  实际扫描；在证据补齐前，安装路径只能生成候选计划，不能声称已认证。

## 侧档位：Nano/Edge（未认证）

Nano/Edge 不是「裁剪版 Minimal」，而是 Minimal **之下**的单节点边缘范围：
它保留本地业务链、认证/审计/策略执行和受管所需的 agent/身份组件，主动放弃
需要控制面去调度、观测或路由的能力。

- 组件（各 1 副本）：`apiserver`、`operation-worker`、`platform-api`、
  `tunnel-server`、`cluster-agent`、`rbac-syncer`、`kubernetes-provider`、
  `runtime-target-lifecycle-provider`，数据面为 bundled PostgreSQL/JetStream（1Gi）。
- 能力向量只声明 `core`、`tunnel`、`agent`、`rbac`、`runtime`、`kubernetes`；
  不声明 `portal`、`market`、`extension`、`plugins`、`routing`、`gateway`、
  `alerts`、`network-registry`、`cni`。
- 不支持的能力是**隐藏 + 拒绝**，不是默认关闭：`overlays/nano.yaml` 显式关闭它们，
  `profile-gate.yaml` 在有人 `--set` 启用时以 `NANO_UNSUPPORTED_COMPONENT` 失败；
  多副本触发 `NANO_SINGLE_REPLICA_ONLY`，非 bundled backing 或多控制面域触发
  `NANO_REQUIRES_BUNDLED_SINGLE_NODE` / `NANO_SINGLE_NODE_ONLY`。
- hnbctl 的结构校验同样要求 Nano 的 PostgreSQL/NATS 都是 `bundled`；能力向量在
  `ProfileShapeData` 中低于 Minimal（`LevelNano`），只允许单向升级到 Minimal，
  反向在 `SupersetOf` 中被拒。
- 未认证：`CurrentEvidence` 把 Nano 标为 blocked，缺边缘实装、离线/重连演练、
  从 Minimal 升级与资源预算证据（9.6）。渲染门禁只证明清单边界。

## 不同维度分别保存

| 维度 | 表达内容 | 不能替代什么 |
|---|---|---|
| `releaseVersion` / release lock | Core、Chart、组件与迁移的固定发布 | 不能代替已通过认证 |
| `profile` | 推荐拓扑、默认容量与保障预设 | 不能作为功能许可或可选组件白名单 |
| 组合/已选能力 | 模板、实际选择、能力版本和依赖闭包 | 不能由 profile 默认列表反推用户全部选择 |
| backing/资源绑定 | bundled、in-cluster-ha、external、PVC/外部引用 | 不能只改名称就迁移数据 |
| 权限与证据 | 谁可操作、哪些动作/组合已通过验证 | 目录可发现不意味着已授权或已就绪 |

T0/T1/T2/T3 定义交付基线、默认性、成熟度及认证条件，不是四档功能授权。
相同发布的相同组件版本共用实现、协议与摘要，允许角色/配置/拓扑差异。

## API / CLI / UI 共用的断言

1. 任一档位可以发现并申请安装全部已发布能力；权限、版本、资源、controller、
   目标/站点和 Conformance 不满足时返回具体缺口，不能仅回答“请先升级 Pro”。
2. 目录区分未安装、已安装、已启用、缺依赖、不兼容；未安装的业务菜单仍按
   UX-001 隐藏，权限与能力条件在服务端再次检查。
3. 加载能力不自动改档、不自动获得 HA/生产认证；Pro 也不隐式全装 Pack。
4. 增量规划使用受信配置、锁、run 和观测核对出的当前实际安装态。
   `target = target required baseline ∪ retained selections ∪ explicit additions`。
5. 普通升档保留已选能力、兼容覆写、已调高资源、身份和数据；组件版本由目标发布
   兼容求解，不能盲目保留旧二进制，也不能静默删能力、重置配置或更换存储。
6. 计划固定源状态摘要和目标锁。执行前漂移、未知能力、无兼容解、迁移/证据条件
   缺失时停止并解释，不覆盖并发用户变更。
7. 同档加能力、档位演进和软件 A→B 是三种请求；都不要求更换内核或重装平台。
   卸载/缩容/降级单独显式规划，数据默认保留。
8. 平滑表示原实例增量、保留配置数据、幂等续跑及业务验证；HA 路径优先滚动，
   单实例切换等明确维护窗口，不用未验证的“零停机”代替实际保障。

## 必须验证的矩阵

| 场景 | 预期 | 对应任务 |
|---|---|---|
| Minimal 与 Pro 加载同一组件版本 | 相同实现/摘要/契约，不同配置可见 | 6.10 |
| Minimal 加载已有可选能力 | 条件满足则允许，不更改档位或生产资格 | 6.2/6.10 |
| Lite 选择缺外部依赖的能力 | 返回依赖/容量/兼容缺口，不以 Pro 名义放行 | 6.2/6.10 |
| Minimal + 能力 X 升 Lite | X 和兼容覆写保留，补齐实际目标保障 | 5.3–5.6/7.9 |
| 同档 release A→B，X 没有兼容版本 | 规划阻断，不静默卸载 X | 5.4/5.6 |
| 升级计划后修改配置/选择 | 执行前拒绝失效计划 | 5.5/5.6 |
| 升级中断后续跑 | 不重复初始化身份/目标/资源，复验数据与业务 | 5.8/7.9 |

矩阵状态和证据按实际版本登记。当前 `profilespec.go` 的预设/向量与单调性检查可复用，
但完整实际安装态合成、能力版本求解及执行前漂移保护属于本 change 待实现任务，
不能仅凭已有预设 parity 测试将上表勾为通过。
