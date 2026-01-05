"""
GraphRAG Service - 基于 LightRAG 的知识图谱增强检索服务

提供 REST API 接口供 Go 后端调用，实现：
1. 文档索引 - 构建知识图谱
2. 混合查询 - 结合图谱和向量检索
3. 实体管理 - 查询和删除实体
"""

import os
import asyncio
from contextlib import asynccontextmanager
from typing import Optional, List
from enum import Enum
from pathlib import Path

# 加载 .env 文件到 os.environ（LightRAG 依赖 os.environ 读取 API key）
from dotenv import load_dotenv
load_dotenv(Path(__file__).parent / ".env")

from fastapi import FastAPI, HTTPException, BackgroundTasks
from pydantic import BaseModel, Field
import uvicorn

from config import settings
from lightrag_wrapper import LightRAGWrapper


# ============== 数据模型 ==============

class QueryMode(str, Enum):
    """查询模式"""
    NAIVE = "naive"      # 朴素模式 - 仅使用原始内容
    LOCAL = "local"      # 本地模式 - 使用局部图结构
    GLOBAL = "global"    # 全局模式 - 使用全局图结构
    HYBRID = "hybrid"    # 混合模式 - 结合局部和全局


class InsertRequest(BaseModel):
    """文档插入请求"""
    content: str = Field(..., description="文档内容")
    doc_id: Optional[str] = Field(None, description="文档ID，用于追踪")
    metadata: Optional[dict] = Field(None, description="文档元数据")


class InsertResponse(BaseModel):
    """文档插入响应"""
    success: bool
    doc_id: Optional[str] = None
    message: str = ""
    entities_count: int = 0
    relations_count: int = 0


class QueryRequest(BaseModel):
    """查询请求"""
    query: str = Field(..., description="查询问题")
    mode: QueryMode = Field(QueryMode.HYBRID, description="查询模式")
    top_k: int = Field(10, ge=1, le=100, description="返回结果数量")
    include_entities: bool = Field(True, description="是否返回相关实体")
    include_relations: bool = Field(True, description="是否返回相关关系")


class EntityInfo(BaseModel):
    """实体信息"""
    name: str
    type: str
    description: str = ""
    source_doc: Optional[str] = None


class RelationInfo(BaseModel):
    """关系信息"""
    source: str
    target: str
    relation: str
    description: str = ""


class QueryResponse(BaseModel):
    """查询响应"""
    answer: str
    entities: List[EntityInfo] = []
    relations: List[RelationInfo] = []
    sources: List[str] = []


class DeleteRequest(BaseModel):
    """删除请求"""
    entity_name: Optional[str] = Field(None, description="要删除的实体名称")
    doc_id: Optional[str] = Field(None, description="要删除的文档ID")


class DeleteResponse(BaseModel):
    """删除响应"""
    success: bool
    message: str
    deleted_count: int = 0


class HealthResponse(BaseModel):
    """健康检查响应"""
    status: str
    version: str
    graph_ready: bool
    entities_count: int
    relations_count: int


# ============== 应用生命周期 ==============

# 全局 LightRAG 实例
rag_wrapper: Optional[LightRAGWrapper] = None


@asynccontextmanager
async def lifespan(app: FastAPI):
    """应用生命周期管理"""
    global rag_wrapper

    # 启动时初始化 LightRAG
    print(f"Initializing LightRAG with working_dir: {settings.WORKING_DIR}")
    rag_wrapper = LightRAGWrapper(
        working_dir=settings.WORKING_DIR,
        llm_model=settings.LLM_MODEL,
        llm_api_key=settings.LLM_API_KEY,
        llm_base_url=settings.LLM_BASE_URL,
        embedding_model=settings.EMBEDDING_MODEL,
        embedding_api_key=settings.EMBEDDING_API_KEY,
        embedding_base_url=settings.EMBEDDING_BASE_URL,
    )
    await rag_wrapper.initialize()
    print("LightRAG initialized successfully")

    yield

    # 关闭时清理资源
    if rag_wrapper:
        await rag_wrapper.close()
        print("LightRAG closed")


# ============== FastAPI 应用 ==============

app = FastAPI(
    title="GraphRAG Service",
    description="基于 LightRAG 的知识图谱增强检索服务",
    version="1.0.0",
    lifespan=lifespan,
)


# ============== API 端点 ==============

