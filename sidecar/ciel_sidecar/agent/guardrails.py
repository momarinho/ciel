from __future__ import annotations

import json
import re
from dataclasses import dataclass, field

from pydantic import ValidationError

from ciel_sidecar.agent.schemas import (
    ActionAdapter,
    AgentAction,
    QueueTracksAction,
    SeekToAction,
    SummarizeSegmentAction,
)
from ciel_sidecar.db import SidecarDB

_FENCE_RE = re.compile(r"^```(?:json)?\s*|\s*```$", re.IGNORECASE)


@dataclass
class GuardrailResult:
    ok: bool
    action: AgentAction | None = None
    errors: list[str] = field(default_factory=list)

    @property
    def error_summary(self) -> str:
        return "; ".join(self.errors)


def extract_json_object(raw: str) -> str:
    text = raw.strip()
    text = _FENCE_RE.sub("", text).strip()
    start = text.find("{")
    end = text.rfind("}")
    if start != -1 and end != -1 and end >= start:
        return text[start : end + 1]
    return text


def _collect_media_ids(action: AgentAction) -> list[str]:
    if isinstance(action, QueueTracksAction):
        return list(action.media_ids)
    if isinstance(action, SeekToAction):
        return [action.media_id]
    ids = [action.media_id]
    ids.extend(c.media_id for c in action.citations)
    return ids


def _check_bounds(
    label: str,
    start_sec: int,
    end_sec: int,
    duration_sec: int,
    errors: list[str],
) -> None:
    if start_sec > end_sec:
        errors.append(f"{label}: start_sec ({start_sec}) > end_sec ({end_sec})")
    if duration_sec > 0 and end_sec > duration_sec:
        errors.append(f"{label}: end_sec ({end_sec}) exceeds duration_sec ({duration_sec})")


def validate_action_against_db(action: AgentAction, db: SidecarDB) -> GuardrailResult:
    ids = _collect_media_ids(action)
    media_map = db.get_media_map(ids)
    errors: list[str] = []

    for mid in dict.fromkeys(ids):
        if mid not in media_map:
            errors.append(f"unknown media_id: {mid!r}")

    if isinstance(action, SeekToAction) and action.media_id in media_map:
        dur = int(media_map[action.media_id].get("duration_sec") or 0)
        if dur > 0 and action.timestamp_sec > dur:
            errors.append(
                f"timestamp_sec ({action.timestamp_sec}) exceeds duration_sec ({dur}) for {action.media_id}"
            )
    elif isinstance(action, SummarizeSegmentAction):
        if action.media_id in media_map:
            dur = int(media_map[action.media_id].get("duration_sec") or 0)
            _check_bounds(
                f"segment({action.media_id})",
                action.start_sec,
                action.end_sec,
                dur,
                errors,
            )
        for idx, cit in enumerate(action.citations):
            if cit.media_id in media_map:
                dur = int(media_map[cit.media_id].get("duration_sec") or 0)
                _check_bounds(
                    f"citation[{idx}]({cit.media_id})",
                    cit.start_sec,
                    cit.end_sec,
                    dur,
                    errors,
                )

    if errors:
        return GuardrailResult(ok=False, action=None, errors=errors)
    return GuardrailResult(ok=True, action=action)


def parse_and_validate_action(raw_text: str, db: SidecarDB) -> GuardrailResult:
    cleaned = extract_json_object(raw_text)
    try:
        payload = json.loads(cleaned)
    except json.JSONDecodeError as exc:
        return GuardrailResult(ok=False, errors=[f"invalid JSON: {exc.msg}"])

    try:
        action = ActionAdapter.validate_python(payload)
    except ValidationError as exc:
        msgs = [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()]
        return GuardrailResult(ok=False, errors=msgs)

    return validate_action_against_db(action, db)
