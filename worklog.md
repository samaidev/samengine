# SamEngine Worklog

## Phase 3 Progress

### Completed
- [x] Symbol type (commit cf71bd2)
- [x] ESM Module System (commit 48c3098)
- [x] Generator functions (commit 33efbe3) — function*, yield, yield*, next/return/throw
- [x] Proxy / Reflect API (commit 6622c80) — get/set/has/deleteProperty traps
- [x] for-of iterator protocol (commit 216839a) — arrays, strings, generators, custom iterators
- [x] compileUpdate upvalue fix — i++/i-- on captured variables was a no-op

### Test Status
- 128/128 tests passing (118 VM + 10 ESM)

### Next Steps
- [ ] Computed property names in object literals
- [ ] Tagged template literals
- [ ] WeakMap / WeakSet
- [ ] Array destructuring in for-of
- [ ] Spread in function calls / array literals (verify)
- [ ] test262 compliance testing
- [ ] Optimize JIT execution path
- [ ] Generational GC
- [ ] goja compatibility API completion

## Build
```
cd samengine && /usr/bin/go build ./...
cd samengine && /usr/bin/go test ./... -count=1 -timeout 60s
```

## Session 2026-12-09 (Phase 3 continued)

### Completed Features:
1. **Tagged Template Literals** - `compileTaggedTemplate` with strings array + expressions
2. **WeakMap/WeakSet** - `fmt.Sprintf("%p", obj)` for object identity keys
3. **Optional Chaining (?.)** - `OP_JUMP_IF_NOT_NULLISH` opcode, compileMember/compileCall handle Optional flag
4. **Nullish Coalescing (??)** - Already had `OP_NULLISH`, verified working
5. **Spread in Object Literals ({...obj})** - `OP_SPREAD_OBJECT` opcode
6. **Numeric Separators (1_000_000)** - Lexer accepts underscores, parser strips them
7. **for-of Array Destructuring** - `var [a,b] of pairs`, VariableDeclarator.Name changed to Expression
8. **Promise** - Full implementation: constructor, resolve/reject, then/catch/finally, all, chaining
   - Microtask queue in Interpreter, drained by VM.Run()
   - InternalData stores __state__/__value__/__reason__/__callbacks__
   - Prototype chain for method lookup
9. **async/await** - ASYNC keyword, IsAsync on functions, OP_AWAIT opcode
   - async functions return Promises (wrapInPromise in OP_RETURN)
   - await synchronously unwraps Promise values

### Test Count: 166/166 (156 VM + 10 ESM)
### Latest commit: f812286

### Next Steps:
- async arrow functions
- Promise.race, Promise.allSettled
- try/catch in async functions (await rejection)
- Baseline JIT execution path fix
- test262 compliance testing
- Generational GC
- goja compatibility API

## 2026-12-09 Session: Getter/Setter + Regex + Math/Object/Array methods

### Commits
- `ee523f7` - Fix mutable upvalue boxes for closures + compound assignment upvalue/global + String.concat/toString/valueOf/localeCompare
- `9dd6c9f` - Add async arrow functions support
- `f5b292a` - Add Promise.race and Promise.allSettled
- `90e58d4` - Add try/catch in async functions (await rejection handling)
- `9404fd6` - feat: object getter/setter + Set/Map iterators + size getter + Value.String() fix
- `483c1df` - Add regex literals, RegExp constructor, String.match/search

### Features Added
1. **Mutable Upvalue Boxes** - Closures can now modify outer variables (forEach, map, etc.)
2. **Async Arrow Functions** - `async () => ...`, `async x => ...`
3. **Promise.race / Promise.allSettled**
4. **Try/catch in async functions** - await rejection handling
5. **Getter/Setter** - `get x() {...}`, `set x(v) {...}` in object literals
6. **Regex Literals** - `/pattern/flags` with proper division vs regex detection
7. **RegExp constructor** - test(), exec(), toString()
8. **String.match() / String.search()** - using Go regexp
9. **Math methods** - trunc, sign, cbrt, hypot, expm1, log1p, log2, clz32, fround
10. **Object methods** - fromEntries, getOwnPropertyNames, getOwnPropertyDescriptor, is
11. **Array.prototype** - keys, values, entries
12. **String methods** - concat, toString, valueOf, localeCompare