@app.get("/health", response_model=HealthResponse)
async def health_check():
    """健康检查端点"""
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    stats = await rag_wrapper.get_stats()
    return HealthResponse(
        status="healthy",
        version="1.0.0",
        graph_ready=stats.get("ready", False),
        entities_count=stats.get("entities_count", 0),
        relations_count=stats.get("relations_count", 0),
    )


@app.post("/insert", response_model=InsertResponse)
async def insert_document(request: InsertRequest, background_tasks: BackgroundTasks):
    """
    插入文档并构建知识图谱

    - 支持增量更新
    - 自动提取实体和关系
    - 可在后台异步处理大文档
    """
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    try:
        result = await rag_wrapper.insert(
            content=request.content,
            doc_id=request.doc_id,
            metadata=request.metadata,
        )
        return InsertResponse(
            success=True,
            doc_id=result.get("doc_id"),
            message="Document indexed successfully",
            entities_count=result.get("entities_count", 0),
            relations_count=result.get("relations_count", 0),
        )
    except Exception as e:
        return InsertResponse(
            success=False,
            message=f"Failed to index document: {str(e)}",
        )


@app.post("/query", response_model=QueryResponse)
async def query(request: QueryRequest):
    """
    查询知识图谱

    查询模式说明:
    - naive: 朴素模式，直接使用原始文档内容
    - local: 本地模式，使用局部图结构（适合具体问题）
    - global: 全局模式，使用全局图结构（适合概览性问题）
    - hybrid: 混合模式，结合局部和全局（推荐默认使用）
    """
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    try:
        result = await rag_wrapper.query(
            query=request.query,
            mode=request.mode.value,
            top_k=request.top_k,
            include_entities=request.include_entities,
            include_relations=request.include_relations,
        )

        entities = [
            EntityInfo(**e) for e in result.get("entities", [])
        ] if request.include_entities else []

        relations = [
            RelationInfo(**r) for r in result.get("relations", [])
        ] if request.include_relations else []

        return QueryResponse(
            answer=result.get("answer", ""),
            entities=entities,
            relations=relations,
            sources=result.get("sources", []),
        )
    except Exception as e:
        raise HTTPException(status_code=500, detail=f"Query failed: {str(e)}")


@app.post("/delete", response_model=DeleteResponse)
async def delete(request: DeleteRequest):
    """
    删除实体或文档

    - 按实体名称删除：删除指定实体及其关系
    - 按文档ID删除：删除来自该文档的所有实体和关系
    """
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    if not request.entity_name and not request.doc_id:
        raise HTTPException(
            status_code=400,
            detail="Must provide either entity_name or doc_id"
        )

    try:
        if request.entity_name:
            count = await rag_wrapper.delete_by_entity(request.entity_name)
            return DeleteResponse(
                success=True,
                message=f"Deleted entity: {request.entity_name}",
                deleted_count=count,
            )
        else:
            count = await rag_wrapper.delete_by_doc(request.doc_id)
            return DeleteResponse(
                success=True,
                message=f"Deleted document: {request.doc_id}",
                deleted_count=count,
            )
    except Exception as e:
        return DeleteResponse(
            success=False,
            message=f"Delete failed: {str(e)}",
        )


@app.get("/entities", response_model=List[EntityInfo])
async def list_entities(
    limit: int = 100,
    offset: int = 0,
    entity_type: Optional[str] = None,
):
    """列出所有实体"""
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    try:
        entities = await rag_wrapper.list_entities(
            limit=limit,
            offset=offset,
            entity_type=entity_type,
        )
        return [EntityInfo(**e) for e in entities]
    except Exception as e:
        raise HTTPException(status_code=500, detail=f"Failed to list entities: {str(e)}")


@app.get("/relations", response_model=List[RelationInfo])
async def list_relations(
    limit: int = 100,
    offset: int = 0,
    entity_name: Optional[str] = None,
):
    """列出所有关系"""
    if rag_wrapper is None:
        raise HTTPException(status_code=503, detail="Service not initialized")

    try:
        relations = await rag_wrapper.list_relations(
            limit=limit,
            offset=offset,
            entity_name=entity_name,
        )
        return [RelationInfo(**r) for r in relations]
    except Exception as e:
        raise HTTPException(status_code=500, detail=f"Failed to list relations: {str(e)}")


# ============== 主入口 ==============

if __name__ == "__main__":
    uvicorn.run(
        "main:app",
        host=settings.HOST,
        port=settings.PORT,
        reload=settings.DEBUG,
    )
