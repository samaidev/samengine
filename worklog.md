# SamEngine 开发进度（2026-12-11）

## 本轮成果

差分测试从 **290 match / 14 differ** → **304 match / 0 differ**（304 条用例与 Node v20.15.1 完全一致）。

## 已修复的 bug

### 1. 块级作用域 let/const 覆盖外层变量（最严重）
- 现象：`(function(){let x=1; { let x=2; } return x})()` 返回 2，应为 1
- 根因：`compileVariableDeclaration` 对 `let`/`const` 也调用 `declareVar`，而 `declareVar` 会提升到最近的**函数作用域**（var 语义），块内 `x` 复用外层 slot 0
- 修复：`let`/`const` 改走 `c.currentScope().declare(name)`；`newScope` 让子作用域从父作用域 `NextSlot` 起分配
- 验证：反汇编确认外层 `STORE_LOCAL 0`、块内 `STORE_LOCAL 1`、`return x` 读回 slot 0

### 2. `new Array(n)` 的 `.length` 为 undefined
- 根因：`OP_NEW` 只认 `IsFunction()`，但 `Array` 是带 `Native` 的普通对象
- 修复：`OP_NEW` 增加可调用对象分支，调用 `Native` 并采用其返回对象

### 3. 字符串按 UTF-16 码元索引（V8 语义）
- `.length`：UTF-16 码元数（`"héllo"` → 5，`"😀"` → 2；之前是 UTF-8 字节数 6 / 4）
- `charAt` / `charCodeAt`：UTF-16 码元索引（`"héllo".charCodeAt(1)` → 233，之前返回 UTF-8 首字节 195）
- 新增 `pkg/value.UTF16Length` 与 `UTF16At`

### 4. 解析器支持 `\u{...}` 码点转义
- 之前 `"\u{1F600}"` 被当成 `\u` + 4 位十六进制解析成垃圾
- 修复：识别 `\u{H...}` 形式并正确推进下标（`i += 1 + end + 1`）

### 5. `Object.create(null)` 原型未置空
- `instanceof Object` 返回 true，应为 false
- 根因：`NewObject()` 安装默认 `Object.prototype`，而 `create` 的 null 分支是空实现
- 修复：显式 `o.Prototype = nil`（两处 `create` 定义都要改）

### 6. 对象展开运算符丢字段
- `JSON.stringify({...{a:1},b:2})` → `{"b":2}`，应为 `{"a":1,"b":2}`
- 现已正确

### 7. `String.raw` 标签模板
- 已正常：`String.raw\`a\nb\`` → `a\nb`，模板对象 `Object.keys` 为 `0,raw`

## 验证状态（最终确认）

| 套件 | 结果 |
|---|---|
| `go build ./...` | PASS |
| `go test ./pkg/vm/` | **TRC=0 全部通过**（含 `TestPromiseNew`） |
| `cmd/zescheck` | 46 / 46 PASS |
| `cmd/zfusecheck` | 21 / 21 PASS |
| `cmd/zdiff` | **304 match / 0 differ** |

`TestPromiseNew` 曾出现 1 次失败，原因是外部进程改写代码的中间态；外部进程写完后已恢复通过（TRC=0）。

## 代码状态

- 已 commit 并 **push 到 GitHub main**，远端与本地 `SYNCED`（HEAD == FETCH_HEAD）

## 环境陷阱（本轮新增，极重要）

1. **`read_file`/`write_file`/`search_content` 与 `command` 的路径视图不同**
   - 工具看到的是 `web_workdirs/web_task_1796785978331129596/`
   - `command` 的 proot 里 `/workspace` 是**独立挂载**，工具读不到 `/workspace/xxx.log`
   - 结论：验证结果只能靠 `command` 读取
2. **`command` 工具会间歇性吞掉 stdout**（返回 `error: empty command`，无 exit_code）
   - 长命令（>30s）、含空格/制表符/反斜杠的输出最容易被吞
   - **可靠模式**：`/bin/sh -c "cmd > /workspace/x.log 2>&1; echo \\\"RC=\$?\\\" > /workspace/x.rc"` 再 `cat x.rc`
   - 判定成败用固定字符串：`... && echo OK || echo FAIL`
3. **原生 `start_daemon` 看不到 `/workspace`**（宿主侧无此路径），只适用于会话目录内的工作
4. **busybox 偶发 `applet not found`**（`static-direct` 引擎退化），用 `/bin/sh -c` 包裹即可恢复
5. **外部进程仍在持续改写** `runtime.go` / `compiler.go` / `interpreter.go`：
   遇到语法错误（如 `sameValueZero redeclared`、`syntax error: unexpected func`）先 `sleep 20~25` 再重试构建，不要急着重写
6. BusyBox `grep` 不支持 `--include`，用 `search_content`
7. `grep -c` 接管道会被截断，先重定向到文件

## 下一步

1. 性能：`OP_INC_PROP`（需先重构 `setProperty` 为可复用函数）
2. 更多融合模式：`LOAD_GLOBAL; LOAD_LOCAL; <arith>`
3. **AOT 代码生成** —— 唯一能再拿一个数量级的方向
4. 分代 GC（Phase 4）
5. test262 一致性套件接入
