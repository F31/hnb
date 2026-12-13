## ADDED Requirements

### Requirement: [TENANT-011] 三级配额链与配额语义
平台 SHALL 提供租户→集群分配、工作空间配额与命名空间配额三级链，逐级校验且不可跳过：工作空间配额总和 SHALL NOT 超过所属租户在该集群的分配额度，命名空间配额 SHALL NOT 超过所属工作空间配额。

每个配额字段 SHALL 声明单位，SHALL NOT 依赖隐式约定。内部统一存储单位 SHALL 为：`CPU` 毫核（1000m = 1 核）、`Memory` MiB、`Storage` MiB、`GPU` 整卡数、`VGPU` 算力百分比 1–100、`VRAM` MiB。对外展示 MAY 换算为 GiB/TiB，但换算规则 SHALL 显式且可逆。

配额值 `0` SHALL 表示不限额（不参与上限校验），SHALL NOT 表示「不允许使用」。表达「不允许」SHALL 使用显式的禁用状态或独立字段，SHALL NOT 复用 `0`。若既有持久化数据的实际单位与上述不一致，迁移 SHALL 提供换算证据与 schema 版本标记；迁移完成前读取 SHALL 按已声明版本解释，SHALL NOT 静默按新单位解读旧数据。

配额变更 SHALL 经受治理管理动作执行并写入审计，SHALL NOT 由租户直接修改底层配额对象绕过校验。负值配额 SHALL 被拒绝。

**Traceability:** TENANT-005, TENANT-006, KERNEL-002, OP-003

#### Scenario: 工作空间总和超过租户额度
- **GIVEN** 租户在某集群的 CPU 分配为 64 核
- **WHEN** 将某工作空间配额调整为使全部工作空间总和达到 72 核
- **THEN** 平台拒绝该变更并说明超出的字段与数值
- **AND** 不产生部分生效的配额

#### Scenario: 命名空间超出工作空间配额
- **GIVEN** 一个工作空间的 GPU 配额为 8 卡
- **WHEN** 为其中一个命名空间申请 12 卡
- **THEN** 校验失败并拒绝
- **AND** 命名空间不被创建或不被授予该配额

#### Scenario: 零值表示不限额
- **GIVEN** 某租户未设置 Memory 配额（值为 0）
- **WHEN** 该租户提交一个内存请求较大的工作负载
- **THEN** 平台不因配额上限拒绝该请求
- **AND** 不得将 0 解读为「不允许使用内存」

#### Scenario: 未声明单位的写入被拒绝
- **GIVEN** 一个配额更新请求未携带单位或 schema 版本
- **WHEN** 提交该请求
- **THEN** 平台拒绝并返回缺失的单位声明
- **AND** 不得按默认单位静默写入

#### Scenario: 负值配额被拒绝
- **GIVEN** 一个租户分配请求中 `CPU` 为负数
- **WHEN** 提交该分配
- **THEN** 平台拒绝并返回字段级错误
- **AND** 不写入任何配额记录
