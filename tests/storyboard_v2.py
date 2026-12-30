"""Replay the documented 13-shot scene through the public CLI in an isolated project."""
from pathlib import Path
from tempfile import TemporaryDirectory
import copy
import csv
import io
import json
import subprocess
import sys
import zipfile

from docdb_common import Project, PREPARE, ROOT, cmd, dump


def example():
    source = (ROOT/"design/development/storyboard-v2.md").read_text(encoding="utf8")
    return json.loads(source.split("## 附录")[1].split("```json\n")[1].split("```")[0])


def screenplay():
    lines = [
        ("沈母", "各位，失陪一下。"),
        ("沈母", "你真以为穿上这身衣服，站在这里，就能把自己变成沈家的大小姐了？"),
        ("沈栀", "爸一直以为，我是自己走丢的。"),
        ("沈母", "早知道你还能找回来，当年我就该把你送远一点。"),
        ("沈父", "你把她送哪儿去了？"),
        ("沈栀", "妈，爸问您呢。"),
    ]
    blocks = [dict(key=f"line{i}", kind="dialogue", speaker=name, text=text)
              for i,(name,text) in enumerate(lines,1)]
    scene = dict(location="宴会厅", time="夜", setting="内", cast=["沈母","沈栀","沈父"], blocks=blocks)
    return dict(format="screenplay/1", title="对峙", episodes=[dict(key="ep", title="话筒", scenes=[scene])])


