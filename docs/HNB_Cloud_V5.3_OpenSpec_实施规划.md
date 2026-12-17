# HNB Cloud V5.3 → OpenSpec 实施规划

> **编制日期**：2026-12-11
> **输入**：`docs/HNB_Cloud_开放可组装AI超融合平台_项目落地方案_V5.3.md`（1737 行）
> **仓库基线**：HEAD `8473c71`（2026-11-29）；879 Go 文件 / 361 测试 / 23 cmd 模块 / 20 pkg / 31 spec 领域 / 263 Requirement / 106 提交
> **性质**：规划文档。不代表任何 change 已批准或已实现。

---

## 1. 规划原则

1. **先改边界，再建能力。** V5.3 的核心变化是执行边界，不是新功能。边界未改之前，AIJob/调度/自治类 delta 与主规格互斥，建了也过不了语义评审。
2. **R0 不插队。** 现有 6 个 active change（其中 3 个是生产门禁类，完成度 0%~9%）优先。智算类 change 在 R0 未过门禁前只做规格与 PoC，不占用生产硬化资源。
3. **已存在的主规格优先修订，不新建平行领域。** 查册确认 `RT-001` 已定义三类运行目标、`AI-002` 已含 `ModelArtifact`/`ModelService`、`workload-storage-control-plane` 已有 `STO-001~006`——V5.3 中若干"新增"实为"修订"。
4. **不产生临时键。** V5.3 的 `HNB53-Rxx`、`HNB521-*` 只作追溯，进入 change 时一律落成稳定 ID。
5. **每个 change 立项前先做三态标注**（已实现 / 仅有壳 / 空白），附文件与符号级证据（V5.3 §14 治理纪律第 1 条）。

## 2. 门禁与阶段

| 阶段 | 内容 | 退出条件 | 与 V5.3 对应 |
|---|---|---|---|
| R0 | 现有生产硬化、HA、备份恢复、air-gap、部署工具链 | V1 门禁通过，`productionAuthorized` 真实 | §11.2 R0 |
| R1 | 最小公共契约（架构决议、Pack/Provider、工作负载资源、交接） | 异步受理与重放验证；不依赖 Composer/Fabric | §11.2 R1 |
| R2 | 通算 / 推理 / 训练三条并行切片 | 各自最小闭包可独立交付 | §11.2 R2A/B/C |
| R3 | 增强与资源融合（Composer、设备治理、调度、Fabric、多机） | 组合认证与 HCI-L2 证据 | §11.2 R3 |
| R4 | 只读智能运维（可并行） | 诊断集、权限对抗、人工授权闭环 | §11.2 R4 |
| R5 | HCI-L3 联合供给 | 按部署形态与联合 SLO 认证 | §11.2 R5 |

## 3. ID 分配总表

### 3.1 修订既有主规格

| Capability | Requirement | 变更类型 | Change | 说明 |
|---|---|---|---|---|
| `platform-kernel` | `KERNEL-002` | MODIFIED | C01 | 唯一写入口 → 受治理管理执行链 |
| `platform-kernel` | `P1-WRITE-004` | MODIFIED | C01 | **V5.3 遗漏**：不改则与 `KERNEL-002` 残留矛盾 |
| `platform-kernel` | `KERNEL-023` | ADDED | C01 | 内核四类职责与负清单 |
| `runtime-target` | `RT-001` | MODIFIED | C01 | 替代 `HNB53-R01`：三类 + 本期认证封闭 + 非永久禁止 |
| `provider-conformance` | `PROV-011` | ADDED | C02a | 所有权注册（已由 `PROV-OWN-001` 改名，见 §5.2） |
| `provider-conformance` | `PROV-012` | ADDED | C04 | Observe/Govern/Adopt/Manage 四模式 |
| `composition-operation` | `OP-010` | ADDED | C04a | 意图/交接/运行三维状态 |
| `composition-operation` | `OP-011` | ADDED | C04a | 幂等键作用域与请求摘要绑定 |
| `composition-operation` | `OP-012` | ADDED | C04a | 取消/删除的迟到消息防复活 |
| `composition-operation` | `OP-013` | ADDED | C04 | 目标侧 fencing 能力分级 |
| `composition-operation` | `OP-014` | ADDED | C04 | 同步强交接的成功条件与超时语义（**本规划初版遗漏**：V5.3 §4.3 要求同步交接"只有收到指定持久确认后成功"，既非状态维度也非幂等问题，`OP-010/012` 均无法承载） |
| `identity-tenancy` | `TENANT-009` | ADDED | **C03 ✅ 已归档** | 创建即安全的系统例外与可审计放行 |
| `identity-tenancy` | `TENANT-010` | ADDED | **C03 ✅ 已归档** | Pod Certificates 按版本与子特性协商 |
| `identity-tenancy` | `TENANT-011` | ADDED | C03a | 三级配额链沉淀为主规格（补 `TENANT-003` 缺口） |
| `ai-extension` | `AI-002` | MODIFIED | C08 | 拆出 `ModelRelease`/`ModelEvaluation`，与 `AI-010` 对齐 |
| `ai-extension` | `AI-006` | ADDED | C06 | 设备 Owner、五态故障、unknown 不回收 |
| `data-asset-governance` | `AI-007` | ADDED | C10 | Dataset 版本、校验、分级、删除保护（**§5.5 偏差**：原定 `ai-extension`） |
| `data-asset-governance` | `AI-008` | ADDED | C14 | CacheProvider 与分发状态（**§5.5 偏差**：随 C10 一并移出 `ai-extension`） |
| `ai-extension` | `AI-009` | ADDED | C11 | 训练产出登记为模型候选，不自动发布 |
| `ai-extension` | `AI-010` | ADDED | C08 | 模型资产四对象分离 |
| `data-asset-governance` | `AI-011` | ADDED | C10 | 血缘记录与开放交换（**§5.5 偏差**：原定 `ai-extension`） |
| `workload-storage-control-plane` | `STO-007` | **ADDED**（原标 MODIFIED，见 §5.12） | **C23 ✅ 已归档** | 块/文件均可走 CSI；配额与数据服务另设接口 |
| `workload-storage-control-plane` | `STO-008` | **ADDED**（原标 MODIFIED，见 §5.12） | **C23 ✅ 已归档** | 强制配额须有后端生效证据 |
| `workload-storage-control-plane` | `STO-009` | **ADDED**（原标「保留」，见 §5.12） | **C23 ✅ 已归档** | 不修订内容（V5.3 保留清单），落库仍为 ADDED；用量不可知缺口见 §5.13 |
| `profile-upgrade` | `PUPG-007` | ADDED | C21 | 平台金丝雀（现有 `upgrade.canary` 仅为壳） |
| `profile-scaling` | `PSCALE-004` | **ADDED**（原标 MODIFIED，纠错见 §5.12） | **C24 ✅ 已产出待评审** | 原地调整须验证特性门控与实际不重启证据 |
| `security-supply-chain` | `SEC-006` | ADDED | C21 | 合规证据自动生成（在既有 Trivy/Cosign 链上增强） |
| `service-blueprint` | `BLUE-006` | 保留 | **C17 ✅ 已产出待评审** | IDP 黄金路径，复用 Blueprint 而非引入 Backstage（V4.0 原文新增，非修订） |

### 3.2 新建 capability

| Capability | Requirement | Change | 说明 |
|---|---|---|---|
| `extension-runtime` | `PACK-001`、`PACK-002`、`PACK-004`、`PACK-005`、`PACK-006` | C02a | 三对象分离、Release 清单、预检、Disable 三阶段、故障隔离 |
| `extension-runtime` | `PACK-003`、`PACK-007`~`009` | C02 | 六种运行形态、混合宿主、预算、休眠与恢复对账 |
| `extension-runtime` | `PACK-010`~`012` | **C05 ✅ 已归档** | Composer 求解、锁定组合、离线确定性 |
| `read-model-contracts` | `READ-001` | C02a | 幂等/背压/重放/stale 标识 |
| `unified-compute` | `COMPUTE-001` | C03a | 通智统一公共语义 |
| `unified-compute` | `COMPUTE-003` | **不单设（已由 `RT-001` 承载）** | 裸金属供给归位（替代 `HNB53-R02`）——C01 归档时已并入 `RT-001` 正文与 Scenario，见 §5.10 |
| `unified-compute` | `COMPUTE-004` | **C17 ✅ 已产出待评审** | 资源规格视图（InstanceType）与实例模板 |
| `unified-compute` | `COMPUTE-005` | C17（**未产出**） | 联合预留、租约、跨集群唯一派发——依赖 C06/C07/C13，见 §5.11 |
| `workload-scheduling` | `SCHED-001`~`009` | C07 | 责任链拆分、队列映射、转换复用、冲突防护 |
| `accelerator-governance` | `ACCEL-001`、`004`、`005` | C06a | 结构化请求、差异拒绝、多口径看板 |
| `accelerator-governance` | `ACCEL-002`、`003`、`006` | C06 | 共享模式、DRA 与 extended-resource 不双写、回收 |
| `accelerator-governance` | `ACCEL-007` | C12 | 组合认证目录（含国产设备，按型号） |
| `ai-workload` | `JOB-001`~`003`、`005` | C09 | 作业模型、TrainingProvider、交接与状态投影、作业可观测 |
| `data-asset-governance` | `AI-007`、`AI-011` | C10 | 不可变版本与删除保护、血缘记录与开放交换 |
| `data-asset-governance` | `AI-008` | **C14 ✅ 已归档** | CacheProvider 与分发状态（**须落在此处**，见 §5.5） |
| `checkpoint-recovery` | `CKPT-001`、`002` | **C14 ✅ 已归档**（**规划补白**，见 §5.6） | CheckpointRecord 完整性、原子发布、兼容性与保留 |
| `ai-workload` | `JOB-004` | **C11 ✅ 已闭合**（判据）；对象本体（`CheckpointRecord`）仍归 C14 | 失败分类与 checkpoint 恢复 |
| `ai-workload` | `JOB-006` | C15 | 多机与组调度契约 |
| `high-speed-fabric` | `FABRIC-001`~`004` | C13 | 平面分离、能力上报、拓扑闭环、GPUDirect 五态 |
| `model-serving` | `SERV-001`~`006` | C08 | 独立 ModelService、ServingProvider、灰度、弹性、观测 |
| `model-serving` | `SERV-007`、`008` | C08b | RuntimeProfile 与三种选择模式 |
| `model-serving` | `SERV-009`、`010`、`011` | **C16 ✅ 已归档** | 资源估算与实测校准、权重缓存分层、Benchmark 与性能知识（`010`/`011` 为规划补白，见 §5.7） |
| `intelligent-operations` | `AIOP-001` | C19 | 健康与证据索引 |
| `intelligent-operations` | `AIOP-002`~`006` | C20 | 只读诊断、缺陷工单、补丁分析、知识治理、安全门禁 |
| `ai-hci-conformance` | `HCI-001`、`HCI-002` | C22 | 融合分级与形态分离 |
| `cost-optimization` | `COST-001`~`003` | C18 | 环境休眠、成本归属、预算护栏 |
| `application-delivery-loop`（活跃 change） | `ADL-006`、`ADL-007` | **2026-12-17 补登**（待评审） | `Application` 部署实例对象与单一归属；闭合 `A53-07`/`COMPUTE-004` 引用的既有对象缺口，见 §5.11 |

## 4. Change 依赖与波次

### 4.1 波次安排

| 波次 | Change | 前置 | 可并行 |
|---|---|---|---|
| W0（现在） | C01 `define-v5-architecture-decisions` ✅ 已归档 | — | 与 R0 完全并行 |
| W1（R1） | C02a、C03a、C04a ✅ 已全部归档 | C01 | 三者互相独立，可并行 |
| W2（R2） | C04 ✅、C02 ✅、C08 ✅、C09 ✅、C10 ✅、C11 ✅、C14 ✅、C16 ✅ 已全部归档；**余 C06a（暂缓）** | W1 | C08/C09 并行；C11 依赖 C09、C10；C14 依赖 C09、C10；C16 依赖 C08、C14；C06a 仍暂缓 |
| W3（R3） | **C03 ✅ 已归档（范围收缩，见 §5.10）**、**C05 ✅ 已归档**、**C17 ✅ 已归档（仅「模板先行」，见 §5.11）**、**C24 ✅ 已归档**、**C23 ✅ 已归档**、C06、C07、C12、C13、C15、C18（C14、C16 原排在 W3，因不涉 GPU 已提前至 W2 完成） | W2 | 见 §4.2；C05 交付依赖 C03（前置已解除）；C17 的租约段留待 C06/C07/C13 |
| W4（R4/R5） | C19、C20、C21、C22 | W2 起可并行 | C20 依赖 C19；C21 依赖 C04、C19 |

### 4.2 关键路径

```text
C01 ──┬─► C02a ──┬─► C02 ──► C05
      │          ├─► C08 ──► C08b ──► C16
      │          └─► C09 ──┬─► C11 ──┐
      ├─► C03a ──► C03     │         ├─► C15
      │                    ├─► C14 ──┘
      ├─► C04a ──► C04 ──┬─► C06 ──► C12
      │                  ├─► C07 ──► C12
      │                  └─► C21
      └─► C10
                          C06a ──► C06
                          C13 ──► C15
```

**图未画出 `C03` 的全部出边**：`C03` 除由 `C03a` 派生外，还是 `C05`、`C06`、`C13`、`C17` 的前置（V5.3 第 1518/1520/1531/1532 行），图中为可读性省略了这些连线。实际排期以 §4.1 与 V5.3 change 表为准：`C05` 的**交付**须在 `C03` 归档后启动，**规格**可先行（理由见 §5.8）。

### 4.3 最小闭包（V5.3 §11.3 复核）

| 场景 | 闭包 | 不依赖 |
|---|---|---|
| 推理（CPU 或整卡） | C01 + C02a + C03a + C04a + C08（GPU 加 C06a） | C05、C06、C07、C17、C20 |
| 单机训练 | C01 + C02a + C03a + C04a + C09 + C11（GPU 加 C06a） | C05、C06、C07、C17、C20 |
| 多机训练 | 单机训练 + C13 + C14 + C15 | C05、C17 |

复核结论：闭包成立。但需注意 **C08 依赖 C06a 时点冲突**——`C08` 表内写"GPU 时 C06a"，而 C06a 属 W2 且与 C08 同波次。建议 C06a 提前到 W1 末尾，否则 GPU 推理切片会被设备发现阻塞。

### 4.4 命名映射：规格 change 与交付 change 是两件事

V5.3 的 change 表用的是**交付名**（`deliver-*`、`certify-*`），含实现与验收。本轮把若干 change 的**规格部分**拆成独立的 `define-*` change 先行归档——纯规格、零代码、不占 R0 门禁资源。**归档一个 `define-*` 不等于对应 `deliver-*` 已完成。**

