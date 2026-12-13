# Design: define-minimal-pack-provider-contract

## 1. 上下文

C01 把 `KERNEL-002` 放宽为四类路径后，平台获得了"允许控制器持续协调"的能力，但同时失去了一条隐含的强约束——此前所有写入都必须经 Operation，因此"谁写的"天然唯一。放宽后，写入主体从 1 个变成 N 个，**归属判定必须由契约补上**。

同时，`KERNEL-023` 建立了内核负清单（GPU 设备插件、调度器、推理引擎、CSI 实现等不得进入内核）。负清单是"禁止"，但禁止之后这些东西仍要存在，必须以某种单元形态安装、升级、停用。仓库当前唯一的扩展登记处是 `deploy/component-units.yaml`：

```yaml
# 现状（扁平结构）
- id: ai-extension
  kind: optional-extension
  tier: T3
  helm: ...
```

这个结构只有"身份"和"部署方式"，没有"不可变版本""目标安装实例""启停意图""实际健康"的分离。用它承载 `KERNEL-023` 的负清单，会出现三个具体问题：

1. 同一能力包在不同目标上的版本无法独立记录（只有一份 helm 引用）；
2. "已安装但未启用"无法表达（`tier: T3` 是静态标签，不是运行态）；
3. 卸载无法区分"停止接纳新请求"与"删除 CRD/数据"——而这正是最危险的运维动作。

因此本 change 的三份契约不是"补充文档"，而是 C01 与 `KERNEL-023` 的**运行支撑**。

## 2. 目标与非目标

**目标**

1. 定义"谁拥有哪个字段"的可判定标准，使 `KERNEL-002` 的"未注册即旁路"可执行。
2. 定义能力包的三个对象与生命周期，使 `KERNEL-023` 的负清单有落地载体。
3. 定义投影的最低工程约束，使"运行态不入 Operation"之后状态仍有唯一合法出口。

**非目标**

- 不实现任何 Provider、不写任何 Controller、不改 `component-units.yaml`。
- 不定义 Composer 求解算法（`PACK-010~012`）。
- 不定义混合运行形态（`PACK-003`）、资源预算与休眠对账（`PACK-007~009`）。
- 不定义交接状态机与 fencing 三档判定（`OP-010~013`）。本 change 只要求 Provider **声明**其 fencing 等级，不规定如何检测。
- 不规定投影的存储选型（PG/ClickHouse/ES 皆可），只规定行为。

## 3. 能力包三对象模型

### 3.1 为什么要三个对象而不是一个

单个 `Component` 对象无法同时满足三种不同的不可变性要求：

| 对象 | 变更频率 | 不可变性 | 为什么必须独立 |
|---|---|---|---|
| CapabilityPack | 极低（能力契约变化才改） | 逻辑身份稳定 | 它是 `requires`/`provides` 的引用目标，若随版本变动，所有依赖方都要改 |
| PackRelease | 每次发版 | **完全不可变**（OCI digest） | 签名、SBOM、迁移脚本必须与某个确定制品绑定；可变制品等于没有签名 |
| PackInstallation | 每次安装/配置变更 | 可变（期望状态） | 同一 Release 在不同目标上可有不同配置、不同启停意图、不同健康状态 |

关键推论：**"装了"与"启用了"是两个事实**。`PackInstallation` 必须同时携带 `installState`（制品与控制器是否就位）与 `enableState`（是否向租户开放）。这一分离直接来自 V5.3 §3.6「Install 不等于向租户开放」。

### 3.2 与既有 `component-units.yaml` 的关系

不否定、不替换，只规定映射方向：

```text
component-units.yaml 的每个条目  →  一个 CapabilityPack（逻辑身份）
其 helm 引用与版本               →  一个 PackRelease（不可变制品）
每个目标上的实际部署             →  一个 PackInstallation（目标实例）
```

现状是三者混在一个 YAML 条目里。迁移不在本 change，但契约要求：**未来任何新扩展必须以三对象登记，不得只加一行 `component-units.yaml`**。

### 3.3 编号分配说明

`PACK` 前缀按 V5.3 的语义分组连续编号，跨 change 分配，本 change 只取其中五条：

| ID | 语义 | 归属 change |
|---|---|---|
| `PACK-001` | 三对象分离 | **C02a（本 change）** |
| `PACK-002` | Release 最小清单 | **C02a** |
| `PACK-003` | 混合运行形态与按需加载 | C02 |
| `PACK-004` | 安装/升级预检 | **C02a** |
| `PACK-005` | Disable 三阶段 | **C02a** |
| `PACK-006` | 故障隔离 | **C02a** |
| `PACK-007~009` | 资源预算、休眠与恢复对账 | C02 |
| `PACK-010~012` | Composer 求解、锁定组合、离线确定性 | C05 |

