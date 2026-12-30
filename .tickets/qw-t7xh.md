---
id: qw-t7xh
status: open
deps: []
links: []
created: 2026-12-30T14:01:26Z
type: bug
priority: 1
tags: [code, hard, workflow]
---
# overrun系统性超限：对白量与镜长未对齐，要求重新审视

严重程度高：三轮长流程约三成镜超限（evidence-1每集7-9镜、accept-3每集3-9镜/103镜），最甚估读11秒塞5秒镜长需9.78字/秒，正常语速4-5字/秒。根源：剧本与分镜两阶段无时长契约，剧本按字数密度写、分镜按60秒切，约束只在分镜prepare才暴露，span靠agent自觉使用率低。要求研发重新审视设计而非skill缓解：剧本保存附带估读总时长/逐段秒数只报告不拦截；分镜镜长由对白反推或自动span切分建议。附证据评估方案。

## Acceptance Criteria

长流程overrun降至偶发（<5%镜），或给出设计层方案与证据

