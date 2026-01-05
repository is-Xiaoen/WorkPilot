package api

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/logic"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/httpx"
	"AIWrokHelper/pkg/token"
)

// Knowledge 处理知识库相关的 HTTP 请求
type Knowledge struct {
	svcCtx    *svc.ServiceContext
	knowledge logic.Knowledge
}

// NewKnowledge 创建知识库处理器实例
func NewKnowledge(svcCtx *svc.ServiceContext, knowledge logic.Knowledge) *Knowledge {
	return &Knowledge{
		svcCtx:    svcCtx,
		knowledge: knowledge,
	}
}

// InitRegister 注册知识库相关的路由
func (h *Knowledge) InitRegister(engine *gin.Engine) {
	g := engine.Group("v1/knowledge", h.svcCtx.Jwt.Handler)
	g.POST("/upload", h.Upload)              // 上传文件
	g.GET("/files", h.List)                  // 获取文件列表
	g.DELETE("/files/:id", h.Delete)         // 删除文件
	g.POST("/files/:id/reindex", h.Reindex)  // 重新索引
	g.GET("/health", h.Health)               // 健康检查
}

// Upload 处理知识库文件上传
// @Summary 上传知识库文件
// @Description 支持 .txt, .md, .pdf 格式的文件上传，会自动触发索引
// @Tags 知识库
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "知识库文件"
// @Success 200 {object} domain.KnowledgeUploadResp
// @Router /v1/knowledge/upload [post]
func (h *Knowledge) Upload(ctx *gin.Context) {
	file, header, err := ctx.Request.FormFile("file")
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}
	defer file.Close()

	// 验证文件类型
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".txt" && ext != ".md" && ext != ".pdf" {
		httpx.FailWithErr(ctx, &errUnsupportedFormat{})
		return
	}

	// 读取文件内容
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, file); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	// 获取当前用户 ID
	uid := token.GetUId(ctx.Request.Context())

	// 调用业务逻辑
	resp, err := h.knowledge.Upload(ctx.Request.Context(), header.Filename, buf.Bytes(), uid)
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// List 获取知识库文件列表
// @Summary 获取知识库文件列表
// @Description 分页获取知识库中的文件列表，包含索引状态
// @Tags 知识库
// @Accept json
// @Produce json
// @Param page query int false "页码（从1开始）" default(1)
// @Param count query int false "每页数量" default(20)
// @Success 200 {object} domain.KnowledgeListResp
// @Router /v1/knowledge/files [get]
func (h *Knowledge) List(ctx *gin.Context) {
	var req domain.KnowledgeListReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	// 获取当前用户 ID（用于过滤自己上传的文件）
	uid := token.GetUId(ctx.Request.Context())

	resp, err := h.knowledge.List(ctx.Request.Context(), &req, uid)
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// Delete 删除知识库文件
// @Summary 删除知识库文件
// @Description 删除指定文件及其所有索引
// @Tags 知识库
// @Produce json
// @Param id path string true "文件ID"
// @Success 200 {object} httpx.Response
// @Router /v1/knowledge/files/{id} [delete]
func (h *Knowledge) Delete(ctx *gin.Context) {
	id := ctx.Param("id")
	if id == "" {
		httpx.FailWithErr(ctx, &errMissingID{})
		return
	}

	if err := h.knowledge.Delete(ctx.Request.Context(), id); err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.Ok(ctx)
}

// Reindex 重新索引文件
// @Summary 重新索引文件
// @Description 从 MongoDB 重新构建文件的所有索引
// @Tags 知识库
// @Produce json
// @Param id path string true "文件ID"
// @Success 200 {object} domain.KnowledgeReindexResp
// @Router /v1/knowledge/files/{id}/reindex [post]
func (h *Knowledge) Reindex(ctx *gin.Context) {
	id := ctx.Param("id")
	if id == "" {
		httpx.FailWithErr(ctx, &errMissingID{})
		return
	}

	resp, err := h.knowledge.Reindex(ctx.Request.Context(), id)
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// Health 健康检查
// @Summary 知识库健康检查
// @Description 检查所有索引适配器的健康状态
// @Tags 知识库
// @Produce json
// @Success 200 {object} domain.KnowledgeHealthResp
// @Router /v1/knowledge/health [get]
func (h *Knowledge) Health(ctx *gin.Context) {
	resp, err := h.knowledge.Health(ctx.Request.Context())
	if err != nil {
		httpx.FailWithErr(ctx, err)
		return
	}

	httpx.OkWithData(ctx, resp)
}

// errUnsupportedFormat 不支持的文件格式错误
type errUnsupportedFormat struct{}

func (e *errUnsupportedFormat) Error() string {
	return "不支持的文件格式，请上传 .txt, .md 或 .pdf 文件"
}

// errMissingID 缺少文件ID错误
type errMissingID struct{}

func (e *errMissingID) Error() string {
	return "缺少文件ID"
}
