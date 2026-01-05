package agentic_rag

import (
	"context"
	"fmt"
	"strings"

	"AIWrokHelper/pkg/graphrag"

	"github.com/pkg/errors"
)

// GraphRAGRetrieverAdapter GraphRAG 知识图谱检索器适配器
// 将 GraphRAG Python 服务客户端适配为 GraphRetriever 接口
//
// GraphRAG 使用知识图谱进行检索，适合：
// - 多跳推理问题（如"A和B的关系是什么"）
// - 实体关系查询（如"项目经理负责哪些项目"）
// - 全局概览问题（如"公司组织架构是什么"）
type GraphRAGRetrieverAdapter struct {
	client    *graphrag.Client
	queryMode graphrag.QueryMode
}

// GraphRAGAdapterConfig 适配器配置
type GraphRAGAdapterConfig struct {
	Client    *graphrag.Client   // GraphRAG 客户端
	QueryMode graphrag.QueryMode // 查询模式，默认 hybrid
}

// NewGraphRAGRetrieverAdapter 创建 GraphRAG 检索适配器
func NewGraphRAGRetrieverAdapter(cfg *GraphRAGAdapterConfig) (*GraphRAGRetrieverAdapter, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if cfg.Client == nil {
		return nil, errors.New("graphrag client is required")
	}

	queryMode := cfg.QueryMode
	if queryMode == "" {
		queryMode = graphrag.QueryModeHybrid // 默认使用混合模式
	}

	return &GraphRAGRetrieverAdapter{
		client:    cfg.Client,
		queryMode: queryMode,
	}, nil
}

// Search 执行知识图谱检索
// 实现 Retriever 接口
//
// GraphRAG 的检索与传统向量检索不同：
// 1. 返回的是基于知识图谱的回答，而非文档片段
// 2. 同时返回相关的实体和关系信息
// 3. 结果被包装为 Document 格式以保持接口一致性
func (a *GraphRAGRetrieverAdapter) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	if query == "" {
		return nil, nil
	}

	// 执行 GraphRAG 查询
	resp, err := a.client.Query(ctx, &graphrag.QueryRequest{
		Query:            query,
		Mode:             a.queryMode,
		TopK:             topK,
		IncludeEntities:  true,
		IncludeRelations: true,
	})
	if err != nil {
		return nil, errors.Wrap(err, "graphrag query")
	}

	docs := make([]Document, 0)

	// 将 GraphRAG 回答转换为主文档
	if resp.Answer != "" {
		mainDoc := Document{
			ID:      "graphrag-answer",
			Content: resp.Answer,
			Score:   1.0, // GraphRAG 回答给予最高分
			Source:  "graph",
			Metadata: map[string]interface{}{
				"type":            "answer",
				"entities_count":  len(resp.Entities),
				"relations_count": len(resp.Relations),
			},
		}
		docs = append(docs, mainDoc)
	}

	// 将实体信息转换为文档（用于补充上下文）
	for i, entity := range resp.Entities {
		if i >= topK {
			break
		}
		entityDoc := Document{
			ID:      fmt.Sprintf("entity-%s", entity.Name),
			Content: formatEntityAsContent(entity),
			Score:   0.8 - float64(i)*0.05, // 递减分数
			Source:  "graph",
			Metadata: map[string]interface{}{
				"type":        "entity",
				"entity_name": entity.Name,
				"entity_type": entity.Type,
			},
		}
		docs = append(docs, entityDoc)
	}

	// 将关系信息转换为文档
	for i, relation := range resp.Relations {
		if i >= topK {
			break
		}
		relationDoc := Document{
			ID:      fmt.Sprintf("relation-%s-%s", relation.Source, relation.Target),
			Content: formatRelationAsContent(relation),
			Score:   0.7 - float64(i)*0.05,
			Source:  "graph",
			Metadata: map[string]interface{}{
				"type":     "relation",
				"source":   relation.Source,
				"target":   relation.Target,
				"relation": relation.Relation,
			},
		}
		docs = append(docs, relationDoc)
	}

	return docs, nil
}

// Name 返回检索器名称
// 实现 Retriever 接口
func (a *GraphRAGRetrieverAdapter) Name() string {
	return "graphrag-" + string(a.queryMode)
}