| C# | V5.3 交付原名 | 已归档的规格 change | 交付 change 状态 |
|---|---|---|---|
| C02 | `harden-capability-pack-runtime` | 同名（规格与交付合一） | 规格已归档；实现随 C05 前置推进 |
| C04 | `harden-operation-handoff` | 同名（规格与交付合一） | 规格已归档；同步交接实现未开工 |
| C03 | `define-unified-compute-contracts` | 同名（**范围收缩为补位+清理**，见 §5.10） | ✅ 规格已归档（2026-12-11）；13 行退役引用已清理；`COMPUTE-002/003` 不再单设 |
| C05 | `deliver-capability-composition` | `define-capability-composer-contract` ✅ 已归档 | ✅ 规格已归档（2026-12-11）；**交付可启动**（C03 前置已解除） |
| C08 | `deliver-model-release-and-serving` | `define-model-serving-contract` ✅ 已归档 | **规格已归档；交付未开工** |
| C09 | `deliver-aijob-contract-and-read-model` | `define-ai-workload-contract` ✅ 已归档 | **规格已归档；交付未开工** |
| C10 | `deliver-dataset-and-lineage-contracts` | `define-dataset-and-lineage-contracts` ✅ 已归档 | **规格已归档；交付未开工** |
| C11 | `deliver-single-node-training-loop` | `define-training-outcome-and-recovery` ✅ 已归档 | **规格已归档；交付未开工** |
| C14 | `deliver-checkpoint-and-cache-runtime` | `define-checkpoint-and-cache-contract` ✅ 已归档 | **规格已归档；交付未开工** |
| C16 | `deliver-model-benchmark-and-cache` | `define-model-estimation-benchmark-and-cache` ✅ 已归档 | **规格已归档；交付未开工** |
| C17 | `deliver-instance-blueprints-and-resource-fabric` | `define-instance-template-and-spec-view` ✅ 已归档（2026-12-11，**仅模板先行**，见 §5.11） | **规格部分已归档；租约/联合预留/跨集群未产出**（依赖 C06/C07/C13） |
| C24 | `harden-in-place-resource-adjustment` | 同名（规格与交付合一，`harden-*` 类） | ✅ 规格已归档（2026-12-11）；`PSCALE-004` 为**首次落库**（V4.0 继承条，库里原本没有） |
| C23 | `deliver-storage-data-services` | `define-storage-ingress-and-quota-contracts` ✅ 已归档（2026-12-11） | ✅ 规格已归档；**交付名与内容不对齐**待评审定夺（零条数据服务需求，见 §5.13） |

判断依据：`harden-*` 类原本就是"在既有能力上补约束"，规格即交付物主体；`deliver-*` 类含新建运行时组件，规格只是其中一步。

## 5. 与 V5.3 的偏差记录

### 5.1 本规划修正的三处

| # | V5.3 原文 | 本规划处理 | 理由 |
|---|---|---|---|
| 1 | §9.1 只列 `KERNEL-002` 修订 | C01 同时修订 `P1-WRITE-004` | `P1-WRITE-004` 现文本点名 "Provider SHALL NOT write a RuntimeTarget outside that chain"，只改 `KERNEL-002` 冲突残留 |
| 2 | §9.2 用 `HNB53-R01` 表达"本期三类" | 改为 `RT-001` MODIFIED 增量 | `RT-001` 已定义三类执行目标，新建 `COMPUTE-002` 会重复定义 |
| 3 | §9.2 用 `HNB53-R02` 表达裸金属供给归位 | 改为 `COMPUTE-003` | 查册确认 `COMPUTE-003` 全库 0 引用 0 定义，可安全分配；V5.3 的回避理由（"V5.0 文档内曾定义"）不构成注册 |

### 5.2 改名（已采纳）

`PROV-OWN-001` → **`PROV-011`**，已在 C02a 落地。理由：既有 `PROV-001`~`010` 为同一 Provider 契约域，`PROV-OWN-001` 与 `PROV-001` 视觉上极易被读作笔误；且它是 `PROV-001` Manifest 的字段扩展，属同一语义家族。若坚持独立前缀，应使用 `OWN-001` 而非 `PROV-OWN-001`。

C02a 同时在 `PROV-011` 中明确了与 `PROV-001` 的分工：`PROV-001` 回答「Provider 是什么」（Manifest 字段清单），`PROV-011` 回答「Provider 能写什么、写到哪、冲突怎么办」（`ownership` 段）。二者是叠加而非替代。

### 5.3 无归属 change 的要求（V5.3 §11.3 缺口）

以下 Requirement 在 V5.3 的 change backlog 中**找不到归属**，若不补 change 会变成"方案有要求、backlog 无交付"：

| Requirement | 缺口 | 建议 |
|---|---|---|
| `STO-007`、`STO-008`、`STO-009` | §11.3 无存储类 change；V3.9.0 的 `absorb-macrosan-storage` 在 V5.3 中消失 | 新增 **C23 ✅ 已归档**（`define-storage-ingress-and-quota-contracts` + 交付名 `deliver-storage-data-services`）；三条均按 ADDED 落库，见 §5.12；交付名含「data services」但规格零条，见 §5.13 |
| `PSCALE-004` | 原地资源调整无归属 | **归 C24 ✅ 已产出**（`harden-in-place-resource-adjustment`；不再并入 C03；变更类型已由 MODIFIED 纠正为 ADDED，见 §5.12） |
| `TENANT-009`、`TENANT-010` | 创建即安全、免 sidecar mTLS 无归属 | **已并入 C03 ✅ 已归档**（`define-unified-compute-contracts`，2026-12-11）；不另立 `harden-tenant-security-baseline` |
| `BLUE-006` | IDP 黄金路径无归属 | 并入 C17（实例模板同属 Blueprint 复用） |
| `COST-001` | 环境休眠无归属 | 并入 C18 |
| `HNB53-R09` | Agent 离线授权的防回滚水位、可信租约、撤销窗口与有界额度无归属（V5.3 §4.3 末段） | C04 明确不含（`OP-013` 只引用"撤权传播确认"作为 Revocable 判据）。建议新增 **C25 `harden-offline-authorization`**，落在 `edge-runtime-provider` 或新建 `offline-authorization` capability |
| AI-Ops 全部（§8.5–8.12） | 无 ID 命名空间，仅 `HNB53-R14` 一条临时键覆盖 8 个小节 | 本规划已补 `AIOP-001~006`，落 C19/C20 |

### 5.4 归档门禁现状（2026-12-11 实测，待决策）

本机此前无 `openspec` CLI，`config.yaml` 要求的 `openspec validate --all --strict` 一直无法执行。本轮改用 `npx @fission-ai/openspec@2.3.0` 跑通，得到首个真实读数：

| 项 | 读数 |
|---|---|
| 全库 `--all --strict` | **32 passed / 10 failed（42 items）**，**0 个 `[ERROR]`** |
| 失败原因分布 | 10 项全部为 `[WARNING] Requirement text is very long (>500 characters)` 被 strict 升级；无结构错误、无孤儿引用、无 Scenario 缺失 |
| 其中本批 5 个 change | 11 条（C01 4、C02a 2、C03a 1、C04a 1、C04 3） |
| 其中既有 change / 主规格 | 1 条（`deliver-lightweight-platform-product-loop` 的 `PUPG-006`）+ 19 条（`platform-kernel` 8、`portal-experience` 6、`runtime-target` 4、`provider-conformance` 1） |

**结论**：`--strict` 与本仓库既定规格风格**结构性不兼容**——主规格 232 条需求中有 19 条超长，早于本批工作存在。因此即使把本批 8 条全部拆短，门禁仍不会转绿。

**本轮已修的两类真缺陷（非风格问题）**：

1. **C01 `MODIFIED` delta 头写成了新名字** → 归档会报 `header not found`。已改为复用主规格原标题 `[KERNEL-002] Operation 唯一写入口`，并在正文首行保留"标题为何不改"的说明。
2. **C01 `MODIFIED` 丢掉了原 Scenario** → `MODIFIED` 是整块替换，原「外部组件请求资源变更」Scenario 被静默丢弃。已补回，并把原 Traceability 的 5 个上游 ID 一并合并。
3. 另修 `kubernetes-runtime-provider`、`runtime-driver-execution` 两处 `## Purpose` 仍为 `TBD - created by archiving change ...` 的占位（门禁点名缺陷）。

**待决策（不放宽门禁，需显式批准）**：

| 方案 | 内容 | 代价 |
|---|---|---|
| A（推荐，**已采纳**） | 门禁改为 `openspec validate --all`（非 strict）+ 把「Purpose 不得为占位」「MODIFIED 不得丢 Scenario」「delta 头须逐字匹配」列为硬检查；`>500 字符` 记录为**接受的项目风格**，写入 `config.yaml` 的 rules 说明 | 已改 `config.yaml` 的 `specs`/`tasks` 规则，经用户批准 |
| B | 全量拆分 27 条超长需求（本批 8 + 既有 19） | 主规格是"已批准并可验收"的文本，机械拆分会让单条语义碎片化；工作量大且与 V5.3 密实文风冲突 |
| C | 只拆本批 8 条 | 门禁仍失败，等于白做 |

**决策落定（2026-12-11 晚）**：采纳 A。`openspec/config.yaml` 已同步：`tasks` 的归档门禁改为非 strict，`--strict` 仅在"0 个 `[ERROR]`、仅长度警告"时不阻塞；`specs` 新增四条硬规则（MODIFIED 标题逐字一致、MODIFIED 整块替换不得漏 Scenario、新建 capability 必须含 `## Purpose`、长度 >500 记为接受风格）。归档前仍须人工确认三项硬检查。

**本批归档前的最终读数**：`validate --all` → 42/42 全绿；`validate --all --strict` → 0 个 `[ERROR]`，仅 31 条长度 WARNING（本批 5 个 change 11 条、既有 change 1 条、主规格 19 条）。满足上述门禁口径，故可归档。

### 5.5 能力归属偏差：`AI-007`/`AI-011` 移出 `ai-extension`

| # | 本规划 §3.1 原定 | C10 实际处理 | 理由 |
|---|---|---|---|
| 4 | `AI-007`、`AI-011` 归 `ai-extension` | 两者归**新建** `data-asset-governance` | ① `ai-extension` 的 Purpose 是「AI Access、Runtime、Governance、Copilot 和 AIOps 的可选边界」，数据资产不属其中任何一项；② V5.3 §5.2 明确通用批处理/HPC 也走 `AIJob(kind=batch)`，Dataset 跨领域使用，若定义在"可选 AI 扩展平面"内，停用 AI Pack 会连带丢失数据语义；③ 血缘跨 `DatasetVersion`/`AIJob`/镜像/`Runtime`/`ModelArtifact`/`ModelRelease`，属横切能力，不宜挂在单一对象域下 |

**连带影响**：C14 的 `AI-008`（CacheProvider 与分发）应落入 `data-asset-governance`，不再进 `ai-extension`。若 C14 另建第二个数据 capability，即视为违反本条。

**未变的**：`AI-007`/`AI-011` 的编号不变（ID 是全局命名空间，前缀只表示历史来源）；`AI-009`（训练产出登记）仍归 `ai-extension`，因其对象是 `ModelArtifact` 登记路径，属模型域。

### 5.6 规划补白：checkpoint 此前无 capability 归属

规划 §3.1/§3.2 的能力映射表里**没有任何一行承载 checkpoint**——`AI-008` 有归属（`data-asset-governance`），而 `CheckpointRecord` 从 C11 起被三处引用（`JOB-004`），却始终没有落点。validate 不会报这种缺口，因为它不检查"被引用的对象是否有定义"。

C14 的处理：**新建 `checkpoint-recovery`**（`CKPT-001/002`）。

**这不是违反 §5.5 的约束。** §5.5 那句"若 C14 另建第二个数据 capability 即视为违反"针对的是 **`AI-*` 编号的落点**——即不能把 `AI-008` 挪到别处去另起炉灶。本 change 的 `AI-008` 仍然落在 `data-asset-governance`（§5.5 的要求已满足）；`checkpoint-recovery` 承载的是 `CKPT-*`，与 `AI-*` 命名空间无关。

不塞进 `data-asset-governance` 的原因有两条，且都可查：

1. `data-asset-governance` 的 Purpose 已明文写"**不**定义 checkpoint 语义"——塞进去就要先改这句，等于承认当初的切分错了；
2. 两者生命周期驱动不同：`DatasetVersion` 的不可变是为了**复现**（过期即失效），checkpoint 的状态机是为了**恢复**（过期后仍须保留元数据供血缘引用）。合在一处会让两套保留语义互相污染。

**连带修正**：`data-asset-governance` 的 Purpose 原文写"不定义 checkpoint 语义（属 C14）"，字面上像是"归 C14、落在本 capability"。已改为"属 `checkpoint-recovery`（C14 建立）"，避免留下错误指针。**属文档描述性修正，不改变任何 Requirement 行为。**
### 5.7 V5.3 侧缺口：权重缓存与 Benchmark 只有正文、无需求编号

V5.3 §6.13（模型分发、权重缓存与 KV 状态）与 §6.14（AI Benchmark / AutoTune 与性能知识库）都有完整正文，但**需求表（§HNB53-R / A53）里没有对应条目**。同一小节范围内的估算有三条（`HNB53-D09`、`HNB53-R10`、`A53-09`），差距明显。

后果：`SERV-010`（权重缓存）、`SERV-011`（Benchmark）的 Traceability 只能引已定义的 ID（`SERV-003`、`AI-002`、`AI-008`、`STO-001`、`JOB-001`、`JOB-003`、`COMPUTE-001`），无法回指 V5.3 需求。

**处置：不杜撰编号。** C10 已经踩过这个坑——`AI-DATA-01` 全库仅此一处，是我自己造的，而 validator 不检查上游 ID 是否存在，假引用能一路通过校验。故本 change 只引可指实的键，并把缺口登记在此。

建议 V5.3 下一版补两条需求：权重缓存的分层与淘汰保护（对应 §6.13），Benchmark 的授权环境与生产只读（对应 §6.14）。在此之前，若有人要核对"这条规格从哪来"，答案是 V5.3 正文 + C16 交付表，**不是**需求表。

**另需注意的同类情形**：`ACCEL-006` 被 `JOB-004`、`CKPT-002` 引用，它在 V5.3 需求表（第 1313 行）真实存在，但主规格尚未定义（属 C06/C07，压在 R0 门禁后）。这类引用**合法**——落地方案需求编号属允许的上游键——但要清楚它指的是 V5.3 那册，不是 `openspec/specs/`。

### 5.8 W3 波次表与关键路径都跳过 C03（规划自身缺口）

做 C05 时核查依赖发现：V5.3 change 表明确 `C05` 依赖 `C02, C03, C04`，而

- §4.1 的 W3 波次表列为 `C05、C06、C07、C12、C13、C15、C17、C18、C23、C24`——**没有 C03**；
- §4.2 的关键路径图画 `C02 ──► C05`，**跳过 C03**。

`C03 define-unified-compute-contracts` 是 `C05`、`C06`、`C07`、`C13`、`C17` 的**共同前置**（V5.3 第 1518/1520/1521/1531/1532 行）。按现表顺序开工，这五个 change 都会在其前置之前启动。

**处置**：已把 `C03` 补入 §4.1 的 W3 首位，并在 §4.2 关键路径图下加注记（图未重画，避免 ASCII 图错位风险）。`C03` 自身的登记范围也不完整——`COMPUTE-002` 无行（`001` 属 C03a、`003` 属 C03、`004/005` 属 C17，中间空号），`TENANT-009`/`010` 与 `PSCALE-004` 在 §5.3 被标为「并入 C03 或另立」——这些属 C03 的工作量，本轮不处理。

**C05 为何仍可先行**：本 change 的**规格**只引用已归档的 `TENANT-011` 与 `COMPUTE-001`，不触碰 C03 计划中的增强规格视图与裸金属归位；**交付**（`deliver-capability-composition`）仍应在 C03 归档后启动。理由与边界见 C05 的 design §10。

### 5.9 `CompositionRelease` 的三义重叠（既有问题，C05 让其暴露）

同一个名字在既有规格里有三种用法，字段需求并不相同：

| 出处 | 用法 | 关注字段 |
|---|---|---|
| `MKT-002` | 市场提供的发布对象之一 | Publisher/Product/Package/Channel |
| `MKT-004` + `OP-001` | 市场触发交付时提交、平台解析为 `ExecutionPlan` 的输入 | ReleaseManifest 摘要、授权上下文 |
| C05 `PACK-011` | **组装产物**：求解结果锁定后的不可变记录 | 依赖闭包、`CapabilitySnapshot` 标识、变更计划 |

后果：落地时会出现「一个对象名两套 schema」或「新建第二个 CR 却沿用同名」。C05 的 `PACK-011` 只写「落成 `CompositionRelease` 并经 `OP-001` 解析」，**没有擅自定名或改 schema**——改名属 `app-market` 与 `composition-operation` 的历史术语，不该由 Composer 契约单方面修改。已列为 C05 design §12.6 的待确认项，评审需定夺是「同对象不同来源」还是「两个对象（组装产物另名如 `CompositionPlan`）」。

