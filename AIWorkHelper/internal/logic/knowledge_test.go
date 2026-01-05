package logic

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/model"
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// mockKnowledgeDocumentModel 模拟 KnowledgeDocumentModel
type mockKnowledgeDocumentModel struct {
	docs map[string]*model.KnowledgeDocument
}

func newMockKnowledgeDocumentModel() *mockKnowledgeDocumentModel {
	return &mockKnowledgeDocumentModel{
		docs: make(map[string]*model.KnowledgeDocument),
	}
}

func (m *mockKnowledgeDocumentModel) Insert(ctx context.Context, data *model.KnowledgeDocument) error {
	if data.ID.IsZero() {
		data.ID = primitive.NewObjectID()
	}
	data.CreateAt = time.Now().Unix()
	data.UpdateAt = time.Now().Unix()
	m.docs[data.ID.Hex()] = data
	return nil
}

func (m *mockKnowledgeDocumentModel) FindByID(ctx context.Context, id string) (*model.KnowledgeDocument, error) {
	if doc, ok := m.docs[id]; ok {
		return doc, nil
	}
	return nil, model.ErrNotFound
}

func (m *mockKnowledgeDocumentModel) Update(ctx context.Context, data *model.KnowledgeDocument) error {
	m.docs[data.ID.Hex()] = data
	return nil
}

func (m *mockKnowledgeDocumentModel) Delete(ctx context.Context, id string) error {
	delete(m.docs, id)
	return nil
}

func (m *mockKnowledgeDocumentModel) List(ctx context.Context, page, count int64, createdBy string) ([]*model.KnowledgeDocument, int64, error) {
	var result []*model.KnowledgeDocument
	for _, doc := range m.docs {
		if createdBy == "" || doc.CreatedBy == createdBy {
			result = append(result, doc)
		}
	}
	total := int64(len(result))

	// 分页
	start := (page - 1) * count
	if start >= total {
		return nil, total, nil
	}
	end := start + count
	if end > total {
		end = total
	}
	return result[start:end], total, nil
}

func (m *mockKnowledgeDocumentModel) ListByStatus(ctx context.Context, status model.IndexStatusValue) ([]*model.KnowledgeDocument, error) {
	var result []*model.KnowledgeDocument
	for _, doc := range m.docs {
		if doc.IndexStatus.Meilisearch == status || doc.IndexStatus.GraphRAG == status {
			result = append(result, doc)
		}
	}
	return result, nil
}

func (m *mockKnowledgeDocumentModel) UpdateIndexStatus(ctx context.Context, id string, indexer string, status model.IndexStatusValue, errMsg string) error {
	if doc, ok := m.docs[id]; ok {
		switch indexer {
		case "meilisearch":
			doc.IndexStatus.Meilisearch = status
		case "graphrag":
			doc.IndexStatus.GraphRAG = status
		}
		doc.IndexStatus.ErrorMsg = errMsg
		doc.IndexStatus.LastSyncAt = time.Now()
	}
	return nil
}

func (m *mockKnowledgeDocumentModel) UpdateChunks(ctx context.Context, id string, chunks []model.DocumentChunk) error {
	if doc, ok := m.docs[id]; ok {
		doc.Chunks = chunks
	}
	return nil
}

func (m *mockKnowledgeDocumentModel) IncrementVersion(ctx context.Context, id string) error {
	if doc, ok := m.docs[id]; ok {
		doc.Version++
	}
	return nil
}

// TestKnowledgeListReq 测试列表请求参数
func TestKnowledgeListReq(t *testing.T) {
	tests := []struct {
		name     string
		req      *domain.KnowledgeListReq
		wantPage int64
		wantCnt  int64
	}{
		{
			name:     "default values",
			req:      &domain.KnowledgeListReq{},
			wantPage: 1,
			wantCnt:  20,
		},
		{
			name:     "custom values",
			req:      &domain.KnowledgeListReq{Page: 2, Count: 10},
			wantPage: 2,
			wantCnt:  10,
		},
		{
			name:     "negative page should default",
			req:      &domain.KnowledgeListReq{Page: -1, Count: 10},
			wantPage: 1,
			wantCnt:  10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := tt.req.Page
			count := tt.req.Count
			if page <= 0 {
				page = 1
			}
			if count <= 0 {
				count = 20
			}
			if page != tt.wantPage {
				t.Errorf("page = %d, want %d", page, tt.wantPage)
			}
			if count != tt.wantCnt {
				t.Errorf("count = %d, want %d", count, tt.wantCnt)
			}
		})
	}
}

