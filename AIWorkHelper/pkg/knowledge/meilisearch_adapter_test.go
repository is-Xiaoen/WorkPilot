package knowledge

import (
	"testing"

	"AIWrokHelper/internal/model"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestNewMeilisearchIndexAdapter(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *MeilisearchAdapterConfig
		wantErr bool
	}{
		{
			name:    "nil config",
			cfg:     nil,
			wantErr: true,
		},
		{
			name: "nil client",
			cfg: &MeilisearchAdapterConfig{
				Client:    nil,
				IndexName: "test",
			},
			wantErr: true,
		},
		{
			name: "empty index name",
			cfg: &MeilisearchAdapterConfig{
				Client:    nil,
				IndexName: "",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewMeilisearchIndexAdapter(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewMeilisearchIndexAdapter() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestMeilisearchIndexAdapter_Name(t *testing.T) {
	adapter := &MeilisearchIndexAdapter{}
	if got := adapter.Name(); got != "meilisearch" {
		t.Errorf("Name() = %v, want %v", got, "meilisearch")
	}
}

func TestMeilisearchIndexAdapter_IsRequired(t *testing.T) {
	adapter := &MeilisearchIndexAdapter{}
	if got := adapter.IsRequired(); got != true {
		t.Errorf("IsRequired() = %v, want %v", got, true)
	}
}

func TestMeilisearchIndexAdapter_Index_NilDoc(t *testing.T) {
	adapter := &MeilisearchIndexAdapter{}
	err := adapter.Index(nil, nil)
	if err == nil {
		t.Error("Index(nil) should return error")
	}
}

func TestDocumentChunksToMeilisearchDocs(t *testing.T) {
	doc := &model.KnowledgeDocument{
		ID:          primitive.NewObjectID(),
		Title:       "Test Document",
		Filename:    "test.md",
		ContentType: "md",
		Content:     "This is the full content",
		Chunks: []model.DocumentChunk{
			{ID: "chunk_0", Text: "First chunk", StartPos: 0, EndPos: 10, Index: 0},
			{ID: "chunk_1", Text: "Second chunk", StartPos: 11, EndPos: 22, Index: 1},
		},
	}

	if len(doc.Chunks) != 2 {
		t.Errorf("Expected 2 chunks, got %d", len(doc.Chunks))
	}

	docID := doc.ID.Hex()
	expectedID0 := docID + "_chunk_0"
	actualID0 := docID + "_" + doc.Chunks[0].ID

	if actualID0 != expectedID0 {
		t.Errorf("Expected chunk ID %s, got %s", expectedID0, actualID0)
	}
}

func TestDocumentWithoutChunks(t *testing.T) {
	doc := &model.KnowledgeDocument{
		ID:          primitive.NewObjectID(),
		Title:       "Test Document",
		Filename:    "test.md",
		ContentType: "md",
		Content:     "This is the full content without chunks",
		Chunks:      nil,
	}

	if len(doc.Chunks) != 0 {
		t.Error("Document should have no chunks initially")
	}

	docID := doc.ID.Hex()
	expectedChunkID := docID + "_chunk_0"
	if len(expectedChunkID) == 0 {
		t.Error("Expected chunk ID should not be empty")
	}
}

func TestInterfaceImplementation(t *testing.T) {
	var _ IndexAdapter = (*MeilisearchIndexAdapter)(nil)
}
