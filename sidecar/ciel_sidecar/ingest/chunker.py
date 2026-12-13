from __future__ import annotations

import re
from dataclasses import dataclass

_LRC_TS_RE = re.compile(r"\[(\d{1,3}):(\d{2})(?:\.(\d{1,3}))?\]")
_LRC_META_RE = re.compile(r"^\[[a-zA-Z]{1,10}:.*\]$")


@dataclass
class TimedSegment:
    start_sec: int
    end_sec: int
    text: str


@dataclass
class TextChunk:
    chunk_index: int
    start_sec: int
    end_sec: int
    content: str


def parse_lrc(lrc_text: str) -> list[TimedSegment]:
    """Parse LRC synced lyrics into sorted TimedSegments."""
    raw: list[tuple[int, str]] = []
    for line in lrc_text.splitlines():
        stripped = line.strip()
        if not stripped:
            continue
        matches = list(_LRC_TS_RE.finditer(stripped))
        if not matches:
            if _LRC_META_RE.match(stripped):
                continue
            continue
        lyric = _LRC_TS_RE.sub("", stripped).strip()
        if not lyric:
            continue
        for m in matches:
            mins = int(m.group(1))
            secs = int(m.group(2))
            frac = m.group(3)
            extra = 1 if frac and int(frac.ljust(3, "0")[:3]) >= 500 else 0
            ts = mins * 60 + secs + extra
            raw.append((ts, lyric))

    raw.sort(key=lambda item: item[0])
    segments: list[TimedSegment] = []
    for i, (start_sec, text) in enumerate(raw):
        if i + 1 < len(raw):
            end_sec = max(start_sec, raw[i + 1][0])
        else:
            end_sec = start_sec + 4
        segments.append(TimedSegment(start_sec=start_sec, end_sec=end_sec, text=text))
    return segments


def chunk_lyrics(
    segments: list[TimedSegment],
    plain_text: str = "",
    lines_per_chunk: int = 4,
    duration_sec: int = 0,
) -> list[TextChunk]:
    """Group synced LRC segments or plain lyrics into verse chunks."""
    if segments:
        chunks: list[TextChunk] = []
        step = max(1, lines_per_chunk)
        for idx, i in enumerate(range(0, len(segments), step)):
            group = segments[i : i + step]
            content = "\n".join(s.text for s in group if s.text.strip())
            if not content:
                continue
            chunks.append(
                TextChunk(
                    chunk_index=idx,
                    start_sec=group[0].start_sec,
                    end_sec=max(group[0].start_sec, group[-1].end_sec),
                    content=content,
                )
            )
        return chunks

    if not plain_text.strip():
        return []

    end_bound = max(0, duration_sec)
    stanzas = [s.strip() for s in re.split(r"\n\s*\n", plain_text.strip()) if s.strip()]
    if len(stanzas) <= 1:
        lines = [ln.strip() for ln in plain_text.splitlines() if ln.strip()]
        step = max(1, lines_per_chunk)
        stanzas = [
            "\n".join(lines[i : i + step])
            for i in range(0, len(lines), step)
        ]

    return [
        TextChunk(chunk_index=idx, start_sec=0, end_sec=end_bound, content=stanza)
        for idx, stanza in enumerate(stanzas)
        if stanza
    ]


def chunk_transcript(
    segments: list[TimedSegment],
    target_sec: int = 35,
    max_sec: int = 45,
    overlap_sec: int = 5,
) -> list[TextChunk]:
    """Pack spoken segments into ~35-45s windows with ~5s trailing overlap."""
    clean = [
        TimedSegment(
            start_sec=max(0, s.start_sec),
            end_sec=max(s.start_sec, s.end_sec),
            text=s.text.strip(),
        )
        for s in segments
        if s.text and s.text.strip()
    ]
    if not clean:
        return []

    clean.sort(key=lambda s: s.start_sec)
    chunks: list[TextChunk] = []
    n = len(clean)
    i = 0

    while i < n:
        win_start = clean[i].start_sec
        j = i
        texts: list[str] = []
        win_end = clean[i].end_sec

        while j < n:
            seg = clean[j]
            span = seg.end_sec - win_start
            if texts and span > max_sec:
                break
            texts.append(seg.text)
            win_end = max(win_end, seg.end_sec)
            j += 1
            if (win_end - win_start) >= target_sec:
                break

        chunks.append(
            TextChunk(
                chunk_index=len(chunks),
                start_sec=win_start,
                end_sec=win_end,
                content=" ".join(texts),
            )
        )

        if j >= n:
            break

        # Rewind slightly for overlap while guaranteeing forward progress by >= 1 segment.
        next_i = j
        if overlap_sec > 0:
            cutoff = win_end - overlap_sec
            k = j - 1
            while k > i and clean[k].start_sec >= cutoff:
                next_i = k
                k -= 1
        i = max(i + 1, next_i)

    return chunks
