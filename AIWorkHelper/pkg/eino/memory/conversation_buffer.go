// Package memory 提供 Eino 框架的会话记忆管理
package memory

import (
	"context"
	"sync"

	"github.com/cloudwego/eino/schema"
)

// ConversationBuffer 对话缓冲区
// 简单的消息列表存储，支持最大消息数量限制
type ConversationBuffer struct {
	mu          sync.RWMutex
	messages    []*schema.Message
	maxMessages int // 0 表示无限制
}

// ConversationBufferOption 配置选项函数
type ConversationBufferOption func(*ConversationBuffer)

// WithMaxMessages 设置最大消息数量
func WithMaxMessages(max int) ConversationBufferOption {
	return func(cb *ConversationBuffer) {
		cb.maxMessages = max
	}
}

// NewConversationBuffer 创建对话缓冲区
func NewConversationBuffer(opts ...ConversationBufferOption) *ConversationBuffer {
	cb := &ConversationBuffer{
		messages:    make([]*schema.Message, 0),
		maxMessages: 0, // 默认无限制
	}

	for _, opt := range opts {
		opt(cb)
	}

	return cb
}

// GetMessages 获取历史消息列表
func (cb *ConversationBuffer) GetMessages(ctx context.Context) []*schema.Message {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	// 返回消息副本，避免外部修改
	result := make([]*schema.Message, len(cb.messages))
	copy(result, cb.messages)
	return result
}

// AddMessage 添加一条消息到历史
func (cb *ConversationBuffer) AddMessage(ctx context.Context, msg *schema.Message) error {
	if msg == nil {
		return nil
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.messages = append(cb.messages, msg)

	// 如果设置了最大消息数，移除最早的消息
	if cb.maxMessages > 0 && len(cb.messages) > cb.maxMessages {
		// 保留最新的 maxMessages 条消息
		cb.messages = cb.messages[len(cb.messages)-cb.maxMessages:]
	}

	return nil
}

// AddUserMessage 添加用户消息
func (cb *ConversationBuffer) AddUserMessage(ctx context.Context, content string) error {
	return cb.AddMessage(ctx, &schema.Message{
		Role:    schema.User,
		Content: content,
	})
}

// AddAssistantMessage 添加助手消息
func (cb *ConversationBuffer) AddAssistantMessage(ctx context.Context, content string) error {
	return cb.AddMessage(ctx, &schema.Message{
		Role:    schema.Assistant,
		Content: content,
	})
}

// Clear 清空历史消息
func (cb *ConversationBuffer) Clear(ctx context.Context) error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.messages = make([]*schema.Message, 0)
	return nil
}

// SetMaxMessages 设置最大消息数量
func (cb *ConversationBuffer) SetMaxMessages(max int) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.maxMessages = max

	// 如果当前消息数超过新限制，立即截断
	if max > 0 && len(cb.messages) > max {
		cb.messages = cb.messages[len(cb.messages)-max:]
	}
}

// GetMaxMessages 获取最大消息数量限制
func (cb *ConversationBuffer) GetMaxMessages() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.maxMessages
}

// Len 返回当前消息数量
func (cb *ConversationBuffer) Len() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return len(cb.messages)
}

// 确保 ConversationBuffer 实现了 Memory 和 WindowedMemory 接口
var _ Memory = (*ConversationBuffer)(nil)
var _ WindowedMemory = (*ConversationBuffer)(nil)
