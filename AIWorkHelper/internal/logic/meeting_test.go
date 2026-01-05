package logic

import (
	"AIWrokHelper/pkg/jsonparser"
	"context"
	"testing"
)

// TestMeetingUpload 测试会议文件上传功能
func TestMeetingUpload(t *testing.T) {
	// 创建 meeting 实例（不依赖 svc，直接测试核心逻辑）
	m := &meeting{}

	tests := []struct {
		name        string
		filename    string
		content     []byte
		wantErr     bool
		errContains string
	}{
		{
			name:     "上传 txt 文件成功",
			filename: "meeting.txt",
			content:  []byte("这是一个会议记录的内容，讨论了项目进度和下一步计划。"),
			wantErr:  false,
		},
		{
			name:     "上传 md 文件成功",
			filename: "meeting.md",
			content:  []byte("# 会议记录\n\n## 参会人员\n张三、李四"),
			wantErr:  false,
		},
		{
			name:        "不支持的文件格式",
			filename:    "meeting.doc",
			content:     []byte("content"),
			wantErr:     true,
			errContains: "不支持的文件格式",
		},
		{
			name:        "空文件内容",
			filename:    "empty.txt",
			content:     []byte("   "),
			wantErr:     true,
			errContains: "文件内容为空",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := m.Upload(context.Background(), tt.filename, tt.content)

			if tt.wantErr {
				if err == nil {
					t.Errorf("期望错误但没有返回错误")
					return
				}
				if tt.errContains != "" && !containsString(err.Error(), tt.errContains) {
					t.Errorf("错误信息不包含预期内容: got %v, want contains %v", err.Error(), tt.errContains)
				}
				return
			}

			if err != nil {
				t.Errorf("意外错误: %v", err)
				return
			}

			// 验证响应
			if resp.FileID == "" {
				t.Error("FileID 不应为空")
			}
			if resp.Filename != tt.filename {
				t.Errorf("Filename = %v, want %v", resp.Filename, tt.filename)
			}
			if resp.ContentLen <= 0 {
				t.Error("ContentLen 应大于 0")
			}
			if resp.Preview == "" {
				t.Error("Preview 不应为空")
			}
		})
	}
}

// TestMeetingContentCache 测试内容缓存功能
func TestMeetingContentCache(t *testing.T) {
	m := &meeting{}

	// 上传文件
	content := []byte("这是测试会议内容，包含一些讨论要点和决议事项。")
	resp, err := m.Upload(context.Background(), "test.txt", content)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}

	// 验证缓存
	cachedContent, ok := m.GetContent(resp.FileID)
	if !ok {
		t.Error("缓存中未找到内容")
	}
	if cachedContent != string(content) {
		t.Errorf("缓存内容不匹配: got %v, want %v", cachedContent, string(content))
	}

	// 测试不存在的 FileID
	_, ok = m.GetContent("non-existent-id")
	if ok {
		t.Error("不应该找到不存在的 FileID")
	}
}

// TestMeetingResolveContent 测试内容解析功能
func TestMeetingResolveContent(t *testing.T) {
	m := &meeting{}

	// 先上传一个文件
	testContent := "测试会议内容"
	resp, _ := m.Upload(context.Background(), "test.txt", []byte(testContent))

	tests := []struct {
		name        string
		content     string
		fileID      string
		wantContent string
		wantErr     bool
	}{
		{
			name:        "直接提供内容",
			content:     "直接内容",
			fileID:      "",
			wantContent: "直接内容",
			wantErr:     false,
		},
		{
			name:        "通过 FileID 获取",
			content:     "",
			fileID:      resp.FileID,
			wantContent: testContent,
			wantErr:     false,
		},
		{
			name:        "优先使用直接内容",
			content:     "优先内容",
			fileID:      resp.FileID,
			wantContent: "优先内容",
			wantErr:     false,
		},
		{
			name:    "都不提供应报错",
			content: "",
			fileID:  "",
			wantErr: true,
		},
		{
			name:    "无效 FileID",
			content: "",
			fileID:  "invalid-id",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content, err := m.resolveContent(tt.content, tt.fileID)

			if tt.wantErr {
				if err == nil {
					t.Error("期望错误但没有返回")
				}
				return
			}

			if err != nil {
				t.Errorf("意外错误: %v", err)
				return
			}

			if content != tt.wantContent {
				t.Errorf("内容不匹配: got %v, want %v", content, tt.wantContent)
			}
		})
	}
}

