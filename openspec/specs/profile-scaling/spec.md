# profile-scaling

## Purpose
定义按需扩容契约：水平（组件副本/节点）、垂直（requests/limits）与存储扩容，及其护栏与观测基线；垂直扩容包含原地调整形态，须以实证判据区分"已生效"与"未生效"。

## Requirements

### Requirement: [PSCALE-001] 按需水平扩容
HNB SHALL 提供按需水平扩容：调整受管组件副本数或节点数；existing 路线 SHALL 只扩缩 `hnb-system` 内的受管工作负载，SHALL NOT 触碰外部 CNI 或集群 lifecycle owner。

**Traceability:** DPLY-006, PINST-005; profile-scaling

#### Scenario: 调整组件副本
- **GIVEN** 一个已交付的形态与目标组件
- **WHEN** 操作者执行 `hnbctl scale --component apiserver --replicas 3`
- **THEN** 计划或执行调整该组件副本并等待就绪
- **AND** 记录阶段与原因码

#### Scenario: 外部 owner 被保留
- **GIVEN** 安装在已有集群上的 HNB
- **WHEN** 在 existing 集群上扩容
- **THEN** 仅 `hnb-system` 受管对象变化
- **AND** 外部 CNI/集群 owner 不被修改，违反时拒绝

### Requirement: [PSCALE-002] 垂直与存储扩容
HNB SHALL 支持垂直扩容（requests/limits 变更并滚动重启）与存储扩容；存储扩容 SHALL 仅作用于启用了 `allowVolumeExpansion` 的 StorageClass，HNB SHALL NOT 缩小任何 PVC。

**Traceability:** DPLY-006; profile-scaling

#### Scenario: 允许存储扩容
- **GIVEN** 目标 PVC 所在 StorageClass 允许扩容
- **WHEN** 请求的新尺寸大于当前值
- **THEN** 变更被纳入计划并执行

#### Scenario: 拒绝缩容
- **GIVEN** 一个已存在的 PVC
- **WHEN** 请求的尺寸小于当前值
- **THEN** 系统拒绝并给出原因码 `STORAGE_SHRINK_REFUSED`
- **AND** 不修改 PVC

### Requirement: [PSCALE-003] 扩容护栏
HNB SHALL 在扩容前校验护栏：副本数 SHALL NOT 低于 HA quorum，SHALL NOT 超过单故障域共置上限，且存在未完成的迁移或升级时 SHALL NOT 扩容；违反任一护栏 SHALL 失败关闭。

**Traceability:** GOV-002; profile-upgrade

#### Scenario: 低于 quorum 被拒绝
- **GIVEN** 一个 HA 形态（独立故障域 ≥ 3）
- **WHEN** 请求将 HA 关键组件副本降到 quorum 以下
- **THEN** 系统拒绝并给出原因码 `SCALE_BELOW_QUORUM`

#### Scenario: 进行中的迁移阻止扩容
- **GIVEN** 存在未完成的迁移或升级运行
- **WHEN** 请求扩容
- **THEN** 扩容被拒绝并给出原因码 `SCALE_UPGRADE_IN_FLIGHT`
- **AND** 直到该运行到达终态

### Requirement: [PSCALE-004] 原地垂直调整的实证判据与回退

当目标与容器实际支持原地调整时，平台 SHALL 提供不重启容器的 CPU/内存 requests/limits 调整。支持性 SHALL 以实测协商结果为准，SHALL NOT 仅以 Kubernetes 版本号判定；判定 SHALL 至少覆盖特性门控状态、API 与调整子资源可用性、节点侧支持条件、容器运行时/CRI 支持，以及调整后**容器未重启的证据**（容器 ID 或启动时间未变）。

不支持或条件不满足时，平台 SHALL 回退到 `PSCALE-002` 的「改 requests/limits + 滚动重启」路径，并标注原因码 `INPLACE_UNSUPPORTED`；SHALL NOT 静默失败，SHALL NOT 在未取得不重启证据时宣称已原地生效。无法证明未重启 SHALL 记为 `unknown` 并回退，SHALL NOT 记为成功。缩减方向或特定资源维度不受支持时 SHALL 拒绝并给出原因码 `INPLACE_DECREASE_UNSUPPORTED`，SHALL NOT 先执行再报错。

调整 SHALL 经 Operation 执行（`KERNEL-002`），SHALL 受 `TENANT-011` 配额与 `PSCALE-003` 护栏约束，SHALL NOT 因「原地」而绕过配额校验或护栏。多容器工作负载的调整结果 SHALL 逐容器报告；混合结果 SHALL 记为部分成功并保留原因码 `INPLACE_NOT_PROVEN`，SHALL NOT 整批宣称成功。

**Traceability:** PSCALE-002, PSCALE-003, KERNEL-002, TENANT-010, TENANT-011, RT-003, HNB53-D10

#### Scenario: 版本满足但门控关闭
- **GIVEN** 目标 Kubernetes 版本高于文档记载的原地调整基线
- **WHEN** 该版本的特性门控处于关闭状态，或节点未上报支持
- **THEN** 平台回退到滚动重启路径并标注 `INPLACE_UNSUPPORTED`
- **AND** 平台不得以版本号推断能力可用而承诺不重启

#### Scenario: 实测支持并留下不重启证据
- **GIVEN** 协商结果为支持，且配额与护栏校验通过
- **WHEN** 平台经 Operation 调整某容器的 CPU requests
- **THEN** 平台记录调整前后的容器 ID 或启动时间作为未重启证据
- **AND** 只有该证据成立时才标记原地生效成功

#### Scenario: 接口报告成功但容器已重启
- **GIVEN** 调整接口返回成功
- **WHEN** 读回发现容器 ID 或启动时间已变化
- **THEN** 平台将该次调整判为未证明并记 `INPLACE_NOT_PROVEN`
- **AND** 不得据此在门户或审计中宣称原地调整成功

#### Scenario: 缩减方向不受支持
- **GIVEN** 目标运行时支持扩容但不支持内存缩减
- **WHEN** 用户请求降低内存 limit
- **THEN** 平台在预检阶段拒绝并给出 `INPLACE_DECREASE_UNSUPPORTED`
- **AND** 不得先下发调整再以错误收场

#### Scenario: 原地调整不得绕过配额与护栏
- **GIVEN** 目标租户的配额已用满，或存在进行中的迁移
- **WHEN** 请求原地扩大 CPU/内存
- **THEN** 平台按 `TENANT-011` 与 `PSCALE-003` 拒绝
- **AND** 不得以「未新建 Pod、未重启」为由跳过配额或护栏校验

#### Scenario: 多容器混合结果
- **GIVEN** 一个含三个容器的工作负载，其中两个容器支持原地调整
- **WHEN** 平台执行一次调整
- **THEN** 平台逐容器报告结果，混合结果记为部分成功并保留 `INPLACE_NOT_PROVEN`
- **AND** 不得把整批标记为成功或整批回退而不说明差异