### 5.10 C03 的内容已被先行 change 吃掉，且 `TENANT-001~004` 有 13 行悬空引用

**第一件：C03 范围收缩。**V5.3 change 表把 C03 描述为「增强资源规格与配额视图」，核查后四块内容里三块已有归属：

| 原属 C03 | 实际归属 | 证据 |
|---|---|---|
| 三级配额链（含 VGPU/VRAM/GPU）沉淀为主规格 | `TENANT-011`（C03a 归档） | V5.3 §9.8 遗留问题的前半句已闭合 |
| `TENANT-003` 处置 | **本轮 C03 处理** | 见下「第二件」 |
| 类型封闭（`COMPUTE-002`） | `RT-001`（C01 归档时并入） | 含「以普通 change 新增第四类运行目标」Scenario |
| 裸金属供给（`COMPUTE-003`） | `RT-001`（C01 归档时并入） | 含「裸金属节点供给」Scenario：经既有供给层、不建平行事实源与第二套节点账本 |
| 资源规格视图、实例模板与租约 | `COMPUTE-004`/`COMPUTE-005`（C17） | 规划 §3.2 |

结论：**`COMPUTE-002`（历史空号）与 `COMPUTE-003`（规划登记陈旧）都不再单设**——同一约束写两处就开始漂移。C03 因此从「增强资源规格契约」变为「补位 + 清理」，名字保留（改名要牵动 §3.1/§3.2/§4.1/§4.2/§4.4 五处，收益不及成本）。

**第二件：13 行 Traceability 指向不存在的需求。**`TENANT-001~004` 在 `openspec/specs` **零定义**（只在 `archive/2026-07-20-bootstrap-identity-tenancy` 等归档件里残留），却被 4 个 capability 的 13 行引用（14 个键）：

| 文件 | 行数 | 所属需求 |
|---|---|---|
| `alert-notification` | 4 | `ALERT-001`、`ALERT-002`、`ALERT-004`、`ALERT-005` |
| `identity-tenancy` | 4 | `TENANT-005`~`008`（**退役号自指**：005~008 正是 001~004 的继任） |
| `platform-kernel` | 4 | `PAG-002`、`PAG-004`、`PAG-005`、`KERNEL-019` |
| `portal-experience` | 1 | `UX-004` |

**为什么一直没被发现**：validator **不检查上游 ID 是否存在**（C10 的 `AI-DATA-01` 已证明假引用能一路通过校验）。后果不是报错，是**假的可追溯性**——查「这条依据什么」能看到编号，顺藤摸下去什么都没有。

**处置**：不补造（回填退役编号会造成引用歧义，C03a 已论证），改引到真实条款。`identity-tenancy` 内 4 行因是自指，补真实上游（`COMPUTE-001`/`KERNEL-018`/`PAG-002`/`PAG-005`）；其余 9 行按语义改引（租户上下文→`TENANT-005`、跨租户→`TENANT-006`、角色权限→`TENANT-007`）。逐行映射见 C03 的 proposal 表与 tasks §3。

**执行方式**：归档后手工改（`MODIFIED` 要整块替换 Requirement 才能改一行 Traceability，风险与收益倒挂），改完以 `grep -rn "TENANT-00[1-4]" openspec/specs/` 零命中为验证。

### 5.11 C17 只能先做一半，且 `Application` 在规格库中无任何 capability 承载

**一、C17 的分段不是我拆的，是 V5.3 自己拆的。** change 表 C17 行原文：「Application 实例模板可先依赖 C03a/C04a 单独交付；**联合预留、租约、跨集群另证**」。C17 的完整依赖是 `C03,C04,C06,C07`（复杂协同）。逐项对照后 `COMPUTE-005`（联合预留/租约/跨集群）需要三个尚不存在的前置：加速器回收与「回收结合租约」（`ACCEL-006`，C06）、调度意图到队列的映射（C07 `SCHED-*`）、跨集群拓扑与唯一派发（C13 `FABRIC-*`）。故本轮只落 `COMPUTE-004`（规格视图 + 实例模板）与 `BLUE-006`（黄金路径），`COMPUTE-005` 保持未产出，并在 §3.2 标注依赖。

**二、`Application` 在本库没有定义。** V5.3 反复把它当既有对象用（§5.7「ServiceBlueprint/Profile + Application + InstanceType + Lease」、第 571 行把长运行容器应用的交付对象写成「Application/CompositionRelease」、`HNB53-D07`、`A53-07`），但 `openspec/specs/` 内**零个 capability 定义它**——唯一出现处是 `provider-conformance` 两个字段 Owner 场景里的举例（`Application.spec.replicas`/`.image`），那是例子不是定义。

这与 §5.9 的 `CompositionRelease` 三义重叠不同：那不是「没有定义」，是「一个名字三处用法」。`Application` 是**根本没有定义**，问题更靠前。

**处置**：C17 的 `COMPUTE-004` 只写「产出**既有**工作负载对象」，以「引用外部给定对象」的方式回避单方面定义——若在此定义，等于以模板之名造出第二个顶层领域，正好违反 V5.3 §5.7 的减法结论（`ComputeInstance` 不进本期）。缺口登记在此，**评审需定夺**：① 另起 `define-application-object` 类变更；② 确认它就是某外部 CRD 的引用，并在某 capability 里写明「本平台不定义、引用 X」；③ 认定 `CompositionRelease` 即其载体（但那要先解决 §5.9 的三义）。在这三者有结论前，任何在模板需求里补 `Application` 字段的动作都会把这个洞变成两套定义。

**2026-12-17 复核与推进（覆盖度审计后）**：`Application` 缺口经核实**仍存在**——`openspec/specs/` 无 capability 定义它，`provider-conformance` 的两处只是字段举例；`COMPUTE-004` 已引用它。用户决定按「另立 change 补定义、限定范围、顺手理顺两套表」推进。处置：在活跃 change `deliver-lightweight-platform-product-loop` 的 `application-delivery-loop` capability 追加 `ADL-006`（`Application` 部署实例对象）与 `ADL-007`（应用身份与交付记录的单一归属），**不另起 change**；对象名沿用 `Application`，定位为既有对象补登而非新顶层领域；`applications` 留租户/归属，`application_delivery_bindings` 以稳定实例标识关联交付 revision，迁移只做新增式映射，无法映射的存量记录保持原样并标记待人工处置。**仍未定义**：续期/到期/宽限期/跨集群唯一派发（留 `COMPUTE-005`/`Reservation/Lease`）。本段为规格产出，**未实现**，最终以评审与归档为准。

### 5.12 规划 §3.1 的「变更类型」列混用了两个坐标系（`PSCALE-004` 与 C23 三行）

C24 开工时核查 `PSCALE-004`，发现它在 `openspec/specs/profile-scaling` **根本不存在**——该 capability 只有 `PSCALE-001`~`003`。而规划 §3.1 把它登记为 **MODIFIED**。`MODIFIED` 要求 delta 标题与主规格逐字一致，无原块时归档会直接报 `header not found`，所以只能改 **ADDED**。

**根因不是笔误，是坐标系混用**：§3.1 的「变更类型」列写的是「**相对 V4.0 文档**」的关系（V4.0 有原文，V5.3 改了它 → 记为修订），而归档校验看的是「**相对 `openspec/specs`**」的关系（库里没有 → 只能 ADDED）。两者在「V4.0 继承条且从未落库」这种情况下必然打架。

逐行核对全部 `MODIFIED` 行：

| 编号 | 规划标注 | 主规格实际 | 结论 |
|---|---|---|---|
| `KERNEL-002` | MODIFIED | 存在 | ✅ |
| `P1-WRITE-004` | MODIFIED | 存在 | ✅ |
| `RT-001` | MODIFIED | 存在 | ✅ |
| `AI-002` | MODIFIED | 存在 | ✅ |
| `PSCALE-004` | MODIFIED | **不存在** | ❌ 已改 ADDED（C24） |
| `STO-007` | MODIFIED | **不存在**（`workload-storage-control-plane` 仅 001~006） | ❌ **C23 须改 ADDED** |
| `STO-008` | MODIFIED | **不存在** | ❌ **C23 须改 ADDED** |
| `STO-009` | 保留 | **不存在** | ❌ **C23 须改 ADDED**（「保留不动」是文档间关系） |

**处置**：本轮只改 `PSCALE-004` 一行（C24 的工作量），把 C23 的三行登记在此，**不顺手改**——否则会让人误以为 C23 已处理。C23 开工时直接按此表落 ADDED，并同步修正 §3.1。

**建议的长期口径**（供评审定夺）：「变更类型」列应改为描述**对 `openspec/specs` 的动作**（ADDED/MODIFIED/不动），V4.0→V5.3 的修订关系另设一列或写在说明里。否则每开一个 V4.0 继承条，都要重新判断一次，且错法一致。

### 5.13 C23 兑现了 §5.12，同时暴露两处新缺口

**一、§5.12 的判据首次制度性落地（2026-12-11 归档实测通过）。** C24 只改了自己那一行（`PSCALE-004`），C23 一次把剩余三行全部按 ADDED 落库并顺利归档（`+3, ~0, -0`）：`STO-007`、`STO-008`（原标 MODIFIED）、`STO-009`（原标「保留」）。三条与主规格的关系完全一致——`openspec/specs/workload-storage-control-plane` 只有 `STO-001`~`006`，V4.0 有原文、V5.3 做了修订或声明保留，但**本库从未落库**。结论：§5.12 的判据可用，且「保留不动」这一类同样适用（「不动」是文档间关系，落库动作仍是 ADDED）。

**二、C23 的交付名承诺了规格里没有的东西。** 规划 §5.3 给 C23 定的交付名是 `deliver-storage-data-services`（补 V3.9.0 `absorb-macrosan-storage` 的缺），但需求表只登记 `STO-007/008/009` 三条，逐条看是「后端接入与模板映射」「后端侧配额与 QoS」「工作空间配额动态供给」——**零条定义数据服务**（快照、克隆、复制、双活、EC、自动分层；V4.0 第 1040 行把它们列为「可选能力，不进 T1 默认范围」）。V5.3 第 1328 行的修订句里出现了「阵列数据服务采用相应扩展接口」，但需求表**没给它编号**。

处置：不补造（与 §5.7 同口径——杜撰上游键只会制造假可追溯性）。**评审需定夺**：把交付名收窄为 `deliver-storage-ingress-and-quota`，还是先在 V5.3 需求表为数据服务补编号再补需求。

**2026-12-17 建议（待评审）**：倾向第一选项——交付名收窄为 `deliver-storage-ingress-and-quota`（名称与已归档 `STO-007~009` 一致，不做假承诺）；数据服务另立编号与需求须 V5.3 补表后另起 change，不在本批硬塞。理由：交付名是给实施与验收看的，名称承诺了规格里没有的范围，会让「验收通过」与「承诺内容」错位。

**三、`STO-009` 这条「保留不动」带进一个未定义行为。** V5.3 把它列入「V4.0 文档内 Requirement：保留不动」三条之一（另两条 `COST-001`、`BLUE-006`），本 change 因此**一字不改**（正文、2 个 Scenario、Traceability 全保留；`STO-002`/`OP-002` 在本库都有定义，连元数据修正都不需要）。但逐条核对判据时发现：它要求「缩容 SHALL 校验实际用量」，而实际用量在 `STO-003` 里**允许是 `Unknown`/`NotReported`**。

于是「用量不可知时缩容该不该拒绝」没有答案——全拒伤可用性，全放则可能把配额降到用量以下，直接违反同一条的「SHALL NOT 导致数据不可访问」。本 change 不改正文（保留条的意义就在这里），把缺口登记为待确认，收口位置有三：交付 change 里补一条「不可知时须显式确认」／另起需求（需 V5.3 补编号）／写进 Conformance 定「不可知即拒绝」。**在此之前实现方不应自行选择任一极端。**

**2026-12-17 建议（待评审）**：倾向第一种收口——在交付 change 中补一条「用量不可知时缩容须显式确认，且不得把配额降到已知用量以下」。它是三种收口里唯一不新增需求编号、不依赖 V5.3 补表、且同时满足「不伤可用性」与「不违反 SHALL NOT 数据不可访问」的选项；另两种（另起需求需补编号；Conformance 定「不可知即拒绝」）留作备选。

### 5.14 `production-platform-hardening` 的 0/80 是台账失真，实测约 10% 严格完成

W3 的 GPU-free 部分已随 C23 全部收账，瓶颈转到 R0。但「0/80」这个读数**不能直接当结论**——逐章抽样取证后发现代码侧已有相当实现，只是从未回写任务。

**一、抽样取证结果（12 章覆盖）**

| 任务 | 声称状态 | 实测证据 | 判定 |
|---|---|---|---|
| 1.1 门禁 reason codes 与 `productionAuthorized` | `[ ]` | `cmd/hnbctl/internal/cli/run.go:649` 有 `productionAuthorized: !opts.functionalTest && executed`；`collect.go` 有 `reasonCodes` | ✅ 已实现 |
| 1.3 验收报告模板 | `[ ]` | `docs/acceptance/` 有 `production-evidence-grading.md`、`production-closure-register.yaml`、`registry.yaml` | ✅ 已实现 |
| 2.1 六个组件 PDB | `[ ]` | `deploy/charts/hnb/templates/availability.yaml` 覆盖 **19 个组件**（条件生成 `replicas>=2`），超出任务要求的 6 个 | ✅ 超额实现 |
| 2.2 anti-affinity / topologySpread / priorityClass | `[ ]` | 18 个 chart 的 `deployment.yaml` 均含 | ✅ 已实现 |
| 5.1 Provider runtime SDK | `[ ]` | `pkg/providerruntime/` 有 `contract.go`/`runtime.go`/`auth.go`/`health.go`/`httpserver.go` + 测试 | ✅ 已实现 |
| 11.1 manifest 签名与过期字段 | `[ ]` | `pkg/core/manifest.go` + `manifest_test.go` | ✅ 已实现 |
| 2.3 Alertmanager 3 副本 | `[ ]` | `values.yaml` 中 `alert-manager.enabled: false`、`replicaCount: 1` | ❌ 未实现 |
| 2.5 单点清单与 fail-closed | `[ ]` | 全仓 `singlePoint`/`single-point` 零命中 | ❌ 未实现 |
| 4.5 Kyverno/OPA 准入策略 | `[ ]` | `deploy/` 下 `kyverno`/`ClusterPolicy`/`gatekeeper` 零命中 | ❌ 未实现 |
| 6.1~6.3 CRD 与投影 | `[ ]` | 全仓 `CustomResourceDefinition` **零个**，无 `deploy/crds/` | ❌ 未实现 |
| 6.5 / 7.1 Argo-Flux、OTel | `[ ]` | 均零命中 | ❌ 未实现 |
| 8.x 容量基准 | `[ ]` | 无 benchmark harness、无 perf 脚本 | ❌ 未实现 |
| 3.3/3.5/3.6/3.7 备份执行器 | `[ ]` | `cmd/backup-worker/main.go` 只有 `backup-postgres` **一个角色**，etcd/NATS/Harbor/secret 均无 | ❌ 仅 1/5 |
| 12.1 feature flags | `[ ]` | `featureFlag`/`FeatureFlag` 零命中 | ❌ 未实现 |

**二、实测完成度**

| 判定 | 项数 | 说明 |
|---|---|---|
| ✅ 已实现（有可运行代码/配置且覆盖核心行为） | **8** | 1.1、1.3、1.5、2.1、2.2、5.1、11.1、12.5 |
| ◐ 部分（有骨架或单场景，缺关键部分） | **21** | 1.4、2.4、2.7、2.8、3.1、3.4、3.8、4.1、4.3、4.4、4.6、4.7、5.5、7.3、9.1、10.1~10.3、10.5、11.2、11.4 |
| ❌ 未实现（代码库零命中） | **47** | 含第 6 章全部 7 项、第 8 章全部 6 项、第 7 章 5 项 |
| ⛔ 需真实集群/演练（非代码问题） | **4** | 2.6 HA3N 演练、3.10 干净目标恢复、7.6 60s/72h、9.6 Fleet 验收 |

