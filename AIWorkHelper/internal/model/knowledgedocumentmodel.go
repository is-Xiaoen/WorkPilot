package model

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// KnowledgeDocumentModel 知识库文档数据访问接口
type KnowledgeDocumentModel interface {
	// 基础 CRUD
	Insert(ctx context.Context, data *KnowledgeDocument) error
	FindByID(ctx context.Context, id string) (*KnowledgeDocument, error)
	Update(ctx context.Context, data *KnowledgeDocument) error
	Delete(ctx context.Context, id string) error

	// 列表查询
	List(ctx context.Context, page, count int64, createdBy string) ([]*KnowledgeDocument, int64, error)
	ListByStatus(ctx context.Context, status IndexStatusValue) ([]*KnowledgeDocument, error)

	// 索引状态管理
	UpdateIndexStatus(ctx context.Context, id string, indexer string, status IndexStatusValue, errMsg string) error
	UpdateChunks(ctx context.Context, id string, chunks []DocumentChunk) error

	// 版本控制
	IncrementVersion(ctx context.Context, id string) error
}

// defaultKnowledgeDocumentModel 知识库文档数据访问的默认实现
type defaultKnowledgeDocumentModel struct {
	col *mongo.Collection
}

// NewKnowledgeDocumentModel 创建知识库文档数据访问模型实例
func NewKnowledgeDocumentModel(db *mongo.Database) KnowledgeDocumentModel {
	col := db.Collection("knowledge_document")
	return &defaultKnowledgeDocumentModel{col: col}
}

// Insert 插入新文档，自动生成 ID 和时间戳
func (m *defaultKnowledgeDocumentModel) Insert(ctx context.Context, data *KnowledgeDocument) error {
	if data.ID.IsZero() {
		data.ID = primitive.NewObjectID()
	}
	now := time.Now().Unix()
	data.CreateAt = now
	data.UpdateAt = now
	data.Version = 1
	if data.IndexStatus.Meilisearch == "" {
		data.IndexStatus = NewIndexStatus()
	}

	_, err := m.col.InsertOne(ctx, data)
	return err
}

// FindByID 根据 ID 查找文档
func (m *defaultKnowledgeDocumentModel) FindByID(ctx context.Context, id string) (*KnowledgeDocument, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrInvalidObjectId
	}

	var data KnowledgeDocument
	err = m.col.FindOne(ctx, bson.M{"_id": oid}).Decode(&data)
	switch err {
	case nil:
		return &data, nil
	case mongo.ErrNoDocuments:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

// Update 更新文档，自动更新时间戳和版本号
func (m *defaultKnowledgeDocumentModel) Update(ctx context.Context, data *KnowledgeDocument) error {
	data.UpdateAt = time.Now().Unix()
	data.Version++
	_, err := m.col.UpdateOne(ctx, bson.M{"_id": data.ID}, bson.M{"$set": data})
	return err
}

// Delete 删除文档
func (m *defaultKnowledgeDocumentModel) Delete(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return ErrInvalidObjectId
	}
	_, err = m.col.DeleteOne(ctx, bson.M{"_id": oid})
	return err
}

// List 分页查询文档列表
func (m *defaultKnowledgeDocumentModel) List(ctx context.Context, page, count int64, createdBy string) ([]*KnowledgeDocument, int64, error) {
	filter := bson.M{}
	if createdBy != "" {
		filter["createdBy"] = createdBy
	}

	// 分页参数
	skip := (page - 1) * count
	opt := &options.FindOptions{
		Limit: &count,
		Skip:  &skip,
		Sort:  bson.M{"createAt": -1}, // 按创建时间降序
	}

	// 排除 content 字段以减少传输量
	opt.Projection = bson.M{"content": 0}

	cursor, err := m.col.Find(ctx, filter, opt)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var data []*KnowledgeDocument
	if err = cursor.All(ctx, &data); err != nil {
		return nil, 0, err
	}

	total, err := m.col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	return data, total, nil
}

// ListByStatus 查询指定索引状态的文档（用于重试失败的索引）
func (m *defaultKnowledgeDocumentModel) ListByStatus(ctx context.Context, status IndexStatusValue) ([]*KnowledgeDocument, error) {
	// 查询 Meilisearch 或 GraphRAG 状态匹配的文档
	filter := bson.M{
		"$or": []bson.M{
			{"indexStatus.meilisearch": status},
			{"indexStatus.graphrag": status},
		},
	}

	cursor, err := m.col.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var data []*KnowledgeDocument
	if err = cursor.All(ctx, &data); err != nil {
		return nil, err
	}

	return data, nil
}

// UpdateIndexStatus 更新指定索引器的状态
func (m *defaultKnowledgeDocumentModel) UpdateIndexStatus(ctx context.Context, id string, indexer string, status IndexStatusValue, errMsg string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return ErrInvalidObjectId
	}

	update := bson.M{
		"indexStatus." + indexer:  status,
		"indexStatus.lastSyncAt":  time.Now(),
		"indexStatus.errorMsg":    errMsg,
		"updateAt":                time.Now().Unix(),
	}

	_, err = m.col.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{"$set": update})
	return err
}

// UpdateChunks 更新文档的分块数据
func (m *defaultKnowledgeDocumentModel) UpdateChunks(ctx context.Context, id string, chunks []DocumentChunk) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return ErrInvalidObjectId
	}

	update := bson.M{
		"chunks":   chunks,
		"updateAt": time.Now().Unix(),
	}

	_, err = m.col.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{"$set": update})
	return err
}

// IncrementVersion 递增版本号（用于乐观锁）
func (m *defaultKnowledgeDocumentModel) IncrementVersion(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return ErrInvalidObjectId
	}

	update := bson.M{
		"$inc": bson.M{"version": 1},
		"$set": bson.M{"updateAt": time.Now().Unix()},
	}

	_, err = m.col.UpdateOne(ctx, bson.M{"_id": oid}, update)
	return err
}
