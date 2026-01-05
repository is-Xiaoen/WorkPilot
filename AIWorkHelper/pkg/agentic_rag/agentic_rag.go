package agentic_rag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
)

// AgenticRAG 自主决策的 RAG 系统
// 核心特点：Agent 决定是否检索、用什么策略、如何评估质量
type AgenticRAG struct {
	// 核心组件
	decisionAgent  *DecisionAgent
	queryOptimizer *QueryOptimizer
	retriever      *HybridRetriever
	reranker       Reranker
	generator      model.BaseChatModel

	// 配置
	config *AgenticRAGConfig
}

// NewAgenticRAG 创建 Agentic RAG 实例
func NewAgenticRAG(cfg *AgenticRAGBuilder) (*AgenticRAG, error) {
	if cfg.model == nil {
		return nil, errors.New("model is required")
	}

	config := cfg.config
	if config == nil {
		config = DefaultConfig()
	}

	return &AgenticRAG{
		decisionAgent:  NewDecisionAgent(cfg.model),
		queryOptimizer: NewQueryOptimizer(cfg.model),
		retriever:      cfg.retriever,
		reranker:       cfg.reranker,
		generator:      cfg.model,
		config:         config,
	}, nil
}

// AgenticRAGBuilder 构建器模式
type AgenticRAGBuilder struct {
	model     model.BaseChatModel
	retriever *HybridRetriever
	reranker  Reranker
	config    *AgenticRAGConfig
}

// NewBuilder 创建构建器
func NewBuilder() *AgenticRAGBuilder {
	return &AgenticRAGBuilder{}
}

// WithModel 设置 LLM 模型
func (b *AgenticRAGBuilder) WithModel(m model.BaseChatModel) *AgenticRAGBuilder {
	b.model = m
	return b
}

// WithRetriever 设置混合检索器
func (b *AgenticRAGBuilder) WithRetriever(r *HybridRetriever) *AgenticRAGBuilder {
	b.retriever = r
	return b
}

// WithReranker 设置重排序器
func (b *AgenticRAGBuilder) WithReranker(r Reranker) *AgenticRAGBuilder {
	b.reranker = r
	return b
}

// WithConfig 设置配置
func (b *AgenticRAGBuilder) WithConfig(c *AgenticRAGConfig) *AgenticRAGBuilder {
	b.config = c
	return b
}

// Build 构建 AgenticRAG 实例
func (b *AgenticRAGBuilder) Build() (*AgenticRAG, error) {
	return NewAgenticRAG(b)
}

// Query 执行 Agentic RAG 查询
// 这是主入口方法，实现完整的 Agentic RAG 流程
func (a *AgenticRAG) Query(ctx context.Context, query string, history []Message) (*RAGResult, error) {
	logx.WithContext(ctx).Infow("agentic_rag query started",
		logx.Field("query", query),
		logx.Field("history_len", len(history)),
	)

	// 步骤 1: Agent 决策
	decision, err := a.decisionAgent.Decide(ctx, query, history)
	if err != nil {
		logx.WithContext(ctx).Errorw("decision agent failed, using fallback",
			logx.Field("error", err),
		)
		// 决策失败，使用快速规则决策
		decision = QuickDecide(query, history)
	}

	logx.WithContext(ctx).Infow("retrieval decision made",
		logx.Field("need_retrieval", decision.NeedRetrieval),
		logx.Field("strategy", decision.Strategy),
		logx.Field("reasoning", decision.Reasoning),
		logx.Field("confidence", decision.Confidence),
	)

	// 如果不需要检索，直接生成回答
	if !decision.NeedRetrieval {
		return a.directGenerate(ctx, query, history, decision)
	}

	// 步骤 2-5: 检索流程（可能包含重试）
	return a.retrieveAndGenerate(ctx, query, history, decision)
}

// QueryWithEinoMessages 使用 Eino Message 类型的查询接口
func (a *AgenticRAG) QueryWithEinoMessages(ctx context.Context, query string, history []*schema.Message) (*RAGResult, error) {
	return a.Query(ctx, query, FromEinoMessages(history))
}

// directGenerate 不检索，直接生成回答
func (a *AgenticRAG) directGenerate(ctx context.Context, query string, history []Message, decision *RetrievalDecision) (*RAGResult, error) {
	// 构建消息
	messages := make([]*schema.Message, 0, len(history)+2)

	// 添加系统提示
	messages = append(messages, &schema.Message{
		Role:    schema.System,
		Content: "你是一个智能办公助手，帮助用户处理工作相关问题。请直接回答用户问题。",
	})

	// 添加历史对话
	messages = append(messages, ToEinoMessages(history)...)

	// 添加当前查询
	messages = append(messages, &schema.Message{
		Role:    schema.User,
		Content: query,
	})

	// 生成回答
	resp, err := a.generator.Generate(ctx, messages)
	if err != nil {
		return nil, errors.Wrap(err, "direct generate failed")
	}

	return &RAGResult{
		Answer:     resp.Content,
		Documents:  nil,
		Decision:   decision,
		Iterations: 1,
	}, nil
}

