## 1. S0 / P0 — 范围、契约与可测量基线

进入条件：本提案获批。各任务建议约一工作日；发现范围过大时先拆增量再实施。所有任务初始未完成；完成须附实际命令、源码/物料身份、报告及 Requirement 映射，缺环境或 owner 记 blocked，不用较低层验证代替。

- [x] 1.1 盘点已有 registry、实际实现及两个依赖 change 的任务/Requirement，产出“复用/缺口/owner/证据”表；核对已勾选任务与业务验收范围，禁止重复实现或自动提升认证。（PREADY-001、PREADY-006）
  - 2026-10-16：`docs/acceptance/product-loop-baseline.md` 已逐项关联源码、registry 条目、原 change 任务与新增差额；核对正式包 fixture、自导入/手工 token、HA hook 与真实迁移、PG round-trip 与整站恢复的边界，不变更认证。
- [x] 1.2 确认 Portal 仓库、维护者、构建版本与跨仓测试入口，固定后端/前端/CLI 的公开 API 边界；缺仓库时记录阻塞及可独立推进项。（UXLOOP-001、DEVEX-001）
  - 2026-10-16 partial：已确认本仓库 `web/` workspace、Shell 0.1.0、共享 API client、Vitest/Playwright 与 BFF/领域边界，详见基线清单；不存在“缺前端仓库”阻塞。人员维护者、实际构建物料和真实联调入口尚未固定，不将源码或测试入口存在视为验收通过。
  - 2026-10-17 complete：`docs/deployment/portal-api-boundary.md` 固定仓库/维护者/版本/构建/测试/API 边界；`pnpm -C web typecheck`、**65 files/342 tests**、`build`、`boundary:check` 通过；移除 dashboard 直接 `fetch`，新增静态守卫。Playwright E2E、Portal 镜像/部署和 CODEOWNERS 未做，保留为 UI/发布后续，不据此提升 S2/S3 或生产认证。见 `docs/acceptance/reports/20261017-s0-portal-api-boundary.md`。
- [x] 1.3 固定管理基座、独立业务目标及一个真实 CSI/SC、Gateway controller 的版本/物料/网络条件，登记首轮兼容矩阵和 ≥3 故障域演练环境需求。（RTLOOP-001、DEVEX-002、OBSLOOP-002）
  - 2026-10-16 blocked：基线文档已固定历史报告范围；未获独立业务集群、实际 CSI/Gateway/TLS 与三故障域环境，不从历史管理基座或 Provider 存在推导可用。
  - 2026-10-17 partial/blocked：只读观察到管理基座 K3s v1.36.5+k3s1、真实 TopoLVM CSI 0.42.0（digest `sha256:719a…ce4b`）与 SC `hnb-topolvm`（Retain/WFFC/expand）；Gateway API/controller、外部入口/TLS、Snapshot、独立业务集群和 ≥3 故障域均缺失。兼容矩阵/环境需求见 `docs/deployment/independent-target-baseline.md`，报告 `docs/acceptance/reports/20261017-s0-target-baseline.md`。不完成本任务，S2/S3 实机保持 blocked。
  - 2026-10-18 complete（环境基线范围）：在用户提供的 4C8G + 2×2C4G / 20G 三主机建立两个独立 K3s v1.36.5+k3s1 集群；两边 TopoLVM 0.42.0 / hnb-topolvm，业务集群固定 Gateway API 1.6.3 + Traefik 3.7.13（镜像/Chart 摘要留存）。跨节点 DNS/Service、真实 CSI 卷读写、Pod 重建及 worker 重启后的数据保留、公网 HTTP/验证证书的 HTTPS 探针通过。≥3 故障域需求已登记，本环境不满足 HA，不要求以三主机冒充三控制节点；无 Snapshot 声明。见 `docs/deployment/s2-s3-three-host-lab.md` 和 `docs/acceptance/reports/20261018-s2-s3-lab-infrastructure.md`。仅完成版本/拓扑/物料/网络条件基线，不完成 HNB 部署、S2 import 或 S3 应用验收。
- [ ] 1.4 批准版本化预算：TTL/续期/撤销传播、应用验证超时、冷安装/就绪、API/Operation/投影延迟、各组合资源/每目标增量、稳定性窗口与 RTO/RPO；每项注明数值、单位、负载、窗口和通过规则，未批准项阻断对应认证。（IDENT-001、ADL-002、PREADY-004、OBSLOOP-002）
  - 2026-10-16 pending decision：数值预算尚未批准。1.8 为预算提供严格字段、单位/窗口/样本校验，测试数值不是产品承诺，不填入虚构的 approved 计划。
  - 2026-10-17 proposed：`docs/deployment/decision-baseline.md` 修订 0.1 整理 A1–A17 默认值、量测条件、故障边界与分组批准方式；S1 身份预算可先批，容量绝对值/生产恢复仍需绑定实际环境。本文尚非批准记录，不生成假摘要/approved ReadinessPlan，本任务保持未完成。
  - 2026-10-17 S1 development adopted：用户指示“按规划继续执行”，据此采纳 S1-IDENTITY 为本批开发/测试输入，记录及原基线摘要见 `docs/deployment/service-credential-renewal.md`；生产组和环境绑定仍 pending，不据此完成全项或提升认证。
  - 2026-10-17 status：`docs/deployment/budget-approval-status.md` 明确 S1 仅作开发/测试输入，APP-OPERATIONS、PRODUCTION-BUDGETS、RECOVERY、CAPACITY 仍未批准；缺批准方/有效期/环境条件，不生成 approved ReadinessPlan。
  - 2026-11-11 partial：用户批准 APP-OPERATIONS（A8–A11）为 S3/S4 应用验证预算（批准方 jinfeng105、有效期至 2027-02-09），记录见 `docs/deployment/budget-approval-status.md`；PRODUCTION-BUDGETS、RECOVERY、CAPACITY 与 A14 仍 pending，1.4 保持未完成。
  - 2026-11-12：0.1.8 基础闭环证据已就绪；1.4 的 PRODUCTION-BUDGETS/RECOVERY/CAPACITY/A14 仍未批准，保持未完成，不因 S4 收口推导通过。
- [ ] 1.5 冻结服务身份/入网、typed 应用组合/动作、旅程 Read Model、统一能力目录/组合/实际安装态及原因字典的增量 Schema/API/事件；分开 releaseVersion/profile/selectedCapabilities/backing，列出兼容规则、owning-plane 数据迁移清单，运行契约/漂移检查。（IDENT-001、IDENT-002、ADL-001、UXLOOP-001、PREADY-002、PUPG-006）
  - 2026-10-16 partial：本批仅新增离线 readiness 计划/预算/证据 Schema，复用现有 identity、console、RuntimeTarget 契约和 BFF delegation；在线身份发行/入网及 typed 应用动作仍需独立冻结，不以离线 Schema 替代本任务。
  - 2026-10-17 proposed：上述决策基线 B1–B11 与 §6.2 列明建议采纳项和实际冻结包；按现有 apiserver/IAM owner 复用签发，conditions 增量兼容摘要，typed union 仅后续 PoC。批准方向不等于 Schema/API/事件/迁移已冻结，本任务保持未完成。
  - 2026-10-17 partial：新增 `service-credential-scope.schema.json`，固定精确 subject/audience/permission、消费者 issuer 接口、验签/范围/有效期与失效恢复语义；契约单测 26/26、全契约兼容/漂移门通过。在线发行/撤销/入网 API、持久化与事件仍在后续 S1 任务，不以消费者契约替代全项冻结。
  - 2026-10-17 partial：S1 身份/入网增量（7 个 identity Schema）与 Console BFF cluster/Operation 契约已冻结，摘要见 `docs/deployment/contract-freeze-status.md`；typed 应用组合/动作、旅程 Read Model、统一能力目录/组合/安装态/原因字典仍未冻结。1.5 保持未完成，不以 S1 子集宣称全量冻结。
- [ ] 1.6 固定参考应用的 v1/v2/故障版本真实 digest、卷读写探针与外部探针并关联可执行发布物料；证据基础设施独立拆到 1.8/1.9，不以 fixture 摘要替代实际应用。（ADL-002、ADL-003、PREADY-001、PREADY-006）
  - 2026-10-16 blocked：未固定实际参考应用物料及外部数据路径；1.8/1.9 的 synthetic fixture 仅验证校验器，不登记为平台或应用 E2E。
  - 2026-10-17 blocked：`docs/deployment/reference-application-baseline.md` 固定所需 v1/v2/故障 digest、卷读写/外部探针与发布物料；仓库仍无真实参考应用 digest，未执行应用 E2E，不把 fixture 当实际应用。
- [x] 1.7 固定统一底座与四档推荐预设矩阵、产品名/既有标识映射和跨档选装/升级断言；核实任何可选能力都不以档位名作功能授权，T0/T1/T2/T3 不映射为 edition，差异只表达默认配置、规模与保障。（GOV-002、PREADY-007、PSHAPE-002）
  - 2026-10-16：`docs/deployment/profile-composition-contract.md` 固定四档/既有标识与 overlay 映射，统一目录、三类演进和八项跨入口断言；核对现有向量共享基础能力而不自动加载 Pack。实际安装态求解与全档位加载仍归 5.3–5.6/6.10/7.9，不以本项替代实现认证。
