"""Build a staged StoryStudio Skill from reviewed passages and explicit local files."""
import argparse
import json
from pathlib import Path
import re
import shutil
import sys


sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "story-project/scripts"))
from creative_roles import POLICY, ROLES, explicit_policy, restricts_invocation, valid_name


def source_file(root, path):
    if path.is_absolute() or any(part.startswith(".") for part in path.parts):
        raise ValueError(f"请指定源目录内的相对文件名 {path}")
    current = root
    for part in path.parts:
        current /= part
        if current.is_symlink():
            raise ValueError(f"不复制符号链接 {path}")
    if not current.is_file():
        raise ValueError(f"缺少普通文件 {path}")
    return current


def passages(entry, ranges):
    lines = entry.read_text(encoding="utf-8-sig").splitlines()
    if not lines or lines[0] != "---" or "---" not in lines[1:]:
        raise ValueError("请核对源 SKILL.md 的 YAML 头")
    last = lines.index("---", 1) + 1
    frontmatter = "\n".join(lines[1:last-1])
    parts = []
    for span in ranges:
        match = re.fullmatch(r"(\d+)(?:-(\d+))?", span)
        if not match:
            raise ValueError(f"请使用行号或起止行号，如 7-12，收到 {span}")
        start = int(match[1])
        end = int(match[2] or start)
        if not last < start <= end <= len(lines):
            raise ValueError(f"只选择正文，按原顺序给出不重叠的有效行号 {span}")
        parts.append("\n".join(lines[start-1:end]))
        last = end
    body = "\n\n".join(parts).strip("\n")
    if not body.strip():
        raise ValueError("未选择创作方法")
    return body, restricts_invocation(frontmatter, "disable-model-invocation", "false")


def build(args):
    src = args.source.resolve(strict=True)
    name = args.destination.name
    if not valid_name(name):
        raise ValueError("请避开内置名称，目录名用小写字母、数字和单个连字符，最多 63 字符")
    dest = args.destination.parent.resolve(strict=True) / name
    if dest == src or src in dest.parents:
        raise ValueError("副本必须在源目录外")
    method, manual = passages(source_file(src, Path("SKILL.md")), args.keep)
    host_manual = explicit_policy(src)
    explicit_only = manual or host_manual or args.explicit_only
    files = {}
    for path in args.include:
        if path.name.casefold() == "skill.md" or str(path).casefold() == "studio.json" or path in files:
            raise ValueError(f"请勿重复复制或引入其他 Skill 入口 {path}")
        files[path] = source_file(src, path)
    if POLICY in files and explicit_only and not host_manual:
        raise ValueError("请去掉 --include agents/openai.yaml，先生成仅限点名的策略，再核对保留其他元数据")
    role = ROLES[args.role].product
    description = f"StoryStudio {role}。{args.description.strip()}"
    if not args.description.strip() or len(description) > 1024 or any(c in description for c in "<>\r\n"):
        raise ValueError("请用一行文字说明副本的适用场景")
    content = f"""---
name: "{name}"
description: {json.dumps(description, ensure_ascii=False)}
---

先读[{role}交接](../story-project/references/{args.role}.md)。本次只做{role}。
完整项目先由 [story-project](../story-project/SKILL.md) 接手。受托时按选区直接交回本阶段成果，项目操作留给管理方。

{method}
"""
    # Reserve an unused directory. Write the entry point last so an incomplete
    # resource copy cannot become a discoverable Skill.
    dest.mkdir(mode=0o700)
    for relative, original in files.items():
        target = dest / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        with original.open("rb") as source, target.open("xb") as output:
            shutil.copyfileobj(source, output)
    # Keep the host and the project manager in agreement. Do not import other host settings by default.
    if explicit_only and POLICY not in files:
        (dest / POLICY).parent.mkdir(parents=True, exist_ok=True)
        with (dest / POLICY).open("x", encoding="utf-8") as out:
            out.write("policy:\n  allow_implicit_invocation: false\n")
    with (dest / "studio.json").open("x", encoding="utf-8") as out:
        json.dump(dict(role=args.role, description=args.description.strip(), explicitOnly=explicit_only),
                  out, ensure_ascii=False)
        out.write("\n")
    with (dest / "SKILL.md").open("x", encoding="utf-8") as out:
        out.write(content)
    print(f"已生成待审副本 {dest}，保留 {len(files)} 个文件。请复核依赖、接口和原有调用限制。")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="含 SKILL.md 的原目录")
    parser.add_argument("destination", type=Path, help="在已存在的暂存目录下新建的副本目录")
    parser.add_argument("--role", choices=ROLES, required=True)
    parser.add_argument("--description", required=True, help="保留原有方法特色与调用条件")
    parser.add_argument("--explicit-only", action="store_true", help="额外要求点名调用，源文件的限制始终保留")
    parser.add_argument("--keep", action="append", required=True, help="原 SKILL.md 的正文行号，含首尾，可重复")
    parser.add_argument("--include", action="append", type=Path, default=[], help="已审查的相对文件名，可重复")
    try:
        build(parser.parse_args())
    except (OSError, ValueError) as exc:
        sys.exit(f"准备副本失败　{exc}")


if __name__ == "__main__":
    main()
