from __future__ import annotations

import re
from dataclasses import dataclass

import httpx

_NOISE_RE = re.compile(
    r"\s*[\(\[]"
    r"(?:official\s*(?:music\s*)?(?:video|audio|lyric\s*video|visualizer)|"
    r"lyrics?|mv|hd|4k|remastered(?:\s+\d{4})?|explicit|audio)"
    r"[\)\]]",
    re.IGNORECASE,
)


@dataclass
class LyricsResult:
    synced_lrc: str | None
    plain_lyrics: str | None
    source: str = "lrclib"


def clean_track_title(title: str) -> str:
    cleaned = _NOISE_RE.sub("", title)
    return " ".join(cleaned.split()).strip()


def _pick_best_match(items: list[dict], duration_sec: int) -> dict | None:
    candidates = [
        it for it in items
        if (it.get("syncedLyrics") or it.get("plainLyrics"))
    ]
    if not candidates:
        return None

    def score(it: dict) -> tuple[int, float]:
        has_synced = 0 if it.get("syncedLyrics") else 1
        dur = float(it.get("duration") or 0)
        dur_diff = abs(dur - duration_sec) if duration_sec > 0 and dur > 0 else 0.0
        return (has_synced, dur_diff)

    candidates.sort(key=score)
    return candidates[0]


async def fetch_lyrics(
    title: str,
    artist: str = "",
    duration_sec: int = 0,
    client: httpx.AsyncClient | None = None,
) -> LyricsResult | None:
    clean_title = clean_track_title(title)
    if not clean_title:
        return None

    headers = {"User-Agent": "ciel/0.1"}
    owns_client = client is None
    http = client or httpx.AsyncClient(timeout=10.0, headers=headers)

    try:
        params: dict[str, str | int] = {"track_name": clean_title}
        if artist.strip():
            params["artist_name"] = artist.strip()
        if duration_sec > 0:
            params["duration"] = duration_sec

        resp = await http.get("https://lrclib.net/api/get", params=params, headers=headers)
        if resp.status_code == 200:
            data = resp.json()
            synced = data.get("syncedLyrics") or None
            plain = data.get("plainLyrics") or None
            if synced or plain:
                return LyricsResult(synced_lrc=synced, plain_lyrics=plain)

        query = f"{artist.strip()} {clean_title}".strip()
        s_resp = await http.get(
            "https://lrclib.net/api/search",
            params={"q": query},
            headers=headers,
        )
        if s_resp.status_code == 200:
            best = _pick_best_match(s_resp.json(), duration_sec)
            if best:
                return LyricsResult(
                    synced_lrc=best.get("syncedLyrics") or None,
                    plain_lyrics=best.get("plainLyrics") or None,
                )
        return None
    except httpx.HTTPError:
        return None
    finally:
        if owns_client:
            await http.aclose()
