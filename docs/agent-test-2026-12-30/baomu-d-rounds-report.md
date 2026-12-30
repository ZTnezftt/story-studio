# baomu-d 40轮改稿报告（2026-12-30）

基线 test/agent-endurance 6bc08ab。原项目 projects/baomu-d 第一版 commit135，第二/三单在原项目做到 commit184；第四/五单在独立副本 copy-main（32轮锁异常后续跑 copy-main2，最终 commit236），原项目未被后两单污染。调用日志 calls.log（958+行），每轮笔记在项目 workspace/rounds/。

## 40轮对账
第二单：01只查翻盘第26集（原文p270“我只有一个女儿”、p31/p32称谓破绽、p40/p314十三年为无关情分话术）；02两开局候选8de56f/68d2fc保留；03采用A后果先行+rebind m1_1/m1_4；04只给方案（周叙白延后确认穿帮清单）；05真改b26_10/b26_11/b27_6+双rebind；06保留16集、35集周家先行垫付代价；07五集统计（59集对白62字最敷衍）重写候选08ecac采用；08第16集补录音界面动作；09短版6477保留、长版96d7“亲生的”采用+m26_5加800ms；10第24集先听声后见人只改分镜；11换序失败（order字段不允许）时长互换后恢复m2_7；12第2集备选分镜461cc0新建、全季选备选、选稿单留存。
第三单：13沈栀visible346镜/54集、voice191/54，首露1集1镜首声1集8镜揭晓26集4-5镜末现60集；14晚宴造型派生（首次缺baseHash失败，补后成功）；15基础外貌/说话习惯改卡成功；16蓝钻项链13镜/7集；17客厅走位纠正m26_3；18画风冷白→暖金成功角色卡未误改；19配音三实例+m26_4加1000ms；20用量表（沈栀346/191、陆媛176/91、吴秀莲75/48、周叙白46/29、项链13、门禁卡9、宾利7；场景setting角色查询为0需另口径）。
第四单（copy-main/copy-main2，同一Agent模拟）：21第45集候选ea6333停工接班采用；22 serve HTTP PATCH b3_7两次+m3_7，protected=true，候选另提未覆盖；23制片再改后合并候选采用、原提案reject、暂不决定保留；24双客户端锁阻塞/释放后接手（第二锁报错输出为空导致脚本解析失败，行为本身阻塞）；25 copy-ext外改三处pending，sync预览被protected挡、子集未确认（打折）；26 receipt确认、preview只试看、失败修改无残留；27 finalize首次漏传plan字段失败，补齐后formalVersion1→2；28新旧混用export preview双选核对；29外援打折（样例存在未真接入，形式演练）；30道具借用单2项修订查询；31内/外/公开批注，export不含内部；32 m3_7 protected拒绝改m3_8，change-summary整理；32后美术批量跨2集两拍法，不存在道具plan阶段被拒、正确批量成功（备选分镜原无用料登记）。
第五单（copy-main2）：33六十集核对audit/impact；34 fountain/csv/zip实际导出（首次output用法错误，改raw+preview/selectionFile后zip 3文件含备选拍法与“亲生的”）；35 serve下载无token401、带token多分镜422 AMBIGUOUS拦住；36 release签发后改现稿、released冻结可取回；37 review+snapshot v1、跨稿改后restore撤回；38 backup独立打开续改、原工作区commit不变；39 recover idle未触发真实中断（照实）；40六十行索引（入选760镜）+交班，unlock。

## 调用链
search→candidate/adopt/reject→rebind.py→asset overview/uses/compare/plan(assignments)→serve HTTP PATCH→sync/receipt/finalize/release/snapshot/backup/restore/export。业务写入全走bin/studio；声明绕过：25轮copy-ext直改文件模拟外改、项目cp -a复制。未改产品代码，未提交git。

## 卡点
order换序INVALID_FORMAT；asset绑定需baseHash；finalize confirm须带plan内base/baseHash/expectedFormalVersion；export output仅zip且episodeIndex需preview；serve多分镜422；sync被protected挡；copy-main锁因脚本异常未释放ttl3600，靠复制副本续跑（锁不随复制）；备选分镜无asset登记；场景用量setting口径查不到。

## 重点结论
改稿闭环通（candidate/adopt/reject/rebind/stale警告）；人机共创protected真实（HTTP人改自动保护、直接改被拒、候选合并采用）；签发/混用真实（formalVersion两轮、release冻结、AMBIGUOUS拦默认导出）；中断恢复receipt/backup/snapshot/restore成功，真实事务中断未触发。

## 遗留
第2集选稿待制片定；备选分镜用料未全登记；25轮sync子集未确认；29轮外援未真接入；密度/模板分镜质量未治。均不阻断交付，选稿与登记精度影响便利与成片。

## 注意事项/后续验证（未测）
连续创作验证、中断恢复专项、密度干预、多agent同项目、批量NDJSON。
