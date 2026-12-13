from __future__ import annotations

import asyncio
import html
import os
import re
import signal
import tempfile
from collections.abc import Awaitable, Callable
from pathlib import Path

import httpx

from ciel_sidecar.ingest.chunker import TimedSegment

_VTT_TS_RE = re.compile(
    r"(?:(\d{1,2}):)?(\d{2}):(\d{2})\.(\d{3})\s+-->\s+(?:(\d{1,2}):)?(\d{2}):(\d{2})\.(\d{3})"
)
_VTT_TAG_RE = re.compile(r"<[^>]+>")


def _to_sec(h: str | None, m: str, s: str, ms: str) -> int:
    hours = int(h) if h else 0
    total = hours * 3600 + int(m) * 60 + int(s)
    if int(ms) >= 500:
        total += 1
    return total


def parse_vtt(vtt_text: str) -> list[TimedSegment]:
    """Parse WebVTT captions into deduplicated TimedSegments."""
    blocks = re.split(r"\r?\n\r?\n+", vtt_text.strip())
    segments: list[TimedSegment] = []
    last_line = ""

    for block in blocks:
        lines = [ln.strip() for ln in block.splitlines() if ln.strip()]
        if not lines:
            continue
        ts_idx = next((i for i, ln in enumerate(lines) if "-->" in ln), -1)
        if ts_idx == -1:
            continue
        m = _VTT_TS_RE.search(lines[ts_idx])
        if not m:
            continue

        start_sec = _to_sec(m.group(1), m.group(2), m.group(3), m.group(4))
        end_sec = max(start_sec, _to_sec(m.group(5), m.group(6), m.group(7), m.group(8)))

        raw_text_lines = lines[ts_idx + 1 :]
        cleaned_lines: list[str] = []
        for raw_ln in raw_text_lines:
            no_tags = _VTT_TAG_RE.sub("", raw_ln)
            text = " ".join(html.unescape(no_tags).split()).strip()
            if not text or text == last_line:
                continue
            cleaned_lines.append(text)
            last_line = text

        if cleaned_lines:
            segments.append(
                TimedSegment(
                    start_sec=start_sec,
                    end_sec=end_sec,
                    text=" ".join(cleaned_lines),
                )
            )
    return segments


async def _run_subprocess(cmd: list[str], timeout_sec: float = 45.0) -> int:
    proc = await asyncio.create_subprocess_exec(
        *cmd,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
        start_new_session=True,
    )
    try:
        await asyncio.wait_for(proc.communicate(), timeout=timeout_sec)
        return int(proc.returncode or 0)
    except (TimeoutError, asyncio.CancelledError):
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        await proc.wait()
        raise


def _pick_vtt_file(directory: Path) -> Path | None:
    files = sorted(directory.glob("*.vtt"))
    if not files:
        return None
    for f in files:
        if ".en" in f.name.lower():
            return f
    return files[0]


async def fetch_youtube_captions(url: str, cookies_from: str = "") -> list[TimedSegment]:
    with tempfile.TemporaryDirectory(prefix="ciel_subs_") as tmp:
        out_tpl = str(Path(tmp) / "%(id)s.%(ext)s")
        base_cmd = [
            "yt-dlp",
            "--skip-download",
            "--write-sub",
            "--write-auto-sub",
            "--sub-format",
            "vtt",
            "--sub-langs",
            "en.*,en,pt.*,pt",
            "--no-playlist",
            "--no-warnings",
            "-o",
            out_tpl,
        ]
        cmd = [*base_cmd, "--cookies-from-browser", cookies_from.strip(), url] if cookies_from.strip() else [*base_cmd, url]

        try:
            rc = await _run_subprocess(cmd, timeout_sec=45.0)
            if rc != 0 and cookies_from.strip():
                rc = await _run_subprocess([*base_cmd, url], timeout_sec=45.0)
        except (TimeoutError, FileNotFoundError):
            return []

        if rc != 0:
            return []

        vtt_file = _pick_vtt_file(Path(tmp))
        if not vtt_file:
            return []
        return parse_vtt(vtt_file.read_text(encoding="utf-8", errors="replace"))


def _transcribe_file_sync(audio_path: str, model_name: str = "base") -> list[TimedSegment]:
    from faster_whisper import WhisperModel

    model = WhisperModel(model_name, device="cpu", compute_type="int8")
    raw_segments, _ = model.transcribe(audio_path, vad_filter=True)
    out: list[TimedSegment] = []
    for seg in raw_segments:
        text = seg.text.strip()
        if not text:
            continue
        out.append(
            TimedSegment(
                start_sec=max(0, int(seg.start)),
                end_sec=max(int(seg.start), int(seg.end + 0.5)),
                text=text,
            )
        )
    return out


async def transcribe_with_whisper(
    source_type: str,
    source_uri: str,
    whisper_model: str = "base",
    cookies_from: str = "",
) -> list[TimedSegment]:
    if source_type == "local":
        return await asyncio.to_thread(_transcribe_file_sync, source_uri, whisper_model)

    with tempfile.TemporaryDirectory(prefix="ciel_whisper_") as tmp:
        if source_type == "rss":
            dest = Path(tmp) / "episode.audio"
            async with httpx.AsyncClient(timeout=60.0, follow_redirects=True) as client:
                resp = await client.get(source_uri)
                resp.raise_for_status()
                dest.write_bytes(resp.content)
            return await asyncio.to_thread(_transcribe_file_sync, str(dest), whisper_model)

        if source_type == "youtube":
            out_tpl = str(Path(tmp) / "%(id)s.%(ext)s")
            base_cmd = [
                "yt-dlp",
                "-f",
                "bestaudio[ext=m4a]/bestaudio/best",
                "--no-playlist",
                "--no-warnings",
                "-o",
                out_tpl,
            ]
            cmd = [*base_cmd, "--cookies-from-browser", cookies_from.strip(), source_uri] if cookies_from.strip() else [*base_cmd, source_uri]
            rc = await _run_subprocess(cmd, timeout_sec=120.0)
            if rc != 0 and cookies_from.strip():
                rc = await _run_subprocess([*base_cmd, source_uri], timeout_sec=120.0)
            if rc != 0:
                raise RuntimeError(f"yt-dlp audio download failed with exit code {rc}")
            audio_files = [p for p in Path(tmp).iterdir() if p.is_file()]
            if not audio_files:
                raise RuntimeError("yt-dlp produced no audio file")
            return await asyncio.to_thread(
                _transcribe_file_sync, str(audio_files[0]), whisper_model
            )

    raise ValueError(f"unsupported source_type for whisper: {source_type}")


async def extract_spoken_segments(
    source_type: str,
    source_uri: str,
    whisper_model: str = "base",
    cookies_from: str = "",
    on_stage: Callable[[str], Awaitable[None]] | None = None,
) -> list[TimedSegment]:
    if source_type == "youtube":
        if on_stage:
            await on_stage("subtitles")
        segs = await fetch_youtube_captions(source_uri, cookies_from=cookies_from)
        if segs:
            return segs

    if on_stage:
        await on_stage("transcribing")
    return await transcribe_with_whisper(
        source_type=source_type,
        source_uri=source_uri,
        whisper_model=whisper_model,
        cookies_from=cookies_from,
    )
