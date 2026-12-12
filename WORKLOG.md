# SamEngine 工作日志

## 2026-12-12 — `o.n += k` 常量化融合 + `+` 运算符 ToPrimitive 修复

### 1. 新增 `OP_{ADD,SUB,MUL}_PROP_IMM` 融合指令

编译器把 `LOAD_LOCAL o; DUP; GET_PROPERTY c; <OP>_INT imm; SET_PROPERTY c; POP`
六条指令折叠成一条 `OP_ADD_PROP_IMM`（`Operand = objSlot | propConst<<16`，
`Instruction.Extra` 承载立即数），行为对齐既有的 `OP_INC_PROP`。

确定性度量（`cmd/zbc` dump，不受本机基准噪声影响）：

| 形态 | 循环体内的指令 | 整个函数指令数 |
|---|---|---|
| `o.n += 1`（融合后） | **1**（`OP_ADD_PROP_IMM`） | 19 |
| `o.n++`（既有融合） | 3（`LOAD_LOCAL`/`STORE_LOCAL`/`OP_INC_PROP`） | 21 |

`+=` 融合比 `o.n++` 更彻底：`i++` 需要 scratch local 保存旧值，而 `+=` 的
结果不参与表达式求值，整个语句只要一条指令。

### 2. 修复：`+=` 丢失字符串拼接语义

`+=` 是**运算符**不是数值加法。`o.n = "5"; o.n += 1` 必须得 `"51"`，而最初的
融合实现直接做 `old + imm` 得 `6`。

修法：快路径只在属性值确实是 number 时启用；其余走 `applyTo`，`+` 分支调用
`i.addValues`（与 `OP_ADD` 同一个函数），`-=`/`*=` 走数值语义。

### 3. 修复：函数内 accessor 属性读回 undefined（既有 bug，`o.n++` 同样中招）

`o.n++` 在函数内遇到 getter/setter 属性返回 `NaN`（Node 为 `1`），这是**既有缺陷**，
不是本轮引入的。根因：融合指令用 `o.Get(name)` 读旧值，而 `Object.Get` 只遍历
数据属性，**从不查 `o.Getters`**，于是读到 `undefined`，`undefined + 1 = NaN`。

修法：融合路径完全复刻 `OP_GET_PROPERTY` 的读取顺序——先查自有 `Getters`，
再沿原型链查 `Getters`，都没有才回落 `o.Get`。getter 通过 `i.CallValue` 调用会
切换解释器帧，所以调用后必须重新取 `frame`/`code`。

修完后 `o.n++` 与 `o.n += k` 在 accessor 属性上都与 node 一致。

### 4. 修复：`+` 运算符的 ToPrimitive 判断写反（静默 bug）

```js
[1,2] + 1   // node: "1,21"   sam(旧): NaN
[] + 1      // node: "1"      sam(旧): NaN
({}) + 1    // node: "[object Object]1"   sam(旧): NaN
```

旧实现：

```go
nl, nr := l.ToNumber(), r.ToNumber()
if !math.IsNaN(nl) || !math.IsNaN(nr) { return value.Number(nl + nr) }
```

条件把「有一边能转成数字」当成了「两边都是数字」。数组 `ToNumber` 是 `NaN`，
右侧是 `1`，于是走数值分支算 `NaN + 1 = NaN`，永远到不了字符串拼接兜底。

按 ECMA-262 13.15.3 重写：先两边 `ToPrimitive`（valueOf → toString，取第一个
原始值），再判断「任一为字符串则拼接，否则数值相加」。新增 `toPrimitive` 辅助函数。

这个 bug 未融合的 `o.n = o.n + 1` 也中招，所以是 `OP_ADD` 层面的问题，影响面比
融合指令大得多。

### 5. 验证

```
go build ./...            RC=0
go vet ./...              RC=0
go test ./... -count=1    RC=0（0 FAIL）
zdiff                     392 match / 0 differ / 0 skipped
```

新增 `pkg/vm/propimm_test.go`（22 条断言）：数值/字符串/数组/空数组/对象/
true/null/undefined 接收者、`+=`/`-=`/`*=`、while/for 循环内、参数传递、
闭包捕获、自有 accessor、原型链 accessor、顶层接收者。

新增 `pkg/vm/propimm_bench_test.go`（基准；本机噪声大，只用指令数作判据）。

### 6. 环境备注

本机（Android proot）wall-clock 基准噪声极大：同一份代码 `-benchtime=20x -count=5`
测出 67ms~324ms 的波动，benchstat 无法区分两个版本。**后续性能判断一律改用
`cmd/zbc` 的确定性指令计数**，或统计循环内执行的操作数。
