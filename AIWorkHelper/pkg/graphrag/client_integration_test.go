// +build integration

package graphrag

import (
	"context"
	"os"
	"testing"
	"time"
)

// 集成测试：测试与真实 Python GraphRAG 服务的交互
// 运行前确保 Python 服务已在 localhost:8001 启动
// 运行命令：go test -tags=integration -v ./pkg/graphrag/

func getTestClient() *Client {
	endpoint := os.Getenv("GRAPHRAG_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://localhost:8001"
	}
	return NewClient(&Config{
		Endpoint: endpoint,
		Timeout:  60 * time.Second,
	})
}

func TestIntegration_Health(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	health, err := client.Health(ctx)
	if err != nil {
		t.Fatalf("Health check failed: %v", err)
	}

	t.Logf("Health Status: %s", health.Status)
	t.Logf("Graph Ready: %v", health.GraphReady)
	t.Logf("Entities Count: %d", health.EntitiesCount)
	t.Logf("Relations Count: %d", health.RelationsCount)

	if health.Status != "healthy" {
		t.Errorf("Expected status 'healthy', got '%s'", health.Status)
	}
}

func TestIntegration_IsAvailable(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	available := client.IsAvailable(ctx)
	if !available {
		t.Error("Expected service to be available")
	}
	t.Log("Service is available")
}

func TestIntegration_ListEntities(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	entities, err := client.ListEntities(ctx, 10, 0, "")
	if err != nil {
		t.Fatalf("ListEntities failed: %v", err)
	}

	t.Logf("Found %d entities", len(entities))
	for i, e := range entities {
		t.Logf("  Entity %d: %s (%s)", i+1, e.Name, e.Type)
	}
}

func TestIntegration_ListRelations(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	relations, err := client.ListRelations(ctx, 10, 0, "")
	if err != nil {
		t.Fatalf("ListRelations failed: %v", err)
	}

	t.Logf("Found %d relations", len(relations))
	for i, r := range relations {
		t.Logf("  Relation %d: %s -[%s]-> %s", i+1, r.Source, r.Relation, r.Target)
	}
}

func TestIntegration_Query(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	// 测试查询
	resp, err := client.Query(ctx, &QueryRequest{
		Query:            "张三负责什么工作？",
		Mode:             QueryModeHybrid,
		TopK:             5,
		IncludeEntities:  true,
		IncludeRelations: true,
	})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}

	t.Logf("Answer: %s", resp.Answer)
	t.Logf("Entities: %d", len(resp.Entities))
	t.Logf("Relations: %d", len(resp.Relations))

	if resp.Answer == "" {
		t.Error("Expected non-empty answer")
	}
}

func TestIntegration_QuerySimple(t *testing.T) {
	client := getTestClient()
	ctx := context.Background()

	answer, err := client.QuerySimple(ctx, "项目使用哪些技术栈？")
	if err != nil {
		t.Fatalf("QuerySimple failed: %v", err)
	}

	t.Logf("Answer: %s", answer)

	if answer == "" {
		t.Error("Expected non-empty answer")
	}
}
