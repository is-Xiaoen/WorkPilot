// Package meilisearch 提供 Meilisearch 全文检索客户端封装
// Meilisearch 是一个轻量级、快速的全文搜索引擎，支持 BM25 算法
package meilisearch

import (
	"context"
	"fmt"
	"time"

	"github.com/meilisearch/meilisearch-go"
	"github.com/pkg/errors"
)

// Client Meilisearch 客户端封装
type Client struct {
	service meilisearch.ServiceManager
	config  *Config
}

// Config Meilisearch 配置
type Config struct {
	Host   string `json:"host" yaml:"host"`     // Meilisearch 服务地址，如 http://localhost:7700
	APIKey string `json:"apiKey" yaml:"apiKey"` // API 密钥（可选）

	// 搜索默认配置
	DefaultLimit int `json:"defaultLimit" yaml:"defaultLimit"` // 默认返回数量，默认 10

	// 连接配置
	Timeout time.Duration `json:"timeout" yaml:"timeout"` // 请求超时，默认 10s
}

// DefaultConfig 默认配置
func DefaultConfig() *Config {
	return &Config{
		Host:         "http://localhost:7700",
		APIKey:       "",
		DefaultLimit: 10,
		Timeout:      10 * time.Second,
	}
}

// NewClient 创建 Meilisearch 客户端
func NewClient(cfg *Config) (*Client, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	if cfg.Host == "" {
		return nil, errors.New("meilisearch host is required")
	}

	// 构建客户端选项
	opts := []meilisearch.Option{}
	if cfg.APIKey != "" {
		opts = append(opts, meilisearch.WithAPIKey(cfg.APIKey))
	}

	service := meilisearch.New(cfg.Host, opts...)

	return &Client{
		service: service,
		config:  cfg,
	}, nil
}

// Document 文档结构
// 用于 Meilisearch 索引的文档
type Document struct {
	ID       string                 `json:"id"`       // 文档唯一标识
	Content  string                 `json:"content"`  // 文档内容（主要搜索字段）
	Title    string                 `json:"title"`    // 标题（可选）
	Metadata map[string]interface{} `json:"metadata"` // 元数据
}

// SearchResult 搜索结果
type SearchResult struct {
	ID       string                 `json:"id"`
	Content  string                 `json:"content"`
	Title    string                 `json:"title"`
	Score    float64                `json:"score"`    // 相关性分数（BM25）
	Metadata map[string]interface{} `json:"metadata"`
}

// Index 获取索引
func (c *Client) Index(name string) meilisearch.IndexManager {
	return c.service.Index(name)
}

// CreateIndex 创建索引
func (c *Client) CreateIndex(ctx context.Context, name string, primaryKey string) error {
	_, err := c.service.CreateIndexWithContext(ctx, &meilisearch.IndexConfig{
		Uid:        name,
		PrimaryKey: primaryKey,
	})
	if err != nil {
		return errors.Wrap(err, "create meilisearch index")
	}
	return nil
}

// DeleteIndex 删除索引
func (c *Client) DeleteIndex(ctx context.Context, name string) error {
	_, err := c.service.DeleteIndexWithContext(ctx, name)
	if err != nil {
		return errors.Wrap(err, "delete meilisearch index")
	}
	return nil
}

// AddDocuments 添加文档到索引
func (c *Client) AddDocuments(ctx context.Context, indexName string, docs []Document) error {
	if len(docs) == 0 {
		return nil
	}

	index := c.service.Index(indexName)

	// 转换为 map 格式
	documents := make([]map[string]interface{}, len(docs))
	for i, doc := range docs {
		documents[i] = map[string]interface{}{
			"id":       doc.ID,
			"content":  doc.Content,
			"title":    doc.Title,
			"metadata": doc.Metadata,
		}
	}

	// 使用 DocumentOptions 指定主键
	primaryKey := "id"
	opts := &meilisearch.DocumentOptions{
		PrimaryKey: &primaryKey,
	}

	task, err := index.AddDocuments(documents, opts)
	if err != nil {
		return errors.Wrap(err, "add documents to meilisearch")
	}

	// 等待任务完成（使用 100ms 轮询间隔）
	_, err = c.service.WaitForTask(task.TaskUID, 100*time.Millisecond)
	if err != nil {
		return errors.Wrap(err, "wait for add documents task")
	}

	return nil
}

