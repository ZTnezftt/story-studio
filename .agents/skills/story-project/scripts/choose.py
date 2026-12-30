"""Select one installed creative Skill by role. Only --save writes a project preference."""
import argparse
from pathlib import Path
import sys

from creative_roles import RESERVED, ROLES, explicit_policy, valid_name
from episode import decode, encode, load, read_note, studio
from prepare import require


SKILLS = Path(__file__).resolve().parents[2]


def entry(directory):
    path = directory / "SKILL.md"
    require(not directory.is_symlink() and not path.is_symlink() and path.is_file(),
            f"{directory.name} 缺少有效入口，请恢复或重新选择")
    return path


def installed(role, name=None):
    """Only immediate, explicitly adapted siblings participate. Never import their code."""
    result = []
    for directory in sorted(SKILLS.iterdir()):
        if directory.name in RESERVED or (name is not None and directory.name != name):
            continue
        marker = directory / "studio.json"
        if directory.is_symlink() or not directory.is_dir() or not marker.exists():
            continue
        require(marker.is_file() and not marker.is_symlink(), f"请检查 {marker}")
        spec = load(marker)
        if not isinstance(spec, dict) or spec.get("role") != role:
            continue
        require(valid_name(directory.name), f"请检查 {marker} 所在的副本目录名")
        require(isinstance(spec.get("description"), str) and spec["description"].strip()
                and type(spec.get("explicitOnly")) is bool,
                f"请检查 {marker} 的说明与调用限制")
        entry(directory)
        result.append(dict(name=directory.name, description=spec["description"],
                           explicitOnly=spec["explicitOnly"] or explicit_policy(directory)))
    return result


def select(role, requested, saved):
    label, builtin = ROLES[role].label, ROLES[role].builtin
    name = requested if requested is not None else saved.get(label)
    # A saved name is data, never a path. Read only its local marker when already known.
    choices = [] if name == builtin else installed(role, name)
    known = requested is not None or label in saved
    if known:
        require(isinstance(name, str) and (name == builtin or choices),
                f"{label} {name} 未安装或职责不符，请恢复或重新选择")
    if requested is None and choices and (len(choices) > 1 or choices[0]["explicitOnly"]):
        return dict(role=label, status="choose", options=choices)
    if known:
        reason = "requested" if requested is not None else "project"
    elif not choices:
        name, reason = builtin, "builtin"
    else:
        name, reason = choices[0]["name"], "only"
    return dict(role=label, status="selected", name=name, reason=reason, path=str(entry(SKILLS / name)))


def project_choice(call, args):
    # Use the same pending-file check and version as the episode workflow.
    if not args.config:
        require(not call("handoff", limit=1)["data"].get("planningChoices"),
                "有多套配置和规划，请明确 --config")
    ctx = call("episode-context", number=1, config=args.config, textLimit=1, limit=1)["data"]
    row = ctx["config"]
    require(not row.get("pending") and not ctx["diagnosticCount"], "请先核对创作配置的手改或项目诊断")
    config_path = row["id"]
    edit = dict(target=config_path, base=0)
    config = {}
    if not row.get("missing"):
        note = read_note(call, config_path, ctx["at"])
        edit.update(base=note["object"]["version"], baseHash=note["hash"])
        config = decode(note["object"]["fields"]["text"])
    require(isinstance(config, dict) and isinstance(config.get("创作工具", {}), dict),
            "创作配置和创作工具须为 JSON 对象，请保留原文并核对")
    saved = config.setdefault("创作工具", {})
    result = select(args.role, args.use, saved)
    if not args.save or result["status"] == "choose" or result["reason"] == "builtin":
        return result
    label, name = result["role"], result["name"]
    if saved.get(label) == name:
        return result

    saved[label] = name
    edit["set"] = dict(text=encode(config))
    req = dict(mode="edit", requestId=args.save, edits=[edit])
    preview = call("preview", **req)["data"]
    item, = preview["plan"]["written"]
    require(preview["changes"] == 1 and item["id"] == config_path and item["after"] == edit["set"]
            and item["version"] == edit["base"] + 1, "预览与创作配置不符，未提交")
    reply = call("submit", **req)
    require(call("receipt", requestId=args.save)["data"]["record"] == reply, "请核对保存回执")
    current = read_note(call, config_path)["object"]
    require(current["fields"] == edit["set"] and current["commit"] == reply["commit"]
            and current["version"] == item["version"], "回读与创作配置不符，请核对")
    return dict(result, commit=reply["commit"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("role", choices=ROLES)
    parser.add_argument("--project", type=Path, help="从作品的创作配置沿用选择")
    parser.add_argument("--config", help="自定义配置路径，默认沿用作品选择")
    parser.add_argument("--use", help="本次明确指定的 Skill 名称")
    parser.add_argument("--save", metavar="REQUEST_ID", help="持锁保存本作品的选择，传新的请求号")
    args = parser.parse_args()
    if args.config and not args.project:
        parser.error("--config 需要 --project")
    if args.save is not None and (not args.project or not args.save.strip()):
        parser.error("--save 需要作品目录和非空请求号")
    if args.project:
        with studio(args.project) as call:
            result = project_choice(call, args)
    else:
        result = select(args.role, args.use, {})
    print(encode(result))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, TypeError) as exc:
        sys.exit(f"选择失败　{exc}")