跳号是有意的：编号按语义分组，不按 change 顺序。若为求连续而把 `PACK-003` 塞进本 change，会把"运行形态"这个 C02 的核心议题提前锁定，反而限制后续设计空间。

## 4. 所有权模型（`PROV-011`）

### 4.1 与 `PROV-001` 的分工

这是本 change 最容易被做成重复定义的地方，必须划清：

| 要求 | 回答的问题 | 内容 |
|---|---|---|
| `PROV-001` | Provider **是什么** | 名称、版本、协议版本、Capabilities、RuntimeTarget、生命周期动作、权限、资源、依赖、兼容范围、健康检查 |
| `PROV-011` | Provider **能写什么、写到哪、冲突怎么办** | 拥有的对象类型与字段范围、四种治理模式、冲突策略、fencing 等级、投影契约 |

`PROV-011` 是 `PROV-001` Manifest 的一个**新增 section**（`ownership`），不是新的 Manifest。这一点必须在 delta 里写明，否则实现者会建两套注册。

### 4.2 四种模式的判定

V5.3 §4.2 给了 Observe/Govern/Adopt/Manage，但没有给判定规则。本 change 补一条：**模式按"目标 + 对象范围"声明，不按 Provider 声明**。理由：同一个 Provider 可能对 A 集群的命名空间是 Manage、对 B 集群的存量命名空间是 Observe。若按 Provider 声明，就无法表达这种真实情况。

### 4.3 为什么 Adopt 必须有 fencing 前置

接管（Adopt）的本质是"从旧写者手里夺走写权"。若旧写者仍能写，就会出现两个 Owner 同时写同一字段，状态抖动。V5.3 §4.3 明确「中心 CAS、resourceVersion、SSA 或仅持有 Lease 均不足以证明旧身份无法继续写入」——这句话是本条要求的全部理由。

因此 `PROV-011` 要求：Adopt 前必须声明目标侧 fencing 等级，`SingleOwner` 等级下**禁止自动接管**（`OWNER_FENCING_UNSUPPORTED`）。这是硬拒绝，不是警告。

## 5. Read Model 约束（`READ-001`）

### 5.1 为什么必须是"契约"而不是"建议"

C01 之后，作业运行态、调度绑定、自动弹性、故障恢复全部不产生 Operation。这些状态的唯一合法出口是投影。若投影不设约束，会立刻出现三种退化：

1. **断连时继续显示健康**——因为投影表里最后一条是 `Running`，没人负责把它改成 `unknown`；
2. **乱序覆盖**——事件至少一次投递，旧事件晚到会覆盖新状态；
3. **投影反压目标**——批量写入阻塞目标 API Server，把观测变成故障源。

这三种退化在真实系统中都发生过，且都不是"实现 bug"，而是"没有契约"。所以 `READ-001` 必须写成 SHALL。

### 5.2 一条刻意的边界：不规定存储

`READ-001` 只说"必须能返回 stale/unknown"，不说"必须用哪个库"。理由是：投影存储的选型取决于规模与查询模式，不同领域可能不同（设备状态适合 PG，训练指标适合时序库）。若在契约层锁定存储，会让 C09（作业可观测）与 C06（设备治理）被迫共用一套不合适的存储。

## 6. 数据模型

本 change 不建表、不建 CRD，只约定对象与字段的**存在性**（结构由实现 change 定义）：

| 对象 | 关键字段（语义层） | 后续定义位置 |
|---|---|---|
| CapabilityPack | `name`、`owner`、`provides`、`requires`、`contractRange` | 本 change 定义语义；CRD 由 C02 落地 |
| PackRelease | `digest`、`kernelCompatibility`、`contracts`、`permissions`、`resources`、`migrations`、`lifecycle`、`supplyChain`、`conformance` | 本 change 定义最小清单 |
| PackInstallation | `targetUID`、`releaseRef`、`configVersion`、`installState`、`enableState`、`health`、`projection` | 本 change 定义状态分离 |
| Provider `ownership` section | `objectKinds[]`、`fieldScopes[]`、`mode`、`conflictPolicy`、`fencingLevel`、`projectionContract` | `PROV-011` |
| 投影记录 | `lastObservedGeneration`、`observedAt`、`source`、`lag`、`stale` | `READ-001` |

## 7. 失败模式

