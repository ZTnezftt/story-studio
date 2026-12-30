"""Short-drama cues are opt-in observations, never a content acceptance rule."""
from pathlib import Path
from tempfile import TemporaryDirectory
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


def boundaries():
    for size in (0, 90, 179, 180, 240, 281):
        stats = timing.stats(episode(1,size), **preset)
        assert stats == timing.stats(episode(1,size))
        assert stats == dict(key=episode(1,size)["key"], dialogueChars=size, narrationChars=0,
                             spokenChars=size, warnings=[])
        assert timing.stats(episode(1,size), target_ms=30000, **preset)==dict(stats, targetMs=30000)
    rows = {i:timing.stats(episode(i,90), **preset) for i in range(1,11)}
    window = timing.pace_window(rows,1,10)
    assert window["meanChars"]==90 and not window["warnings"]
    partial = timing.pace_window(rows,2,11)
    assert partial["missing"]==[11] and "meanChars" not in partial and partial["warnings"]
    shots = [dict(key="m1",duration=1,action="侧脸"),
             dict(key="m2",duration=.001,action="侧脸",audio=[dict(speaker="甲",text="看"*281),
                                                           dict(speaker="旁白",text="B2……走！")])]
    plain = timing.stats(episode(1,281),shots)
    assert not plain["warnings"] and "pace" not in plain
    row = timing.stats(episode(1,281),shots,**preset)
    assert row["pace"]==dict(repeatedPictures=[["m1","m2"]]) and len(row["warnings"])==1
    assert row["durationMs"]==1001 and row["voicedShots"]==1 and "targetMs" not in row
    assert row["timeline"][1]==dict(key="m2",number=2,dialogueChars=281,narrationChars=3,
                                    spokenChars=284,durationMs=1,startMs=1000,endMs=1001)
    for field in ("readMs","overrunShots","requiredCharsPerSecond","charsPerSecond","readGapMs","pauseShots"):
        assert field not in json.dumps(row)
    assert timing.stats(episode(1,281),shots,target_ms=60000)["differenceMs"]==-58999
    silent = timing.stats(episode(1,0),shots[:1],**preset)
    assert silent["voicedShots"]==silent["spokenChars"]==0 and not silent["warnings"]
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
            proof = json.loads(run(p,*args,"--format","json"))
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
        assert "均值222" in run(p,"read","--number",11,"--short-drama")
        before = p.call("brief")["through"]
        assemble = ["assemble","--title","片长复核","--count",11,"--record","workspace/report.md"]
        run(p,*assemble,"--out",root/"bad","--tail-from",10,error="--short-drama")
        run(p,*assemble,"--out",root/"plain")
        run(p,*assemble,"--out",root/"rate","--chars-per-second",4,error="--chars-per-second")
        assert not (root/"rate").exists()
        custom = run(p,*assemble,"--out",root/"custom","--target-ms",50000)
        assert "单集目标 50000 毫秒" in custom and "估读" not in custom and "均值" not in custom
        run(p,*assemble,"--out",root/"oversize","--short-drama","--target-ms","1"+"0"*400,
            error="超出可精确表示")
        text = run(p,*assemble,"--out",root/"quality","--short-drama","--tail-from",10)
        assert "收尾 第10至11集 均值111" in text and "收尾超过15%" in text and "均值180" in text, text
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


if __name__=="__main__":
    boundaries()
    with TemporaryDirectory() as folder:
        verify(Path(folder))
    print("Neutral speech counts, ten drafts, actual ending, silent action and history OK")
