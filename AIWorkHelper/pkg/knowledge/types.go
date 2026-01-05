// Package knowledge 提供知识库核心功能，包括索引同步和适配器接口
package knowledge

import (
	"AIWrokHelper/internal/model"
	"context"
)

// IndexAdapter 索引适配器接口（适配器模式）
// 每个索引后端（Meilisearch、GraphRAG）实现此接口
type IndexAdapter interface {
	// Name 返回适配器名称，用于状态追踪
	// 返回值应与 IndexStatus 中的字段名对应："meilisearch" 或 "graphrag"
	Name() string

	// IsRequired 返回该索引是否为必选
	// 必选索引失败会导致整个索引流程失败
	// Meilisearch = true（必选），GraphRAG = false（可选）
	IsRequired() bool

	// Index 索引文档
	// 实现应处理文档的分块并建立索引
	Index(ctx context.Context, doc *model.KnowledgeDocument) error

	// Delete 删除文档索引
	// 应删除该文档的所有分块索引
	Delete(ctx context.Context, docID string) error

	// HealthCheck 健康检查
	// 用于判断索引后端是否可用
	HealthCheck(ctx context.Context) error
}

// DocumentRepository 文档仓库接口
// 用于 IndexSynchronizer 访问文档数据
type DocumentRepository interface {
	FindByID(ctx context.Context, id string) (*model.KnowledgeDocument, error)
	UpdateIndexStatus(ctx context.Context, id string, indexer string, status model.IndexStatusValue, errMsg string) error
	UpdateChunks(ctx context.Context, id string, chunks []model.DocumentChunk) error
	Delete(ctx context.Context, id string) error
}

// SyncResult 同步结果
type SyncResult struct {
	DocID      string            // 文档 ID
	Success    bool              // 是否成功（所有必选索引都成功）
	Adapters   map[string]bool   // 各适配器的同步结果
	Errors     map[string]string // 各适配器的错误信息
	ChunkCount int               // 分块数量
}

// HealthStatus 健康状态
type HealthStatus struct {
	Adapters map[string]AdapterHealth // 各适配器的健康状态
	Healthy  bool                     // 整体是否健康（所有必选适配器都健康）
}

// AdapterHealth 单个适配器的健康状态
type AdapterHealth struct {
	Name      string // 适配器名称
	Required  bool   // 是否必选
	Available bool   // 是否可用
	Error     string // 错误信息（如果不可用）
}
