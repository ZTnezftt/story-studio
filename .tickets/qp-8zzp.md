---
id: qp-8zzp
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# export报错不指明条件

output三条件任一不满足报同一句。AMBIGUOUS三处。

## Acceptance Criteria

报错指明具体条件


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

export 的空路径、预览带 output、单项导出带 output 分别提示纠正方法，保留 ZIP 防覆盖。命令失败才增加提示。多剧本、多分镜已有不同 AMBIGUOUS 提示和候选信息，本轮未更改选稿逻辑。复测上述三种非法请求不落文件，再试合法 ZIP 和单项 --raw。见 TestRecoveryHints 与 tests/delivery.py。

**2026-12-30T10:55:50Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
