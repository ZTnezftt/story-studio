"""Short-drama cues are opt-in observations, never a content acceptance rule."""
from pathlib import Path
from tempfile import TemporaryDirectory
import json

from agent_workflow import Project, dump, note, run, workflow
from agent_workflow_edges import CFG, PLAN
from original_episodes import original

timing = workflow.episode_timing
preset = dict(rate=4, target_ms=60000, short_drama=True)


def episode(n, size):
    ep = original(n)
    scene = ep["scenes"][0]
    scene["blocks"] = [dict(key=f"a{n}", kind="action", text="合上门。")]
    if size:
        scene["blocks"].append(dict(key=f"b{n}", kind="dialogue", speaker="甲", text="看"*size+"！"))
    return ep


def boundaries():
    assert "pace" not in timing.estimate(episode(1,150))
    stats = timing.estimate(episode(1,179), **preset)
    assert stats["spokenChars"] == 179 and stats["pace"]["targetRange"] == [200,240] and stats["warnings"]
    assert timing.estimate(episode(1,179), short_drama=True)==stats
    assert not timing.estimate(episode(1,180), **preset)["warnings"]
    half = timing.estimate(episode(1,90), **dict(preset,target_ms=30000))
    assert half["pace"] == dict(episodeFloor=90, windowFloor=95, targetRange=[100,120])
    rows = {i:timing.estimate(episode(i,190), **preset) for i in range(1,11)}
    assert not timing.pace_window(rows,1,10)["warnings"]
    partial = timing.pace_window(rows,2,11)
    assert partial["missing"]==[11] and "meanChars" not in partial
    shots = [dict(key="m1",duration=1,action="侧脸"),
             dict(key="m2",duration=10.5,action="侧脸",audio=[dict(speaker="甲",text="看"*40)])]
    row = timing.estimate(episode(1,40),shots,**preset)
    assert "oneBlockPerShot" not in row["pace"] and row["pace"]["repeatedPictures"]==[["m1","m2"]]
    assert row["pace"]["readGapMs"]==1500 and not any("15%" in w for w in row["warnings"])
    shots[1]["duration"]=10.8
    assert not timing.estimate(episode(1,40),shots,**preset)["pace"]["pauseShots"]
    shots[1]["duration"]=10.801
    row = timing.estimate(episode(1,40),shots,**preset)
    assert row["pace"]["pauseShots"]==["m2"] and any("15%" in w for w in row["warnings"])
    shots[1]["audio"][0]["text"]="看"*60
    fast = timing.estimate(episode(1,60),shots,**preset)
    assert fast["overrunShots"]==[dict(key="m2",number=2,excessMs=4199)] and any("整集估读" in w for w in fast["warnings"])
    shots[1]["duration"]=9
    shots[1]["audio"][0]["text"]="看"*40
    assert any("反应镜" in w for w in timing.estimate(episode(1,40),shots,**preset)["warnings"])
    shots[0]["audio"]=[dict(speaker="甲",text="看"*4)]
    shots[1]["audio"]=[dict(speaker="甲",text="看"*36+"！")]
    assert "overrunShots" not in timing.estimate(episode(1,40),shots,**preset)
    shots[0].pop("audio")
    silent = timing.estimate(episode(1,0),shots[:1],**preset)
    assert silent["readMs"]==0 and not silent["pace"]["pauseShots"]
    assert any("无声" in w for w in silent["warnings"])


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
                assert window["meanChars"]==180 and window["warnings"]
                assert "均值180" in run(p,*args)
                assert "均值180" in run(p,"read","--number",10,"--short-drama")
            else:
                assert "paceWindow" not in proof
        assert "均值222" in run(p,"read","--number",11,"--short-drama")
        before = p.call("brief")["through"]
        assemble = ["assemble","--title","片长复核","--count",11,"--record","workspace/report.md"]
        run(p,*assemble,"--out",root/"bad","--tail-from",10,error="--short-drama")
        run(p,*assemble,"--out",root/"plain")
        custom = run(p,*assemble,"--out",root/"custom","--target-ms",50000,"--chars-per-second",4)
        assert "单集目标 50000 毫秒" in custom and "全稿估读 505500 毫秒" in custom and "均值" not in custom
        run(p,*assemble,"--out",root/"oversize","--short-drama","--target-ms","1"+"0"*400,
            error="时长与语速过大")
        text = run(p,*assemble,"--out",root/"quality","--short-drama","--tail-from",10)
        assert "收尾 第10至11集 均值111" in text and "收尾超过15%" in text and "均值180" in text, text
        assert "逐集复核第10集" in text and "全稿估读 505500 毫秒" in text, text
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
    print("Pacing thresholds, ten drafts, actual ending, silent action and historical read OK")
