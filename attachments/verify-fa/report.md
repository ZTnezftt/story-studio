# dev fa353bd studio问题验证（hongguo-60，60集743镜）

注：旧成本数据为8集121镜，本轮60集743镜规模不同，绝对值不可直接比；看机制与量级。

1. 查询成本8题【未解决】合计13984ms/14162B≈4720tok/8往返。asset类最慢：compare4674ms、uses沈栀2856ms、uses宾利1837ms、overview1088ms（Python壳）；非asset 823-958ms。旧2074ms/4331tok，规模放大后更慢，token相近。
2. 资产批量反查【部分】audit --summary 2781ms/663B mapped743紧凑；uses分组紧凑。asset plan单镜1576ms/53B输出小（旧58KB刷屏未复现，可能因批次规模）；但每命令1-1.6s起步，743镜逐镜仍贵，靠assignments批量。
3. aggregate文本聚合【未解决】spokenChars/audioTextLength均UNKNOWN_FIELD，shots字段无文本长度，只有durationMs整数求和。
4. search三口径【部分】countOnly147B、summaryOnly7691B、默认21533B刷屏仍在；有裁剪选项但默认贵；三口径（提及/出镜/发声）未见，kind=shot仍提及口径406命中。
5. export episodeIndex【未解决】正式导出报错"episodeIndex requires preview=true"，仍仅preview可用。
6. 单集目标与试读分开【解决】skill文档：save --target-ms存planning.targetMs，--trial-ms存planning.trial，episode-context creativeBasis分别返回，不进交付。
7. 规划预算校验【未解决】文档明说--short-drama不预设字数目标/语速，只报字数供复盘；工具不校验超量拆集，靠Agent自觉。