// retrieveAndGenerate 检索并生成回答
func (a *AgenticRAG) retrieveAndGenerate(ctx context.Context, query string, history []Message, decision *RetrievalDecision) (*RAGResult, error) {
	var docs []Document
	var quality *QualityAssessment
	var lastErr error

	for iteration := 1; iteration <= a.config.MaxIterations; iteration++ {
		logx.WithContext(ctx).Infow("retrieval iteration",
			logx.Field("iteration", iteration),
			logx.Field("strategy", decision.Strategy),
		)

		// 步骤 2: 查询优化（首次迭代或需要重新优化）
		optimizedQuery := decision.OptimizedQuery
		if optimizedQuery == "" {
			optimizedQuery = query
		}

		// 步骤 3: 执行检索
		if a.retriever != nil {
			docs, lastErr = a.retriever.SearchByStrategy(ctx, optimizedQuery, decision.Strategy, a.config.DefaultTopK)
			if lastErr != nil {
				logx.WithContext(ctx).Infow("retrieval failed, trying fallback",
					logx.Field("error", lastErr),
					logx.Field("strategy", decision.Strategy),
				)
				// 尝试降级策略
				if decision.Strategy != a.config.FallbackStrategy {
					decision.Strategy = a.config.FallbackStrategy
					continue
				}
				// FallbackStrategy 也失败，降级到无检索模式
				logx.WithContext(ctx).Infow("fallback strategy also failed, using direct generate",
					logx.Field("error", lastErr),
				)
				return a.directGenerate(ctx, query, history, decision)
			}

			// 调试日志：显示检索到的文档
			logx.WithContext(ctx).Infow("retrieval results",
				logx.Field("doc_count", len(docs)),
				logx.Field("strategy", decision.Strategy),
			)
			for i, doc := range docs {
				// 截取内容前100字符用于日志
				content := doc.Content
				if len(content) > 100 {
					content = content[:100] + "..."
				}
				logx.WithContext(ctx).Debugw("retrieved document",
					logx.Field("index", i),
					logx.Field("doc_id", doc.ID),
					logx.Field("score", doc.Score),
					logx.Field("source", doc.Source),
					logx.Field("content_preview", content),
				)
			}
		}

		// 步骤 4: 重排序
		if a.config.EnableRerank && a.reranker != nil && len(docs) > 0 {
			rankedDocs, err := a.reranker.Rerank(ctx, query, docs, a.config.RerankTopK)
			if err != nil {
				logx.WithContext(ctx).Infow("rerank failed, using original order",
					logx.Field("error", err),
				)
			} else {
				docs = rankedDocs
			}
		}

		// 步骤 5: 质量评估
		quality = a.evaluateQuality(ctx, query, docs)
		logx.WithContext(ctx).Infow("quality assessment",
			logx.Field("score", quality.Score),
			logx.Field("is_relevant", quality.IsRelevant),
		)

		// 质量达标或已达到最大迭代次数
		if quality.Score >= a.config.QualityThreshold || iteration >= a.config.MaxIterations {
			break
		}

		// 根据评估结果调整策略
		if quality.SuggestedAction != "" {
			newStrategy := parseStrategy(quality.SuggestedAction)
			if newStrategy != decision.Strategy {
				decision.Strategy = newStrategy
				logx.WithContext(ctx).Infow("strategy adjusted",
					logx.Field("new_strategy", newStrategy),
				)
			}
		}
	}

	// 步骤 6: 生成最终答案
	answer, err := a.generateWithContext(ctx, query, docs, history)
	if err != nil {
		return nil, errors.Wrap(err, "generate with context failed")
	}

	return &RAGResult{
		Answer:     answer,
		Documents:  docs,
		Decision:   decision,
		Quality:    quality,
		Iterations: a.config.MaxIterations,
	}, nil
}