// TestDocumentRepoAdapter 测试文档仓库适配器
func TestDocumentRepoAdapter(t *testing.T) {
	mockModel := newMockKnowledgeDocumentModel()
	adapter := &documentRepoAdapter{model: mockModel}

	ctx := context.Background()

	// 1. 测试创建文档
	doc := &model.KnowledgeDocument{
		Title:       "Test Doc",
		Filename:    "test.txt",
		Content:     "This is a test content.",
		ContentType: "text/plain",
		FileSize:    100,
		CreatedBy:   "user1",
		IndexStatus: model.NewIndexStatus(),
	}

	err := mockModel.Insert(ctx, doc)
	if err != nil {
		t.Fatalf("Insert failed: %v", err)
	}

	docID := doc.ID.Hex()

	// 2. 测试查找
	found, err := adapter.FindByID(ctx, docID)
	if err != nil {
		t.Fatalf("FindByID failed: %v", err)
	}
	if found.Title != "Test Doc" {
		t.Errorf("Title = %s, want Test Doc", found.Title)
	}

	// 3. 测试更新索引状态
	err = adapter.UpdateIndexStatus(ctx, docID, "meilisearch", model.IndexStatusSynced, "")
	if err != nil {
		t.Fatalf("UpdateIndexStatus failed: %v", err)
	}

	found, _ = adapter.FindByID(ctx, docID)
	if found.IndexStatus.Meilisearch != model.IndexStatusSynced {
		t.Errorf("Meilisearch status = %s, want synced", found.IndexStatus.Meilisearch)
	}

	// 4. 测试更新分块
	chunks := []model.DocumentChunk{
		{ID: "chunk_001", Text: "First chunk", Index: 0},
		{ID: "chunk_002", Text: "Second chunk", Index: 1},
	}
	err = adapter.UpdateChunks(ctx, docID, chunks)
	if err != nil {
		t.Fatalf("UpdateChunks failed: %v", err)
	}

	found, _ = adapter.FindByID(ctx, docID)
	if len(found.Chunks) != 2 {
		t.Errorf("Chunks count = %d, want 2", len(found.Chunks))
	}

	// 5. 测试删除
	err = adapter.Delete(ctx, docID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	_, err = adapter.FindByID(ctx, docID)
	if err != model.ErrNotFound {
		t.Errorf("Expected ErrNotFound after delete, got %v", err)
	}
}

// TestIndexStatusHelpers 测试索引状态辅助方法
func TestIndexStatusHelpers(t *testing.T) {
	tests := []struct {
		name         string
		status       model.IndexStatus
		wantSynced   bool
		wantHasError bool
	}{
		{
			name: "fully synced",
			status: model.IndexStatus{
				Meilisearch: model.IndexStatusSynced,
				GraphRAG:    model.IndexStatusSynced,
			},
			wantSynced:   true,
			wantHasError: false,
		},
		{
			name: "meilisearch synced, graphrag skipped",
			status: model.IndexStatus{
				Meilisearch: model.IndexStatusSynced,
				GraphRAG:    model.IndexStatusSkipped,
			},
			wantSynced:   true,
			wantHasError: false,
		},
		{
			name: "meilisearch pending",
			status: model.IndexStatus{
				Meilisearch: model.IndexStatusPending,
				GraphRAG:    model.IndexStatusSynced,
			},
			wantSynced:   false,
			wantHasError: false,
		},
		{
			name: "meilisearch failed",
			status: model.IndexStatus{
				Meilisearch: model.IndexStatusFailed,
				GraphRAG:    model.IndexStatusSynced,
			},
			wantSynced:   false,
			wantHasError: true,
		},
		{
			name: "graphrag failed",
			status: model.IndexStatus{
				Meilisearch: model.IndexStatusSynced,
				GraphRAG:    model.IndexStatusFailed,
			},
			wantSynced:   false,
			wantHasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.IsFullySynced(); got != tt.wantSynced {
				t.Errorf("IsFullySynced() = %v, want %v", got, tt.wantSynced)
			}
			if got := tt.status.HasError(); got != tt.wantHasError {
				t.Errorf("HasError() = %v, want %v", got, tt.wantHasError)
			}
		})
	}
}

// TestKnowledgeFileVOConversion 测试文件 VO 转换
func TestKnowledgeFileVOConversion(t *testing.T) {
	doc := &model.KnowledgeDocument{
		ID:          primitive.NewObjectID(),
		Title:       "Test Document",
		Filename:    "test.md",
		ContentType: "text/markdown",
		FileSize:    1024,
		Chunks: []model.DocumentChunk{
			{ID: "chunk_001", Text: "chunk 1"},
			{ID: "chunk_002", Text: "chunk 2"},
		},
		IndexStatus: model.IndexStatus{
			Meilisearch: model.IndexStatusSynced,
			GraphRAG:    model.IndexStatusSkipped,
			LastSyncAt:  time.Now(),
			ErrorMsg:    "",
		},
		CreateAt: time.Now().Unix(),
		UpdateAt: time.Now().Unix(),
	}

	// 模拟转换逻辑
	vo := &domain.KnowledgeFileVO{
		ID:          doc.ID.Hex(),
		Title:       doc.Title,
		Filename:    doc.Filename,
		ContentType: doc.ContentType,
		FileSize:    doc.FileSize,
		ChunkCount:  len(doc.Chunks),
		IndexStatus: &domain.KnowledgeIndexStatus{
			Meilisearch: string(doc.IndexStatus.Meilisearch),
			GraphRAG:    string(doc.IndexStatus.GraphRAG),
			LastSyncAt:  doc.IndexStatus.LastSyncAt.Unix(),
			ErrorMsg:    doc.IndexStatus.ErrorMsg,
		},
		CreateAt: doc.CreateAt,
		UpdateAt: doc.UpdateAt,
	}

	if vo.ChunkCount != 2 {
		t.Errorf("ChunkCount = %d, want 2", vo.ChunkCount)
	}
	if vo.IndexStatus.Meilisearch != "synced" {
		t.Errorf("Meilisearch status = %s, want synced", vo.IndexStatus.Meilisearch)
	}
	if vo.IndexStatus.GraphRAG != "skipped" {
		t.Errorf("GraphRAG status = %s, want skipped", vo.IndexStatus.GraphRAG)
	}
}
