package agentic_rag

import (
	"AIWrokHelper/pkg/jsonparser"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/pkg/errors"
)

// DecisionAgent 检索决策 Agent
// 职责：分析用户查询，决定是否需要检索以及使用什么策略
type DecisionAgent struct {
	model model.BaseChatModel
}

// NewDecisionAgent 创建决策 Agent
func NewDecisionAgent(chatModel model.BaseChatModel) *DecisionAgent {
	return &DecisionAgent{
		model: chatModel,
	}
}

// decisionPrompt 决策提示词模板
const decisionPrompt = `你是一个检索决策专家。分析用户查询，决定最佳检索策略。

## 用户查询
{{QUERY}}

## 对话历史
{{HISTORY}}

## 决策指南

### 不需要检索的情况：
- 简单问候、闲聊（如"你好"、"谢谢"）
- 基于对话历史的追问（上下文已包含答案）
- 通用常识问题（不需要特定知识库）
- 用户明确表示不需要查询

### 需要检索时的策略选择：

1. **vector（向量语义检索）**
   - 适合：需要语义理解的开放式问题
   - 例如："公司的休假政策是什么？"、"如何申请报销？"

2. **bm25（关键词检索）**
   - 适合：包含精确专有名词、编号、特定术语的查询
   - 例如："HR-2024-001 文件在哪里？"、"张三的联系方式"

3. **graph（图谱检索）**
   - 适合：需要关联推理的复杂问题，涉及实体间关系
   - 例如："王经理负责的项目有哪些延期了？"、"这个审批需要经过谁？"

4. **hybrid（混合检索）**
   - 适合：复杂问题，可能需要多种检索结合
   - 例如："关于项目A的所有相关政策和负责人信息"

## 查询优化建议
- 去除无关的语气词和冗余表达
- 提取核心关键信息
- 如果用户查询模糊，尝试从上下文推断意图

## 输出格式（严格 JSON）
{
  "need_retrieval": true或false,
  "strategy": "none/vector/bm25/graph/hybrid",
  "reasoning": "决策理由（简短说明）",
  "optimized_query": "优化后的检索查询",
  "confidence": 0.0到1.0之间的数值
}

请只输出 JSON，不要有其他内容。`

// Decide 做出检索决策
func (d *DecisionAgent) Decide(ctx context.Context, query string, history []Message) (*RetrievalDecision, error) {
	// 构建历史记录字符串
	historyStr := formatHistory(history)

	// 替换模板变量
	prompt := strings.ReplaceAll(decisionPrompt, "{{QUERY}}", query)
	prompt = strings.ReplaceAll(prompt, "{{HISTORY}}", historyStr)

	// 调用 LLM
	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	resp, err := d.model.Generate(ctx, messages)
	if err != nil {
		return nil, errors.Wrap(err, "decision agent generate failed")
	}

	// 解析响应
	decision, err := parseDecisionResponse(resp.Content)
	if err != nil {
		// 如果解析失败，返回默认决策（使用 BM25 检索，因为向量检索器可能未配置）
		return &RetrievalDecision{
			NeedRetrieval:  true,
			Strategy:       StrategyBM25,
			Reasoning:      "解析决策失败，使用默认 BM25 检索策略",
			OptimizedQuery: query,
			Confidence:     0.5,
		}, nil
	}

	return decision, nil
}

// DecideWithContext 带上下文的决策（使用 Eino Message）
func (d *DecisionAgent) DecideWithContext(ctx context.Context, query string, history []*schema.Message) (*RetrievalDecision, error) {
	return d.Decide(ctx, query, FromEinoMessages(history))
}

// formatHistory 格式化对话历史
func formatHistory(history []Message) string {
	if len(history) == 0 {
		return "(无历史对话)"
	}

	var sb strings.Builder
	// 只取最近 5 轮对话，避免上下文过长
	start := 0
	if len(history) > 10 {
		start = len(history) - 10
	}

	for _, msg := range history[start:] {
		roleLabel := "用户"
		if msg.Role == "assistant" {
			roleLabel = "助手"
		} else if msg.Role == "system" {
			roleLabel = "系统"
		}
		sb.WriteString(fmt.Sprintf("[%s]: %s\n", roleLabel, msg.Content))
	}

	return sb.String()
}