### Test Count: 183 (173 VM + 10 ESM)
### Opcode Count: 101 (0-100, including OP_NEW_REGEX)

## 2025-12-10: Class Setter 死循环修复 + Regex 修复

### 修复内容

#### 1. Setter 死循环（根因修复）
**问题**: `class A{set x(v){}}; var a=new A(); a.x=10` 死循环
**根因**: `SET_PROPERTY` 中 prototype chain setter 查找的 `continue` 语句继续的是内层 `for proto != nil` 循环，而非外层 `execute()` 循环。`continue` 跳过了 `proto = proto.Prototype`，导致 `proto` 不变，无限循环。
**修复**: 
- 将 prototype chain setter 中的 `continue` 改为 `break`
- 添加 `setterCalled` flag，在 setter 调用后跳过 IC/slow path

#### 2. Setter 值覆盖（根因修复）
**问题**: `class A{set x(v){this._x=v*2}; get x(){return this._x}}; a.x=5; a.x` 返回 5 而非 10
**根因**: `break` 跳出 proto 循环后，代码继续执行 IC/slow path，`o.Set(name, val)` 用原始值覆盖了 setter 设置的值
**修复**: 添加 `setterCalled` flag，setter 调用后 `continue` 跳过 IC/slow path

#### 3. DEFINE_SETTER case 分隔修复
**问题**: `OP_DEFINE_SETTER` 的代码被合并到 `OP_DEFINE_GETTER` 的 case 中，缺少 `case` 分隔
**修复**: 添加 `case bytecode.OP_DEFINE_SETTER:` 分隔

#### 4. OP_NEW_REGEX return 修复
**问题**: `OP_NEW_REGEX` 末尾有 `return` 语句，导致 `execute()` 提前返回
**修复**: 移除 `return`，改为正常 `continue`（push 后自动继续下一条指令）

#### 5. 变量声明修复
**问题**: `OP_IMPORT_SPEC`、`OP_EXPORT`、`OP_EXPORT_NAMESPACE` 中使用 `=` 而非 `:=` 声明变量
**修复**: 改为 `:=` 声明

### 测试结果
- 195/195 测试全部通过 ✅
- 新增 4 个 class setter/getter 测试
- 修复 4 个 regex 测试

## 2025-12-10: Generator + Promise + CallValue sp 修复

### 修复内容

#### 1. Generator yield 返回 undefined（根因修复）
**问题**: `function* g(){yield 1; yield 2}; var i=g(); i.next().value + i.next().value` 返回 0 而非 3
**根因**: `resumeGenerator` 内部的 `execute()` 修改了 `i.sp` 和 `i.frameIdx`，破坏了 `CALL_METHOD` native 路径的栈状态
**修复**: 在 `resumeGenerator` 中保存/恢复 `i.sp` 和 `i.frameIdx`

#### 2. CallValue sp 破坏（根因修复）
**问题**: `CallValue` 内部的 `execute()` 修改了 `i.sp`，导致 native 回调（如 Promise.then）的调用方栈被破坏
**修复**: 在 `CallValue` 中保存/恢复 `i.sp`

#### 3. Promise.then 正常工作
**问题**: `Promise.resolve(42).then(v=>v)` 返回 `[object Object]` 而非通过回调获取 42
**根因**: `then` 返回新 Promise 对象（正确行为），但 `CallFunc` 调用回调时 sp 被破坏，回调返回值丢失
**修复**: `CallValue` sp 保存/恢复修复后，`then` 的同步回调正确执行，`resolvePromise` 正确传播值

### 测试结果
- 198/199 测试通过 ✅（188 VM PASS + 1 SKIP + 10 ESM PASS）
- 新增测试：TestGeneratorMultiple, TestPromiseNew
- Phase 3 功能全部通过：Class getter/setter, super.m(), Generator yield, Promise.then, Optional chaining, Nullish coalescing, Object spread, Numeric separators, Regex

## 2025-12-10: Array toString + Set.size + Proxy parsing 修复

### 修复内容

#### 1. Array.prototype.toString 缺失
**问题**: `[1,2,3].toString()` 返回 `[object Object]` 而非 `1,2,3`
**修复**: 添加 `Array.prototype.toString` 方法，调用 `join(",")`