**严格完成度 = 8/80 ≈ 10%**；把「部分」算进去约 **36% 有证据**。结论：R0 **确实没过**（`productionAuthorized=false` 站得住），但「什么都没做」是错的——真实形态是「**做了约一成半，台账一条没回写**」。

**三、失真集中在哪**

三处高密度实现（`availability.yaml` 19 组件 PDB、`pkg/providerruntime` 全套 SDK、`pkg/core/manifest.go` 签名）都是**早在 R0 change 立项前就存在**的代码。任务清单写于规范期，把「待补齐」按当时的仓库状态列了一遍，之后代码前进而清单没动。所以这份台账的准确率随时间**单调下降**，不是某一次漏勾。

**四、处置口径**

1. **不改 80 项勾选**。逐项回写需要每项都取证，本轮只做了抽样（覆盖 12 章各 1~2 项）；未取证的项一律不动，避免用抽样结论批量打勾——那正是本批反复避免的动作。
2. **不改 R0 的 delta 语言**。它是全库唯一一份英文 delta（其余 17 个归档件 + 5 个活跃规格 change 全中文），但翻译 12 条 / 24 个 Scenario 有语义漂移风险，且 R0 的归档时机是 12.6（门禁全过后），现在翻译收益不明。**登记为待评审项**。
3. **已补 `## Purpose`**（原文件缺失，归档会写入 `TBD - created by archiving change` 占位）。Purpose 用中文写，含三条核心判据与边界句（不定义各业务平面功能行为、不定义发布流水线）。
4. **R0 的真实缺口按章排序**：第 6 章（CRD 投影，7 项全空，且无任何 CRD 基础设施）、第 8 章（容量证据，6 项全空）、第 5 章余项（scaffold、多角色二进制、迁移文档）、第 3 章余项（4/5 备份执行器）、第 4 章（准入策略与 OIDC 实现）。这四块是「写代码」而不是「补台账」。

### 5.15 R0 6.1 落地暴露「发布路径」与「事实缺口」两件事

**一、CRD 放在 `crds/` 会变成「装进包里但永不安装」**

`helm template` 默认不渲染 `crds/`，只有显式 `--include-crds` 才输出；而 `cmd/hnbctl/internal/toolkit/render.go:246` 的渲染命令是
`helm template <release> <chart.tgz> --namespace <ns> -f <overlay> -f <bindings>`，**没有**这个开关。所以 CRD 只能放在
`templates/`，由 `.Values.crdProjection.enabled` 控制；`PlatformApplier` 的 `kubectl apply` 每次安装/升级都会重新 apply schema，
不存在「首装生效、之后陈旧」。卸载安全靠 `helm.sh/resource-policy: keep`（投影全可重建，但没理由连带删 schema 与 finalizer 状态）。

这条结论对后续所有「新增 CRD」的动作都成立，已写入 `docs/deployment/declarative-projection.md` §2。若哪天改用 `crds/` + `--include-crds`，
必须同步改 `render.go`，而 `deploy/charts/hnb/crdvalidate` 里那条「存在 `crds/` 目录即失败」的断言会成为提示。

**二、五个 CRD 的事实缺口必须显式留空，不能预埋**

- `operations` 表**没有** `trace_id` / `phase` / `failure_class` / `policy_decision` 四列（`design.md` 的 Data Model 写的是「增加」，即尚未落地），
  故 `HnbOperation` 不投影它们，等 `HARD-007`（7.2）与 6.6 落列后增量补入；
- `backup_policies` 只有 `status`/`backup_method`/`next_backup_at`，仓库绑定、加密密钥引用、`retain_until` 属 `HARD-003`（3.1/3.2），同样不预埋；
- `HnbRelease` 不投影镜像 tag：发布身份是 `manifest_digest`，tag 可变。

预埋空字段会让 schema 名正言顺地接受一个事实无法支撑的取值，与「登记断言不等于实现」同一条纪律。

**三、三处重名先登记，别在评审里当成同一件事**

1. `RuntimeTarget` 是仓库里**第五个**同名概念（另有 `pkg/core/target.go`、`pkg/network/types.go`、
   `cmd/platform-api/internal/store/store.go`、`staging/api/types.go`），CRD 是投影读模型，不取代任何一个；
2. `HnbMaintenancePolicy`（节点 drain/滚动升级，迁移 116）与告警的 `maintenance_windows`（静默通知，迁移 003）**无关**；
3. `HnbRelease`（应用市场发布事实投影）与 §5.9 待定夺的 `CompositionRelease` 无映射关系。

**四、作用域选了 Namespaced，不是 Cluster**

平台目前没有稳定的租户控制命名空间（`namespace_mapper.go` 做的是工作负载级映射，部署时才建 k8s 命名空间）。要求每租户一个命名空间，
会把 6.1 变成一次租户模型改造。因此投影落在平台命名空间，租户隔离靠 `spec.tenantId` + 名称前缀 `<tenantShort>-<factId>` + RBAC + 「唯一写入者是控制器」。
租户侧读取一律走 Portal/BFF 读模型，不给租户平台命名空间的 `kubectl` 凭据。若将来有租户控制命名空间，`v1beta1` 可改为按租户命名空间分布。

**五、本轮验证的诚实读数**

- `deploy/charts/hnb/crdvalidate`（与 apiserver 同一套 apiextensions 校验，含结构 schema 与每条 CEL 的编译）：**5/5 通过**；
- 负向对照两个：CEL 拼错 `oldSlef` 被拒（证明规则真的在编译）、属性缺 `type` 被拒（证明结构 schema 生效）；
- `test_crds.py` 在 **WSL** 内跑通（helm v4.2.4 + PyYAML 6.0.1）：3/3 通过——五个 CRD 确实出现在 `helm template` 输出、
  不存在 `crds/` 目录、关闭 `crdProjection.enabled` 后只掉 schema 不掉任何工作负载（对应 HARD-012 的 DB-only 路径）；
- **`helm lint deploy/charts/hnb` 是红的，且与本轮无关**：报错在 `postgresql/templates/statefulset.yaml`（默认 values 下
  `$plane.database` 类型错误）。用 `git archive HEAD` 取干净副本复跑，**同样失败**，所以不是本轮回归。但它意味着
  「CI 的 helm 门禁能兜住 CRD」这个假设不成立——CRD 的 schema 合法性只能靠 `crdvalidate` 兜；
- **仍未执行**：`kubectl apply --dry-run=server`（无集群）。「apiserver 接受这份 schema」「CEL 规则在准入时真的会拦」两条都还没有证据；
  控制器（6.2）尚不存在，也没有任何投影对象被真实创建过；
- CI 仍只有 `Helm Lint` 作业，未新增 chart 测试作业——是否扩 CI 属独立决定，未在本轮擅自扩大。

**六、R0 第 6 章进度**

6.1 可勾；6.2（投影控制器）、6.3（重建/陈旧测试）、6.4（GitOps 交接）、6.5（Argo/Flux 兼容与漂移 API）、6.6（策略决策引用）、6.7（反绕过验证）**全部未开始**。
第 6 章从 0/7 变为 **1/7**，整体从 8/80 变为 9/80——仍然远不到 `productionAuthorized`。

### 5.16 R0 6.2/6.3 落地：投影控制器（本轮唯一的真代码）

**一、先补上一件事：6.1 只交付了 schema，没有写者**

CRD 装上了但没有任何对象，`crdProjection.enabled` 只是把 schema 打开。6.2 补的就是这个写者：
`cmd/projection-controller`（新 module）+ 子 chart `charts/projection-controller`。父 chart 默认
`projection-controller.enabled: false`——它需要 CRD 已存在且需要集群写权限，属显式开关。

**二、"单向"用类型保证，不用注释保证**

`projection.Reader` 只有读方法，`facts.Store` 里没有任何 `INSERT/UPDATE/DELETE`；`projection.Writer` 只有
`Get/ApplySpec/ApplyStatus/ListManaged/Delete`，没有能创建 Operation 的方法。所以"投影变成执行真值"这件事
在编译期就不可能发生，而不是靠评审记得住。这比在文档里写十遍"投影不是输入"更可靠。

**三、三个实现选择**

1. **写用 server-side apply + status 子资源**：`fieldManager=hnb-projection-controller`、`Force=true`，
   spec 与 status 分两次 apply。好处是一次 spec 写入不可能覆盖观测结果，且"谁拥有哪些字段"由 apiserver 记账，
   不靠我们自己维护 diff。
2. **幂等用内容摘要**：`provenance.digest` = spec（去掉 provenance）的 sha256。摘要一致且 status 核心一致时
   **不写**；`status.projection.version` 只在真变化时 +1。这样 30 秒一轮不会把对象刷成"永远在变"，
   GitOps 侧也不会看到无意义的 generation 抖动。
3. **身份用 provenance，不用 label**：裁剪前比对 `spec.provenance.controller`。label 只用来缩小 list 范围——
   label 是任何写入者都能贴的，拿它当删除依据等于把删除权交给标签。

**四、漂移判据比"digest 不一致"多一条**

只比对 `provenance.digest` 抓不到"改了字段但 digest 没动"的手工篡改，因为 digest 字段本身没变。
所以判据是"对象内容**自己**再算一遍 sha256，与它记录的 digest 比"。这一条同时把 6.7 想验的反绕过提前变成了
可测的东西：被篡改的对象下一轮就被纠正并记录漂移，而纠正过程不产生任何 Operation（类型上做不到）。

漂移在恢复一致后**整体移除**，不留 `detected: false` + 旧时间戳这种"半条记录"。

**五、一个必须纠正的事实错误（6.1 遗留）**

6.1 的 CRD 注释与本文 §3 表都写了 `HnbOperation` 连接 `intent_commitments`。**库里没有这张表**：真实表名是
`runtime_intents`（迁移 025 建表，053 补 `commitment_action`/`accepted_status`/`response_http_status`），
"intent commitment" 是概念名不是表名。已改注释与文档。这是"抄概念名当表名"的典型错误，静态校验（下面第 6 条）
本来能拦住它——前提是先拿真实 DDL 当基准，而不是拿设计文档当基准。

**六、SQL 没有在真库跑过，这是本轮最大的未验证项**

本机 `ppts_app` 对 `public` 没有 CREATE 权限，也没有 postgres 超级用户口令，所以迁移装不进临时库，
9 条查询一次都没在真实 PostgreSQL 上执行过。替代做法是**逐表静态核对**：把 9 条查询里所有 `别名.列` 与
裸列，对照迁移 DDL 的 `CREATE TABLE` + `ALTER TABLE ... ADD COLUMN` 逐列比对，全部存在。
这能拦住列名拼写与"列还没加"这类错，但拦不住类型不匹配、`DISTINCT ON` 的 ORDER BY 约束、数组/JSONB 扫描
这类只有执行才暴露的问题。**未执行就是未执行，不折算成通过。**

**七、验证读数**

- `cd cmd/projection-controller && GOWORK=off go test ./...`：18 个用例通过；
- 其中 `TestRenderedObjectsSatisfyCRDSchema` 把控制器**真实会写出的对象**（经 JSON 往返，整数变 float64）
  拿去跑 chart 里那五份 CRD 的 structural schema，五类全过；负向对照三个（枚举越界、缺 `tenantId`、
  digest 形状错）都被拒。这是 6.1 留下的"没有 apiserver 准入"缺口的离线替代，不是等价物；
- WSL 内 `python3 -m unittest test_candidate_components.WholeChartDigestTests`：22/22，新子 chart 满足
  整包断言（digest 固定、非 root 65532、`fsGroupChangePolicy`、Secret 挂载 0440、`DB_DSN` 走 `existingSecret`）；
- **未执行**：真库执行 SQL、真集群准入（SSA 字段归属 / status 子资源 / CEL 准入拦截）、`go test -race`
  （本机无 cgo）、`docker build`（本机无 docker CLI）。

**八、进度**

第 6 章由 1/7 变 **3/7**（6.1/6.2/6.3），整体由 9/80 变 **11/80**。6.4（GitOps 交接）、6.5（Argo/Flux 兼容与
漂移 API）、6.6（策略决策引用）、6.7（反绕过验证）未开始；其中 6.7 的一半论证已经由本轮的类型约束与篡改测试
提前给出，但**没有集群级 e2e**，不算完成。

### 5.17 R0 6.4/6.5 落地：GitOps 交接契约与漂移 API

**一、交接单位选 `applications`，不选 `releases`**

`releases` 只说"发布了什么"，`applications` 才说"谁把它部署到哪个命名空间"——`namespace`、
`tenant_id`、`operation_id`、`runtime_intent_id` 都在后者（迁移 023/025）。以 release 为单位
会渲染出一份没有 destination 的交付包。另有一处方向性差异：`applications.tenant_id` 是**部署方**
租户，不是发布方，所以新查询不 join `publishers`，与既有 `Releases()` 相反。

**二、拒绝规则里有半条 6.7**

`Render` 在 9 类条件上直接拒绝，其中一条是"没有 `operation_id` 或 `approved_by` 就拒绝"。这不是
文档约定：GitOps 路径想绕审批，**根本渲染不出 bundle**。"投影变成执行真值"在 6.2 是靠类型
（`Reader` 无写方法）保证的；"GitOps 绕过审批"在这里也是靠渲染前置条件保证的，同一个思路。

**三、摘要语义刻意只覆盖记录、不覆盖 YAML 字节**

`digest` = 记录（去自身 `digest`）规范化 JSON 的 sha256；对象由记录确定性渲染（无时钟、无随机、
无 map 序），所以记录相同必然字节相同。要覆盖 YAML 字节就得把摘要写进 YAML，那是自指循环。
这条边界写进文档，免得后来者以为 digest 能证明"文件没被改过"。

**四、上游版本是硬约束，而且是踩出来的**

最初按 Flux 2.4.x 写成 `source.toolkit.fluxcd.io/v1`，拉 `source-controller v1.4.1` 的 CRD 才发现
那个版本**只服务 `v1beta2`**，`v1` 要 source-controller `v1.5+`。最终三个 apiVersion 都是各自
上游版本里**唯一 served** 的：argo-cd `v3.6.6`→`argoproj.io/v1alpha1`、helm-controller
`v1.7.3`→`helm.toolkit.fluxcd.io/v2`、source-controller `v1.10.3`→`source.toolkit.fluxcd.io/v1`。
schema 原样 vendor 进 testdata，附来源/版本/sha256/重取命令。

**一个 schema 上限的实测**：`HelmRelease` 的结构 schema **不要求** `chartRef`，去掉它 schema 照样
通过，要求由控制器运行期强制。所以"过 schema"是兼容性上界，不是"一定跑得起来"的证明。这条比
"测试通过"更值得记。

**五、漂移 API 的核心是区分"没查到"与"没漂移"**

`GET /api/v1/drift` 载荷里 `read:false` 与 `drifts:[]` 是两个字段。交付控制器 API 不服务、未开启、
或 pass 失败时，每个单元落 `unassessed` 并带原因，**不会**报成 `in-sync`。一个全绿看板覆盖一次
没跑过的检查，是这个功能最坏的失败模式。

判据优先序：`refused`（过不了契约，没得比）→ `unassessed` → `missing` → `source-drift`
（`targetRevision` 不是已批准 digest，含被改成 tag）→ `bundle-drift`（注解指向另一份 bundle）
→ `out-of-sync` → `unknown` → `in-sync`。刻意不判断 `status.sync.revision`（OCI digest 在该字段
的表示语义本环境未核实）、不判断健康度含义、不做 Flux 漂移（`flavor=flux` 直接落 `unassessed`
并说明原因，而不是假装支持）。

