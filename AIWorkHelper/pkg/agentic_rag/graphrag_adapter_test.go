package agentic_rag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"AIWrokHelper/pkg/graphrag"
)

// TestGraphRAGRetrieverAdapter_Basic 测试 GraphRAG 适配器基本功能
func TestGraphRAGRetrieverAdapter_Basic(t *testing.T) {
	t.Run("NewAdapter_NilConfig", func(t *testing.T) {
		_, err := NewGraphRAGRetrieverAdapter(nil)
		if err == nil {
			t.Error("expected error for nil config")
		}
	})

	t.Run("NewAdapter_NilClient", func(t *testing.T) {
		_, err := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: nil,
		})
		if err == nil {
			t.Error("expected error for nil client")
		}
	})

	t.Run("NewAdapter_DefaultMode", func(t *testing.T) {
		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: "http://localhost:8001",
		})
		adapter, err := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// 默认应该是 hybrid 模式
		if adapter.Name() != "graphrag-hybrid" {
			t.Errorf("expected name 'graphrag-hybrid', got '%s'", adapter.Name())
		}
	})

	t.Run("NewAdapter_CustomMode", func(t *testing.T) {
		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: "http://localhost:8001",
		})
		adapter, err := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client:    client,
			QueryMode: graphrag.QueryModeLocal,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if adapter.Name() != "graphrag-local" {
			t.Errorf("expected name 'graphrag-local', got '%s'", adapter.Name())
		}
	})
}

// TestGraphRAGRetrieverAdapter_Search 测试 Search 方法
func TestGraphRAGRetrieverAdapter_Search(t *testing.T) {
	t.Run("EmptyQuery", func(t *testing.T) {
		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: "http://localhost:8001",
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		docs, err := adapter.Search(context.Background(), "", 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(docs) != 0 {
			t.Errorf("expected empty docs for empty query, got %d", len(docs))
		}
	})

	t.Run("MockServer_Success", func(t *testing.T) {
		// 创建 mock 服务器
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/query" {
				resp := graphrag.QueryResponse{
					Answer: "这是一个测试回答",
					Entities: []graphrag.EntityInfo{
						{Name: "测试实体", Type: "person", Description: "测试描述"},
					},
					Relations: []graphrag.RelationInfo{
						{Source: "A", Target: "B", Relation: "related_to"},
					},
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: server.URL,
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		docs, err := adapter.Search(context.Background(), "测试查询", 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证结果
		if len(docs) < 1 {
			t.Fatal("expected at least 1 document")
		}

		// 第一个应该是回答
		if docs[0].Content != "这是一个测试回答" {
			t.Errorf("unexpected answer content: %s", docs[0].Content)
		}
		if docs[0].Source != "graph" {
			t.Errorf("expected source 'graph', got '%s'", docs[0].Source)
		}
		if docs[0].Score != 1.0 {
			t.Errorf("expected score 1.0 for answer, got %f", docs[0].Score)
		}
	})

	t.Run("MockServer_Error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("internal error"))
		}))
		defer server.Close()

		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: server.URL,
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		_, err := adapter.Search(context.Background(), "test", 10)
		if err == nil {
			t.Error("expected error for server error")
		}
	})
}

// TestGraphRAGRetrieverAdapter_QueryWithMode 测试 QueryWithMode 方法
func TestGraphRAGRetrieverAdapter_QueryWithMode(t *testing.T) {
	t.Run("EmptyQuery", func(t *testing.T) {
		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: "http://localhost:8001",
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		docs, err := adapter.QueryWithMode(context.Background(), "", "local")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(docs) != 0 {
			t.Errorf("expected empty docs for empty query, got %d", len(docs))
		}
	})

	t.Run("MockServer_LocalMode", func(t *testing.T) {
		var receivedMode string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/query" {
				// 解析请求获取 mode
				var req graphrag.QueryRequest
				json.NewDecoder(r.Body).Decode(&req)
				receivedMode = string(req.Mode)

				resp := graphrag.QueryResponse{
					Answer: "Local mode 回答",
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: server.URL,
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		docs, err := adapter.QueryWithMode(context.Background(), "测试", "local")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证模式
		if receivedMode != "local" {
			t.Errorf("expected mode 'local', got '%s'", receivedMode)
		}

		// 验证结果
		if len(docs) < 1 {
			t.Fatal("expected at least 1 document")
		}
		if docs[0].Metadata["query_mode"] != "local" {
			t.Errorf("expected query_mode 'local' in metadata, got '%v'", docs[0].Metadata["query_mode"])
		}
	})

	t.Run("DefaultMode_WhenEmpty", func(t *testing.T) {
		var receivedMode string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/query" {
				var req graphrag.QueryRequest
				json.NewDecoder(r.Body).Decode(&req)
				receivedMode = string(req.Mode)

				resp := graphrag.QueryResponse{Answer: "test"}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: server.URL,
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		_, err := adapter.QueryWithMode(context.Background(), "测试", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 空模式应该使用 hybrid
		if receivedMode != "hybrid" {
			t.Errorf("expected default mode 'hybrid', got '%s'", receivedMode)
		}
	})
}

// TestGraphRAGRetrieverAdapter_IsAvailable 测试可用性检查
func TestGraphRAGRetrieverAdapter_IsAvailable(t *testing.T) {
	t.Run("ServiceAvailable", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				resp := graphrag.HealthResponse{
					Status:     "healthy",
					GraphReady: true,
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: server.URL,
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		if !adapter.IsAvailable(context.Background()) {
			t.Error("expected service to be available")
		}
	})

	t.Run("ServiceNotAvailable", func(t *testing.T) {
		client := graphrag.NewClient(&graphrag.Config{
			Endpoint: "http://localhost:9999", // 不存在的端口
		})
		adapter, _ := NewGraphRAGRetrieverAdapter(&GraphRAGAdapterConfig{
			Client: client,
		})

		if adapter.IsAvailable(context.Background()) {
			t.Error("expected service to be not available")
		}
	})
}

// TestNewGraphRAGRetriever 测试便捷创建函数
func TestNewGraphRAGRetriever(t *testing.T) {
	t.Run("CreateRetriever", func(t *testing.T) {
		retriever, err := NewGraphRAGRetriever("http://localhost:8001", graphrag.QueryModeHybrid)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if retriever == nil {
			t.Error("expected non-nil retriever")
		}
	})
}

// TestFormatEntityAsContent 测试实体格式化
func TestFormatEntityAsContent(t *testing.T) {
	entity := graphrag.EntityInfo{
		Name:        "张三",
		Type:        "person",
		Description: "项目经理",
	}

	content := formatEntityAsContent(entity)

	if content == "" {
		t.Error("expected non-empty content")
	}
	if !contains(content, "张三") {
		t.Error("expected content to contain entity name")
	}
	if !contains(content, "person") {
		t.Error("expected content to contain entity type")
	}
	if !contains(content, "项目经理") {
		t.Error("expected content to contain description")
	}
}

// TestFormatRelationAsContent 测试关系格式化
func TestFormatRelationAsContent(t *testing.T) {
	relation := graphrag.RelationInfo{
		Source:      "张三",
		Target:      "项目A",
		Relation:    "manages",
		Description: "张三负责项目A",
	}

	content := formatRelationAsContent(relation)

	if content == "" {
		t.Error("expected non-empty content")
	}
	if !contains(content, "张三") {
		t.Error("expected content to contain source")
	}
	if !contains(content, "项目A") {
		t.Error("expected content to contain target")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
