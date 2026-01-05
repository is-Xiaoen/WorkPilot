# 演示数据目录

本目录包含用于测试和演示 AIWorkHelper 智能办公助手功能的示例数据。

## 目录结构

```
demo/
├── knowledge/              # 知识库测试文档
│   ├── policies/           # 企业规章制度
│   │   ├── leave_policy.md     # 请假制度
│   │   ├── expense_policy.md   # 报销制度
│   │   └── attendance_policy.md # 考勤制度
│   └── technical/          # 技术文档
│       ├── api_guidelines.md    # API 设计规范
│       └── coding_standards.md  # Go 编码规范
└── meetings/               # 会议记录示例
    ├── product_review_2024q4.md  # 产品需求评审会议
    └── technical_solution_v2.md  # 技术方案讨论会议
```

## 使用场景

### 1. 知识库问答测试

将 `knowledge/` 目录下的文档导入知识库，测试以下功能：

**企业规章制度查询**:
- "请假需要提前几天申请？"
- "出差住宿标准是多少？"
- "迟到怎么处理？"
- "报销需要什么材料？"

**技术规范查询**:
- "API 接口的 URL 命名规范是什么？"
- "Go 代码的错误处理规范？"
- "HTTP 状态码应该如何使用？"

### 2. GraphRAG 关系推理测试

文档包含人员、部门、流程之间的关系，可测试多跳推理：
- "张明负责修订过哪些制度？"
- "请假审批流程涉及哪些角色？"
- "财务部的报销专员联系方式？"

### 3. 会议助手功能测试

使用 `meetings/` 目录下的会议记录测试：

**会议纪要生成**:
- 上传会议记录，AI 自动提取：主题、参会人、讨论要点、决议

**待办提取**:
- 从会议记录中识别待办事项、责任人、截止时间

### 4. Multi-Agent 协作测试

复杂任务协作场景：
- "帮我查一下请假制度，然后创建一个下周三请假的待办"
- "根据技术方案会议纪要，整理出本周的技术任务"

## 文档特点

1. **真实场景**: 模拟真实企业办公场景
2. **关系丰富**: 包含人员、部门、流程的关联关系
3. **结构清晰**: Markdown 格式，便于解析
4. **内容完整**: 涵盖常见问答场景

## 导入方式

### 方式一：通过 API 导入

```bash
# 导入知识库文档
curl -X POST http://localhost:8080/api/v1/knowledge/upload \
  -F "file=@demo/knowledge/policies/leave_policy.md"
```

### 方式二：通过 GraphRAG 导入

```bash
# 导入到 GraphRAG 构建知识图谱
curl -X POST http://localhost:8001/insert \
  -H "Content-Type: application/json" \
  -d '{"text": "$(cat demo/knowledge/policies/leave_policy.md)"}'
```

## 注意事项

- 演示数据中的公司名称、人员姓名均为虚构
- 政策条款仅作演示用途，不代表真实规定
- 建议在测试环境使用，避免影响生产数据
