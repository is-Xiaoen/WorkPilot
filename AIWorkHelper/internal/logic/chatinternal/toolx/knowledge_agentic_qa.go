package toolx

import (
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/agentic_rag"
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/zeromicro/go-zero/core/logx"
)

// KnowledgeAgenticQA 使用 Agentic RAG 的知识库问答工具
// 相比传统 RAG，Agentic RAG 具有以下优势：
// 1. 自主决策检索策略（向量/BM25/图谱/混合）
// 2. 查询优化（去噪、关键词提取、意图推断）
// 3. 多路检索 + RRF 融合
// 4. 质量评估与自动重试
// 5. Reranker 重排序优化结果
//
// 降级策略：如果 AgenticRAG 不可用，自动降级到 Meilisearch 简单检索
type KnowledgeAgenticQA struct {
	svc        *svc.ServiceContext
	agenticRAG *agentic_rag.AgenticRAG
}

// NewKnowledgeAgenticQA 创建 Agentic RAG 问答工具
func NewKnowledgeAgenticQA(svc *svc.ServiceContext) *KnowledgeAgenticQA {
	return &KnowledgeAgenticQA{
		svc:        svc,
		agenticRAG: svc.AgenticRAG,
	}
}

// Name 工具名称
func (k *KnowledgeAgenticQA) Name() string {
	return "knowledge_agentic_qa"
}

// Description 工具描述
func (k *KnowledgeAgenticQA) Description() string {
	return `An intelligent knowledge base query tool using Agentic RAG.
Use this tool when you need to inquire about work-related policies, such as employee manuals, attendance rules, etc.
This tool automatically:
- Decides the best retrieval strategy (vector/keyword/hybrid)
- Optimizes your query for better results
- Uses multiple retrieval methods and fuses results
- Reranks results for higher relevance
Keep Chinese output.`
	/*
		一个使用 Agentic RAG 的智能知识库查询工具。
		当你需要查询工作相关的政策，比如员工手册、考勤规则等时使用它。
		该工具会自动：
		- 决定最佳检索策略（向量/关键词/混合）
		- 优化查询以获得更好的结果
		- 使用多种检索方法并融合结果
		- 重排结果以提高相关性
		保持中文输出。
	*/
}

// Call 执行 Agentic RAG 问答
// 如果 AgenticRAG 不可用，自动降级到 Meilisearch 简单检索
func (k *KnowledgeAgenticQA) Call(ctx context.Context, input string) (string, error) {
	// 优先使用 Agentic RAG
	if k.agenticRAG != nil {
		return k.queryWithAgenticRAG(ctx, input)
	}

	// 降级到简单 Meilisearch 检索
	logx.WithContext(ctx).Infow("AgenticRAG unavailable, fallback to Meilisearch",
		logx.Field("query", input))
	return k.fallbackToMeilisearch(ctx, input)
}

// queryWithAgenticRAG 使用 Agentic RAG 进行查询
func (k *KnowledgeAgenticQA) queryWithAgenticRAG(ctx context.Context, input string) (string, error) {
	// 工具调用场景下，每次调用都是独立的查询请求
	// Agent 本身已经管理了对话上下文，工具层不需要重复传递历史消息
	// AgenticRAG 的 history 参数主要用于 Decision Agent 判断是否需要检索
	// 在明确的知识库查询场景下，传 nil 是可接受的
	result, err := k.agenticRAG.Query(ctx, input, nil)
	if err != nil {
		// AgenticRAG 查询失败时，尝试降级到 Meilisearch
		logx.WithContext(ctx).Infow("AgenticRAG query failed, fallback to Meilisearch",
			logx.Field("level", "warn"),
			logx.Field("query", input),
			logx.Field("error", err.Error()))
		return k.fallbackToMeilisearch(ctx, input)
	}

	return formatRAGResponse(result.Answer), nil
}

// fallbackToMeilisearch 降级到 Meilisearch 简单检索 + LLM 生成
func (k *KnowledgeAgenticQA) fallbackToMeilisearch(ctx context.Context, query string) (string, error) {
	// 检查 Meilisearch 是否可用
	if k.svc.MeilisearchClient == nil {
		return "", fmt.Errorf("知识库服务不可用，请联系管理员")
	}

	// 使用 BM25 搜索
	indexName := k.svc.Config.Meilisearch.Index
	if indexName == "" {
		indexName = "knowledge" // 默认索引名
	}
	results, err := k.svc.MeilisearchClient.Search(ctx, indexName, query, 5)
	if err != nil {
		return "", fmt.Errorf("知识库检索失败: %w", err)
	}

	// 如果没有搜索结果
	if len(results) == 0 {
		return formatRAGResponse("抱歉，在知识库中未找到相关信息。"), nil
	}

	// 构建检索到的文档内容
	var docContents []string
	for _, doc := range results {
		docContents = append(docContents, doc.Content)
	}
	docContext := strings.Join(docContents, "\n\n---\n\n")

	// 使用 LLM 生成回答
	if k.svc.EinoLLM == nil {
		// LLM 不可用，直接返回检索结果
		return formatRAGResponse("【检索结果】\n\n" + docContext), nil
	}

	// 构建 prompt
	prompt := fmt.Sprintf(`基于以下知识库内容回答用户问题。如果内容不足以回答，请如实说明。

知识库内容：
%s

用户问题：%s

请用中文回答：`, docContext, query)

	// 调用 LLM 生成
	resp, err := k.svc.EinoLLM.Generate(ctx, []*schema.Message{
		{Role: schema.User, Content: prompt},
	})
	if err != nil {
		// LLM 生成失败，返回原始检索结果
		logx.WithContext(ctx).Infow("LLM generate failed, return raw results",
			logx.Field("level", "warn"),
			logx.Field("error", err.Error()))
		return formatRAGResponse("【检索结果】\n\n" + docContext), nil
	}

	return formatRAGResponse(resp.Content), nil
}

// formatRAGResponse 格式化 RAG 响应
func formatRAGResponse(answer string) string {
	return `The following are the consultation results. When outputting, please output the results directly, do not make summaries, keep them in Chinese, and only do the original output:
` + answer
}

// IsAvailable 检查 Agentic RAG 是否可用
func (k *KnowledgeAgenticQA) IsAvailable() bool {
	return k.agenticRAG != nil
}