- [x] 1.8 建立版本化阶段计划、数值预算与证据 manifest Schema，以及只读本地校验入口；绑定预期发布身份/范围、批准预算、报告内容摘要与实际测量，不写 registry 或授予安装资格。（PREADY-001、PREADY-004、PREADY-006）
  - 2026-10-16：新增 `contracts/schema/readiness/v1/product-readiness.schema.json`、`scripts/validate-product-readiness.mjs` 和文档；复用已有 Ajv，`npm run readiness:check` 接通，`executionAuthorized` 永为 false。Schema 在全契约扫描/本地单测中通过；全仓 compatibility/drift 的既有阻塞另行保留。证据见 `docs/acceptance/reports/20261016-product-loop-s0-development.md`。
- [x] 1.9 为 1.8 增加缺报告、摘要不符、旧证据、错误拓扑/自导入、低层证据、预算缺失/超限和失败状态的拒绝测试，验证 CLI 非零退出及无敏感输入回显。（PREADY-001、PREADY-004、PREADY-006）
  - 2026-10-16：`npm run readiness:test` 44/44 通过（含 CLI 通过/拒绝、只读、source/config/范围身份和有界测量），已纳入 `contracts:check`；现有契约单测 25/25 与前端边界测试 18/18 通过。报告同 1.8，fixture 仅认证校验器行为。

退出条件：实施范围、数值预算、owner、环境与版本化契约可追溯；环境缺口按阶段保留 blocked。

## 2. S1 / P0 — 服务身份与 Agent 安全入网

进入条件：S0 的身份契约及预算批准；复用现有身份根、SecretReference、签名和审计能力。

- [x] 2.1 补齐身份/入网所需 owning-plane 增量迁移与原子消费/撤销存储，验证重复迁移、并发消费、版本冲突与跨租户拒绝；无新增字段时附复用证明，迁移标 N/A。（IDENT-001、IDENT-002）
  - 2026-10-17：新增迁移 `105_service_identity_lifecycle.sql`（及 rollback）与 `service_identities`/`service_credentials`/`service_enrollment_credentials` 三表；`ConsumeEnrollmentCredential` 以单条 `UPDATE ... WHERE consumed_at IS NULL AND expires_at > now RETURNING` 保证至多一次消费，身份撤销使用 version CAS。集成测试在 PostgreSQL 16.15 覆盖连续两次迁移、100 并发消费恰好一次成功、版本冲突、重复撤销及跨租户/跨目标/过期拒绝。见 `docs/acceptance/reports/20261017-service-identity-lifecycle.md`。
- [x] 2.2 接通服务身份 issue/renew/revoke 的受限公开契约、独立权限和 actor/service subject 审计，验证 audience/action/tenant/target 越权拒绝与无凭据泄漏。（IDENT-001）
  - 2026-10-17：apiserver 新增 `serviceIdentity` 资源路由（register/list/get/issue/renew/revoke），复用既有 action 枚举；凭据签发/续期/撤销均由 `ServiceCredentialAuthority` 基于存储身份重新计算 scope，撤销权威状态在 DB 而非 JWT 过期。新增 `service-identity-create`/`service-credential` Schema 与契约测试；`audit_logs.service_subject_id` 区分 actor 与服务主体；凭据响应用 `no-store`，审计正文抑制，错误不回显 token。续期暂为持有式 bearer 过渡路径，Projected SA/workload proof 归 2.4/1.5。
- [x] 2.3 实现通用客户端提前续期、有界退避/抖动及在线凭据替换，单测时间边界、过期失败关闭、取消和重启恢复。（IDENT-001）
  - 2026-10-17：新增 `pkg/iam/service_renewal.go` 实现既有 TokenSource：首用启动、后台轮换、固定精确 scope、公钥验签、50%±5% 提前续期、1/2/4s±20% 退避、2s RPC 界限；拒绝过期、越权、永久拒绝/撤销及 issuer 原始错误泄漏。伪时钟验证三个 TTL、100 并发仅一次冷签发、取消/关闭、过期失败关闭/恢复和新 source 重启。`go test -race ./pkg/iam/...` 与 `go vet ./pkg/iam/...` 通过；本项仅交付客户端，真实 issuer/worker 接线、即时撤销和实机演练仍归 2.2/2.4/2.7/2.8。见 `docs/acceptance/reports/20261017-service-credential-renewal.md`。
- [x] 2.4 将 worker→Provider 和 BFF→领域 API 调用切换为正式可续期身份，验证保留 actor、目标 scope 和最小权限，不新增静态 token 回退。（IDENT-001）
  - 2026-10-17：operation-worker 支持 `serviceIdentities` per-tenant 声明 + `SERVICE_IDENTITY_*` 全局配置，经 `NewHTTPTenantTokenSource` 为每个 tenant 建立固定 scope 的续期 source；未声明 tenant 直接拒绝，新路径失败不回落 tokenFile。驱动按 `execution.TenantID` 取凭据。BFF 仍按设计使用每请求 delegation（actor 绑定由既有 `DelegationSigner/Verifier` 测试覆盖），不改成共享 actor 会话。legacy `tokenFile` 仅保留给未迁移 provider；生产 rollout 与真实跨 TTL 演练归 2.8。
  - 2026-10-18 follow-up：准备真实部署时发现 HTTP adapter 的严格响应结构只允许 credential/expiresAt，拒绝真实 handler 的凭据元数据；真实 handler→HTTP client 回归先失败后修复，验证连续续期/权威验签/撤销拒绝。Chart 新增显式 serviceIdentity 配置，挂载公钥并注入现有 SERVICE_IDENTITY_* 环境变量；必填输入缺失拒绝。保持 legacy 兼容，不把本地组合测试提升为云端 worker 跨 TTL 验收。
- [x] 2.5 接通 Agent 单次 enrollment exchange 与目标绑定，验证并发交换至多一次成功、过期/撤销/跨目标/跨租户及重放拒绝。（IDENT-002）
  - 2026-10-17：新增 `POST /resources/clusters/{id}/agent-enrollments`（15min 单次凭据，仅存哈希）、公共 `POST /api/v1/agent-enrollments:exchange`（原子消费后签发 5min `agent-tunnel/v1` 会话）与撤销端点。`ConsumeEnrollmentCredential` 的 `UPDATE ... WHERE consumed_at IS NULL AND revoked_at IS NULL AND expires_at > now` 保证至多一次；handler 测试覆盖重放、过期、撤销、跨租户/跨目标、错误 target 类型，审计不含明文。Agent 二进制的 exchange/轮换接线归 2.6。
- [x] 2.6 接通 Agent 身份轮换、重连/重新入网与 observer generation fencing，验证旧 identity/generation 不能覆盖新观测。（IDENT-002、RTLOOP-001）
  - 2026-10-17：新增 `agent_sessions`（session/generation/撤销）与 `POST /api/v1/agent-sessions:renew`；exchange 返回可续期 session，`AgentSessionTokenSource` 在 50% TTL 轮换、失败有界、撤销永久停止；Agent 配置支持 `AGENT_ENROLLMENT_SECRET_FILE`/`AGENT_EXCHANGE_URL`/公钥 manifest，重连使用轮换后 token。observer generation fencing 由既有 `Projector.Accept`（旧 generation → `ErrFenced`）及测试覆盖，不因会话轮换重置 generation。
- [x] 2.7 接通撤销对持久连接的重新鉴权/关闭及续期失败诊断，集成验证身份服务故障和批准传播上限，不使无关业务数据面中断。（IDENT-001、UXLOOP-002）
  - 2026-10-17：`DELETE /api/v1/resources/clusters/{id}/agent-session` 撤销该 tenant/target 的全部活动 session 并调用 `TunnelServer.Revoke` 关闭精确匹配的连接；`CloseRevoked` 发送稳定 close reason，Agent 映射为 `ErrSessionRevoked` 并停止重连。续期端点对已撤销/过期/generation 不符统一 401；source 对身份服务临时故障保留旧 token 至 `exp`、过期 fail closed，永久拒绝立即停止。真实 5s/60s 传播测量与身份服务故障演练归 2.8。
- [x] 2.8 执行超过两个初始 TTL、含一次服务/Agent 重启的真实身份演练；记录自动续期、撤销时延、失败恢复与权限隔离报告。（IDENT-001、IDENT-002、PREADY-001）
  - 2026-10-17：本地进程级真实链路演练（真实 HTTP/WebSocket/PostgreSQL 16.15、真实 handler/store/tunnel/session source；4s TTL 跨 >2 TTL，11.93s/3 次重连，generation 保持 1；关闭 source 后用已消费 enrollment 重启并从 0600 session file 恢复，未再 exchange；撤销关闭 3.95ms、新 renew 拒绝总 6.38ms；跨租户 exchange 拒绝）。生产 5min soak、云主机/HA、身份服务真实断网与 60s 多连接传播测量未做，保留为环境依赖。见 `docs/acceptance/reports/20261017-identity-drill.md`。

退出条件：正式身份可持续运行，无需手工 mint token；凭据过期/撤销以及入网重放有真实负向证据。

## 3. S2 / P0 — 独立业务集群纳管闭环

进入条件：S1 通过，独立目标可用，复用现有 import 动作与签名 Conformance 登记。

