# SamEngine 交接文档

> 本文件是本轮（2026-12-11）最新交接记录。`worklog.md` 记录的是当天上午场的修复明细。

## 当前状态（已验证，可信）

```
go build ./...        PASS
pkg/vm 全量           PASS（0 FAIL）
cmd/zescheck          46/46 PASS
cmd/zfusecheck        21/21 PASS
cmd/zdiff             304 match / 0 differ（与 Node v20.15.1 全一致）
git status            干净，HEAD == origin/main
```

**基线提交：`043e316 docs: record TestPromiseNew conclusion and env traps`**

## 本轮已修复的 6 个真实 bug

1. **块级 `let`/`const` 覆写外层变量**（最严重）
   `compileVariableDeclaration` 对 `let` 也调 `declareVar`（var 语义 → 提升到函数作用域），
   导致 `{ let x = 2 }` 复用外层 slot 0。改走 `currentScope().declare(name)`；
   `newScope` 让子作用域从父作用域 `NextSlot` 起分配。

2. **`new Array(3).length` 为 undefined**
   `OP_NEW` 只认 `IsFunction()`，但 `Array` 是带 `Native` 的普通对象。补可调用对象分支。

3. **字符串按 UTF-16 码元计数**
   `.length` 和 `charAt`/`charCodeAt` 之前用 UTF-8 字节。新增 `value.UTF16Length` / `UTF16At`。

4. **解析器不支持 `\u{...}` 码点转义** —— 补上 `\u{H...}` 形式。

5. **`Object.create(null)` 原型没置空** —— 空分支里补 `o.Prototype = nil`（两处 `create`）。

6. **对象展开运算符丢字段** —— `{...{a:1},b:2}` 之前只剩 `b`。

## ⚠️ 本轮踩到并已回滚的坑（务必读）

### OP_INC_PROP 融合失败 → 全量回归，已回滚

我尝试为 `o.count++` 加 `OP_INC_PROP` 融合优化，结果**破坏了 `OP_SET_PROPERTY` 整个分支**，
导致所有普通属性赋值失效（`var o={n:0}; o.n=o.n+1; o.n` 返回 0，`pkg/vm` 28 个用例失败）。

**根因**：插入代码的 Python 脚本用 `case bytecode.OP_SET_PROPERTY:` 作锚点，
`c.replace(anchor, new + anchor)` 时把锚点算进了替换文本范围，**锚点被吞掉**，
`OP_SET_PROPERTY` 的 case 标签消失，其函数体被并进了 `OP_INC_PROP`。

**教训（最重要）**：
- 用字符串锚点做代码插入后，**必须立刻 diff 验证** 被修改的分支仍在（`git diff` 看是否有大量意外删除行）。
- 更安全的做法：用**行号**或 `insert_before_marker` 语义，插入后 `grep -c "case bytecode.OP_SET_PROPERTY"` 应仍为 1。
- 任何编译器/解释器改动后，**先跑 `pkg/vm` 全量**，它是 249 个用例的行为护栏。

另外发现：`o.n++` 的实际字节码**不是** `GET_PROPERTY; DUP; INC; SET_PROPERTY; POP`，而是
```
LOAD_LOCAL obj; GET_PROPERTY n; STORE_LOCAL tmp; LOAD_LOCAL obj; LOAD_LOCAL tmp; INC; SET_PROPERTY n; POP
```
所以即便插入正确，原融合模式也匹配不上。**改融合规则前必须先反汇编确认序列**（`cmd/zdisasm`）。

## 环境陷阱（本轮新增，极重要）

- **`command` 工具会吞掉 stdout**。可靠通道只有两个：
  1. `background=true` + `command_output` 轮询（**最可靠，本轮全靠它**）
  2. `cmd > file 2>&1; echo RC=$? >> file` 然后 `read_file` 读文件
- **`read_file` / `write_file` 能读写 `/workspace/samengine/**`，但 `/workspace` 根目录不行**。
  `search_content` 可能命中宿主的**另一份过时副本**，判断代码实际内容要以 `read_file` 为准。
- `start_daemon` 跑在宿主侧，看不到 proot 的 `/workspace`；且 `args` 传 `["-c", "script"]` 会重复注入报语法错误。
- busybox 偶发 `applet not found`，一律用 `/bin/sh -c "..."` 包裹。
- **`go run` 会命中构建缓存显示旧二进制**，必须 `go build -o /workspace/xxx` 再执行。
- 外部进程持续改写 `runtime.go` / `compiler.go` / `interpreter.go`，会**抢占修同一批 bug**
  （本轮 `\u{}`、`String.raw`、`length`、`hasSetterFor` 都被它改过）。
  **改前先 `read_file` 读当前内容**，改后立刻 `git diff` 核对。

## 构建与测试命令（复制即用）

```bash
# 构建
cd /workspace/samengine && GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go build ./...

# 单元测试
cd /workspace/samengine && GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go test ./pkg/vm/ -count=1

# 差分测试（需要 Node，约 1~2 分钟，务必用 background=true）
cd /workspace/samengine && GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go build -o /workspace/dz ./cmd/zdiff && /workspace/dz

# 融合器测试
cd /workspace/samengine && GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go build -o /workspace/fc ./cmd/zfusecheck && /workspace/fc

# 反汇编（改融合规则前必做）
cd /workspace/samengine && GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go run ./cmd/zdisasm
```

## 下一步（按优先级）

1. **`OP_INC_PROP`** —— 重做。正确步骤：
   a) 先反汇编确认 `o.count++` 真实序列（如上，是 7~9 条，含两次 `LOAD_LOCAL obj`）；
   b) 加 opcode 后**立刻** `grep -c "case bytecode.OP_SET_PROPERTY"` 确认仍为 1；
   c) 融合规则按真实序列写；
   d) 跑 `pkg/vm` 全量 + `zdiff` 双重验证。
2. **AOT 代码生成** —— 唯一能再拿一个数量级的路。
3. **分代 GC**（Phase 4）。
4. **解构赋值**（Phase 1 剩余项）。

## 凭证与推送

- 仓库：`samaidev/samengine`（private）
- 推送：`git push https://samaidev:<TOKEN>@github.com/samaidev/samengine.git HEAD:main`
- 验证同步：`git ls-remote <url> refs/heads/main` 与 `git rev-parse HEAD` 比对
