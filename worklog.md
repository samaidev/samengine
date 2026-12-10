# SamEngine 开发工作日志

## 目标
用 Go 实现纯 Go 的 JavaScript 引擎（带 JIT），完全对标 V8 的功能和性能。
仓库：`https://github.com/samaidev/samengine`（private）

---

## 2026-12-10 会话记录

### commit 623c880 — Class 静态成员 + 静态继承 + 循环 break/continue

#### Class 特性（全部完成）
| 特性 | 示例 | 状态 |
|------|------|------|
| 静态字段 | `class A { static x = 42 } A.x` | ✅ |
| 静态字段表达式 | `static x = 1+2` | ✅ |
| 静态方法 | `static foo()` | ✅ |
| 静态 getter | `static get x(){}` | ✅ |
| 静态 setter | `static set x(v){}` | ✅ |
| 实例字段 | `class A { x = 7 } new A().x` | ✅ |
| 静态继承 | `class B extends A {}; B.hi()` | ✅ |
| 多级静态继承 | `C extends B extends A` | ✅ |
| super 方法调用 | `super.hi()` | ✅ |

**实现要点**：
- `class extends` 时除了 `B.prototype.__proto__ = A.prototype`，还设 `B.__proto__ = A`
  这样静态成员才能继承
- `Function` 新增 `Getters` / `Setters` map（静态访问器挂在构造函数上）
- 新增 `i.lookupFunctionProperty()`：沿 `fn.Properties["__proto__"]` 链查找函数属性
- `OP_DEFINE_GETTER/SETTER` 增加函数分支（原来只支持 `IsObject()`）
- `OP_SET_PROPERTY` 对函数先检查 `fn.Setters`

#### 循环控制（此前完全失效 —— 重大 bug）
**症状**：`break` / `continue` 在循环里会跳到 PC=0（程序开头）。

**根因**：
1. `breakTargets` 只在 `compileSwitch` 里 push，所有循环都没 push → `break` 的
   `OP_JUMP 0` 永不回填
2. `continueTargets` 压根不存在 → 普通 `continue` 的 `OP_JUMP 0` 也永不回填
3. labeled `continue outer` 被内层循环抢先 patch（只看 `labelStack` 栈顶）

**修复**：
- 新增 `continueTargets [][]int`，每个循环 push 一层，循环出口按层回填
- for 循环的 continue 目标必须是 **update 表达式**（不是 test），否则 `i++` 被跳过 → 死循环
- 所有循环 push `breakTargets`，出口回填到循环结束 PC
- labeled：`labelBreaks` / `labelContinues` map + `pendingLabel` 字段，
  只有被 `LabeledStatement` 绑定的那个循环才消费该 label 的 continue

**验证**：
```
plain continue inner   = 6   ✓   (每轮 2 次 × 3 轮)
labeled continue       = 3   ✓
labeled break          = 0   ✓
plain break inner      = 3   ✓
while continue         = 3   ✓
do-while continue      = 8   ✓
```

#### 顺带修复的既有编译错误（interpreter.go）
- `args[1].Object().Elements` → `.ArrayData`
- `fn.Get("__proto__")` → `fn.Properties["__proto__"]`
- `value.Boolean(...)` → `value.Bool(...)`

---

### commit 11b00a4 — 循环 break/continue 第一轮修复
见上方 623c880 的详细说明（后续提交已合并该内容）。

### commit ee2c638 — 语法特性补全
- Rest 解构：`var [a, ...b] = [1,2,3,4]`（新增 `OP_ARRAY_SLICE`）
- String spread：`[..."hello"]`
- 对象解构默认值 / 数组解构默认值
- `Number.toPrecision` / `toExponential`
- `Array.from` 带 map 函数
- `Reflect.defineProperty` / `isExtensible`
- **`OP_JUMP_IF_NOT_UNDEF` 解释器 handler**（编译器一直在 emit，解释器从未实现）

---

## 2026-12-10 会话 #2 — goja 兼容层打通

### 目标
`pkg/gojaapi` 作为 goja 的 drop-in replacement，用于替换 samnet 里的 goja。

### 关键缺陷与修复

**1. Set()/Get() 用字符串拼接 + 重新解析（性能灾难）**
- 原实现：`r.vm.Run(name + " = " + fmt.Sprintf("%q", val.String()))`
- 每次 Set 都要完整 lex/parse/compile/execute 一遍源码，且 Go 函数根本无法注入
- 修复：直接调用 `vm.SetGlobal()` / `vm.GetGlobal()`（VM 早已暴露这两个方法）

