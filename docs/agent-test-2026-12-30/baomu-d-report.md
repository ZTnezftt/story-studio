# baomu-d 第一版报告（新版 6bc08ab）

- 项目 projects/baomu-d，commit 135，锁已释放。交付包 .agent-runs/2026-12-30-baomu-d/delivery-v1.zip（小说原文/剧本fountain/分镜csv）。
- 60集剧本760块、60集分镜760镜、资产卡56（角色21/道具12/场景23）+总体风格1，audit missing=0 issue=0 mapped=760。
- 对白密度：1-20集110.2字/集，21-40集108.8，41-60集106.2（后段人工补对白后）。
- 流程：init→lock→配置→import小说(646段)→方案/人物/分集规划前半+进度简报→全季规划→episode.py context(--note人物,--seen上集)/save逐集60集（第3集后分段标题+调整+交接笔记，第6集后进度简报）→assemble→submit（无basis）→逐集checkout+prepare+preview+submit分镜60集→asset assignments一批登记→audit→export zip。
- from直引0处；--note每集用，--cite用2次（26/37集），--reference未用。选区零报错（默认不绑小说）。
- 卡点：分镜continuity须对象格式（prepare报错1次）；checkout --full-out不覆盖已存在文件（1次）；catalog默认40集分页（1次）；asset plan evidence需明确来源shotId（1次）。均绕过。
- 打折：分镜一block一镜脚本模板生成；时长权重凑60秒，估读30-40秒；visible按说话人/场次前两人登记偏窄；场景23个偏碎；from为0追溯靠规划出处；剧本数据由脚本批量写入（逐集save回读，但创作非逐集串行思考）。