**六、验证读数**

- `go test ./internal/gitops/`：渲染确定性、摘要绑定审批与交付、9 条拒绝规则、6 个漂移状态、
  Argo reader 映射、缺资源映射——全过；
- 上游 schema 兼容：3 个对象全过，2 个负向对照被拒；
- `go test ./internal/httpapi/`：200/404/422/400/405、`X-Hnb-Bundle-Digest` 头、`readyz`——全过；
- 子 chart `helm template`：两个新 env 与可选只读 ClusterRole 渲染正确；
- **未执行**：任何真实 Argo CD 实例、任何真实 apiserver 准入、11 条 SQL 对真库执行（本机无
  superuser，仍只做逐列静态核对）。没有集群级 e2e，6.7 只完成了"静态一半"。

**七、进度**

第 6 章 **3/7 → 5/7**（6.1~6.5），整体 **11/80 → 13/80**。剩 6.6（策略决策引用进审计与 Operation
状态）与 6.7（集群级反绕过 e2e）。`productionAuthorized` 仍 false。

## 6. 分批执行建议

**已完成并归档（2026-12-11）**

1. C01 `define-v5-architecture-decisions` → `archive/2026-12-11-define-v5-architecture-decisions`。合并结果：`platform-kernel` +1（`KERNEL-023`）、~2（`KERNEL-002`、`P1-WRITE-004`）；`runtime-target` ~1（`RT-001`）。
2. **W1 三块地基**全部归档：
   - **C02a** `define-minimal-pack-provider-contract` → **新建** `extension-runtime`（`PACK-001/002/004/005/006`）、**新建** `read-model-contracts`（`READ-001`）、`provider-conformance` +1（`PROV-011`）；
   - **C03a** `define-minimal-workload-resource-contract` → **新建** `unified-compute`（`COMPUTE-001`）、`identity-tenancy` +1（`TENANT-011`）；
   - **C04a** `define-durable-intent-handoff` → `composition-operation` +3（`OP-010/011/012`）。
3. **C04** `harden-operation-handoff` → `composition-operation` +2（`OP-013`、`OP-014`）、`provider-conformance` +1（`PROV-012`）。
4. 五项**不涉及任何 GPU 与调度**，未占用 R0 门禁资源。
5. **归档后实测**：`validate --all` → **40/40 全绿**；`validate --all --strict` → **0 个 `[ERROR]`**、31 条长度 WARNING；16 个新增 ID 在主规格各命中 1 次、**无重复**；`openspec/specs/` 内 **0 处** `TBD - created by archiving change` 占位。

**待关闭的遗留**：五个 change 的 `tasks.md` 中"规格评审"与"边界核对"类任务是**人工签署项**，tool 不由判定，archive 分别报 12/18/12/14/17 项未完成。本轮只完成了机器可判定的部分（结构合规、Scenario 覆盖、Traceability 有效、MODIFIED 标题与 Scenario 保留）。这些须由评审人逐条确认后勾选，**不得为关账而批量打勾**。

**下一步（按 §4.2 关键路径）**

1. ~~**C02 `harden-capability-pack-runtime`**~~ ✅ **已归档 2026-12-11**（`PACK-003`、`PACK-007~009`，`extension-runtime` 现有 9 条）。
2. ~~**C08 `define-model-serving-contract`**~~ ✅ **已归档 2026-12-11**——`AI-002` MODIFIED（收窄为目录+归属+引用）、`AI-010` ADDED（四对象单向引用链 + 撤回不静默停服）、新建 `model-serving`（6 条）。**§7 登记的「`AI-002` 与 `AI-010` 语义重叠」已闭合**。
3. ~~**C09 `define-ai-workload-contract`**~~ ✅ **已归档 2026-12-11**——新建 `ai-workload`（4 条）。`JOB-004`/`JOB-006` 为**规划内缺口**，已在 Purpose 与 §3.2 双处标注归属（C11/C14、C15）。
4. ~~**C10 `define-dataset-and-lineage-contracts`**~~ ✅ **已归档 2026-12-11**——新建 `data-asset-governance`（`AI-007` 不可变版本与删除保护、`AI-011` 血缘与开放交换）。**本条含一处能力归属偏差**（`AI-007`/`AI-011` 移出 `ai-extension`），已记入 §5.5，并连带把 C14 的 `AI-008` 也改到同一 capability。
5. ~~**C11 `define-training-outcome-and-recovery`**~~ ✅ **已归档 2026-12-11**——`AI-009`（训练产出登记为候选，5 Scenario，`ai-extension`）、`JOB-004`（失败分类与恢复决定，6 Scenario，`ai-workload`）。**C09 标注的 `JOB-004` 缺口已闭合**，`AI-010` 的前向引用 `AI-009` 也随之闭合。
6. ~~**C14 `define-checkpoint-and-cache-contract`**~~ ✅ **已归档 2026-12-11**——新建 `checkpoint-recovery`（`CKPT-001` 完整性判定与原子发布、`CKPT-002` 兼容性与保留，9 Scenario）、`data-asset-governance` 追加 `AI-008`（缓存与分发 Runtime，4 Scenario）。**C11 刻意留白的 `CheckpointRecord` 已补上**，`JOB-004` 的三处"complete 且校验通过"首次有定义可指。**新建 capability 属规划补白**，已记入 §5.6。
7. ~~**C16 `define-model-estimation-benchmark-and-cache`**~~ ✅ **已归档 2026-12-11**——`model-serving` 追加 `SERV-009`（资源估算与实测校准，6 Scenario）、`SERV-010`（权重缓存与分发分层，5）、`SERV-011`（Benchmark 与性能知识，7）。**权重缓存与 `AI-008` 数据缓存的淘汰语义首次分开**；Benchmark 被钉死为任务型且不得扩展 `JOB-001` 的 `task` 枚举。**`SERV-010`/`011` 属规划编号补白**（原只登记 `SERV-009`），且 V5.3 侧无需求编号，已记入 §5.7。归档后 `model-serving` 共 9 条 / 30 Scenario，三条按 009→010→011 升序落库（**天然正确、未重排**），Purpose 已补描述性修正（不含行为变更）。
8. **C05 `define-capability-composer-contract`** ✅ **已归档 2026-12-11**——`extension-runtime` 追加 `PACK-010`（能力求解与可重现最小满足集，6 Scenario）、`PACK-011`（组合锁定与运行期解耦，6）、`PACK-012`（离线组装确定性与外部组件边界，6）；归档后 `extension-runtime` 由 9 条变 12 条、`PACK` 编号 001~012 连续无跳号。**把一个按需规划器钉死在运行链之外**（`HNB53-R11`/`A53-10`），**AI 不得授权组合变更**，**离线不得跳过签名与 SBOM**。核查中发现两处规划自身问题：W3 波次表与关键路径都跳过 `C03`（§5.8），`CompositionRelease` 有三个出处、三种字段需求（§5.9）。**归档前须改写 `extension-runtime` 的 Purpose**——负清单里「不定义组装求解」将在归档后变成错误陈述（tasks 5.3）。**已执行**：Purpose 已并入组合阶段定义、负清单换为 `provider-conformance`/`read-model-contracts`/`app-market`。
9. **C03 `define-unified-compute-contracts`** ✅ **已归档 2026-12-11（范围大幅收缩）**——`identity-tenancy` 追加 `TENANT-009`（默认拒绝的系统例外与可审计放行，6 Scenario）、`TENANT-010`（目标能力按版本与子特性协商，6）。**原定的「增强资源规格与配额视图」已被吃掉**：三级配额链 → `TENANT-011`（C03a）、类型封闭与裸金属供给 → `RT-001`（C01）、资源规格视图 → C17 的 `COMPUTE-004/005`（§5.10）。**`COMPUTE-002`/`003` 不再单设**。另清理 **13 行指向退役编号 `TENANT-001~004` 的悬空 Traceability**（4 个 capability，validator 查不出，属假可追溯性）。**已执行**：`grep -rn "TENANT-00[1-4]" openspec/specs/` 零命中。
10. **C17 `define-instance-template-and-spec-view`** ✅ **已归档 2026-12-11（仅「模板先行」，见 §5.11）**——`unified-compute` 追加 `COMPUTE-004`（资源规格视图与实例模板，6 Scenario）、`service-blueprint` 追加 `BLUE-006`（黄金路径模板与自服务供给，V4.0 原文保留，2 Scenario）。**`COMPUTE-004` 把「不得引入 `ComputeInstance`」写成正文守门条款**，是 V5.3 §5.7 减法结论的唯一硬化点；模板分类写成**可扩展声明**而非枚举（V4.0 §4.11 的硬编码教训）。**两处缺口登记**：`COMPUTE-005`（联合预留/租约/跨集群）依赖 C06/C07/C13 未产出；**`Application` 在规格库零定义**（§5.11），本 change 以「既有工作负载对象」措辞回避单方面定义。
11. **C24 `harden-in-place-resource-adjustment`** ✅ **已归档 2026-12-11**——`profile-scaling` ADDED `PSCALE-004`（原地垂直调整的实证判据与回退，6 Scenario）。**这是本库第一次落库这一条**：V4.0 有原文、V5.3 改了正文，但 `openspec/specs` 里从来没有它，规划却标成 MODIFIED。**把「接口返回成功 ≠ 容器没重启」写成硬判据**（证据是容器 ID/启动时间，不是 `restartCount`）；**原地调整不得绕过配额与护栏**（不新建 Pod 最容易成为不记账的扩容量）。核查连带发现 `STO-007/008/009` 三条同样「标 MODIFIED/保留、实则不存在」，已记 §5.12——**C23 已按该判据把三条全部改 ADDED 并落库**（见第 12 项）。
12. **C23 `define-storage-ingress-and-quota-contracts`** ✅ **已归档 2026-12-11**——`workload-storage-control-plane` ADDED `STO-007`（通用存储后端接入与可配置映射，6 Scenario）、`STO-008`（后端侧配额与 QoS 联动，6）、`STO-009`（工作空间存储配额动态供给，V4.0 原文 2 Scenario，一字未改）。**把 `STO-007` 从「三类接入模式」拆成两个正交维度**（接入机制 × 访问形态）——原文隐含「块=CSI、文件=原生」，实现会把文件做成原生挂载旁路，那条路径脱离 `STO-004` 的 Operation 与 `STO-003` 的容量上报，而共享文件系统恰恰最易超卖。**`STO-008` 要求配额强制生效必须有后端证据**（接口返回成功≠已生效），与本批 `PSCALE-004`/`TENANT-010` 同一主题。**三条均按 §5.12 判据改 ADDED**，是该判据的首次制度性落地。两处新缺口见 §5.13（C23 交付名含「data services」而规格零条；`STO-009` 的用量不可知判据）。
13. **R0 `production-platform-hardening` 完成首次实现侧审计**（未归档，未勾选任何任务）——补齐缺失的 `## Purpose`（原文件无此节，归档会写 `TBD` 占位）；逐章抽样取证后发现 **0/80 是台账失真**：实测 **8 项已实现 / 21 项部分 / 47 项未实现 / 4 项需真实集群**，严格完成度约 10%。高密度实现（19 组件 PDB、`pkg/providerruntime` 全套 SDK、`pkg/core/manifest.go` 签名）**均早于本 change 立项**，是清单未随代码回写而非某次漏勾。真实缺口集中在**第 6 章 CRD 投影（全仓零个 `CustomResourceDefinition`）、第 8 章容量基准、第 3 章 4/5 备份执行器、第 4 章准入策略**。详见 §5.14。
14. 第 1~12 项均为**纯规格设计**，不涉及代码、镜像与 GPU，未占用 R0 门禁资源；第 13 项为**只读取证**，同样未动代码与集群。

15. **R0 6.1「CRD schema 定义」已交付（本轮唯一的代码侧交付，非规格）**——五个 CRD 落在 `deploy/charts/hnb/templates/crd-*.yaml`
    （`platform.hnb.io/v1alpha1`、Namespaced、`status` 子资源、`keep` 注解），枚举逐字取自 PG `CHECK`；放在 `templates/` 而非 `crds/`
    是因为 hnbctl 的 `helm template` 不带 `--include-crds`（否则「装进包里、永不安装」）。只投影事实列：`trace_id`/`phase`/`failure_class`/`policy_decision`、
    备份仓库/加密/`retain_until`、release 镜像 tag 一律**不预埋**。验证：`crdvalidate` 5/5 通过（与 apiserver 同一套 apiextensions 校验），
    两个负向对照被拒；`test_crds.py`、`helm lint`、`kubectl apply --dry-run=server` **均未执行**（本机无 helm/PyYAML、集群侧无环境）。
    R0 第 6 章由 0/7 变 1/7，整体 8/80 → 9/80，`productionAuthorized` 仍为 false。详见 §5.15 与 `docs/deployment/declarative-projection.md`。

16. **R0 6.2/6.3「投影控制器」已交付（第二轮真代码）**——`cmd/projection-controller` 从 PostgreSQL 事实写
    `platform.hnb.io` 五类 CR，server-side apply + status 子资源，内容摘要做幂等，provenance 做身份；
    每轮全量重读，删对象即重建。RBAC 是命名空间级 Role，只碰五类 CR 与 `/status`。
    验证：18 个用例通过（含"渲染对象过 CRD schema"与三个负向对照）、WSL 内整包 chart 断言 22/22、9 条查询逐列
    对照 DDL 全部命中。**未执行**：真库跑 SQL、真集群准入、`-race`（无 cgo）、`docker build`（无 docker CLI）。
    第 6 章 1/7 → 3/7，整体 9/80 → 11/80，`productionAuthorized` 仍为 false。详见 §5.16。

17. **R0 6.4/6.5「GitOps 交接契约 + 漂移 API」已交付（第三轮真代码）**——`cmd/projection-controller/internal/gitops`
    把 `applications` 一行渲染成摘要固定的交付包（Argo `Application` / Flux `OCIRepository`+`HelmRelease`），
    9 条拒绝规则含"无已批准 Operation 即拒绝"；`/api/v1/drift` 报投影漂移与交付漂移，且用 `read:false`
    区分"没查到"与"没漂移"。兼容性测试对 3 个上游版本的真实 schema 校验，带 2 个负向对照。
    **未执行**：真实 Argo、真实 apiserver 准入、真库执行 SQL。第 6 章 3/7 → 5/7，整体 11/80 → 13/80。
    详见 §5.17 与 `docs/deployment/gitops-handoff.md`。

**暂缓（须 R0 门禁后）**

1. C06a 起的一切加速器与调度类 change。理由：R0 的 `production-platform-hardening` **台账记 0/80、实测 8/80（严格 10%，见 §5.14；6.1 落地后 9/80，见 §5.15；6.2/6.3 落地后 11/80，见 §5.16；6.4/6.5 落地后 13/80，见 §5.17）**、`productionAuthorized=false`，此时把工程资源转向 GPU 会直接推迟生产授权。
2. C08/C09 的**实现**可暂缓，但**规格设计**应尽早完成——因为 `AI-002` 的 MODIFIED 与 `SERV-*` 的边界一旦定错，后续 C08b/C16 会连锁返工。

**不建议做**

1. 同时开启超过 3 个 W3 change。当前 6 个活跃 change（全部为生产类，**无待评审规格 change**）中有 3 个完成度低于 10%，再加并行会重演"代码走在前、台账判在后"。

## 7. 风险登记

| 风险 | 影响 | 缓解 |
|---|---|---|
| R0 门禁长期不过，R1 之后全部悬空 | 方案与实现持续分叉 | C01 只改规格不动代码，可独立完成；W2 起设"R0 未过则只做规格不做实现"门 |
| `AI-002` 与 `AI-010` 语义重叠未处理 | 模型域 spec 漂移，C08 与 C16 返工 | **已闭合**（C08 `define-model-serving-contract`）：`AI-002` MODIFIED 收窄为目录/归属/引用并写入互斥边界句，`AI-010` 不重列对象清单 |
| 国产加速器认证被"按型号认证"稀释 | 客户预期落空 | `ACCEL-007` 要求认证目录逐型号登记，且 `ACCEL-004` 强制拒绝并给原因码 |
| `KERNEL-002` 放宽被误读为无约束 | 出现真实双写与状态抖动 | C01 三条封口条件；`PROV-011` 未注册即旁路 |
| 27 个 change 超出团队吞吐 | 全部半成品 | 波次上限 3 个并行；每波次结束归档后再开下一波 |