// DeleteDocuments 删除文档
func (c *Client) DeleteDocuments(ctx context.Context, indexName string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	index := c.service.Index(indexName)
	task, err := index.DeleteDocuments(ids, nil)
	if err != nil {
		return errors.Wrap(err, "delete documents from meilisearch")
	}

	_, err = c.service.WaitForTask(task.TaskUID, 100*time.Millisecond)
	if err != nil {
		return errors.Wrap(err, "wait for delete documents task")
	}

	return nil
}

// searchHit 用于解码搜索结果的结构
type searchHit struct {
	ID           string                 `json:"id"`
	Content      string                 `json:"content"`
	Title        string                 `json:"title"`
	Metadata     map[string]interface{} `json:"metadata"`
	RankingScore float64                `json:"_rankingScore"`
	Formatted    *struct {
		Content string `json:"content"`
		Title   string `json:"title"`
	} `json:"_formatted"`
}

// Search 执行搜索
// 返回按相关性排序的结果
func (c *Client) Search(ctx context.Context, indexName string, query string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = c.config.DefaultLimit
	}

	index := c.service.Index(indexName)

	// 执行搜索
	searchRes, err := index.SearchWithContext(ctx, query, &meilisearch.SearchRequest{
		Limit:                 int64(limit),
		ShowRankingScore:      true,
		AttributesToRetrieve:  []string{"id", "content", "title", "metadata"},
		AttributesToHighlight: []string{"content", "title"},
	})
	if err != nil {
		return nil, errors.Wrap(err, "meilisearch search")
	}

	// 转换结果
	results := make([]SearchResult, 0, len(searchRes.Hits))
	for _, hit := range searchRes.Hits {
		// 解码 Hit
		var h searchHit
		if err := hit.DecodeInto(&h); err != nil {
			continue
		}

		result := SearchResult{
			ID:       h.ID,
			Score:    h.RankingScore,
			Content:  h.Content,
			Title:    h.Title,
			Metadata: h.Metadata,
		}

		// 如果有高亮版本，使用高亮内容
		if h.Formatted != nil {
			if h.Formatted.Content != "" {
				result.Content = h.Formatted.Content
			}
			if h.Formatted.Title != "" {
				result.Title = h.Formatted.Title
			}
		}

		results = append(results, result)
	}

	return results, nil
}

// UpdateSearchableAttributes 更新可搜索属性
// 指定哪些字段参与全文搜索
func (c *Client) UpdateSearchableAttributes(ctx context.Context, indexName string, attrs []string) error {
	index := c.service.Index(indexName)
	task, err := index.UpdateSearchableAttributesWithContext(ctx, &attrs)
	if err != nil {
		return errors.Wrap(err, "update searchable attributes")
	}

	_, err = c.service.WaitForTask(task.TaskUID, 100*time.Millisecond)
	return err
}

// UpdateFilterableAttributes 更新可过滤属性
func (c *Client) UpdateFilterableAttributes(ctx context.Context, indexName string, attrs []string) error {
	index := c.service.Index(indexName)

	// 转换为 []interface{}
	attrsInterface := make([]interface{}, len(attrs))
	for i, a := range attrs {
		attrsInterface[i] = a
	}

	task, err := index.UpdateFilterableAttributesWithContext(ctx, &attrsInterface)
	if err != nil {
		return errors.Wrap(err, "update filterable attributes")
	}

	_, err = c.service.WaitForTask(task.TaskUID, 100*time.Millisecond)
	return err
}

// Health 健康检查
func (c *Client) Health(ctx context.Context) error {
	health, err := c.service.HealthWithContext(ctx)
	if err != nil {
		return errors.Wrap(err, "meilisearch health check")
	}
	if health.Status != "available" {
		return fmt.Errorf("meilisearch is not available: %s", health.Status)
	}
	return nil
}

// Close 关闭客户端连接
func (c *Client) Close() {
	if c.service != nil {
		c.service.Close()
	}
}

// EmbedderConfig REST Embedder 配置（用于 DashScope 等 OpenAI 兼容 API）
type EmbedderConfig struct {
	Name             string // Embedder 名称，如 "default"
	URL              string // Embedding API URL
	APIKey           string // API 密钥
	Model            string // 模型名称
	Dimensions       int    // 向量维度
	DocumentTemplate string // 文档模板
}