**2. Go 原生函数无法注入（goja 最核心能力）**
- `toValue()` 对 Go func 全部 fallthrough 到 undefined
- 新增包装分支：
  - `func(a, b int) int`
  - `func(a, b float64) float64`
  - `func(a float64) float64`（单参 float，之前漏了 → NaN）
  - `func(a int) int`
  - `func(a float64) int` / `func(a float64) bool`
  - `func(a, b float64) bool`
  - `func(s string) string` / `func(s string) bool`
  - `func() float64` / `func() interface{}`
  - `func(a, b int) int64`
- 全部包成 `value.NewFunction`，通过 `SetGlobal` 注入后 JS 可直接调用

**3. Go slice/map 注入后没有 Array.prototype**
- `value.NewArray()` 只创建裸数组对象，`o.Prototype` 为 nil
- 症状：`nums.length` 正常（Get 的 case "length" 分支），但 `nums.join()` / `.map()` / `.reduce()` 全 undefined
- 修复：`Runtime` 新增 `arrayProto` 字段（从 `vm.Realm().ArrayProto` 取），
  `Set()` 时递归 `addProtos()`，给数组对象同时设置 `o.Prototype` 和 `Properties["__proto__"]`

**4. 内建构造函数（String/Number/Boolean）不可调用**
- `pkg/runtime/runtime.go` 里有 `r.String.Native = func(...)` / `r.Boolean.Native = func(...)`，
  但 `value.Object` 结构体根本没有 `Native` 字段 → **整个包编译失败**
- 修复：
  - `value.Object` 新增 `Native func(this Value, args []Value) Value` 字段
  - `Interpreter.CallValue()` 开头增加可调用对象分支：
    非 Function 但 `IsObject() && o.Native != nil` 时直接调用 `o.Native(this, args)`

**5. `+` 拼接不调用用户自定义 toString()**
- `OP_ADD` 的非数字分支直接 `l.ToString() + r.ToString()`，绕过对象方法
- 新增 `Interpreter.toPrimitiveString()`：对象有 `toString` 函数时用 `CallValue` 执行它
- 同时补上 V8 语义：两边都不是 NaN 时按数字相加，否则按字符串拼接

### 测试
新增 `pkg/gojaapi/gojaapi_test.go`（8 个测试）：
- TestGojaBasicRun / TestGojaSetGet
- TestGojaNativeFunc / TestGojaNativeFuncInLoop / TestGojaUnaryFunc
- TestGojaExport
- TestGojaMapAndSlice（含 join / map / reduce）
- TestGojaArrowWithNativeFunc

结果：**8/8 PASS**；`pkg/vm` 全量测试仍 PASS（无回归）。

### 验证脚本输出（提交前）
```
PASS RunString 1+2                = 3
PASS Get x                        = 42
PASS Go func add(3,4)             = 7
PASS Go funcs in loop             = 30
PASS Go func 1-arg in loop        = 30
PASS Export is map                = true
PASS Go map -> JS                 = 8080:srv
PASS Go slice -> JS               = 3:6
PASS Go slice join                = 1-2-3
PASS Go slice map                 = 2,4,6
PASS JS arrow + Go func           = 2,3,4
PASS roundtrip number             = 7
15 passed, 0 failed
```

---

## 2026-12-10 会话 #3 — 解构赋值补全（Phase 1 收尾）

### 新增：对象 rest 元素 `{ a, b, ...rest }`

| 层 | 改动 |
|----|------|
| ast | `ObjectPattern` 新增 `Rest Expression` 字段 |
| parser | `parseObjectPattern` 循环开头检测 `ELLIPSIS`，解析后 break（rest 必须在最后） |
| bytecode | 新增 `OP_OBJECT_REST` |
| compiler | 把所有具名键收集成 `[]string` 常量，`OP_OBJECT_REST` 的 operand 指向该常量 |
| interpreter | 栈输入 `[src]`，输出 `[src, restObj]`；按常量里排除的键做浅拷贝 |

**关键设计（踩坑记录）**：
- 最初实现是「先构造一个 excluded 对象再传给 OP_OBJECT_REST」（两个栈元素），
  但和调用方末尾那条 `OP_POP` 的栈平衡对不上，直接 panic（`index out of range [-1]`）。
