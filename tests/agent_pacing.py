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
                assert "均值180" in run(p,"read","--number",10,"--short-drama")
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
        assert workflow.draft_window(p.request,10,window["at"],preset)==window
        partial = workflow.draft_window(p.request,10,window["at"]-1,preset)
        assert partial["missing"]==[10] and "meanChars" not in partial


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
            p.call("submit",requestId=f"board{i}",mode="create",basis=p.call("checkout",target=ep)["basis"],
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
        trial_handoff(Path(folder))
    print("Neutral speech counts, ten drafts, actual ending, silent action and history OK")
