# dev c50bcc4 验证（hongguo-60，60集743镜，每题3次取中位数）

1. 查询成本8题【大幅改善】合计4499ms/14704B≈4901tok/8往返，旧13984ms/14162B。速度约3.1倍，token相近（uses/overview全量列表占大头）。逐题：uses沈栀669ms/4205B、对白定位438/697、uses项链648/1031、overview524/4575、formal382/347、compare962/1961、aggregate455/1809、impact421/79。
2. asset速度【改善】compare4674→962ms、uses2856→669、overview1088→524；audit --summary1525ms/663B仍最慢。
3. search【部分】默认21533→4552B（分页8项），countOnly147B，summaryOnly7691B反大于默认；三口径（提及/出镜/发声）仍未见，help明说词面命中不能证明出镜，count406提及口径。
4. aggregate文本聚合【解决】spokenChars求和可用，逐集chars/shots返回。
5. export episodeIndex【提示改善】正式导出仍拒，但报错中文指引"仅用于ZIP预览，正式导出请去掉"。
6. 时长/规划预算【未解决·设计取舍】skill区分逐场预算/试读/排演、不预设字数目标，工具不校验超量拆集。
