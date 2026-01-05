"""
LightRAG 封装层

提供异步接口和错误处理，封装 LightRAG 的核心功能
"""

import os
import asyncio
from typing import Optional, Dict, List, Any
from pathlib import Path
import hashlib
import json
import networkx as nx

# LightRAG imports
try:
    from lightrag import LightRAG, QueryParam
    from lightrag.llm.openai import openai_complete_if_cache, openai_embed
    from lightrag.utils import EmbeddingFunc
    from lightrag.kg.shared_storage import initialize_pipeline_status
    LIGHTRAG_AVAILABLE = True
except ImportError:
    LIGHTRAG_AVAILABLE = False
    initialize_pipeline_status = None
    print("Warning: LightRAG not installed. Run: pip install lightrag-hku")


class LightRAGWrapper:
    """
    LightRAG 封装类

    提供:
    - 异步初始化
    - 文档插入（增量更新）
    - 多模式查询（naive/local/global/hybrid）
    - 实体和关系管理
    """

    def __init__(
        self,
        working_dir: str,
        llm_model: str,
        llm_api_key: str,
        llm_base_url: str,
        embedding_model: str,
        embedding_api_key: str,
        embedding_base_url: str,
    ):
        self.working_dir = Path(working_dir)
        self.llm_model = llm_model
        self.llm_api_key = llm_api_key
        self.llm_base_url = llm_base_url
        self.embedding_model = embedding_model
        self.embedding_api_key = embedding_api_key or llm_api_key
        self.embedding_base_url = embedding_base_url

        self.rag: Optional[LightRAG] = None
        self._initialized = False
        self._doc_registry: Dict[str, str] = {}  # doc_id -> content_hash

    async def initialize(self) -> None:
        """初始化 LightRAG 实例"""
        if not LIGHTRAG_AVAILABLE:
            raise RuntimeError(
                "LightRAG is not installed. Please run: pip install lightrag-hku"
            )

        # 确保工作目录存在
        self.working_dir.mkdir(parents=True, exist_ok=True)

        # 加载文档注册表
        registry_path = self.working_dir / "doc_registry.json"
        if registry_path.exists():
            with open(registry_path, "r", encoding="utf-8") as f:
                self._doc_registry = json.load(f)

        # 配置 LLM 调用函数
        async def llm_func(
            prompt: str,
            system_prompt: Optional[str] = None,
            history_messages: Optional[List] = None,
            **kwargs
        ) -> str:
            return await openai_complete_if_cache(
                model=self.llm_model,
                prompt=prompt,
                system_prompt=system_prompt,
                history_messages=history_messages or [],
                api_key=self.llm_api_key,
                base_url=self.llm_base_url,
                **kwargs
            )

        # 配置 Embedding 函数（自定义实现，避免 openai_embed 的维度验证问题）
        import httpx
        import numpy as np

        async def embedding_func(texts: List[str]) -> np.ndarray:
            """
            使用 DashScope OpenAI 兼容 API 获取 text-embedding-v3 向量
            text-embedding-v3 输出维度为 1024
            返回 numpy 数组（LightRAG 内部期望 numpy 数组）
            """
            async with httpx.AsyncClient(timeout=60.0) as client:
                response = await client.post(
                    f"{self.embedding_base_url}/embeddings",
                    headers={
                        "Authorization": f"Bearer {self.embedding_api_key}",
                        "Content-Type": "application/json",
                    },
                    json={
                        "model": self.embedding_model,
                        "input": texts,
                    },
                )
                response.raise_for_status()
                data = response.json()
                # 返回 numpy 数组（shape: [n_texts, embedding_dim]）
                embeddings = [item["embedding"] for item in data["data"]]
                return np.array(embeddings)

        # 创建 LightRAG 实例
        self.rag = LightRAG(
            working_dir=str(self.working_dir),
            llm_model_func=llm_func,
            embedding_func=EmbeddingFunc(
                embedding_dim=1024,  # DashScope text-embedding-v3 默认维度
                max_token_size=8192,
                func=embedding_func,
            ),
        )

        # 初始化存储和管道状态（LightRAG 新版 API 要求）
        await self.rag.initialize_storages()
        if initialize_pipeline_status:
            await initialize_pipeline_status()

        self._initialized = True

    async def close(self) -> None:
        """关闭资源"""
        # 保存文档注册表
        if self._doc_registry:
            registry_path = self.working_dir / "doc_registry.json"
            with open(registry_path, "w", encoding="utf-8") as f:
                json.dump(self._doc_registry, f, ensure_ascii=False, indent=2)

        # 关闭 LightRAG 存储
        if self.rag:
            await self.rag.finalize_storages()

        self.rag = None
        self._initialized = False

    def _check_initialized(self) -> None:
        """检查是否已初始化"""
        if not self._initialized or self.rag is None:
            raise RuntimeError("LightRAG not initialized")

    def _compute_hash(self, content: str) -> str:
        """计算内容哈希"""
        return hashlib.sha256(content.encode()).hexdigest()[:16]

    def _load_graph(self) -> Optional[nx.DiGraph]:
        """
        从 GraphML 文件加载知识图谱

        LightRAG 将图存储在 graph_chunk_entity_relation.graphml 文件中
        """
        graphml_path = self.working_dir / "graph_chunk_entity_relation.graphml"
        if graphml_path.exists():
            try:
                return nx.read_graphml(str(graphml_path))
            except Exception as e:
                print(f"Failed to load graph from {graphml_path}: {e}")
        return None

    async def insert(
        self,
        content: str,
        doc_id: Optional[str] = None,
        metadata: Optional[Dict] = None,
    ) -> Dict[str, Any]:
        """
        插入文档

        Args:
            content: 文档内容
            doc_id: 文档ID（可选，自动生成）
            metadata: 元数据（可选）

        Returns:
            插入结果，包含 doc_id、实体数、关系数
        """
        self._check_initialized()

        # 生成或验证 doc_id
        content_hash = self._compute_hash(content)
        if doc_id is None:
            doc_id = f"doc_{content_hash}"

        # 检查是否已存在相同内容
        if doc_id in self._doc_registry:
            if self._doc_registry[doc_id] == content_hash:
                return {
                    "doc_id": doc_id,
                    "message": "Document already indexed (no changes)",
                    "entities_count": 0,
                    "relations_count": 0,
                }

        # 插入文档
        await self.rag.ainsert(content)

        # 记录文档
        self._doc_registry[doc_id] = content_hash

        # 获取统计信息
        stats = await self.get_stats()

        return {
            "doc_id": doc_id,
            "entities_count": stats.get("entities_count", 0),
            "relations_count": stats.get("relations_count", 0),
        }

    async def query(
        self,
        query: str,
        mode: str = "hybrid",
        top_k: int = 10,
        include_entities: bool = True,
        include_relations: bool = True,
    ) -> Dict[str, Any]:
        """
        查询知识图谱

        Args:
            query: 查询问题
            mode: 查询模式 (naive/local/global/hybrid)
            top_k: 返回结果数量
            include_entities: 是否返回相关实体
            include_relations: 是否返回相关关系

        Returns:
            查询结果
        """
        self._check_initialized()

        # 执行查询
        result = await self.rag.aquery(
            query,
            param=QueryParam(mode=mode, top_k=top_k),
        )

        response = {
            "answer": result,
            "entities": [],
            "relations": [],
            "sources": [],
        }

        # 如果需要，提取相关实体和关系
        # 注意：LightRAG 默认不直接返回实体/关系，需要额外查询
        if include_entities or include_relations:
            try:
                # 尝试从图中提取相关信息
                graph_data = await self._extract_relevant_graph(query)
                if include_entities:
                    response["entities"] = graph_data.get("entities", [])
                if include_relations:
                    response["relations"] = graph_data.get("relations", [])
            except Exception as e:
                print(f"Warning: Failed to extract graph data: {e}")

        return response

    async def _extract_relevant_graph(self, query: str) -> Dict[str, Any]:
        """
        从图中提取与查询相关的实体和关系

        使用关键词匹配从知识图谱中筛选相关节点和边
        """
        entities = []
        relations = []

        try:
            # 获取所有实体
            all_entities = await self.list_entities(limit=200)

            # 提取查询关键词（简单分词，过滤短词）
            keywords = [kw.lower() for kw in query.split() if len(kw) >= 2]

            # 匹配相关实体
            matched_entity_names = set()
            for entity in all_entities:
                name_lower = entity.get("name", "").lower()
                desc_lower = entity.get("description", "").lower()
                # 检查名称或描述是否包含任意关键词
                if any(kw in name_lower or kw in desc_lower for kw in keywords):
                    entities.append(entity)
                    matched_entity_names.add(entity.get("name"))

            # 获取与匹配实体相关的关系
            seen_relations = set()
            for entity_name in list(matched_entity_names)[:15]:  # 限制数量避免过多查询
                rels = await self.list_relations(limit=10, entity_name=entity_name)
                for rel in rels:
                    # 使用元组作为唯一标识避免重复
                    rel_key = (rel.get("source"), rel.get("target"), rel.get("relation"))
                    if rel_key not in seen_relations:
                        seen_relations.add(rel_key)
                        relations.append(rel)

        except Exception as e:
            print(f"Graph extraction error: {e}")

        return {
            "entities": entities[:20],  # 限制返回数量
            "relations": relations[:30],
        }

    async def delete_by_entity(self, entity_name: str) -> int:
        """按实体名称删除"""
        self._check_initialized()

        try:
            await self.rag.adelete_by_entity(entity_name)
            return 1
        except Exception as e:
            print(f"Delete entity error: {e}")
            return 0

    async def delete_by_doc(self, doc_id: str) -> int:
        """按文档ID删除"""
        self._check_initialized()

        # 从注册表中移除
        if doc_id in self._doc_registry:
            del self._doc_registry[doc_id]
            # 注意：LightRAG 目前不直接支持按文档删除
            # 需要追踪文档中的实体并逐个删除
            return 1
        return 0

    async def list_entities(
        self,
        limit: int = 100,
        offset: int = 0,
        entity_type: Optional[str] = None,
    ) -> List[Dict[str, Any]]:
        """
        列出知识图谱中的实体

        从 GraphML 文件读取 NetworkX 图并获取所有节点（实体）
        """
        self._check_initialized()

        entities = []
        try:
            # 从 GraphML 文件加载图
            graph = self._load_graph()
            if graph is not None:
                # 获取所有节点及其属性
                all_nodes = list(graph.nodes(data=True))

                # 按 entity_type 过滤（如果指定）
                filtered_nodes = []
                for node_name, node_data in all_nodes:
                    node_type = node_data.get("entity_type", "unknown")
                    if entity_type is None or node_type == entity_type:
                        filtered_nodes.append({
                            "name": node_name,
                            "type": node_type,
                            "description": node_data.get("description", ""),
                            "source_doc": node_data.get("source_id", ""),
                        })

                # 应用分页
                entities = filtered_nodes[offset:offset + limit]

        except Exception as e:
            print(f"List entities error: {e}")

        return entities

    async def list_relations(
        self,
        limit: int = 100,
        offset: int = 0,
        entity_name: Optional[str] = None,
    ) -> List[Dict[str, Any]]:
        """
        列出知识图谱中的关系

        从 GraphML 文件读取 NetworkX 图并获取所有边（关系）
        """
        self._check_initialized()

        relations = []
        try:
            # 从 GraphML 文件加载图
            graph = self._load_graph()
            if graph is not None:
                # 获取所有边及其属性
                all_edges = list(graph.edges(data=True))

                # 按 entity_name 过滤（如果指定）
                filtered_edges = []
                for source, target, edge_data in all_edges:
                    # 如果指定了实体名，只返回与该实体相关的关系
                    if entity_name is None or source == entity_name or target == entity_name:
                        filtered_edges.append({
                            "source": source,
                            "target": target,
                            "relation": edge_data.get("keywords", "related_to"),
                            "description": edge_data.get("description", ""),
                        })

                # 应用分页
                relations = filtered_edges[offset:offset + limit]

        except Exception as e:
            print(f"List relations error: {e}")

        return relations

    async def get_stats(self) -> Dict[str, Any]:
        """
        获取知识图谱统计信息

        从 GraphML 文件读取 NetworkX 图并获取节点和边的数量
        """
        self._check_initialized()

        try:
            entities_count = 0
            relations_count = 0

            # 从 GraphML 文件加载图
            graph = self._load_graph()
            if graph is not None:
                entities_count = graph.number_of_nodes()
                relations_count = graph.number_of_edges()

            return {
                "ready": True,
                "entities_count": entities_count,
                "relations_count": relations_count,
                "documents_count": len(self._doc_registry),
            }
        except Exception as e:
            print(f"Get stats error: {e}")
            return {
                "ready": True,
                "entities_count": 0,
                "relations_count": 0,
                "documents_count": len(self._doc_registry),
            }
