package knowledge

import (
	"AIWrokHelper/internal/model"
	"AIWrokHelper/pkg/chunker"
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/logx"
)

// IndexSynchronizer 统一索引器
// 负责协调文档分块和多个索引适配器的同步
type IndexSynchronizer struct {
	docRepo  DocumentRepository
	adapters []IndexAdapter
	chunker  chunker.Chunker
}

// NewIndexSynchronizer 创建索引同步器
func NewIndexSynchronizer(docRepo DocumentRepository, chk chunker.Chunker, adapters ...IndexAdapter) *IndexSynchronizer {
	return &IndexSynchronizer{
		docRepo:  docRepo,
		adapters: adapters,
		chunker:  chk,
	}
}

// Sync 同步单个文档的索引
// 1. 获取文档
// 2. 分块（如果尚未分块）
// 3. 调用各适配器建立索引
// 4. 更新索引状态
func (s *IndexSynchronizer) Sync(ctx context.Context, docID string) (*SyncResult, error) {
	result := &SyncResult{
		DocID:    docID,
		Success:  true,
		Adapters: make(map[string]bool),
		Errors:   make(map[string]string),
	}

	// 1. 获取文档
	doc, err := s.docRepo.FindByID(ctx, docID)
	if err != nil {
		return nil, fmt.Errorf("find document: %w", err)
	}

	// 2. 分块（如果尚未分块）
	if len(doc.Chunks) == 0 && doc.Content != "" {
		chunks, err := s.chunker.Chunk(doc.Content)
		if err != nil {
			return nil, fmt.Errorf("chunk document: %w", err)
		}

		// 转换为 model.DocumentChunk
		docChunks := make([]model.DocumentChunk, len(chunks))
		for i, c := range chunks {
			docChunks[i] = model.DocumentChunk{
				ID:       fmt.Sprintf("chunk_%03d", i),
				Text:     c.Text,
				StartPos: c.StartPos,
				EndPos:   c.EndPos,
				Index:    c.Index,
			}
		}

		// 保存分块到 MongoDB
		if err := s.docRepo.UpdateChunks(ctx, docID, docChunks); err != nil {
			return nil, fmt.Errorf("save chunks: %w", err)
		}

		doc.Chunks = docChunks
		result.ChunkCount = len(docChunks)

		logx.WithContext(ctx).Infow("document chunked",
			logx.Field("doc_id", docID),
			logx.Field("chunk_count", len(docChunks)),
		)
	} else {
		result.ChunkCount = len(doc.Chunks)
	}

	// 3. 更新所有索引状态为 pending
	for _, adapter := range s.adapters {
		_ = s.docRepo.UpdateIndexStatus(ctx, docID, adapter.Name(), model.IndexStatusPending, "")
	}

	// 4. 调用各适配器建立索引
	for _, adapter := range s.adapters {
		adapterName := adapter.Name()

		// 健康检查
		if err := adapter.HealthCheck(ctx); err != nil {
			errMsg := fmt.Sprintf("health check failed: %v", err)
			result.Adapters[adapterName] = false
			result.Errors[adapterName] = errMsg

			if adapter.IsRequired() {
				// 必选索引不可用，标记为失败
				_ = s.docRepo.UpdateIndexStatus(ctx, docID, adapterName, model.IndexStatusFailed, errMsg)
				result.Success = false
				logx.WithContext(ctx).Errorw("required adapter unavailable",
					logx.Field("adapter", adapterName),
					logx.Field("error", errMsg),
				)
			} else {
				// 可选索引不可用，标记为跳过
				_ = s.docRepo.UpdateIndexStatus(ctx, docID, adapterName, model.IndexStatusSkipped, errMsg)
				logx.WithContext(ctx).Infow("[WARN] optional adapter unavailable, skipped",
					logx.Field("adapter", adapterName),
					logx.Field("error", errMsg),
				)
			}
			continue
		}

		// 执行索引
		if err := adapter.Index(ctx, doc); err != nil {
			errMsg := err.Error()
			result.Adapters[adapterName] = false
			result.Errors[adapterName] = errMsg
			_ = s.docRepo.UpdateIndexStatus(ctx, docID, adapterName, model.IndexStatusFailed, errMsg)

			if adapter.IsRequired() {
				result.Success = false
				logx.WithContext(ctx).Errorw("required adapter index failed",
					logx.Field("adapter", adapterName),
					logx.Field("doc_id", docID),
					logx.Field("error", errMsg),
				)
			} else {
				logx.WithContext(ctx).Infow("[WARN] optional adapter index failed",
					logx.Field("adapter", adapterName),
					logx.Field("doc_id", docID),
					logx.Field("error", errMsg),
				)
			}
			continue
		}

		// 索引成功
		result.Adapters[adapterName] = true
		_ = s.docRepo.UpdateIndexStatus(ctx, docID, adapterName, model.IndexStatusSynced, "")

		logx.WithContext(ctx).Infow("adapter index succeeded",
			logx.Field("adapter", adapterName),
			logx.Field("doc_id", docID),
		)
	}

	return result, nil
}

