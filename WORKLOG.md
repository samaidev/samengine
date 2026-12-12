# SamEngine 工作日志

## 2026-12-12（第二轮）— RegExp / Unicode / 冻结对象：zdiff 差异 21 → 0

差分用例池从 392 条扩到 **505 条**（新增复合赋值求值次数、字符串边界、正则状态
三组），一口气暴露 21 个真实差异。全部修完后 **505 match / 0 differ / 0 skipped**。

### 1. RegExp `lastIndex` 从不更新（7 例）

`/a/g` 的 `test`/`exec` 完全不改 `lastIndex`，`while (r.test(s))` 直接死循环。
`pkg/runtime/runtime.go` 新增 `regexSearch` 闭包统一处理 global/sticky 的起点
选择与结果回写；`test`/`exec` 都改为走它。

配套修复：`lastIndex` 的写入原本全部落在 `o.Properties` map 上，而权威值在
slot 表，读回来的是旧值。**5 处全部改为 `o.Set(...)`。**

### 2. `m`/`s`/`i` 标志没进 `regexp.Compile`（4 例）

`/^a$/m` 等同 `/^a$/`，`/./s` 匹配不了换行。修法：编译前把这些标志折成内联
开关 `(?s)` / `(?m)` / `(?i)` 拼到模式前面。

### 3. `new RegExp` 构造器不存在

`r.RegExp` 只是裸 Object。改为 `value.NewObject()` + `IsCallable=true` +
`.Native=func`（照 `r.Array` 的模式）。构造出的实例原本没有 `test`/`exec`，
因为 `buildRegExp` 没设 `Prototype`；加 `proto *value.Object` 参数，并用可变的
`var regExpProtoRef *value.Object` 做延迟绑定（构造器在 proto 建成之前就要注册）。

### 4. 未匹配的可选组返回 `""`（应 `undefined`）

`/a(b)?/.exec("a")[1]` 得 `""`。Go 的 `FindStringSubmatch` 用空串表示「未参与匹配」，
无法与真正的空捕获区分。改用 `FindStringSubmatchIndex`，`-1,-1` 记为哨兵
`"\x00<undefined>"`，exec 组装结果时转成 `value.Undefined()`。

### 5. `(?<name>)` 编译失败、`match.groups` 缺失

RE2 要 `(?P<name>)`。新增 `translateJSRegex` / `jsRegexToGo` 做翻译，**跳过
`(?<=` / `(?<!`**（那是 lookbehind，改写会毁掉语义）。exec 里用
`re.SubexpNames()` 构建 `groups` 对象。

### 6. `new RegExp("/")` 的 source 未转义

应得 `"\\/"`，新增 `escapeRegexSource`。

### 7. `"ß".toUpperCase()` 得 `ß`（应 `SS`）

`strings.ToUpper` 没有 1:many 展开。新增 `value.ToUpperCaseJS` /
`value.ToLowerCaseJS`，内置 16 条展开（ß→SS、ﬁ→FI、İ→i̇ …）。

**坑中坑**：`pkg/interpreter` 里还有一条 `String.prototype` 的**内联快速路径**，
它直接用 `strings.ToUpper`，与 `pkg/runtime` 的 proto 方法各写一份、互相漂移。
两处现已统一委托到 `pkg/value`，只保留一份实现。

### 8. `normalize` 返回 `undefined`

字符串快速路径的 `switch` 没有 `normalize` 分支，于是落到 `default` 返回
`undefined`。本想让它回落到 `String.prototype`，但 `Object.keys(String.prototype)`
不列出 `normalize`，一次 `Properties` 直接查也查不到 —— 最终把 `normalize` 加进
快速路径的 case 列表直接内联实现。

NFC/NFD/NFKC/NFKD 一律返回原串：引擎没有 Unicode 组合表，已组合文本是 NFC 的
不动点，直接返回比抛错或乱改更接近正确。**已知偏差**：`"cafe\u0301".normalize("NFC").length`
得 5，Node 为 4（需要真实的组合表才能修）。

### 9. `\1` 反向引用（最后一个差异）

RE2 根本不支持反向引用，`regexp.Compile` 直接失败。

实现方式：把 `\N` 替换成 `(?:.*)` 让模式能编译，**再用 wildcard 匹配的结果反查
各捕获组的实际文本**，把这些文本转义后内联回模式，重新编译并重新匹配 ——
展开版才有精确的边界与精确的捕获。

为什么不能省掉第二步：贪婪 `.*` 会把 `/(\w)\1/.exec("aabb")[0]` 撑成 `"aabb"`，
惰性 `.*?` 又会缩成 `"a"`，两者都不等于正确的 `"aa"`。只有「展开后重跑」才准。

正则字面量走的是 `OP_NEW_REGEX`（不是 `buildRegExp`），两处都要接；
另外 `regexSearch` 开头从 `__regex__` 取不到就返回 false，所以那里补了
「按 `__source__` 现场编译并回填缓存」的兜底。

### 10. 冻结对象被融合写入穿透（frozen）

`Object.freeze({n:1}); o.n += 1` 得 `2`，应 `1`。融合 opcode 的 IC 快路径直接写
`o.Slots[slot]`，绕过了 `Set` 的可扩展性检查。加 `if !o.Extensible` 守卫，
改走 `Set`（sloppy 静默、strict 抛错，语义由 `Set` 负责）。

### 验证

```
go build ./...            RC=0
go vet ./...              RC=0
go test ./pkg/...         all ok（0 FAIL）
cmd/zdiff                 505 match, 0 differ, 0 skipped
```

新增 `pkg/vm/regress_test.go`：9 个测试函数，覆盖反向引用、大小写展开、
normalize、`+` 不误拼接、模板字符串相邻插值、冻结对象、lastIndex、正则标志。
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
