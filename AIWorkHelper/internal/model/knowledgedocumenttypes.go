package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// IndexStatusValue 索引状态枚举值
type IndexStatusValue string

const (
	IndexStatusPending IndexStatusValue = "pending" // 等待索引
	IndexStatusSynced  IndexStatusValue = "synced"  // 已同步
	IndexStatusFailed  IndexStatusValue = "failed"  // 索引失败
	IndexStatusSkipped IndexStatusValue = "skipped" // 已跳过（可选索引不可用时）
)

// KnowledgeDocument 知识库文档数据模型（Single Source of Truth）
// MongoDB 是唯一真相来源，Meilisearch 和 GraphRAG 只是派生索引
type KnowledgeDocument struct {
	ID primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`

	// 文档基本信息
	Title       string `bson:"title" json:"title"`             // 文档标题
	Filename    string `bson:"filename" json:"filename"`       // 原始文件名
	ContentType string `bson:"contentType" json:"contentType"` // 内容类型: pdf/txt/md/docx
	Content     string `bson:"content" json:"content"`         // 原始文本内容（唯一真相）
	FileSize    int64  `bson:"fileSize" json:"fileSize"`       // 文件大小（字节）

	// 分块数据（索引时使用）
	Chunks []DocumentChunk `bson:"chunks" json:"chunks"`

	// 索引状态追踪（一致性保证核心）
	IndexStatus IndexStatus `bson:"indexStatus" json:"indexStatus"`

	// 元数据
	Version   int    `bson:"version" json:"version"`     // 乐观锁版本号
	CreatedBy string `bson:"createdBy" json:"createdBy"` // 创建人 ID

	// 时间戳
	CreateAt int64 `bson:"createAt,omitempty" json:"createAt,omitempty"`
	UpdateAt int64 `bson:"updateAt,omitempty" json:"updateAt,omitempty"`
}

// DocumentChunk 文档分块
type DocumentChunk struct {
	ID       string `bson:"id" json:"id"`             // 分块 ID: chunk_001
	Text     string `bson:"text" json:"text"`         // 分块文本内容
	StartPos int    `bson:"startPos" json:"startPos"` // 在原文中的起始位置
	EndPos   int    `bson:"endPos" json:"endPos"`     // 在原文中的结束位置
	Index    int    `bson:"index" json:"index"`       // 分块序号（从 0 开始）
}

// IndexStatus 索引状态（追踪每个索引器的同步状态）
type IndexStatus struct {
	Meilisearch IndexStatusValue `bson:"meilisearch" json:"meilisearch"` // Meilisearch 索引状态
	GraphRAG    IndexStatusValue `bson:"graphrag" json:"graphrag"`       // GraphRAG 索引状态
	LastSyncAt  time.Time        `bson:"lastSyncAt" json:"lastSyncAt"`   // 最后同步时间
	ErrorMsg    string           `bson:"errorMsg" json:"errorMsg"`       // 错误信息（失败时记录）
}

// NewIndexStatus 创建初始索引状态（全部为 pending）
func NewIndexStatus() IndexStatus {
	return IndexStatus{
		Meilisearch: IndexStatusPending,
		GraphRAG:    IndexStatusPending,
	}
}

// IsFullySynced 检查是否所有必选索引都已同步
func (s *IndexStatus) IsFullySynced() bool {
	// Meilisearch 是必选索引，必须同步成功
	// GraphRAG 是可选索引，skipped 也视为成功
	return s.Meilisearch == IndexStatusSynced &&
		(s.GraphRAG == IndexStatusSynced || s.GraphRAG == IndexStatusSkipped)
}

// HasError 检查是否有索引失败
func (s *IndexStatus) HasError() bool {
	return s.Meilisearch == IndexStatusFailed || s.GraphRAG == IndexStatusFailed
}