def test(tmp):
    p = Project(tmp/"book")
    p.call("init", title="临时验收")
    with p.lock("agent/test"):
        script = p.save(dict(requestId="script", mode="create", product=screenplay()))
        ep = script["keys"]["ep"]
        checkout = p.request("checkout",target=ep)
        dump(tmp/"ep",checkout)
        demo = PREPARE.parents[2]/"demo-screenplay-to-storyboard/scripts/convert.py"
        subprocess.run([sys.executable,"-B",demo,tmp/"ep",tmp/"demo"],check=True)
        demo_product = json.loads((tmp/"demo").read_text())["product"]
        demo_shots = demo_product["scenes"][0]["shots"]
        blocks = screenplay()["episodes"][0]["scenes"][0]["blocks"]
        assert [s["audio"][0]["text"] for s in demo_shots]==[b["text"] for b in blocks]
        assert all("duration" not in s for s in demo_shots)
        preview = p.call("preview",mode="create",basisFile=str(tmp/"ep"),product=demo_product)
        assert preview["summary"]["timing"]["missingDurations"]==len(blocks)
        scene = example()
        dump(tmp/"draft",scene)
        timing = cmd(sys.executable,"-B",PREPARE,tmp/"ep",tmp/"draft",tmp/"product","--short-drama","--target-ms","60000")
        assert (timing["durationMs"], timing["estimatedShots"], timing["targetMs"]) == (36500,13,60000)
        assert timing["spokenChars"]==79 and timing["voicedShots"]==sum(bool(s.get("audio")) for s in scene["shots"])
        assert not {"readMs","overrunShots","requiredCharsPerSecond"} & timing.keys()
        plain = cmd(sys.executable,"-B",PREPARE,tmp/"ep",tmp/"draft",tmp/"plain")
        assert "targetMs" not in plain and "differenceMs" not in plain
        assert (tmp/"plain").read_bytes()==(tmp/"product").read_bytes()
        result = p.save(dict(mode="create",basisFile=str(tmp/"ep"),productFile=str(tmp/"product"),requestId="cut"))
        board = result["id"]
        assert result["summary"]["reviewCount"]==0, result["summary"]
        assert [r["number"] for r in result["shots"]] == list(range(1,14))
        assert all(r["version"]==1 and r["key"] and r["id"] for r in result["shots"])
        scene_key = result["scenes"][0]["key"]
        shot3 = result["shots"][2]
        view, = p.call("shot-context",target=board,targetMs=60000,outline=True)["items"]
        assert view["timing"]["durationMs"]==36500 and not view["review"]
        assert "coverageIssues" not in view and "splitDialogue" not in view["counts"]
        for key in ("targetMs","differenceMs","estimatedShots","knownDurationMs","voicedShots","spokenChars"):
            assert view["timing"][key]==timing[key]
        for i,(row,source) in enumerate(zip(view["shots"],scene["shots"])):
            assert row["sceneKey"]==scene_key and row["number"]==i+1
            assert row["spokenChars"]==timing["timeline"][i]["spokenChars"]
            assert all(row[k]==v for k,v in source.items() if k!="duration")
            if i+1 in (2,3,4,5,9,10):
                match, = row["matches"]
                assert match["status"]=="automatic" and match["targets"]==["line2" if i<5 else "line4"]
        assert not p.call("refs",target=script["keys"]["line2"])["users"]
        restored = p.call("checkout",target=board)["product"]
        assert restored["format"]=="storyboard/2"
        assert json.loads(p.call("export",target=board,format="json")["content"])==restored
        for shot in restored["scenes"][0]["shots"]:
            del shot["key"]
        assert restored["scenes"][0]["shots"]==scene["shots"]
        text = p.call("export",target=board,format="text")["content"]
        assert "沈母（画外）：穿上这身衣服，" in text
        assert "画面："+scene["shots"][5]["start"] in text
        assert "起幅：\n" not in text and " →  → " not in text
        for fmt in ("csv","md","shotlist","text"):
            body = p.call("export",target=board,format=fmt)["content"]
            for shot in scene["shots"]:
                for name in ("start","action","end","sound","notes"):
                    if name in shot:
                        assert shot[name] in body, (fmt,name)
                for cue in shot.get("audio",[]):
                    assert cue["text"] in body and cue["speaker"] in body
            if fmt in ("csv","shotlist"):
                rows = list(csv.reader(io.StringIO(body)))
                assert len(rows)==14 and all(len(r)==(9 if fmt=="csv" else 18) for r in rows)
        release = p.call("release",target=board,format="text",requestId="release",confirm=True)
        # Card creation and the registration use the same saved cut.
        def card(key,name):
            return dict(key=key,name=name,kind="character",visual="服饰：礼服",voice="音色：清亮",
                        evidence=[shot3["id"]])
        cards = [card("mother","沈母"),card("daughter","沈栀"),card("father","沈父"),
                 dict(key="hall",name="宴会厅",kind="location",visual="布景：话筒台",evidence=[board])]
        rows = {row["key"]:dict(setting=["hall"]) for row in result["shots"]}
        for n,person in ((3,"daughter"),(10,"father")):
            rows[result["shots"][n-1]["key"]].update(visible=[person],voice=["mother"])
        brief=p.call("brief")
        dump(tmp/"assets",dict(requestId="register",project=brief["project"],at=brief["through"],
                               elements=cards,board=board,shots=rows))
        p.save(p.asset("plan",tmp/"assets"))
        for n,person in ((3,"daughter"),(10,"father")):
            row=p.asset("shot",1,n)["data"]
            assert {(a["role"],a["key"]) for a in row["assets"]}=={
                ("setting","hall"),("voice","mother"),("visible",person)}
            assert row["picture"]["audio"][0]["speaker"]=="沈母"
        selection=tmp/"selected.json"
        dump(selection,p.request("export",format="zip",preview=True,episodeIndex=True))
        def audit():
            return p.asset("audit","--selection-file",selection)["data"]
        before=audit()
        assert before["missingShotCount"]==0 and before["totalReviewShotCount"]==0
        assert p.asset("uses","mother","--role","voice","--selection-file",selection)["data"]["count"]==2
        changes=p.asset("compare","--all","--selection-file",selection)["data"]
        assert changes["checkedShots"]==13
        # The two choices above intentionally leave other roles for the audit to find.
        assert changes["findingCount"]>0 and before["accuracy"]["findingCount"]==changes["findingCount"]
        def update(ident, rid, fields):
            current=p.call("get",id=ident)
            req=dict(ops=[dict(id=ident,op="update",ifMatch=current["ifMatch"],set=fields)],requestId=rid)
            p.call("save",preview=True,**req)
            return p.call("save",**req)
        update(shot3["id"],"duration",dict(duration=2.75))
        assert p.asset("shot",1,3)["data"]["durationOnly"]
        update(shot3["id"],"voice",dict(audio=[dict(speaker="沈父",text="穿上这身衣服。")], notes="不要露出沈母"))
        row=p.asset("shot",1,3)["data"]
        assert row["speakerChange"]==dict(before=["沈母"],after=["沈父"])
        assert row["picture"]["action"]==scene["shots"][2]["action"]
        latest=p.asset("compare","--all","--board",board)["data"]["items"]
        mother, = [r for r in latest if r["no"]==3 and r["asset"]=="mother"]
        father, = [r for r in latest if r["no"]==3 and r["asset"]=="father"]
        assert "picture" not in mother["evidence"] and "voiceWithoutSpeaker" in mother["reasons"]
        assert "speakerWithoutVoice" in father["reasons"] and "picture" not in father["evidence"]
        assert audit()==before
        output=tmp/"delivery.zip"
        p.call("export",selectionFile=str(selection),output=str(output))
        with zipfile.ZipFile(output) as z:
            table=next(z.read(f).decode("utf-8-sig") for f in z.namelist() if f.endswith(".csv"))
            assert "不要露出" not in table and "沈母（画外）：穿上这身衣服，" in table
            assert list(csv.reader(io.StringIO(table)))[-1][5]=="36.5"
        p.save(dict(mode="edit",requestId="comment",edits=[dict(target="comments/review.md",base=0,
                    set=dict(text="保留手部动作"),refs=[dict(kind="about",target=shot3["id"])])]))
        inserted=update(board,"insert",dict(insert=dict(scene=scene_key,before=shot3["key"],shots=[{}])))
        assert inserted["written"][0]["inserted"][0]["number"]==3
        row,=p.call("shot-context",target=shot3["id"],neighbors=0)["items"][0]["shots"]
        assert row["number"]==4 and any(c.get("text")=="保留手部动作" for c in row["related"])
        assert p.call("released",target=release["id"])["content"]==text
        assert p.call("check")["verified"]

        variant=copy.deepcopy(scene)
        for n in (6,13):
            variant["shots"][n-1].pop("duration")
        dump(tmp/"variant",variant)
        timing=cmd(sys.executable,"-B",PREPARE,tmp/"ep",tmp/"variant",tmp/"partial","--short-drama","--target-ms","60000")
        assert timing["estimatedShots"]==11 and timing["knownDurationMs"]==31000
        assert "durationMs" not in timing and "differenceMs" not in timing
        assert all("startMs" not in r and "endMs" not in r for r in timing["timeline"][5:])
        alt=p.save(dict(mode="create",requestId="partial",basisFile=str(tmp/"ep"),productFile=str(tmp/"partial")))
        delivery=p.call("export",target=alt["id"],format="shotlist")
        assert delivery["estimatedShots"]==11 and delivery["knownDurationMs"]==31000 and "durationMs" not in delivery
        rows=list(csv.reader(io.StringIO(delivery["content"])))
        assert all(row[4:6]==["",""] for row in rows[6:]) and rows[6][6]=="" and rows[7][6]=="4"
        assert p.call("check")["verified"]

        # The reviewer needs the complete long line and the one-second shot side by side.
        variant["shots"][9]["duration"] = 1
        dump(tmp/"fast",variant)
        fast=cmd(sys.executable,"-B",PREPARE,tmp/"ep",tmp/"fast",tmp/"fast_product","--short-drama")
        assert fast["timeline"][9]["spokenChars"]==11 and fast["timeline"][9]["durationMs"]==1000
        assert not {"targetMs","readMs","overrunShots","requiredCharsPerSecond"} & fast.keys()
        target10=alt["shots"][9]["id"]
        update(target10,"time-conflict",dict(duration=1))
        review, = p.call("shot-context",target=alt["id"],targetMs=60000)["items"]
        assert "hints" not in review and "speechOverrun" not in json.dumps(review)
        assert review["shots"][9]["durationMs"]==1000 and "readMs" not in review["shots"][9]
        assert [r["shot"] for r in review["review"] if r["issue"]=="missingDuration"]==[6,13]
        assert review["timing"]["knownDurationMs"]==28000 and "differenceMs" not in review["timing"]
        assert "startMs" not in review["shots"][9]
        assert review["shots"][9]["audio"]==scene["shots"][9]["audio"]
        assert p.call("check")["verified"]


if __name__=="__main__":
    with TemporaryDirectory() as temp:
        test(Path(temp))
    print("13 shots · 36.5s · partial 11/13, 31s · selection, history, asset and export checks passed")
