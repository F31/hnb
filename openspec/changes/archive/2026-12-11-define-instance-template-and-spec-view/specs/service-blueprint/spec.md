## ADDED Requirements

### Requirement: [BLUE-006] 黄金路径模板与自服务供给

HNB SHALL 提供按 Web 服务 / 批处理 / AI 推理分类的黄金路径模板，模板内含网络、存储、安全和可观测的默认最佳实践；租户 SHALL 能通过自服务流程（CLI 或 Portal）基于模板申请环境。平台价值 SHALL 以 DORA 指标度量，SHALL NOT 将外部 IDP 门户作为服务目录的事实源。

**Traceability:** HNB53-D07, A53-07, BLUE-001, UX-001

#### Scenario: 模板化供给
- **GIVEN** 一个已发布的 Web 服务黄金路径模板
- **WHEN** 租户通过 Portal 提交申请
- **THEN** 平台生成符合模板默认值的 CompositionRelease
- **AND** 经 Operation 执行后交付环境

#### Scenario: 不引入外部事实源
- **GIVEN** 外部 IDP 门户展示的服务目录
- **WHEN** 查询某服务的真实版本与状态
- **THEN** 数据来源为平台 Read Model 而非外部门户缓存