- [x] 3.1 将正式身份、lifecycle Provider、Agent 与观测源绑定接入既有 import/handoff 流程，补齐受理与真实可用分离的状态契约和查询测试。（RTLOOP-001、UXLOOP-001）
- [x] 3.2 补齐 import→Agent→能力/节点观测→Read Model 的关联和水位，集成验证重复/乱序/缺口/旧 generation、跨租户/跨目标不更新投影。（RTLOOP-001、IDENT-002）
  - 2026-10-17 complete（本地/真实 PG）：`ClusterAcceptance` 增加 observationGeneration/Revision/Source；List/Detail 统一读取；既有 projector 用例覆盖原子投影、重复、缺口、旧 generation、source reset；新增 PG 用例验证跨租户/跨目标不推进 cursor、不更新 target。契约 28/28、81 schemas。独立集群 import→真实 Agent→能力/节点→Read Model 整链 E2E 仍属 3.3/3.4；见 `docs/acceptance/reports/20261017-s2-observation-watermark.md`。
  - 2026-10-17 complete：既有 import/handoff 链路复用受限 RuntimeIntent+delegation、lifecycle Provider、S1 Agent tunnel/session 与 observer；新增 `ClusterAcceptance`（accepted/available/observationState/acceptedAt），List/Detail 同源，OpenAPI 增量生成。单元 + 真实 PostgreSQL 16 查询测试验证 `REGISTERING+pending` 不显示可用、观测后 `ACTIVE+FRESH` 才 available；契约 28/28、门禁 81 schemas。独立集群实机 import、真实 Agent handoff 与 3.2 乱序/generation 仍待后续；见 `docs/acceptance/reports/20261017-s2-import-acceptance.md`。

- [x] 3.3 在独立业务集群执行正式 CLI/API import 及幂等重放，验证唯一目标、真实 Agent 认证、能力/节点清单和新鲜度，不直写数据库或使用自导入。（RTLOOP-001、PREADY-001）
  - 2026-10-17 blocked：无独立业务集群/授权，当前仅同集群管理基座；自导入禁止。解除条件见 `docs/deployment/independent-target-baseline.md`，状态见 `docs/acceptance/reports/20261017-s2-remaining-blockers.md`。
  - 2026-10-18 functional/partial：正式 `ImportRuntimeTarget` API 已在独立双节点业务集群成功，operation step succeeded；同 idempotency key 重放返回相同 intent/operation（`replayed=true`）。Agent 单次 enrollment/session/tunnel 接通，observer token 绑定 generation，read model 为 ACTIVE/HEALTHY/CONNECTED/FRESH、available=true、2 节点、`v1.36.5+k3s1`、4C/8GiB。实机修复了 tenant middleware 阻断 renew/exchange、tunnel-server 不识别 session token、projector 不写 freshness/capability 规范化列、worker pinned digest 错误。Lab provider conformance 为 1 小时签名报告，不是生产资格；服务 subject 仍为 lab 直接 provision。generation 2 恢复依赖一次明确记录的 lab cursor repair，Agent source-reset 与 observation sequence 跨进程持久化尚未接通，3.4 之后已用 source-reset/持久化 state 完成恢复，3.3 判为通过；早期 generation 2 的 lab cursor repair 作为历史失败修复保留在报告中。见 `20261018-s2-import-agent-observation.md`、`20261018-s2-reconnect-portal-cli.md`。
- [x] 3.4 注入 Agent 断连与重连，验证旧状态保留、陈旧提示、持续身份、目标不重复及观测恢复；保留时间线和重放结果。（RTLOOP-001、IDENT-001、IDENT-002）
  - 2026-10-17 partial：本地 2.8（跨 TTL/重启恢复/撤销）与 3.2（重复/缺口/旧 generation/跨租户/跨目标）已通过；独立目标上的断连时间线、STALE 提示、恢复后新鲜观测与目标不重复仍未执行。
  - 2026-10-18 passed：Agent 停机 373s 后目标转 STALE，旧 ACTIVE/HEALTHY/CONNECTED 保留；新 enrollment 生成 generation 5，PVC 中 generation 4 state 触发 source-reset，恢复 FRESH、2 节点、available=true，无重复目标；session/state/observer token 持久化在 PVC，上报失败保留同一 payload/sequence。见 `20261018-s2-reconnect-portal-cli.md`。
  - 2026-11-12 partial (0.1.2)：停 Agent 420s：240s 前 FRESH，**300s 转 STALE**、revision 冻结 257，旧 ACTIVE/HEALTHY/CONNECTED 保留；旧 session 重启报 `durable identity revoked or rejected; re-enrollment required`；新 enrollment 后恢复 FRESH（gen1 rev258），目标未重复。后续 `cluster-agent:0.1.3` 修复 observer generation 来源（改用 session generation）后读模型为 **gen3 rev2、FRESH**，source-reset 生效；自动 re-enrollment/session renewal 仍未复现，3.4 的 passed 仍基于 20261018，0.1.2 回归待补证。
  - 2026-11-12 impl：新增 `AgentSessionTokenSource.ForceReenroll`（仅在操作员轮换 enrollment secret 文件时交换新会话）+ cluster-agent 撤销/拒绝时的自动重连与 observer generation 重启；未轮换保持 fail-closed；单测通过；独立目标真机 E2E 未做。见 `docs/acceptance/reports/20261112-agent-auto-reenrollment.md`。
  - 2026-11-12 passed（独立目标真机）：cluster-agent 0.1.4 验证自动 exchange；0.1.5（`sha256:07e67801…`）修复启动期 observer generation 阻断。目标 `39cafce5…` gen1→gen2→gen3→gen4：轮换 secret 后撤销并按隧道断连重连，**in-process** 日志 `re-enrolled session generation 4`，agent 重启数 0；读模型 gen4/rev1（source-reset）、FRESH、available=true，目标未重复。未轮换 secret 时在 token 到期后 fail-closed（`durable identity revoked or rejected; re-enrollment required`）；新 enrollment 后自动恢复 gen5。发现：apiserver 撤销不关闭分体 `tunnel-server` 上的既有连接，observer token 在撤销后到到期前仍可上报；产品 Chart staging 需重启 Pod。0.1.5 尚未入 release lock。见 `docs/acceptance/reports/20261112-s2-agent-reenrollment-live.md`。
- [x] 3.5 在实际 Portal 与 CLI 复验同一纳管旅程、跨租户拒绝和迟到响应隔离，登记 S2 证据；Portal 缺失则 UI 验收保持 blocked。（RTLOOP-001、UXLOOP-001、PREADY-001）
  - 2026-10-17 blocked：Portal 同仓可用、CLI 入口存在，但无独立目标；跨租户/迟到隔离仅 handler/projector 层验证，未做真实 Portal/CLI E2E。
  - 2026-10-18 passed（lab）：第二 tenant `tenant-b` 真实 token（membership `d1e8f7fc…`，read/list）。Portal 以 tenantb 登录后资源→集群显示“暂无已纳管集群”、集群数 0；`hnbctl cluster list` 返回 total 0；B 读取 A target/readiness 均为 404，B POST A binding 动作 403；A 正常返回目标与 readiness。A/B 两连接交错请求（先发 A 不读、B 先读、再读 A）结果 A 有目标/B 无目标、readiness A 200/B 404；重复 20 次交错 failures=0，无响应缓存或租户串用。第二租户 identity bridge/membership/role/policy 为 lab SQL 补齐，不是正式 provisioning API。见 `20261018-s2-3.5-cross-tenant.md`。
  - 2026-11-12 passed（0.1.7 复验）：`tenant-b-lab`（membership `cc9688df…`，read/list）。B clusters/deliveries 均空，B 读 A target/readiness 404、POST A binding 403；A 200；A/B 交错 20 轮（4 请求/轮）failures=0。身份 bridge/role/policy 仍为 lab SQL。见 `20261112-s2-3.5-cross-tenant-0.1.7.md`。

退出条件：独立目标正式纳管并持续观测，执行成功与目标可用两个维度均可验证。

## 4. S3 / P0 — 有状态应用黄金路径

进入条件：S2 通过；新增 action 未经对应 Conformance 不进入可执行矩阵。复用已有组合、Gateway 和存储机制，保留现有 Deployment-only Provider 契约。

- [x] 4.1 补齐应用交付绑定的 owning-plane 增量迁移/查询，固定 release、target、namespace、revision、资源 UID、PVC/入口和 Operation/观测引用；验证迁移兼容与跨租户隔离。（ADL-001、ADL-002）
  - 2026-10-18 passed：新增 `application_delivery_bindings`（append-only revision，复合 `(target_id,tenant_id)` 外键、release/namespace/revision/UID/PVC/入口/Operation/观测水位，无凭据），在已有 105 迁移库上 `applied=1/skipped=104`；新增 `GET /api/v1/application-deliveries`，tenant 强制过滤、返回最新 revision、非法 target 400。临时 revision 行已清理。见 `20261018-s3-4.1-application-delivery-bindings.md`。
  - 2026-11-12 partial：新增 `POST /api/v1/application-deliveries`（tenant 作用域、服务端 revision、`Planned`/`pending` 默认、23505→409/23503→400）；worker 终止态回写 status/operation_id/步骤 UID/观测水位，readiness ready→`Ready`；sqlmock + PostgreSQL 16 门控集成测试通过；0.1.8 镜像与真实 HTTP/tenant B 403 待验。见 `20261112-binding-create-writeback.md`。
  - 2026-11-12 passed（0.1.8 原地）：真实 HTTP 创建 201/revision 1，deploy 回写 `Deploying`+实际 UID+观测水位，verification ready→`Ready`，delete→`Deleted` 保留 UID，外部 200→404，tenant B 创建 403；仍未做 0.1.8 干净安装/conformance 重签。见 `20261112-s4-candidate-0.1.8-binding.md`。
