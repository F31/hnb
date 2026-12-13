## Purpose
定义能力包在平台侧的运行期契约：以 CapabilityPack / PackRelease / PackInstallation 三对象分离逻辑身份、不可变制品与目标侧安装实例，规定 Release 最小清单与不可变性、安装与升级前置预检、Disable 三阶段与数据保护、以及扩展故障的隔离边界。本 capability 不定义能力组装与依赖求解（`PACK-010~012`，属 Composer）、不定义 Provider 自身的 Manifest 与生命周期（`provider-conformance`）、也不定义投影的数据新鲜度语义（`read-model-contracts`）。

## ADDED Requirements

### Requirement: [PACK-001] 能力包三对象分离
平台 SHALL 将扩展分离为三个独立对象：CapabilityPack（逻辑身份与兼容契约，含稳定名称、Owner、`provides`/`requires` 契约范围）、PackRelease（某一不可变版本制品，以 OCI digest 唯一标识）、PackInstallation（某目标上的安装实例与期望状态，含目标 UID、版本、配置版本、启停意图、实际健康与投影状态）。

`PackInstallation` SHALL 分别记录 `installState`（制品与控制器是否就位）与 `enableState`（是否向租户开放），二者 SHALL NOT 合并为单一状态。已发布 Release 的启用 SHALL NOT 要求重启内核。

**Traceability:** KERNEL-023, PROV-001, PROV-003

#### Scenario: 同一 Release 在两个目标安装
- **GIVEN** 一个 `PackRelease`（digest 固定）需安装到集群 A 与集群 B
- **WHEN** 分别创建两个 `PackInstallation`
- **THEN** 两者引用同一不可变 Release，但各自持有独立的配置版本、启停意图与健康状态
- **AND** 集群 A 的升级不影响集群 B 的安装实例

#### Scenario: 已安装但未启用
- **GIVEN** 一个 `PackInstallation` 的 `installState=Installed`
- **WHEN** 其 `enableState=Disabled`
- **THEN** 制品与控制器已就位，但租户无法通过业务入口调用该能力
- **AND** 平台不得将「已安装」报告为「已启用」

### Requirement: [PACK-002] PackRelease 最小清单与不可变性
每个 PackRelease SHALL 声明：API/SPI 版本与内核兼容范围、`provides`/`requires` 契约、管理面与目标面权限、资源预算、迁移与回滚说明、健康检查项、签名、SBOM 与是否提供离线制品。Release SHALL 以不可变 digest 标识，已发布 Release 的制品内容 SHALL NOT 被修改。

缺少签名或 SBOM 的 Release SHALL 被拒绝安装；签名验证失败 SHALL 拒绝且不得降级为警告。声明为不可回滚的迁移 SHALL 在安装前显式告知并要求确认。

**Traceability:** KERNEL-023, SEC-001, PROV-005

#### Scenario: 缺签名的 Release 被拒绝
- **GIVEN** 一个 PackRelease 未携带签名
- **WHEN** 提交安装
- **THEN** 安装被拒绝并返回缺失项
- **AND** 不得以「内部可信」为由跳过

#### Scenario: 不可回滚迁移需显式确认
- **GIVEN** 一个 Release 声明其迁移不可回滚
- **WHEN** 请求升级
- **THEN** 平台展示不可回滚影响并要求显式确认
- **AND** 未确认前不得执行升级

### Requirement: [PACK-004] 安装与升级前置预检
平台 SHALL 在安装与升级前执行依赖求解、契约兼容性、权限风险与目标容量预检；预检失败 SHALL NOT 产生任何半启用状态，SHALL NOT 留下部分 `PackInstallation` 记录。

预检 SHALL 校验 Release 声明的 `kernelCompatibility` 与实际内核版本；不兼容 SHALL 拒绝并返回 `PACK_KERNEL_INCOMPATIBLE`。依赖未满足 SHALL 返回 `PACK_DEPENDENCY_UNSATISFIED`。

**Traceability:** PACK-001, PACK-002, PROV-005

#### Scenario: 依赖缺失时不留半启用状态
- **GIVEN** 一个 Pack 依赖 `runtime-target.v1` 但目标未提供
- **WHEN** 提交安装
- **THEN** 预检失败并返回 `PACK_DEPENDENCY_UNSATISFIED`
- **AND** 不创建 PackInstallation 记录，不部署任何控制器

#### Scenario: 内核版本不兼容
- **GIVEN** 一个 Release 声明 `kernelCompatibility: ">=5.1 <6.0"`
- **WHEN** 在 5.0 内核上安装
- **THEN** 拒绝并返回 `PACK_KERNEL_INCOMPATIBLE`
- **AND** 不执行任何迁移

### Requirement: [PACK-005] Disable 三阶段与数据保护
Disable SHALL 区分三个阶段：停止接纳新请求与新准入、停止控制器、以及（仅 Uninstall 时）卸载制品。Disable SHALL NOT 默认驱逐运行中业务负载，SHALL NOT 删除业务数据或 CRD。

Uninstall SHALL 检查残留 CR、finalizer、Webhook、CRD、数据与第三方 Owner，并在存在依赖时拒绝或要求显式强制。Disable 是可逆操作，Uninstall 不保证可逆，二者 SHALL NOT 使用同一措辞对外呈现。

**Traceability:** PROV-009, PACK-001

#### Scenario: Disable 不驱逐运行中负载
- **GIVEN** 一个 Pack 已启用且其上运行着业务工作负载
- **WHEN** 执行 Disable
- **THEN** 新请求与新准入被停止，控制器按声明策略退出
- **AND** 既有工作负载继续运行，业务数据未被删除

#### Scenario: Uninstall 遇残留依赖
- **GIVEN** 一个 Pack 仍存在残留 CR 或 finalizer
- **WHEN** 请求 Uninstall
- **THEN** 平台拒绝或要求显式强制并列出残留项
- **AND** 不得以删除 Deployment 作为卸载完成

### Requirement: [PACK-006] 扩展故障隔离与内核不受影响
任一扩展的故障、崩溃或投影落后 SHALL 被隔离在该扩展范围内，SHALL NOT 导致身份认证、授权判定、审计写入、Operation 提交与其他无关 Pack 失效。

扩展处于 Degrade 或断连状态时，平台 SHALL 在健康与投影状态中明确呈现，SHALL NOT 将缓存状态呈现为实时健康。

**Traceability:** KERNEL-023, PROV-002, SEC-001

#### Scenario: 扩展崩溃不影响审计
- **GIVEN** 全部 AI 与观测类扩展同时不可用
- **WHEN** 执行一次受治理管理动作
- **THEN** 审计记录仍完整写入
- **AND** 授权判定不依赖任何已故障扩展

#### Scenario: 扩展断连时诚实降级
- **GIVEN** 某 Provider 与中心断连
- **WHEN** 查询其投影状态
- **THEN** 平台返回 Degraded 或 Unknown 并标注数据时效
- **AND** 不得继续返回「健康」
