# 智能办公助手 V2.0 技术方案评审会议

**会议主题**: V2.0 技术架构方案评审
**会议时间**: 2024年10月25日 14:00-17:00
**会议地点**: 公司4楼技术会议室
**主持人**: 张伟明（技术负责人）
**记录人**: 李雪琴（后端开发组长）

---

## 参会人员

| 姓名 | 部门/职位 | 参与内容 |
|------|-----------|----------|
| 张伟明 | 技术负责人 | 主持、架构评审 |
| 李雪琴 | 后端开发组长 | Agentic RAG 方案 |
| 王志强 | 前端开发组长 | 前端架构 |
| 陈晓东 | 后端开发 | GraphRAG 服务 |
| 刘明辉 | 后端开发 | Multi-Agent 实现 |
| 赵晓峰 | 测试负责人 | 测试策略 |
| 林小雨 | 产品经理 | 需求对齐 |

---

## 一、技术预研成果汇报

### 1.1 Eino 框架评估

张伟明汇报了 Eino 框架的预研成果：

**框架优势**:
1. 原生支持 Host Multi-Agent 模式，无需手动实现调度
2. 内置可观测性（Aspect 切面），便于追踪调试
3. 支持 Chain/Graph/Workflow 多种编排模式
4. 字节内部大规模验证（抖音、豆包）

**API 验证结果**:
```go
// ReAct Agent 创建 - 已验证通过
agent, err := react.NewAgent(ctx, &react.AgentConfig{
    ToolCallingModel: model,
    ToolsConfig: react.ToolsConfig{
        Tools: tools,
    },
    MaxStep: 5,
})

// Host Multi-Agent - 已验证通过
host, err := host.NewHost(ctx, &host.HostConfig{
    ToolCallingModel: supervisorModel,
    Specialists:      specialists,
})
```

**潜在问题**:
- Claude 模型流式 tool_call 不在首个 chunk，需自定义 StreamToolCallChecker
- 部分 API 与 LangChainGo 差异较大，迁移需重构

**结论**: 推荐采用 Eino 框架，风险可控。

### 1.2 LightRAG 验证

陈晓东汇报了 LightRAG 的验证结果：

**验证环境**:
- Python 3.10
- LightRAG 1.4.9
- DashScope qwen-plus + text-embedding-v3

**测试数据**:
- 测试文档：200字企业规章制度
- 提取结果：33个实体，30个关系

**性能数据**:
| 操作 | 耗时 | 备注 |
|------|------|------|
| 文档插入 | 12.5s | 首次需构建图 |
| 简单查询 | 3.2s | 单跳关系 |
| 复杂查询 | 8.7s | 多跳推理 |

**多跳查询示例**:
```
问题："李四需要协调哪些部门？这些部门有哪些人员？"
回答：李四需要协调研发团队和产品团队。研发团队包括张三（技术负责人）、
王五（后端开发），产品团队负责需求分析工作...
```

**结论**: LightRAG 中文效果优秀，推荐采用。

---

## 二、技术架构方案

### 2.1 整体架构

张伟明展示了 V2.0 整体架构设计：

```
┌─────────────────────────────────────────────────────────┐
│                    用户交互层                            │
│           HTTP REST API / WebSocket / 文件上传           │
└───────────────────────────┬─────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────┐
│               Multi-Agent 协作层 (Eino)                  │
│  ┌───────────┐ ┌───────────┐ ┌───────────┐ ┌─────────┐  │
│  │ Supervisor│ │   Todo    │ │ Knowledge │ │ Meeting │  │
│  │   Agent   │ │   Agent   │ │   Agent   │ │  Agent  │  │
│  └───────────┘ └───────────┘ └───────────┘ └─────────┘  │
└───────────────────────────┬─────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────┐
│                   Agentic RAG 层 (Go)                    │
│  ┌─────────────────────────────────────────────────┐    │
│  │            Retrieval Decision Agent              │    │
│  │  • 判断是否需要检索                               │    │
│  │  • 选择检索策略 (向量/BM25/图谱/混合)             │    │
│  │  • 评估质量，动态调整                            │    │
│  └─────────────────────────────────────────────────┘    │
│        │              │              │                   │
│        ▼              ▼              ▼                   │
│  ┌──────────┐  ┌───────────┐  ┌──────────────┐          │
│  │  Vector  │  │   BM25    │  │   GraphRAG   │          │
│  │  (Redis) │  │(Meilisearch)  │  (Python)   │          │
│  └──────────┘  └───────────┘  └──────────────┘          │
│        │              │              │                   │
│        └──────────────┼──────────────┘                   │
│                       ▼                                  │
│              ┌──────────────┐                            │
│              │ RRF + Rerank │                            │
│              └──────────────┘                            │
└─────────────────────────────────────────────────────────┘
```

