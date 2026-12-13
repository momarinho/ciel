from __future__ import annotations

import os
import tomllib
from dataclasses import dataclass, field
from pathlib import Path


@dataclass
class SidecarSettings:
    enabled: bool = True
    host: str = "127.0.0.1"
    port: int = 8421
    whisper_model: str = "base"


@dataclass
class LocalLLMSettings:
    base_url: str = "http://127.0.0.1:11434/v1"
    api_key: str = "ollama"
    chat_model: str = "qwen2.5:3b"
    embed_model: str = "nomic-embed-text"
    embed_dims: int = 768


@dataclass
class CloudLLMSettings:
    enabled: bool = True
    base_url: str = "https://api.openai.com/v1"
    api_key_env: str = "CIEL_CLOUD_API_KEY"
    chat_model: str = "gpt-4o-mini"

    @property
    def api_key(self) -> str:
        return os.getenv(self.api_key_env, "").strip()

    @property
    def is_configured(self) -> bool:
        return self.enabled and bool(self.api_key)


@dataclass
class YouTubeSettings:
    cookies_from: str = "firefox"


@dataclass
class CielConfig:
    sidecar: SidecarSettings = field(default_factory=SidecarSettings)
    local_llm: LocalLLMSettings = field(default_factory=LocalLLMSettings)
    cloud_llm: CloudLLMSettings = field(default_factory=CloudLLMSettings)
    youtube: YouTubeSettings = field(default_factory=YouTubeSettings)


def default_config_path() -> Path:
    if override := os.getenv("CIEL_CONFIG_PATH"):
        return Path(override).expanduser()
    xdg = os.getenv("XDG_CONFIG_HOME")
    base = Path(xdg) if xdg else Path.home() / ".config"
    return base / "ciel" / "config.toml"


def default_db_path() -> Path:
    if override := os.getenv("CIEL_DB_PATH"):
        return Path(override).expanduser()
    xdg = os.getenv("XDG_DATA_HOME")
    base = Path(xdg) if xdg else Path.home() / ".local" / "share"
    return base / "ciel" / "library.db"


def load_config(path: Path | None = None) -> CielConfig:
    cfg = CielConfig()
    cfg_path = path or default_config_path()
    if not cfg_path.exists():
        return cfg

    with cfg_path.open("rb") as f:
        raw = tomllib.load(f)

    sc = raw.get("sidecar", {})
    cfg.sidecar = SidecarSettings(
        enabled=sc.get("enabled", cfg.sidecar.enabled),
        host=sc.get("host", cfg.sidecar.host),
        port=int(sc.get("port", cfg.sidecar.port)),
        whisper_model=sc.get("whisper_model", cfg.sidecar.whisper_model),
    )

    yt = raw.get("youtube", {})
    cfg.youtube = YouTubeSettings(
        cookies_from=yt.get("cookies_from", cfg.youtube.cookies_from),
    )

    llm = raw.get("llm", {})
    loc = llm.get("local", {})
    cfg.local_llm = LocalLLMSettings(
        base_url=loc.get("base_url", cfg.local_llm.base_url),
        api_key=loc.get("api_key", cfg.local_llm.api_key),
        chat_model=loc.get("chat_model", cfg.local_llm.chat_model),
        embed_model=loc.get("embed_model", cfg.local_llm.embed_model),
        embed_dims=int(loc.get("embed_dims", cfg.local_llm.embed_dims)),
    )

    cld = llm.get("cloud", {})
    cfg.cloud_llm = CloudLLMSettings(
        enabled=cld.get("enabled", cfg.cloud_llm.enabled),
        base_url=cld.get("base_url", cfg.cloud_llm.base_url),
        api_key_env=cld.get("api_key_env", cfg.cloud_llm.api_key_env),
        chat_model=cld.get("chat_model", cfg.cloud_llm.chat_model),
    )

    return cfg