---

## 附：本批已产出

### C01 `define-v5-architecture-decisions`（W0，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `openspec/changes/define-v5-architecture-decisions/proposal.md` | C01 提案：Why / What Changes / Capabilities / Impact（含非目标、安全风险、资源预算、退出判据） |
| `openspec/changes/define-v5-architecture-decisions/design.md` | 四类路径模型、三条封口条件、替代方案取舍、专项评估、ID 查册结论 |
| `openspec/changes/define-v5-architecture-decisions/tasks.md` | 16 项任务（含 11 项 N/A 说明与理由） |
| `openspec/changes/define-v5-architecture-decisions/specs/platform-kernel/spec.md` | MODIFIED `KERNEL-002`、`P1-WRITE-004`；ADDED `KERNEL-023` |
| `openspec/changes/define-v5-architecture-decisions/specs/runtime-target/spec.md` | MODIFIED `RT-001` |

### C02a `define-minimal-pack-provider-contract`（W1，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-minimal-pack-provider-contract/proposal.md` | C02a 提案：三项契约是 C01 放宽的必要支撑（谁有资格写 / 扩展以什么形态存在 / 运行态事实源在哪） |
| `.../define-minimal-pack-provider-contract/design.md` | 三对象模型与 `component-units.yaml` 映射方向、`PROV-001`/`PROV-011` 分工、`PACK` 跳号理由、Read Model 不锁存储的取舍 |
| `.../define-minimal-pack-provider-contract/tasks.md` | 20 项任务，含 4 项「与既有要求不重复」的边界核对（`PROV-011`↔`PROV-001`、`PACK-005`↔`PROV-009`、`READ-001`↔`OBS-001/002`、`PACK-006`↔`PROV-002`） |
| `.../specs/provider-conformance/spec.md` | ADDED `PROV-011` 所有权注册与冲突处理（5 Scenario） |
| `.../specs/extension-runtime/spec.md` | **新建 capability**：ADDED `PACK-001`/`002`/`004`/`005`/`006`（10 Scenario） |
| `.../specs/read-model-contracts/spec.md` | **新建 capability**：ADDED `READ-001`（4 Scenario） |

**校验结果**：7 个新增 ID 与 `openspec/specs` 零冲突、零重复；14 个 Traceability 上游引用全部有效（`KERNEL-023` 由 C01 delta 承载，属跨 change 引用）；19 个 Scenario 覆盖全部拒绝路径；代码围栏配对正常。

### C03a `define-minimal-workload-resource-contract`（W1，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-minimal-workload-resource-contract/proposal.md` | 提案：`COMPUTE-001` 是纯新增、`TENANT-011` 是规格补课，二者性质不同须分开评审 |
| `.../design.md` | 「统一语言 ≠ 统一 CRD」的四点理由、三级配额链实测证据、**单位映射决策**（CPU 毫核 / Memory·Storage·VRAM MiB / VGPU 百分比）、**零值语义决策**（`0 = 不限额`） |
| `.../tasks.md` | 18 项任务，含 **1.5 现有数据单位取证**（未完成不得评审，否则会按新单位误读旧数据造成静默损坏） |
| `.../specs/unified-compute/spec.md` | **新建 capability**：ADDED `COMPUTE-001`（4 Scenario） |
| `.../specs/identity-tenancy/spec.md` | ADDED `TENANT-011`（5 Scenario） |

**校验结果**：2 个新增 ID 零冲突；6 个引用全部有效；9 个 Scenario。
**关键发现**：配额链在代码中已完整实现（`TenantClusterAllocation` → `Workspace.Quota` → `NamespaceQuotaFitsAllocation`，含工作空间总和比对租户额度），但主规格无任何配额条款；且 `core.Quota` 六字段为裸 `int64`、单位完全未定义、`0` 被代码当作「不限额」却从未记录。

### C04a `define-durable-intent-handoff`（W1，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-durable-intent-handoff/proposal.md` | 提案：三条都是 C01 放宽的必要配套（`Succeeded` 二义性、API 级幂等缺失、取消后迟到消息复活） |
| `.../design.md` | 三维状态「逐层下沉而非并列」模型、**按路径限定 `Succeeded` 语义的兼容性红线**、幂等两层对比、迟到消息两类对比 |
| `.../tasks.md` | 15 项任务，含 5 项边界核对（`OP-010`↔`OP-003`、`OP-011`↔`OP-004`、`OP-012`↔`OP-007`、`OP-010`↔`READ-001`、`OP-012`↔`PROV-011`） |
| `.../specs/composition-operation/spec.md` | ADDED `OP-010`/`011`/`012`（12 Scenario） |

**校验结果**：3 个新增 ID 零冲突；引用全部有效；12 个 Scenario。
**命名说明**：C01 design 提到的 `deliver-durable-intent-handoff` 即本 change 的规格部分；实现与 `OP-013` 由 C04 的 `harden-operation-handoff` 承接。

### C04 `harden-operation-handoff`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../harden-operation-handoff/proposal.md` | 提案：C01 放宽后三处**判据**缺失（模式运行边界、fencing 分级判定、同步交接成功条件） |
| `.../design.md` | 模式逐级切换的四跳理由表、fencing「为什么只有三级」与 fail-closed 论证、同步/异步判据差异表、`fencingDeclared` 与 `fencingLevel` 必须分列 |
| `.../tasks.md` | 21 项任务，含 6 项边界核对（`PROV-012`↔`PROV-011`、`OP-013`↔`OP-008`、`OP-013`↔`PROV-011`、`OP-014`↔`OP-010`、`OP-014`↔`OP-012`）与 2 项规划回写 |
| `.../specs/provider-conformance/spec.md` | ADDED `PROV-012` 四模式写入边界与切换序列（6 Scenario） |
| `.../specs/composition-operation/spec.md` | ADDED `OP-013` fencing 分级（5 Scenario）、`OP-014` 同步交接判据（4 Scenario） |

**校验结果**：3 个新增 ID 零冲突（`PROV-012`、`OP-013`、`OP-014` 全库零命中）；3 个 Traceability 全部有效；15 个 Scenario。
**设计取舍**：同步超时**刻意不设错误码**——一旦有错误码，客户端会当"可失败重试"，而正确行为是"复用同一 `objectUID` 查询"。此取舍写入 design §8。

### C02 `harden-capability-pack-runtime`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../harden-capability-pack-runtime/proposal.md` | 提案：C02a 定死"扩展是什么"，本 change 补"装好之后以什么形态跑、和谁共处、何时可停、停了怎么恢复" |
| `.../design.md` | 六形态的划分维度（信任边界 × 生命周期）、声明字段缺省值为何全部取保守方向、休眠四条件为何是这四个、恢复必须先对账的理由 |
| `.../tasks.md` | 20 项任务，含 6 项边界核对（`PACK-003`↔`PACK-001`、`PACK-007`↔`PACK-002`、`PACK-008`↔`PACK-005`、`PACK-009`↔`PROV-002`、`PACK-007`↔`PROV-011`、`PACK-008`↔`READ-001`） |
| `.../specs/extension-runtime/spec.md` | ADDED `PACK-003`（4 Scenario）、`PACK-007`（3）、`PACK-008`（4）、`PACK-009`（4） |

**校验结果**：4 个新增 ID 全库零命中（`PACK-003/007/008/009`）；4 个 Scenario 组共 15 个；`validate --type change` → **valid**（1 条长度 WARNING，按 §5.4 口径不阻塞）。
**关键取舍**：① 形态不得按部署时资源余量推断——形态是信任与生命周期属性，同一 Release 在不同环境不该有不同隔离强度；② 声明不完整**不拒绝安装**，但不得参与休眠/按需部署/宿主合并决策，避免存量 Pack 全部卡死；③ 缺省值一律取 fail-closed 方向（`trustClass=high`、`requiredForLiveWorkloads=true`），因为两个方向的误判代价不对称。

### C08 `define-model-serving-contract`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-model-serving-contract/proposal.md` | 提案：`AI-002` 一个 Requirement 装了八件事、`AI-002`/`AI-010` 重叠、推理被隐含绑定训练之后 |
| `.../design.md` | D1~D6：为何收窄而非拆号、四对象单向引用链的三处拒绝点、撤回为何只拦新建、为何不做能力归一化、利用率为何不能作弹性判据、`SERV-004` 为何只写归属 |
| `.../tasks.md` | 22 项任务，含 7 项边界核对（`AI-002`↔`AI-010`、`SERV-001`↔`AI-010`、`SERV-003`↔`OP-010`、`SERV-004`↔`AI-003`、`SERV-005/006`↔`READ-001`、`SERV-002`↔`PROV-011`、`SERV-001`↔`COMPUTE-001`） |
| `.../specs/ai-extension/spec.md` | MODIFIED `AI-002`（3 Scenario，含保留的原「发布外部模型引用」）、ADDED `AI-010`（5 Scenario） |
| `.../specs/model-serving/spec.md` | 新建 capability + `## Purpose`；ADDED `SERV-001`~`006`（各 2 Scenario，共 12） |

**校验结果**：8 个 Requirement / 20 个 Scenario；`AI-010`、`SERV-001~006` 全库零命中，`AI-002` 仅主规格 1 处（MODIFIED 目标）；`validate --type change` → **valid**（2 条长度 WARNING，按 §5.4 不阻塞）。4 个新错误码（`MODEL_REF_NOT_IMMUTABLE`、`MODEL_RELEASE_REQUIRED`、`MODEL_ARTIFACT_NOT_SERVABLE`、`MODEL_RELEASE_REVOKED`、`SERVING_CAPABILITY_UNSUPPORTED`）全库零冲突。
**前向引用说明**：`AI-010` 的 Traceability 含 `AI-009`（训练产出登记）。该前向引用已由 C11 `define-training-outcome-and-recovery` 定义并于 2026-12-11 归档，**现已闭合**；`AI-009` 可在主规格 grep 到定义处。

**关键取舍**：① **不拆 `AI-002` 的编号**——拆号会让 `AI-RUN-01~03`、`AI-GOV-01` 的上游 Traceability 全部失效；改用"正文写互斥边界句"切断与 `AI-010` 的重叠；② 四对象链的价值在**每一跳都有独立可拒绝点**，放开 `ModelService` 直引 `ModelArtifact` 会同时废掉后两跳；③ 撤回**只拦新建引用**、已运行服务默认保持并生成待处置项——防"撤回按钮变生产事故"，同时避免"以为撤回了但线上还在跑"。

### C09 `define-ai-workload-contract`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-ai-workload-contract/proposal.md` | 提案：作业模型空白（`JobSet`/`PyTorchJob`/`Kubeflow`/`Ray`/`MPI` 全 0 命中）导致的三处结构缺口 |
| `.../design.md` | D1~D6：为何 AIJob 不是框架 CR 的包装、`runtimeConfig` 的取舍、`JOB-002` 为何比 `PACK-007` 更严、`JOB-003` 只做映射不加状态、goodput 为何必须与利用率并列、`JOB-004` 为何刻意缺席 |
| `.../tasks.md` | 21 项任务，含 7 项边界核对（`JOB-003`↔`OP-010`、`JOB-003`↔`OP-012`、`JOB-002`↔`PACK-007`、`JOB-002`↔`PROV-011`、`JOB-001`↔`COMPUTE-001`、`JOB-005`↔`READ-001`、`JOB-004` 缺席无悬空） |
| `.../specs/ai-workload/spec.md` | 新建 capability + `## Purpose`；ADDED `JOB-001`（4 Scenario）、`JOB-002`（3）、`JOB-003`（4）、`JOB-005`（3） |

**校验结果**：4 个 Requirement / 14 个 Scenario；`JOB-001/002/003/005` 全库零命中，`ai-workload` 为全新目录；`validate --type change` → **valid**（2 条长度 WARNING，按 §5.4 不阻塞）。
**关键取舍**：① **`JOB-002` 的严格度刻意高于 `PACK-007`**——Pack 装不上会让整个能力不可用（须允许"装了但受限"），而 Provider 缺一个声明维度只影响依赖该维度的作业（可拒绝）；实现时若照抄 `PACK-007` 的宽松口径，`JOB-002` 会退化为建议；② 取消是管理动作、进程退出是运行事实，**合成一个会违反 `OP-010` 并使 `OP-012` 失去判据**；③ goodput = 有效训练产出 / 墙钟时间，**不得用利用率替代**——利用率高而 step 不推进（IO 抖动、通信等待、频繁重启）是常见盲区；④ `JOB-004` 刻意缺席：判据依赖"什么算完整且校验通过的 checkpoint"，属 C11/C14，现在写只能写出无法验收的句子。

### C10 `define-dataset-and-lineage-contracts`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-dataset-and-lineage-contracts/proposal.md` | 提案：三处"规格层面没人回答"——版本不可变缺位、删除会静默打断训练、血缘空白导致无法界定影响范围；含能力归属偏差声明 |
| `.../design.md` | D1 为何新建 `data-asset-governance`、D2 为何拆 Dataset/DatasetVersion、D3 为何不给"latest 解析并记录"、D4 为何拒绝而非软删级联、D5 为何内部血缘才是事实源、D6 为何留墓碑 |
| `.../tasks.md` | 20 项任务，含 6 项边界核对（`AI-007`↔`JOB-001`、`AI-007`↔`STO-001`、`AI-011`↔`AI-010`、`AI-011`↔`READ-001`、`AI-007`↔`COMPUTE-001`、能力归属三处一致）+ 3 项反查 |
| `.../specs/data-asset-governance/spec.md` | 新建 capability + `## Purpose`；ADDED `AI-007`（5 Scenario）、`AI-011`（4 Scenario） |

**校验结果**：2 个 Requirement / 9 个 Scenario；`AI-007`/`AI-011` 全库零命中；`data-asset-governance` 为全新目录；2 个新错误码（`DATASET_VERSION_IN_USE`、`DATASET_VERSION_REQUIRED`）零冲突；`validate --type change` → **valid**（1 条长度 WARNING，按 §5.4 不阻塞）。
**关键取舍**：① **`Dataset` 与 `DatasetVersion` 必须拆**——"不可变"与"可更新元数据（保留策略/访问控制/分级）"必然有不同可变性，合成一个对象时两者冲突；② **不给"latest 自动解析 + 记录解析结果"**——解析发生在提交时刻、记录在另一对象里，两者一旦不同步（重试、并发、记录被清理），审计看到的就是错的那一版，**拒绝比补偿便宜**；③ **删除保护是拒绝而非软删级联**——软删会把故障从"删除被立即拒绝"推迟到"几小时后训练崩在读取上"，且级联删除会让一次误操作摧毁训练与模型血缘；④ **血缘内部为事实源**——OpenLineage 是交换格式不是存储，把外端当唯一记录会在"外端不可用"这个最需要血缘的时刻永久丢记录；⑤ **墓碑不可省**——血缘的用途之一是界定影响范围，删除作业就抹血缘会让"这批模型用哪个作业训的"无法回答。

