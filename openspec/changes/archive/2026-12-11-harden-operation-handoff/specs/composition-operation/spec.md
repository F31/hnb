## ADDED Requirements

### Requirement: [OP-013] 目标侧 fencing 能力分级与接管准入

平台 SHALL 将目标侧 fencing 能力分为三级，并按等级限定允许的交接动作：

| 等级 | 目标侧保障 | 允许的交接动作 |
|---|---|---|
| `Enforced` | 每次实际副作用在目标端或存储端校验有效 epoch/token，旧 token 已失效且无法绕过 | 按认证范围自动迁移 |
| `Revocable` | 可撤销旧写权限，且能确认撤权传播与在途写收敛，读回后才激活新 Owner | 仅受控串行迁移 |
| `SingleOwner` | 无可靠的目标侧 fencing 或撤权能力 | 仅 Observe/Govern，或固定单 Owner 的受限 Manage；禁止自动接管与并发迁移 |

等级 SHALL 由目标侧实测验证得出，SHALL NOT 采信 Provider 自报。未经实测验证的目标 SHALL 按 `SingleOwner` 处理（fail-closed），并在目标注册信息中标注 `FENCING_LEVEL_UNVERIFIED`。

下列任一证据 SHALL NOT 被视为足以证明旧写者已无法写入：中心侧 CAS、Kubernetes `resourceVersion`、Server-Side Apply、仅持有 Lease。

迁移过程中失去目标联络时，平台 SHALL NOT 激活第二个写者，SHALL 保持 `Unknown` 并转入人工确认。配额与资源额度 SHALL 仅在权威来源确认无残留后释放。

本要求与 `OP-008` 的分工：`OP-008` 约束 HNB 内部 Step Lease 的 fencing generation 单调性；本要求约束目标侧跨系统所有权写者的接管准入。

**Traceability:** PROV-011, OP-008, HNB53-R04, HNB521-03

#### Scenario: 未验证等级按 SingleOwner 处理

- **GIVEN** 一个新接入的目标仅声明 `fencing: Enforced`，但未提供任何实测证据
- **WHEN** 请求对该目标上的存量对象执行自动接管
- **THEN** 平台按 `SingleOwner` 处理并拒绝自动接管，返回 `OWNER_FENCING_UNSUPPORTED`
- **AND** 在目标注册信息中标注 `FENCING_LEVEL_UNVERIFIED`

#### Scenario: Revocable 等级只允许串行迁移

- **GIVEN** 一个目标的 fencing 等级经实测为 `Revocable`
- **WHEN** 同时对两个命名空间发起 Owner 迁移
- **THEN** 平台将其串行化，第二个迁移在前一个撤权确认与读回完成前不得开始
- **AND** 不得并发激活两个新 Owner

#### Scenario: 仅持有 Lease 不足以作为接管证据

- **GIVEN** 旧写者仅在中心侧持有未过期的 Lease
- **WHEN** 请求以该 Lease 为据执行目标侧接管
- **THEN** 平台拒绝将该 Lease 作为 fencing 证据
- **AND** 要求提供目标侧 epoch 校验或撤权传播确认

#### Scenario: 迁移失联不激活第二写者

- **GIVEN** 一个 `Enforced` 目标的迁移已派发，随后网络分区
- **WHEN** 平台无法确认旧 epoch 是否仍可写入
- **THEN** 新 Owner 不被激活，状态保持 `Unknown` 并转人工
- **AND** 不释放原 Owner 的配额与额度

#### Scenario: 无残留确认后才释放配额

- **GIVEN** 一个对象已从目标侧删除，但权威来源尚未确认残留清理
- **WHEN** 平台处理配额释放
- **THEN** 配额保持占用直至权威来源确认无残留
- **AND** 不得因删除请求返回成功即释放配额

### Requirement: [OP-014] 同步强交接的成功条件与超时语义

平台 SHALL 支持同步强交接，用于 Owner 迁移、设备重配置等显式关键动作。同步属性 SHALL 在 Operation 创建时显式标注，SHALL NOT 由平台按启发式推断。

同步强交接的 Operation SHALL 仅在收到目标侧指定的持久确认（目标侧以 CAS 确认 `owner` 与 `ownerEpoch`）后才置为 `Succeeded`。未收到该确认前，Operation SHALL NOT 报告为 `Succeeded`。

超时 SHALL 将状态标记为 `pending`、`degraded` 或 `unknown` 并进入对账，SHALL NOT 推断为失败，SHALL NOT 释放资源或配额。重试 SHALL 复用同一 `objectUID` 与 `generation`，SHALL NOT 因超时重试而新建第二个对象。重复的目标侧确认 SHALL 幂等，SHALL NOT 产生第二次副作用。

本要求与 `OP-010` 的分工：`OP-010` 定义三维状态的含义与可见性；本要求定义同步路径下"何时算完成"。

**Traceability:** OP-010, OP-012, HNB521-03, HNB53-R04

#### Scenario: 未收到目标持久确认不得报告成功

- **GIVEN** 一次 Owner 迁移的同步 Operation 已派发，目标侧返回传输层成功但未返回 CAS 确认
- **WHEN** 查询该 Operation
- **THEN** 状态不为 `Succeeded`，保持 `Dispatched` 或 `pending`
- **AND** 不得以传输层成功作为完成依据

#### Scenario: 超时转未知而不判定失败

- **GIVEN** 一次设备重配置的同步交接在约定时限内未收到确认
- **WHEN** 超时发生
- **THEN** 状态标记为 `unknown` 并进入对账队列
- **AND** 不释放设备配额，不宣称失败

#### Scenario: 超时重试不新建第二个对象

- **GIVEN** 一次同步交接超时后触发重试
- **WHEN** 重试请求发出
- **THEN** 复用原 `objectUID` 与 `generation`
- **AND** 目标侧不产生第二个对象

#### Scenario: 重复确认幂等

- **GIVEN** 目标侧对同一次交接发送了两次相同的 CAS 确认
- **WHEN** 平台处理第二次确认
- **THEN** 结果与第一次一致，不产生额外副作用
- **AND** 审计记录中第二次确认标注为重复
