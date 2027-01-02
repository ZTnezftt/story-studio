"""Short-drama cues are opt-in observations, never a content acceptance rule."""
from pathlib import Path
from tempfile import TemporaryDirectory
import zipfile
import json

from agent_workflow import Project, dump, note, run, workflow
from agent_workflow_edges import CFG, PLAN
from original_episodes import original

timing = workflow.episode_timing
preset = dict(short_drama=True)


def episode(n, size):
    ep = original(n)
    scene = ep["scenes"][0]
    scene["blocks"] = [dict(key=f"a{n}", kind="action", text="合上门。")]
    if size:
        scene["blocks"].append(dict(key=f"b{n}", kind="dialogue", speaker="甲", text="看"*size+"！"))
    return ep


def shot_trials():
    ep = episode(1, 0)
    shots = [dict(key="m1", duration=1, action="侧脸"),
             dict(key="m2", duration=4, audio=[dict(text="刘叔，开车。别让她上来了，挤死了。")])]
    plan = timing.stats(ep, shots, target_ms=5000, trial_ms=5000)
    assert plan["pauseReview"] == [2] and "--shot-trial-ms" in timing.summary(plan)
    assert plan["timeline"][1]["pauseMarks"] == 3 and plan["spokenChars"] == 13
    assert not plan["warnings"] and "shotTrialMs" not in plan["timeline"][1]
    # Synthetic readings. No duration is inferred from the number of marks.
    for reading in (5000, 4000, 3500):
        result = timing.stats(ep, shots, target_ms=5000, shot_trials={"m2": reading})
        row = result["timeline"][1]
        assert row["shotTrialMs"] == reading and row["shotTrialDifferenceMs"] == reading - 4000
        assert result["differenceMs"] == 0 and row["endMs"] == 5000 and "pauseReview" not in result
        assert bool(result["warnings"]) == (reading > 4000)
        assert timing.summary(result).count(f"含停顿试读 {reading} 毫秒") == 1
        if reading > 4000:
            assert "超出镜长 1000 毫秒" in timing.summary(result)
    del shots[1]["duration"]
    result = timing.stats(ep, shots, shot_trials={"m2": 5000})
    assert "shotTrialDifferenceMs" not in result["timeline"][1] and "镜长未填" in timing.summary(result)
    assert "durationMs" not in result and "shotTrialMs" not in str(shots)
    assert timing.pause_marks("“12:30，3.5 公里？！”") == 1
    assert timing.pause_marks("花了 1,000.50 元。") == 0
    assert timing.pause_marks("等等……“谁？！” 你！") == 2
    assert timing.pause_marks("……等等。") == 0
    # Silent shots and generated display numbers cannot identify a reading.
    for key in ("m1", "#02"):
        try:
            timing.stats(ep, [shots[0], dict(audio=shots[1]["audio"])], shot_trials={key: 1000})
        except ValueError as exc:
            assert "--shot-trial-ms" in str(exc)
        else:
            raise AssertionError(key)
    cues = [["来。"], ["来……"], ["快。", "走！"], ["听...走。"]]
    report = timing.stats(ep, [dict(duration=1, audio=[dict(text=t) for t in texts]) for texts in cues])
    assert report["pauseReview"] == [2, 3, 4]