### 2.2 模块职责

李雪琴详细介绍了各模块职责：

#### Agentic RAG 模块 (`pkg/agentic_rag/`)

| 组件 | 文件 | 职责 |
|------|------|------|
| Decision Agent | `decision_agent.go` | 检索决策（LLM决策+规则降级）|
| Query Optimizer | `query_optimizer.go` | 查询优化（噪音去除、实体提取）|
| Hybrid Retriever | `retriever.go` | 混合检索（RRF融合算法）|
| Quality Evaluator | `evaluator.go` | 质量评估 + Reranker |
| Agentic RAG | `agentic_rag.go` | 主入口（Builder模式）|

**决策流程**:
```
用户查询 → QuickDecide规则判断
         → 问候语 → none（不检索）
         → 包含"关系/协作/哪些部门" → graph
         → 包含编号/具体名称 → bm25
         → 复杂问题 → hybrid
         → 默认 → vector
```

#### Multi-Agent 模块 (`pkg/multi_agent/`)

刘明辉介绍了 Multi-Agent 设计：

| 组件 | 文件 | 职责 |
|------|------|------|
| Specialist | `specialist.go` | Agent 构建器 |
| Orchestrator | `orchestrator.go` | 编排器核心 |
| Tool Provider | `tool_provider.go` | 工具管理 |

**Specialist 定义**:
```go
todoSpec := NewSpecialistBuilder("todo").
    WithDescription("处理待办任务：创建、查询、更新、删除").
    WithSystemPrompt("你是待办任务助手...").
    WithTools(todoTools).
    Build()
```

#### GraphRAG 服务 (`services/graphrag/`)

陈晓东介绍了 Python 服务设计：

| 文件 | 职责 |
|------|------|
| `main.py` | FastAPI 服务入口 |
| `lightrag_wrapper.py` | LightRAG 封装层 |
| `config.py` | 配置管理 |

**API 端点**:
```
POST /insert      - 插入文档
POST /query       - 查询知识图谱
DELETE /delete    - 删除实体
GET /entities     - 获取实体列表
GET /relations    - 获取关系列表
GET /health       - 健康检查
```

### 2.3 数据流设计

张伟明讲解了典型场景的数据流：

**场景：用户询问"请假需要提前几天申请？审批流程是什么？"**

```
1. 用户消息 → Supervisor Agent
2. Supervisor 判断：这是知识库问题 → 路由到 Knowledge Agent
3. Knowledge Agent → Agentic RAG
4. Decision Agent 决策：混合检索策略（包含流程相关词）
5. 并行检索：
   - Vector (Redis): 语义相似的请假制度内容
   - BM25 (Meilisearch): "请假" "申请" 精确匹配
   - GraphRAG: "请假" → "审批流程" 关系查询
6. RRF 融合 + Cohere Rerank
7. Quality Evaluator 评估（通过）
8. LLM 生成最终回答
9. 返回用户
```

---

## 三、技术难点讨论

### 3.1 降级策略

赵晓峰提问：如果 GraphRAG 服务不可用怎么办？

李雪琴回答设计方案：
```go
// 三级降级
func (a *AgenticRAG) Query(ctx context.Context, query string) (*Result, error) {
    // Level 1: 完整流程
    if a.graphRAG.IsAvailable() && a.meilisearch.IsAvailable() {
        return a.hybridQuery(ctx, query)
    }

    // Level 2: 无 GraphRAG
    if a.meilisearch.IsAvailable() {
        return a.vectorBM25Query(ctx, query)
    }

    // Level 3: 仅向量检索
    return a.vectorOnlyQuery(ctx, query)
}
```

**决议**: 采用此降级策略，确保服务可用性。

### 3.2 性能优化

王志强提问：Multi-Agent 多轮调用会不会太慢？

刘明辉解释：
1. 简单任务直接由 Specialist 处理，不经过 Supervisor
2. 复杂任务使用并行执行
3. 增加缓存层减少重复调用

**性能目标**:
| 场景 | 目标响应时间 |
|------|--------------|
| 简单问答 | ≤ 3s |
| 复杂检索 | ≤ 8s |
| 会议处理 | ≤ 15s |

### 3.3 可观测性

张伟明强调可观测性重要性：