// evaluateQuality 评估检索质量
func (a *AgenticRAG) evaluateQuality(ctx context.Context, query string, docs []Document) *QualityAssessment {
	// 基于规则的快速评估
	if len(docs) == 0 {
		return &QualityAssessment{
			Score:           0,
			IsRelevant:      false,
			SuggestedAction: "hybrid",
			Reasoning:       "无检索结果，建议使用混合检索",
		}
	}

	// 计算平均分数（RRF 分数较小，需要归一化）
	var totalScore float64
	var maxScore float64
	for _, doc := range docs {
		totalScore += doc.Score
		if doc.Score > maxScore {
			maxScore = doc.Score
		}
	}
	avgScore := totalScore / float64(len(docs))

	// 归一化 RRF 分数（RRF k=60 时最高约 0.005，归一化到 0-1）
	// 理论最高分：weight / (k + 1) ≈ 0.3/61 ≈ 0.0049
	// 实际使用最高分归一化
	normalizedAvgScore := avgScore
	if maxScore > 0 && maxScore < 0.1 {
		// RRF 分数范围，归一化
		normalizedAvgScore = avgScore / 0.01 // 假设 0.01 为"好"的 RRF 分数
		if normalizedAvgScore > 1 {
			normalizedAvgScore = 1
		}
	}

	// 检查内容相关性（改进的中文关键词匹配）
	// 对于中文，使用字符级别的包含检查
	queryLower := strings.ToLower(query)
	matchCount := 0
	for _, doc := range docs {
		docLower := strings.ToLower(doc.Content)
		// 检查查询中的任意连续3字符是否在文档中出现
		matched := false
		for i := 0; i <= len(queryLower)-3 && !matched; i++ {
			if i+3 <= len(queryLower) {
				substr := queryLower[i : i+3]
				// 跳过纯空格或标点
				if strings.TrimSpace(substr) != "" && strings.Contains(docLower, substr) {
					matched = true
				}
			}
		}
		if matched {
			matchCount++
		}
	}
	relevanceRatio := float64(matchCount) / float64(len(docs))

	// 综合评分
	qualityScore := normalizedAvgScore*0.4 + relevanceRatio*0.6
	if qualityScore > 1 {
		qualityScore = 1
	}

	assessment := &QualityAssessment{
		Score:      qualityScore,
		IsRelevant: matchCount > 0 || normalizedAvgScore > 0.3,
		Reasoning:  "",
	}

	if qualityScore < 0.2 {
		assessment.SuggestedAction = "hybrid"
		assessment.Reasoning = "检索质量较低，建议使用混合检索"
	} else if qualityScore < 0.5 {
		assessment.SuggestedAction = "bm25"
		assessment.Reasoning = "检索质量一般，建议补充关键词检索"
	} else {
		assessment.Reasoning = "检索质量良好"
	}

	return assessment
}

// generateWithContext 基于检索上下文生成回答
func (a *AgenticRAG) generateWithContext(ctx context.Context, query string, docs []Document, history []Message) (string, error) {
	// 构建上下文
	var contextBuilder strings.Builder
	contextBuilder.WriteString("## 参考资料\n\n")
	for i, doc := range docs {
		contextBuilder.WriteString("### 文档 ")
		// 修复：使用 fmt.Sprintf 而不是 rune 转换
		contextBuilder.WriteString(fmt.Sprintf("%d", i+1))
		contextBuilder.WriteString("\n")
		contextBuilder.WriteString(doc.Content)
		contextBuilder.WriteString("\n\n")
	}

	// 调试日志：打印上下文长度
	contextContent := contextBuilder.String()
	logx.WithContext(ctx).Infow("generate context",
		logx.Field("doc_count", len(docs)),
		logx.Field("context_len", len(contextContent)),
		logx.Field("query", query),
	)

	// 构建消息
	messages := make([]*schema.Message, 0, len(history)+3)

	// 系统提示
	systemPrompt := `你是一个智能办公助手。请根据提供的参考资料回答用户问题。

回答要求：
1. 基于参考资料回答，不要编造信息
2. 如果参考资料不足以回答，请诚实说明
3. 保持回答简洁专业
4. 使用中文回答`

	messages = append(messages, &schema.Message{
		Role:    schema.System,
		Content: systemPrompt,
	})

	// 历史对话（只取最近几轮）
	historyMessages := ToEinoMessages(history)
	if len(historyMessages) > 6 {
		historyMessages = historyMessages[len(historyMessages)-6:]
	}
	messages = append(messages, historyMessages...)

	// 当前查询（包含上下文）
	userMessage := contextContent + "\n## 用户问题\n" + query
	messages = append(messages, &schema.Message{
		Role:    schema.User,
		Content: userMessage,
	})

	// 生成
	resp, err := a.generator.Generate(ctx, messages)
	if err != nil {
		return "", err
	}

	return resp.Content, nil
}

// ============== 便捷方法 ==============

// QuickQuery 快速查询（使用规则决策，不调用 LLM 决策）
func (a *AgenticRAG) QuickQuery(ctx context.Context, query string, history []Message) (*RAGResult, error) {
	decision := QuickDecide(query, history)
	if !decision.NeedRetrieval {
		return a.directGenerate(ctx, query, history, decision)
	}
	return a.retrieveAndGenerate(ctx, query, history, decision)
}

// SetConfig 更新配置
func (a *AgenticRAG) SetConfig(cfg *AgenticRAGConfig) {
	a.config = cfg
}

// GetDecisionAgent 获取决策 Agent（用于直接调用）
func (a *AgenticRAG) GetDecisionAgent() *DecisionAgent {
	return a.decisionAgent
}

// GetQueryOptimizer 获取查询优化器（用于直接调用）
func (a *AgenticRAG) GetQueryOptimizer() *QueryOptimizer {
	return a.queryOptimizer
}

// ============== JSON 序列化辅助 ==============

// ToJSON 将 RAGResult 转为 JSON 字符串
func (r *RAGResult) ToJSON() string {
	data, _ := json.MarshalIndent(r, "", "  ")
	return string(data)
}

// DecisionToJSON 将 RetrievalDecision 转为 JSON 字符串
func (d *RetrievalDecision) ToJSON() string {
	data, _ := json.MarshalIndent(d, "", "  ")
	return string(data)
}
