# SamEngine — 开发日志

## 2026-12-12 会话（静默错误专项：闭包 / 复合赋值 / 正则标志）

### 结论：差分用例 362/362 与 Node v20 完全一致（0 differ），web 侧确认零差异

本轮继续以 Node 为 oracle 做差分，专门挖「不报错、只算错」的静默 bug。
用例池从 304 扩到 362，新增约 60 条，分三组：

- 复合赋值：`op=` 全部 12 种运算符 × 属性 / 元素 / 嵌套 / 副作用求值次数
- 字符串边界：以 `/` 开头的字面量、`/` 前缀、空串、多字节、转义
- 正则边界：`source` / `flags` / 各标志属性 / `lastIndex` / 分组

### 修复清单（三个都是静默错值，不抛异常）

| 问题 | 现象 | 根因 | 修复位置 |
|---|---|---|---|
| **嵌套函数看不见外层 `var`** | `(function(){var calls=0;function g(){calls++}g();g();return calls})()` 返回 `0`（Node 为 `2`） | 函数体里只预置了**函数声明**，没有预置 `var`。嵌套函数 `g` 先被编译，此时外层的 `var calls` 还没 `declare`，`g` 内把它解析成了**全局变量**。字节码证据：`OP_INC_GLOBAL_POST` / `OP_LOAD_GLOBAL` | `pkg/compiler/compiler.go`：新增 `hoistVarDeclarations` / `walkVarDeclarations` / `walkVarStmt`；`compileFunctionDeclaration` 与 `compileFunctionExpression` **两处都要调用** |
| 成员复合赋值**完全不写回** | `o.n += 2`、`a[0] += 10` 静默 no-op | 复合赋值收尾的存储分支只处理 `*ast.Identifier`，`MemberExpression` 进不去 | `pkg/compiler/compiler.go` `compileAssignment`：新增成员路径；`o.p op= y` 走**纯栈方案**（`DUP` + `GET_PROPERTY` + op + `SET_PROPERTY`，接收者只求值一次，不跨调用持槽）；`a[i] op= y` 用 `declareScratch` 三槽 |
| 正则**标志属性缺失** | `/x/g.global`、`/x/i.ignoreCase` 返回 `undefined`（`.flags` 正常） | `OP_NEW_REGEX` 只设 `source` / `flags` | `pkg/interpreter/interpreter.go`：按位补 `global` / `ignoreCase` / `multiline` / `dotAll` / `unicode` / `sticky` / `hasIndices` + `lastIndex = 0` |

### 关键坑（下一轮别再踩）

1. **`currentScope().declare()` 按 scope 独立编号**。在块作用域里为临时槽取号，会与
   外层函数的用户变量**撞号**（实测 `calls` 与 `$co` 都拿到 slot 3），赋值直接把计数器冲掉。
   临时槽必须走 `declareScratch()`（提升到**函数作用域**并同步中间 scope 的 `NextSlot`）。
2. **只修补一条编译路径无效**。IIFE 走 `compileFunctionExpression`，给
   `compileFunctionDeclaration` 加 hoisting 完全不生效——这正是闭包 bug 首次"修了却没修好"的原因。
3. **`hoistVarDeclarations` 的落点**：在 `pushScope(true)` **之后**调用是正确的，
   当前 scope 就是该函数体自己的帧；若在之前调用会落到父帧上，同样错。
4. AST 字段名：`BlockStatement.Body`（**不是** Statements）、`SwitchCase.Consequent`、
   `LabeledStatement.Body`；`for-of` 复用 `ForInStatement`（`IsOf` 区分），**没有** `ForOfStatement`。
5. `value` 包构造器只有 `value.Bool` / `value.Number`，**没有** `value.Boolean` / `value.Int`。

### 验证状态

```
go build ./...        RC=0
go vet ./...          RC=0
go test ./...         RC=0（全绿）
pkg/vm CA_RC=0 / VM_RC=0
cmd/zdiff             362 match / 0 differ / 0 skipped   ← 与 Node 完全一致（304 → 362）
```

新增回归测试 `pkg/vm/regress_silent_test.go`，把上述三类 bug 逐条钉住：
`TestClosureSeesEnclosingVar`（5 例）、`TestMemberCompoundAssign`（9 例 + 2 条求值次数断言）、
`TestRegExpFlagProperties`（9 条布尔 + lastIndex / flags / source）。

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
