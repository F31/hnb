# 供应链门禁离线校验器（任务 4.6）

> 状态：**offline-verifier-opt-in-cli-preflight**。本轮交付纯 Go、stdlib-only
> 的离线证据校验器、静态门禁，以及 `hnbctl release verify/register` 与
> `hnbctl install|upgrade --execute` 的 **可选** 证据预检；没有运行 cosign、
> Trivy 或 Syft，没有访问 OCI Registry 或 Rekor 透明日志，也没有把校验器变成
> 部署/准入的强制门禁。
> 不能把本交付描述为“镜像已签名”“已完成漏洞扫描”或“生产供应链门禁已 enforce”。

## 1. 范围与边界

`docs/security/supply-chain-gate.yaml` 是机器可读契约，绑定 `pkg/supplychain`：

- **签名**：校验调用方提供的 cosign simple-signing 风格载荷与 ECDSA P-256
  分离签名，绑定镜像名与 `sha256` 摘要。
- **SBOM**：校验 SPDX/CycloneDX JSON 内容、manifest `sha256`、文件名和包数量。
- **Trivy**：解析 Trivy JSON 报告，按严重级别门禁，阻断 CRITICAL/HIGH。
- **聚合门禁**：锁文件中的每个镜像都必须有完整且一致的证据；缺失、多余、
  重复或主体不匹配的证据都失败。

明确未做：不调用 `cosign verify`，不拉取 OCI 签名/attestation，不校验 keyless
证书链或 OIDC 身份，不查询 Rekor，不执行 `trivy image`，不生成 SBOM，不安装
准入控制器，不在没有显式参数时强制任何发布/部署门禁。

CLI 预检：`hnbctl release verify` 与 `hnbctl release register` 新增可选参数
`--supply-chain-evidence <path>`，文件为 `hnb.supply-chain-evidence/v1` JSON
（`{schemaVersion, images: [...]}`）。不提供该参数时门禁状态为
`supply-chain=not-evaluated`（JSON `supplyChainGate`），校验结果与之前完全一致，
不会因缺少证据而拒绝现有闭包；提供参数时必须对每个锁定镜像给出完整、无多余、
无重复证据，任何输入错误、签名/SBOM/Trivy 失败或漏洞阻断都会使命令失败关闭，
且 `release register` 在向平台发出注册请求之前拒绝。

执行预检接入：`hnbctl install --execute`（existing-cluster 与 bootstrap 两条路径）
与 `hnbctl upgrade --execute` 同样接受可选的 `--supply-chain-evidence <path>`，
复用同一 `EvaluateReleaseSupplyChain` 与失败关闭语义。默认不提供该参数时状态为
`not-evaluated`（安装 JSON `supplyChainGate`、升级/管理引导输出 `supplyChain=`），
行为与之前一致。提供参数时在创建历史 run、渲染 chart、调用 applier、执行迁移、
发起平台请求或触碰集群/节点之前完成校验并拒绝失败证据；`--supply-chain-evidence`
不带 `--execute` 时按无效参数拒绝。该接入仍是可选的 CLI 执行前预检，不是部署/
准入控制器里的强制门禁，未提供证据的调用不会被拒绝。

## 2. 签名校验契约

- 载荷类型固定为 `cosign container image signature`，结构为 cosign
  simple-signing payload：`critical.identity.docker-reference` 必须等于锁定的
  镜像名，`critical.image.docker-manifest-digest` 必须等于锁定的 `sha256:` 摘要，
  `optional` 为 `null`。
- 只接受 `ecdsa-p256-sha256`：公钥必须是 PKIX `PUBLIC KEY` PEM 的 ECDSA P-256
  公钥；签名必须是 SHA-256(payload) 上的 ASN.1 ECDSA 签名。RSA、Ed25519、
  keyless 证书和其他算法一律拒绝，不存在算法降级开关。
- 签名证据里的 `image` 必须与锁定镜像完全一致；载荷或签名被篡改、主体不匹配、
  公钥类型不符、空载荷/空签名都失败关闭。

## 3. SBOM 校验

