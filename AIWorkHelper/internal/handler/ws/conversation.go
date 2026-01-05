// Package ws 提供WebSocket聊天功能的会话处理
package ws

import (
	"AIWrokHelper/internal/domain"
	"context"

	"github.com/gorilla/websocket"
)

// privateChat 处理私聊消息
// 将消息保存到数据库并发送给指定的接收者
func (s *Ws) privateChat(ctx context.Context, conn *websocket.Conn, req *domain.Message) error {
	// 调用聊天业务逻辑，保存私聊消息到数据库
	if err := s.chat.PrivateChat(ctx, req); err != nil {
		return err
	}

	// 将消息发送给接收者（注意：当前逻辑发送者看不到自己发送的消息）
	return s.sendByUids(ctx, req, req.RecvId)
}

// groupChat 处理群聊消息
// 将消息保存到数据库并广播给所有在线用户
func (s *Ws) groupChat(ctx context.Context, conn *websocket.Conn, req *domain.Message) error {
	// 调用聊天业务逻辑，保存群聊消息到数据库
	if _, err := s.chat.GroupChat(ctx, req); err != nil {
		return err
	}

	// 广播消息给所有在线用户（包括发送者本人）
	return s.sendByUids(ctx, req)
}
