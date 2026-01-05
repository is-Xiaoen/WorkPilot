// Package knowledge 提供知识库核心功能，包括索引同步和适配器接口
package knowledge

import (
	"context"
	"fmt"

	"AIWrokHelper/internal/model"
	"AIWrokHelper/pkg/graphrag"

	"github.com/pkg/errors"
)

// GraphRAGIndexAdapter GraphRAG 索引适配器
// 实现 IndexAdapter 接口，提供知识图谱增强检索能力
// 这是可选索引，失败不会阻塞主流程
type GraphRAGIndexAdapter struct {
	client *graphrag.Client
}

// GraphRAGAdapterConfig 适配器配置
type GraphRAGAdapterConfig struct {
	Client *graphrag.Client
}

// NewGraphRAGIndexAdapter 创建 GraphRAG 索引适配器
func NewGraphRAGIndexAdapter(cfg *GraphRAGAdapterConfig) (*GraphRAGIndexAdapter, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if cfg.Client == nil {
		return nil, errors.New("graphrag client is required")
	}

	return &GraphRAGIndexAdapter{
		client: cfg.Client,
	}, nil
}

// Name 返回适配器名称
func (a *GraphRAGIndexAdapter) Name() string {
	return "graphrag"
}

// IsRequired 返回该索引是否为必选
// GraphRAG 是可选索引，失败不会阻塞主流程
func (a *GraphRAGIndexAdapter) IsRequired() bool {
	return false
}

// Index 索引文档
// 将文档内容发送到 GraphRAG 服务构建知识图谱
func (a *GraphRAGIndexAdapter) Index(ctx context.Context, doc *model.KnowledgeDocument) error {
	if doc == nil {
		return errors.New("document is required")
	}

	docID := doc.ID.Hex()

	// 构建请求，传递完整文档内容
	// LightRAG 会自动从内容中提取实体和关系
	req := &graphrag.InsertRequest{
		Content: doc.Content,
		DocID:   docID,
		Metadata: map[string]string{
			"title":        doc.Title,
			"filename":     doc.Filename,
			"content_type": doc.ContentType,
		},
	}

	resp, err := a.client.Insert(ctx, req)
	if err != nil {
		return errors.Wrap(err, "insert document to graphrag")
	}

	if !resp.Success {
		return fmt.Errorf("graphrag insert failed: %s", resp.Message)
	}

	return nil
}

// Delete 删除文档索引
// 从知识图谱中删除该文档关联的实体和关系
func (a *GraphRAGIndexAdapter) Delete(ctx context.Context, docID string) error {
	if docID == "" {
		return errors.New("document ID is required")
	}

	req := &graphrag.DeleteRequest{
		DocID: docID,
	}

	resp, err := a.client.Delete(ctx, req)
	if err != nil {
		return errors.Wrap(err, "delete document from graphrag")
	}

	if !resp.Success {
		return fmt.Errorf("graphrag delete failed: %s", resp.Message)
	}

	return nil
}

// HealthCheck 健康检查
func (a *GraphRAGIndexAdapter) HealthCheck(ctx context.Context) error {
	health, err := a.client.Health(ctx)
	if err != nil {
		return errors.Wrap(err, "graphrag health check")
	}

	if health.Status != "healthy" {
		return fmt.Errorf("graphrag service unhealthy: %s", health.Status)
	}

	return nil
}

// IsAvailable 检查服务是否可用（便捷方法）
func (a *GraphRAGIndexAdapter) IsAvailable(ctx context.Context) bool {
	return a.client.IsAvailable(ctx)
}

// GetStats 获取知识图谱统计信息
func (a *GraphRAGIndexAdapter) GetStats(ctx context.Context) (entities int, relations int, err error) {
	health, err := a.client.Health(ctx)
	if err != nil {
		return 0, 0, errors.Wrap(err, "get graphrag stats")
	}
	return health.EntitiesCount, health.RelationsCount, nil
}

// 确保实现了 IndexAdapter 接口
var _ IndexAdapter = (*GraphRAGIndexAdapter)(nil)
