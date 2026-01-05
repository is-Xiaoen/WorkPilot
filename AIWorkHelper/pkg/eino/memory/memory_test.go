package memory

import (
	"context"
	"sync"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// TestConversationBuffer_Basic 测试基本功能
func TestConversationBuffer_Basic(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer()

	// 测试初始状态
	if cb.Len() != 0 {
		t.Errorf("expected 0 messages, got %d", cb.Len())
	}

	// 添加用户消息
	if err := cb.AddUserMessage(ctx, "你好"); err != nil {
		t.Fatalf("AddUserMessage failed: %v", err)
	}

	// 添加助手消息
	if err := cb.AddAssistantMessage(ctx, "你好！有什么可以帮你的？"); err != nil {
		t.Fatalf("AddAssistantMessage failed: %v", err)
	}

	// 验证消息数量
	if cb.Len() != 2 {
		t.Errorf("expected 2 messages, got %d", cb.Len())
	}

	// 验证消息内容
	messages := cb.GetMessages(ctx)
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(messages))
	}

	if messages[0].Role != schema.User {
		t.Errorf("expected User role, got %s", messages[0].Role)
	}
	if messages[0].Content != "你好" {
		t.Errorf("expected '你好', got '%s'", messages[0].Content)
	}

	if messages[1].Role != schema.Assistant {
		t.Errorf("expected Assistant role, got %s", messages[1].Role)
	}
	if messages[1].Content != "你好！有什么可以帮你的？" {
		t.Errorf("expected '你好！有什么可以帮你的？', got '%s'", messages[1].Content)
	}
}

// TestConversationBuffer_MaxMessages 测试消息数量限制
func TestConversationBuffer_MaxMessages(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer(WithMaxMessages(3))

	// 验证初始限制
	if cb.GetMaxMessages() != 3 {
		t.Errorf("expected max 3, got %d", cb.GetMaxMessages())
	}

	// 添加 5 条消息
	for i := 1; i <= 5; i++ {
		cb.AddUserMessage(ctx, "消息"+string(rune('0'+i)))
	}

	// 应该只保留最新的 3 条
	if cb.Len() != 3 {
		t.Errorf("expected 3 messages, got %d", cb.Len())
	}

	messages := cb.GetMessages(ctx)
	if messages[0].Content != "消息3" {
		t.Errorf("expected '消息3', got '%s'", messages[0].Content)
	}
	if messages[2].Content != "消息5" {
		t.Errorf("expected '消息5', got '%s'", messages[2].Content)
	}
}

// TestConversationBuffer_Clear 测试清空功能
func TestConversationBuffer_Clear(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer()

	cb.AddUserMessage(ctx, "消息1")
	cb.AddAssistantMessage(ctx, "回复1")

	if cb.Len() != 2 {
		t.Errorf("expected 2 messages, got %d", cb.Len())
	}

	if err := cb.Clear(ctx); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}

	if cb.Len() != 0 {
		t.Errorf("expected 0 messages after clear, got %d", cb.Len())
	}
}

// TestConversationBuffer_Concurrent 测试并发安全
func TestConversationBuffer_Concurrent(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer()

	var wg sync.WaitGroup
	numGoroutines := 100

	// 并发添加消息
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			cb.AddUserMessage(ctx, "消息")
		}(i)
	}

	wg.Wait()

	// 验证消息数量
	if cb.Len() != numGoroutines {
		t.Errorf("expected %d messages, got %d", numGoroutines, cb.Len())
	}
}

// TestSessionMemory_MultiSession 测试多会话隔离
func TestSessionMemory_MultiSession(t *testing.T) {
	sm := NewSessionMemory()

	// 会话 1
	ctx1 := WithSessionID(context.Background(), "session-1")
	sm.AddUserMessage(ctx1, "会话1消息")
	sm.AddAssistantMessage(ctx1, "会话1回复")

	// 会话 2
	ctx2 := WithSessionID(context.Background(), "session-2")
	sm.AddUserMessage(ctx2, "会话2消息")

	// 验证会话隔离
	messages1 := sm.GetMessages(ctx1)
	if len(messages1) != 2 {
		t.Errorf("session-1 expected 2 messages, got %d", len(messages1))
	}

	messages2 := sm.GetMessages(ctx2)
	if len(messages2) != 1 {
		t.Errorf("session-2 expected 1 message, got %d", len(messages2))
	}

	// 验证会话数量
	if sm.SessionCount() != 2 {
		t.Errorf("expected 2 sessions, got %d", sm.SessionCount())
	}

	// 验证会话 ID 列表
	ids := sm.GetSessionIDs()
	if len(ids) != 2 {
		t.Errorf("expected 2 session IDs, got %d", len(ids))
	}
}

