# 威胁模型

机器可读版本是 [`threat-model.yaml`](threat-model.yaml)（`hnb.threat-model/v1`，14 条威胁）。本文说明怎么读、哪些结论今天站得住、先修什么。

## 这不是什么

- **不是安全审计。** `review.approver` 为 `null`，没有外部评审，也没有渗透测试记录。
- **不是合规声明。** 没有对应等保/ISO 控制项映射。
- **不是"计划中的控制"。** 只有 `enforced` 的条目才有本仓库里可失败的测试；其余按 `partial` / `gap` 记账，不按愿望记账。

`status` 的判定口径：

| status | 含义 | 硬性要求 |
| --- | --- | --- |
| `enforced` | 控制存在，且回归测试会因它被移除而失败 | **必须**至少有一条 `verification`，否则门禁直接报错 |
| `partial` | 控制存在，但有已知绕过路径或未测试面 | 必须写 `residualRisk` |
| `gap` | 本仓库没有该控制 | 必须写 `residualRisk`，不得写成"计划中" |

门禁 `scripts/validate_architecture_docs.py` 会逐个检查 `codeRefs` 与 `verification` 里的文件、函数是否还真实存在。**把代码删了而文档不改，门禁会红**——这是防止威胁模型退化成散文的唯一手段。

## 信任边界

| 边界 | 内容 | 关键事实 |
| --- | --- | --- |
| TB-1 | Ingress → apiserver | apiserver 只跑明文 HTTP，TLS 靠上游终止；`X-Forwarded-Proto` / `X-Forwarded-For` 在边界外可控 |
| TB-2 | 控制台（浏览器）→ API | Bearer 短令牌 + `hnb_refresh` HttpOnly Cookie（`/api/v1/auth`，SameSite=Lax） |
| TB-3 | 管理侧 → 候选集群 | 隧道 + 作用域受限、短 TTL 的 agent tunnel token |
| TB-4 | Provider → 目标集群 API | Provider 服务账号；karmada 有机器可校验的 GVR 白名单 |
| TB-5 | 运维工作站 → 平台（hnbctl） | 安装物料、令牌文件、support bundle 输出 |
| TB-6 | 备份产物 → 恢复目标 | PostgreSQL dump 落到保留存储，再被恢复 |

## 14 条威胁与今天的结论

| ID | 类别 | 结论 | 一句话 |
| --- | --- | --- | --- |
| T-001 | 身份伪造 | enforced | 身份头在鉴权中间件入口被清除，可信上下文只从已验证令牌重建 |
| T-002 | 令牌伪造 | enforced | ES256 + iss/aud + 60s 上限，泄漏窗口被过期时间限制而不是黑名单 |
| T-003 | 刷新重放 | enforced | 单次使用轮换，重放返回 `ErrRefreshReplay` |
| T-004 | 越权路由 | enforced | 源码级门禁要求每条核心路由都有授权元数据，未知路由默认拒绝 |
| T-005 | 跨租户读取 | **partial** | 租户来自令牌并逐查询下传，但**没有 RLS、没有跨租户负向测试** |
| T-006 | 绕过审批 | enforced | 无 `operation_id` + `approved_by` 的交接被拒；摘要绑定审批人 |
| T-007 | 密钥落盘 | partial | 信封加密 + AES-256-GCM，但主密钥托管与轮换无测试 |
| T-008 | bundle 泄漏 | enforced | 任意 JSON 顶层形态都脱敏 + 对抗性正则 + 拒绝 HTTPS→HTTP 跳转 + 过期窗口拒写 |
| T-009 | Provider 越权 | partial | 仅 karmada 有机器校验的 GVR 白名单，其余靠读 RBAC 模板 |
| T-010 | 隧道令牌盗用 | partial | 作用域 + 短 TTL，但无 mTLS，bearer 在 TTL 内可被复用 |
| T-011 | 审计可篡改 | **gap** | 只追加是约定，没有 WORM、没有哈希链、没收回应用角色的 UPDATE/DELETE |
| T-012 | 登录洪水 | partial | 按租户令牌桶（burst 20），匿名共用代理地址，无按凭据的登录节流 |
| T-013 | 明文传输 | **gap** | apiserver 不提供 TLS，也没有任何安装检查强制上游终止 TLS |
| T-014 | 控制台 XSS | **gap** | portal 清单未配置 CSP / frame-ancestors，仓库内无前端转义门禁 |
| T-015 | provider manifest 事后改写 | **enforced** | manifest 自带 ed25519 签名，每次解析都按受信密钥集校验；planner 拒绝无签名/摘要不符/已退役/不兼容/缺 rollout 的解析结果 |

## 先修这四项（按可利用性排序）

1. **T-005 跨租户负向测试。** 缺一条谓词不报错、不告警、测试也不红——这是唯一能静默泄漏租户数据的类别。至少为 operations / secrets / clusters 三条读取路径各加一个双租户用例。
2. **T-013 安装期 TLS 强制。** 目前"没有 TLS 终止"的安装可以成功，而 `Secure` 标记依赖可被伪造的 `X-Forwarded-Proto`。至少在 chart 侧对非 localhost 入口 fail-closed，或在文档中把"必须上游 TLS"写成门禁。
3. **T-011 审计不可变。** 回收 `UPDATE/DELETE` 权限或加哈希链，让"删掉一行"变成需要额外授权的动作。
4. **T-012 登录节流。** 现在匿名请求共用代理地址的桶，既容易被单点打满（自伤），也没有按凭据的尝试计数；这一项和 T-005 一样，缺的是"错误行为必须失败"的测试。

## 变更流程

- 新增威胁：必须填 `asset` / `boundary` / `codeRefs`，且 `codeRefs` 指向真实文件。
- 声称 `enforced`：必须给 `verification.file` + `tests`，函数名必须能在文件里找到（Go 用 `func TestX(`，Python 用 `def test_x(`）。
- 修完一项：改 `status`，并在 `docs/acceptance/` 留下可核对的证据；不要只改 YAML。

```bash
python3 scripts/validate_architecture_docs.py
cd scripts && python3 -m unittest test_validate_architecture_docs
```
