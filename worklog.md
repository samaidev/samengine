# SamEngine 开发工作日志

## 目标
用 Go 实现纯 Go 的 JavaScript 引擎（带 JIT），完全对标 V8 的功能和性能。
仓库：`https://github.com/samaidev/samengine`（private）

---

## 2026-12-10 会话记录

### commit 11b00a4 — 修复循环 break/continue 核心缺陷（重要）

**这是本次会话最重要的发现**：`break` / `continue` 在循环中一直是坏的。

#### 问题根因

1. **`breakTargets` 只在 `compileSwitch` 中 push**，所有循环（for/while/do-while/for-in/for-of）
   都没有 push break target。于是 `break` 发射的 `OP_JUMP 0` 永远没有回填，跳转到 PC=0。
2. **`continueTargets` 完全不存在**。普通 `continue` 发射 `OP_JUMP 0`，注释写着
   "backpatched by loop"，但循环从未回填它 —— 同样跳到 PC=0。
3. **labeled continue 的绑定错误**：`patchLabeledContinues` 只看 `labelStack` 栈顶，
   内层循环结束时就抢走了 `continue outer`，导致跳回内层而不是外层。

之前测试没发现是因为测试用例都用了简单循环（`for(var i=0;i<3;i++) x+=i`），
没有在循环体里用 break/continue。

#### 修复方案

**新增字段**（`pkg/compiler/compiler.go`）：
```go
continueTargets [][]int   // 每个循环一层的普通 continue 跳转 PC
pendingLabel    string    // 等待绑定到下一个循环的 label
labelBreaks     map[string][]int  // label -> break 跳转 PC
labelContinues  map[string][]int  // label -> continue 跳转 PC
labelStack      []string          // 当前 label 栈
```

**核心机制**：
- 每个循环入口：`continueTargets = append(..., nil)` + `breakTargets = append(..., nil)`
- 循环体编译完、update 表达式之前：回填普通 continue 到 `continuePC`
  - for 循环：`continuePC` = update 表达式起始 PC（**不能是 loopStart，否则跳过 i++ 死循环**）
  - while 循环：`continuePC` = `loopStart`（test 表达式）
  - do-while：`continuePC` = test 表达式 PC
- 循环结束：回填普通 break 到循环结束 PC
- `LabeledStatement`：若 body 是循环，设 `pendingLabel = labelName`
- 循环入口取 `ownLabel := c.pendingLabel; c.pendingLabel = ""`，**只有拥有该 label 的循环**
  才会在自己的出口 patch 该 label 的 continue
- `isLoopStmt()` 辅助函数判断 statement 是否循环

#### 验证结果
```
plain continue inner   = 6   ✓
labeled continue       = 3   ✓
labeled break          = 0   ✓
plain break inner      = 3   ✓
while continue         = 3   ✓
```
全部 VM/lexer/module 测试 PASS。

---

### commit ee2c638 — 语法特性补全

- Rest 解构：`var [a, ...b] = [1,2,3,4]`（新增 `OP_ARRAY_SLICE` 操作码）
- String spread：`[..."hello"]` → `["h","e","l","l","o"]`
- 对象解构默认值：`var {a=1, b=2} = {a:10}`
- 数组解构默认值：`var [a=10, b=20] = [1]` → `a=1, b=20`
- `Number.toPrecision` / `toExponential`
- `Array.from` 带 map 函数
- `Reflect.defineProperty` / `isExtensible`
- **`OP_JUMP_IF_NOT_UNDEF` 解释器 handler**（之前编译器在默认参数里一直在 emit，
  但解释器从未实现 handler）

---

## 构建与测试（Android proot 环境特殊说明）

### 关键：`/workspace` 是 noexec 挂载
Go 编译出的二进制**不能**在 `/workspace` 下执行，必须输出到 `/root/`。

### 正确命令
```bash
cd /workspace/samengine
GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp /usr/lib/go/bin/go build ./...

# 测试：先编译成二进制放 /root，再执行（不能直接 go test）
GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp \
  /usr/lib/go/bin/go test -c -o /root/vmtest ./pkg/vm/
timeout 90 /root/vmtest -test.timeout 80s
```

### 环境陷阱
- `go` 不在 PATH，用完整路径 `/usr/lib/go/bin/go`
- `cd xxx && go ...` 会导致 `inaccessible or not found` —— **用 `;` 分隔，不要用 `&&`**
- `go test` 直接跑会失败（需要 exec 临时 binary），必须 `go test -c` 后手动执行
- `pkill -f vmtest` 会杀掉 proot 主进程（vpid 1），**绝对不要用**
- 用 `timeout N` 包住测试执行，防止死循环测试卡住工具

---

## 待办（按优先级）

1. **Class static fields** — `static x = 42` 解析器不支持
   （`ast.MethodDefinition` 已加 `Init Expression` 字段，解析器和编译器待实现）
2. **Baseline JIT** — `pkg/jit` 接口签名不匹配
3. **分代 GC** — Phase 4
4. **goja 兼容接口** — `pkg/gojaapi` 已有骨架
5. **test262 测试集接入**
6. **ESM 模块系统完善**

## 已知未实现语法
- `static x = 42`（class 静态字段）
- 其余 Phase 3 特性已基本齐备
