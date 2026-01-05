package toolx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/ledongthuc/pdf"
)

// Document 表示一个文档块，用于 RAG 场景
type Document struct {
	PageContent string         // 文档文本内容
	Metadata    map[string]any // 元数据（来源、页码等）
}

// PDFProcessor 提供改进的PDF文本提取功能
// 支持两种提取方式：
// 1. pdftotext 命令行工具（推荐，对中文支持好）
// 2. ledongthuc/pdf 纯 Go 库（备用）
type PDFProcessor struct {
	pdftotext string // pdftotext 可执行文件路径，空表示不可用
}

// NewPDFProcessor 创建新的PDF处理器
func NewPDFProcessor() *PDFProcessor {
	p := &PDFProcessor{}
	// 检测 pdftotext 是否可用
	if path, err := exec.LookPath("pdftotext"); err == nil {
		p.pdftotext = path
		fmt.Printf("[INFO] PDF处理器: 使用 pdftotext (%s)\n", path)
	} else {
		fmt.Printf("[WARN] PDF处理器: pdftotext 不可用，将使用内置解析器（对中文支持有限）\n")
	}
	return p
}

// ExtractTextFromPDF 从PDF文件中提取文本
// 优先使用 pdftotext，失败则回退到内置解析器
func (p *PDFProcessor) ExtractTextFromPDF(filePath string) (string, error) {
	// 验证文件存在
	if _, err := os.Stat(filePath); err != nil {
		return "", fmt.Errorf("文件不存在: %v", err)
	}

	var text string
	var err error

	// 优先使用 pdftotext
	if p.pdftotext != "" {
		text, err = p.extractWithPdftotext(filePath)
		if err == nil && len(strings.TrimSpace(text)) > 0 {
			fmt.Printf("[INFO] pdftotext 提取成功，文本长度: %d 字符\n", len(text))
			return p.cleanText(text), nil
		}
		fmt.Printf("[WARN] pdftotext 提取失败或为空: %v，尝试内置解析器\n", err)
	}

	// 回退到内置解析器
	text, err = p.extractWithBuiltin(filePath)
	if err != nil {
		return "", err
	}

	return p.cleanText(text), nil
}

// extractWithPdftotext 使用 pdftotext 命令行工具提取文本
// pdftotext 是 poppler-utils 的一部分，对中文 PDF 支持很好
func (p *PDFProcessor) extractWithPdftotext(filePath string) (string, error) {
	// pdftotext 参数说明：
	// -enc UTF-8: 输出编码为 UTF-8
	// -layout: 保持原始布局（对表格有帮助）
	// -nopgbrk: 不插入分页符
	// -: 输出到 stdout
	cmd := exec.Command(p.pdftotext, "-enc", "UTF-8", "-nopgbrk", filePath, "-")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext 执行失败: %v, stderr: %s", err, stderr.String())
	}

	return stdout.String(), nil
}

// extractWithBuiltin 使用内置的 ledongthuc/pdf 库提取文本
func (p *PDFProcessor) extractWithBuiltin(filePath string) (string, error) {
	f, reader, err := pdf.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("无法打开PDF文件: %v", err)
	}
	defer f.Close()

	totalPages := reader.NumPage()
	if totalPages == 0 {
		return "", fmt.Errorf("PDF文件没有页面")
	}

	// 尝试 GetPlainText
	plainTextReader, err := reader.GetPlainText()
	if err == nil {
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, plainTextReader); err == nil {
			text := buf.String()
			if len(strings.TrimSpace(text)) > 0 {
				fmt.Printf("[INFO] 内置解析器(GetPlainText)成功，页数: %d，长度: %d\n", totalPages, len(text))
				return text, nil
			}
		}
	}

	// 回退到逐页提取
	return p.extractTextByPage(reader, totalPages)
}

// extractTextByPage 逐页提取文本（备用方法）
func (p *PDFProcessor) extractTextByPage(reader *pdf.Reader, totalPages int) (string, error) {
	var buf bytes.Buffer

	for pageNum := 1; pageNum <= totalPages; pageNum++ {
		page := reader.Page(pageNum)
		if page.V.IsNull() {
			continue
		}

		rows, err := page.GetTextByRow()
		if err != nil {
			fmt.Printf("[WARN] 无法提取第 %d 页: %v\n", pageNum, err)
			continue
		}

		for _, row := range rows {
			for _, word := range row.Content {
				buf.WriteString(word.S)
			}
			buf.WriteString("\n")
		}
		buf.WriteString("\n")
	}

	text := buf.String()
	if len(strings.TrimSpace(text)) == 0 {
		return "", fmt.Errorf("PDF文件中没有提取到有效文本内容")
	}

	fmt.Printf("[INFO] 内置解析器(逐页)成功，页数: %d，长度: %d\n", totalPages, len(text))
	return text, nil
}

