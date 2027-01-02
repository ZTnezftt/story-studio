"""Frozen Python reference for differential tests only. No CLI entry point."""
from decimal import Decimal
import json

from . import episode_timing
from . import prepare
from .prepare import require


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False)


def decode(raw):
    def unique(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs), "JSON 有重复字段")
        return obj

    def number(token):
        x = float(token)
        require(Decimal(token).is_finite() and Decimal(str(x)) == Decimal(token), "JSON 数字无法无损转换")
        return x

    return json.loads(raw, object_pairs_hook=unique, parse_float=number, parse_constant=number)


def draft_path(n):
    require(type(n) is int and n > 0, "需要正集号")
    return f"workspace/drafts/剧本/{n:02}.json"


def bind_inputs(req, card):
    """Keep private versions available to a successor without publishing note links."""
    spec = card["spec"]
    pins = {p["target"]: p["version"] for p in card["requires"]}
    planning = dict(config=spec["config"], plan=spec["plan"], version=pins.pop(spec["plan"]), inputs=pins)
    if "wholeInputs" in card:
        planning["wholeInputs"] = card["wholeInputs"]
    if spec.get("previousBasis"):
        planning["previous"] = spec["previousBasis"]
    if req.get("sourceKeys"):
        planning["sourceIds"] = card["sourceIds"]
    for key in ("noteLines", "noteSections"):
        if spec.get(key):
            planning[key] = spec[key]
    if spec["notes"]:
        planning["notes"] = spec["notes"]
    if not card["numbered"] and spec["lines"]:
        planning["lines"] = spec["lines"]
    edit = req["edits"][0]
    body = decode(edit["set"]["text"])
    edit["set"]["text"] = encode(dict(body, planning=planning))
    req["requires"] = [*card["requires"], *card.get("formalPins", [])]


def draft_window(call, n, at, timing, first=1):
    # The author chooses the interval. Chunk only the database query.
    require(1 <= first <= n, "--review-from 需要在本集或之前的正集号")
    rows = {}
    for start in range(first, n+1, 100):
        paths = {draft_path(i):i for i in range(start, min(start+100,n+1))}
        query = dict(at=at, workspace="internal", collection="notesJSON", where={"id":{"in":list(paths)}},
                     select=["id","text"], limit=100, maxBytes=1048576)
        while True:
            page = call("find", **query)["data"]
            for row in page["items"]:
                try:
                    ep = decode(row["text"])["episode"]
                    prepare.validate_episode(ep)
                    rows[paths[row["id"]]] = episode_timing.stats(ep)
                except (KeyError, ValueError, TypeError, AttributeError, IndexError):
                    continue
            if not page.get("next"):
                break
            query["cursor"] = page["next"]
    return dict(episode_timing.pace_window(rows, first, n), at=at)