- 最终改为**常量 `[]string` 传参**，并且 **src 不弹出**（`i.peek()` 而非 `i.pop()`），
  输出 `[src, restObj]` —— 这样 `compileDestructuring` 末尾统一的那条 `OP_POP`
  弹掉的正是 src，栈平衡完全由既有约定保证。
- `OP_SET_PROPERTY` 语义：弹出 `[obj, value]` 后**会把 value 压回栈**，
  所以想丢弃返回值必须额外 `OP_POP`，这是另一个容易踩的坑。

### 新增：函数 / 箭头函数参数解构

```js
function f([a,b])        {...}
function f({x,y})        {...}
function f({a=1,b=2}={}) {...}
function f({a,...r})     {...}
const g = ({x,y}) => x+y
const g = ([a,b]) => a-b
```

**实现方式（不新增操作码）**：
1. 参数位置遇到 `LBRACKET` / `LBRACE` 时，参数名合成 `__argN`，同时把
   `var <pattern> = __argN;` 记录进 `p.pendingParamDestr`
2. 解析完函数体后调用 `spliceParamDestr(from, body)`，把这些语句插到
   `body.Body` 的最前面
3. 对于**表达式体箭头函数**（`({x,y}) => x+y`），如果存在待插入的解构语句，
   就把函数体改写成块体：`{ var <pattern> = __argN; return <expr>; }`

**踩坑**：`BlockStatement` 的字段名是 `Body` 不是 `Statements`，
上一轮留下的半成品代码写错字段名导致编译失败。

### for-of 解构
`for (var [k,v] of ...)` 与 `for (var {v} of ...)` 均验证通过（数组/对象模式都支持）。

### 测试
新增 `TestDestructuringComplete`（31 个用例），覆盖：
- 数组模式：基本、默认值、rest、空位、字符串解构、嵌套
- 对象模式：基本、重命名、默认值、嵌套、数组嵌套
- 对象 rest：单键排除、全排除、多键排除、默认值共存、`Object.keys` 验证
- 赋值形式（非声明）：`[a,b]=...`、`({a,b}=...)`、交换变量
- `let` / `const` 解构
- 函数参数：数组/对象/默认值/rest
- 箭头函数参数
- for-of 解构（数组 + 对象）

全量测试：`pkg/vm`、`pkg/lexer`、`pkg/module`、`pkg/gojaapi` 全部 PASS。

**Phase 1（核心语法）到此全部完成。**

---

## 构建与测试（Android proot 环境，非常重要）

### `/workspace` 是 noexec 挂载
编译出的二进制**必须**输出到 `/root/` 才能执行。

```bash
cd /workspace/samengine
export GOROOT=/usr/lib/go GOTMPDIR=/workspace/gotmp

# 构建
/usr/lib/go/bin/go build ./...

# 测试（不能直接 go test，必须 -c 输出到 /root 再执行）
/usr/lib/go/bin/go test -c -o /root/vmtest ./pkg/vm/
timeout 100 /root/vmtest -test.timeout 90s
```

### 环境陷阱（踩过的坑）
- `go` 不在 PATH，用完整路径 `/usr/lib/go/bin/go`
- **`cd xxx && go ...` 会报 `inaccessible or not found`** → 用 `;` 分隔，不要 `&&`
- `go test` 直接跑会失败（需要 exec 临时 binary）→ 必须 `go test -c` 后手动执行
- **`pkill -f xxx` 会杀掉 proot 主进程（vpid 1）** → 绝对不要用
- 执行测试一律用 `timeout N` 包住，防止死循环卡住工具
- 修改代码优先用 `write_file` 写 python 脚本再 `python3 脚本.py` 执行，
  避免 shell 转义问题（`&&`、引号、反引号在 proot 里容易出问题）

---

## 待办（按优先级）

1. **Baseline JIT** — `pkg/jit` 接口签名不匹配，需要接通解释器
2. **分代 GC** — Phase 4（`pkg/gc` 有骨架）
3. **goja 兼容接口** — `pkg/gojaapi` 有骨架，用于替换 samnet 里的 goja
4. **test262 测试集接入** — 大规模合规性验证
5. **ESM 模块系统完善** — 已有 10 个测试通过

## 当前测试状态
- `pkg/vm`：全部 PASS
- `pkg/lexer`：PASS
- `pkg/module`：PASS
