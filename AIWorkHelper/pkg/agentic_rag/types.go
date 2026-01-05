// Package agentic_rag 实现 Agent 自主决策的检索增强生成系统
//
// 与传统 RAG 的区别：
// - 传统 RAG：用户查询 → 向量检索 → 拼接上下文 → LLM 生成（固定流程）
// - Agentic RAG：Agent 自主决策是否检索、用什么策略、如何评估质量
//
// 核心组件：
// - DecisionAgent: 决策是否需要检索及使用什么策略
// - QueryOptimizer: 优化用户查询以提高检索质量
// - HybridRetriever: 支持多种检索策略的混合检索器
// - QualityEvaluator: 评估检索结果质量并决定是否重试
package agentic_rag

import (
	"context"

	"github.com/cloudwego/eino/schema"
)

// RetrievalStrategy 检索策略类型
type RetrievalStrategy string

const (
	// StrategyNone 不需要检索，直接回答
	StrategyNone RetrievalStrategy = "none"
	// StrategyVector 向量语义检索，适合需要语义理解的问题
	StrategyVector RetrievalStrategy = "vector"
	// StrategyBM25 关键词检索，适合精确匹配专有名词的问题
	StrategyBM25 RetrievalStrategy = "bm25"
	// StrategyGraph 图谱检索，适合需要关联推理的问题
	StrategyGraph RetrievalStrategy = "graph"
	// StrategyHybrid 混合检索，结合多种策略
	StrategyHybrid RetrievalStrategy = "hybrid"
)

// String 返回策略的字符串描述
func (s RetrievalStrategy) String() string {
	switch s {
	case StrategyNone:
		return "不检索"
	case StrategyVector:
		return "向量语义检索"
	case StrategyBM25:
		return "关键词检索"
	case StrategyGraph:
		return "图谱检索"
	case StrategyHybrid:
		return "混合检索"
	default:
		return string(s)
	}
}

// RetrievalDecision 检索决策结果
type RetrievalDecision struct {
	// NeedRetrieval 是否需要检索外部知识
	NeedRetrieval bool `json:"need_retrieval"`
	// Strategy 检索策略
	Strategy RetrievalStrategy `json:"strategy"`
	// Reasoning 决策理由（用于可追溯性）
	Reasoning string `json:"reasoning"`
	// OptimizedQuery 优化后的检索查询
	OptimizedQuery string `json:"optimized_query"`
	// Confidence 决策置信度 (0-1)
	Confidence float64 `json:"confidence"`
}

// Document 检索文档
type Document struct {
	// ID 文档唯一标识
	ID string `json:"id"`
	// Content 文档内容
	Content string `json:"content"`
	// Score 相关性分数
	Score float64 `json:"score"`
	// Source 来源标识（vector/bm25/graph）
	Source string `json:"source"`
	// Metadata 元数据
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// QualityAssessment 检索质量评估结果
type QualityAssessment struct {
	// Score 质量分数 (0-1)
	Score float64 `json:"score"`
	// IsRelevant 结果是否与查询相关
	IsRelevant bool `json:"is_relevant"`
	// SuggestedAction 建议的后续动作
	SuggestedAction string `json:"suggested_action"`
	// Reasoning 评估理由
	Reasoning string `json:"reasoning"`
}

// RAGResult Agentic RAG 查询结果
type RAGResult struct {
	// Answer 最终生成的答案
	Answer string `json:"answer"`
	// Documents 使用的文档
	Documents []Document `json:"documents"`
	// Decision 决策过程记录
	Decision *RetrievalDecision `json:"decision"`
	// Quality 质量评估结果
	Quality *QualityAssessment `json:"quality,omitempty"`
	// Iterations 迭代次数（用于追踪重试）
	Iterations int `json:"iterations"`
}

// Retriever 检索器接口
type Retriever interface {
	// Search 执行检索
	Search(ctx context.Context, query string, topK int) ([]Document, error)
	// Name 返回检索器名称
	Name() string
}

// VectorRetriever 向量检索器接口
type VectorRetriever interface {
	Retriever
}

// BM25Retriever BM25 关键词检索器接口
type BM25Retriever interface {
	Retriever
}

// GraphRetriever 图谱检索器接口
type GraphRetriever interface {
	Retriever
	// QueryWithMode 使用指定模式查询
	QueryWithMode(ctx context.Context, query string, mode string) ([]Document, error)
}

// Reranker 重排序器接口
type Reranker interface {
	// Rerank 对文档进行重排序
	Rerank(ctx context.Context, query string, docs []Document, topK int) ([]Document, error)
}

// AgenticRAGConfig Agentic RAG 配置
type AgenticRAGConfig struct {
	// MaxIterations 最大迭代次数（用于质量不佳时的重试）
	MaxIterations int
	// QualityThreshold 质量阈值，低于此值会触发重试
	QualityThreshold float64
	// DefaultTopK 默认检索数量
	DefaultTopK int
	// EnableRerank 是否启用重排序
	EnableRerank bool
	// RerankTopK 重排序后保留的文档数
	RerankTopK int
	// FallbackStrategy 降级策略（当首选策略失败时使用）
	FallbackStrategy RetrievalStrategy
}

// DefaultConfig 返回默认配置
func DefaultConfig() *AgenticRAGConfig {
	return &AgenticRAGConfig{
		MaxIterations:    3,
		QualityThreshold: 0.3, // 降低阈值以适应 RRF 分数范围（RRF 最高约 0.005）
		DefaultTopK:      10,
		EnableRerank:     true,
		RerankTopK:       5,
		FallbackStrategy: StrategyHybrid, // 使用混合检索作为降级策略（向量检索不可用时）
	}
}

// Message 消息类型（用于历史记录）
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ToEinoMessages 转换为 Eino schema.Message 切片
func ToEinoMessages(messages []Message) []*schema.Message {
	result := make([]*schema.Message, len(messages))
	for i, m := range messages {
		var role schema.RoleType
		switch m.Role {
		case "user":
			role = schema.User
		case "assistant":
			role = schema.Assistant
		case "system":
			role = schema.System
		default:
			role = schema.User
		}
		result[i] = &schema.Message{
			Role:    role,
			Content: m.Content,
		}
	}
	return result
}

// FromEinoMessages 从 Eino schema.Message 切片转换
func FromEinoMessages(messages []*schema.Message) []Message {
	result := make([]Message, len(messages))
	for i, m := range messages {
		var role string
		switch m.Role {
		case schema.User:
			role = "user"
		case schema.Assistant:
			role = "assistant"
		case schema.System:
			role = "system"
		default:
			role = "user"
		}
		result[i] = Message{
			Role:    role,
			Content: m.Content,
		}
	}
	return result
}
