# 探索汇总 2026-12-29 第二轮（区域A/B/C + 归因 + 稀释对照实验）

方法: 全部 /tmp 副本/demo 合成项目, 单变量+组合, 异常新副本复现; 原件 projects/huisheng-dangpu 未动(commit=124 pending=0 lock=false 三路一致核对); 未改代码未提交分支。
明细: area-a-formal-candidate-lock.md / area-b-assets-export-serve.md / area-c-recovery-query.md

## 归因口径
- 创作agent问题: 再拆 提示词不足(skill没写)/上下文稀释(长任务规则冲淡)/纯agent能力
- 项目问题: 工具实现/权限模型/校验缺失, 与谁操作无关
- 中间地带: agent易犯小错 × 项目静默容忍或文档未写, 单改一边只能减半

## 问题清单(严重度排序, 带归因)

### 中高/中
1. [项目] A1 受保护手改可被editor提candidate后自adopt覆盖, adopt无采用者校验, 与finalize严格权限不一致
2. [项目] C1 agent代sync的手改protected归属不可达, 四种身份restore全拒, 只能candidate绕行(A1同源: protected模型)
3. [项目] B1 手改剧本/分镜pending时export静默导出旧版无警告(引用笔记却有警告)
4. [中间] B2/C3/C4 请求字段拼错静默执行: export {"preveiw":true}真写ZIP、graph/impact传offset永远第一页、impact collection拼错静默total0。agent拼写是常态, 项目不校验未知字段把小错变静默错结果——本轮最系统性模式
5. [项目] A2 editor可release未定稿/含草稿改动内容, manifest无标记无警告, open candidate时签发静默, 重复签发无去重
6. [项目] A3 editor可snapshot建项目正式版v1, 与AGENTS「管理方审查后创建」不一致
7. [项目/中间] C2 recover冲突项目整体封锁且无CLI处置通道, 文档只有原则无步骤, 会话丢失只能等租约

### 中低/低
8. [项目] A4 no-op churn刷版号: rebind同basis/同值edit/noop adopt均version+1, 产生等价正式版
9. [中间] B3 资产plan每镜setting实际必填文档只说「只登记一个」, 报错不带镜号
10. [项目] B5 plan放行aliases重复/空串, preview才拒(校验时机不一致)
11. [项目] A5 actor空白不规范化, 身份静默拆分(human/director␣能定稿改不了自己手改)
12. [项目] A6/C5 0/负哨兵不一致: limit0=不限/depth0可用/version0=当前版, 文案却写1..N
13. [中间] A7/B4/B6 报错不给候选ID/空消息/KeyError裸露/Go文案无信封, agent靠猜重试
14. [项目] B7 uses --episode 0等于不过滤; B9 --edition v1纯V2项目静默空库; B8 audit与uses review口径差一镜
15. [项目] B11 kill serve后HTTP锁占项目约15分钟; B12 HEAD405/Host不校验/双错误信封
16. [项目] C6 recover回执不区分无事与整批; C7 空tx目录残留不清不报; C8 restore同文本impact仍报changed(中间:文档未点明); C9 search范围未声明(中间)
17. [低] A8 ttl类型泄漏Go错误/reason无上限/formal-diff反向未文档化; B10 preview+target语义/title口径/ZIP时间戳1980

### 第一轮遗留归因
- compact支持范围/ttl上限靠报错试: [中间] 文档未写
- prepare sources/audio分工、漏覆盖一次报一块: [中间] skill未写清+工具反馈粒度
- search命中草稿JSON噪声: [项目]
- durationMs巨大值放行、assemble无取材无阈值: [项目] 质量护栏缺失(见稀释实验)
- episode.py context文件存在即失败: [项目/中间]

## 创作质量归因 + 稀释对照实验

基线(全60集统计): 1-15集均232字/对白108/9.9块; 16-30集161/93/8.0; 31-45集146/88/7.2; 46-60集134/76/6.7。单调衰减, 非单集波动。
实验: 全新agent只读novel-to-screenplay SKILL质量标准+46集结尾/48集开头+47集剧情功能, 不看原47集, 重写一集。
结果: 原47集 7块/153字/对白96字 → 重写 21块/465字/对白197字(自报经复算一致)。
结论:
- 密度强回升(3倍) => 后段变薄主因是上下文稀释/长任务疲劳, 不是纯agent能力(同模型新鲜上下文能写满)
- 但重写过冲: 对白197字按约3.5字/秒≈56秒纯说话+10个动作块, 大概率超1分钟; 前段均值对白108字才是校准点。skill明说「不要预设每场字数」, 无密度锚点、无逐集密度反馈(durationMs均分掩盖), 新鲜agent同样校不准 => 提示词不足是第二因, 决定天花板校准; 稀释决定衰减斜率
- 45-49便利解决/顾长庚转变铺垫不足: [创作-提示词不足+稀释] 规划阶段skill无「后段事件量预留/转变铺垫检查」, 长任务后段规划约束被冲淡; 非纯能力(单集场景能力实验已证)
- 修复方向(建议非实施): skill给密度参考带(非硬字数)+每N集强制回读质量标准/前段样本+工具侧对白密度vs时长警告(prepare warnings通道)

## 正常区域(证据扎实)
finalize预览绑定/版本冲突/幂等、candidate旧基准原子拒绝、rebind过期跨项目拒绝、锁占用/过期接手无僵尸、资产提取全链与audit定位、export preview与ZIP一致/原件保真/转义分页、serve loopback/token权限/写入状态码、kill-9多时点recover整批/receipt、sync/restore过期preview拦截、backup边界、graph环终止/cursor严格、impact分页提示、查询极值不崩。

## 未测
HTTP allowFinalize等入口、真并行并发、component多依赖FILE_CONFLICT、正式版长周期演化。
