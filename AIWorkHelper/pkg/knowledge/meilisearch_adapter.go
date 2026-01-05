// Package knowledge 提供知识库核心功能，包括索引同步和适配器接口
package knowledge

import (
	"context"
	"fmt"

	"AIWrokHelper/internal/model"
	meili "AIWrokHelper/pkg/meilisearch"

	"github.com/pkg/errors"
)

// MeilisearchIndexAdapter Meilisearch 索引适配器
// 实现 IndexAdapter 接口，提供 Hybrid Search 能力（BM25 + 向量）
type MeilisearchIndexAdapter struct {
	client    *meili.Client
	indexName string
}

// MeilisearchAdapterConfig 适配器配置
type MeilisearchAdapterConfig struct {
	Client    *meili.Client
	IndexName string
}

// NewMeilisearchIndexAdapter 创建 Meilisearch 索引适配器
func NewMeilisearchIndexAdapter(cfg *MeilisearchAdapterConfig) (*MeilisearchIndexAdapter, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if cfg.Client == nil {
		return nil, errors.New("meilisearch client is required")
	}
	if cfg.IndexName == "" {
		return nil, errors.New("index name is required")
	}

	return &MeilisearchIndexAdapter{
		client:    cfg.Client,
		indexName: cfg.IndexName,
	}, nil
}

// Name 返回适配器名称
func (a *MeilisearchIndexAdapter) Name() string {
	return "meilisearch"
}

// IsRequired 返回该索引是否为必选
// Meilisearch 是主要索引，必须成功
func (a *MeilisearchIndexAdapter) IsRequired() bool {
	return true
}

// Index 索引文档
// 将文档的所有分块添加到 Meilisearch 索引
func (a *MeilisearchIndexAdapter) Index(ctx context.Context, doc *model.KnowledgeDocument) error {
	if doc == nil {
		return errors.New("document is required")
	}

	docID := doc.ID.Hex()

	// 如果没有分块，创建一个包含完整内容的分块
	if len(doc.Chunks) == 0 {
		docs := []meili.Document{
			{
				ID:      fmt.Sprintf("%s_chunk_0", docID),
				Content: doc.Content,
				Title:   doc.Title,
				Metadata: map[string]interface{}{
					"doc_id":       docID,
					"chunk_index":  0,
					"filename":     doc.Filename,
					"content_type": doc.ContentType,
				},
			},
		}
		return a.client.AddDocuments(ctx, a.indexName, docs)
	}

	// 将每个分块作为独立文档索引
	docs := make([]meili.Document, len(doc.Chunks))
	for i, chunk := range doc.Chunks {
		docs[i] = meili.Document{
			ID:      fmt.Sprintf("%s_%s", docID, chunk.ID),
			Content: chunk.Text,
			Title:   doc.Title,
			Metadata: map[string]interface{}{
				"doc_id":       docID,
				"chunk_id":     chunk.ID,
				"chunk_index":  chunk.Index,
				"start_pos":    chunk.StartPos,
				"end_pos":      chunk.EndPos,
				"filename":     doc.Filename,
				"content_type": doc.ContentType,
			},
		}
	}

	if err := a.client.AddDocuments(ctx, a.indexName, docs); err != nil {
		return errors.Wrap(err, "add documents to meilisearch")
	}

	return nil
}

// Delete 删除文档索引
// 删除该文档的所有分块
func (a *MeilisearchIndexAdapter) Delete(ctx context.Context, docID string) error {
	if docID == "" {
		return errors.New("document ID is required")
	}

	// 使用 filter 删除所有 metadata.doc_id 匹配的文档
	index := a.client.Index(a.indexName)

	filter := "metadata.doc_id = \"" + docID + "\""
	task, err := index.DeleteDocumentsByFilter(filter, nil)
	if err != nil {
		return errors.Wrap(err, "delete documents by filter")
	}

	// 等待任务完成
	if _, err := a.client.WaitForTask(task.TaskUID); err != nil {
		return errors.Wrap(err, "wait for delete task")
	}

	return nil
}

// HealthCheck 健康检查
func (a *MeilisearchIndexAdapter) HealthCheck(ctx context.Context) error {
	return a.client.Health(ctx)
}

// EnsureIndex 确保索引存在并配置正确
func (a *MeilisearchIndexAdapter) EnsureIndex(ctx context.Context) error {
	// 尝试创建索引（如果已存在会忽略错误）
	_ = a.client.CreateIndex(ctx, a.indexName, "id")

	// 设置可搜索属性
	if err := a.client.UpdateSearchableAttributes(ctx, a.indexName, []string{"content", "title"}); err != nil {
		return errors.Wrap(err, "update searchable attributes")
	}

	// 设置可过滤属性（用于按 doc_id 删除）
	if err := a.client.UpdateFilterableAttributes(ctx, a.indexName, []string{"metadata.doc_id", "metadata.chunk_index"}); err != nil {
		return errors.Wrap(err, "update filterable attributes")
	}

	return nil
}

// ConfigureEmbedder 配置向量嵌入器（用于 Hybrid Search）
func (a *MeilisearchIndexAdapter) ConfigureEmbedder(ctx context.Context, cfg *meili.EmbedderConfig) error {
	return a.client.ConfigureEmbedder(ctx, a.indexName, cfg)
}

// IsHybridReady 检查是否已配置 Hybrid Search
func (a *MeilisearchIndexAdapter) IsHybridReady(ctx context.Context) bool {
	return a.client.IsHybridSearchReady(ctx, a.indexName)
}

// 确保实现了 IndexAdapter 接口
var _ IndexAdapter = (*MeilisearchIndexAdapter)(nil)
