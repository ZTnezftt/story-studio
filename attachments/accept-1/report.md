# 验收复测 accept-1（test/clean 915263c，合并 dev 9b8f63f）

项目 projects/accept-1：稿A 30集、稿B 5集、第1集分镜4镜、资产5卡、逐集草稿25集。

1. export非法请求【通过】空output报"output 需要非空文件路径，请指定作品外的新文件名或省略 output"；预览带output报"preview 不写 ZIP，请去掉 output。保存预览用 --format agent --json-out 新文件"；单项带output报"output 仅用于 ZIP。单项导出请去掉 output，用 --raw 读取正文"。三者均未落文件。合法单项--raw出正文；ZIP预览需target指定剧本（多稿AMBIGUOUS列两稿id/集数），selectionFile打包成功891字节。
2. 资产误用自救【通过】find --kind setting报"setting 是用途。查场景卡用 asset find --kind location，查主场景用 asset uses 名称 --role setting"；uses --kind setting报"unknown option --kind. 查镜头用途用 asset uses 名称 --role setting，查场景卡用 asset find --kind location"；新建costume卡报"kind 应为 character、prop、location"。
3. catalog双稿【通过】parent=稿A returned=30、parent=稿B returned=5；kind=episode returned=35带root区分两稿。
4. catalog分页【通过】kind=block默认40条nextOffset=40，at=2沿offset 40/80/120取40/40/40/20共140条取全。help写明"列剧本下的集或按 kind 查 episode、storyboard 默认每页 100 条，其余 40 条。续页沿用 at，将 nextOffset 传给 offset"。
5. compact字段【通过】checkout --compact stdout含key=a1、content正文块、hash；--full-out文件含basis（project/snapshot/target/at/editHead）与完整product。一次调用两处合起来可定位key、正文、依据。
6. 锁误用恢复【通过】持锁renew --raw报"renew --raw is unsupported. Set STUDIO_SESSION and run studio DIR renew without --raw. Keep the existing session" exit2；unlock --raw同类。lock-status仍locked=true owner=accept；去掉--raw renew成功、unlock后locked=false。
7. 输出不覆盖【通过】同名ZIP重试报"output requires an unused filename... Existing files are never replaced. For --json-out or --full-out use DIR/ for a unique name"，原文件md5不变；--json-out传已有目录两次生成studio-4060226854.json、studio-545538506.json不同文件。
8. 草稿连锁待核【通过】25集草稿，修订第2集后handoff draftProgress={saved:25, review:[3], reviewCount:1, firstMissing:26}，只波及下一集。
9. visible复核提示【通过】吴秀莲仅旁白提及未出场误登visible+voice：audit issues=[]但reviewHint="全库只查结构与登记，未核画面和发声。交付前用 asset audit --selection-file 预览.json，逐集检查用 asset compare --all --episode 集号"；compare 吴秀莲暴露m4 visibleWithoutPicture+voiceWithoutSpeaker，counts含visibleWithoutPicture:1。
10. 换序盲测【通过】未查手册，help save直接写明"换序用分镜根的 id 和 ifMatch，将 set 换成本地 swap 数组（两个镜头短名，如 m2、m3）"；get分镜取ifMatch，save preview swap m1/m2成功，summary"移位 2 镜，顺序有变"，order前后对照正确。

卡点：分镜import需单集basis（先checkout）；episode context需先存创作配置；ZIP多稿须target指定剧本，AMBIGUOUS消息未明说用target字段（help参数表有target）。
