from __future__ import annotations

import logging
import math

from openai import AsyncOpenAI, OpenAIError

from ciel_sidecar.config import LocalLLMSettings

logger = logging.getLogger(__name__)


def normalize_vector(vec: list[float]) -> list[float]:
    norm = math.sqrt(sum(v * v for v in vec))
    if norm <= 0.0:
        return list(vec)
    return [v / norm for v in vec]


class EmbeddingClient:
    def __init__(
        self,
        settings: LocalLLMSettings,
        batch_size: int = 32,
        timeout: float = 15.0,
    ) -> None:
        self.model = settings.embed_model
        self.dims = settings.embed_dims
        self.batch_size = max(1, batch_size)
        self._client = AsyncOpenAI(
            base_url=settings.base_url,
            api_key=settings.api_key or "ollama",
            timeout=timeout,
        )

    async def embed_texts(self, texts: list[str]) -> list[list[float]] | None:
        if not texts:
            return []

        vectors: list[list[float]] = []
        try:
            for i in range(0, len(texts), self.batch_size):
                batch = texts[i : i + self.batch_size]
                resp = await self._client.embeddings.create(
                    model=self.model,
                    input=batch,
                )
                ordered = sorted(resp.data, key=lambda item: item.index)
                for item in ordered:
                    vec = [float(x) for x in item.embedding]
                    if len(vec) != self.dims:
                        logger.warning(
                            "embedding dimension mismatch: expected %d, got %d",
                            self.dims,
                            len(vec),
                        )
                        return None
                    vectors.append(normalize_vector(vec))
        except (OpenAIError, OSError, ValueError) as exc:
            logger.warning("embedding request failed (offline/degraded): %s", exc)
            return None

        return vectors

    async def embed_query(self, query: str) -> list[float] | None:
        res = await self.embed_texts([query])
        if not res:
            return None
        return res[0]

    async def aclose(self) -> None:
        await self._client.close()
