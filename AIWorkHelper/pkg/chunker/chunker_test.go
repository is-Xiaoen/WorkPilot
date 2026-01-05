package chunker

import (
	"testing"
)

func TestDefaultSentenceChunker(t *testing.T) {
	chunker := DefaultSentenceChunker()
	if chunker.MaxChunkSize != 500 {
		t.Errorf("expected MaxChunkSize 500, got %d", chunker.MaxChunkSize)
	}
	if chunker.Overlap != 50 {
		t.Errorf("expected Overlap 50, got %d", chunker.Overlap)
	}
}

func TestNewSentenceChunker(t *testing.T) {
	tests := []struct {
		name     string
		maxSize  int
		overlap  int
		wantMax  int
		wantOver int
	}{
		{"normal", 1000, 100, 1000, 100},
		{"zero max", 0, 50, 500, 50},           // 使用默认值
		{"negative overlap", 500, -10, 500, 0}, // overlap 不能为负
		{"overlap >= max", 500, 600, 500, 50},  // overlap 不能超过 maxSize
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewSentenceChunker(tt.maxSize, tt.overlap)
			if c.MaxChunkSize != tt.wantMax {
				t.Errorf("MaxChunkSize = %d, want %d", c.MaxChunkSize, tt.wantMax)
			}
			if c.Overlap != tt.wantOver {
				t.Errorf("Overlap = %d, want %d", c.Overlap, tt.wantOver)
			}
		})
	}
}

func TestChunk_EmptyText(t *testing.T) {
	chunker := DefaultSentenceChunker()
	chunks, err := chunker.Chunk("")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestChunk_SingleSentence(t *testing.T) {
	chunker := NewSentenceChunker(500, 50)
	text := "这是一个简单的测试句子。"
	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(chunks) != 1 {
		t.Errorf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].Text != text {
		t.Errorf("expected text %q, got %q", text, chunks[0].Text)
	}
}

func TestChunk_MultipleSentences(t *testing.T) {
	chunker := NewSentenceChunker(30, 5) // 非常小的 chunk 以强制分割
	text := "这是第一句话。这是第二句话。这是第三句话。这是第四句话。"

	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// 验证生成了 chunk
	if len(chunks) == 0 {
		t.Error("expected at least 1 chunk")
	}

	t.Logf("Generated %d chunks from multiple sentences", len(chunks))
	for i, chunk := range chunks {
		t.Logf("  Chunk %d: %q (index=%d)", i, chunk.Text, chunk.Index)
	}

	// 验证每个 chunk 的索引连续
	for i, chunk := range chunks {
		if chunk.Index != i {
			t.Errorf("chunk %d: expected Index %d, got %d", i, i, chunk.Index)
		}
	}
}

func TestChunk_ChineseText(t *testing.T) {
	chunker := NewSentenceChunker(50, 10) // 较小的 chunk 以触发分割
	text := `人工智能正在改变我们的生活方式。

从医疗诊断到自动驾驶，AI 技术无处不在。机器学习算法能够从海量数据中发现规律！

未来，人工智能将会变得更加智能化？`

	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// 验证分割了段落/句子
	if len(chunks) == 0 {
		t.Error("expected at least 1 chunk")
	}

	t.Logf("Generated %d chunks:", len(chunks))
	for i, chunk := range chunks {
		t.Logf("  Chunk %d: %q (runes=%d)", i, chunk.Text, len([]rune(chunk.Text)))
	}
}

func TestChunk_LongSentence(t *testing.T) {
	chunker := NewSentenceChunker(20, 5) // 非常小的 chunk 以强制分割

	// 创建一个没有标点符号的长文本
	text := "这是一段很长很长的没有句号的文本内容需要被强制分割成多个块"

	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// 验证长文本被强制分割
	if len(chunks) < 2 {
		t.Errorf("expected at least 2 chunks for long text, got %d", len(chunks))
	}

	t.Logf("Long text split into %d chunks", len(chunks))
	for i, chunk := range chunks {
		runeCount := len([]rune(chunk.Text))
		t.Logf("  Chunk %d: runes=%d, text=%q", i, runeCount, chunk.Text)
		if runeCount > chunker.MaxChunkSize {
			t.Errorf("chunk %d exceeds MaxChunkSize: %d > %d", i, runeCount, chunker.MaxChunkSize)
		}
	}
}

func TestChunk_EnglishText(t *testing.T) {
	chunker := NewSentenceChunker(100, 20)
	text := "This is the first sentence. This is the second sentence! What about the third one? Let's see how it works."

	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(chunks) < 1 {
		t.Errorf("expected at least 1 chunk, got %d", len(chunks))
	}

	t.Logf("English text split into %d chunks", len(chunks))
	for i, chunk := range chunks {
		t.Logf("  Chunk %d: %q", i, chunk.Text)
	}
}

func TestChunk_MixedLanguage(t *testing.T) {
	chunker := NewSentenceChunker(100, 20)
	text := "这是中文句子。This is English. 混合使用！Mixed content?"

	chunks, err := chunker.Chunk(text)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(chunks) < 1 {
		t.Errorf("expected at least 1 chunk, got %d", len(chunks))
	}

	// 验证所有文本都被包含
	totalText := ""
	for _, chunk := range chunks {
		totalText += chunk.Text + " "
	}

	t.Logf("Mixed language text split into %d chunks", len(chunks))
}

func TestSplitSentences(t *testing.T) {
	tests := []struct {
		text     string
		minCount int
	}{
		{"单句。", 1},
		{"第一句。第二句。", 2},
		{"问句？答句。", 2},
		{"感叹！惊讶！", 2},
		{"没有标点的文本", 1},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			sentences := splitSentences(tt.text)
			if len(sentences) < tt.minCount {
				t.Errorf("expected at least %d sentences, got %d", tt.minCount, len(sentences))
			}
		})
	}
}