def boundaries():
    for size in (0, 90, 179, 180, 240, 281):
        stats = timing.stats(episode(1,size), **preset)
        assert stats == timing.stats(episode(1,size))
        assert stats == dict(key=episode(1,size)["key"], dialogueChars=size, narrationChars=0,
                             spokenChars=size, warnings=[])
        report = timing.stats(episode(1,size), target_ms=30000, **preset)
        assert sum(b["spokenChars"] for b in report.pop("spokenBlocks")) == size
        assert report == dict(stats, targetMs=30000)
        for elapsed in (23000, 30000, 46000):
            trial=timing.stats(episode(1,size), target_ms=30000, trial_ms=elapsed)
            assert trial["trialDifferenceMs"]==elapsed-30000 and not trial["warnings"]
    rows = {i:timing.stats(episode(i,90), **preset) for i in range(1,11)}
    window = timing.pace_window(rows,1,10)
    assert window["meanChars"]==90 and not window["warnings"]
    partial = timing.pace_window(rows,2,11)
    assert partial["missing"]==[11] and "meanChars" not in partial and partial["warnings"]
    shots = [dict(key="m1",duration=1,action="侧脸",move="固定"),
             dict(key="m2",duration=.001,action="侧脸",move="左摇",audio=[dict(speaker="甲",text="看"*281),
                                                           dict(speaker="旁白",text="B2……走！")])]
    plain = timing.stats(episode(1,281),shots)
    assert not plain["warnings"] and "pace" not in plain
    row = timing.stats(episode(1,281),shots,**preset)
    assert row["matchingPictureText"]==[["m1","m2"]] and not row["warnings"]
    assert row["durationMs"]==1001 and row["voicedShots"]==1 and "targetMs" not in row
    assert row["timeline"][1]==dict(key="m2",number=2,
                                    spokenChars=284,pauseMarks=1,durationMs=1,startMs=1000,endMs=1001)
    for field in ("readMs","overrunShots","requiredCharsPerSecond","charsPerSecond","readGapMs","pauseShots"):
        assert field not in json.dumps(row)
    assert timing.stats(episode(1,281),shots,target_ms=60000)["differenceMs"]==-58999
    silent = timing.stats(episode(1,0),shots[:1],**preset)
    assert silent["voicedShots"]==silent["spokenChars"]==0 and not silent["warnings"]
    narration = episode(1,5)
    narration["scenes"][0]["blocks"][-1]["kind"]="narration"
    assert timing.stats(narration)["narrationChars"]==5
    own = timing.stats(narration, [dict(duration=3600,audio=[dict(speaker="甲",text="看"*5,note="旁白")])])
    assert own["spokenChars"]==5 and not own["warnings"]
    assert "dialogueChars" not in own and "narrationChars" not in own
    assert timing.stats(narration,shots,target_ms=999)["longShots"]==["m1"]
    del shots[0]["duration"]
    missing = timing.stats(episode(1,0),shots,target_ms=60000)
    assert missing["untimedShots"]==[1] and missing["knownDurationMs"]==1
    assert not {"differenceMs","durationMs"} & missing.keys()
    assert not {"startMs","endMs"} & missing["timeline"][1].keys()


