package logic

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/logic/chatinternal/toolx"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/jsonparser"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/segmentio/ksuid"
)

// Meeting 会议助手业务逻辑接口
type Meeting interface {
	// Upload 上传会议记录文件，返回文件ID和内容预览
	Upload(ctx context.Context, filename string, content []byte) (*domain.MeetingUploadResp, error)
	// Summary 生成会议纪要
	Summary(ctx context.Context, req *domain.MeetingSummaryReq) (*domain.MeetingSummaryResp, error)
	// ExtractTodos 提取会议待办
	ExtractTodos(ctx context.Context, req *domain.MeetingTodosReq) (*domain.MeetingTodosResp, error)
	// GetContent 根据文件ID获取内容
	GetContent(fileID string) (string, bool)
}

// meeting 会议助手业务逻辑实现
type meeting struct {
	svcCtx       *svc.ServiceContext
	pdfProcessor *toolx.PDFProcessor
	// 内存缓存：存储上传的会议内容，key 为 fileID
	contentCache sync.Map
}

// contentCacheItem 缓存项
type contentCacheItem struct {
	Content   string
	Filename  string
	CreatedAt time.Time
}

// NewMeeting 创建会议助手业务逻辑实例
func NewMeeting(svcCtx *svc.ServiceContext) Meeting {
	m := &meeting{
		svcCtx:       svcCtx,
		pdfProcessor: toolx.NewPDFProcessor(),
	}
	// 启动缓存清理协程（1小时清理一次过期内容）
	go m.cleanupCache()
	return m
}

// Upload 上传会议记录文件
func (m *meeting) Upload(ctx context.Context, filename string, content []byte) (*domain.MeetingUploadResp, error) {
	ext := strings.ToLower(filepath.Ext(filename))

	var textContent string
	var contentType string
	var err error

	switch ext {
	case ".txt", ".md":
		// 文本文件直接读取
		textContent = string(content)
		if ext == ".md" {
			contentType = "text/markdown"
		} else {
			contentType = "text/plain"
		}

	case ".pdf":
		// PDF 文件需要先保存再解析
		contentType = "application/pdf"
		textContent, err = m.extractPDFContent(content)
		if err != nil {
			return nil, fmt.Errorf("解析 PDF 文件失败: %w", err)
		}

	default:
		return nil, fmt.Errorf("不支持的文件格式: %s，支持 .txt, .md, .pdf", ext)
	}

	// 清理文本
	textContent = strings.TrimSpace(textContent)
	if len(textContent) == 0 {
		return nil, fmt.Errorf("文件内容为空")
	}

	// 生成唯一文件ID
	fileID := ksuid.New().String()

	// 存储到缓存
	m.contentCache.Store(fileID, &contentCacheItem{
		Content:   textContent,
		Filename:  filename,
		CreatedAt: time.Now(),
	})

	// 生成预览（前500字符）
	preview := textContent
	previewRunes := []rune(preview)
	if len(previewRunes) > 500 {
		preview = string(previewRunes[:500]) + "..."
	}

	return &domain.MeetingUploadResp{
		FileID:      fileID,
		Filename:    filename,
		ContentLen:  len([]rune(textContent)),
		Preview:     preview,
		ContentType: contentType,
	}, nil
}

// Summary 生成会议纪要
func (m *meeting) Summary(ctx context.Context, req *domain.MeetingSummaryReq) (*domain.MeetingSummaryResp, error) {
	// 获取会议内容
	content, err := m.resolveContent(req.Content, req.FileID)
	if err != nil {
		return nil, err
	}

	// 创建并调用 MeetingSummary 工具
	summaryTool := toolx.NewMeetingSummary(m.svcCtx)
	result, err := summaryTool.Call(ctx, content)
	if err != nil {
		return nil, fmt.Errorf("生成会议纪要失败: %w", err)
	}

	// 尝试解析结构化结果
	resp := m.parseSummaryResult(result)
	return resp, nil
}

// ExtractTodos 提取会议待办
func (m *meeting) ExtractTodos(ctx context.Context, req *domain.MeetingTodosReq) (*domain.MeetingTodosResp, error) {
	// 获取会议内容
	content, err := m.resolveContent(req.Content, req.FileID)
	if err != nil {
		return nil, err
	}

	// 创建并调用 MeetingTodoExtract 工具
	todoTool := toolx.NewMeetingTodoExtract(m.svcCtx)
	result, err := todoTool.Call(ctx, content)
	if err != nil {
		return nil, fmt.Errorf("提取会议待办失败: %w", err)
	}

	// 尝试解析结构化结果
	resp := m.parseTodosResult(result)
	return resp, nil
}

// GetContent 根据文件ID获取内容
func (m *meeting) GetContent(fileID string) (string, bool) {
	if item, ok := m.contentCache.Load(fileID); ok {
		return item.(*contentCacheItem).Content, true
	}
	return "", false
}

// resolveContent 解析内容：优先使用直接提供的 content，其次使用 fileID 引用的内容
func (m *meeting) resolveContent(content, fileID string) (string, error) {
	if content != "" {
		return content, nil
	}

	if fileID != "" {
		if cachedContent, ok := m.GetContent(fileID); ok {
			return cachedContent, nil
		}
		return "", fmt.Errorf("未找到文件 ID: %s，文件可能已过期，请重新上传", fileID)
	}

	return "", fmt.Errorf("请提供会议内容或文件 ID")
}

