"""Plan identities, private dependencies and resuming with no temporary state."""
from pathlib import Path
from tempfile import TemporaryDirectory
import json

from agent_workflow import Project, dump, note, run, setup as long_book, episode, read
from docdb_common import STUDIO, ENV
import subprocess
from agent_workflow_edges import PLAN, NOTE, FIRST, setup, sample


def check(p, tmp):
    setup(p, tmp)
    initial = "# 本季\n@约束 1,3-6 约定甲保管钥匙\n第01集 取钥匙\n第2集 离开\n第3集 开门"
    note(p, PLAN, initial, "numbered", 1)
    def context(n, name, *args, error=None):
        return run(p, "context", tmp/"book", n, "--paragraphs", "1-2,4",
                   "--out", tmp/name, *args, error=error)
    clipped = p.call("episode-context", number=1,textLimit=2)["plan"]
    assert clipped["constraintCount"] == 1 and clipped["constraintsTruncated"] and not clipped["constraints"]
    assert "保管钥匙" in context(1, "first", "--note", NOTE)
    assert "离开" not in p.call("episode-context", number=1)["plan"]["text"]
    assert "保管钥匙" in str(p.call("episode-context", number=3)["plan"]["constraints"])
    assert "constraints" not in p.call("episode-context", number=2)["plan"]
    assert "去掉" in p.call("episode-context", number=1, planLines=[1, 1])["plan"]["issue"]
    dump(tmp/"draft", sample(1))
    broken = sample(1)
    broken["scenes"][0]["blocks"][0]["from"] = ["p3", "p404", "p999"]
    dump(tmp/"bad", broken)
    error = run(p, "save", tmp/"first", tmp/"bad", "--request-id", "bad", error="超出选区")
    assert "--paragraphs 3" in error and "p404" in error and "p999" in error and "不存在" in error
    newer = "# 新增标题\n" + initial.replace("开门", "换锁").replace("第2集", "## 第二幕 · 出发\n\n第2集")
    note(p, PLAN, newer, "ep3-changed", 2)
    assert p.call("episode-context", number=1)["plan"]["text"] == "第01集 取钥匙"
    do_save = ["save", tmp/"first", tmp/"draft", "--request-id", "first"]
    assert "保存已核对 1" in run(p, *do_save)
    assert "已核回执" in run(p, *do_save)
    one = p.call("read", target=FIRST)
    assert one["draftReview"]["changed"] == []
    cited = run(p,"read","--number",1,"--sources")
    assert "原依据摘录 3/3" in cited and "p4 v1 ← b1_1 段4" in cited and "段3 " not in cited
    assert "原依据摘录" not in run(p,"read","--number",1)
    assert json.loads(one["object"]["fields"]["text"])["planning"]["version"] == 3
    context(2, "wrong", "--plan-lines", 4, 4, error="去掉")
    assert "规划 第2集 离开" in context(2, "cold")
    assert "保管钥匙" not in context(2, "cold2")
    context(2, "dup", "--plan-lines", 1, 1, error="去掉")
    note(p, PLAN, newer+"\n第2集 重复", "duplicate", 3)
    context(2, "dup", error="重复")
    note(p, PLAN, newer.replace("第2集", "第9集"), "gap", 4)
    context(2, "gap", error="未找到")
    note(p, PLAN, newer.replace("保管", "交出"), "related", 5)
    note(p, NOTE, "已下车", "changed", 1)
    assert sorted(p.call("episode-context", number=1)["current"]["draftReview"]["changed"]) == sorted([PLAN, NOTE])
    assert p.call("handoff")["draftProgress"]["review"] == [1]
    assert p.call("impact", workspace="both")["draftProgress"]["review"] == [1]
    assert "draftProgress" not in p.call("impact", workspace="creative")
    assert "依据已变" in run(p, "read", "--number", 1)
    assemble = ["assemble", tmp/"book", "--count", 1, "--title", "核对",
                "--record", "workspace/汇总.md", "--out", tmp/"bundle"]
    run(p, *assemble, error="汇总前请核对依据")
    assert not (tmp/"bundle").exists()
    context(1, "omitted", "--revise", 1, error="原稿笔记")
    assert NOTE in run(p,"read","--number",1,"--keys")
    assert "不再跟踪" in context(1, "drop", "--revise", 1, "--drop-note", NOTE)
    assert "交出钥匙" in context(1, "recheck", "--note", NOTE, "--revise", 1)
    revise = ["save", tmp/"recheck", tmp/"draft", "--request-id", "recheck"]
    run(p, *revise, error="--revise")
    assert "保存已核对 1 v2" in run(p, *revise, "--revise", 1)
    assert "已核回执" in run(p, *revise, "--revise", 1)
    assert p.call("read", target=FIRST, version=1)["hash"] == one["hash"]
    assert p.call("handoff")["draftProgress"]["review"] == []
    assert "预览通过" in run(p, *assemble)
    assert "保管钥匙" not in (tmp/"bundle").read_text()
    note(p, PLAN, newer.replace("保管", "交还"), "late", 6)
    p.request("submit", mode="create", requestId="late-submit", error="INPUT_CHANGED",
              productFile=str(tmp/"bundle"), basisFile=str(tmp/"book"))
    assert p.call("check")["verified"]


