// Package logic 提供聊天相关的业务逻辑处理
package logic

import (
	"AIWrokHelper/internal/model"
	"AIWrokHelper/pkg/token"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/svc"
	einoMemory "AIWrokHelper/pkg/eino/memory"

	"gitee.com/dn-jinmin/tlog"
	"github.com/cloudwego/eino/schema"
	"github.com/pkg/errors"
)

// Chat 聊天业务逻辑接口，定义私聊和群聊的处理方法
type Chat interface {
	PrivateChat(ctx context.Context, req *domain.Message) error                         // 处理私聊消息
	GroupChat(ctx context.Context, req *domain.Message) (uids []string, err error)      // 处理群聊消息
	AIChat(ctx context.Context, req *domain.ChatReq) (resp *domain.ChatResp, err error) // 处理AI聊天请求
	File(ctx context.Context, req []*domain.FileResp) (err error)                       // 处理文件消息
}

type chat struct {
	svc           *svc.ServiceContext        // 服务上下文，包含数据库连接等依赖
	sessionMemory *einoMemory.SessionMemory  // Eino 多会话内存管理器
}

// NewChat 创建聊天业务逻辑实例
// 使用 Eino Multi-Agent 架构实现智能对话路由
func NewChat(svc *svc.ServiceContext) Chat {
	// 创建 Eino 多会话内存管理器，每个用户独立会话
	sessionMemory := einoMemory.NewSessionMemory(
		einoMemory.WithDefaultMaxMessages(50), // 每个会话最多保留50条消息
	)

	return &chat{
		svc:           svc,
		sessionMemory: sessionMemory,
	}
}

// PrivateChat 处理私聊消息，将消息保存到数据库
func (l *chat) PrivateChat(ctx context.Context, req *domain.Message) error {
	// 调用通用的聊天日志保存方法
	return l.chatlog(ctx, req)
}

// GroupChat 处理群聊消息，将消息保存到数据库
func (l *chat) GroupChat(ctx context.Context, req *domain.Message) (uids []string, err error) {
	// 保留前端传递的群聊conversationId，不再强制改为"all"
	// 这样每个群聊都有独立的conversationId，可以单独查询和总结
	// 注意：如果前端没有传conversationId，保持为空（会在chatlog中处理）

	// 保存群聊消息到数据库
	if err := l.chatlog(ctx, req); err != nil {
		return nil, err
	}

	// 返回空的用户ID列表（当前实现不需要返回特定用户列表）
	return nil, err
}

// chatlog 通用的聊天消息保存方法，将消息记录到数据库
func (l *chat) chatlog(ctx context.Context, req *domain.Message) error {
	sendId := req.SendId

	// 构建聊天日志数据模型
	chatlog := model.ChatLog{
		ConversationId: req.ConversationId,           // 会话ID
		SendId:         sendId,                       // 发送者ID
		RecvId:         req.RecvId,                   // 接收者ID
		ChatType:       model.ChatType(req.ChatType), // 聊天类型（1=群聊，2=私聊）
		MsgContent:     req.Content,                  // 消息内容
		SendTime:       time.Now().Unix(),            // 发送时间戳
	}

	// 如果没有指定会话ID，则为私聊生成唯一的会话ID
	if chatlog.ConversationId == "" {
		chatlog.ConversationId = GenerateUniqueID(sendId, req.RecvId)
	}

	// 将聊天记录保存到数据库
	return l.svc.ChatLogModel.Insert(ctx, &chatlog)
}

// GenerateUniqueID 根据传递的两个字符串 ID 生成唯一的 ID
func GenerateUniqueID(id1, id2 string) string {
	// 将两个 ID 放入切片中
	ids := []string{id1, id2}

	// 对 IDs 切片进行排序
	sort.Strings(ids)

	// 将排序后的 ID 组合起来
	combined := ids[0] + ids[1]

	// 创建 SHA-256 哈希对象
	hasher := sha256.New()

	// 写入合并后的字符串
	hasher.Write([]byte(combined))

	// 计算哈希值
	hash := hasher.Sum(nil)

	// 返回哈希值的十六进制字符串表示
	return base64.RawStdEncoding.EncodeToString(hash)[:22] // 可以选择更短的长度
}

// AIChat 处理 AI 聊天请求，通过 Multi-Agent 架构处理所有请求
func (l *chat) AIChat(ctx context.Context, req *domain.ChatReq) (resp *domain.ChatResp, err error) {
	uid := token.GetUId(ctx)
	tlog.InfoCtx(ctx, "AIChat", fmt.Sprintf("user_id=%s, prompts=%s", uid, req.Prompts))

	// 使用 Eino SessionMemory 的会话 ID 机制
	ctx = einoMemory.WithSessionID(ctx, uid)

	// ChatType > 0 表示特定类型请求（保留向后兼容）
	if req.ChatType > 0 {
		return l.basicService(ctx, req)
	}

	// 所有 AI 请求通过 Multi-Agent 处理
	return l.aiService(ctx, req)
}