// TestSessionMemory_DefaultSession 测试默认会话
func TestSessionMemory_DefaultSession(t *testing.T) {
	sm := NewSessionMemory()

	// 不指定会话 ID
	ctx := context.Background()
	sm.AddUserMessage(ctx, "默认会话消息")

	messages := sm.GetMessages(ctx)
	if len(messages) != 1 {
		t.Errorf("expected 1 message, got %d", len(messages))
	}

	// 默认会话不计入 sessions map
	if sm.SessionCount() != 0 {
		t.Errorf("expected 0 sessions (default not counted), got %d", sm.SessionCount())
	}
}

// TestSessionMemory_ClearAndDelete 测试清空和删除会话
func TestSessionMemory_ClearAndDelete(t *testing.T) {
	sm := NewSessionMemory()

	ctx1 := WithSessionID(context.Background(), "session-1")
	sm.AddUserMessage(ctx1, "消息1")

	// 清空会话
	if err := sm.ClearSession("session-1"); err != nil {
		t.Fatalf("ClearSession failed: %v", err)
	}

	messages := sm.GetMessages(ctx1)
	if len(messages) != 0 {
		t.Errorf("expected 0 messages after clear, got %d", len(messages))
	}

	// 会话仍然存在
	if sm.SessionCount() != 1 {
		t.Errorf("expected 1 session after clear, got %d", sm.SessionCount())
	}

	// 删除会话
	sm.DeleteSession("session-1")
	if sm.SessionCount() != 0 {
		t.Errorf("expected 0 sessions after delete, got %d", sm.SessionCount())
	}
}

// TestSessionMemory_WithMaxMessages 测试带消息限制的多会话
func TestSessionMemory_WithMaxMessages(t *testing.T) {
	sm := NewSessionMemory(WithDefaultMaxMessages(2))

	ctx := WithSessionID(context.Background(), "test-session")

	// 添加 4 条消息
	sm.AddUserMessage(ctx, "消息1")
	sm.AddAssistantMessage(ctx, "回复1")
	sm.AddUserMessage(ctx, "消息2")
	sm.AddAssistantMessage(ctx, "回复2")

	// 应该只保留最新的 2 条
	messages := sm.GetMessages(ctx)
	if len(messages) != 2 {
		t.Errorf("expected 2 messages, got %d", len(messages))
	}

	if messages[0].Content != "消息2" {
		t.Errorf("expected '消息2', got '%s'", messages[0].Content)
	}
}

// TestConversationBuffer_SetMaxMessages 测试动态设置消息限制
func TestConversationBuffer_SetMaxMessages(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer()

	// 添加 5 条消息
	for i := 1; i <= 5; i++ {
		cb.AddUserMessage(ctx, "消息"+string(rune('0'+i)))
	}

	if cb.Len() != 5 {
		t.Errorf("expected 5 messages, got %d", cb.Len())
	}

	// 动态设置限制为 2
	cb.SetMaxMessages(2)

	// 应该立即截断
	if cb.Len() != 2 {
		t.Errorf("expected 2 messages after SetMaxMessages, got %d", cb.Len())
	}

	messages := cb.GetMessages(ctx)
	if messages[0].Content != "消息4" {
		t.Errorf("expected '消息4', got '%s'", messages[0].Content)
	}
}

// TestConversationBuffer_AddNilMessage 测试添加空消息
func TestConversationBuffer_AddNilMessage(t *testing.T) {
	ctx := context.Background()
	cb := NewConversationBuffer()

	// 添加 nil 消息不应报错
	if err := cb.AddMessage(ctx, nil); err != nil {
		t.Errorf("AddMessage(nil) should not return error, got: %v", err)
	}

	// 消息数量应该不变
	if cb.Len() != 0 {
		t.Errorf("expected 0 messages after adding nil, got %d", cb.Len())
	}
}

// TestSessionMemory_Concurrent 测试多会话并发安全
func TestSessionMemory_Concurrent(t *testing.T) {
	sm := NewSessionMemory()

	var wg sync.WaitGroup
	numSessions := 10
	numMessages := 50

	// 并发操作多个会话
	for i := 0; i < numSessions; i++ {
		wg.Add(1)
		go func(sessionID int) {
			defer wg.Done()
			ctx := WithSessionID(context.Background(), "session-"+string(rune('A'+sessionID)))

			for j := 0; j < numMessages; j++ {
				sm.AddUserMessage(ctx, "消息")
			}
		}(i)
	}

	wg.Wait()

	// 验证会话数量
	if sm.SessionCount() != numSessions {
		t.Errorf("expected %d sessions, got %d", numSessions, sm.SessionCount())
	}
}
