package jsonparser

import "strings"

// ExtractJSON 从 LLM 响应中提取 JSON 内容
// 支持以下格式：
// 1. 纯 JSON 字符串（以 { 开头，以 } 结尾）
// 2. ```json ... ``` Markdown 代码块
// 3. ``` ... ``` 普通代码块
// 4. 混合文本中的 JSON（查找 { 和 } 边界）
//
// 如果无法找到有效的 JSON，返回原始内容
func ExtractJSON(content string) string {
	content = strings.TrimSpace(content)

	// 1. 已经是纯 JSON
	if strings.HasPrefix(content, "{") && strings.HasSuffix(content, "}") {
		return content
	}

	// 2. ```json 代码块
	if idx := strings.Index(content, "```json"); idx != -1 {
		start := idx + 7
		if end := strings.Index(content[start:], "```"); end > 0 {
			return strings.TrimSpace(content[start : start+end])
		}
	}

	// 3. ``` 代码块（可能带语言标识符）
	if idx := strings.Index(content, "```"); idx != -1 {
		start := idx + 3
		// 跳过可能的语言标识符行
		if newline := strings.Index(content[start:], "\n"); newline >= 0 {
			start += newline + 1
		}
		if end := strings.Index(content[start:], "```"); end > 0 {
			return strings.TrimSpace(content[start : start+end])
		}
	}

	// 4. 查找 JSON 对象边界
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start != -1 && end > start {
		return content[start : end+1]
	}

	// 找不到 JSON，返回原始内容
	return content
}