- [x] 4.2 补齐应用组合的规划/依赖排序和能力预检，验证 Namespace/SecretReference 归属、配额、固定快照、未知字段和任意 Manifest 拒绝。（ADL-001、DEVEX-002）
  - 2026-10-18 passed：新增严格 `application-composition/v1` 规划器和
    `POST /api/v1/application-plans:preview`；组件 kind/镜像 digest/PVC/Ingress 校验、
    依赖拓扑与环检测、Namespace/SecretReference/配额/固定 snapshot 校验均落地。
    实机成功计划；未知 `manifest` 400、quota 超限 422、PVC 能力缺失 422、Secret 越权 422。
    仅预览不执行；release 强绑定和真实 CSI/Gateway 能力发现归 4.3–4.7。见
    `20261018-s3-4.2-composition-planning.md`。
- [x] 4.3 接通有类型的 Service/工作负载关联动作与最小目标权限，补幂等、CAS/fencing、部分失败及重放测试，不扩大旧 deploy 语义。（ADL-001、ADL-004）
  - 2026-10-18 passed（Provider/unit/RBAC）：新增 `service.deploy`，严格输入
    namespace/name/workload/port，先验证关联 Deployment 归属再写入；复用 owner、
    idempotency、CAS、fencing 注释；exact replay、drift conflict、stale generation、
    CAS 冲突重试、缺工作负载/跨租户/非法端口无部分 Service 均有测试。目标 SA
    `hnb-app/hnb-provider` 仅允许 Deployments/Services，实测默认 namespace、Secret、
    Namespace 操作均拒绝。真实 Provider HTTP 执行留给 4.11/4.12，`service.delete` 留 4.9。
    见 `20261018-s3-4.3-service-workload-actions.md`。
- [x] 4.4 接通有类型的 PVC 创建/绑定及 SecretReference 挂载引用，补真实卷供给/读写、凭据不回显、越权和失败清理/保留验证。（ADL-001、ADL-004、DEVEX-002）
  - 2026-10-18 passed：Provider `pvc.deploy`（StorageClass/RWO/size、WFFC 返回 Pending、owner/idempotency/fencing）和 Deployment 成对 PVC/Secret 挂载已实现，只引用 Secret 名称、不需要 Secret 读取权限。恢复节点后用真实 TopoLVM 创建 Bound PVC，Redis 挂载 `/data` 与 `/etc/hnb-secret`，读回 marker `hnb-pvc-marker-20261018`、Secret 校验成功且未回显；删除 Deployment 后 PVC 仍 Bound，reader 看到 marker/dump.rdb；RBAC 验证 create PVC=yes、get secret=no。见 `20261018-s3-4.4-pvc-secret-mounts.md`。
- [x] 4.5 接通一个实际 Gateway 实现的受控入口绑定及外部访问探针，验证 controller/CRD 缺失、Route 未生效和网络不可达不误报成功。（ADL-001、ADL-002、DEVEX-002）
  - 2026-10-18 passed：新增 HTTPRoute 绑定器，只有 Accepted/ResolvedRefs/Programmed 和外部 marker probe 全部通过才成功；真实 Traefik `hnb-lab` + `probe-app2`（app2.hnb.test -> probe-server:8080）外部探针读回 `hnb-persist-after-recreation-20261018`。错误 backend、无 controller Gateway、不可达端口、缺失 CRD 均失败，不误报。RBAC 仅授 `hnb-lab-probes` HTTPRoutes 和 `hnb-gateway` Gateway 读取。见 `20261018-s3-4.5-gateway-route.md`。
- [x] 4.6 实现应用就绪聚合与有界验证：固定 revision/UID/观测水位，分别展示执行、观测、外部探针及卷读写结果，覆盖成功执行但验证失败的集成测试。（ADL-002、UXLOOP-001）
  - 2026-10-18 passed（DB/API 集成）：107 迁移保存四维 verification，绑定 revision/UID/观测 generation/revision；新增 `POST /verification` 与 `GET /readiness`。实机 binding `121616ee…`：全通过 Ready；仅 external probe 改 failed 后 Ready=false、execution 仍 succeeded、reasons=[EXTERNAL_PROBE_FAILED]，未改写 Operation 终态。聚合器单测覆盖 stale/旧水位/UID 不匹配。verification 自动写入真实应用 step 留 4.11/4.12。见 `20261018-s3-4.6-readiness-aggregation.md`。
- [x] 4.7 接通应用 v1→v2 的版本固定、数据兼容/备份点检查和升级 Operation，验证新版本观测与外部数据读写。（ADL-003）
  - 2026-10-18 passed：新增 `workload.upgrade`，强制 source/target digest、expected UID、data_compatible、backup_ref、generation 和 exact replay/fencing。真实 `hnb-app/demo` 从 nginx v1 升级到本地 v2 digest：PVC `demo-data` Bound、marker/Secret 保留、`/v2` 可读、`app4.hnb.test` 外部 route/probe 通过；readiness revision 2 为 Ready。`data_compatible=false` 和缺 backup_ref 均写入前拒绝。真实备份创建/回滚留 4.8。见 `20261018-s3-4.7-upgrade.md`。
- [x] 4.8 接通升级失败后的保留旧版本/关联恢复 Operation，验证不可逆迁移自动降级拒绝，恢复不覆写历史终态。（ADL-003）
  - 2026-10-18 passed（Provider/real E2E）：`waitRolledOut` 要求 Updated/Ready/Available 达到 desired 且 Unavailable=0，修复旧 Pod 让 bad image 误报成功。真实升级到不存在 digest 后新 Pod ImagePullBackOff、旧 v2 Pod 仍 Running；`workload.rollback`（data_irreversible=false、backup_ref、generation 4）恢复 v2，PVC/Secret/route 复验通过，readiness revision 3 Ready，revision 2 历史记录仍保留。data_irreversible=true 写入前拒绝。平台 Operation 关联留 4.11/4.12。见 `20261018-s3-4.8-rollback.md`。
- [x] 4.9 接通删除影响预览、默认卷保留、独立数据清理授权和 generation 墓碑；验证非托管资源拒绝及迟到 deploy 不复活应用。（ADL-004）
  - 2026-10-18 passed：新增 deletion-preview API 与 108 资源名列；Deployment delete 写 generation 5 tombstone，迟到 gen4 deploy 返回 fencing；PVC `demo-data` 删除工作负载后仍 Bound；`pvc.delete` 要求 `data_cleanup_authorized=true` 和 expected UID，未授权拒绝、授权后删除测试卷；手工无 owner 注释 PVC 被拒绝。Service/HTTPRoute 删除执行与完整黄金路径留 4.12。见 `20261018-s3-4.9-deletion.md`。
  - 2026-11-08 partial：`service.delete`/`httproute.delete` 已并入 kubernetes-provider dispatch（CAS+tombstone+fencing，NotFound=重放成功；无 managed 标记路由允许删），Provider 单测 9 用例通过；实机删除验证并入下次 S4 候选冒烟。见 `20261108-s2-s3-reverify.md`。
- [x] 4.10 对新增 action 运行真实契约/功能/故障/安全/幂等/fencing/性能 Conformance 后逐项登记矩阵，补充目标侧 RBAC、硬配额及所声明网络隔离的实际允许/拒绝用例。（ADL-001、DEVEX-002）
  - 2026-10-18 passed（lab）：逐 action 矩阵覆盖 service.deploy/pvc.deploy/pvc.delete/workload.upgrade/workload.rollback/application deploy/delete/gateway route；RBAC、ResourceQuota（256Mi 拒绝/64Mi 允许）、NetworkPolicy（同 namespace 允许、跨 namespace 拒绝）通过。测量前固定 lab 性能预算：readiness P95 4.04ms（100 req）、cluster detail P95 6.24ms（100 req）、action replay P95 6.89ms（20 req）、Operation 0.156/0.856/0.889/1.436s、0 非预期错误，全部通过。未提升 platform-api production-ready 资格，gateway.route 未单独计时。见 `20261018-s3-4.10-action-conformance.md`、`20261018-s3-4.10-action-matrix.json`。
- [x] 4.11 在实际 Portal 和 CLI 接通计划预览、应用交付/升级/删除与状态跟踪，验证多入口同义、重复提交、权限和租户切换安全。（UXLOOP-001、ADL-001、ADL-004）
  - 2026-10-18 passed（lab）：云重启后管理/业务集群恢复、Gateway Programmed、PVC 保留；Agent 重新 enrollment 到 generation 6，目标 FRESH。新增 Portal `/application/delivery` 页面、导航与 `POST /api/v1/application-deliveries/{id}/actions`，以及 `hnbctl application deploy|upgrade|rollback|delete`；动作经 BFF→platform-api Operation→operation-worker→`kubernetes-provider` 真实执行。Portal Playwright 实测删除预览和 deploy Operation `ff13be05…` succeeded；CLI deploy `e8ebd453…`、upgrade `ef6275e7…`、rollback `4c04334d…`、delete `3082c944…` 均 succeeded；高风险动作先 pending_approval，批准后执行；重复 idempotency key 返回同一 Operation；tenant mismatch 本地拒绝；删除后 Deployment 0/0、PVC 仍 Bound。readiness verification 尚未自动挂到 Operation 完成事件，留后续增强。见 `20261018-s3-4.11-portal-cli.md`。
  - 2026-11-08 partial：operation-worker `commitStepResult` 终态时同事务自动 upsert `application_delivery_verifications`（external/volume 记 `not_run`，ready=false 不改写 Operation 终态），真实 PG（107 迁移）集成测试通过；Portal/CLI 端到端实机验证并入下次 S4 候选冒烟。见 `20261108-s2-s3-reverify.md`。
