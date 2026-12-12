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

## 2026-12-12 — 类语义差分：36 探针 30 → 35 OK

对 `bisect/p*.js` 的 36 个类语义单探针逐条与 node v20 差分，修复 6 个真实 bug。

### 修复清单

| 探针 | 现象 | 根因 | 修法 |
|---|---|---|---|
| p12_implicitSuper | `undefined` vs `9` | 隐式派生构造函数发 `OP_CALL_METHOD(-1)`（spread 形式），该分支按栈上 argsArray 解析但无人压入；`RestParamSlot` 也从未被填充 | 新增 `OP_SUPER_FORWARD`；`CallValue` 记录 `frame.callArgs`，该 opcode 直接转发当前帧实参向量；操作数负数编码 upvalue 索引（`-(uvIdx+1)`）、非负为 locals 槽位 |
| p31_protoCtor | — | `prototype.constructor` 未回指（被其他 bug 掩盖） | 已有逻辑，修复上游后自然通过 |
| p32_superStatic | `undefinedB` vs `AB` | `super.m()` 无条件经 `__super__.prototype` 取方法；静态继承是 `B.__proto__ = A`，应读父类**构造函数** | `Compiler` 增加 `inStaticMethod`，编译静态方法/静态访问器时置位；`super.method()` 中静态上下文跳过 `GET_PROPERTY "prototype"` |
| p21_namedClassExpr | `undefined` vs `function`（且名字泄漏到外层） | ① 类表达式按声明方式编译，名字进了外层作用域；② 类名槽 `declare` 在方法体编译**之后**，方法内 `resolveUpvalue` 找不到，静默退化为 undefined | ① `compileClassExpr` 用 `pushScope(false)` 包裹；② 类名槽 `declare` **提前**到方法编译循环之前 |
| p27_privateAccess | `1/undefined` vs `1/TypeError` | 私有键（`\x00#<classID>:x`）在接收者原型链上找不到时静默返回 undefined | `OP_GET_PROPERTY` 在原型链扫描失败后检查 `value.IsPrivateKey(name)`，抛 TypeError |
| (附带) Function.name | `TypeError.name === undefined` | `name` 存在 `Function.Name` 结构体字段而非 Properties；`OP_GET_PROPERTY` 的函数分支只查 Properties，导致**原生函数**（错误构造器、内建）读 `.name` 为 undefined，而脚本函数正常。破坏了 `e.constructor.name` 惯用法 | 函数分支加 `name == "name"` → `fn.Name` 回退；runtime 中 7 个内建构造器（Object/Array/Function/String/Number/Boolean/RegExp）显式设 `Properties["name"]` |

### 附带修复
- `Object.getPrototypeOf(fn)` 对函数值返回 null（函数不是 Object backed，被 `IsObject()` 门槛挡掉）→ 增加 `IsFunction()` 分支读 `fn.Properties["__proto__"]`

### 回归测试
新增 `pkg/vm/class_regress_test.go`（12 个用例）：super 链不递归、隐式 super 单参/多参转发、`prototype.constructor` 回指与 `getOwnPropertyNames`、静态 super、类名在方法内可见、类表达式名字不外泄、私有成员跨对象访问抛 TypeError、原生函数 `.name`、内建构造器 `.name`。

### 验收
```
go build ./...        RC=0
go vet ./pkg/...      干净
go test ./pkg/...     全部 ok（gojaapi / lexer / module / vm）
36 探针               35 OK / 1 DIFF / 0 HANG
```

### 剩余
- `p35_classTDZ`：`typeof A` 在 `class A {}` 之前应抛 ReferenceError。
  根因是引擎**完全没有 TDZ 机制**：`let` / `const` / `class` 在声明前访问一律返回 `undefined`，只有 `var` 正确。
  需编译器为 let/const/class 绑定产出 TDZ 标记（或初始化哨兵值），并在 `OP_LOAD_LOCAL` / `typeof` 处检查。属独立的设计级特性，未在本轮实现。


---

## 本轮（2026-12-12 下午场）—— TDZ 与剩余类语义差异全部清零

### 结论先行

```
diff <(node c1.js) <(samengine -f c1.js)   → 完全一致（43 探针，C1_IDENTICAL）
bisect 36 单探针                            → 36 SAME / 0 DIFF / 0 HANG（原 29/7）
go test ./pkg/...                           → 全部 PASS
go vet ./...                                → 仅 1 个已知无害告警（cmd/zconstprobe 自赋值）
zdiff                                        → 505 match / 0 differ
```

上一轮遗留的 `p35_classTDZ` 已解决，且顺带补上了引擎此前**完全没有**的 TDZ 机制。
`p32_superStatic`、`p21_namedClassExpr`、`p31_protoCtor`、`p12_implicitSuper`、`p11_superChain`、`p27_privateAccess` 亦全部与 node 对齐。