### C11 `define-training-outcome-and-recovery`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-training-outcome-and-recovery/proposal.md` | 提案：闭环首尾两处空白——训练成功后产出无来源链、失败后无可判定恢复策略；两种朴素策略（一律重试/一律不重试）各自烧钱 |
| `.../design.md` | D1 为何 `AI-009` 落 `ai-extension`、D2 幂等键为何含运行代次、D3 登记失败为何不改判作业终态、D4 分类权归属与非对称缺省、D5 预算按代次且抢占不占用、D6 恢复后验证与"无法验证≠通过"、D7 为何 `CheckpointRecord` 不在本 change 定义 |
| `.../tasks.md` | 24 项任务，含 8 项边界核对（`AI-009`↔`AI-010`、`JOB-004`↔`JOB-002`/`JOB-003`/`JOB-005`/`ACCEL-006`、`AI-009`↔`AI-007`/`AI-011`、`CheckpointRecord` 不悬空、`AI-008` 未涉及） |
| `.../specs/ai-extension/spec.md` | ADDED `AI-009`（5 Scenario） |
| `.../specs/ai-workload/spec.md` | ADDED `JOB-004`（6 Scenario） |

**校验结果**：2 个 Requirement / 11 个 Scenario；`AI-009`、`JOB-004` 主规格与其余 change 零命中；两处均为既有 capability 追加，**不新建 capability、不写 `## Purpose`**；4 个新错误码（`MODEL_CANDIDATE_SOURCE_MISSING`、`JOB_CHECKPOINT_NOT_RESUMABLE`、`JOB_RECOVERY_BUDGET_EXHAUSTED`、`JOB_RESUME_VERIFICATION_FAILED`）零冲突，产物不变性**复用既有** `MODEL_REF_NOT_IMMUTABLE` 而非另造近义码；`validate --type change` → **valid**（2 条长度 WARNING，按 §5.4 不阻塞）。

**关键取舍**：① **`AI-009` 与 `AI-010` 的分工是"进入路径"与"进入之后"**——`AI-010` 已定义 `ModelArtifact` 与发布治理，本条只定义什么能进、以什么身份进、带什么证据进；对象定义若在两条 Requirement 各写一份，候选路径立刻出现二义。② **幂等键必须含运行代次**——只按作业 UID 会让第二代产出被判重复而丢弃，只按路径会在控制器重启后因路径随机化而重复登记。③ **登记失败不改判作业终态**——作业 `Succeeded` 是训练事实，登记失败是平台侧故障；改判会诱导用户重跑一次完整训练，而真正需要重试的只是那次登记调用。④ **失败分类权归 Provider，但缺省取不可重试**——两个方向的误判代价不对称：误判为不可重试只是停下等人看，误判为可重试会无限重启烧卡时且无人知晓。⑤ **预算按运行代次计量、抢占不计入**——按作业累计会让被维护抢占几十次的作业无故失败，按次计量等于没有预算。⑥ **恢复后验证不可省**——step 回退、游标错位、分片布局不匹配三种失效都是静默的，进程不崩、指标照降，`READ-001` 的 `unknown` 语义在此处适用：不知道就说不知道。

**归档前置注意**：`ADDED` 会被追加到 capability 末尾，`AI-009` 将落在 `AI-010` 之后。归档后需按 ID 升序把 `AI-009` 移到 `AI-010` 之前——**纯位置调整、零文字改动**，已在 `tasks.md` 5.2 登记。

### C14 `define-checkpoint-and-cache-contract`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-checkpoint-and-cache-contract/proposal.md` | 提案：C11 留了一句"归 checkpoint 运行时"，但全库 0 处定义 `CheckpointRecord`——三处"complete 且校验通过"挂在不存在的对象上；缓存缺"陈旧命中"判据 |
| `.../design.md` | D1 为何新建 `checkpoint-recovery`（三处候选位置逐一排除）、D2 分片清单为何须写入前声明、D3 包含性未声明为何按"不含"、D4 快照为何直接拒绝登记、D5 保留为何保护"最后一个可恢复版本"、D6 陈旧命中为何比未命中危险、D7 `expired` 与 `deleted` 为何分开 |
| `.../tasks.md` | 23 项任务，含 8 项边界核对（`CKPT-001`↔`JOB-004`、错误码复用、**代次非阻断维度**、`CKPT-001`↔`STO-001`、`CKPT-002`↔`AI-011`、`AI-008`↔`AI-007`、`AI-008`↔`KERNEL-002`、`CKPT-002`↔`ACCEL-006`） |
| `.../specs/checkpoint-recovery/spec.md` | 新建 capability + `## Purpose`；ADDED `CKPT-001`（5 Scenario）、`CKPT-002`（4） |
| `.../specs/data-asset-governance/spec.md` | ADDED `AI-008`（4 Scenario） |

**校验结果**：3 个 Requirement / 13 个 Scenario；`AI-008`、`CKPT-001/002` 主规格与其余 change 零命中；6 个新错误码零冲突，不兼容**复用** `JOB_CHECKPOINT_NOT_RESUMABLE` 未另造近义码；`validate --type change` → **valid**（3 条长度 WARNING，按 §5.4 不阻塞）。

**关键取舍**：① **分片清单必须写入前声明**——写完后统计"实际几片"无法区分"该写 8 片只写 7 片"（损坏）与"该写 7 片写了 7 片"（正常）；整体校验和也不够，并行写入时校验和若只覆盖已落盘分片，缺片照样能对上。② **包含性未声明按"不含"且禁止自动恢复**——只存权重的 checkpoint 能加载成功，但动量丢失后训练会重新爬坡、游标丢失会造成样本重复，且**不报错**。③ **快照直接拒绝登记**而非"允许但标注"——快照不含进程内优化器动量与随机状态，"回滚快照接着跑"的失败是静默的。④ **保留保护语义而非数量**——"留最近三个"若三个都属于同一失败代次，恢复能力已被删光。⑤ **陈旧命中按未命中处理**——未命中会回源拿到正确数据，陈旧命中会静默用错数据且指标全正常。⑥ **`expired` 与 `deleted` 分开**——合并会连带抹掉 `AI-011` 血缘的可达性，正是 C10 立过墓碑规则的地方。

**一处自查修正**：`CKPT-002` 初稿把"运行代次"列为兼容性判定维度而未区分性质——若作为**阻断**维度，故障后恢复（必然跨代次）会被自己的判据锁死。已改为"代次 SHALL 被记录，但代次不同 SHALL NOT 单独构成不兼容"，阻断维度只取框架版本、模型结构摘要与分片布局/并行度。

**归档前置注意**：`AI-008` 同为 `ADDED`，会追加到 `data-asset-governance` 末尾（`AI-011` 之后），归档后按 ID 升序移回 `AI-007` 与 `AI-011` 之间——纯位置调整、零文字改动，已在 `tasks.md` 5.2 登记。
### C16 `define-model-estimation-benchmark-and-cache`（W2，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-model-estimation-benchmark-and-cache/proposal.md` | 提案：服务创建前后三段空白——估算无假设要求会退化为一个数字、权重与数据缓存淘汰策略互相污染、Benchmark 极易被做成第二个常驻控制面；含编号改号说明 |
| `.../design.md` | D1 编号来源（007/008 被 C08b 预定，改 010/011）、D2 权重缓存为何不落 `data-asset-governance`、D3 淘汰语义按对象分、D4 KV 不是权重的下一层、D5 不得扩展 `task` 枚举、D6 生产禁压测的三条例外、D7 知识键与禁跨芯片外推、D8 只给区间且仅下界超限才拒、D9 逐卡不得均分、D10 V5.3 侧无需求编号 |
| `.../tasks.md` | 26 项任务，含 10 项边界核对（`SERV-010`↔`AI-008`/`CKPT-001`/`SERV-003`、`SERV-011`↔`JOB-001`/`JOB-003`/`SERV-005`、`SERV-009`↔`TENANT-011`/`SERV-002`/`SERV-005`/`COMPUTE-001`） |
| `.../specs/model-serving/spec.md` | ADDED `SERV-009`（6 Scenario）、`SERV-010`（5）、`SERV-011`（7） |

**校验结果**：3 个 Requirement / 18 个 Scenario；`SERV-009`/`010`/`011` 主规格与其余 change 零命中；3 个新错误码（`WEIGHT_CACHE_DIGEST_MISMATCH`、`BENCHMARK_ENV_NOT_AUTHORIZED`、`BENCHMARK_PROD_WRITE_DENIED`）零冲突；`validate --type change` → **valid**（3 条长度 WARNING，按 §5.4 不阻塞）。

**关键取舍**：① **权重缓存与数据缓存的淘汰语义必须按对象分**——数据缓存淘汰的代价是延迟，权重缓存淘汰的代价是服务恢复时间，而节点故障后的重建窗口恰好是磁盘最紧张、最需要快速恢复的时刻（沿用 LRU 会把权重清掉）；② **KV Cache 不是权重的下一层**——权重是制品（跨请求复用），KV 是请求状态（含该请求上下文），当成缓存层会让 A 租户上下文进入 B 的请求，是数据泄露不是性能问题；③ **Benchmark 不得扩展 `JOB-001` 的 `task` 枚举**——枚举膨胀不可逆，每个新类型都要所有消费方加分支，而 `custom` + `runtimeConfig` 已留好通道；④ **生产禁压测的判据是"是否承载在线流量"**，不是"影响大小"，否则"只跑几秒""低并发""在副本上测"三条都会成为放行理由；⑤ **估算只给区间、仅下界超限才拒**——上界超限当拒绝条件会误杀可部署配置，且 Estimator 一旦成为硬门，它自己就成了单点；⑥ **逐卡不得用总量均分**——PP 首段含 embedding、末段含 lm_head，最重的那张卡先 OOM，而"总需求 320 GB / 总显存 640 GB"会给出余量充足的错误结论。

**编号改号记录**：初稿曾占用 `SERV-007`/`008`，规划 §3.1 已将这两号预留给 C08b（RuntimeProfile 与三种选择模式）。核查只做了"主规格与其余 change 零命中"、**漏了规划表的预留归属**；validate 查不出这类冲突（delta 自身结构合法）。已改为 `SERV-010`/`011`，改后顺序恰好与生命周期一致。

**归档结果（2026-12-11）**：三条均为 `ADDED`，追加到 `model-serving` 末尾（`SERV-006` 之后），落库顺序恰为 009→010→011，**无需重排**。归档后 `model-serving` **9 条需求 / 30 Scenario**；主规格 **0 处** `TBD - created by archiving change` 占位、全库 **0 个**重复 ID。`model-serving` 的 Purpose 已补"资源估算与实测校准、权重缓存与分发分层、Benchmark 与性能知识"三项（描述性文字，未改任何 Requirement 行为），改后 `validate model-serving --type spec` → **valid**（3 条长度 WARNING）。

**全库读数（归档后实测）**：`validate --all` → **44/44 全绿**（38 specs + 6 活跃 change）；`validate --all --strict` → **0 个 `[ERROR]`**、46 条 WARNING **全为「正文 >500 字符」长度类**，按 §5.4 口径不阻塞。

**归档留痕**：`archive` 报 **8/26** 任务完成，其余 18 项为边界核对（§2）、代码反查（§3）、回写（§4.4/4.5）类**人工签署项**，未为关账而批量勾选。另修正 `tasks.md` 5.2 一处笔误：原写 `SERV-010/008/009`，实为 `SERV-009/010/011`。

### C05 `define-capability-composer-contract`（W3，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-capability-composer-contract/proposal.md` | 提案：四种失败形态——求解无拒绝原因则退化为黑箱推荐器、Composer 被当成运行链前置则一挂全停、隔离网络退化为「联网解一次再拷过去」、AI 建议被顺手做成「一键应用」；含 C03 未归档的依赖处置 |
| `.../design.md` | D1 编号来源（规划 §3.1 已预留 010~012）、D2 为何留在 `extension-runtime`、D3 三条切分依据（失败形态不同）、D4 候选集而非单一答案、D5 为何必须不在运行链、D6 最小满足集≠不隐式拉起、D7 制品集变化即失效、D8 external 与治理模式映射、D9 模式/形态/成熟度三维度、D10 C03 未归档的处置、D11 规划缺口 C03、D12 待确认 6 项 |
| `.../tasks.md` | 30 项任务（已完成 8 项机器可判定项），含 13 项边界核对（`PACK-010`↔`PACK-004`/`PACK-007`/`RT-003`+`RT-005`/`PACK-001`+`002`/`KERNEL-019`/`TENANT-011`+`COMPUTE-001`、`PACK-011`↔`OP-001`+`002`/`KERNEL-002`/`OP-005`/`PACK-005`、`PACK-012`↔`PROV-011`/`PACK-003`/`PACK-002`） |
| `.../specs/extension-runtime/spec.md` | ADDED `PACK-010`（6 Scenario）、`PACK-011`（6）、`PACK-012`（6） |

**校验结果**：3 个 Requirement / 18 个 Scenario；`PACK-010`/`011`/`012` 在 `openspec/specs` 与活跃 change 零命中（只出现在 C02a/C02 归档件的「不定义、留给 C05」声明里，属预留）；`validate --type change` → **valid**（3 条长度 WARNING，按 §5.4 不阻塞）。

**全库读数（产出后实测）**：`validate --all` → **45/45 全绿**（38 specs + 7 活跃 change）；`validate --all --strict` → **0 个 `[ERROR]`**、49 条 WARNING（46 + 本 change 3 条，全为长度类）。

**关键取舍**：① **求解必须输出候选集 + 拒绝原因**——「装不了」在三种情况下处置不同（能力不存在 / 被强约束挡住 / 缺授权），压成一句话用户只能试错；② **Composer 只锁 digest 不锁进程**——它是偶尔用一次的规划器，被当成提交链前置后，它一挂平台的部署、调度、恢复全停（`HNB53-R11`/`A53-10` 正是为此）；③ **漂移只报告不自动改**——否则「锁定」无意义，正在服务的 Provider 会在无人授权时被换掉；④ **最小满足集与不隐式拉起是两件事**——前者约束闭包计算，后者约束启用状态，`PACK-001` 的 `installState`/`enableState` 分离就是为这类区分铺的；⑤ **离线不得跳过签名与 SBOM**——「离线别无选择」会把隔离网络变成绕过供应链校验的后门；⑥ **`AssemblyMode` 不是成熟度等级**——`AdaptiveAssembly` 听起来更高级，实际风险更高（引入「环境变化触发不同组合」这一变量）。

**自查修正**：初稿写「Purpose 那句负清单仍成立、无需改写」——错。Purpose 里「不定义能力组装与依赖求解（`PACK-010~012`）」在 C02a 时是预留声明，归档 C05 后即变成错误陈述。归档前须改写（tasks 5.3）。这类坑 validate 查不出：它只检查 Purpose 存在与否，不检查负清单是否已被自己违反。

**待评审定夺**：`CompositionRelease` 三义重叠（§5.9）——本 change 未擅自定名或改 schema，但落地前必须表态「同对象不同来源」还是「组装产物另名」。

**归档留痕（2026-12-11）**：`archive` 报 **10/30** 完成，其余 20 项为边界核对（§2）、代码反查（§3）、回写类**人工签署项**，未为关账而批量勾选。归档后：① `PACK-010/011/012` 追加在 `PACK-009` 之后，落库顺序即 010→011→012，未重排；② `extension-runtime` 的 Purpose **已改写**（见「自查修正」），负清单换为 `provider-conformance`/`read-model-contracts`/`app-market`，`validate extension-runtime --type spec` → valid；③ `PACK-001`~`012` 已核无跳号（12 条）。

### C03 `define-unified-compute-contracts`（W3，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-unified-compute-contracts/proposal.md` | 提案：先声明**范围收缩**（原定四块内容三块已被 C01/C03a/C17 吸收），再写两条补位需求，最后给 13 行退役引用映射表 |
| `.../design.md` | D1 范围被吃掉的四块对照、D2 `COMPUTE-002/003` 为何不设、D3 为何不补造 `TENANT-001~004`、D4 13 行映射依据（自指 4 行 vs 跨界 9 行）、D5 为何手工改而非 `MODIFIED`、D6 例外不是放行、D7 为何强调按节点判定、D8 待确认 4 项 |
| `.../tasks.md` | 25 项任务（已完成 7 项机器可判定项），含 8 项边界核对与 5 项退役引用清理（逐行给出目标编号） |
| `.../specs/identity-tenancy/spec.md` | ADDED `TENANT-009`（6 Scenario）、`TENANT-010`（6） |

