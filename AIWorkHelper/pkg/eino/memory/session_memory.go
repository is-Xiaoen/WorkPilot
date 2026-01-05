// Package memory 提供 Eino 框架的会话记忆管理
package memory

import (
	"context"
	"sync"

	"github.com/cloudwego/eino/schema"
)

// SessionKey 用于从 context 中获取会话 ID 的键
type SessionKey struct{}

// SessionMemory 多会话记忆管理器
// 为不同的会话维护独立的对话历史
type SessionMemory struct {
	mu            sync.RWMutex
	sessions      map[string]Memory
	defaultMemory Memory
	factory       func() Memory // 创建新会话记忆的工厂函数
}

// SessionMemoryOption 配置选项函数
type SessionMemoryOption func(*SessionMemory)

// WithMemoryFactory 设置记忆工厂函数
func WithMemoryFactory(factory func() Memory) SessionMemoryOption {
	return func(sm *SessionMemory) {
		sm.factory = factory
	}
}

// WithDefaultMaxMessages 设置所有会话的默认最大消息数
func WithDefaultMaxMessages(max int) SessionMemoryOption {
	return func(sm *SessionMemory) {
		sm.factory = func() Memory {
			return NewConversationBuffer(WithMaxMessages(max))
		}
	}
}

// NewSessionMemory 创建多会话记忆管理器
func NewSessionMemory(opts ...SessionMemoryOption) *SessionMemory {
	sm := &SessionMemory{
		sessions: make(map[string]Memory),
		factory: func() Memory {
			return NewConversationBuffer()
		},
	}

	for _, opt := range opts {
		opt(sm)
	}

	// 创建默认记忆（用于没有指定会话ID的情况）
	sm.defaultMemory = sm.factory()

	return sm
}

// getSessionID 从 context 中获取会话 ID
func getSessionID(ctx context.Context) string {
	if v := ctx.Value(SessionKey{}); v != nil {
		if id, ok := v.(string); ok {
			return id
		}
	}
	return ""
}

// getMemory 获取指定会话的记忆实例
func (sm *SessionMemory) getMemory(ctx context.Context) Memory {
	sessionID := getSessionID(ctx)
	if sessionID == "" {
		return sm.defaultMemory
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	memory, ok := sm.sessions[sessionID]
	if !ok {
		memory = sm.factory()
		sm.sessions[sessionID] = memory
	}

	return memory
}

// GetMessages 获取当前会话的历史消息
func (sm *SessionMemory) GetMessages(ctx context.Context) []*schema.Message {
	return sm.getMemory(ctx).GetMessages(ctx)
}

// AddMessage 向当前会话添加消息
func (sm *SessionMemory) AddMessage(ctx context.Context, msg *schema.Message) error {
	return sm.getMemory(ctx).AddMessage(ctx, msg)
}

// AddUserMessage 向当前会话添加用户消息
func (sm *SessionMemory) AddUserMessage(ctx context.Context, content string) error {
	return sm.getMemory(ctx).AddUserMessage(ctx, content)
}

// AddAssistantMessage 向当前会话添加助手消息
func (sm *SessionMemory) AddAssistantMessage(ctx context.Context, content string) error {
	return sm.getMemory(ctx).AddAssistantMessage(ctx, content)
}

// Clear 清空当前会话的历史
func (sm *SessionMemory) Clear(ctx context.Context) error {
	return sm.getMemory(ctx).Clear(ctx)
}

// ClearSession 清空指定会话的历史
func (sm *SessionMemory) ClearSession(sessionID string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if memory, ok := sm.sessions[sessionID]; ok {
		return memory.Clear(context.Background())
	}
	return nil
}

// DeleteSession 删除指定会话
func (sm *SessionMemory) DeleteSession(sessionID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	delete(sm.sessions, sessionID)
}

// GetSessionIDs 获取所有会话 ID
func (sm *SessionMemory) GetSessionIDs() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	ids := make([]string, 0, len(sm.sessions))
	for id := range sm.sessions {
		ids = append(ids, id)
	}
	return ids
}

// SessionCount 返回当前会话数量
func (sm *SessionMemory) SessionCount() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.sessions)
}

// WithSessionID 返回带有会话 ID 的新 context
func WithSessionID(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, SessionKey{}, sessionID)
}

// 确保 SessionMemory 实现了 Memory 接口
var _ Memory = (*SessionMemory)(nil)