// TestMeetingParseSummaryResult 测试会议纪要解析
func TestMeetingParseSummaryResult(t *testing.T) {
	m := &meeting{}

	markdown := `# 会议纪要

## 会议主题
产品规划讨论会

**日期**: 2024-01-15
**时长**: 2小时

## 参会人员
张三、李四、王五

## 讨论要点
1. 第一个讨论要点
2. 第二个讨论要点

## 决议事项
1. 决议一
2. 决议二

## 待办事项
1. 完成文档
2. 代码评审

## 会议总结
这是会议总结内容。`

	resp := m.parseSummaryResult(markdown)

	if resp.Markdown == "" {
		t.Error("Markdown 不应为空")
	}
	if resp.Title != "产品规划讨论会" {
		t.Errorf("Title = %v, want 产品规划讨论会", resp.Title)
	}
	if resp.Date != "2024-01-15" {
		t.Errorf("Date = %v, want 2024-01-15", resp.Date)
	}
	if resp.Duration != "2小时" {
		t.Errorf("Duration = %v, want 2小时", resp.Duration)
	}
	if len(resp.Attendees) != 3 {
		t.Errorf("Attendees count = %v, want 3", len(resp.Attendees))
	}
	if len(resp.KeyPoints) != 2 {
		t.Errorf("KeyPoints count = %v, want 2", len(resp.KeyPoints))
	}
	if len(resp.Decisions) != 2 {
		t.Errorf("Decisions count = %v, want 2", len(resp.Decisions))
	}
	if len(resp.ActionItems) != 2 {
		t.Errorf("ActionItems count = %v, want 2", len(resp.ActionItems))
	}
}

// TestMeetingParseTodosResult 测试待办提取解析
func TestMeetingParseTodosResult(t *testing.T) {
	m := &meeting{}

	// 测试 JSON 格式解析
	jsonResult := `以下是提取的待办事项：

` + "```json" + `
{
  "meeting_title": "产品评审会",
  "todo_items": [
    {
      "title": "完成设计稿",
      "description": "UI设计稿需要完善",
      "assignee": "张三",
      "deadline": "下周五",
      "priority": "high",
      "context": "产品上线前需要"
    },
    {
      "title": "代码优化",
      "description": "性能优化",
      "assignee": "李四",
      "deadline": "本周",
      "priority": "medium",
      "context": "提升用户体验"
    }
  ],
  "notes": "共2个待办"
}
` + "```"

	resp := m.parseTodosResult(jsonResult)

	if resp.MeetingTitle != "产品评审会" {
		t.Errorf("MeetingTitle = %v, want 产品评审会", resp.MeetingTitle)
	}
	if resp.TodoCount != 2 {
		t.Errorf("TodoCount = %v, want 2", resp.TodoCount)
	}
	if len(resp.TodoItems) != 2 {
		t.Errorf("TodoItems count = %v, want 2", len(resp.TodoItems))
	}
	if resp.TodoItems[0].Title != "完成设计稿" {
		t.Errorf("First todo title = %v, want 完成设计稿", resp.TodoItems[0].Title)
	}
	if resp.TodoItems[0].Priority != "high" {
		t.Errorf("First todo priority = %v, want high", resp.TodoItems[0].Priority)
	}
}

// TestExtractJSON 测试 JSON 提取
func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantJSON  bool // 期望提取到有效 JSON（以 { 开头）
		wantValue string
	}{
		{
			name:      "JSON 代码块",
			input:     "一些文本\n```json\n{\"key\": \"value\"}\n```\n后面的文本",
			wantJSON:  true,
			wantValue: "{\"key\": \"value\"}",
		},
		{
			name:      "普通代码块",
			input:     "```\n{\"key\": \"value\"}\n```",
			wantJSON:  true,
			wantValue: "{\"key\": \"value\"}",
		},
		{
			name:      "裸 JSON",
			input:     "前缀 {\"key\": \"value\"} 后缀",
			wantJSON:  true,
			wantValue: "{\"key\": \"value\"}",
		},
		{
			name:     "无 JSON",
			input:    "这是普通文本，没有 JSON",
			wantJSON: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := jsonparser.ExtractJSON(tt.input)
			hasJSON := len(result) > 0 && result[0] == '{'

			if tt.wantJSON && !hasJSON {
				t.Errorf("期望提取到 JSON 但结果为: %v", result)
			}
			if !tt.wantJSON && hasJSON {
				t.Errorf("不期望提取到 JSON 但得到: %v", result)
			}
			if tt.wantJSON && tt.wantValue != "" && result != tt.wantValue {
				t.Errorf("JSON 值不匹配: got %q, want %q", result, tt.wantValue)
			}
		})
	}
}

// containsString 检查字符串是否包含子串
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