def verify(root):
    p=Project(root/"project")
    p.call("init",title="片长复核")
    with p.lock("agent/author"):
        note(p,CFG,'{"集数":11}',"cfg")
        note(p,PLAN,"\n".join(f"第{i}集 开门" for i in range(1,12)),"plan")
        sizes = [200]*9+[0, 222]
        for i, size in enumerate(sizes,1):
            ctx, ep = root/f"ctx{i}", root/f"ep{i}"
            run(p,"context",i,"--out",ctx)
            dump(ep,episode(i,size))
            args = ["save",ctx,ep,"--request-id",f"draft{i}","--short-drama"]
            if i==10:
                args.extend(["--review-from",1])
            if i==2:
                args.extend(["--target-ms",60000,"--trial-ms",70250])
            if i==1:
                run(p,*args,"--review-from",2,error="--review-from")
                run(p,*args,"--trial-ms",0,error="--trial-ms")
            proof = json.loads(run(p,*args,"--format","json"))
            if i==2:
                assert proof["timing"]["trialDifferenceMs"]==10250
                assert proof["timing"]["spokenBlocks"]==[dict(key="b2",kind="dialogue",spokenChars=200)]
                trial = run(p,"read","--number",2,"--trial-ms",54000,"--target-ms",60000)
                assert "相差 -6000 毫秒" in trial and "整集试读 54000" in trial
            assert proof["timing"]["spokenChars"]==size
            payload = json.loads(p.call("read",target=workflow.draft_path(i))["object"]["fields"]["text"])
            assert set(payload)=={"episode","planning"} and payload["episode"]==episode(i,size)
            if i==10:
                window = proof["paceWindow"]
                assert window["at"]==proof["commit"] and window["spokenChars"]==sizes[:10]
                assert window["meanChars"]==180 and not window["warnings"]
                assert "均值180" in run(p,*args)
                summary = run(p,"read","--number",10,"--short-drama")
                assert "均值180.0字，范围0–200字" in summary and "已存试读 1/10" in summary
                assert "范围未标1" in summary and "逐集发声（字） "+"、".join(map(str,sizes[:10])) in summary
            else:
                assert "paceWindow" not in proof
        assert "均值222" in run(p,"read","--number",11,"--review-from",11)
        assert "第1至11集 均值183.8" in run(p,"read","--number",11,"--short-drama")
        assert "第9至11集 均值140.7" in run(p,"read","--number",11,"--review-from",9)
        before = p.call("brief")["through"]
        assemble = ["assemble","--title","片长复核","--count",11,"--record","workspace/report.md"]
        run(p,*assemble,"--out",root/"bad","--tail-from",12,error="--tail-from")
        run(p,*assemble,"--out",root/"plain")
        run(p,*assemble,"--out",root/"rate","--chars-per-second",4,error="--chars-per-second")
        assert not (root/"rate").exists()
        custom = run(p,*assemble,"--out",root/"custom","--target-ms",50000)
        assert "单集目标 50000 毫秒" in custom and "估读" not in custom and "均值" not in custom
        run(p,*assemble,"--out",root/"oversize","--short-drama","--target-ms","1"+"0"*400,
            error="超出可精确表示")
        text = run(p,*assemble,"--out",root/"quality","--short-drama","--tail-from",10)
        assert "收尾 第10至11集 均值111" in text and "占成稿 2/11 集（18.2%）" in text and "均值183.8" in text, text
        assert "收尾超过" not in text
        assert "占成稿 10/11 集" in run(p,*assemble,"--out",root/"tail","--tail-from",2)
        assert "逐集复核" not in text and "估读" not in text and "单集目标" not in text, text
        assert (root/"plain").read_bytes()==(root/"quality").read_bytes()==(root/"custom").read_bytes()
        assert p.call("brief")["through"]==before
        # Revision after the tenth save cannot change the historical segment.
        ctx, ep = root/"revise", root/"updated"
        run(p,"context",1,"--revise",1,"--out",ctx)
        dump(ep,episode(1,320))
        run(p,"save",ctx,ep,"--revise",1,"--request-id","longer")
        assert "均值192" in run(p,"read","--number",10,"--short-drama")
        observed = window.pop("episodes")
        expected = [dict(number=i, spokenChars=size, subtitleChars=0, cast=["甲", "乙"]) for i, size in enumerate(sizes[:10], 1)]
        expected[1]["trialMs"] = 70250
        assert observed == expected
        assert workflow.draft_window(p.request,10,window["at"],preset)==window
        partial = workflow.draft_window(p.request,10,window["at"]-1,preset)
        assert partial["missing"]==[10] and "meanChars" not in partial


