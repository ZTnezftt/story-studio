# 分镜V2验收+长流程盲测（dev 43fa5f6，test/clean 1909e29）
底座 projects/accept-v2：8集剧本逐集串行（对白202/157/175/117/281/206/234/223字，均值199.4）+8集分镜V2共93镜（含插镜1）+资产25卡92镜登记+ZIP 25626字节。锁已释放，未切分支未改代码未提交git。
1 V2正文【通过】speaker/text直写，长句拆多镜（ep1镜2-3），无span/use/sources手写；prepare只封装。
2 估时【部分】targetMs/knownDurationMs/readMs三者显示；overrun逐集6/2/3/1/6/3/5/6共32/92镜≈35%，与上轮三成持平未降。ep5整集估读70250>60s目标，警告明确"单靠跨镜无法解决"。
3 审核层【通过】故意改词+删对白preview summary.review报reviewAudio候选+2条unmatchedDialogue；shot-context coverageIssues列原文对照。缺点：ep1正常拆句也报17条pending+unmatched重复，噪声。
4 资产/visible【通过】25卡，92镜setting/visible131/voice69，audit mapped92 missing0，compare全选稿finding0 suspect0；castGaps5（名单有人无镜依据）。
5 局部修改【通过】插镜新身份镜号重排；swap换序shotsMoved2身份保留，swap误放set内报错UNKNOWN_FIELD指path。
6 换版【通过】剧本b38改词pendingScriptChanges定位镜12，rebind预览scriptChanges/updatedShots，confirm提交后pending清零basisAt更新。
7 导出【通过】json/text/csv/shotlist/md五格式，ZIP三文件8集93镜492.9秒，逐镜文字稿无虚构。
8 长流程：镜数16/12/12/9/13/10/10/11，场景3/2/2/1/1/1/1/3。卡点：missingPicture需每镜画面段；coverage pending噪声；密度前4集低后段达标。
