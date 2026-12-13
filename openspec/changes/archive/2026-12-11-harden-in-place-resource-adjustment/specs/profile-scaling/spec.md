## ADDED Requirements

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
