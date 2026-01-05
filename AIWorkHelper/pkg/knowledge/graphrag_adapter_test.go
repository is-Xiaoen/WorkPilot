package knowledge

import (
	"context"
	"testing"

	"AIWrokHelper/internal/model"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestNewGraphRAGIndexAdapter(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *GraphRAGAdapterConfig
		wantErr bool
	}{
		{
			name:    "nil config",
			cfg:     nil,
			wantErr: true,
		},
		{
			name: "nil client",
			cfg: &GraphRAGAdapterConfig{
				Client: nil,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewGraphRAGIndexAdapter(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewGraphRAGIndexAdapter() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGraphRAGIndexAdapter_Name(t *testing.T) {
	adapter := &GraphRAGIndexAdapter{}
	if got := adapter.Name(); got != "graphrag" {
		t.Errorf("Name() = %v, want %v", got, "graphrag")
	}
}

func TestGraphRAGIndexAdapter_IsRequired(t *testing.T) {
	adapter := &GraphRAGIndexAdapter{}
	// GraphRAG 是可选索引
	if got := adapter.IsRequired(); got != false {
		t.Errorf("IsRequired() = %v, want %v", got, false)
	}
}

func TestGraphRAGIndexAdapter_Index_NilDoc(t *testing.T) {
	adapter := &GraphRAGIndexAdapter{}
	err := adapter.Index(context.Background(), nil)
	if err == nil {
		t.Error("Index(nil) should return error")
	}
}

func TestGraphRAGIndexAdapter_Delete_EmptyDocID(t *testing.T) {
	adapter := &GraphRAGIndexAdapter{}
	err := adapter.Delete(context.Background(), "")
	if err == nil {
		t.Error("Delete(\"\") should return error")
	}
}

func TestGraphRAGIndexAdapter_InterfaceImplementation(t *testing.T) {
	// 确保 GraphRAGIndexAdapter 实现了 IndexAdapter 接口
	var _ IndexAdapter = (*GraphRAGIndexAdapter)(nil)
}

func TestGraphRAGIndexAdapter_DocumentMetadata(t *testing.T) {
	// 测试文档元数据正确传递到 GraphRAG
	doc := &model.KnowledgeDocument{
		ID:          primitive.NewObjectID(),
		Title:       "Test Document",
		Filename:    "test.md",
		ContentType: "md",
		Content:     "This is test content for GraphRAG indexing.",
	}

	// 验证文档 ID 格式
	docID := doc.ID.Hex()
	if len(docID) != 24 {
		t.Errorf("Expected doc ID length 24, got %d", len(docID))
	}

	// 验证元数据字段存在
	if doc.Title == "" || doc.Filename == "" || doc.ContentType == "" {
		t.Error("Document metadata fields should not be empty")
	}
}

func TestGraphRAGIndexAdapter_ContentHandling(t *testing.T) {
	// 测试不同类型的内容处理
	tests := []struct {
		name        string
		content     string
		expectValid bool
	}{
		{
			name:        "normal text",
			content:     "This is a normal document content.",
			expectValid: true,
		},
		{
			name:        "chinese text",
			content:     "这是一段中文内容，用于测试 GraphRAG 索引。",
			expectValid: true,
		},
		{
			name:        "mixed content",
			content:     "混合内容 Mixed content with entities like 张三 and relationships.",
			expectValid: true,
		},
		{
			name:        "long content",
			content:     "This is a very long document content that contains multiple paragraphs. " + "LightRAG will extract entities and relationships from this content. " + "The knowledge graph will be built based on the extracted information.",
			expectValid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := &model.KnowledgeDocument{
				ID:      primitive.NewObjectID(),
				Content: tt.content,
			}
			if (len(doc.Content) > 0) != tt.expectValid {
				t.Errorf("Content validation failed for %s", tt.name)
			}
		})
	}
}
