package agentic_rag

import (
	"context"

	"AIWrokHelper/pkg/meilisearch"

	"github.com/pkg/errors"
)

// MeilisearchRetrieverAdapter Meilisearch BM25 检索器适配器
// 将 Meilisearch 客户端适配为 BM25Retriever 接口
//
// Meilisearch 使用 BM25 算法进行全文搜索，适合：
// - 关键词精确匹配
// - 包含特定术语的查询（如"项目编号 PRJ-2024-001"）
// - 中文分词搜索
type MeilisearchRetrieverAdapter struct {
	client    *meilisearch.Client
	indexName string
}

// MeilisearchAdapterConfig 适配器配置
type MeilisearchAdapterConfig struct {
	Client    *meilisearch.Client // Meilisearch 客户端
	IndexName string              // 索引名称
}

// NewMeilisearchRetrieverAdapter 创建 Meilisearch 检索适配器
func NewMeilisearchRetrieverAdapter(cfg *MeilisearchAdapterConfig) (*MeilisearchRetrieverAdapter, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if cfg.Client == nil {
		return nil, errors.New("meilisearch client is required")
	}
	if cfg.IndexName == "" {
		return nil, errors.New("index name is required")
	}

	return &MeilisearchRetrieverAdapter{
		client:    cfg.Client,
		indexName: cfg.IndexName,
	}, nil
}

// Search 执行 BM25 检索
// 实现 Retriever 接口
func (a *MeilisearchRetrieverAdapter) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	if query == "" {
		return nil, nil
	}

	// 执行 Meilisearch 搜索
	results, err := a.client.Search(ctx, a.indexName, query, topK)
	if err != nil {
		return nil, errors.Wrap(err, "meilisearch search")
	}

	// 转换为 agentic_rag.Document
	docs := make([]Document, 0, len(results))
	for _, r := range results {
		doc := Document{
			ID:       r.ID,
			Content:  r.Content,
			Score:    r.Score,
			Source:   "bm25", // 标记来源为 BM25
			Metadata: r.Metadata,
		}

		// 如果有标题，添加到元数据
		if r.Title != "" {
			if doc.Metadata == nil {
				doc.Metadata = make(map[string]interface{})
			}
			doc.Metadata["title"] = r.Title
		}

		docs = append(docs, doc)
	}

	return docs, nil
}

// Name 返回检索器名称
// 实现 Retriever 接口
func (a *MeilisearchRetrieverAdapter) Name() string {
	return "meilisearch-bm25"
}

// IndexDocuments 批量索引文档到 Meilisearch
// 这是一个辅助方法，用于将知识库文档索引到 Meilisearch
func (a *MeilisearchRetrieverAdapter) IndexDocuments(ctx context.Context, docs []Document) error {
	if len(docs) == 0 {
		return nil
	}

	// 转换为 Meilisearch 文档格式
	msDocs := make([]meilisearch.Document, len(docs))
	for i, doc := range docs {
		msDocs[i] = meilisearch.Document{
			ID:       doc.ID,
			Content:  doc.Content,
			Title:    getStringFromMetadata(doc.Metadata, "title"),
			Metadata: doc.Metadata,
		}
	}

	return a.client.AddDocuments(ctx, a.indexName, msDocs)
}

// DeleteDocuments 删除文档
func (a *MeilisearchRetrieverAdapter) DeleteDocuments(ctx context.Context, ids []string) error {
	return a.client.DeleteDocuments(ctx, a.indexName, ids)
}

// 辅助函数
func getStringFromMetadata(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// ============== 创建便捷函数 ==============

// NewMeilisearchBM25Retriever 创建 Meilisearch BM25 检索器的便捷函数
// 直接从配置创建，无需手动创建客户端
func NewMeilisearchBM25Retriever(cfg *meilisearch.Config, indexName string) (BM25Retriever, error) {
	client, err := meilisearch.NewClient(cfg)
	if err != nil {
		return nil, errors.Wrap(err, "create meilisearch client")
	}

	adapter, err := NewMeilisearchRetrieverAdapter(&MeilisearchAdapterConfig{
		Client:    client,
		IndexName: indexName,
	})
	if err != nil {
		return nil, err
	}

	return adapter, nil
}
