# 生产就绪门禁：重算与归档（HARD-001 / 12.6）

Register：`production-readiness-register.yaml`（`hnb.production-readiness/v1`）。
实现：`scripts/validate_production_readiness.py`；负向控制：
`scripts/test_validate_production_readiness.py`。CI 在 `python-gates` job 中执行
一致性校验（默认不要求授权），发布任务可加 `--require-authorized` 让未授权树失败关闭。

## 当前判定（2026-12-13）

```text
productionAuthorized = false
archive              = blocked
12 P0 gates          = 6 blocked / 6 partial / 0 certified
promotion claims     = 2 blocked / 0 certified
certified matrix     = ∅
```

这不是代码失败，而是诚实记录：本 change 完成的是让门禁**可计算**，不是让平台
**已获生产授权**。1.1–1.5（gate 本体、reason codes、hnbctl/Portal 接线）尚未勾选，
大量 P0 gate 只有 lab/functional 证据或完全没有证据。任何把它们写成 `certified`
的尝试都会被门禁拒绝。

## 门禁计算的内容

1. **聚合 12 个 P0 gate**（HARD-001…012），从 register 声明状态起步。
2. **反推真实源**：每个 gate 的 `checks` 重新从威胁模型、feature flags、SLO、
   capacity template、fleet evidence register、failure-mode matrix 和四份 runbook
   的 front matter 读取。观察值必须等于 `observed`，否则 `SOURCE_DRIFT`；源文件消失
   则 `SOURCE_UNREADABLE`。
3. **双向防漂移**：一个 gate 只有在 `observed == certifiedWhen` 时才允许 `certified`。
   `observed` 必须始终等于 `observed`，因此「只改 register 的声明」触发
   `FALSE_CERTIFICATION`，「只改源」触发 `SOURCE_DRIFT`；两者都被拒绝。
4. **证据分级**：`certified` 要求至少一条 `level: production`、`functionalTest: false`、
   报告存在且 sha256 与 `digest` 完全一致的证据。`lab`/`functional` 报告、缺失报告、
   摘要不符或非空 scope 都不算。
5. **限定范围晋升**：认证矩阵 = 所有 gate scope 的交集。一个 promotion claim 只有在
   全部 gate 认证且其 os/arch/kubernetes/cni/backing 单元落在该交集内时才 `certified`；
   未覆盖组合保持 `blocked`，越界的 `certified` 声明触发 `UNSCOPED_PROMOTION` +
   `FALSE_PROMOTION_CLAIM`。
6. **归档门**：只有 `productionAuthorized=true` **且**所有 promotion claim 认证时，
   归档才可 `certified`；否则声明 `certified` 是 `FALSE_ARCHIVE_CLAIM`，反过来元数据
   落后于已满足的证据是 `ARCHIVE_DRIFT`。

## 稳定 reason codes

`GATE_SET_INVALID`、`GATE_STATUS_INVALID`、`BLOCKER_MISSING`、`CHECK_INVALID`、
`SOURCE_UNREADABLE`、`SOURCE_DRIFT`、`FALSE_CERTIFICATION`、`EVIDENCE_MISSING`、
`EVIDENCE_NOT_PRODUCTION`、`EVIDENCE_FUNCTIONAL_TEST`、`EVIDENCE_REPORT_MISSING`、
`EVIDENCE_DIGEST_MISMATCH`、`SCOPE_MISSING`、`SCOPE_INVALID`、`UNSCOPED_PROMOTION`、
`FALSE_PROMOTION_CLAIM`、`ARCHIVE_DRIFT`、`FALSE_ARCHIVE_CLAIM`、
`SCOPE_DIMENSION_MISSING`、`EVIDENCE_SCHEMA_INVALID`。

## 信任边界

门禁只验证**声明与仓库内真实源的一致性**和证据的形式属性（级别、标记、摘要、
范围）。它不联网、不安装、不故障切换、不恢复、不校验报告作者真实性，也不能把
lab/functional 报告变成生产证据。本地文件写 `certified` 不会获得生产资格；签名/
权威报告登记与发布治理核验仍属未来工作。本批没有产出任何虚构的已批准预算、
生产运行报告或归档授权。
