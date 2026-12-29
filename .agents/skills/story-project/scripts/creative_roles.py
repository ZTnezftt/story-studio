"""Shared by selection and one-time adaptation. Never import code from a creative Skill."""
from pathlib import Path
import re
from typing import NamedTuple


class Role(NamedTuple):
    label: str
    builtin: str
    product: str


ROLES = {
    "screenplay": Role("编剧", "novel-to-screenplay", "剧本"),
    "storyboard": Role("导演", "screenplay-to-storyboard", "分镜"),
}
RESERVED = {"story-project", "asset-extraction", "image-prompt", "studio-adapter"} | {r.builtin for r in ROLES.values()}
POLICY = Path("agents/openai.yaml")


def valid_name(name):
    return (name not in RESERVED and len(name) <= 63
            and re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", name) is not None)


def restricts_invocation(text, key, allowed):
    """Recognize literal policy booleans only. Never grant implicit use on an ambiguous value."""
    for line in text.splitlines():
        if line.lstrip().startswith("#") or key not in line:
            continue
        # Standard block mappings, quoted keys and inline mappings. Don't evaluate YAML tags.
        match = re.search(rf"""(?:^|[{{,])\s*["']?{key}["']?\s*:\s*(true|false)\s*(?=$|[}},#])""",
                          line, re.I)
        if line.count(key) != 1 or not match or match[1].lower() != allowed:
            return True
    return False


def explicit_policy(directory):
    """Inspect the host invocation policy even if the adapter did not copy the full metadata."""
    path = directory / POLICY
    if path.parent.is_symlink() or path.is_symlink():
        raise ValueError(f"调用策略不能使用符号链接 {path}")
    if not path.exists():
        return False
    if not path.is_file():
        raise ValueError(f"请检查调用策略 {path}")
    text = path.read_text(encoding="utf-8-sig")
    return restricts_invocation(text, "allow_implicit_invocation", "true")