def stage_review(root):
    """Use stored drafts, never a transient read override or an unselected episode."""
    p = Project(root / "stage")
    p.call("init", title="跨集复盘")
    with p.lock("agent/manager"):
        note(p, CFG, '{"集数":4}', "cfg")
        note(p, PLAN, "第1集 返程\n第2集 回忆\n第3集 车票\n第4集 出发", "plan")
        for i in (1, 2, 3):
            ctx, src = root / f"c-stage{i}", root / f"stage{i}"
            ep = episode(i, i)
            flags = []
            if i == 1:
                flags = ["--trial-ms", 9000, "--trial-scope", "speech"]
            if i == 2:
                # Second scene is the busiest. Ignore punctuation, whitespace, emoji and sound.
                ep["scenes"][0]["blocks"].append(dict(key="early", kind="subtitle", text="车票"))
                ep["scenes"].append(dict(key="late", blocks=[
                    dict(key="sub1", kind="subtitle", text="A 17：北站！🌧️"),
                    dict(key="sub2", kind="subtitle", text="明早"),
                    dict(key="voice", kind="narration", text="到站啦。", speaker="甲"),
                    dict(key="noise", kind="sound", text="车铃")]))
                flags = ["--scene-ms", "late", 17000, "--trial-ms", 44000, "--trial-scope", "performance"]
            if i == 3:
                ep["scenes"][0]["blocks"].append(dict(key="end", kind="subtitle", text="终点"))
                flags = ["--review-from", 1]
            run(p, "context", i, "--out", ctx)
            dump(src, ep)
            save = ["save", ctx, src, "--request-id", f"stage{i}", *flags]
            view = run(p, *save)
            assert view.startswith(f"保存已核对 {i} ") and ("逐集发声" in view) == (i == 3)
        window = json.loads(run(p, *save, "--format", "json"))["paceWindow"]
        peak = dict(scene=2, subtitleChars=7, longestBlockChars=5, spokenChars=3, budgetMs=17000, subtitleCharsPerSecond=7/17)
        assert window["episodes"][1] == dict(number=2, spokenChars=5, subtitleChars=9, peakScene=peak, denseScene=peak,
                                             cast=["甲", "乙"], missingCastScenes=[2], unbudgetedSubtitleScenes=1,
                                             trialMs=44000, trialScope="performance")
        assert "budgetMs" not in window["episodes"][2]["peakScene"]
        assert "已存试读 2/3（纯发声1，完整排演1，范围未标0）" in view
        assert view.count("第2集共9字，第2场7字（单块最长5字，同场发声3字，场次预算17000毫秒，字幕0.41字/秒）") == 1
        assert "2个字幕场次未填预算，密度未知" in view
        start = p.call("brief")["through"]
        assert "逐集发声" not in run(p, "read", "--number", 3)
        read = run(p, "read", "--number", 3, "--review-from", 2, "--scene-ms", "s3", 9000,
                   "--trial-ms", 10000, "--trial-scope", "speech")
        assert "均值4.0字，范围3–5字" in read and "逐集发声（字） 5、3" in read
        assert "已存试读 1/2（纯发声0，完整排演1" in read and "场次预算未填" in read
        assert "第3集共2字" in read and "车票" not in read and "逐集出场表" not in read
        cast = run(p, "read", "--number", 3, "--review-from", 2, "--keys")
        assert "第2集 甲、乙（第2场未填）\n第3集 甲、乙" in cast and "第1集 甲、乙" not in cast
        base = ["assemble", "--title", "复盘", "--record", "workspace/对照.md", "--episodes", "3,2"]
        run(p, *base, "--out", root/"stage-plain")
        selected = run(p, *base, "--short-drama", "--out", root/"stage-checked")
        assert "成稿位置 第1至2集" in selected and "逐集发声（字） 3、5" in selected
        assert "第2集共9字" in selected and "已存试读 1/2" in selected
        assert (root/"stage-plain").read_bytes() == (root/"stage-checked").read_bytes()
        tail = run(p, "assemble", "--first", 2, "--count", 2, "--tail-from", 3, "--title", "复盘",
                   "--record", "workspace/尾段.md", "--out", root/"stage-tail")
        assert "第2集共9字" not in tail and "第3集共2字" in tail and "已存试读 0/1" in tail
        assert p.call("brief")["through"] == start

        # A revision drops stale trial and scene data while leaving the old receipt intact.
        run(p, "context", 2, "--revise", 1, "--out", root/"stage-revise")
        dump(src, episode(2, 6))
        run(p, "save", root/"stage-revise", src, "--revise", 1, "--request-id", "changed")
        now = run(p, "read", "--number", 3, "--review-from", 2)
        assert "逐集发声（字） 6、3" in now and "已存试读 0/2" in now and "第2集共9字" not in now
        assert "17000" not in now and "44000" not in now and p.call("check")["verified"]


