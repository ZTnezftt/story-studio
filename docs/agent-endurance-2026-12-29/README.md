# Agent 耐久测试报告 2026-12-29（test/agent-endurance）

按 TASK.md 委托执行三轮：完整创作交付 → 探索测试 → 上游/下游与人机共创专题。
作品原件在本地 `projects/huisheng-dangpu`（约 7MB，gitignore 未提交，正文不进分支）；
本目录只提交报告与数据摘要。实验全部在 /tmp 副本进行，原件未受影响
（commit=124、pending=0、无锁，多路核对）。未改产品代码。

## 第一轮：60 集创作《回声当铺》

自创都市奇幻悬疑（雨夜当铺典当记忆、寻母主线）。

- 完成量（库内核实）：60 集剧本正式入库（477 块/60 场）+ 60 集分镜（470 镜）；
  每集 durationMs 合计 60000ms，总 3600000ms=60 分钟；export preview 无警告，锁已释放。
- 时长为分镜均分估算、非实测：对白前段约 110 字/集、后段约 70 字/集，
  后段实际可能偏短，均分掩盖密度差——主要质量问题。
- 调用链：读 AGENTS/TASK → story-project（creative/cli/episodes）→ novel-to-screenplay →
  重建 bin/studio → init/lock → 创作配置保存回读 → 自创原始材料 import →
  60 行分集规划 → 逐集 episode.py context/写单集/save 回读 ×60 → assemble →
  整稿 preview/submit → screenplay-to-storyboard → 逐集 checkout/写镜/
  prepare.py 覆盖校验/preview/submit ×60 → catalog/handoff/export 核实 → unlock。
  剧本与分镜分阶段、未共用稿、未项目外写完补存。
- 回顾：强在 1 集开场（门环自响+账本浮现母亲名）、客人单元闭环、60 集回环首集请柬；
  弱在 16 集后单集字数约 240→130、45-49 集解决偏便利、人物转变铺垫不足。
  最早偏差：规划未给后段预留事件量。
- 卡点：init/export/search/impact 不支持 --compact；lock ttl 上限 3600 文档未写；
  context 输出文件已存在即失败；prepare 对白/动作通道分工靠报错试、漏覆盖一次只报一块；
  search 命中内部草稿噪声；durationMs 巨大值无警告放行。
- 明细：[round1-creation/report.md](round1-creation/report.md)

## 第二轮：探索测试（正式版/候选/锁、资产/导出/serve、恢复/查询）

问题清单按严重度（归因见下）：

1. [项目] 受保护手改可被 editor 提 candidate 后自 adopt 覆盖，adopt 无采用者校验。
2. [项目] agent 代 sync 的手改 protected 归属不可达，四种身份 restore 全拒（与上条同源）。
3. [项目] 手改剧本/分镜 pending 时 export 静默导出旧版、无警告。
4. [中间] 请求字段拼错静默执行（`{"preveiw":true}` 真写 ZIP、offset 永远第一页、
   collection 拼错静默 total 0）——本轮最系统性的模式。
5. [项目] editor 可 release 未定稿/含草稿改动内容，manifest 无标记，重复签发无去重。
6. [项目] editor 可 snapshot 建项目正式版，与「管理方审查后创建」不一致。
7. [项目/中间] recover 冲突时项目整体封锁且无 CLI 处置通道。

中低/低：no-op 刷版号、资产 plan setting 实际必填文档未说清、校验时机不一致、
actor 空白身份拆分、0 哨兵语义矛盾、报错不给候选 ID、kill serve 后锁占约 15 分钟等。
正常区域验证扎实：finalize 预览绑定、candidate 旧基准原子拒绝、锁过期接手、
资产提取全链、export 一致性、serve 权限、kill-9 recover 整批、graph 环终止。
明细：[round2-explore/summary.md](round2-explore/summary.md) 及 area-a/b/c 三份。

## 第三轮：上游→下游调整 + 人机共创

- 主题1 部分走通：单块改动 impact/graph/evidence 精确标记到镜，
  edit 单镜 + rebind 是唯一清零路径；但只 rebind 不改内容也全绿无人拦，
  整集重拆产生第 61 份分镜、export AMBIGUOUS 且无删旧/指定采用稿通道，
  规划/笔记改动零感知。
- 主题2 半通：人改→agent 发现→candidate 提案→人 adopt 骨架成立、防覆盖可靠；
  但人侧 HTTP 只有「改对象」一个动作，无 proposal 查看/adopt/reject、无 rebind、
  无 workspace 笔记读写，前端照现有 API 只能做单向编辑器。
- 共同根因：过期标记只在引用层、清除只有整板 rebind 粗粒度动作、rebind 无内容跟随校验
  ——无逐镜确认，要么全抹要么全卡。
- 明细：[round3-upstream-human/summary.md](round3-upstream-human/summary.md) 及 theme1/theme2。

## 稀释对照实验结论

基线字数单调衰减：1-15 集均 232 字/对白 108 字，46-60 集降到 134/76。
全新 agent 只读 skill 质量标准重写第 47 集：153 字→465 字，密度约 3 倍回升。

- 后段变薄主因是**上下文稀释/长任务疲劳**，不是纯 agent 能力。
- 重写过冲（对白 197 字大概率超 1 分钟）：skill 无密度锚点、工具无密度反馈，
  **提示词不足是第二因**，决定校准天花板；稀释决定衰减斜率。
- 建议方向：skill 给密度参考带、每 N 集强制回读质量标准、工具侧加对白密度警告。

## 归因分类口径

- **创作 agent 问题**：再拆提示词不足（skill 没写）/上下文稀释（长任务规则冲淡）/纯能力。
  例：后段变薄=稀释为主+提示词不足；便利解决=提示词不足+稀释。
- **项目问题**：工具实现/权限模型/校验缺失，与谁操作无关。
  例：adopt 无采用者校验、export 静默旧版、HTTP 无人审通道、rebind 无内容校验。
- **中间地带**：agent 易犯小错 × 项目静默容忍或文档未写，单改一边只能减半。
  例：字段拼错静默执行、compact/ttl 靠报错试、prepare 通道分工。

## 未测

HTTP 正式版入口、真并行并发、component 多依赖冲突、release 对过期 basis 拦截、
资产派生传播、多人同时人改、正式版长周期演化。
