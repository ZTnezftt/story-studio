# 《零号渡口》完整交换样例

[产物规范](formats.md) · [首版接口](api.md) · [设计总览](README.md)

这是同一集的三份 JSON 数据，供不同的 Skill 作者对照。下方每一段都可单独复制。为方便人工核对，样例给出了全部短标识。生成新内容时可由系统补齐。

## A. 小说输入

对应[原著节选](novel.md)。若已有剧本，可直接从 B 开始。

```json
{
  "format": "novel/1",
  "title": "零号渡口",
  "chapters": [{
    "key": "c1",
    "title": "迟到的包裹（节选）",
    "paragraphs": [
      {"key": "p1", "text": "父亲失踪的第十二年，唐禾终于收到了他寄的包裹。邮戳是十二年前的，寄件人那一栏却只写着一个零。"},
      {"key": "p2", "text": "那天傍晚，林澈把包裹搁在修复台上，问她：“明早就拆渡口，你还找他吗？”"},
      {"key": "p3", "text": "“我想知道他最后说了什么。”"},
      {"key": "p4", "text": "纸盒里躺着一盘受过潮的磁带。唐禾认得父亲的笔迹，那个零的右上角，总要留一道小口。她把磁带送进卡座，按下播放键。"},
      {"key": "p5", "text": "先是一片沙沙的雨声。然后有人叫她“小穗”。她六岁以后，就再没人这么叫过她了。"}
    ]
  }]
}
```

## B. 剧本产物，也是拆镜输入

对应[分集剧本](screenplay.md)。若从 A 改编，提交者可另外说明 `b9` 取材于 `p5`。若直接从 B 开始，提交同一份数据即可。

```json
{
  "format": "screenplay/1",
  "title": "零号渡口",
  "episodes": [{
    "key": "e1",
    "title": "迟到的包裹",
    "scenes": [{
      "key": "s1",
      "location": "声音修复工作室",
      "time": "傍晚",
      "setting": "内景",
      "cast": ["唐禾", "林澈", "父亲（录音）"],
      "blocks": [
        {"key": "b1", "kind": "action", "text": "林澈将一只旧纸盒放上修复台。唐禾翻过纸盒，拂去邮戳上的灰。"},
        {"key": "b2", "kind": "subtitle", "text": "父亲失踪十二年后"},
        {"key": "b3", "kind": "action", "text": "寄件人栏只有一个手写的“0”，右上角没封口。唐禾沿着那道缺口摸了一下。"},
        {"key": "b4", "kind": "dialogue", "speaker": "林澈", "text": "明早就拆渡口，你还找他吗？"},
        {"key": "b5", "kind": "action", "text": "唐禾拆开纸盒，取出一盘边角泛着水渍的磁带。"},
        {"key": "b6", "kind": "dialogue", "speaker": "唐禾", "text": "我想知道他最后说了什么。"},
        {"key": "b7", "kind": "action", "text": "她把磁带送进卡座，按下播放键。"},
        {"key": "b8", "kind": "sound", "text": "沙沙的雨声从扬声器里传来。"},
        {"key": "b9", "kind": "dialogue", "speaker": "父亲", "delivery": "录音", "text": "小穗。"},
        {"key": "b10", "kind": "action", "text": "唐禾猛地抬头，伸向停止键的手悬在半空。"}
      ]
    }]
  }]
}
```

## C. 文字分镜产物

对应[文字分镜表](storyboard.md)。提交者附上 B 的单集输入凭据，Skill 只按输入短标识引用场次和正文。

```json
{
  "format": "storyboard/1",
  "shots": [
    {
      "key": "m1", "scene": "s1", "durationMs": 3000,
      "size": "中景", "angle": "平视", "move": "固定",
      "visual": "林澈把纸盒搁上修复台。唐禾翻过盒子，拂去灰尘。",
      "sources": ["b1"], "audio": [{"text": "纸盒落桌的闷响"}],
      "subtitles": [{"use": "b2"}]
    },
    {
      "key": "m2", "scene": "s1", "durationMs": 3000,
      "size": "特写", "angle": "俯拍", "move": "缓推",
      "visual": "唐禾指尖沿着寄件人栏的“0”划过，停在右上角的缺口。",
      "sources": ["b3"], "audio": [{"text": "指腹摩擦纸面"}]
    },
    {
      "key": "m3", "scene": "s1", "durationMs": 4000,
      "size": "近景", "angle": "唐禾过肩", "move": "固定",
      "visual": "林澈低头看着她的手，问到一半抬眼看她。",
      "audio": [{"use": "b4"}]
    },
    {
      "key": "m4", "scene": "s1", "durationMs": 3000,
      "size": "特写", "angle": "俯拍", "move": "固定",
      "visual": "唐禾拆开盒盖，捏住磁带两边。塑料壳一角留着水渍。",
      "sources": ["b5"], "audio": [{"text": "纸板撕裂声"}]
    },
    {
      "key": "m5", "scene": "s1", "durationMs": 4000,
      "size": "近景", "angle": "侧面", "move": "微推",
      "visual": "唐禾看着磁带，没有看林澈。说完才把磁带移向卡座。",
      "audio": [{"use": "b6"}]
    },
    {
      "key": "m6", "scene": "s1", "durationMs": 2000,
      "size": "特写", "angle": "侧面", "move": "固定",
      "visual": "磁带入仓，唐禾按下播放键。",
      "sources": ["b7"], "audio": [{"text": "按键咔嗒一声"}]
    },
    {
      "key": "m7", "scene": "s1", "durationMs": 2000,
      "size": "特写", "angle": "正面", "move": "固定",
      "visual": "两个卷轴转动起来。",
      "sources": ["b8"], "audio": [{"text": "录音中的雨声渐起。"}, {"use": "b9"}]
    },
    {
      "key": "m8", "scene": "s1", "durationMs": 3000,
      "size": "近景", "angle": "平视", "move": "固定",
      "visual": "唐禾猛地抬头，手悬在停止键上方。切黑。",
      "sources": ["b8", "b10"], "audio": [{"text": "雨声延续，切黑时骤停"}]
    }
  ]
}
```

## 核对结果

- 一章五段，一集一场十个内容块，八个镜头共 24,000 毫秒。镜 07 为 19–21 秒，镜 08 为 21–24 秒。
- 镜 07 另写雨声表现，引用原句「小穗」。镜 08 仍使用雨声，但没有引用父亲的对白。
- 反查 `b8` 可找到两镜，反查 `b9` 只找到镜 07。保留 A 到 B 的附加关系时，还能向上查到小说末段。
- 由 B 直接起步时不应查到任何小说关系。两条路径导出的剧本和分镜正文应相同。