### 本轮修复

1. **`super.m()` 在静态方法里错误地走了 `.prototype`**（p32 → `undefinedB` 而非 `AB`）
   `compileCallExpression` 的 super 分支无条件发射 `GET_PROPERTY "prototype"`，
   但静态方法的父级是**父构造器本身**（`B.__proto__ === A`），不是 `A.prototype`。
   修法：用早已存在却未被使用的 `c.inStaticMethod` 标志跳过 prototype 跳转。
   > 该修复的源码在上一轮末尾就已写好，但一直跑的是未重编译的旧二进制，
   > 造成"改了没效果"的假象，多花了一轮排查。**教训：改完必须立刻 rebuild。**

2. **类名在方法体内不可见**（p21 → `namedClassExpr = undefined`，且名字外泄）
   `compileClass` 在**所有方法体编译完毕之后**才 `declare` 类名，
   于是方法里解析 `Inner` 时槽位还不存在，退化成全局查找得到 undefined。
   修法：在 `subFn` 创建后、`pushScope(true)` 之前先预留 `classSlot`，
   循环内复用该槽；方法体自然能通过 upvalue 捕获。

3. **`Object.getPrototypeOf(fn)` 返回 null**
   runtime.go 的门槛 `!args[0].IsObject()` 把**函数**挡掉了（函数值不是 Object backed），
   于是 `class B extends A` 的原型链对外完全不可见。
   修法：增加 `IsFunction()` 分支，读 `fn.Properties["__proto__"]`（`extends` 就是写到这里的）。

4. **私有成员缺少 brand check**（p27 → 返回 `undefined`，应为 `TypeError`）
   私有字段以每类唯一的 mangled key 存储，外来对象自然没有该 key，
   普通 `OP_GET_PROPERTY` 读不到就返回 undefined。
   修法：新增 `OP_GET_PRIVATE` 指令 —— 读不到即抛
   `TypeError: Cannot read private member #x from an object whose class did not declare it`。
   编译器 `emitGetProp` 对以 `#` 开头（mangled 前缀）的名字改发该指令。
   私有方法调用同样经过此处，故 brand check 一并生效。

5. **完全没有 TDZ（temporal dead zone）机制**（p35 → `typeof A` 在 `class A{}` 前返回 undefined）
   这是本轮最大的一块，属设计级特性，跨 compiler / bytecode / value / interpreter 四层：

   - `value.TDZSentinel`：一个脚本不可达的 Symbol，用作哨兵。
     不能复用 `undefined`，因为已初始化的绑定**合法地**可以是 undefined，两种状态必须可分。
   - `bytecode.OP_PUSH_TDZ`：压入哨兵。
   - `Compiler.hoistLexicalDeclarations`：在块 / 函数体 / 脚本顶层编译**之前**，
     扫描该层直接的 `let` / `const` / `class` 声明，预留槽位并发射 `PUSH_TDZ; STORE_LOCAL`。
     后续声明语句的 `OP_STORE_LOCAL` 会把哨兵覆盖成真实值 —— 这个"窗口"就是 TDZ。
   - 解释器在 `OP_LOAD_LOCAL` / `OP_LOAD_UPVALUE` 里检查哨兵，
     命中即抛 `ReferenceError: Cannot access 'x' before initialization`
     （`bytecode.Function.LocalNames` 提供槽位到源码名的映射，用于拼错误信息）。

   **踩坑：TDZ 一直不生效的真正原因不在 TDZ 代码本身。**
   `walkVarDeclarations` 在预扫描 `var` 时**不检查 `s.Kind`**，
   把 `let` / `const` 也当作 var 用 `declareVar` 提升进了函数作用域。
   于是 `hoistLexicalDeclarations` 看到名字已存在就跳过，哨兵从未写入。
   修法：`if s.Kind != "var" { continue }`。

   **踩坑二：`let a;` 没有初始化器时必须写 undefined，不能留在 TDZ。**
   修好 TDZ 后 zdiff 立刻 panic（`(function(){let a;return a?.b ?? "none"})()`）：
   声明已执行完毕，绑定应当变成 undefined，但槽位仍是哨兵，`?.` 读它触发 TDZ 报错。
   修法：`compileVariableDeclaration` 在 `d.Init == nil && n.Kind != "var"` 时显式写 undefined。

### 新增回归测试（+23 用例）

- `pkg/vm/class_regress_test.go`（11）：super 链不递归、隐式 super 转发参数、
  `prototype.constructor` 回指、`getOwnPropertyNames`、静态 super、
  类名在方法内可见且不外泄、函数原型链可读。
