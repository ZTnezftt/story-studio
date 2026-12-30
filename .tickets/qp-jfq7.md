---
id: qp-jfq7
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 1
tags: [code, hard]
---
# visible准确性无校验

check_roles只查role-kind匹配，audit只查覆盖，提到≠在场多登无法发现。

## Acceptance Criteria

加启发式警告：visible无提及且非说话人提示复核


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

附件已报 1499 条疑点，原有选稿 audit 和 compare 能查只提及、发声、画面错配。全库覆盖容易被误读。Agent 输出现在提示检查边界，选稿登记齐但需复核时给逐集检查方法，Skill 禁止按演员表顺序填用途。保留 JSON 和人工判定，避免误拦省略画面。tests/agent_accuracy.py 已验证错稿、正稿和旧选择。请盲测能否主动修正，另核对仅提及者。

**2026-12-30T10:55:51Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