**设计方案**:
```go
// AgentCallback 接口
type AgentCallback interface {
    OnAgentStart(ctx context.Context, agent string, input string)
    OnAgentEnd(ctx context.Context, agent string, output string, duration time.Duration)
    OnToolCall(ctx context.Context, tool string, input string)
    OnToolResult(ctx context.Context, tool string, result string, err error)
}

// LoggingCallback - 结构化日志
logx.Infow("agent_end",
    logx.Field("trace_id", traceID),
    logx.Field("agent", agentName),
    logx.Field("duration_ms", duration.Milliseconds()),
)

// MetricsCallback - 指标收集
- Agent 执行次数
- 成功/失败率
- 响应时间百分位 (P50/P95/P99)
```

---

## 四、测试策略

赵晓峰介绍测试策略：

### 4.1 单元测试

| 模块 | 覆盖率目标 | 关键测试点 |
|------|------------|------------|
| Agentic RAG | 70% | 决策逻辑、RRF融合 |
| Multi-Agent | 70% | 路由逻辑、工具调用 |
| GraphRAG Client | 80% | API 调用、错误处理 |

### 4.2 集成测试

```
1. 端到端流程测试
   - 用户输入 → Multi-Agent → Agentic RAG → 响应

2. 降级场景测试
   - GraphRAG 不可用
   - Meilisearch 不可用
   - LLM 超时

3. 性能测试
   - 100 并发用户
   - 平均响应时间 ≤ 5s
```

### 4.3 验收测试

林小雨补充产品验收标准：

| 指标 | 目标值 |
|------|--------|
| 问答准确率 | ≥ 85% |
| 关系推理准确率 | ≥ 80% |
| 会议纪要生成质量 | ≥ 90% |
| 待办提取召回率 | ≥ 85% |

---

## 五、风险与应对

| 风险 | 影响 | 概率 | 应对措施 | 责任人 |
|------|------|------|----------|--------|
| LLM API 限流 | 高 | 中 | 请求队列 + 重试 | 李雪琴 |
| GraphRAG 内存占用 | 中 | 中 | 分片存储 | 陈晓东 |
| Eino API 变更 | 中 | 低 | 锁定版本 | 张伟明 |
| 性能未达标 | 高 | 中 | 提前压测 | 赵晓峰 |

---

## 六、里程碑确认

| 里程碑 | 日期 | 交付物 | 责任人 |
|--------|------|--------|--------|
| M1 框架迁移 | 11/08 | Eino 基础框架、Handler 迁移 | 李雪琴 |
| M2 Agentic RAG | 11/22 | Decision Agent、混合检索 | 李雪琴 |
| M3 GraphRAG | 12/06 | Python 服务、Go 客户端 | 陈晓东 |
| M4 Multi-Agent | 12/13 | Specialist Agents、编排器 | 刘明辉 |
| M5 会议助手 | 12/20 | 会议纪要、待办提取 | 刘明辉 |
| M6 可观测性 | 12/27 | 日志、指标、追踪 | 张伟明 |
| M7 联调测试 | 01/10 | 全功能测试 | 赵晓峰 |

---

## 七、会议决议

1. **架构方案**: 通过评审，按照展示的架构实施
2. **技术栈**: Eino v0.7.11 + LightRAG 1.4.9 + Meilisearch v1.6
3. **降级策略**: 采用三级降级方案
4. **性能目标**: 简单问答 ≤3s，复杂检索 ≤8s
5. **测试覆盖率**: 核心模块 ≥70%

---

## 八、待办事项

| 序号 | 任务 | 责任人 | 截止时间 | 优先级 |
|------|------|--------|----------|--------|
| 1 | 创建 Eino 项目骨架 | 张伟明 | 10/28 | P0 |
| 2 | 实现 LangChainGo Tool 适配器 | 李雪琴 | 10/30 | P0 |
| 3 | 部署 LightRAG 开发环境 | 陈晓东 | 10/28 | P0 |
| 4 | 设计 Multi-Agent 接口 | 刘明辉 | 10/30 | P0 |
| 5 | 创建单元测试框架 | 赵晓峰 | 10/30 | P1 |
| 6 | 准备演示数据 | 林小雨 | 11/01 | P1 |
| 7 | 配置 CI/CD 流水线 | 张伟明 | 11/05 | P1 |

---

## 九、下次会议

**会议主题**: M1 框架迁移进度检查
**预定时间**: 2024年11月8日 15:00-16:00
**参会人员**: 研发团队全员

---

**会议结束时间**: 16:45

---

*本纪要由 李雪琴 整理*
*技术方案文档将于 10/28 前同步至 Confluence*
