package knowledge

import (
	"AIWrokHelper/internal/model"
	"AIWrokHelper/pkg/chunker"
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// mockDocumentRepository 模拟文档仓库
type mockDocumentRepository struct {
	docs         map[string]*model.KnowledgeDocument
	indexUpdates []indexUpdate
}

type indexUpdate struct {
	docID   string
	indexer string
	status  model.IndexStatusValue
	errMsg  string
}

func newMockDocumentRepository() *mockDocumentRepository {
	return &mockDocumentRepository{
		docs: make(map[string]*model.KnowledgeDocument),
	}
}

func (m *mockDocumentRepository) FindByID(ctx context.Context, id string) (*model.KnowledgeDocument, error) {
	doc, ok := m.docs[id]
	if !ok {
		return nil, errors.New("document not found")
	}
	return doc, nil
}

func (m *mockDocumentRepository) UpdateIndexStatus(ctx context.Context, id string, indexer string, status model.IndexStatusValue, errMsg string) error {
	m.indexUpdates = append(m.indexUpdates, indexUpdate{
		docID:   id,
		indexer: indexer,
		status:  status,
		errMsg:  errMsg,
	})
	return nil
}

func (m *mockDocumentRepository) UpdateChunks(ctx context.Context, id string, chunks []model.DocumentChunk) error {
	if doc, ok := m.docs[id]; ok {
		doc.Chunks = chunks
	}
	return nil
}

func (m *mockDocumentRepository) Delete(ctx context.Context, id string) error {
	delete(m.docs, id)
	return nil
}

func (m *mockDocumentRepository) AddDoc(doc *model.KnowledgeDocument) {
	m.docs[doc.ID.Hex()] = doc
}

// mockIndexAdapter 模拟索引适配器
type mockIndexAdapter struct {
	name       string
	required   bool
	healthy    bool
	indexErr   error
	deleteErr  error
	indexed    []string
	deleted    []string
}

func newMockAdapter(name string, required bool) *mockIndexAdapter {
	return &mockIndexAdapter{
		name:     name,
		required: required,
		healthy:  true,
	}
}

func (m *mockIndexAdapter) Name() string {
	return m.name
}

func (m *mockIndexAdapter) IsRequired() bool {
	return m.required
}

func (m *mockIndexAdapter) Index(ctx context.Context, doc *model.KnowledgeDocument) error {
	if m.indexErr != nil {
		return m.indexErr
	}
	m.indexed = append(m.indexed, doc.ID.Hex())
	return nil
}

func (m *mockIndexAdapter) Delete(ctx context.Context, docID string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.deleted = append(m.deleted, docID)
	return nil
}

func (m *mockIndexAdapter) HealthCheck(ctx context.Context) error {
	if !m.healthy {
		return errors.New("adapter unhealthy")
	}
	return nil
}

func TestNewIndexSynchronizer(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()
	adapter := newMockAdapter("test", true)

	sync := NewIndexSynchronizer(repo, chk, adapter)
	if sync == nil {
		t.Fatal("expected non-nil synchronizer")
	}
}

func TestSync_Success(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	// 创建两个适配器：一个必选，一个可选
	meilisearch := newMockAdapter("meilisearch", true)
	graphrag := newMockAdapter("graphrag", false)

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	// 添加测试文档
	docID := primitive.NewObjectID()
	doc := &model.KnowledgeDocument{
		ID:      docID,
		Title:   "Test Document",
		Content: "这是测试内容。包含多个句子。用于测试分块功能。",
	}
	repo.AddDoc(doc)

	// 执行同步
	ctx := context.Background()
	result, err := sync.Sync(ctx, docID.Hex())
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// 验证结果
	if !result.Success {
		t.Error("expected Success = true")
	}

	if result.ChunkCount == 0 {
		t.Error("expected ChunkCount > 0")
	}

	if !result.Adapters["meilisearch"] {
		t.Error("expected meilisearch adapter to succeed")
	}

	if !result.Adapters["graphrag"] {
		t.Error("expected graphrag adapter to succeed")
	}

	// 验证适配器被调用
	if len(meilisearch.indexed) != 1 {
		t.Errorf("expected 1 indexed call, got %d", len(meilisearch.indexed))
	}
	if len(graphrag.indexed) != 1 {
		t.Errorf("expected 1 indexed call, got %d", len(graphrag.indexed))
	}
}

func TestSync_RequiredAdapterFails(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	// 必选适配器会失败
	meilisearch := newMockAdapter("meilisearch", true)
	meilisearch.indexErr = errors.New("index failed")

	// 可选适配器正常
	graphrag := newMockAdapter("graphrag", false)

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	docID := primitive.NewObjectID()
	doc := &model.KnowledgeDocument{
		ID:      docID,
		Title:   "Test Document",
		Content: "测试内容。",
	}
	repo.AddDoc(doc)

	ctx := context.Background()
	result, err := sync.Sync(ctx, docID.Hex())
	if err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}

	// 由于必选适配器失败，整体应该失败
	if result.Success {
		t.Error("expected Success = false when required adapter fails")
	}

	if result.Adapters["meilisearch"] {
		t.Error("expected meilisearch adapter to fail")
	}

	// 可选适配器应该成功
	if !result.Adapters["graphrag"] {
		t.Error("expected graphrag adapter to succeed")
	}
}