#### 2. Set.size 作为方法而非 getter
**问题**: `new Set([1]).size` 返回 `undefined`
**根因**: `size` 被实现为 `__get_size` 方法，不是 getter
**修复**: 改为 `setProto.Getters["size"]` getter

#### 3. Proxy handler shorthand method 解析错误
**问题**: `{get(t,k){return t[k]}}` 解析失败
**根因**: 对象字面量中 `get` 后面是 `(` 时，解析器仍认为是 accessor
**修复**: accessor 检测增加 `p.peek().Kind != token.LPAREN` 条件

### Phase 3 功能完成度（全部通过）
- ✅ Class getter/setter
- ✅ super.m()
- ✅ Generator yield
- ✅ Promise.then
- ✅ Optional chaining
- ✅ Nullish coalescing
- ✅ Object spread
- ✅ Numeric separators
- ✅ Regex
- ✅ Symbol
- ✅ Iterator protocol (for...of)
- ✅ Map/Set
- ✅ Proxy/Reflect
- ✅ async/await
- ✅ Template literals
- ✅ Destructuring
- ✅ Default/rest params

## 2025-12-10: CallValue sp 修复 — 根因修复多个功能

### 根因
`CallValue` 和 `resumeGenerator` 内部调用 `execute()`，`execute()` 修改了 `i.sp`。
当从 native function 路径（`CALL_METHOD` native、getter 调用）被调用时，
`i.sp` 被破坏，导致调用方的栈状态错误。

### 修复
在 `CallValue` 和 `resumeGenerator` 中保存/恢复 `i.sp`：
- `savedSP := i.sp`（pushFrame 之前）
- `i.sp = savedSP`（execute 返回后）

### 连带修复的功能
1. **Generator yield** — `resumeGenerator` 的 sp 破坏导致 `CALL_METHOD` native 路径栈错误
2. **Promise.then** — `CallFunc` 调用 `CallValue`，sp 破坏导致回调返回值丢失
3. **Set.size getter** — getter 调用通过 `CallValue`，sp 破坏导致返回值丢失
4. **Array.toString** — `ToString` 调用 native `toString`，sp 破坏导致 join 失败

### 测试结果
- 198/198 测试通过 ✅（188 VM + 10 ESM）
- Phase 3 功能全部通过

## 2025-12-10: CallFunc sp 修复 + gojaapi 扩展

### 修复内容

#### 1. CallFunc sp/frameIdx 保存恢复
**问题**: CallValue 中保存/恢复 i.sp 导致 OP_CALL 路径的栈被错误恢复
**修复**: 
- 移除 CallValue 中的 sp 保存/恢复
- 在 CallFunc wrapper (vm.go) 中使用 SaveState/RestoreState
- 添加 Interpreter.SaveState()/RestoreState() 公开方法
- 这样只有从 native 回调路径调用 CallValue 时才保存/恢复 sp

#### 2. gojaapi 扩展
- 添加 NewObject, NewArray 方法
- 添加 SetGoValue, GetKeys, SetFunction 方法

### 当前状态
- 199 测试通过 ✅
- Phase 3 全部 16 个功能通过 ✅
- Phase 4 开始：goja 兼容接口扩展

## 2025-12-10: Symbol.iterator + spread iterator + switch default fix

### 修复内容

#### 1. Symbol.iterator 支持
**问题**: `for...of` 和 `OP_SPREAD` 只查找 `__iterator` 属性，不支持 `Symbol.iterator`
**修复**: 在 `FOR_OF_NEXT` 和 `OP_SPREAD` 中添加 `Symbol.iterator` key 查找（`Symbol(N)` 格式）

#### 2. OP_SPREAD 迭代器协议支持
**问题**: `[...generator()]` 不工作，`OP_SPREAD` 只支持数组
**修复**: `OP_SPREAD` 现在支持迭代器协议——查找 `Symbol.iterator`/`__iterator`，获取迭代器，调用 `next()` 直到 `done`

#### 3. switch default 修复
**问题**: `switch(5){case 1:1;break; default:0}` 返回 5 而非 0
**根因**: switch case 中的 ExpressionStatement 不 POP，导致栈上多出值
**修复**: 在 `compileSwitch` 中为每个 case consequent 的 ExpressionStatement 添加 POP

### 测试结果
- 198/198 测试通过 ✅
- 新增功能：自定义迭代器、generator 迭代器、spread 迭代器、switch default