// QueryWithMode 使用指定模式查询
// 实现 GraphRetriever 接口
//
// 支持的模式：
// - naive: 朴素模式，仅使用原始内容
// - local: 本地模式，使用局部图结构（适合具体问题）
// - global: 全局模式，使用全局图结构（适合概览性问题）
// - hybrid: 混合模式，结合局部和全局（推荐默认使用）
func (a *GraphRAGRetrieverAdapter) QueryWithMode(ctx context.Context, query string, mode string) ([]Document, error) {
	if query == "" {
		return nil, nil
	}

	// 转换为 QueryMode 类型
	queryMode := graphrag.QueryMode(mode)
	if queryMode == "" {
		queryMode = graphrag.QueryModeHybrid
	}

	// 执行 GraphRAG 查询
	resp, err := a.client.Query(ctx, &graphrag.QueryRequest{
		Query:            query,
		Mode:             queryMode,
		TopK:             10,
		IncludeEntities:  true,
		IncludeRelations: true,
	})
	if err != nil {
		return nil, errors.Wrap(err, "graphrag query with mode")
	}

	docs := make([]Document, 0)

	// 将 GraphRAG 回答转换为主文档
	if resp.Answer != "" {
		mainDoc := Document{
			ID:      "graphrag-answer",
			Content: resp.Answer,
			Score:   1.0,
			Source:  "graph",
			Metadata: map[string]interface{}{
				"type":            "answer",
				"query_mode":      mode,
				"entities_count":  len(resp.Entities),
				"relations_count": len(resp.Relations),
			},
		}
		docs = append(docs, mainDoc)
	}

	// 将实体和关系信息添加到文档列表（简化版）
	for i, entity := range resp.Entities {
		if i >= 5 { // 限制数量
			break
		}
		docs = append(docs, Document{
			ID:      fmt.Sprintf("entity-%s", entity.Name),
			Content: formatEntityAsContent(entity),
			Score:   0.8 - float64(i)*0.1,
			Source:  "graph",
			Metadata: map[string]interface{}{
				"type":        "entity",
				"entity_name": entity.Name,
			},
		})
	}

	return docs, nil
}

// IsAvailable 检查 GraphRAG 服务是否可用
func (a *GraphRAGRetrieverAdapter) IsAvailable(ctx context.Context) bool {
	return a.client.IsAvailable(ctx)
}

// SetQueryMode 设置查询模式
func (a *GraphRAGRetrieverAdapter) SetQueryMode(mode graphrag.QueryMode) {
	a.queryMode = mode
}

// InsertDocument 插入文档到知识图谱
// 这是一个辅助方法，用于将文档索引到 GraphRAG
func (a *GraphRAGRetrieverAdapter) InsertDocument(ctx context.Context, content string, docID string) error {
	_, err := a.client.Insert(ctx, &graphrag.InsertRequest{
		Content: content,
		DocID:   docID,
	})
	return err
}

// ============== 辅助函数 ==============

// formatEntityAsContent 将实体信息格式化为文本内容
func formatEntityAsContent(entity graphrag.EntityInfo) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("实体: %s", entity.Name))
	if entity.Type != "" {
		parts = append(parts, fmt.Sprintf("类型: %s", entity.Type))
	}
	if entity.Description != "" {
		parts = append(parts, fmt.Sprintf("描述: %s", entity.Description))
	}
	return strings.Join(parts, "; ")
}

// formatRelationAsContent 将关系信息格式化为文本内容
func formatRelationAsContent(relation graphrag.RelationInfo) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("%s -> %s", relation.Source, relation.Target))
	if relation.Relation != "" {
		parts = append(parts, fmt.Sprintf("关系: %s", relation.Relation))
	}
	if relation.Description != "" {
		parts = append(parts, fmt.Sprintf("描述: %s", relation.Description))
	}
	return strings.Join(parts, "; ")
}

// ============== 创建便捷函数 ==============

// NewGraphRAGRetriever 创建 GraphRAG 检索器的便捷函数
// 直接从配置创建，无需手动创建客户端
func NewGraphRAGRetriever(endpoint string, queryMode graphrag.QueryMode) (GraphRetriever, error) {
	client := graphrag.NewClient(&graphrag.Config{
		Endpoint: endpoint,
	})

	adapter, err := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
		Client:    client,
		QueryMode: queryMode,
	})
	if err != nil {
		return nil, err
	}

	return adapter, nil
}

// NewGraphRAGRetrieverWithClient 使用现有客户端创建检索器
func NewGraphRAGRetrieverWithClient(client *graphrag.Client, queryMode graphrag.QueryMode) (GraphRetriever, error) {
	return NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
		Client:    client,
		QueryMode: queryMode,
	})
}