def config_discovery(root):
    """Resume an ending-first project, then introduce plans and a second brief."""
    from original_episodes import original
    from agent_workflow_edges import CFG
    cfg, other = "workspace/本季.json", "workspace/番外.json"
    p = Project(root/"ending-first")
    p.call("init", title="先写结局")

    def write(n, *options):
        context, draft = root/f"card-{n}", root/f"draft-{n}"
        run(p, "context", n, "--no-previous", *options, "--out", context)
        dump(draft, original(n))
        run(p, "save", context, draft, "--request-id", f"draft-{n}")

    def choose(*options, error=None):
        env = dict(ENV, STUDIO_SESSION=p.key) if p.key else ENV
        cmd = [STUDIO, "--skill", "choose", "screenplay", "--project", p.path, *options]
        r = subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=30)
        if error:
            assert r.returncode and error in r.stderr and not r.stdout, (r.stdout, r.stderr)
        else:
            assert not r.returncode, r.stderr
            return json.loads(r.stdout)

    with p.lock("agent/first"):
        note(p, cfg, '{"集数":3,"创作工具":{"编剧":"absent-writer"}}', "cfg")
        write(3, "--no-plan", "--config", cfg)

    p = Project(p.path)
    choose(error="absent-writer")
    handoff = p.call("handoff", after=0)
    assert handoff["config"]["id"] == cfg and "planProgress" not in handoff
    assert [c["id"] for c in handoff["planningChanges"]] == [cfg]
    assert p.call("episode-context", number=3)["config"]["id"] == cfg
    with p.lock("agent/resume"):
        choose("--use", "novel-to-screenplay", "--save", "pick")
        saved = p.call("read", target=cfg)["object"]
        assert saved["version"] == 2 and json.loads(saved["fields"]["text"]) == {
            "集数": 3, "创作工具": {"编剧": "novel-to-screenplay"}}
        p.request("read", target=CFG, error="NOT_FOUND")
        note(p, PLAN, "第1集 起因\n第2集 追问\n第3集 归来", "later")
        assert p.call("handoff")["planProgress"]["expected"] == 3
        write(1)
        ctx = p.call("episode-context", number=3)
        assert ctx["plan"]["id"] == PLAN and ctx["current"]["creativeBasis"]["noPlan"]
        assert not ctx["current"]["draftReview"]["needsReview"]
        bundle = root/"first-episode"
        run(p, "assemble", "--episodes", 1, "--title", "归来", "--record", "workspace/交稿.md", "--out", bundle)
        adopted = p.save(dict(mode="create", requestId="take", productFile=str(bundle)))["keys"]["e1"]
        second = "workspace/另稿.md"
        note(p, second, "第2集 另一个问题", "alternate")
        write(2, "--plan", second)
        handoff = p.call("handoff", limit=1)
        assert handoff["planningChoiceCount"] == 2 and handoff["config"]["id"] == cfg
        assert choose()["reason"] == "project"
        assert p.call("episode-context", number=2)["plan"]["id"] == second
        run(p, "context", 4, "--out", root/"missing-plan", error="--plan")
        assert p.call("episode-context", number=4, noPlan=True)["config"]["id"] == cfg
        note(p, other, '{"集数":1}', "other")
        write(4, "--no-plan", "--config", other)
        handoff = p.call("handoff", limit=1)
        assert "config" not in handoff and handoff["planningChoiceCount"] == 3
        before = handoff["through"]
        choose("--use", "novel-to-screenplay", "--save", "ambiguous", error="--config")
        run(p, "context", 5, "--no-plan", "--out", root/"ambiguous", error="--config")
        assert not (root/"ambiguous").exists() and p.call("brief")["through"] == before
        assert choose("--config", cfg)["reason"] == "project"
        ctx = p.call("episode-context", target=adopted)
        assert ctx["config"]["id"] == cfg and ctx["plan"]["id"] == PLAN
        assert ctx["current"]["creativeBasis"]["config"] == cfg
        assert "config" not in p.call("episode-context", number=5, noPlan=True, limit=1)
        assert p.call("episode-context", number=4)["config"]["id"] == other
        assert p.call("episode-context", number=4, config=cfg, noPlan=True)["config"]["id"] == cfg
        assert p.call("check")["verified"]


