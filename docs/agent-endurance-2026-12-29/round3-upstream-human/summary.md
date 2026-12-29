# 探索汇总 2026-12-29 第三轮（上游→下游调整 + 人机共创）

方法: 全部 /tmp 副本, 原件 projects/huisheng-dangpu 未动(commit=124 pending=0 无锁, 两路始末核对); 未改代码未提交分支。
明细: theme1-upstream-downstream.md / theme2-human-agent.md

## 闭环结论
- 主题1 部分走通: 单块改动 impact/graph/evidence 精确到镜, edit单镜+rebind 是唯一清零路径; 但只rebind可抹证据、整集重拆产生第61份分镜无替换通道、规划/笔记零感知。
- 主题2 半通: 人改→agent发现→candidate→人adopt 骨架成立防覆盖可靠; 但HTTP只有改对象一个动作, 人审/人决全绕CLI, 前端只能做单向编辑器。

## 两主题共同根因
过期标记只在引用层、清除只有整板rebind一个粗粒度动作、且rebind无内容跟随校验:
主题1表现为可静默抹掉未跟随的改动; 主题2表现为一镜protected过期整板rebind被拒、5条过期全清不掉。
即同一机制两面: 无逐镜确认/逐镜re-pin, 要么全抹要么全卡。

## 缺口清单(严重度+归因)
### 中高
1. [项目/中间] rebind/资产re-pin无内容跟随校验, 单独rebind抹全部过期证据, 增块未覆盖也能抹; prepare.py唯一能报未覆盖但需agent主动重跑
2. [项目] HTTP无人审通道: 无proposal查看/adopt/reject、无rebind、无workspace笔记读写、PATCH reason被拒——前端单向编辑器
3. [项目] 下游传导断裂: 改镜头不刷新引用版本, 清除过期只有整板rebind, 一镜protected整板被拒无逐镜确认, impact退化永久噪声
4. [项目] 整集替换无通道: 重拆产生第61份分镜export AMBIGUOUS, 无删旧/指定采用稿; 删块/删镜edits内无合法形态
### 中
5. [项目] protected永不解除+整对象粒度: 人改越多agent直写面越小每轮人审
6. [项目] 单写锁无提案队列: 人持锁agent连candidate都存不下; 锁过期人未提交改动无痕迹无通知
7. [项目] 场次级信号饱和: 增块/改cast/改地点整集12镜进impact不可区分; 全剧改名impact=470全镜真含旧名258
8. [中间] 规划/纯笔记设定零感知: 改规划31-60集作废、改人物设定笔记全无提示, refs机制存在流程未建; 规划笔记无protected agent可直改删人指令
9. [项目] impact无聚合筛选, limit500静默截51, 非集镜序; changes/brief/impact对象级无内容无actor, 发现靠逐条diff
10. [项目] stale candidate可入库无过期标记, adopt时才爆VERSION_CONFLICT
### 中低/低
11. [中间] 冲突语义不一致: ID-edit不同块静默合并同块冲突; 过期basisFile整树INPUT_CHANGED连未改块拒
12. [项目/中间] 标记只在引用层分镜根无过期状态; export集级警告不入ZIP包内, raw单格式无警告
13. [创作-稀释] 规划指令靠episode-context全文通读无变更高亮, 长任务易漏; skill应强制逐集先读humanChanges
14. [中间] 资产audit review=[]与uses矛盾; impact资产项无集/镜标识; search默认40条全笔记易误判范围

## 正常区域
镜级定位/evidence对照旧文、prepare覆盖span校验、export双稿AMBIGUOUS拦截、资产uses定位、批量256 edits一次提交、防覆盖拒绝明确无静默覆盖、diff内容级完整、episode-context humanChanges(亮点, 但漏人改镜头)、锁过期接手无僵尸。

## 未测
release签发对过期basis拦截、资产派生传播、真前端(未实现)、多人同时人改。