| 失败模式 | 表现 | 处置 |
|---|---|---|
| Provider 运行时自注册所有权 | 谁先启动谁拿到写权，重启后 Owner 漂移 | 拒绝：所有权必须在 Manifest 静态声明，运行时不接受自注册 |
| 两个 Provider 声明同一字段 | 双写、状态抖动 | `OWNER_CONFLICT`，不抢夺，转人工 |
| 把 Disable 当成 Uninstall 实现 | 停用扩展时连带删除 CRD 与业务数据 | 违反 `PACK-005`；Disable 默认不得驱逐业务、不得删数据 |
| 预检失败仍留下半启用状态 | 依赖缺失但控制器已部署 | 违反 `PACK-004`；预检失败必须不产生任何 `PackInstallation` 记录 |
| 投影写入阻塞目标 | 目标 API Server 被观测拖慢 | 违反 `READ-001` 背压条款；投影必须异步批量且有界 |
| 断连后仍报健康 | Portal 显示 Running，实际失联 | 违反 `READ-001` stale 条款；超时未更新必须转 `unknown` |
| 用 `PACK-002` 清单当实现验收 | 只检查字段存在，不检查签名真的验过 | 退出判据要求"签名验证失败即拒绝安装"，不能只校验字段非空 |

## 8. 替代方案与取舍

| 方案 | 评价 |
|---|---|
| **A. 只写 `PROV-011`，Pack 与 Read Model 留到实现时再说** | 不成立。C02/C05/C08/C09 会各自定义 Pack 形态与投影约束，四套并存后无法统一 |
| **B. 把三份契约合并进一个 `platform-kernel` delta** | 不成立。`KERNEL-023` 是负清单（不许装什么），Pack 是"怎么装"，投影是"状态怎么出"。三者生命周期与 Owner 不同，合并会让内核 spec 承担扩展运行时职责，与负清单自相矛盾 |
| **C. 沿用 `component-units.yaml` 扩展字段承载三对象** | 不成立。单一 YAML 无法表达"同一 Release 在不同目标的不同安装实例"，也无法表达不可变 digest 与签名绑定 |
| **D. 本方案：`PROV-011` + 新 `extension-runtime` + 新 `read-model-contracts`** | 采纳。三份契约各自独立、互不重复，且都是 C01 放宽的必要支撑 |

## 9. 专项评估

| 维度 | 结论 |
|---|---|
| 租户隔离 | 相关。`PROV-011` 的 `fieldScopes` 必须含租户边界；跨租户写入一律拒绝。引用 `TENANT-005`/`TENANT-006` |
| Secret | 相关。`PACK-002` 的 `permissions` 与 `supplyChain` 要求声明凭证获取范围；Pack 不得读取超出声明的 Secret |
| 供应链 | 强相关。`PACK-002` 要求签名与 SBOM 必填；`PACK-004` 预检须验证签名，失败即拒绝。这是本 change 对供应链的主要贡献 |
| 权限 | 强相关。`PROV-011` 要求 Provider 注册 `management`/`target` 两级权限；`PACK-002` 要求 Release 声明权限清单，安装时按最小权限授予 |
| 审计 | 强相关。`PACK-006` 明确"扩展故障不得导致审计失效"——审计是内核职责（`KERNEL-023`），不依赖任何 Pack |
| 性能预算 | 0 常驻增量。`READ-001` 要求投影异步批量，反而降低对目标的反压风险 |
| 容量 | 不适用。本 change 不引入持久化数据 |
| 升级 | 相关。`PACK-002` 要求 Release 声明 `kernelCompatibility` 与 `migrations`；`PACK-004` 要求升级前预检 |
| 回滚 | 相关。`PACK-002` 要求 Release 声明 `lifecycle.rollback`（含"不可回滚"的显式说明）；`PACK-005` 的 Disable 是可逆操作，Uninstall 不保证 |
| 灾备 | 不适用。本 change 不涉及数据备份；`PACK-005` 明确 Disable 不删数据 |
| 可观测 | 强相关。`READ-001` 的 `lag`/`stale` 是核心；`PACK-002` 要求 Release 声明 `healthChecks` |

## 10. ID 查册结论（本 change 的执行输入）

| 结论 | 证据 |
|---|---|
| `PROV-011` 可用 | `openspec/specs/provider-conformance/spec.md` 现有 `PROV-001`~`010`，最大 010；全库无 `PROV-011` |
| `PROV-OWN-001` 建议改名 `PROV-011` | 与 `PROV-001` 视觉混淆；且属同一契约域。已在 proposal 与本 design 记录决策 |
| `PACK` 前缀零占用 | 全库 `grep -rl '\[PACK-'` 结果 0 |
| `READ` 前缀零占用 | 全库 `grep -rl '\[READ-'` 结果 0 |
| `extension-runtime` 目录不存在 | `openspec/specs/` 下无此目录，需新建 |
| `read-model-contracts` 目录不存在 | 同上；且全库无 read-model/projection 领域 |
| `PROV-009` 与 `PACK-005` 边界 | `PROV-009` 是"Uninstall 拒绝与依赖检查"，`PACK-005` 是"Disable 三阶段"。二者不重叠：前者管删除，后者管停用。delta 中已显式引用以避免歧义 |