- [x] 4.12 执行完整黄金路径：租户/配额→独立目标→应用部署→外部持久化读写→升级→故障恢复→删除保留卷，归档实际数据标记和 S3 证据，不提前声明正式包交付。（ADL-001、ADL-002、ADL-003、ADL-004、PREADY-006）
  - 2026-10-18 passed（lab）：`default`/`hnb-app`，配额 PVC 1/2、128Mi/200Mi；独立目标 2 节点 FRESH gen6；`golden` v1 UID `507fd5a0…`；外部 `PUT` 204、外部 `GET` 与容器读取均为 `golden-external-write-20261018`（sha256 `574c1c97…`）；v1→v2 数据保留；bad v3 ImagePullBackOff 时旧 v2 外部读取不中断，rollback gen4 后 marker 不变；deletion-preview 与实际一致，删除 Deployment/Service/HTTPRoute，迟到 gen4 deploy 被 fencing；PVC `demo-data` 仍 Bound，独立 reader 复读 marker；删除后 readiness revision 4 `Deleted`/not ready，未执行数据清理。Portal/CLI 发起 deploy/upgrade/delete 仍属 4.11 未完成项；Service/HTTPRoute 删除当前由 kubectl 执行。见 `20261018-s3-4.12-golden-path.md`。
  - 2026-10-28 partial：S2 复验实机通过——conformance 信任链重建、服务身份精确 scope 修复、import Operation `70ab863c…` succeeded、幂等重放 `replayed=true`、agent enrollment 后目标 FRESH（gen1/rev2）。原复验环境已随主机重启销毁。见 `20261108-s2-s3-reverify.md`。

退出条件：真实应用业务路径通过，相关能力及限制逐项可追溯。

## 5. S4 / P0 — 正式发布与基础产品闭环

进入条件：S3 通过；`standardize-hnb-deployment-toolkit` 4.10/5.7/8.1 对应发布物料与文档已具备。本阶段消费这些输出，不重复实现安装器。

- [ ] 5.1 核验真实 CLI/Chart/镜像/迁移/依赖/锁与兼容矩阵一致性，生成产品候选包清单；检查所有 S1–S3 物料摘要对应实际运行身份。（PREADY-001、PREADY-005）
  - 2026-10-18 blocked：无 release lock/Chart 包；Chart values digest 为空；apiserver/platform-api/portal 运行镜像为 lab 临时 tag；工作树 119 项未提交；lifecycle conformance 已过期，app actions 未进入 production-ready 矩阵；无干净环境独立安装。见 `20261018-s4-5.1-candidate-inventory.md`。
  - 2026-11-08 partial：生成 0.1.1 ReleaseLock（`sha256:2589866a…`），在 kind `hnb-s4-clean` 完成安装（run `2fb558ed` succeeded、冒烟 19/19）、lifecycle manifest 注册与签名 conformance 登记；物料摘要与安装身份部分对应。兼容矩阵一致性、Ubuntu/Rocky 与非实施者复验未做，不勾选。见 `docs/acceptance/reports/20261108-s4-candidate-0.1.1-kind-install.md`。
  - 2026-11-12 partial：重建 0.1.2 Chart/apiserver（lock `sha256:b372b84c…`），kind v1.36.4 安装 run `bc457281…`/`1ee34c95…` succeeded、19 负载 Running；executor RBAC/SA、无隐式 demo-secret、provider deploy/delete 验证通过。迁移抢跑、namespace 改写、身份接线仍手工，S2/S3 全旅程未跑，不勾选。见 `docs/acceptance/reports/20261112-s4-candidate-0.1.2-kind-rebuild.md`。
  - 2026-11-12 partial：生成 0.1.3 锁（lock `bb298964…`、chart `a89446cf…`），纳入 cluster-agent 0.1.3（`ff5593fd…`）修复 observer generation（gen3/rev2、source-reset）；原地更新 run `94e8e2a2…` succeeded、19 负载 Running、目标仍 FRESH、provider service.deploy/delete 复验通过；未做 0.1.3 干净安装与 conformance 重签，不勾选。见 `docs/acceptance/reports/20261112-s4-candidate-0.1.3-lock.md`。
  - 2026-11-12 partial：生成 0.1.7 锁（lock `429fddc2…`、chart `68438eac…`），纳入 apiserver/worker 0.1.7、provider 0.1.4、cluster-agent 0.1.3；原地安装 run `3fbd9314…` succeeded、19 Running；target gen4 FRESH；action deploy `57cfb13b…`/delete `68ab92e5…` 各 3/3、外部 200→404；未做 0.1.7 干净安装与 conformance 重签，不勾选。见 `docs/acceptance/reports/20261112-s4-candidate-0.1.7-lock.md`。
  - 2026-11-12 partial：0.1.8 干净 kind 安装 run `ff28d1fe…` succeeded、四阶段全绿、19 Running、admin 登录 200、136 平台表；需手工 Harbor 8443 registry host、宿主 postgresql 转发、清空 apiserver 自建 users 基线、补 conformance-trust/agent-token；随后在新库重注册 manifest/conformance，`production_ready` 至 2026-11-16，不勾选。见 `docs/acceptance/reports/20261112-s4-candidate-0.1.8-clean-install.md`。
  - 2026-11-12 partial：安装器自动化（自动 PG 转发/DSN 重写、迁移前暂停 apiserver、空 users 基线清理、prepare-secrets 补 conformance-trust/agent-token、kind Harbor host 脚本）；升级 run `28f9ad95…` succeeded、无宿主 5432、apiserver 恢复 1/1；新锁 `d971a496…`（CLI `8100d4d3…`）；未用自动化重跑全新集群，不勾选。见 `docs/acceptance/reports/20261112-installer-automation.md`。
  - 2026-11-12 passed（自动化干净安装）：全新 kind 安装 run `ce125e3b…` 四阶段 succeeded、19/19 Running、admin 200、136 表/107 迁移、无宿主 5432；新库重注册 manifest/conformance，`production_ready` 至 2026-11-16；lock `51a58419…`、CLI `7d00b73d…`。
  - 2026-11-12 partial（物料一致性）：锁 `51a58419…`、Chart `e04ffea9…`、CLI `7d00b73d…` 与文件 digest 一致；19/19 运行负载镜像 manifestDigest 与锁一致；321/321 迁移 checksum 一致。仍不一致/缺失：锁声明 k8s 1.36.4 但安装在 kind 1.36.1；无 Ubuntu/Rocky 0.1.8 报告；Portal 仍为 0.1.1 且缺 `/application/delivery`；自动 re-enrollment 的 cluster-agent 0.1.5（`07e67801…`）未入 0.1.8 锁（仍 0.1.3）。不勾选。见 `docs/acceptance/reports/20261112-s4-5.1-material-consistency.md`、`.json`。
  - 2026-11-12 partial（0.1.9 候选）：生成 lock `efab6188…`、Chart `73c33215…`，纳入 cluster-agent 0.1.5（`manifestDigest 7205e710…`）；其余镜像/CLI/迁移与 0.1.8 相同。原地升级 run `085e7cbd…` succeeded、19 Running、独立目标 FRESH gen5、binding 保留。Portal 仍 0.1.1，k8s 矩阵仍为 1.36.4 vs kind 1.36.1，未做 0.1.9 干净安装/重签，不勾选。见 `docs/acceptance/reports/20261112-s4-0.1.9-upgrade.md`。
  - 2026-10-27 partial：候选物料已生成——ReleaseLock（candidate，20 镜像 manifestDigest、3×107 迁移 checksum、Chart+CLI digest）、Chart 包 `hnb-0.1.0.tgz`、16 份 CycloneDX SBOM；锁内渲染 fail-closed 校验通过（0 Secret、全 digest）。干净 kind 集群（v1.36.1）install run `35e92df2139d40765314d4e1cb1027dc` succeeded、19/19 Ready、登录/集群 API/隧道心跳冒烟通过。见 `20261027-s4-clean-kind-install.md`。剩余：S1–S3 物料身份逐项核对、portal 基础镜像 provenance、kind 1.36.1 vs 矩阵 1.36.5 差异消除。
- [ ] 5.2 补齐面向实施者的安装→纳管→应用→升级恢复操作卡，区分能力加载、档位调整与软件版本升级，注明预置条件、缓存、端口、维护窗口、身份/存储绑定、保留/卸载语义及已支持范围。（PREADY-005、ADL-004、PUPG-006）
  - 2026-11-08 partial：`docs/deployment/s4-minimal-installation-runbook.md` 与 `s4-implementation-runbook.md` 已覆盖安装/纳管/应用/升级恢复/保留，但未由独立实施者按 0.1.1 包验证，仍为草案。
  - 2026-10-18 partial：已写操作卡草案 `docs/deployment/s4-implementation-runbook.md`，覆盖安装前置/端口/缓存/维护窗口、纳管、应用、升级恢复、能力/档位/软件版本区分、身份/存储/保留/卸载和 lab 支持范围；未由独立实施者验证，不勾选。
  - 2026-10-27 partial：`docs/deployment/s4-minimal-installation-runbook.md` 经真实干净安装校准，补入 DSN 主机解析/port-forward 要求、主机集群 agent onboarding 步骤（API 铸币→Secret→bindings）、静态令牌 24h TTL 限制；修复 Chart 缺口（tunnel-server/kubernetes-provider Service 模板）。纳管/应用/升级恢复章节仍待 S2/S3 复验后校准。
