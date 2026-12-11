# SamEngine 工作日志 2026-12-11（夜）

## 一、本轮发现并修复两个严重正确性 bug

### Bug 1：属性/元素复合赋值完全无效（编译器）

**症状**：`o.n += 2` 之后 `o.n` 仍是原值；`a[0] += 10` 同理。复合赋值在成员访问上
是**静默 no-op**，不报错、不写入。

**实测**（修复前）：

| 表达式 | SamEngine | Node |
|---|---|---|
| `var o={n:1}; o.n += 2` | `o.n == 1` ❌ | `3` |
| `var a=[1,2,3]; a[0] += 10` | `a[0] == 1` ❌ | `11` |

**根因**：`pkg/compiler/compiler.go` 的 `compileAssignment` 复合赋值分支先编译左值、
再编译右值、再发运算 opcode，最后进入"存储结果"段——而那段**只有
`if ident, ok := n.Left.(*ast.Identifier)` 一个分支**，`MemberExpression` 根本
进不去。算出来的值就留在栈上被丢掉。

**修复**（`compileAssignment` 重写 + 新增 `emitCompoundOp` 辅助）：

- 标识符分支：保持原样（local / upvalue / global 三路）。
- `a[i] op= y`：把 obj 与 idx 分别落进 `$co`/`$ci` 临时槽，**各自只求值一次**，
  然后 `old = $co[$ci]` → `new = old op y` → `SET_ELEMENT`，栈上留 `new`。
- `o.p op= y`：obj 落 `$co` 槽，`old = $co.p`（走 IC）→ `new = old op y` →
  `SET_PROPERTY`，栈上留 `new`。
- 抽出 `emitCompoundOp(opAssign string)` 统一 12 种运算符的 opcode 映射。

**顺带修好的语义**：接收者与下标各只求值一次（`f().n += 1` 只调一次 `f()`）、
setter 正常触发、表达式值是被赋的新值（`(o.n += 2)` 得 `3`）。

新增 `pkg/vm/compound_assign_test.go`：**26 个用例**，覆盖 12 种运算符 ×
属性/元素两种形态，以及 receiver-once、index-once、setter、循环累加等边界。

---

### Bug 2：以 `/` 开头的字符串字面量被当成正则（编译器）

**症状**：`"/"` 的 `typeof` 是 `"object"`、`.length` 是 `undefined`、
`"a" + "/" + "b"` 得到 `a///b`。

**实测**（修复前）：

| 表达式 | SamEngine | Node |
|---|---|---|
| `typeof "/"` | `object` ❌ | `string` |
| `("/").length` | `undefined` ❌ | `1` |
| `"a" + "/" + "b"` | `a///b` ❌ | `a/b` |

**根因**：`pkg/compiler/compiler.go` 的 `compileLiteral` 开头：

```go
if raw, ok := n.Value.(string); ok && len(raw) > 0 && raw[0] == '/' {
    c.emit(bytecode.OP_NEW_REGEX, ...)   // 任何以 / 开头的字符串都被当正则
    return
}
```

正则字面量与字符串字面量的 `Value` 都是文本，**值本身无法区分**，只有 `Raw`
能区分：正则的 `Raw` 以 `/` 开头，字符串的 `Raw` 带引号。原实现只看 `Value[0]`，
于是 `"/"`、`"/abc"`、`"/usr/local/bin"` 全被编译成 RegExp。

**修复**：增加 `Raw` 引号判断——`n.Raw[0]` 是 `"`、`'` 或反引号时视为字符串：

```go
if raw, ok := n.Value.(string); ok && len(raw) > 0 && raw[0] == '/' &&
    n.Raw != "" && n.Raw[0] != '"' && n.Raw[0] != '\'' && n.Raw[0] != '`' {
```

新增 `pkg/vm/string_literal_regex_test.go`：**21 个用例**（14 个字符串形状 +
7 个正则回归，确认真正则、flags、source、replace、match 全部不受影响）。

---

## 二、最终验收（全绿）

| 项目 | 结果 |
|---|---|
| `go build -buildvcs=false ./...` | **RC=0** |
| `go vet ./pkg/compiler/ ./pkg/vm/` | **RC=0** |
| `go test ./pkg/vm/ -count=1` | **ok（含新增 47 个子用例）** |
| `go test ./... -count=1` | **ALL_RC=0**（vm / lexer / module / gojaapi 全 ok） |
| `zdiff`（Node oracle 差分） | **304 match / 0 differ / 0 skipped** |

## 三、OP_INC_PROP 性能裁决（沿用上轮结论）

`-benchtime=200x -count=5`，arm64：

| 基准 | 中位数 |
|---|---|
| `IncPropFused` | **~2.60 ms** |
| `IncPropUnfused` | **~120.7 ms** |

融合快约 **46 倍**，fused 方差极小。**融合优化保留。**

> 上轮曾误判"融合更慢"，原因是两版基准脚本不等价（unfused 未跑满 10000 次）。
> 教训：基准出现数量级差异时，先怀疑基准写错。

## 四、环境要点（下轮直接用）

1. `command` 会静默吞 `go test` 类命令（`error: empty command`），`go build` 稳。
   **解法**：写 `.sh` 脚本 → `command(cmd="/bin/sh /workspace/x.sh")` →
   输出重定向到文件 → `read_file` 读。首次被吞重试 2~3 次即成功。
2. 长任务用 `command(background=true)`，`command_output` 取状态。
3. `/workspace` 是 noexec，测试二进制要 `-o /root/`。
4. `bytecode.Function` 字段：`LocalCount` / `Constants` / `ParamCount`；
   嵌套函数在 `Constants` 里（`*bytecode.Function` 类型）。
5. 探测脚本用完即删（`cmd/zprobe` 等），远程仓库里本来没有这些目录。

## 五、下一步

1. 用 GitHub API 推送本轮的修复（`compiler.go` + 2 个测试 + 本日志）。
2. 继续找正确性窟窿——本轮两个 bug 都是"静默错误"，说明差分覆盖不足。
   建议扩大 `zdiff` 的用例池，重点加：复合赋值、字符串边界、正则边界。
3. 之后再谈优化：把 `+=` 常量累加融成 `ADD_PROP_IMM` 之类。