- `pkg/vm/tdz_test.go`（11）：class / let / const 的 TDZ、声明后正常可用、
  遮蔽外层同名绑定、函数体内 TDZ、块级隔离、`let a;` 为 undefined、
  可选链不 panic、undefined 不被误判为 TDZ。
- `pkg/vm/private_brand_test.go`（6）：自有实例可读、外来对象 / 同类不同类 / 原始值抛 TypeError、
  私有方法 brand check、私有字段 accessor 往返。

### 环境备忘（本轮新增）

- `git clone`（含完整克隆）在 proot 内一律失败于 `fatal: bad object <sha>` /
  `remote did not send all necessary objects`，且强制把目标目录改名为 `samengine`。
  可靠做法：用 GitHub API 下载 tarball 解压，改动用 API 提交。
- `command` 工具不经过 proot，任何需要 go/node/git 的命令必须套 `./zp.sh`。
- `grep` 经 `samsh` 管道时偶发吞输出，改用 `execute_code` 读文件更可靠。

---

## 本轮（2026-12-12 晚场）—— 把一致性对照工具纳入仓库，并修复其暴露的 `new` bug

### 起因

上一轮结束时有 59 个一致性探针散落在工作区，不在仓库里 —— 那是目前最有效的 V8 差分手段，
丢掉就得重造。本轮先把它们固化进 `tests/conformance/`，运行第一次就抓到一个**从未被发现的真 bug**。

### 1. 新增 `tests/conformance/`（59 个探针 + 运行器）

```
tests/conformance/
  run.sh             差分运行器（node 为 oracle，逐例比较 stdout + 退出码）
  class_probe.js     43 个类语义用例的合集（原 c1.js）
  probes/            58 个单例探针，每个只验证一条规则
```

`run.sh` 的设计要点：

- **必须用真 V8 当 oracle**，不能手写期望值。本项目已经吃过一次亏：三个用例的期望值本身就是算错的。
- **每例硬超时**。super 链那个 bug 会让引擎死循环，没有 `timeout` 整个套件就挂住。
  超时一律记 FAIL —— 引擎 hang 永远不是"匹配"。
- **同时比较退出码**。这一条正是下面那个 bug 的发现途径：`rc=0` 但输出为空。

### 2. 修复 `new` 表达式在派生类上的双压栈

**现象**：`console.log(new Q().m())`（`Q extends P`，且整个表达式内联在实参里）
输出为空，且**之后的所有语句都被跳过**，退出码仍是 0 —— 完全静默。

带中间变量的写法 `var o = new Q(); o.m()` 正常，所以此前所有对照都没发现。

**根因**：`OP_NEW` 通过 `CallValue` 调用构造器，而 `CallValue` 用独立 `execute()` 循环执行它。
该循环的两种结束方式对操作数栈的影响**不同**：

- `frameIdx` 掉到 `returnFrameIdx` → 直接 return，**不碰 `i.sp`**，什么都没压；
- 正常 `OP_RETURN` → 把 `i.sp` 恢复到 `stackBase` 并压回返回值 —— 恰好就是 `OP_NEW` 结果该在的位置。

`OP_NEW` 却无条件再 `push` 一次。普通类走不到第二条路径所以无害，派生类的隐式构造器会，
于是栈上多一个值，紧随其后的 `.m()` 调用被挤到错误的操作数上。

**修法**：调用前记录 `spBefore`，返回后用 `i.sp > spBefore` 判断 `CallValue` 是否已放好值 ——
已放好就原地覆盖，否则才 `push`。

**排查弯路（值得记下）**：最初怀疑 `OP_SUPER_FORWARD` 手工 `pushFrame` 破坏了调用深度契约，
把它改成 `CallValue` 调用 —— 不但没修好，还让单层类的值全部翻倍（`methods` 7→14）。
那是把"结果压栈"又做了一遍。真正的教训是：`CallValue` 的压栈行为不是契约的一部分，
只能靠 `sp` 前后对比来判断，不能假设。

### 3. 新增回归测试

`pkg/vm/new_expr_test.go`（7 个用例）：派生类内联 `new`、带参数的隐式 super 转发、
构造器返回原始值时用 `this`、返回对象时用返回值、三层继承、`new` 作为实参不吞后续语句、
一个实参列表里多个嵌套 `new`。

整卷探针（每个用例都包在辅助函数里）永远抓不到这类栈平衡问题 —— 多出来的值被辅助函数的帧吸收了。
单例探针 + 退出码比较才暴露它。这正是两组探针都要保留的原因。

### 验收

```
tests/conformance/run.sh   resolved: 59   failed: 0
c1.js vs node              identical
go build ./...             RC=0
go test ./pkg/...          全部 ok
```