**校验结果**：2 个 Requirement / 12 个 Scenario；`TENANT-009`/`010` 在 `openspec/specs` 与活跃 change 零命中；`validate --type change` → **valid**（2 条长度 WARNING，按 §5.4 不阻塞）。

**全库读数（产出后实测）**：`validate --all` → **46/46 全绿**（38 specs + 8 活跃 change）；`validate --all --strict` → **0 个 `[ERROR]`**、51 条 WARNING（49 + 本 change 2 条，全为长度类）。

**关键取舍**：① **`COMPUTE-003` 是陈旧登记**——裸金属供给早在 C01 归档时并进了 `RT-001`（正文 + Scenario 都有），再立一条就是同一语义两处定义；② **不补造 `TENANT-001~004`**——它们是被 `TENANT-005~008` 取代的退役号，回填会制造「两号一义」，改引才是正解；③ **`identity-tenancy` 内 4 行是退役号自指**（`TENANT-005` 引 `TENANT-001`，而 005 就是 001 的继任），不能改引到自身，必须补真实上游；④ **例外不是放行**——`TENANT-009` 的范围是组件与端口，不是租户与对象，正文写死「不得覆盖租户间隔离」并给了审计服务的反例；⑤ **能力协商的粒度是节点不是集群**——用控制面版本代表全部节点，错误只在调度到不支持节点时暴露。

**自查修正**：`proposal.md` 的 Why 初稿误写「`tencent` 一类能力」（输入法残留），已改为「这一类能力」。

**待评审定夺**：① 例外清单是否按目标区分；② 降级路径由 Provider Manifest 声明还是平台内置（若前者需与 `PACK-002` Release 清单字段对齐）；③ 13 行改引是否保留历史注记（倾向不加，历史查 `archive/` 与 git log）；④ `COMPUTE-003` 在规划里的处置口径（标注「已由 `RT-001` 承载」还是保留编号并加显式引用，倾向前者）。


**归档留痕（2026-12-11）**：`archive` 报 **9/25** 完成，其余 16 项为人工签署项。归档后：① `TENANT-009/010` 落在 `TENANT-011` 之后，已按 ID 升序移回（`P1-ING` 块之后 009→010→011，纯位置调整，以排序后字符串多重集断言文本守恒）；② `identity-tenancy` 的 Purpose 已补「系统例外与可审计放行」「目标能力按版本与子特性协商」两句描述性文字，`validate --type spec` → valid；③ **§3 的 13 行退役引用已全部清理**（4 个 capability / 14 个键），`grep -rn "TENANT-00[1-4]" openspec/specs/` **零命中**，9 个新引 ID 均已确认有定义。

### C17 `define-instance-template-and-spec-view`（W3，已归档 2026-12-11，仅「模板先行」）

| 文件 | 内容 |
|---|---|
| `.../define-instance-template-and-spec-view/proposal.md` | 提案：四条失败形态——规格视图退化为节点标签或门户写死清单、`ComputeInstance` 顺手新建、模板退化为 YAML 片段库、自服务缺位导致外部 IDP 变成事实源；含 C17 分段与 `Application` 缺口的处置 |
| `.../design.md` | D1 编号来源（`COMPUTE-004/005` 属规划补白、`BLUE-006` 属 V4.0 保留）、D2 为何仍留 `unified-compute`、D3 为何只做模板先行、**D4 `Application` 无 capability 承载**、D5 `BLUE-006` 的保留处置、D6 分类为何可扩展、D7 模板与 Composer 求解分工、D8 待确认 5 项 |
| `.../tasks.md` | 30 项任务（已完成 9 项机器可判定项），含 13 项边界核对与 4 项代码反查 |
| `.../specs/unified-compute/spec.md` | ADDED `COMPUTE-004`（6 Scenario） |
| `.../specs/service-blueprint/spec.md` | ADDED `BLUE-006`（V4.0 原文，2 Scenario） |

**校验结果**：2 个 Requirement / 8 个 Scenario（`COMPUTE-004` 6 + `BLUE-006` 2）；`COMPUTE-004` 在 `openspec/specs` 零定义（仅见于 C03a/C03 归档件的「归 C17」预留声明）、`BLUE-006` 在 `openspec/` 下零命中（只出现在 `docs/` 的 V3.9.0/V4.0 原文与 V5.3 保留清单）；`validate --type change` → **valid**（1 条长度 WARNING，按 §5.4 不阻塞）。

**全库读数（产出后实测）**：`validate --all` → **45/45 全绿**（38 specs + 7 活跃 change）。

**关键取舍**：① **「不得引入 `ComputeInstance`」必须进正文**——V5.3 §5.7 的减法结论只写在方案里时，实现几乎必然新建一个同名 CRD，因为它看起来更贴合「算力实例」这个词；② **规格视图只投影、不拥有**——否则实现要么把节点标签暴露成规格（耦合集群细节），要么在门户写死清单（第二套容量副账，且与四口径对不上）；③ **模板分类不得成为枚举**——V4.0 §4.11 已踩过「把工作负载硬编码为训练/推理」的坑，分类一旦进 `switch`，新增「开发实例」就要改内核；④ **模板与求解分工写进 design**——模板声明 `requires`，跨 Pack 闭包仍归 `PACK-010`，避免实现把「模板默认值」当成「已求解」；⑤ **`BLUE-006` 一字不改**——它是 V5.3 三条「保留不动」之一，改写会造成版本漂移，只换 Traceability 首项。

**自查与纠正**：初稿曾把 `BLUE-006` 的 Traceability 直接照抄 V4.0 的 `v2.1 §8.9`。该指针在本库既不是 ID 也不可检索，改为 V5.3 里真正承载它的 `HNB53-D07` 并补验收项 `A53-07`；**正文与 Scenario 未动**，差异已在 design §5 说明。

**待评审定夺**：① `Application` 归属（§5.11，三选一：另起 `define-application-object`／确认是外部 CRD 引用／认定 `CompositionRelease` 即载体却须先解 §5.9）；② 规格视图是否允许租户自定义规格（倾向本期只平台级）；③ 模板载体（`ServiceBlueprint` 的一种 vs 独立对象）；④ `BLUE-006` 的 `CompositionRelease` 措辞是否随 §5.9 统一修订；⑤ `COMPUTE-004` 超 500 字符是否拆分（倾向不拆，拆分会让编号不连续）。

### C24 `harden-in-place-resource-adjustment`（W3，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../harden-in-place-resource-adjustment/proposal.md` | 提案：四条失败形态——按版本号推断能力可用、接口成功即宣称原地生效、原地调整绕过配额、缩减先执行再报错；含「MODIFIED→ADDED」登记纠错的说明 |
| `.../design.md` | D1 登记纠错、**D2 系统性错误对照表（含 C23 三行）**、D3 为何不写版本号与门控名、D4 证据为何不能用 `restartCount`、D5 三码语义、D6 配额缝隙、D7 多容器混合结果、D8 与 `TENANT-010` 分工、D9 待确认 4 项 |
| `.../tasks.md` | 23 项任务（已完成 8 项机器可判定项），含 8 项边界核对与 4 项代码反查 |
| `.../specs/profile-scaling/spec.md` | ADDED `PSCALE-004`（6 Scenario） |

**校验结果**：1 个 Requirement / 6 个 Scenario；`PSCALE-004` 在 `openspec/specs` 与活跃 change 零命中（`profile-scaling` 仅 001~003）；`validate --type change` → **valid**（1 条长度 WARNING，按 §5.4 不阻塞）。

**全库读数（产出后实测）**：`validate --all` → **46/46 全绿**（38 specs + 8 活跃 change）。

**关键取舍**：① **支持性以实测协商为准，不以版本号为准**——同版本下门控可关、节点可不齐、运行时可未实现，按版本承诺「不重启」是**在承诺侧出错**，错误直接落在扩容路径上；② **证据必须是身份连续性**（容器 ID/启动时间），`restartCount` 在 Pod 重建时归零，用它会得到「没重启」的假结论；③ **`unknown` 不得记成功**——三态（不支持 / 不可证 / 输入非法）压成两态，「不可证」就会被写成成功；④ **原地调整必须走配额与护栏**——常规扩容新建 Pod 时准入必然触发，原地 patch 可能根本不经过，而它增加的是真实占用；⑤ **多容器选「诚实报告差异」而非强制一致**——这里的回滚代价（重启）可能高于部分成功，与 `PACK-011`「失败不留半安装」的取舍不同，理由已写进 design §7。

**自查与纠正**：初稿按规划 §3.1 直接准备写 `MODIFIED PSCALE-004`，核查主规格后确认该条**从未落库**，改为 ADDED。这不是「新立需求」——V5.3 §9 把它算在「V4.0 修订 37 条」内，那是文档间关系；`openspec` 的 ADDED/MODIFIED 是库内动作。

**待评审定夺**：① `INPLACE_DECREASE_UNSUPPORTED` 是否过细（倾向保留，「预检拒绝」与「回退」的用户处置不同）；② 证据是否要求同时校验 `metadata.uid`（倾向留给实现与 Conformance，不过度约束规格）；③ 是否给原地调整补专门护栏阈值（本期不加，要加应改 `PSCALE-003`）；④ §5.12 的坐标系口径是否就此改变 §3.1 的列定义。
**归档留痕（2026-12-11）**：`archive` 报 **9/30** 完成，余 21 项为边界核对、代码反查、回写类人工签署项。归档后：① `COMPUTE-004` 落在 `COMPUTE-001` 之后（现 2 条，`002`/`003` 按 §5.10 刻意不设，故 001→004 跳号）；`BLUE-006` 落在 `BLUE-005` 之后，`BLUE-001`~`006` 连续；**两处均无需重排**。② `unified-compute` 的 Purpose 已补「承载资源规格视图（InstanceType）与实例模板」，并新增负清单「不定义实例运行期状态机」，原「不统一工作负载 CRD」负清单保留；`service-blueprint` 的 Purpose 已补「分类的黄金路径模板与自服务供给入口」。③ `validate` 两个 capability → 均 valid。归档后 `unified-compute` 2 条 / 10 Scenario，`service-blueprint` 6 条 / 7 Scenario。

**归档留痕（2026-12-11）**：`archive` 报 **8/23** 完成，余 15 项人工签署项。归档后：① `PSCALE-004` 落在 `PSCALE-003` 之后，`PSCALE-001`~`004` 连续，**无需重排**；② `profile-scaling` 的 Purpose 追加「垂直扩容包含原地调整形态，须以实证判据区分"已生效"与"未生效"」一句描述性文字，未改任何 Requirement 行为；③ 归档后 4 条 / 12 Scenario，`001`~`003` 的 6 个 Scenario 未被触碰。


### C23 `define-storage-ingress-and-quota-contracts`（W3，已归档 2026-12-11）

| 文件 | 内容 |
|---|---|
| `.../define-storage-ingress-and-quota-contracts/proposal.md` | 提案：四条失败形态——「CSI 已接入」当成「配额已解决」、把「接入机制」与「访问形态」压成一个枚举导致文件形态走原生挂载旁路、把「已提交配额请求」当「已强制」、以及「保留不动」条目没人验证；含 §5.12 三条改 ADDED 的说明 |
| `.../design.md` | D1 三条全 ADDED 的对照表、**D2 为何是拆维度而非改枚举**、D3 为何要后端生效证据（三态与 `PSCALE-004` 三码同构）、D4 与 `STO-006` 的分工、D5 一后端两形态在 `STO-001` 模型里的映射、**D6 交付名含 data services 而规格零条**、**D7 `STO-009` 保留条的用量不可知缺口**、D8 错误码、D9 待确认 5 项 |
| `.../tasks.md` | 32 项任务（已完成 6 项机器可判定项），含 12 项边界核对与 4 项代码反查 |
| `.../specs/workload-storage-control-plane/spec.md` | ADDED `STO-007`（6 Scenario）、`STO-008`（6）、`STO-009`（V4.0 原文，2） |

**校验结果**：3 个 Requirement / 14 个 Scenario（6+6+2）；`STO-007`/`008`/`009` 在 `openspec/specs` 与活跃 change 零命中（仅出现在 C24 归档件的「C23 须改 ADDED」声明里，属预留）；`validate --type change` → **valid**（2 条长度 WARNING，按 §5.4 不阻塞）。

**关键取舍**：① **`STO-007` 的修订是拆维度不是改枚举**——原文「块（CSI）、文件（NFS/SMB/Lustre）、对象（S3）」隐含一一对应，实现会把文件做成原生挂载，那条路径不经过 `STO-004` 的 Operation、不进 `STO-003` 的容量上报，而多租户共享文件系统恰是最易超卖、治理最薄的一层；② **「原生协议客户端」保留但降级**——对象存储与无 CSI 的老阵列仍需要它，关键是不能成为文件形态的默认路径；③ **`STO-008` 把配额状态做成三态**（已强制/仅记账/拒绝），与 `PSCALE-004` 的三码同构，核心是「请求被接受 ≠ 已生效」（异步任务失败、阵列策略覆盖、未 observed 三种真实成因）；④ **单列「仅记账不进入强制类结论」的 Scenario**——这是唯一会被「善意」违反的条款（"我们设置了，只是没证据"），一旦混入会同时污染 SLO 与合规结论；⑤ **`STO-009` 一字不改**——保留条的意义就在这里，缺口另记而不打补丁；⑥ **对象形态只指向 `STO-006` 不重复条款**，两条 Scenario 视角不同（接入登记 vs 工作负载消费）。

**两处新缺口（已在 §5.13 登记）**：① C23 交付名 `deliver-storage-data-services` 承诺了数据服务（快照/克隆/复制/双活/EC/分层），而三条需求零条定义它——V5.3 第 1328 行提到「阵列数据服务采用相应扩展接口」却**没给编号**，本 change 不补造；② `STO-009` 要求「缩容校验实际用量」，而实际用量在 `STO-003` 里允许是 `Unknown`/`NotReported`，用量不可知时缩容无判据（全拒伤可用性、全放可能违反同条「不得导致数据不可访问」）。

**自查与纠正**：初稿抄录 `STO-009` 时把「按工作空间**（科研团队）**动态调整」写成「按工作空间动态调整」——括号限定词被顺手删掉。保留条上这类删改即违约，且 validate 查不出（结构合法、语义通顺）。已按 V4.0 第 1079~1093 行重录，字符级 diff 验证 **451 字符完全相同**。

**待评审定夺**：① C23 交付名收窄还是为数据服务补需求（需 V5.3 补编号）；② `STO-009` 的用量不可知判据（拒绝/显式确认/交 Conformance）；③ 原生协议客户端是否保留为合法接入机制（倾向保留）；④ 「仅记账」的展示粒度（倾向逐项，与「不合并为单一数字」一致）；⑤ `STO-008` 是否约束 QoS 观测（本期只写「不得伪造」，未要求上报实际指标）。
**归档留痕（2026-12-11）**：`archive` 报 **6/32** 完成（`+3, ~0, -0`），余 26 项为边界核对、代码反查、回写类人工签署项。归档后四项验收全部通过：① 落库顺序 `STO-001`~`009` **连续无跳号**，无需重排；② `STO-009` 在**合并后的主规格上**重跑同一 diff，与 V4.0 第 1079~1093 行 **451 字符完全相同**；③ Purpose 已补「两维接入建模」与「配额生效证据」一句描述性文字，原覆盖描述保留，`validate --type spec` → valid；④ `STO-008` 三态与 `PSCALE-004` 三码**结构同构、处置语义一致**，唯一差异（`STO-008` 把「后端不支持」与「证据未出现」合并为「仅记账」单一状态）已记录，因用户处置相同故不阻塞；若日后需在状态中携带成因，应另立需求而非改本条。归档后 `workload-storage-control-plane` **9 条 / 20 Scenario**。
