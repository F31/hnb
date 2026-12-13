# Design: define-minimal-workload-resource-contract

## 1. 上下文

V5.3 §5.1 的判断是"统一的不是一种工作负载 CRD，而是治理与资源语言"。这个判断需要一条规格来固化，否则它只是设计文档里的一句话。

本 change 的两个议题性质不同，必须分开处理：

| 议题 | 性质 | 处理方式 |
|---|---|---|
| `COMPUTE-001` 公共语义 | **纯新增**。仓库无 `unified-compute` 领域，`COMPUTE` 前缀 0 定义 | 新建 capability，定义"必须共享什么" |
| `TENANT-011` 配额链 | **规格补课**。三级配额链已在代码中完整实现，但主规格无任何配额要求 | 沉淀既有实现，并补两项当前缺失的约束（单位、零值） |

这个区分很重要：`COMPUTE-001` 是"要求实现者做"，`TENANT-011` 是"把已做的写下来"。混为一谈会导致评审时无法判断"这条是新增负担还是追认现状"。

## 2. 目标与非目标

**目标**

1. 用一条可验收要求固定"容器/批任务/AIJob/ModelService 共享同一套治理与资源语言"。
2. 把已实现的三级配额链沉淀为主规格，补上 `TENANT` 编号体系中缺失的配额条款。
3. 解决两个会导致静默错误的具体问题：配额单位未定义、零值语义未定义。

**非目标**

- 不新建统一 Workload CRD（这是 V5.3 明确反对的方向，也是本 change 最容易被误读的地方）。
- 不定义 ResourcePool/ComputeClass 的 CRD 结构（C17）。
- 不改 `core.Quota` 的 Go 结构（实现任务）。
- 不定义调度意图、设备分配、裸金属供给（分属 C07/C06/C03）。

## 3. 为什么"统一语言"不能做成"统一 CRD"

V5.3 §5.1 已经给了结论，这里补理由，因为实现时一定会有人提"不如合并成一个 Workload CRD"：

| 维度 | 统一 CRD | 统一语言 |
|---|---|---|
| 生命周期 | 容器应用长期运行、AIJob 有终态、ModelService 弹性伸缩——状态机无法共用 | 各自演进，只共享引用与标识 |
| 演进速度 | 任一领域改字段都要动公共 CRD，影响全部领域 | 领域对象独立演进 |
| 准入校验 | 巨型 CRD 的 webhook 会成为所有工作负载的单点 | 各领域自行校验 |
| 与 K8s 生态 | 需要转换层，丢失原生工具兼容 | 直接映射到 Deployment/JobSet/InferenceService |

所以 `COMPUTE-001` 的措辞必须是"共享语义"，不是"共享对象"。

## 4. 三级配额链的现状与规格缺口

### 4.1 已实现的链路（实测）

```text
Tenant
  └── TenantClusterAllocation{ Quota, NamespacePrefix, IsolationEnabled }
        └── Workspace.Quota
              └── Namespace 配额校验（NamespaceQuotaFitsAllocation）
```

关键实现点（`cmd/apiserver/internal/application/tenant/service.go`）：

- `UpdateWorkspaceQuota` 在更新工作空间配额前，遍历该租户**所有其他**工作空间，逐项求和后与 `tenantQuota` 比对；
- `UpsertTenantClusterAllocation` 拒绝任何负值（`Quota.CPU < 0 || ...`）；
- `BindWorkspaceCluster` 校验集群归属租户，防止跨租户绑定。

这套逻辑是完整的，缺的只是规格。

### 4.2 缺口一：单位

`core.Quota` 六个字段全是裸 `int64`：

```go
type Quota struct {
    CPU     int64 `json:"cpu,omitempty"`
    Memory  int64 `json:"memory,omitempty"`
    Storage int64 `json:"storage,omitempty"`
    VGPU    int64 `json:"vgpu,omitempty"`
    VRAM    int64 `json:"vram,omitempty"`
    GPU     int64 `json:"gpu,omitempty"`
}
```

代码只做求和与比较，没有任何单位标注。这意味着：**同一个 `Memory: 64`，在一个人看来是 64GiB，在另一个人看来是 64MiB，代码都会通过。** 接 HAMi 时这不是理论风险——`VRAM` 若是 GiB 而 HAMi 按 MiB 解读，配额会被放大 1024 倍。

**决策**：规格要求单位显式，并给出确定映射（与 `ACCEL-001` 已定的 `VRAM=MiB`、`VGPU=百分比` 保持一致）：

| 字段 | 单位 | 对齐依据 |
|---|---|---|
| `CPU` | 毫核（millicores） | Kubernetes `resources.requests.cpu`，1000m = 1 核 |
| `Memory` | MiB | 二进制单位，避免 GB/GiB 歧义 |
| `Storage` | MiB | **与 Memory 统一**，只用一种单位消除换算错误；int64 容量足够（9.2e18 MiB ≈ 9.2 PB） |
| `GPU` | 整卡数 | 计数语义 |
| `VGPU` | 算力百分比 1–100 | 对齐 `nvidia.com/gpucores`（`ACCEL-001`） |
| `VRAM` | MiB | 对齐 `nvidia.com/gpumem`（`ACCEL-001`） |

**但有一个必须同时写进规格的约束**：若现有持久化数据的实际单位与此不同，迁移 SHALL 提供换算证据并带 schema 版本标记；在迁移完成前，读取 SHALL 按已声明版本解释，SHALL NOT 静默按新单位解读旧数据。这条比单位本身更重要——**没有它，定义单位反而会造成数据损坏**。