// aiService 处理AI聊天服务请求
// 使用 Multi-Agent 架构，所有请求通过 Supervisor Agent 路由到专业 Agent
func (l *chat) aiService(ctx context.Context, req *domain.ChatReq) (resp *domain.ChatResp, err error) {
	// 将业务参数通过 context 传递（用于日志和追踪）
	ctx = context.WithValue(ctx, "relationId", req.RelationId)
	ctx = context.WithValue(ctx, "startTime", req.StartTime)
	ctx = context.WithValue(ctx, "endTime", req.EndTime)

	// 1. 获取 Multi-Agent 编排器（延迟初始化）
	multiAgent, err := l.svc.GetMultiAgent(ctx)
	if err != nil {
		tlog.ErrorfCtx(ctx, "aiService", "get multi-agent failed: %s", err.Error())
		return nil, errors.Wrap(err, "获取 Multi-Agent 失败")
	}

	// 2. 获取会话历史消息
	historyMessages := l.sessionMemory.GetMessages(ctx)

	// 3. 添加当前用户消息
	userMessage := schema.UserMessage(req.Prompts)
	l.sessionMemory.AddMessage(ctx, userMessage)

	// 4. 构建完整的消息列表（历史 + 当前）
	messages := append(historyMessages, userMessage)

	// 5. 调用 Multi-Agent 处理
	result, err := multiAgent.Generate(ctx, messages)
	if err != nil {
		tlog.ErrorfCtx(ctx, "aiService", "multi-agent generate failed: %s", err.Error())
		// 尝试从错误中提取有用信息
		return &domain.ChatResp{
			ChatType: domain.DefaultHandler,
			Data:     fmt.Sprintf("处理失败: %s", err.Error()),
		}, nil
	}

	// 6. 保存 AI 响应到会话历史
	if result != nil {
		l.sessionMemory.AddMessage(ctx, result)
	}

	// 7. 转换响应格式
	return l.convertToResp(result), nil
}

// convertToResp 将 Eino schema.Message 转换为 domain.ChatResp
// 支持结构化 JSON 响应和纯文本响应两种格式
func (l *chat) convertToResp(msg *schema.Message) *domain.ChatResp {
	if msg == nil {
		return &domain.ChatResp{
			ChatType: domain.DefaultHandler,
			Data:     "",
		}
	}

	content := msg.Content

	// 尝试解析为结构化响应格式: {"chatType": N, "data": ...}
	var res domain.ChatResp
	if err := json.Unmarshal([]byte(content), &res); err == nil {
		// 解析成功，返回结构化响应
		return &res
	}

	// 解析失败，返回默认处理器类型和原始内容
	return &domain.ChatResp{
		ChatType: domain.DefaultHandler,
		Data:     content,
	}
}

func (l *chat) basicService(ctx context.Context, req *domain.ChatReq) (resp *domain.ChatResp, err error) {
	// 历史遗留接口，ChatType > 0 的特定类型请求已全部迁移到 Multi-Agent
	// 返回提示信息引导用户使用新的通用聊天接口
	return &domain.ChatResp{
		ChatType: domain.DefaultHandler,
		Data:     "该请求类型已不再支持，请使用通用AI聊天接口",
	}, nil
}

// File 将上传的文件信息保存到会话记忆中，使AI能够记住用户上传的文件
func (l *chat) File(ctx context.Context, files []*domain.FileResp) (err error) {
	uid := token.GetUId(ctx)
	// 使用 Eino SessionMemory 的会话 ID 机制
	ctx = einoMemory.WithSessionID(ctx, uid)

	tlog.InfoCtx(ctx, "File", fmt.Sprintf("user_id=%s, files_count=%d", uid, len(files)))

	// 构建文件信息列表
	data := make([]*domain.ChatFile, 0, len(files))
	for _, file := range files {
		data = append(data, &domain.ChatFile{
			Path: file.File,
			Name: file.Filename,
			Time: time.Now(),
		})
	}

	// 将文件信息序列化为 JSON
	b, err := json.Marshal(data)
	if err != nil {
		return errors.Wrap(err, "序列化文件信息失败")
	}

	// 将文件上传信息作为用户消息保存到会话历史
	// 这样 AI 在后续对话中可以引用这些文件
	fileInfoMsg := fmt.Sprintf("用户上传了以下文件: %s", string(b))
	l.sessionMemory.AddUserMessage(ctx, fileInfoMsg)

	// 添加系统确认消息
	l.sessionMemory.AddAssistantMessage(ctx, "已收到您上传的文件，可以在后续对话中使用这些文件。")

	return nil
}