def scene_budgets(root):
    """A budget is an estimate on this script, distinct from two kinds of trial and a cut."""
    p = Project(root / "budgets")
    p.call("init", title="按场复核")
    ep = episode(1, 12)
    ep["scenes"] += episode(2, 0)["scenes"]  # silent action, no speech
    with p.lock("agent/manager"):
        note(p, CFG, '{"集数":1}', "cfg")
        note(p, PLAN, "第1集 门口", "plan")
        ctx, src = root/"budget-ctx", root/"budget-source"
        run(p, "context", 1, "--out", ctx)
        dump(src, ep)
        start = p.call("brief")["through"]
        save = ["save", ctx, src, "--request-id", "budget", "--target-ms", 60000]
        for extra in (["--scene-ms", "none", 10], ["--scene-ms", "s1", 0],
                      ["--scene-ms", "s1", 1, "--scene-ms", "s1", 2],
                      ["--scene-ms", "s1", timing.MAX_MS, "--scene-ms", "s2", 1],
                      ["--trial-scope", "speech"]):
            run(p, *save, *extra, error=extra[0])
        assert p.call("brief")["through"] == start
        trial = ["--trial-ms", 42000, "--trial-scope", "speech"]
        scene_times = ["--scene-ms", "s1", 45000, "--scene-ms", "s2", 20000]
        proof = json.loads(run(p, *save, *trial, *scene_times, "--format", "json"))
        row = proof["timing"]
        assert row["budget"]["durationMs"] == 65000 and row["budget"]["differenceMs"] == 5000
        assert row["trialScope"] == "speech" and row["trialDifferenceMs"] == -18000
        assert "不能据此" in row["reviewHint"] and "预算超出" in row["budget"]["reviewHint"]
        assert "已核回执" in run(p, *save, *trial, *scene_times)
        view = run(p, "read", "--number", 1, "--trial-ms", 47000, "--trial-scope", "performance",
                   "--scene-ms", "s1", 21000)
        assert "完整排演短于" in view and "待补场次预算 s2" in view and "预算与目标相差" not in view
        view = run(p, "read", "--number", 1, "--scene-ms", "s1", 70000)
        assert "已填部分已超目标 10000" in view
        bundle = root / "season-budget"
        review = run(p, "assemble", "--count", 1, "--title", "交稿", "--record", "workspace/交稿.md",
                     "--out", bundle)
        assert "第1集" in review and "纯发声试读 42000" in review and "场次预算 65000" in review
        saved = p.save(dict(mode="create", requestId="adopt", productFile=str(bundle)))
        target = saved["keys"]["e1"]
        historical = p.call("checkout", target=target)
        assert "场次预算 65000" in run(p, "read", "--target", target)
        archive = root / "budget.zip"
        p.call("export", format="zip", output=str(archive), checklist=True)
        with zipfile.ZipFile(archive) as z:
            for raw in [bundle.read_bytes(), json.dumps(historical).encode(), *(z.read(n) for n in z.namelist())]:
                for private in (b"sceneMs", b"budget", b"trialMs", b"42000", b"65000", b"episodeHash"):
                    assert private not in raw
        p.save(dict(requestId="edit", mode="edit", edits=[p.edit(saved["keys"]["a2"], dict(text="转身。"))]))
        report = run(p, "read", "--target", target)
        assert "目标 60000" in report and "旧版场次预算未套用" in report and "旧版试读未套用" in report
        assert "65000" not in report and "42000" not in report
        assert "场次预算 65000" in run(p, "read", "--number", 1)
        assert p.call("check")["verified"]
    incomplete = timing.stats(ep, [dict(duration=72), {}], target_ms=60000)
    assert incomplete["knownOverTargetMs"] == 12000 and "differenceMs" not in incomplete
    assert "时长未知" in timing.summary(incomplete)
    for ms in (54000, 60000, 78000):
        stats = timing.stats(ep, target_ms=60000, scene_ms={"s1": 40000, "s2": ms-40000})
        assert stats["budget"]["differenceMs"] == ms - 60000 and "trialMs" not in stats
        assert "尚无试读" in timing.summary(stats)