// HybridSearchOptions Hybrid Search 选项
type HybridSearchOptions struct {
	SemanticRatio float64 // 0.0=纯BM25, 1.0=纯向量, 0.5=混合
	Embedder      string  // Embedder 名称
}

// WaitForTask 等待任务完成
func (c *Client) WaitForTask(taskUID int64) (*meilisearch.Task, error) {
	return c.service.WaitForTask(taskUID, 100*time.Millisecond)
}

// ConfigureEmbedder 配置 REST Embedder（用于 Hybrid Search）
func (c *Client) ConfigureEmbedder(ctx context.Context, indexName string, cfg *EmbedderConfig) error {
	if cfg == nil {
		return errors.New("embedder config is required")
	}

	embedderName := cfg.Name
	if embedderName == "" {
		embedderName = "default"
	}

	embedder := meilisearch.Embedder{
		Source: "rest",
		URL:    cfg.URL,
		APIKey: cfg.APIKey,
		Request: map[string]interface{}{
			"model": cfg.Model,
			"input": []string{"{{text}}", "{{..}}"},
		},
		Response: map[string]interface{}{
			"data": []interface{}{
				map[string]interface{}{"embedding": "{{embedding}}"},
				"{{..}}",
			},
		},
		DocumentTemplate: cfg.DocumentTemplate,
	}

	if cfg.Dimensions > 0 {
		embedder.Dimensions = cfg.Dimensions
	}

	index := c.service.Index(indexName)
	embedders := map[string]meilisearch.Embedder{embedderName: embedder}

	task, err := index.UpdateEmbeddersWithContext(ctx, embedders)
	if err != nil {
		return errors.Wrap(err, "update embedders")
	}

	_, err = c.service.WaitForTask(task.TaskUID, 100*time.Millisecond)
	return errors.Wrap(err, "wait for update embedders task")
}

// HybridSearch 执行混合搜索（BM25 + 向量）
func (c *Client) HybridSearch(ctx context.Context, indexName string, query string, limit int, opts *HybridSearchOptions) ([]SearchResult, error) {
	if limit <= 0 {
		limit = c.config.DefaultLimit
	}

	semanticRatio := 0.5
	embedder := "default"

	if opts != nil {
		if opts.SemanticRatio >= 0 && opts.SemanticRatio <= 1 {
			semanticRatio = opts.SemanticRatio
		}
		if opts.Embedder != "" {
			embedder = opts.Embedder
		}
	}

	index := c.service.Index(indexName)
	searchRes, err := index.SearchWithContext(ctx, query, &meilisearch.SearchRequest{
		Limit:            int64(limit),
		ShowRankingScore: true,
		Hybrid: &meilisearch.SearchRequestHybrid{
			SemanticRatio: semanticRatio,
			Embedder:      embedder,
		},
		AttributesToRetrieve:  []string{"id", "content", "title", "metadata"},
		AttributesToHighlight: []string{"content", "title"},
	})
	if err != nil {
		return nil, errors.Wrap(err, "meilisearch hybrid search")
	}

	results := make([]SearchResult, 0, len(searchRes.Hits))
	for _, hit := range searchRes.Hits {
		var h searchHit
		if err := hit.DecodeInto(&h); err != nil {
			continue
		}
		result := SearchResult{
			ID:       h.ID,
			Score:    h.RankingScore,
			Content:  h.Content,
			Title:    h.Title,
			Metadata: h.Metadata,
		}
		if h.Formatted != nil {
			if h.Formatted.Content != "" {
				result.Content = h.Formatted.Content
			}
			if h.Formatted.Title != "" {
				result.Title = h.Formatted.Title
			}
		}
		results = append(results, result)
	}
	return results, nil
}

// GetEmbedders 获取索引的 embedder 配置
func (c *Client) GetEmbedders(ctx context.Context, indexName string) (map[string]meilisearch.Embedder, error) {
	index := c.service.Index(indexName)
	embedders, err := index.GetEmbeddersWithContext(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "get embedders")
	}
	if embedders == nil {
		return make(map[string]meilisearch.Embedder), nil
	}
	return embedders, nil
}

// IsHybridSearchReady 检查是否已配置 embedder
func (c *Client) IsHybridSearchReady(ctx context.Context, indexName string) bool {
	embedders, err := c.GetEmbedders(ctx, indexName)
	if err != nil {
		return false
	}
	_, exists := embedders["default"]
	return exists
}