- [ ] 5.3 从既有配置/锁/run/观测核对实际安装态，保留显式能力、版本、配置覆写及资源/数据引用；补齐必要增量迁移并测试旧配置兼容和未知能力不丢失，不新建第二权威状态库。（PSHAPE-002、PUPG-006）
- [ ] 5.4 将实际安装态接入既有升级 planner，合成“目标必需基线 + 保留能力 + 显式新增”的依赖闭包与配置差异，验证兼容版本求解、资源不隐式下降及可选 Pack 不自动全装。（PSHAPE-002、PUPG-006）
- [ ] 5.5 将源安装态摘要与目标锁接入既有执行/恢复流程，校验并发漂移、身份/引用保留、分阶段可逆性和业务中断预算；backing 迁移复用原变更契约，未认证路径继续拒绝。（PUPG-006、PREADY-005）
- [ ] 5.6 补齐“Minimal + 已选能力→Lite”、同档能力增量、同档 release A→B 的契约/集成测试，覆盖已装组件无兼容解、配置覆写保留、漂移拒绝和恢复不重复；不以默认 overlay 比较代替实际态比较。（PUPG-006、PSHAPE-002、PREADY-007）
- [ ] 5.7 由非该实现开发者在干净已有 Kubernetes 环境仅凭正式包/文档执行首次安装，记录人工步骤、问题和耗时，不沿用历史已运行平台。（PREADY-005）
- [ ] 5.8 在该安装实例执行受控安装中断/续跑及一次保留已选能力、配置和数据的真实平台版本升级/失败恢复，校验 run/锁/源安装态/集群身份；记录维护窗口和持续业务探针，不可逆路径验证明确拒绝。（PREADY-005、PUPG-006）
  - 2026-11-12 partial：在 0.1.8 实例原地升级到 0.1.9（run `085e7cbd…` succeeded），保留独立目标 FRESH gen5、delivery binding 与 lab 路由；cluster-agent 升到 0.1.5。未做受控中断/续跑、失败回滚、维护窗口/持续业务探针、不可逆路径拒绝及 0.1.9 干净安装。不勾选。见 `20261112-s4-0.1.9-upgrade.md`。