### 4.3 缺口二：零值语义

代码写的是：

```go
if tenantQuota.CPU > 0 && sumCPU > tenantQuota.CPU { ... }
```

即 `0` 表示"不限额"（跳过校验）。同时 `UpdateWorkspaceQuota` 里用 `if w.Quota != (core.Quota{})` 判断工作空间是否设过配额——全 0 视为"未设"。

这是一个**合理但从未记录**的约定。风险在于：如果新实现按"0 = 不允许使用"来写，所有未显式设配额的租户会立刻无法创建任何工作负载。

**决策**：规格明确 `0 = 不限额`（沿用现状），并要求 API 文档与 UI 显式说明。若要表达"不允许"，须使用显式的禁用状态，而非 `0`。

## 5. 数据模型

不建表、不建 CRD。约定语义：

| 语义 | 归属 | 后续定义位置 |
|---|---|---|
| 租户/项目/工作空间/环境层级 | 公共 | 既有 `TENANT-005`，本 change 不重定义 |
| 配额三级链与单位 | `identity-tenancy` | `TENANT-011`（本 change） |
| 容量四口径（物理/可分配/已分配/实际使用） | 公共 | `COMPUTE-001` 定原则，C17 定结构 |
| 不可变制品引用 | 公共 | 既有 `ART-STO-*`、`AI-002` |
| 网络/存储/安全 Profile | 公共 | 既有 `STO-*`、`GW-*` |

## 6. 失败模式

| 失败模式 | 表现 | 处置 |
|---|---|---|
| 单位靠猜 | `Memory: 64` 被一方读作 GiB、一方读作 MiB | `TENANT-011` 要求显式单位 + schema 版本；未声明单位的写入拒绝 |
| 静默改变零值语义 | 把 `0` 改成"不允许"，全部未设配额租户被锁死 | 规格明确 `0 = 不限额`；变更须独立 ADR |
| 下级配额总和超过上级 | 工作空间分配总和 > 租户额度 | 逐级校验不可跳过（既有实现已做，规格追认） |
| 把 `COMPUTE-001` 实现成统一 CRD | 出现巨型 Workload CRD，各领域互相牵制 | 规格明确"共享语义而非共享对象"，并在 Scenario 中验证不同工作负载可有不同对象 |
| 容量口径混用 | "分配率 90%" 实为配额囤积，真实使用 20% | `COMPUTE-001` 要求四口径分离，`READ-001` 要求投影分别暴露 |

## 7. 替代方案与取舍

| 方案 | 评价 |
|---|---|
| **A. 不建 `unified-compute`，把公共语义散入各领域** | 不成立。这正是当前状态，结果是 AIJob/ModelService 各建一套配额与成本归属 |
| **B. 建统一 Workload CRD 承载公共语义** | 不成立。见 §3 的四点理由；且与 `KERNEL-023` 的负清单精神相悖（把领域细节塞进公共层） |
| **C. 用 `TENANT-003` 承载配额（沿用旧编号）** | 不成立。`TENANT-001~004` 在 openspec 全库已不存在，仅归档 change 残留引用，属退役编号，回填会造成引用歧义 |
| **D. 本方案：新建 `unified-compute` 定语言 + `TENANT-011` 沉淀配额链** | 采纳。新增与补课分离，语义清晰 |

## 8. 专项评估

| 维度 | 结论 |
|---|---|
| 租户隔离 | 强相关。配额是隔离的资源维度；`TENANT-011` 要求逐级校验不可跳过，跨租户分配拒绝 |
| Secret | 不适用。不涉及凭证 |
| 供应链 | 不适用。`COMPUTE-001` 只引用既有不可变制品契约，不新增签名要求 |
| 权限 | 相关。配额变更属受治理管理动作，须经 `KERNEL-002` 路径；租户不得直改底层对象 |
| 审计 | 相关。配额变更须可追溯（由 `OP-003` 的 Operation 审计承载） |
| 性能预算 | 0 常驻增量。但 `UpdateWorkspaceQuota` 的全量遍历在租户工作空间很多时是 O(n)，属既有实现，本 change 不改 |
| 容量 | 强相关。`COMPUTE-001` 要求四口径分离 |
| 升级 | 相关。单位变更需要 schema 版本与换算证据 |
| 回滚 | 单位变更的回滚须保留旧版本数据，不可原地覆盖 |
| 灾备 | 不适用 |
| 可观测 | 相关。要求投影分别暴露"已分配"与"实际使用" |

## 9. ID 查册结论（本 change 的执行输入）

| 结论 | 证据 |
|---|---|
| `COMPUTE-001` 可用 | 全库 `[COMPUTE-` 0 引用 0 定义 |
| `unified-compute` 目录不存在 | `openspec/specs/` 下无此目录 |
| `TENANT-011` 可用 | 主规格现有 `TENANT-005~008`（最大 008）；`TENANT-009/010` 已由 V5.3 分配（创建即安全、Pod Certificates，属 C03） |
| `TENANT-001~004` 不可回填 | 全库（含 `openspec/specs`、`changes/archive`、`docs`）无定义，仅归档 change 有 Traceability 裸引用，判定为历史退役编号 |
| 配额 Requirement 在主规格缺失 | `grep -E '^### Requirement: .*(配额\|Quota)' openspec/specs/*/spec.md` 结果为空 |