def six_episodes(tmp):
    p = Project(tmp/"six")
    p.call("init",title="断点")
    lengths = []
    with p.lock("agent/first"):
        long_book(p,tmp)
        first = "第01集 交付钥匙"
        plan = "\n".join([first, *[f"第{i}集 第{i}组" for i in range(2,7)]])
        note(p, PLAN, plan, "start-plan", 1)
    for n in range(1,7):
        if n==2:
            plan = "@约束 3,6 钥匙由甲保管\n"+plan
            with p.lock("agent/first"):
                note(p, PLAN, plan, "decision", 2)
        if n==4:
            with p.lock("human/editor"):
                plan = "# 编辑追加\n@约束 6 门锁已更换\n"+plan
                note(p, PLAN, plan, "manual-decision", 3)
            # Resume in another process with just the project and the book.
            p = Project(p.path)
            assert p.call("handoff")["draftProgress"]["firstMissing"]==4
            assert not p.call("handoff")["draftProgress"]["review"]
        opts = ["--paragraphs",f"{(n-1)*11+1}-{n*11}"]
        if n not in (1,4):
            opts.extend(["--seen",tmp/f"proof{n-1}"])
        card = tmp/f"card{n}"
        seen = run(p,"context",tmp/"book.json",n,*opts,"--out",card)
        assert ("钥匙由甲保管" in seen)==(n in (3,6))
        assert ("门锁已更换" in seen)==(n==6)
        assert ("配置 " in seen)==(n in (1,4))
        assert ("上集 " in seen)==(n==4)
        if n==4:
            assert "humanChanges" in seen
        lengths.append(len(seen.encode()))
        ep=episode(n)
        dump(tmp/f"episode{n}",ep)
        with p.lock("agent/first" if n<4 else "agent/second"):
            args = ["save",card,tmp/f"episode{n}","--request-id",f"save{n}"]
            run(p,*args,"--out",tmp/f"proof{n}")
            assert read(tmp/f"proof{n}")["number"]==n
    assert p.call("handoff")["draftProgress"]["saved"]==6
    assert not p.call("handoff")["draftProgress"]["review"]
    assert "预览通过" in run(p,"assemble",tmp/"book.json","--count",6,"--title","试验",
                             "--record","workspace/六集汇总.md","--out",tmp/"season")
    with p.lock("agent/second"):
        payload = dict(mode="edit",requestId="no-output",edits=[dict(target="workspace/lost.md",base=0,set=dict(text="核对"))])
        p.call("preview",**payload)
        # Discard the actual stdout from the writer, then start a new CLI.
        subprocess.run([STUDIO,p.path,"submit",json.dumps(payload)],env=dict(ENV,STUDIO_SESSION=p.key),
                       check=True,stdout=subprocess.DEVNULL,timeout=30)
        proof = p.call("receipt",requestId="no-output")["record"]
        assert p.request("submit",**payload)==proof
        assert p.call("read",target="workspace/lost.md")["object"]["version"]==1
    print("六集 context 输出 UTF-8 字节，含首次、三集后新进程恢复和第六集约束",lengths)


