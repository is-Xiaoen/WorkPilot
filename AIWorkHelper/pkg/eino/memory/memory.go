// Package memory 提供 Eino 框架的会话记忆管理
// 用于存储和管理对话历史，支持多会话隔离
package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
)

// Memory 定义会话记忆接口
// 用于管理对话历史消息
type Memory interface {
	// GetMessages 获取历史消息列表
	GetMessages(ctx context.Context) []*schema.Message

	// AddMessage 添加一条消息到历史
	AddMessage(ctx context.Context, msg *schema.Message) error

	// AddUserMessage 添加用户消息（便捷方法）
	AddUserMessage(ctx context.Context, content string) error

	// AddAssistantMessage 添加助手消息（便捷方法）
	AddAssistantMessage(ctx context.Context, content string) error

	// Clear 清空历史消息
	Clear(ctx context.Context) error
}

// WindowedMemory 支持窗口限制的记忆接口
// 继承 Memory 接口，增加消息数量限制功能
type WindowedMemory interface {
	Memory

	// SetMaxMessages 设置最大消息数量
	// 超过限制时，会自动移除最早的消息
	SetMaxMessages(max int)

	// GetMaxMessages 获取最大消息数量限制
	GetMaxMessages() int
}

// SummarizableMemory 支持摘要功能的记忆接口
// 继承 Memory 接口，增加对话摘要能力
type SummarizableMemory interface {
	Memory

	// GetSummary 获取对话摘要
	GetSummary(ctx context.Context) string

	// SetSummary 设置对话摘要
	SetSummary(ctx context.Context, summary string) error
}