// ValidateTextQuality 验证提取文本的质量
// 检测是否为乱码（二进制垃圾数据）
func (p *PDFProcessor) ValidateTextQuality(text string) (bool, string) {
	if len(text) == 0 {
		return false, "提取的文本为空"
	}

	runes := []rune(text)
	totalChars := len(runes)
	if totalChars < 10 {
		return false, "提取的文本过短"
	}

	var validChars int
	var controlChars int

	for _, r := range runes {
		switch {
		// 中文字符（CJK 统一表意文字）
		case r >= 0x4E00 && r <= 0x9FFF:
			validChars++
		// CJK 扩展区
		case r >= 0x3400 && r <= 0x4DBF:
			validChars++
		// 中文标点
		case r >= 0x3000 && r <= 0x303F:
			validChars++
		// 全角字符
		case r >= 0xFF00 && r <= 0xFFEF:
			validChars++
		// ASCII 可打印字符
		case r >= 0x20 && r <= 0x7E:
			validChars++
		// 常见空白字符
		case r == '\n' || r == '\r' || r == '\t':
			validChars++
		// 拉丁扩展字符（学术论文常见）
		case r >= 0x00A0 && r <= 0x00FF:
			validChars++
		case r >= 0x0100 && r <= 0x017F:
			validChars++
		// 希腊字母（数学公式）
		case r >= 0x0370 && r <= 0x03FF:
			validChars++
		// 数学符号
		case r >= 0x2200 && r <= 0x22FF:
			validChars++
		// 控制字符和私用区（乱码特征）
		case r < 0x20 && r != '\n' && r != '\r' && r != '\t':
			controlChars++
		case r >= 0xE000 && r <= 0xF8FF:
			controlChars++
		case r >= 0xFFF0 && r <= 0xFFFF:
			controlChars++
		}
	}

	validRatio := float64(validChars) / float64(totalChars)
	controlRatio := float64(controlChars) / float64(totalChars)

	// 放宽阈值：控制字符超过 25% 或有效字符低于 40% 才认为是乱码
	if controlRatio > 0.25 {
		return false, fmt.Sprintf("检测到大量控制字符(%.1f%%)，PDF 可能是扫描件或使用了不支持的字体编码", controlRatio*100)
	}
	if validRatio < 0.4 {
		return false, fmt.Sprintf("有效文本比例过低(%.1f%%)，无法正确解析 PDF 内容", validRatio*100)
	}

	return true, ""
}

// cleanText 清理提取的文本
func (p *PDFProcessor) cleanText(text string) string {
	text = strings.TrimSpace(text)

	// 智能合并空行
	lines := strings.Split(text, "\n")
	var cleanedLines []string
	prevEmpty := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if !prevEmpty {
				cleanedLines = append(cleanedLines, "")
				prevEmpty = true
			}
		} else {
			cleanedLines = append(cleanedLines, line)
			prevEmpty = false
		}
	}

	return strings.Join(cleanedLines, "\n")
}

// LoadAndSplitPDF 加载PDF并分割成文档块
func (p *PDFProcessor) LoadAndSplitPDF(_ context.Context, filePath string, chunkSize int, chunkOverlap int) ([]Document, error) {
	text, err := p.ExtractTextFromPDF(filePath)
	if err != nil {
		return nil, err
	}

	chunks := p.splitText(text, chunkSize, chunkOverlap)

	documents := make([]Document, len(chunks))
	for i, chunk := range chunks {
		documents[i] = Document{
			PageContent: chunk,
			Metadata: map[string]any{
				"source": filePath,
				"chunk":  i + 1,
			},
		}
	}

	fmt.Printf("[INFO] PDF分割完成，共生成 %d 个文档块\n", len(documents))
	return documents, nil
}

// splitText 将文本分割成指定大小的块
func (p *PDFProcessor) splitText(text string, chunkSize int, chunkOverlap int) []string {
	if chunkSize <= 0 {
		chunkSize = 1000
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}

	var chunks []string
	textRunes := []rune(text)
	textLen := len(textRunes)

	start := 0
	for start < textLen {
		end := start + chunkSize
		if end > textLen {
			end = textLen
		}

		chunk := string(textRunes[start:end])
		chunk = strings.TrimSpace(chunk)

		if len(chunk) > 0 {
			chunks = append(chunks, chunk)
		}

		if end >= textLen {
			break
		}

		start = end - chunkOverlap
		if start < 0 {
			start = 0
		}
	}

	return chunks
}