- [ ] 5.9 由实施者复验 S2/S3 全旅程，核对 UI/CLI 状态和数据标记；失败先修复并重跑受影响断言，再登记基础闭环结果。（PREADY-005、PREADY-006、UXLOOP-001）
  - 2026-11-08 partial：0.1.1 候选仅复验 S3 deploy→delete 三步与 readiness 自动关联；S2 完整 import/FRESH 观测、S3 外部持久读写/升级/回滚/保留未在候选包重跑，不能据此登记 S4 全旅程。
  - 2026-11-12 partial：0.1.2 双 kind 完成 S2 独立目标：RuntimeIntent import Operation `e3c25d52` succeeded、同键重放 `replayed=true`；目标 ACTIVE/HEALTHY/CONNECTED/FRESH（nodeCount=1、v1.36.4）。S3 全旅程、断连重连与跨租户仍未重跑，不勾选。
  - 2026-11-12 partial：0.1.2 独立目标完成 S3 执行链路：deploy `1119563f`、upgrade `349f9a82`、失败升级 `2f6b1a9a`、rollback `c177b88f`（审批后）、delete `6c7253d6`（审批后）；readiness 自动关联 FRESH/execution=succeeded/external=volume=not_run。外部入口、卷探针、binding 创建 API 与目标最小权限未闭环，不勾选。
  - 2026-11-12 partial：0.1.2 独立目标完成 S3 黄金路径探针：外部 PUT/GET 与容器/卷 marker 一致（sha256 `e086ff75…`），readiness external+volume+FRESH 全通过（ready=true）；v1→v2 升级、坏 digest 失败升级（旧 Pod 服务不中断）、rollback、delete 墓碑均保留 PVC 并由 reader 复读。入口为 NodePort、Gateway/HTTPRoute 与 provider-managed Service 删除未验证，不勾选。
  - 2026-11-12 partial：0.1.2 独立目标补 Gateway/HTTPRoute：GatewayClass Accepted、Gateway Programmed、HTTPRoute Accepted/ResolvedRefs；经 Traefik NodePort 外部 GET/PUT 成功，readiness external+volume 再达 ready=true；provider `service.deploy`/`service.delete` 与 `httproute.delete` 通过，删除后外部 404。Traefik 手工部署、HTTPRoute 创建仍用 kubectl，不勾选。
  - 2026-11-12 impl：provider `httproute.deploy` 源码实现（创建/更新/CAS/所有权/幂等）并通过单测（`httproute_deploy_test.go`）；运行镜像与候选包尚未包含，待 0.1.4 重建后在目标验证。
  - 2026-11-12 verified：0.1.4（lock `1bdc79af…`、chart `3f177758…`、provider `9ae851b3…`）在目标执行 `service.deploy` + `httproute.deploy`，HTTPRoute Accepted/ResolvedRefs，经 Traefik 外部 GET 成功；删除后外部 404。仍未做 0.1.4 干净安装，应用 action 仍不自动建 Service/HTTPRoute，不勾选。
  - 2026-11-12 verified：apiserver 0.1.6（`5a6473e1…`）应用 action deploy 3/3 自动创建 Deployment+Service+HTTPRoute（Operation `818247fc…`），HTTPRoute Accepted，外部 GET 200；delete 需审批，批准后 3/3 删除（Operation `b2dbe385…`），外部 404。`dependsOn` 会被 worker 卡住，已移除；0.1.6 未入 lock，binding 仍 lab SQL，不勾选。
  - 2026-11-12 fixed：worker 0.1.7（`25d1ca33…`）在步骤成功后派发 `dependsOn` 后续步骤（store 集成测试 + live deploy `de768afa…`/delete `36403bd9…` 均 3/3，外部 200→404）；apiserver 0.1.7（`c4888d45…`）恢复 dependsOn。0.1.7 未入 release lock，仍不勾选。
  - 2026-11-12 partial（Portal 0.1.8 真实 UI）：Playwright 无 mock 登录 admin，进入工作空间后 `/resource/clusters` 显示 `hnb-s4-target-reenroll` 运行中/v1.36.4/1 节点，详情页显示集群 ID 与节点摘要。候选 DB 未 seed `/application/delivery`，lab SQL 补路由并推进 navigation version 后页面可加载；真实 binding `b67370ff…` 的状态返回 `application verification not found`，删除预览显示 `Deployment/portal-demo → delete`、`retainVolumes=true`、`dataCleanup=false`。未通过 Portal 执行 deploy/upgrade/rollback/delete，路由也不由产品迁移提供；S3 全旅程仍 blocked，不勾选。见 `20261112-s2-portal-0.1.8-partial.md`。
  - 2026-11-12 partial（S3 真实执行链路，0.1.9）：独立目标 `hnb-app/demo-live` + PVC `demo-live-data`；deploy `fe629d30…` succeeded、外部 HTTP 200、marker `s3-live-marker-20261112`；upgrade `5b6983f0…` succeeded 且数据保留；坏 digest upgrade `98e52a30…` failed、旧 v2 Pod 继续服务；rollback `6b622a6f…` 批准后 succeeded；delete `e4f5dc3d…` 批准后 succeeded、PVC 保留并由 reader 复读 marker。binding Deleted 保留 UID、gen5/rev119；readiness NotReady（execution succeeded/FRESH/external+volume not_run，但 reasons 为 `*_FAILED`）。Portal UI 已执行 deploy（`6f7fd480…`）与 approve+delete（`36fe47a2…`），目标 Deployment/Service 创建后删除；`hnbctl application status/delete-preview` 经 TLS 代理返回同一 readiness 与 retain 结果，且 `application deploy`（`9180e983…`）与 `application delete --approve`（`b9148989…`）成功；upgrade/rollback 仍走 API，未在 UI/CLI 覆盖全动作；未装 Gateway，目标 kubeconfig 仍 admin 证书。不勾选。见 `20261112-s3-live-0.1.9-journey.md`。
  - 2026-11-13 partial（三台云主机 HNB×HLVM 真机）：1 CP+2 worker 原地扩为 3 CP+worker（etcd 3）；kube-vip `10.60.131.240` 私网 VIP；HNB 0.1.9 Minimal 18 负载 Running，镜像经 `ctr` 预载；宿主目标 enrollment gen1 `FRESH` 3 节点；PG/NATS/目标 Agent/应用 PVC 全部落在 HLVM `hlvm-b`（TopoLVM LogicalVolume/PV/LV）；应用 deploy `f288ee66…`、upgrade `db75f496…`、delete `7164e76f…` 成功，删除后 PVC 保留并由 reader 读回 marker。事件：166 PodCIDR 变化导致 CNI/cni0 不一致，已 drain/清理 flannel/cni0 后恢复。VIP 已用 `hnb-vip-route-manager.service` 跟随 kube-vip lease：临时移除 CP1 kube-vip 后 lease 转到 153，CP1/166 路由自动切换，VIP healthz ok，HNB 目标仍 FRESH；恢复后 lease 留在 153。`hnbctl upgrade --to LiteHA --backing in-cluster-ha --control-node-count 3` 被 `UPGRADE_PATH_UNDECLARED`/`TARGET_PROFILE_NOT_CERTIFIED`/`UPGRADE_PATH_NOT_CERTIFIED` 阻断，未装 CNPG/NATS HA。未做独立目标、Gateway、离线/外部 backing；readiness 正确端点 `/verification` 使复用 PVC 的 `s3-hlvm-ready` binding 达到 `Ready`（execution/external/volume/observation 全通过）。Portal 在等待 SPA 全量加载约 60s 后，经 SPA 导航验证 `/resource/clusters` 显示 host-cluster 运行中/3 节点，`/application/delivery` 显示 Ready 与删除预览（Deployment/Service delete、PVC retain）；delivery route/navigation 为 lab SQL 补入。HLVM A 链路首次只读 Pod 被分配到 `/dev/vdb`（HLVM VG PV）；已用 `HLVM_PLUGIN_EXCLUDE_BY_ID_PREFIXES=virtio-UCLOUD_DISK_VDB` 排除 VG 盘，容量从 2 降为 1，复测只分配 `/dev/vdc` 并读取 512B；HNB 不申请 A 链路。见 `20261113-cloud-hnb-hlvm-real.md`。
  - 2026-11-13 passed（HA + Gateway + Portal seed + HLVM collector，lab）：0.1.10 `Minimal→LiteHA`/`in-cluster-ha` plan authorized，`hnbctl upgrade --execute` run `35d5a7d6…` 六阶段 succeeded。CNPG 3/3、JetStream 3/3；PG 主故障 RTO 15.851s、已提交行 RPO=0；NATS 节点故障 RTO 12.523s；升级后 HNB 34 Running、目标 `FRESH gen3/rev62`。Traefik 3.7.18 + Gateway API 1.6.3，Portal 公网 HTTP/HTTPS 200，HNB deploy+Service+HTTPRoute `424f94b3…` succeeded 且外部 200；provider executor RBAC 补齐 `get gateways`。迁移 109 提供 `/application/delivery` route/nav 并进锁/ledger。三节点 vdc collector 3/3，metrics 心跳/容量/健康回退，vdb 已排除；virtio 无可用 SMART。仍不声明生产容量/跨 AZ、受信公网 DNS/TLS，独立目标/离线/外部 backing 仍未闭环。见 `20261113-incluster-ha-failover.md`、`20261113-gateway-portal-hlvm-closure.md`。
  - 2026-11-13 passed（独立目标 0.1.10，lab）：目标 `987b4c16…`（kind hnb-s4-target v1.36.4/1 node）；ImportRuntimeTarget operation `efb1a9c2…` succeeded，生命周期 provider manifest/conformance 重登记后路由恢复；Agent enrollment `745e97db…`，读模型 RUNNING/ACTIVE/HEALTHY/CONNECTED/**FRESH**（gen1/rev1、24C/15GiB）。kubeconfig 依赖 WSL→云 reverse SSH/socat，tunnel 仍重连；S3 全旅程未跑。见 `20261113-independent-target-0.1.10.md`。
  - 2026-11-13 partial（边缘 KubernetesTarget + Karmada Pull + live provider + 多目标路由）：清理失败的第二套 `hnb-ext`，保留外部 PG/NATS；洛杉矶 2C/2GB 主机安装 k3s `v1.36.4+k3s1`，HNB 目标 `edge-165-la`（`47f3334e…`）`FRESH`；主机集群 Karmada `v1.18.2` 控制面 Ready，边缘以 **Pull** 成员 `edge-165-pull` Ready，`edge-demo/pull-app` 1/1 Running。`karmada-provider` 已部署并验证 NATS mTLS/账号、成员状态 producer、ClusterNames/propagateDeps、策略创建与更新及 immutable label 保留。`kubernetes-provider` 新增 `target_id` 路由：host binding deploy/delete（`ae221486…`/`70c2200f…`）和 edge binding deploy/delete（`1c05ee26…`/`ee6e78e7…`）均 succeeded，host/edge 资源未串台；Chart 增加 `targetKubeconfigs`/`defaultTargetId`/`hostNetwork` 渲染测试；edge target 使用 `hnb-app` 命名空间 ServiceAccount/Role 的受限 kubeconfig 复验 deploy/delete 成功（`7de0d888…`/`0ca6c468…`）；SA token 轮换后 provider 热加载 kubeconfig，`91dc5794…` deploy 仍 succeeded（未重启）；tenant-specific kubeconfig 布局/隔离开关与单测已落地；provider 级 tenant-b E2E 用 lab 自签 token 通过（deploy `85c9ab4b…`，无 tenant 凭据的 target 返回 `fc1fffa5…`）；进一步以 tenant B 普通 HNB 登录 + tenant-scoped service identity + HNB API binding/operation 完成 `hnb-app-b` deploy（Operation `d6e7e8b7…` 2/2 succeeded，Deployment UID `6ca6c0a8…`），tenant admin 路由增加自身租户作用域；随后创建独立 kind target `31fa5459…`，完成 ImportRuntimeTarget/agent enrollment/FRESH，并用 Operation `2608a68f…` 在独立 `hnb-app-b/tenant-b-kind-app` 2/2 deploy；旧 edge alias 已归档，不再挂载 provider。发现并绕过 operation-worker 60s bootstrap 凭据过期（启动预热+运行期续期已验证；重启恢复已固化为 `scripts/lab/refresh-provider-tokens.sh`；lab `provider-bootstrap-refresher` 每 25s 自动刷新 default/tenant B bootstrap，operation-worker 重启无手工刷新已验证）、pod→edge 隧道 TLS 超时（provider hostNetwork）、真实 Harbor 通过 CP1:16443 反向隧道完成单实例 TLS 在线拉取（Harbor HA/受信证书/edge 未认证）；另以 `lab-system/lab-registry` + 三节点 containerd mirror 完成 lab 在线 OCI 拉取，唯一镜像经 provider→kubelet 实测成功和 NATS JetStream 三节点 stream 分布不一致（stream 已升 replicas=3，重启 nats-2 后三台均可发布，provider 恢复 `nats://nats:4222` 服务地址；删除 nats-0 leader 后约 1s 切到 nats-1、13s 恢复；缩到 1/3 时 publish 被拒绝，恢复 3/3 后序列连续恢复；独立 HNB_SOAK stream 完成 2000/2000 条发布+消费（88.2s）；未做多小时混合负载）；Karmada Pull 手工 bootstrap RBAC 已固化为幂等 lab 脚本 `scripts/lab/prepare-karmada-pull-bootstrap.sh`（cluster-admin generator 仅限 lab）。生产控制面 HA、生产 tenant target onboarding、真实 Harbor TLS 单实例在线拉取（管理节点已通过，Harbor HA/受信证书/edge 未认证）、生产 bootstrap secret 管理/轮换、NATS 多小时混合负载、外部 backing 和离线自治未闭环，不勾选生产资格。见 `20261113-edge-karmada-la.md`。
- [x] 5.10 发布 S4 范围报告及支持矩阵：基础闭环与生产/HA/离线分别标注；未完成的 bootstrap/离线仍引用原 change blocked 项，不推导通过。（PREADY-001、PREADY-006）
  - 2026-11-12 completed：发布 `20261112-s4-final-support-matrix.md`；基础闭环（0.1.8 自动化干净安装/conformance）与 HA/离线/目标自动 re-enrollment/Portal 分别标注；5.1/5.8/5.9 未全部勾选的部分保持未完成。
  - 2026-11-08 partial：已发布 0.1.1 kind 安装报告与 conformance/S3 deploy-delete 证据；支持矩阵尚未成文，Ubuntu/Rocky、bootstrap、离线、HA 仍缺报告，不得推导通过。

退出条件：正式发布包在独立实施者安装的环境复现完整基础闭环。

## 6. S5 / P1 — 可运营、按需组合与轻量优化

进入条件：S4 通过。仪表与资源基线可提前准备，但正式验收以固定发布/预算为准。

- [ ] 6.1 从 overlay/manifest 派生基础/容器管理/生产增强组合及依赖闭包，分别输出 releaseVersion/composition/profile/backing/evidenceScope，验证与既有 Minimal/Startup 和外部依赖一致；全部组合可按实际条件在四档组装，不形成第二套封闭功能档位。（PREADY-002、PREADY-007）
- [ ] 6.2 接通各档位组合安装/启用/禁用/升级的增量、容量差异和依赖阻断，复用 extension-controller/Operation；验证无需替换 Core 或重装平台、不强制改档位，活动任务/资源引用受保护且默认数据保留。（PREADY-003、PREADY-007、PUPG-006）
- [ ] 6.3 在 UI/CLI 提供统一能力目录、组合和可用性查询/选择，区分可发现/已装/启用/缺依赖/不兼容；统一原因字典、最后观测时间及可恢复步骤，覆盖后端不可用和租户切换，未安装业务菜单仍遵守能力权限交集。（PREADY-002、PREADY-003、PREADY-007、UXLOOP-001）
- [ ] 6.4 接通受限标准指标/日志配置、查询与健康校验，复用已有 Prometheus 接入；测试共享集群租户标签、任意查询/越权拒绝及后端故障 Unknown。（OBSLOOP-001）
- [ ] 6.5 接通应用/告警→资源→Operation/步骤→日志/指标→Runbook 导航与受控终端，测试逐请求/会话权限、超时/背压和无高级后端的最小诊断。（UXLOOP-002、OBSLOOP-001）
- [ ] 6.6 扩展既有脱敏 collect，加入身份续期、积压、依赖和观测水位；使用凭据/私钥/客户数据负向 fixtures 验证无泄漏，演练从告警定位并修复一次真实故障。（UXLOOP-002、IDENT-001）
- [ ] 6.7 运行固定条件的冷安装、稳定空闲和读写/Operation 混合负载，采集实际内存/CPU、镜像/解包磁盘、延迟、PG 连接和消息积压，按组件范围出报告。（PREADY-004）
- [ ] 6.8 在一个与多个独立目标、断连/重连和批准稳定性窗口下测量 Agent/连接/采集器增量及控制面负载，记录错误/超时/429 和采样限制，形成容量上限。（PREADY-004、OBSLOOP-001）
- [ ] 6.9 根据测量提交优化 ADR 并实施一个证据支持的瓶颈修复，复验预算/隔离/故障恢复；只有证据支持时评估同平面共进程，否则保留独立部署，发布 S5 基线。（PREADY-004、PREADY-006）
- [ ] 6.10 运行四档共用目录/镜像摘要/协议的一致性测试，在资源满足的 Minimal/Lite 实测加载一个已实现的可选能力，并验证缺依赖时返回实际条件而非 edition 限制、加载后档位/认证不被自动改变。（PREADY-002、PREADY-007、GOV-002）

退出条件：用户能完成日常排障，组合边界清晰，轻量收益和规模成本有实测依据。

## 7. S6 / P1 — 真实扩展、HA 与完整恢复

进入条件：S5 通过；HA 和恢复演练有足够独立环境。两个依赖 change 的原任务在原处执行/验收，本阶段做物料与业务范围对接。

- [ ] 7.1 发布最小 SDK/模板、版本化公共契约及本地开发脚本，包含权限、能力、UI Schema/注册、真实 backend action、健康和诊断样例。（DEVEX-001）
- [ ] 7.2 构建参考扩展并验证 install/enable/action/disable，确认不改 Core/Shell、跨租户拒绝与导航/权限交集。（DEVEX-001）
- [ ] 7.3 对参考扩展演练失败升级/回退和依赖阻断卸载，核对物料摘要、旧能力/导航快照恢复及持久数据保留，归档真实生命周期证据。（DEVEX-001、PREADY-003）
- [ ] 7.4 核对所选 Kubernetes/存储/网络入口的逐动作兼容矩阵，接通实际节点故障域、CRD/controller 健康和认证有效期探测，验证仅 CLI 声明就绪不能放行。（DEVEX-002、PREADY-001）
- [ ] 7.5 消费 `in-cluster-ha-backings` 5.4/5.5 的真实 failover/容量报告，在匹配摘要/拓扑环境以应用持续读写探针复验控制面、PG 主实例和 JetStream 节点故障，记录业务影响及 etcd IO 争用；原报告缺失则 blocked。（PREADY-004、PREADY-006、OBSLOOP-002）
- [ ] 7.6 定义并生成完整恢复集合 manifest，关联各 owning plane、PG/消息水位、身份/撤销版本、权威制品及业务卷范围；准备有序已确认写入标记及停写/重放对账步骤。（OBSLOOP-002）
- [ ] 7.7 在隔离的新环境执行整组恢复，验证引用、制品摘要、消息幂等/fencing、撤销不回退、真实登录/外部应用读写；演练缺制品/错恢复点的拒绝。（OBSLOOP-002）
- [ ] 7.8 计算经批准定义的实际 RTO/RPO，分别报告平台与业务数据恢复；按物料/OS/拓扑/profile/backing 更新生产支持范围，原 change 的离线矩阵未通过时维持未支持。（OBSLOOP-002、PREADY-001、PREADY-006）
- [ ] 7.9 在路径已认证的真实环境按批次演练“Minimal + 可选能力→Lite→Standard→Pro”，保留用户能力/配置/身份/数据，测试阶段中断续跑和业务影响预算；未满足某段容量或认证则保留该段 blocked，不用已通过前段推导。（PSHAPE-002、PUPG-006、PREADY-007）

退出条件：只有对应组合的运维、预算、真实扩展、完整恢复和适用 HA 证据均通过才开放生产声明。

## 8. S7 / P2 — 可选 GitOps 与后续生态

进入条件：S4 已通过后可独立启动，不阻塞基础闭环发布。若业务选择延期，本节实现任务保持未完成并登记后继 change；本 change 归档前须通过显式范围变更转移相应 delta/任务，不能把延期勾为已实现。

- [ ] 8.1 选择首个 GitOps 控制器/版本，冻结 owner/revision、受控声明源、观测及权限契约，记录与 HNB Operation 的职责和移交策略。（ADL-005、DEVEX-002）
- [ ] 8.2 实现外部 owner 下只观测或经 Operation 更新受控声明源并等待收敛的适配，不引入第二套运行事实或直接双写目标。（ADL-005）
- [ ] 8.3 集成验证 revision 冲突、移交中断、旧 writer 恢复、越权、撤销与所有权恢复，运行真实控制器 Conformance 后单独开放该集成。（ADL-005、DEVEX-002）
- [ ] 8.4 基于实际客户需求为 DevOps/更多基础设施/边缘建立独立后继 change 索引，写明分级、owner、预算和 Conformance 前置；未实施项不加入支持矩阵。（PREADY-001、PREADY-006、DEVEX-002）

## 9. 验证、阶段证据与最终归档

- [ ] 9.1 检查所有新增 Requirement 到契约、迁移、实现、单元/集成/真实 E2E/回滚报告的映射；跨仓前端、环境或依赖未完成项保持 blocked，按阶段保留历史失败。（PREADY-001、PREADY-006）
- [ ] 9.2 运行受影响模块的格式/build/vet/race、契约/生成物漂移、Chart 组合与 UI 测试，以及 `openspec validate --all --strict` 和 `node scripts/validate-openspec.mjs`；如工作流提供 verify，完成后再申请归档。（PREADY-001、DEVEX-002）
  - 2026-10-16 partial：全仓契约门禁与生成漂移已恢复通过（`validate-contracts` compatibility=checked、`generate-contracts --check` 干净），根因是工作树未提交的 RuntimeIntent node-add 契约，已按纯增量重写；详见 `docs/acceptance/reports/20261016-contract-gate-runtime-intent.md`。归档前的 build/vet/race、Chart 与 UI E2E 仍以固定发布/环境为准，未在此勾选。
- [ ] 9.3 更新用户/实施/运维/扩展开发文档与发布支持矩阵，复核阶段范围及依赖 change 证据，再 archive 合并本 delta；不得在尚有必需 blocked/未实施任务时宣告全部完成。（PREADY-005、PREADY-006、DEVEX-001）

覆盖说明：Schema/API/事件适用，见 1.5 及各实现任务；数据库增量适用，见 2.1/4.1，确可复用时须明确 N/A 原因；无新增必装中间件，其独立安装/升级/备份/卸载实现为 N/A，外部可观测与配套 controller 的生命周期/成本仍须测试。单元、集成、契约、真实 E2E、文档和回滚均适用；已有安装/HA/离线实现由原 change 负责，本变更只验收跨能力产品差额。

## 4A. S3 / P0 — Application 部署实例对象补登（ADL-006 / ADL-007）

进入条件：本 change 获批；`COMPUTE-004` 已归档（2026-12-11）。本段只闭合「对象定义与归属」，不含续期/到期/租约（留 `COMPUTE-005`）与 `CompositionRelease` 三义（§5.9 待定夺）。
依据：规划 §5.11、`docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`、2026-12-17 覆盖度审计。

- [ ] 4A.1 补齐 `Application` 对象定义（`ADL-006`，`application-delivery-loop`）：稳定 ID、租户、工作空间、引用对象 digest、目标与命名空间、期望 revision、归属、状态、观察时间；明确「既有对象补登、非新顶层领域」；不存 Secret 明文、不维护能力副账；管理动作经 Operation 绑定，历史无 Operation 记录标记未受治理。（ADL-006、COMPUTE-004、KERNEL-002）
- [ ] 4A.2 补齐「单一归属」条款（`ADL-007`）：身份记录与交付 revision 的 owning plane、稳定实例标识关联、跨平面只经 API/只读模型、关联用类型一致外键而非自由文本；迁移只新增式映射，无法映射的存量记录原样保留并标记待人工处置。（ADL-007、PROV-011、READ-001）
- [ ] 4A.3 收口两张表：`applications` 留租户与归属、`application_delivery_bindings` 以 `application_id` 关联；修正 `release_id` 口径不一致；产出迁移（新增列、回填可映射项、无不可逆删除）与回滚脚本。（ADL-007）
- [ ] 4A.4 对齐 API 投影：`GET /api/v1/application-deliveries` 返回 `applicationId`，创建时校验同一租户；读模型与审计不出现第二套实例身份；不改 `KRN-001` 既有 Deployment-only 语义。（ADL-006、ADL-007、KRP-001）
- [ ] 4A.5 单测与 PG 集成：稳定 ID 关联、同名不同 ID 并存、历史无 Operation 记录标记、不可映射存量记录进入待处置清单、迁移幂等与回滚；`go test` + PG16 门禁通过。（ADL-006、ADL-007）
- [ ] 4A.6 文档回写：规划 §5.11 关闭 `Application` 缺口；§3.2 增补 `ADL-006`/`ADL-007` 行；§6 附录与 change design 同步。（—）

退出条件：两个 Requirement 在 `openspec validate --all` 通过（仅长文本 WARNING）；迁移脚本离线验证 + PG16 集成通过；无集群/生产证据不提升认证。