def trial_handoff(root):
    """Exercise the two high-density sizes with supplied test times, never recordings."""
    p=Project(root/"trial")
    p.call("init",title="试读交接")
    with p.lock("agent/author"):
        note(p, CFG, '{"集数":2}', "cfg")
        note(p, PLAN, "第1集 开门\n第2集 离开", "plan")
        for i, count, trial in ((1,228,54000),(2,335,70250)):
            ctx, src = root/f"card{i}", root/f"episode{i}"
            run(p,"context",i,"--out",ctx)
            dump(src,episode(i,count))
            req=["save",ctx,src,"--request-id",f"timed{i}","--target-ms",60000,"--trial-ms",trial]
            proof=json.loads(run(p,*req,"--format","json"))
            assert proof["timing"]["spokenChars"]==count
            assert proof["timing"]["trialDifferenceMs"]==trial-60000
            assert "已核回执" in run(p,*req)
            assert f"整集试读 {trial}" in run(p,"read","--number",i)
            assert f"相差 {trial-50000:+d}" in run(p,"read","--number",i,"--target-ms",50000)
        # Updating only the measured time does not invalidate a successor.
        run(p,"context",1,"--revise",1,"--out",root/"recheck")
        run(p,"save",root/"recheck",root/"episode1","--request-id","again","--revise",1,
            "--target-ms",60000,"--trial-ms",55000)
        assert not p.call("handoff")["draftProgress"]["review"]
        assert "整集试读 55000" in run(p,"read","--number",1)
        bundle=root/"season"
        run(p,"assemble","--count",2,"--title","试读","--record","workspace/剧本汇总.md","--out",bundle)
        assert b"trialMs" not in bundle.read_bytes() and b"55000" not in bundle.read_bytes()
        saved=p.call("submit",mode="create",requestId="adopted",productFile=str(bundle))
        for i, count, trial, total in ((1,228,55000,74800),(2,335,70250,107900)):
            ep=saved["keys"][f"e{i}"]
            basis=p.call("episode-context",target=ep)["current"]["creativeBasis"]
            assert basis["draftTrial"]["trialMs"]==trial
            assert "trialMs" not in json.dumps(p.call("checkout",target=ep))
            shots=[dict(key="voice",action="门口",duration=total/1000,
                        audio=[dict(speaker="甲",text="看"*count+"！")])]
            cut = p.call("submit", requestId=f"board{i}", mode="create", basis=p.call("checkout",target=ep)["basis"],
                         product=dict(format="storyboard/2",scenes=[dict(scene="门口",shots=shots)]))
            report=run(p,"read","--target",ep)
            assert f"整集试读 {trial}" in report and f"相差 {trial-60000:+d}" in report,report
            assert f"分镜 {total}" in report and f"相差 {total-60000:+d}" in report,report
        archive=root/"public.zip"
        p.call("export",format="zip",output=str(archive),checklist=True)
        with zipfile.ZipFile(archive) as z:
            for name in z.namelist():
                for private in (b"targetMs",b"trialMs",b"55000",b"70250",b"episodeHash",b"draftTrial"):
                    assert private not in z.read(name)
        p.save(dict(requestId="replace", mode="edit", edits=[p.edit(saved["keys"]["b2"],dict(text="改过的台词"))]))
        review=run(p,"read","--target",ep)
        assert "目标 60000" in review and "相差 +47900" in review and "分镜计划超出" in review
        assert "旧版试读未套用" in review and "整集试读 70250" not in review
        assert "整集试读 55000" in run(p,"read","--target",saved["keys"]["e1"])
        assert "整集试读 70250" in run(p,"read","--number",2)
        assert "试读短于" in run(p,"read","--number",1)
        # Only the new cut changes. Old exports and the unrelated episode keep their original values.
        basis = p.call("checkout", target=ep)["basis"]
        patch = p.edit(cut["keys"]["voice"], dict(duration=60, audio=[dict(speaker="甲", text="改过的台词")]))
        p.save(dict(mode="rebind", target=cut["id"], basis=basis, baseAt=basis["at"], edits=[patch],
                    requestId="adjust", confirm=True))
        for when, total in (({"at": basis["at"]}, 107900), ({}, 60000)):
            data = p.call("shot-context", target=cut["id"], targetMs=60000, **when)["items"][0]["timing"]
            assert (data["durationMs"], data["differenceMs"]) == (total, total - 60000)
            assert p.call("export", target=cut["id"], format="shotlist", **when)["durationMs"] == total
        revised = run(p,"read","--target",ep)
        assert "分镜 60000" in revised and "整集试读 70250" not in revised and "107900" not in revised
        assert "分镜 74800" in run(p,"read","--target",saved["keys"]["e1"])
        # A target can outlive a trial or exist without one. Read overrides are transient.
        for rev, flags, goal in [(1,[],60000),(2,["--target-ms",65000],65000),(3,["--clear-target"],None)]:
            ctx=root/f"change{rev}"
            run(p,"context",2,"--revise",rev,"--out",ctx)
            dump(src,episode(2,290))
            args=["save",ctx,src,"--request-id",f"new{rev}","--revise",rev]
            if rev==1:
                run(p,*args,"--clear-target","--target-ms",65000,error="--clear-target")
            run(p,*args,*flags)
            assert "已核回执" in run(p,*args,*flags)
            now=run(p,"read","--number",2)
            assert "70250" not in now
            if goal is None:
                assert "目标 " not in now
            else:
                assert f"目标 {goal}" in now and "尚无试读" in now
        assert "目标 60000" in run(p,"read","--target",ep)
        assert p.call("check")["verified"]

if __name__=="__main__":
    shot_trials()
    boundaries()
    with TemporaryDirectory() as folder:
        verify(Path(folder))
        stage_review(Path(folder))
        trial_handoff(Path(folder))
        scene_budgets(Path(folder))
    print("Neutral speech counts, ten drafts, actual ending, silent action and history OK")
