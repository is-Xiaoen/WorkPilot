// Package graphrag 提供 GraphRAG Python 服务的 Go 客户端
// 通过 HTTP 调用 Python FastAPI 服务实现知识图谱增强检索
package graphrag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/pkg/errors"
)

// QueryMode 查询模式
type QueryMode string

const (
	// QueryModeNaive 朴素模式 - 仅使用原始内容
	QueryModeNaive QueryMode = "naive"
	// QueryModeLocal 本地模式 - 使用局部图结构（适合具体问题）
	QueryModeLocal QueryMode = "local"
	// QueryModeGlobal 全局模式 - 使用全局图结构（适合概览性问题）
	QueryModeGlobal QueryMode = "global"
	// QueryModeHybrid 混合模式 - 结合局部和全局（推荐默认使用）
	QueryModeHybrid QueryMode = "hybrid"
)

// Client GraphRAG 服务客户端
type Client struct {
	endpoint   string
	httpClient *http.Client
}

// Config 客户端配置
type Config struct {
	// Endpoint GraphRAG 服务地址，如 http://localhost:8001
	Endpoint string
	// Timeout 请求超时时间
	Timeout time.Duration
}

// NewClient 创建 GraphRAG 客户端
func NewClient(cfg *Config) *Client {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Client{
		endpoint: cfg.Endpoint,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// ============== 请求/响应结构 ==============

// InsertRequest 文档插入请求
type InsertRequest struct {
	Content  string            `json:"content"`
	DocID    string            `json:"doc_id,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// InsertResponse 文档插入响应
type InsertResponse struct {
	Success        bool   `json:"success"`
	DocID          string `json:"doc_id,omitempty"`
	Message        string `json:"message"`
	EntitiesCount  int    `json:"entities_count"`
	RelationsCount int    `json:"relations_count"`
}

// QueryRequest 查询请求
type QueryRequest struct {
	Query            string    `json:"query"`
	Mode             QueryMode `json:"mode"`
	TopK             int       `json:"top_k"`
	IncludeEntities  bool      `json:"include_entities"`
	IncludeRelations bool      `json:"include_relations"`
}

// EntityInfo 实体信息
type EntityInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	SourceDoc   string `json:"source_doc,omitempty"`
}

// RelationInfo 关系信息
type RelationInfo struct {
	Source      string `json:"source"`
	Target      string `json:"target"`
	Relation    string `json:"relation"`
	Description string `json:"description,omitempty"`
}

// QueryResponse 查询响应
type QueryResponse struct {
	Answer    string         `json:"answer"`
	Entities  []EntityInfo   `json:"entities"`
	Relations []RelationInfo `json:"relations"`
	Sources   []string       `json:"sources"`
}

// DeleteRequest 删除请求
type DeleteRequest struct {
	EntityName string `json:"entity_name,omitempty"`
	DocID      string `json:"doc_id,omitempty"`
}

// DeleteResponse 删除响应
type DeleteResponse struct {
	Success      bool   `json:"success"`
	Message      string `json:"message"`
	DeletedCount int    `json:"deleted_count"`
}

// HealthResponse 健康检查响应
type HealthResponse struct {
	Status         string `json:"status"`
	Version        string `json:"version"`
	GraphReady     bool   `json:"graph_ready"`
	EntitiesCount  int    `json:"entities_count"`
	RelationsCount int    `json:"relations_count"`
}

// ============== API 方法 ==============

// Health 健康检查
func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	resp, err := c.doRequest(ctx, "GET", "/health", nil)
	if err != nil {
		return nil, errors.Wrap(err, "health check failed")
	}
	defer resp.Body.Close()

	var result HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode health response failed")
	}

	return &result, nil
}

// Insert 插入文档并构建知识图谱
func (c *Client) Insert(ctx context.Context, req *InsertRequest) (*InsertResponse, error) {
	resp, err := c.doRequest(ctx, "POST", "/insert", req)
	if err != nil {
		return nil, errors.Wrap(err, "insert document failed")
	}
	defer resp.Body.Close()

	var result InsertResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode insert response failed")
	}

	return &result, nil
}

// Query 查询知识图谱
func (c *Client) Query(ctx context.Context, req *QueryRequest) (*QueryResponse, error) {
	// 设置默认值
	if req.Mode == "" {
		req.Mode = QueryModeHybrid
	}
	if req.TopK == 0 {
		req.TopK = 10
	}

	resp, err := c.doRequest(ctx, "POST", "/query", req)
	if err != nil {
		return nil, errors.Wrap(err, "query failed")
	}
	defer resp.Body.Close()

	var result QueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode query response failed")
	}

	return &result, nil
}

// QuerySimple 简化的查询接口，使用默认参数
func (c *Client) QuerySimple(ctx context.Context, query string) (string, error) {
	resp, err := c.Query(ctx, &QueryRequest{
		Query:            query,
		Mode:             QueryModeHybrid,
		TopK:             10,
		IncludeEntities:  false,
		IncludeRelations: false,
	})
	if err != nil {
		return "", err
	}
	return resp.Answer, nil
}

// Delete 删除实体或文档
func (c *Client) Delete(ctx context.Context, req *DeleteRequest) (*DeleteResponse, error) {
	resp, err := c.doRequest(ctx, "POST", "/delete", req)
	if err != nil {
		return nil, errors.Wrap(err, "delete failed")
	}
	defer resp.Body.Close()

	var result DeleteResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode delete response failed")
	}

	return &result, nil
}

// ListEntities 列出实体
func (c *Client) ListEntities(ctx context.Context, limit, offset int, entityType string) ([]EntityInfo, error) {
	url := fmt.Sprintf("/entities?limit=%d&offset=%d", limit, offset)
	if entityType != "" {
		url += "&entity_type=" + entityType
	}

	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, errors.Wrap(err, "list entities failed")
	}
	defer resp.Body.Close()

	var result []EntityInfo
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode entities response failed")
	}

	return result, nil
}

// ListRelations 列出关系
func (c *Client) ListRelations(ctx context.Context, limit, offset int, entityName string) ([]RelationInfo, error) {
	url := fmt.Sprintf("/relations?limit=%d&offset=%d", limit, offset)
	if entityName != "" {
		url += "&entity_name=" + entityName
	}

	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, errors.Wrap(err, "list relations failed")
	}
	defer resp.Body.Close()

	var result []RelationInfo
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, errors.Wrap(err, "decode relations response failed")
	}

	return result, nil
}

// IsAvailable 检查服务是否可用
func (c *Client) IsAvailable(ctx context.Context) bool {
	health, err := c.Health(ctx)
	if err != nil {
		return false
	}
	return health.Status == "healthy"
}

// ============== 内部方法 ==============

func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) (*http.Response, error) {
	url := c.endpoint + path

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, errors.Wrap(err, "marshal request body failed")
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, errors.Wrap(err, "create request failed")
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "send request failed")
	}

	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return resp, nil
}