def scopes(root):
    """Only the actual inputs follow a draft, regardless of output scope."""
    from original_episodes import original
    cfg, plan = "workspace/本季.json", "workspace/本季.md"
    p = Project(root/"scope")
    p.call("init",title="局部依据")
    with p.lock("agent/plan"):
        note(p,cfg,'{"用户要求":{"集数":"6集"}}',"cfg")
        long_rule = "@约束 1 , 2 " + "留"*10001 + "尾"
        first = "印章归甲。\n# 第一集：见面\n第2集的钥匙交给了甲。\n第2集 领钥匙"
        outline = first+"\n"+long_rule+"\n@约束 3，4 仅供后续\n@约束 5"
        note(p,plan,outline,"plan")
        note(p,NOTE,"甲不知情\n乙有伤","memory")
        meta = p.call("handoff",config=cfg,plan=plan)["planProgress"]
        assert meta["expected"]==6 and meta["gaps"]==[[3,6]]
        assert meta["constraintIssueCount"]==1 and meta["preambleLines"]==[1,1]
        assert p.call("episode-context",number=2,config=cfg,plan=plan)["plan"]["constraintLines"]==[5]
        run(p,"context",1,"--config",cfg,"--plan",plan,"--note-lines",NOTE,1,9,
            "--out",root/"bad-scope",error="笔记行号")
        info = run(p,"context",1,"--config",cfg,"--plan",plan,"--note-lines",NOTE,1,1,"--out",root/"scoped")
        assert long_rule in info and "仅供后续" not in info and "总纲" in info
        assert "甲不知情" in info and "乙有伤" not in info and "第2集的钥匙" in info
        note(p,NOTE,"甲不知情\n乙无伤","unrelated",1)
        note(p,cfg,'{"用户要求":{"集数":"6集"},"导出说明":"横排"}',"delivery",1)
        dump(root/"text",original(1))
        save = ["save",root/"scoped",root/"text","--cite","b1_1",NOTE,"--request-id","first"]
        run(p,*save,"--out",root/"seen")
        whole = run(p,"context",2,"--note",NOTE,"--seen",root/"seen","--out",root/"whole")
        assert "甲不知情" in whole and "乙无伤" in whole
        assert p.call("handoff")["planProgress"]["config"]==cfg
        assert p.call("handoff",after=0)["planningChangeCount"]==3
        assert p.call("episode-context",number=2)["plan"]["id"]==plan
        assert "乙无伤" not in run(p,"read","--number",1,"--sources")
        row, = p.call("episode-context",memory=NOTE)["items"]
        assert row["lines"]==[1,1] and row["keys"]==["b1_1"]
        choose = [STUDIO,"--skill","choose",
                  "storyboard","--project",p.path,"--use","screenplay-to-storyboard"]
        subprocess.run([*choose,"--save","director"],capture_output=True,check=True,
                       env=dict(ENV,STUDIO_SESSION=p.key))
        current = json.loads(p.call("read",target=cfg)["object"]["fields"]["text"])
        assert current["创作工具"]["导演"]=="screenplay-to-storyboard"
        note(p,NOTE,"甲不知情\n乙病愈","next",2)
        note(p,plan,outline.replace("印章归甲","印章归乙"),"preamble",1)
        state = p.call("handoff")["draftProgress"]
        assert state["preambleChanged"]==[1] and not state["review"]
        assert "已核回执" in run(p,*save)
        assert "预览通过" in run(p,"assemble","--title","见面","--count",1,"--record","workspace/汇总.md","--out",root/"assembled")
        note(p,NOTE,"甲已得知\n乙病愈","actual",3)
        assert p.call("read",target=FIRST)["draftReview"]["changed"]==[NOTE]
        current["用户要求"]["交稿说明"]="主角换人"
        note(p,cfg,json.dumps(current,ensure_ascii=False),"requirement",3)
        assert sorted(p.call("read",target=FIRST)["draftReview"]["changed"])==sorted([NOTE,cfg])
        note(p,plan,outline+"\n@约束 * 每集生效","global",2)
        assert plan in p.call("read",target=FIRST)["draftReview"]["changed"]
        assert p.call("check")["verified"]

    p = Project(root/"free")
    p.call("init",title="按行")
    with p.lock("agent/plan"):
        note(p,cfg,'{"集数":"待定"}',"cfg")
        note(p,plan,"打开盒子\n留待后集","plan")
        run(p,"context",1,"--plan-lines",1,1,"--plan",plan,"--config",cfg,"--out",root/"by-line")
        note(p,plan,"打开盒子\n下一集","future",1)
        run(p,"save",root/"by-line",root/"text","--request-id","save")
        note(p,plan,"打开盒子\n更远的集","future2",2)
        assert not p.call("handoff")["draftProgress"]["review"]
        note(p,plan,"关上盒子\n下一集","active",3)
        assert p.call("handoff")["draftProgress"]["review"]==[1]


if __name__ == "__main__":
    with TemporaryDirectory(prefix="studio-plans-") as directory:
        tmp = Path(directory)
        project = Project(tmp/"project")
        project.call("init", title="规划测试")
        with project.lock("agent/test"):
            check(project, tmp)
        config_discovery(tmp)
        scopes(tmp)
        six_episodes(tmp)
    print("按集定位、约束、选区诊断、规划影响、修订、核验及汇总过期保护通过")
