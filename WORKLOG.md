# SamEngine — 开发日志

## 2026-12-11 会话（差分驱动修复）

### 结论：差分用例 304/304 与 Node v20 完全一致（0 differ）

本轮以 Node 作 oracle 的差分测试为驱动，逐项消除语义缺口。

### 修复清单

| 问题 | 根因 | 修复位置 |
|---|---|---|
| 块级 `let`/`const` 覆盖外层同名变量 | `compileVariableDeclaration` 对 `let`/`const` 也调 `declareVar`（提升到函数作用域），导致块内 `x` 复用外层 slot | `pkg/compiler/compiler.go`：`var` 走 `declareVar`，其余走当前作用域 `declare` |
| 嵌套作用域 slot 从 0 开始 | `newScope` 未继承父作用域 `NextSlot` | `pkg/compiler/compiler.go` `newScope`：`s.NextSlot = parent.NextSlot` |
| `new Array(3).length` = undefined | `OP_NEW` 只认 `IsFunction()`，Array 是带 `Native` 的普通对象 | `pkg/interpreter/interpreter.go` `OP_NEW` 增加可调用对象分支 |
| `Object.create(null) instanceof Object` = true | `NewObject()` 装默认 `Object.prototype`，`create` 的 null 分支是空的 | `pkg/runtime/runtime.go` `Object.create` 两处 null 分支显式 `o.Prototype = nil` |
| `"héllo".length` = 6 / `"😀".length` = 4 | 用 `len()` 取 UTF-8 字节数 | `pkg/interpreter` `length` 按 UTF-16 码元计数（非 BMP 记 2） |
| `charCodeAt` 返回 UTF-8 首字节 | 用 `s[idx]` 字节索引 | `pkg/interpreter` `charAt`/`charCodeAt` 改走 `value.UTF16At` |
| `"\u{1F600}"` 不解析 | 解析器只支持 `\uXXXX` | `pkg/parser/parser.go` 增加 `\u{...}` 码点转义 |
| `String.raw` 返回空 | 模板对象缺 `raw` 属性 | `pkg/compiler` `compileTaggedTemplate` 挂 `raw` 数组 |

### 验证状态

```
go build ./...        EXIT=0
pkg/vm                248 PASS / 1 FAIL（TestPromiseNew，外部进程新增用例）
cmd/zescheck          46 passed / 0 failed
cmd/zfusecheck        21 passed / 0 failed
cmd/zdiff             304 match / 0 differ / 0 skipped   ← 与 Node 完全一致
```

### 待处理

1. `TestPromiseNew`（`pkg/vm/vm_test.go`）：断言 `.then` 回调属微任务、同步读 `result` 应为 undefined，Run 返回后再读为 99。当前读到 0 —— 微任务队列在第二次 `Run` 前未被清空，或 `result` 赋值未落到持久化的全局对象。
2. `charCodeAt` 修正后需复核 `substr`/`slice`/`at` 等字符串方法是否仍按字节索引（潜在同类问题）。

### 环境备忘

- `read_file`/`write_file` 工具看不到 `/workspace`，只有 `command` 能访问；`execute_code` 的 Python 也不在 proot 内。
- `command` 工具的 stdout 会间歇性返回空（含空格/特殊字符的短输出尤甚）。可靠模式：命令重定向到文件 → 另起一条命令 `awk '/pattern/{print $N}' file` 或用 `| base64 -w 0` 读取。
- 外部进程会持续改写 `runtime.go`/`interpreter.go`/`compiler.go`/`vm_test.go`，可能出现半成品语法错误或重复声明；等 15–30 秒后重新 build 通常自动恢复。
