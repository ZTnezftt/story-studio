# 第三轮验收+长流程盲测报告（accept-3）

底座：projects/accept-3，8集剧本逐集串行（对白271/182/307/188/116/185/283/161字，含旁白均值216字）+8集分镜103镜（16/12/14/13/11/13/13/11）+资产28卡+风格+逐镜登记103镜+交付ZIP预览8集525.5秒warnings空，实际打包28009字节。锁已释放，未切分支未改代码未提交git。

## 逐项验收

1. **prepare输出已存在【通过】** 重跑同一board1.json：exit1，PREPARE_IO明确报旧文件路径+修改时间+「本次未生成文件，勿提交旧稿，请换新路径重试」，path/existingMtimeNs齐全，旧文件md5不变。未自动唯一命名，但指引明确不会误交旧board。
2. **visible疑点分级【部分通过】** audit/compare疑点31条/103镜（上轮109条），counts：visibleWithoutPicture17、actionWithoutVisible12、actionWithoutCast3、speakerVisibleWithoutPicture1，castGaps8，priority均为review。噪声仍在：car因画面写「车/宾利」不写全名「黑色宾利」多次报visibleWithoutPicture，bag同类；但总量大幅下降且分级可读。
3. **无卡说话人voice【通过】** 无卡voice wangshu被拒INVALID_REFERENCE，明确指引同批elements新建character并填字段、只闻其声无需visible；同批建王叔卡后电话镜voice登记成功，门外父母同理。
4. **span越界【通过】** span[0,999]对7码点原文：INVALID_REQUEST报「原文长度7个Unicode码点，0<=start<end<=7」，path=/shots/10/audio/0/span，exit1。
5. **资产输入错误定位【通过】** 坏evidence报需catalog对象ID、内联JSON报请用@batch.json、文件不存在NOT_FOUND、坏JSON报行列、坏kind报三类，全部path=/file、exit1、无原文/Errno泄漏。
6. **跨集回读【通过】** 修订第1集草稿后draftProgress review=[2]仅下一集，read第2集提示依据已变needsReview；第2集照用原文保存后review清零，未波及第3集。
7. **长流程数据** 场景数3/3/3/2/2/2/2/2，后段客厅单场景为主（对质戏合理）；镜数11-16/集；对白均值216达标但单集波动大（116-307），prepare overrun警告每集3-9镜；台词母题「照顾/资助/羡慕」复现为原著驱动，示弱句式仍多次。
8. **新卡点** context --out已存在拒绝并建议新文件名（明确）；audit selection-file需episodeIndex=true的ZIP预览，首次用普通预览被拒，报错指明要求、help export有完整说明，自救成功；分镜总时长多集超60秒（ep3 80.5秒）与对白量绑定。