- 格式闭集为 `spdx-json` 与 `cyclonedx-json`；内容必须是非空合法 JSON。
- manifest 中的 `sha256:<64 hex>` 必须与 SBOM 内容逐字节计算的 SHA-256 一致；
  不一致返回 `SBOM_DIGEST_MISMATCH`。
- 文件名必须匹配锁名约定：`<镜像名把 / 替换为 _>.spdx.json` 或 `.cdx.json`。
- SPDX 需具备 `SPDX-*` 版本、`documentNamespace` 和非空 `packages`；
  CycloneDX 需具备 `bomFormat: CycloneDX`、`specVersion` 和非空 `components`。
  manifest 的 `packages` 必须大于 0 且等于实际解析数量。

## 4. Trivy 漏洞门禁

- 报告必须为 Trivy JSON `SchemaVersion: 2`，`ArtifactName` 必须等于锁定镜像名
  或 `镜像名@sha256:摘要`，且必须存在显式 `Results` 数组（缺失或 `null` 拒绝）。
- 每条结果必须带非空 `Target`，每条漏洞必须有 `VulnerabilityID` 与严重级别；
  严重级别闭集为 `CRITICAL`、`HIGH`、`MEDIUM`、`LOW`。`UNKNOWN`、小写值或任何
  其他值都失败关闭。
- 默认阻断 `CRITICAL` 和 `HIGH`；策略可以额外阻断 `MEDIUM`/`LOW`，但不能取消
  对 `CRITICAL`/`HIGH` 的阻断，也不能关闭“覆盖全部锁定镜像”或“拒绝多余证据”。

## 5. 失败关闭与门禁

- 稳定原因码：`LOCK_INVALID`、`POLICY_INVALID`、`EVIDENCE_MISMATCH`、
  `SIGNATURE_MISSING`、`SIGNATURE_KEY_INVALID`、
  `SIGNATURE_ALGORITHM_UNSUPPORTED`、`SIGNATURE_INVALID`、
  `SIGNATURE_SUBJECT_MISMATCH`、`SBOM_MISSING`、`SBOM_DIGEST_MISMATCH`、
  `SBOM_INVALID`、`TRIVY_MISSING`、`TRIVY_INVALID`、`TRIVY_SUBJECT_MISMATCH`、
  `TRIVY_VULNERABILITY_BLOCKED`；全部通过时只有 `GATE_PASSED`。
- 空锁文件、重复/非法镜像引用、缺失/多余/重复证据、策略弱化都使整体门禁失败；
  单个镜像的多个失败会聚合保留。
- `pkg/supplychain/supplychain_test.go` 用真实 ECDSA 密钥、SPDX/CycloneDX JSON 与
  Trivy JSON 覆盖正负路径；`cmd/hnbctl/internal/cli/release_supply_chain_test.go`
  与 `cmd/hnbctl/internal/toolkit/supply_chain_test.go` 覆盖 CLI 默认不评估、有效
  证据通过、篡改签名/CRITICAL/多余证据/缺报告/未知字段失败关闭、注册拒绝且不发
  平台请求；`cmd/hnbctl/internal/cli/execute_supply_chain_test.go` 覆盖
  install/upgrade `--execute` 默认不评估、有效证据通过、失败证据在创建 run/渲染/
  集群动作前拒绝、bootstrap 失败关闭以及无 `--execute` 拒绝参数；
  `scripts/validate_supply_chain_gate.py` 及负向单测把 Go 守卫、契约字段、文档、
  任务和登记册边界锁死。

## 6. 与生产就绪的关系

本交付是离线校验器、契约与可选 CLI 预检，不是生产供应链实施。HARD-004 仍为
`blocked`，平台仍 `productionAuthorized=false`。上线前仍需要：真实签名身份与密钥
托管、对正式锁文件和 Harbor 镜像运行 `cosign verify`/`trivy image` 并保留证据、
接入 OCI Referrer 或等价不可变关联、把门禁变成不依赖可选参数且难以绕过的部署/
准入强制门禁，并完成失败回滚演练。在此之前 4.6 复选框保持未勾。
