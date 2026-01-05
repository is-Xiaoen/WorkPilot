// Package chunker 提供文本分块功能，用于将长文档拆分为适合索引的小块
package chunker

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Chunk 表示文档的一个分块
type Chunk struct {
	Text     string // 分块文本内容
	StartPos int    // 在原文中的起始位置（字节偏移）
	EndPos   int    // 在原文中的结束位置（字节偏移）
	Index    int    // 分块序号（从 0 开始）
}

// Chunker 分块器接口
type Chunker interface {
	// Chunk 将文本分割为多个块
	Chunk(text string) ([]Chunk, error)
}

// SentenceChunker 按句子/段落分块的实现（中文友好）
type SentenceChunker struct {
	MaxChunkSize int // 最大分块字符数（默认 500）
	Overlap      int // 重叠字符数（默认 50）
}

// DefaultSentenceChunker 创建默认配置的分块器
func DefaultSentenceChunker() *SentenceChunker {
	return &SentenceChunker{
		MaxChunkSize: 500,
		Overlap:      50,
	}
}

// NewSentenceChunker 创建自定义配置的分块器
func NewSentenceChunker(maxSize, overlap int) *SentenceChunker {
	if maxSize <= 0 {
		maxSize = 500
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= maxSize {
		overlap = maxSize / 10
	}
	return &SentenceChunker{
		MaxChunkSize: maxSize,
		Overlap:      overlap,
	}
}

// 中英文句子分隔符正则（包括中文句号、问号、感叹号，以及英文的对应符号）
var sentenceEndRegex = regexp.MustCompile(`[。！？.!?]+[\s]*`)

// 段落分隔符正则
var paragraphRegex = regexp.MustCompile(`\n\s*\n`)

// Chunk 将文本分割为多个块
func (c *SentenceChunker) Chunk(text string) ([]Chunk, error) {
	if text == "" {
		return nil, nil
	}

	// 规范化空白字符
	text = strings.TrimSpace(text)

	// 先按段落分割
	paragraphs := paragraphRegex.Split(text, -1)

	var chunks []Chunk
	var currentChunk strings.Builder
	var currentStart int
	chunkIndex := 0
	bytePos := 0

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		// 按句子分割段落
		sentences := splitSentences(para)

		for _, sentence := range sentences {
			sentence = strings.TrimSpace(sentence)
			if sentence == "" {
				continue
			}

			sentenceLen := utf8.RuneCountInString(sentence)
			currentLen := utf8.RuneCountInString(currentChunk.String())

			// 如果当前块加上这个句子超过最大长度，先保存当前块
			if currentLen+sentenceLen > c.MaxChunkSize && currentLen > 0 {
				chunkText := strings.TrimSpace(currentChunk.String())
				if chunkText != "" {
					chunks = append(chunks, Chunk{
						Text:     chunkText,
						StartPos: currentStart,
						EndPos:   bytePos,
						Index:    chunkIndex,
					})
					chunkIndex++

					// 添加重叠：保留最后一部分文本
					overlap := c.getOverlapText(chunkText)
					currentChunk.Reset()
					currentChunk.WriteString(overlap)
					if overlap != "" {
						currentStart = bytePos - len(overlap)
					} else {
						currentStart = bytePos
					}
				}
			}

			// 如果单个句子就超过最大长度，需要强制分割
			if sentenceLen > c.MaxChunkSize {
				// 先保存当前块
				if currentChunk.Len() > 0 {
					chunkText := strings.TrimSpace(currentChunk.String())
					if chunkText != "" {
						chunks = append(chunks, Chunk{
							Text:     chunkText,
							StartPos: currentStart,
							EndPos:   bytePos,
							Index:    chunkIndex,
						})
						chunkIndex++
					}
					currentChunk.Reset()
				}

				// 强制按字符数分割长句子
				subChunks := c.forceSplit(sentence, bytePos, chunkIndex)
				chunks = append(chunks, subChunks...)
				chunkIndex += len(subChunks)
				bytePos += len(sentence)
				currentStart = bytePos
				continue
			}

			// 正常添加句子到当前块
			if currentChunk.Len() > 0 {
				currentChunk.WriteString(" ")
			}
			currentChunk.WriteString(sentence)
			bytePos += len(sentence) + 1 // +1 for space or separator
		}
	}

	// 保存最后一个块
	if currentChunk.Len() > 0 {
		chunkText := strings.TrimSpace(currentChunk.String())
		if chunkText != "" {
			chunks = append(chunks, Chunk{
				Text:     chunkText,
				StartPos: currentStart,
				EndPos:   bytePos,
				Index:    chunkIndex,
			})
		}
	}

	return chunks, nil
}

// splitSentences 按句子分割文本
func splitSentences(text string) []string {
	// 使用正则找到所有句子结束位置
	indices := sentenceEndRegex.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return []string{text}
	}

	var sentences []string
	lastEnd := 0
	for _, idx := range indices {
		sentence := text[lastEnd:idx[1]]
		if strings.TrimSpace(sentence) != "" {
			sentences = append(sentences, sentence)
		}
		lastEnd = idx[1]
	}

	// 添加最后一部分（如果没有句号结尾）
	if lastEnd < len(text) {
		remaining := text[lastEnd:]
		if strings.TrimSpace(remaining) != "" {
			sentences = append(sentences, remaining)
		}
	}

	return sentences
}

// getOverlapText 获取重叠部分文本（取最后 Overlap 个字符）
func (c *SentenceChunker) getOverlapText(text string) string {
	if c.Overlap <= 0 {
		return ""
	}

	runes := []rune(text)
	if len(runes) <= c.Overlap {
		return text
	}

	return string(runes[len(runes)-c.Overlap:])
}

// forceSplit 强制按字符数分割长文本
func (c *SentenceChunker) forceSplit(text string, startBytePos int, startIndex int) []Chunk {
	var chunks []Chunk
	runes := []rune(text)
	runeLen := len(runes)

	for i := 0; i < runeLen; {
		end := i + c.MaxChunkSize
		if end > runeLen {
			end = runeLen
		}

		chunkText := string(runes[i:end])
		chunks = append(chunks, Chunk{
			Text:     chunkText,
			StartPos: startBytePos + len(string(runes[:i])),
			EndPos:   startBytePos + len(string(runes[:end])),
			Index:    startIndex + len(chunks),
		})

		// 下一个块从 (end - overlap) 开始
		i = end - c.Overlap
		if i <= 0 || end >= runeLen {
			break
		}
	}

	return chunks
}