// Delete 删除文档及其所有索引
// 顺序：先删索引，再删 MongoDB（保证一致性）
func (s *IndexSynchronizer) Delete(ctx context.Context, docID string) error {
	// 1. 先删除各索引
	for _, adapter := range s.adapters {
		if err := adapter.Delete(ctx, docID); err != nil {
			// 索引删除失败不阻塞，记录日志继续
			logx.WithContext(ctx).Infow("[WARN] adapter delete failed",
				logx.Field("adapter", adapter.Name()),
				logx.Field("doc_id", docID),
				logx.Field("error", err.Error()),
			)
		} else {
			logx.WithContext(ctx).Infow("adapter delete succeeded",
				logx.Field("adapter", adapter.Name()),
				logx.Field("doc_id", docID),
			)
		}
	}

	// 2. 再删除 MongoDB 记录
	if err := s.docRepo.Delete(ctx, docID); err != nil {
		return fmt.Errorf("delete document from mongodb: %w", err)
	}

	logx.WithContext(ctx).Infow("document deleted",
		logx.Field("doc_id", docID),
	)

	return nil
}

// Reindex 重新索引文档（从 MongoDB 重建索引）
func (s *IndexSynchronizer) Reindex(ctx context.Context, docID string) (*SyncResult, error) {
	// 1. 获取文档
	doc, err := s.docRepo.FindByID(ctx, docID)
	if err != nil {
		return nil, fmt.Errorf("find document: %w", err)
	}

	// 2. 删除现有索引
	for _, adapter := range s.adapters {
		_ = adapter.Delete(ctx, docID)
	}

	// 3. 清空分块，强制重新分块
	doc.Chunks = nil
	if err := s.docRepo.UpdateChunks(ctx, docID, nil); err != nil {
		return nil, fmt.Errorf("clear chunks: %w", err)
	}

	// 4. 重新同步
	return s.Sync(ctx, docID)
}

// HealthCheck 检查所有索引适配器的健康状态
func (s *IndexSynchronizer) HealthCheck(ctx context.Context) *HealthStatus {
	status := &HealthStatus{
		Adapters: make(map[string]AdapterHealth),
		Healthy:  true,
	}

	for _, adapter := range s.adapters {
		adapterName := adapter.Name()
		health := AdapterHealth{
			Name:     adapterName,
			Required: adapter.IsRequired(),
		}

		if err := adapter.HealthCheck(ctx); err != nil {
			health.Available = false
			health.Error = err.Error()
			if adapter.IsRequired() {
				status.Healthy = false
			}
		} else {
			health.Available = true
		}

		status.Adapters[adapterName] = health
	}

	return status
}

// RetryFailed 重试失败的索引
func (s *IndexSynchronizer) RetryFailed(ctx context.Context, docID string) (*SyncResult, error) {
	return s.Sync(ctx, docID)
}