func TestSync_OptionalAdapterFails(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	// 必选适配器正常
	meilisearch := newMockAdapter("meilisearch", true)

	// 可选适配器会失败
	graphrag := newMockAdapter("graphrag", false)
	graphrag.indexErr = errors.New("graphrag failed")

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	docID := primitive.NewObjectID()
	doc := &model.KnowledgeDocument{
		ID:      docID,
		Title:   "Test Document",
		Content: "测试内容。",
	}
	repo.AddDoc(doc)

	ctx := context.Background()
	result, err := sync.Sync(ctx, docID.Hex())
	if err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}

	// 可选适配器失败不影响整体结果
	if !result.Success {
		t.Error("expected Success = true when only optional adapter fails")
	}

	if !result.Adapters["meilisearch"] {
		t.Error("expected meilisearch adapter to succeed")
	}

	if result.Adapters["graphrag"] {
		t.Error("expected graphrag adapter to fail")
	}
}

func TestSync_AdapterUnhealthy(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	// 必选适配器正常
	meilisearch := newMockAdapter("meilisearch", true)

	// 可选适配器不健康
	graphrag := newMockAdapter("graphrag", false)
	graphrag.healthy = false

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	docID := primitive.NewObjectID()
	doc := &model.KnowledgeDocument{
		ID:      docID,
		Title:   "Test Document",
		Content: "测试内容。",
	}
	repo.AddDoc(doc)

	ctx := context.Background()
	result, err := sync.Sync(ctx, docID.Hex())
	if err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}

	// 可选适配器不健康应该被跳过，整体仍然成功
	if !result.Success {
		t.Error("expected Success = true when optional adapter is unhealthy")
	}

	// 验证索引状态更新
	var foundSkipped bool
	for _, update := range repo.indexUpdates {
		if update.indexer == "graphrag" && update.status == model.IndexStatusSkipped {
			foundSkipped = true
			break
		}
	}
	if !foundSkipped {
		t.Error("expected graphrag to be marked as skipped")
	}
}

func TestDelete_Success(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	meilisearch := newMockAdapter("meilisearch", true)
	graphrag := newMockAdapter("graphrag", false)

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	docID := primitive.NewObjectID()
	doc := &model.KnowledgeDocument{
		ID:      docID,
		Title:   "Test Document",
		Content: "测试内容。",
	}
	repo.AddDoc(doc)

	ctx := context.Background()
	err := sync.Delete(ctx, docID.Hex())
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	// 验证适配器的 Delete 被调用
	if len(meilisearch.deleted) != 1 {
		t.Errorf("expected 1 delete call on meilisearch, got %d", len(meilisearch.deleted))
	}
	if len(graphrag.deleted) != 1 {
		t.Errorf("expected 1 delete call on graphrag, got %d", len(graphrag.deleted))
	}

	// 验证文档从仓库删除
	if _, ok := repo.docs[docID.Hex()]; ok {
		t.Error("document should be deleted from repository")
	}
}

func TestHealthCheck(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	meilisearch := newMockAdapter("meilisearch", true)
	graphrag := newMockAdapter("graphrag", false)
	graphrag.healthy = false // 可选适配器不健康

	sync := NewIndexSynchronizer(repo, chk, meilisearch, graphrag)

	ctx := context.Background()
	status := sync.HealthCheck(ctx)

	// 整体应该健康（因为必选适配器健康）
	if !status.Healthy {
		t.Error("expected Healthy = true when required adapters are healthy")
	}

	// 检查各适配器状态
	if !status.Adapters["meilisearch"].Available {
		t.Error("expected meilisearch to be available")
	}
	if status.Adapters["graphrag"].Available {
		t.Error("expected graphrag to be unavailable")
	}
}

func TestHealthCheck_RequiredUnhealthy(t *testing.T) {
	repo := newMockDocumentRepository()
	chk := chunker.DefaultSentenceChunker()

	meilisearch := newMockAdapter("meilisearch", true)
	meilisearch.healthy = false // 必选适配器不健康

	sync := NewIndexSynchronizer(repo, chk, meilisearch)

	ctx := context.Background()
	status := sync.HealthCheck(ctx)

	// 整体应该不健康
	if status.Healthy {
		t.Error("expected Healthy = false when required adapter is unhealthy")
	}
}
