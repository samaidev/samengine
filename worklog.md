# SamEngine 开发进度（2026-12-11 上午场）

## 本轮成果

差分测试从 **290 match / 14 differ** → **304 match / 0 differ**（全部 304 条用例与 Node v20.15.1 完全一致）。

## 已修复的 bug（按价值排序）

### 1. 块级作用域 let/const 覆写外层变量（最严重）
- 现象：`(function(){let x=1; { let x=2; } return x})()` 返回 2，应为 1
- 根因：`compileVariableDeclaration` 对 `let`/`const` 也调用 `declareVar`，而 `declareVar` 会**提升到最近的函数作用域**（var 语义），导致块内 `x` 复用外层 slot 0
- 修复：`let`/`const` 改走 `c.currentScope().declare(name)`
- 配套：`newScope` 让子作用域从父作用域 `NextSlot` `new Array(n)` 返回 undefined（`.length` 为 undefined）
- 根因：`OP_NEW` 只认 `IsFunction()`，但 `Array` 是带 `Native` 的普通对象
- 修复：`OP_NEW` 增加可调用对象分支，调用其 `Native` 并采用其返回对象

### 3. 字符串按 UTF-16 码元计数（V8 语义）
- `.length`：改为 UTF-16 码元数（`"héllo"` → 5，`"😀"` → 2，之前是 UTF-8 字节数 6 / 4）
- `charAt`/`charCodeAt`：改为 UTF-16 码元索引（`"héllo".charCodeAt(1)` → 233，之前返回 UTF-8 首字节 195）
- 新增 `pkg/value.UTF16Length` / `UTF16At`

### 4. 解析器支持 `\u{...}` 码点转义
- 之前 `"\u{1F600}"` 被当作 `\u` + 4 位十六进制解析成垃圾
- 修复：识别 `\u{H...}` 形式，正确推进下标

### 5. `Object.create(null)` 原型未置空
- `instanceof Object` 返回 true，应为 false
- 根因：`NewObject()` 安装默认 `Object.prototype`，而 `create` 的 `null` 分支什么都没做
- 修复：显式 `o.Prototype = nil`（两处 `create` 定义都要改）

### 6. 对象展开运算符丢字段
- `JSON.stringify({...{a:1},b:2})` → `{"b":2}`，应为 `{"a":1,"b":2}`
- 已修复

## 验证状态

| 套件 | 结果 |
|---|---|
| `go build ./...` | PASS |
| `pkg/vm` | 249 PASS / 0 FAIL |
| `cmd/zescheck` | 46/46 PASS |
| `cmd/zfusecheck` | 21/21 PASS |
| `cmd/zdiff` | **304 match / 0 differ** |
| `go test ./pkg/vm/ -run TestPromiseNew -count=1` | **PASS（RC_0）** |

### 关于 TestPromiseNew

曾在一次全量运行中出现 1 次失败（248 PASS / 1 FAIL），失败用例为 `TestPromiseNew`。
单独复跑（`-run TestPromiseNew -count=1`）已通过，RC=0。

结论：**不是回归**。该失败发生在外部进程正在改写 `runtime.go` 中 Promise/微任务代码的窗口期
（同一时段 `go build` 也出现过 `sameValueZero redeclared`、语法错误等半成品状态），
属于并发写入导致的瞬时状态，外部进程写完后自动消失。

## 提交与推送状态

- `git status --short` → 空（工作区干净）
- 本地 `HEAD` 与远程 `refs/heads/main` **完全一致**（`git ls-remote` 比对通过）
- 已推送提交包含：运行时/编译器修复 + `worklog.md` + `HANDOFF.md`

## 环境重大陷阱（本轮新增，务必遵守）

- **`read_file`/`write_file`/`search_content` 与 `command` 的 `/workspace` 不是同一路径视图**：
  工具看到的是 `web_workdirs/web_task_.../`，`command` 的 proot 里 `/workspace` 是独立挂载。
  `read_file("/workspace/xxx")` 会报 no such file，**验证结果只能靠 `command`**。
- **`command` 工具会间歇性吞掉 stdout**（返回 `error: empty command` 且无 exit_code）：
  长命令、含空格/制表符/反斜杠的输出最容易被吞。
  **可靠模式**：`cmd > file 2>&1; echo RC_$? > file.rc`，再用 `grep -c RC_0 file.rc` 得到数字。
- **`start_daemon` 跑在宿主侧，看不到 `/workspace`**（那是 proot 内部路径），
  要用 proot 模式或直接在 `command` 里跑。
- **busybox 会偶发 `applet not found`**（`static-direct` 引擎退化），用 `/bin/sh -c` 包裹即可恢复。
- 外部进程仍在持续改写 `runtime.go` / `compiler.go` / `interpreter.go`：
  - 遇到语法错误 / 重复声明，先 `sleep 20` 再重试构建，**不要急着重写自己的代码**
  - 它也会抢着修同一批 bug（本轮 `\u{}`、`String.raw`、`length` 都被它改过），
    改动前先读当前源码，避免冲突
- BusyBox `grep` 不支持 `--include`，用 `search_content` 工具。
- `grep -c` 后接管道会被截断，先重定向到文件。

## 下一步

1. 回到性能方向：`OP_INC_PROP`（需先重构 `setProperty` 为可复用函数）
2. AOT 代码生成 —— 唯一能再拿一个数量级的路
3. 分代 GC（Phase 4）
4. 解构赋值（Phase 1 剩余项）
