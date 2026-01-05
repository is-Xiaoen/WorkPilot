package toolx

import (
	"testing"
)

func TestValidateTextQuality(t *testing.T) {
	// 使用空的 pdftotext 路径创建处理器，避免依赖外部命令
	p := &PDFProcessor{}

	tests := []struct {
		name      string
		text      string
		wantValid bool
	}{
		{
			name:      "valid Chinese text",
			text:      "这是一份有效的中文文档，包含正常的文字内容。公司请假制度如下：员工需提前申请。",
			wantValid: true,
		},
		{
			name:      "valid mixed text",
			text:      "公司离职程序 Resignation Process：1. 提前30天提交申请 2. 工作交接 3. 财务结算",
			wantValid: true,
		},
		{
			name:      "valid English academic",
			text:      "Abstract: This paper presents a novel approach to natural language processing using transformer architectures. The experimental results demonstrate significant improvements over baseline methods.",
			wantValid: true,
		},
		{
			name:      "empty text",
			text:      "",
			wantValid: false,
		},
		{
			name:      "too short",
			text:      "短",
			wantValid: false,
		},
		{
			name:      "severe binary garbage",
			text:      "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x00\x01\x02\x03\x04\x05\x06\x07\x08\x00\x01\x02\x03\x04\x05\x06\x07\x08",
			wantValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			valid, reason := p.ValidateTextQuality(tt.text)
			if valid != tt.wantValid {
				t.Errorf("ValidateTextQuality() = %v, want %v, reason: %s", valid, tt.wantValid, reason)
			}
			if !valid {
				t.Logf("Rejected: %s", reason)
			}
		})
	}
}

func TestNewPDFProcessor(t *testing.T) {
	p := NewPDFProcessor()
	if p == nil {
		t.Fatal("NewPDFProcessor returned nil")
	}
	// pdftotext 路径可能有也可能没有，取决于系统环境
	t.Logf("pdftotext path: %q", p.pdftotext)
}
