# accept-2 第二轮验收+长流程盲测报告

基线 test/clean 0e6a62e（合并 dev 55194ff）。项目 projects/accept-2：8集剧本（均值221字/集）+8集分镜104镜+资产28卡+风格+逐镜登记104镜+交付ZIP预览（8集578.5秒，warnings空）。逐集串行手写，未脚本批量生成台词/分镜。

## 逐项结论

1. **visible逐镜登记【部分通过】** 不再批量同值：248条visible逐镜手填，plan重复组检查3次拦截未指名人物（ep1 m9、ep6 m8/m11、ep8 m6），补detail画面依据后通过。但compare --all疑点109条、suspectShots 59/104，counts: visibleWithoutPicture58、pictureWithoutVisible31、actionWithoutVisible9、speakerVisibleWithoutPicture5、voiceWithoutSpeaker3、castGaps5。多数是名称匹配噪声（如宾利画面写"车"不写"黑色宾利"即报visibleWithoutPicture；台词提及人物报pictureWithoutVisible）。audit本身干净：mapped104、missing0、issue0。
2. **复合场景location【通过】** 玄关/客厅/主宅门口分卡逐镜选主场景（ep5 m7门口、m8/m13玄关、m9-12客厅；ep6 m10/m11/m15-17玄关其余客厅），compare无compoundSettingReview字段输出。未用卡被提示：audit unusedCount=1（故意建的教室卡未用）。
3. **分镜估时【通过】** overrun警告ep1:1镜、ep2:2镜、ep3:2镜、ep4:0、ep5:0、ep6:0、ep7:0、ep8:3镜（均250-1000ms轻微）。警告文案明确引导"将长句按语意用相邻span连读到反应镜"，实际用span切分4处（ep1 b2、ep6 b77、ep7 b91、ep8 b101）均成功。景别：近景32/中景31/中近14/全景12/面部特写10/特写5，特写不再只有手机。镜长总时长ep5 78s、ep6 85.5s偏长，prepare有超目标警告。
4. **错误定位【通过】** NOT_FOUND带path（/target、/parent、/collection、/name），prepare坏audio引用INVALID_REQUEST带path=/shots/0/audio/0/use。退出码统一exit1（asset find无结果exit0 returned0，属正常空结果）。asset plan内联JSON误传报SCRIPT_ERROR且泄漏Python Errno原文。
5. **锁冲突【通过】** PROJECT_LOCKED details带expiresAt+owner+locked，lock-status一致。
6. **资产格式【通过】** --edition v1/v2均拒绝"requires one of v3"，help明示只支持V3不回退不转换；kind=costume被拒"应为character、prop、location"；--kind setting误用给纠正路径。
7. **文档拆分【通过】** AGENTS.md只剩入口分流+测试约定，创作路径读creation.md→story-project SKILL→creative/episodes/cli/screenplay/storyboard/asset-extraction+manual/asset-plan，未读开发流程文档，未被分支/QA规则干扰。实际读文件：AGENTS.md、design/headless/manual/creation.md、.agents/skills/story-project/SKILL.md、references/{creative,episodes,cli,screenplay,storyboard}.md、.agents/skills/asset-extraction/SKILL.md、design/headless/manual/asset-plan.md、examples/creative/board.draft.json。
8. **台词模板/一景【部分】** 场景数ep1-6各2场、ep7/8各1场（原著高潮同客厅，合理）。句式复用：照顾4次、资助4次、羡慕3次，多为原著母题词非模板轮换；示弱搬情分仍是陆媛/吴秀莲固定打法（原著设定）。
9. **资产Python依赖【部分】** 报错风格基本统一为<error code>格式，但asset plan类错误code=SCRIPT_ERROR（Go侧INVALID_REQUEST/NOT_FOUND），且内联JSON误传泄漏[Errno 2]原文。help明示需Python3.9+。
10. **全流程卡点**：①span首试[24,51]越界报"m3非法片段b2"不指明原文长度，靠数码点修正；②prepare输出文件已存在拒绝（PREPARE_IO），误提交了旧版board1（73s含m14超估读）；③ep3/ep5初稿123/138字触发低密度警告，修订后215/222字；ep8初稿300字触发占满警告，修订257字；④修订前集后context失效报"创作依据或选区变化"需重取context；⑤sound块放sources被拒"请将b83放到声音或字幕栏"指引明确；⑥export预览selection-file需episodeIndex=true+--json-out，首次报错指明；⑦修订插入新块key导致audio顺序警告（b41/b42/b43）；⑧王叔/周家等无卡说话人voice无法登记，只能detail注明。

## 密度与镜数
剧本字数231/230/215/204/222/227/182/257。分镜镜数14/12/12/12/13/17/12/12，总时长73/69.5/68.5/64.5/78/85.5/69/70.5秒。