// parseDecisionResponse 解析决策响应
func parseDecisionResponse(content string) (*RetrievalDecision, error) {
	// 尝试提取 JSON（可能被包裹在 markdown 代码块中）
	jsonStr := jsonparser.ExtractJSON(content)

	var raw struct {
		NeedRetrieval  bool    `json:"need_retrieval"`
		Strategy       string  `json:"strategy"`
		Reasoning      string  `json:"reasoning"`
		OptimizedQuery string  `json:"optimized_query"`
		Confidence     float64 `json:"confidence"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
		return nil, errors.Wrap(err, "parse decision JSON failed")
	}

	// 转换策略类型
	strategy := parseStrategy(raw.Strategy)

	// 如果不需要检索，策略设为 none
	if !raw.NeedRetrieval {
		strategy = StrategyNone
	}

	return &RetrievalDecision{
		NeedRetrieval:  raw.NeedRetrieval,
		Strategy:       strategy,
		Reasoning:      raw.Reasoning,
		OptimizedQuery: raw.OptimizedQuery,
		Confidence:     raw.Confidence,
	}, nil
}

// parseStrategy 解析策略字符串
func parseStrategy(s string) RetrievalStrategy {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "none" || s == "无" || s == "不检索":
		return StrategyNone
	case strings.Contains(s, "vector") || strings.Contains(s, "向量") || strings.Contains(s, "语义"):
		return StrategyVector
	case strings.Contains(s, "bm25") || strings.Contains(s, "keyword") || strings.Contains(s, "关键词"):
		return StrategyBM25
	case strings.Contains(s, "graph") || strings.Contains(s, "图谱"):
		return StrategyGraph
	case strings.Contains(s, "hybrid") || strings.Contains(s, "混合"):
		return StrategyHybrid
	default:
		return StrategyBM25 // 默认使用 BM25 检索（向量检索器可能未配置）
	}
}

// QuickDecide 快速决策（不使用 LLM，基于规则）
// 用于性能敏感场景或作为 LLM 决策的降级方案
func QuickDecide(query string, history []Message) *RetrievalDecision {
	query = strings.TrimSpace(query)
	queryLower := strings.ToLower(query)

	// 规则 1: 简单问候不需要检索
	greetings := []string{"你好", "hello", "hi", "嗨", "早上好", "晚上好", "谢谢", "再见", "拜拜"}
	for _, g := range greetings {
		if queryLower == g || strings.HasPrefix(queryLower, g) && len(query) < 10 {
			return &RetrievalDecision{
				NeedRetrieval:  false,
				Strategy:       StrategyNone,
				Reasoning:      "简单问候，无需检索",
				OptimizedQuery: query,
				Confidence:     0.9,
			}
		}
	}

	// 规则 2: 包含关系词使用图谱检索
	relationKeywords := []string{"负责", "属于", "包含", "关联", "依赖", "上级", "下属", "汇报", "归属"}
	for _, kw := range relationKeywords {
		if strings.Contains(query, kw) {
			return &RetrievalDecision{
				NeedRetrieval:  true,
				Strategy:       StrategyGraph,
				Reasoning:      "包含关系词，使用图谱检索",
				OptimizedQuery: query,
				Confidence:     0.7,
			}
		}
	}

	// 规则 3: 包含编号或特定格式使用 BM25
	if containsCodeOrNumber(query) {
		return &RetrievalDecision{
			NeedRetrieval:  true,
			Strategy:       StrategyBM25,
			Reasoning:      "包含编号或代码，使用关键词检索",
			OptimizedQuery: query,
			Confidence:     0.7,
		}
	}

	// 规则 4: 复杂问题使用混合检索
	if len(query) > 50 || strings.Contains(query, "以及") || strings.Contains(query, "还有") {
		return &RetrievalDecision{
			NeedRetrieval:  true,
			Strategy:       StrategyHybrid,
			Reasoning:      "复杂问题，使用混合检索",
			OptimizedQuery: query,
			Confidence:     0.6,
		}
	}

	// 默认: 使用 BM25 关键词检索（向量检索器可能未配置）
	return &RetrievalDecision{
		NeedRetrieval:  true,
		Strategy:       StrategyBM25,
		Reasoning:      "默认使用 BM25 关键词检索",
		OptimizedQuery: query,
		Confidence:     0.5,
	}
}

// containsCodeOrNumber 检查是否包含编号或代码格式
func containsCodeOrNumber(s string) bool {
	// 检查常见编号格式
	patterns := []string{
		"-20", // 年份格式如 HR-2024
		"#",   // 编号标记
		"No.", // 编号前缀
		"编号",
		"工号",
		"单号",
	}
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}

	// 检查连续数字（4位以上）
	digitCount := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digitCount++
			if digitCount >= 4 {
				return true
			}
		} else {
			digitCount = 0
		}
	}

	return false
}