// extractPDFContent 提取 PDF 文件内容
func (m *meeting) extractPDFContent(content []byte) (string, error) {
	// 创建临时文件
	tmpFile, err := os.CreateTemp("", "meeting_*.pdf")
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath) // 清理临时文件

	// 写入内容
	if _, err := tmpFile.Write(content); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	tmpFile.Close()

	// 使用 PDF 处理器提取文本
	text, err := m.pdfProcessor.ExtractTextFromPDF(tmpPath)
	if err != nil {
		return "", err
	}

	return text, nil
}

// parseSummaryResult 解析会议纪要结果
func (m *meeting) parseSummaryResult(rawResult string) *domain.MeetingSummaryResp {
	resp := &domain.MeetingSummaryResp{
		Markdown: rawResult, // 保留原始 Markdown 结果
	}

	// 尝试从 Markdown 格式提取结构化数据
	// 这是一个简化的解析，实际工具已经返回了结构化的 Markdown
	lines := strings.Split(rawResult, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "## 会议主题") && i+1 < len(lines) {
			resp.Title = strings.TrimSpace(lines[i+1])
		} else if strings.HasPrefix(line, "**日期**:") {
			resp.Date = strings.TrimPrefix(line, "**日期**:")
			resp.Date = strings.TrimSpace(resp.Date)
		} else if strings.HasPrefix(line, "**时长**:") {
			resp.Duration = strings.TrimPrefix(line, "**时长**:")
			resp.Duration = strings.TrimSpace(resp.Duration)
		} else if strings.HasPrefix(line, "## 会议总结") && i+1 < len(lines) {
			resp.Summary = strings.TrimSpace(lines[i+1])
		}
	}

	// 提取列表项
	resp.Attendees = m.extractListItems(rawResult, "## 参会人员")
	resp.KeyPoints = m.extractNumberedList(rawResult, "## 讨论要点")
	resp.Decisions = m.extractNumberedList(rawResult, "## 决议事项")
	resp.ActionItems = m.extractNumberedList(rawResult, "## 待办事项")

	return resp
}

// parseTodosResult 解析会议待办结果
func (m *meeting) parseTodosResult(rawResult string) *domain.MeetingTodosResp {
	resp := &domain.MeetingTodosResp{
		Markdown:  rawResult,
		TodoItems: make([]*domain.MeetingTodoItem, 0),
	}

	// 尝试从原始结果中提取 JSON
	jsonStr := jsonparser.ExtractJSON(rawResult)
	if jsonStr != "" {
		var parsed struct {
			MeetingTitle string `json:"meeting_title"`
			TodoItems    []struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				Assignee    string `json:"assignee"`
				Deadline    string `json:"deadline"`
				Priority    string `json:"priority"`
				Context     string `json:"context"`
			} `json:"todo_items"`
			Notes string `json:"notes"`
		}

		if err := json.Unmarshal([]byte(jsonStr), &parsed); err == nil {
			resp.MeetingTitle = parsed.MeetingTitle
			resp.Notes = parsed.Notes

			for _, item := range parsed.TodoItems {
				resp.TodoItems = append(resp.TodoItems, &domain.MeetingTodoItem{
					Title:       item.Title,
					Description: item.Description,
					Assignee:    item.Assignee,
					Deadline:    item.Deadline,
					Priority:    item.Priority,
					Context:     item.Context,
				})
			}
			resp.TodoCount = len(resp.TodoItems)
		}
	}

	// 如果 JSON 解析失败，从 Markdown 解析标题
	if resp.MeetingTitle == "" {
		lines := strings.Split(rawResult, "\n")
		for _, line := range lines {
			if strings.HasPrefix(line, "**来源会议**:") {
				resp.MeetingTitle = strings.TrimPrefix(line, "**来源会议**:")
				resp.MeetingTitle = strings.TrimSpace(resp.MeetingTitle)
				break
			}
		}
	}

	return resp
}

// extractListItems 提取列表项（逗号分隔）
func (m *meeting) extractListItems(content, sectionHeader string) []string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), sectionHeader) && i+1 < len(lines) {
			itemLine := strings.TrimSpace(lines[i+1])
			if itemLine != "" && !strings.HasPrefix(itemLine, "#") {
				return strings.Split(itemLine, "、")
			}
		}
	}
	return nil
}

// extractNumberedList 提取编号列表
func (m *meeting) extractNumberedList(content, sectionHeader string) []string {
	var items []string
	lines := strings.Split(content, "\n")
	inSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, sectionHeader) {
			inSection = true
			continue
		}

		if inSection {
			// 遇到新的 section 标记，停止提取
			if strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "# ") {
				break
			}

			// 提取编号列表项
			if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' && trimmed[1] == '.' {
				item := strings.TrimSpace(trimmed[2:])
				if item != "" {
					items = append(items, item)
				}
			}
		}
	}

	return items
}

// cleanupCache 定期清理过期的缓存内容（24小时过期）
func (m *meeting) cleanupCache() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for range ticker.C {
		expireTime := time.Now().Add(-24 * time.Hour)
		m.contentCache.Range(func(key, value interface{}) bool {
			item := value.(*contentCacheItem)
			if item.CreatedAt.Before(expireTime) {
				m.contentCache.Delete(key)
			}
			return true
		})
	}
}
