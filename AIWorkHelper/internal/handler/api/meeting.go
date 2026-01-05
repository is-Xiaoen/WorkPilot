package api

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/logic"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/httpx"
)

// Meeting 处理会议助手相关的 HTTP 请求
type Meeting struct {
	svcCtx  *svc.ServiceContext
	meeting logic.Meeting
}

// NewMeeting 创建会议助手处理器实例
func NewMeeting(svcCtx *svc.ServiceContext, meeting logic.Meeting) *Meeting {
	return &Meeting{
		svcCtx:  svcCtx,
		meeting: meeting,
	}
}

// InitRegister 注册会议助手相关的路由
func (h *Meeting) InitRegister(engine *gin.Engine) {
	g := engine.Group("v1/meeting", h.svcCtx.Jwt.Handler)
	g.POST("/upload", h.Upload)   // 上传会议记录文件
	g.POST("/summary", h.Summary) // 生成会议纪要
	g.POST("/todos", h.Todos)     // 提取会议待办
}

// Upload 处理会议记录文件上传
// @Summary 上传会议记录文件
// @Description 支持 .txt, .md, .pdf 格式的会议记录文件上传
// @Tags 会议助手
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "会议记录文件"
// @Success 200 {object} domain.MeetingUploadResp
// @Router /v1/meeting/upload [post]
func (h *Meeting) Upload(ctx *gin.Context) {
	file, header, err := ctx.Request.FormFile("file")
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}
	defer file.Close()

	// 验证文件类型
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".txt" && ext != ".md" && ext != ".pdf" {
		httpx.FailWithErr(ctx, errors.New("不支持的文件格式，请上传 .txt, .md 或 .pdf 文件"))
		return
	}

	// 读取文件内容
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, file); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	// 调用业务逻辑
	resp, err := h.meeting.Upload(ctx.Request.Context(), header.Filename, buf.Bytes())
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// Summary 生成会议纪要
// @Summary 生成会议纪要
// @Description 分析会议记录内容，生成结构化的会议纪要
// @Tags 会议助手
// @Accept json
// @Produce json
// @Param request body domain.MeetingSummaryReq true "会议内容或文件ID"
// @Success 200 {object} domain.MeetingSummaryResp
// @Router /v1/meeting/summary [post]
func (h *Meeting) Summary(ctx *gin.Context) {
	var req domain.MeetingSummaryReq
	if err := httpx.BindAndValidate(ctx, &req); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	// 验证请求：至少需要 content 或 fileId 之一
	if req.Content == "" && req.FileID == "" {
		httpx.FailWithErr(ctx, errors.New("请提供会议内容(content)或文件ID(fileId)"))
		return
	}

	resp, err := h.meeting.Summary(ctx.Request.Context(), &req)
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// Todos 提取会议待办
// @Summary 提取会议待办
// @Description 从会议记录中提取待办事项，识别责任人和截止时间
// @Tags 会议助手
// @Accept json
// @Produce json
// @Param request body domain.MeetingTodosReq true "会议内容或文件ID"
// @Success 200 {object} domain.MeetingTodosResp
// @Router /v1/meeting/todos [post]
func (h *Meeting) Todos(ctx *gin.Context) {
	var req domain.MeetingTodosReq
	if err := httpx.BindAndValidate(ctx, &req); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	// 验证请求：至少需要 content 或 fileId 之一
	if req.Content == "" && req.FileID == "" {
		httpx.FailWithErr(ctx, errors.New("请提供会议内容(content)或文件ID(fileId)"))
		return
	}

	resp, err := h.meeting.ExtractTodos(ctx.Request.Context(), &req)
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}
