# 交换格式测试数据

下列文件只含编号占位内容，用于检查导入、来源引用和导出。

| 输入 | 文件 | 用途 |
| --- | --- | --- |
| A | [novel/1](../../examples/fixture/novel.json) | 一章五段，提供段落标识 |
| B | [screenplay/1](../../examples/fixture/screenplay.json) | 单集剧本，可以独立导入。由 A 提交时可另附 b9 到 p5 的取材关系 |
| C | [storyboard/1](../../examples/fixture/storyboard.json) | 八镜，使用 B 的单集凭据提交 |

在仓库根目录执行 `bin/studio "$(mktemp -d)/demo" demo` 可检查三者的引用关系。字段定义见[产物规范](formats.md)。
