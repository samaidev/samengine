# SamEngine 交接文档（2026-12-11 深夜场 · OP_INC_PROP 完成）

## 一、本轮最大成果：OP_INC_PROP 真正合入并通过全部验证

上一轮"改了被覆盖"的 `OP_INC_PROP`，**这一轮已经真正落地并验证通过**。

### 验证结果（全部实测）

```
go build ./...                 RC=0        全量构建通过
pkg/vm 全量测试                250 PASS / 0 FAIL   （新增 TestIncPropFusion 1 个）
cmd/zdiff（Node oracle）       304 match / 0 differ / 0 skipped
```

### 上轮失败的真实原因（记录留档）

上一轮按备忘录注册的融合模式是：

```
GET_PROPERTY; DUP; INC; SET_PROPERTY; POP
```

**这个序列在当前编译器里根本不存在。** 用 `zdisasm` 反汇编 `o.count++` 得到的真实字节码是：

```
LOAD_LOCAL  o      ; 压对象
GET_PROPERTY c     ; 取 o.c
STORE_LOCAL t      ; 旧值存进临时槽 t（不是 DUP！）
LOAD_LOCAL  o      ; 压对象
LOAD_LOCAL  t      ; 压旧值
INC                ; 栈顶 +1
SET_PROPERTY c     ; 写回
POP
LOAD_LOCAL  t      ; 取回旧值（后置自增的返回值）
POP                ; 语句上下文丢弃
```

**共 10 条指令，靠临时 local 槽保存旧值，全程没有 `DUP`。**
所以上轮的模式永远匹配不上，等于没融合。这是"零命中"的根因。

## 二、三处改动（当前文件中的真实状态）

### 1. `pkg/bytecode/bytecode.go`
- `:215` 常量 `OP_INC_PROP`
- `:351` `OpcodeNames` 表项 `OP_INC_PROP: "OP_INC_PROP"`
- `:491` 短名表 `OP_INC_PROP: "INC_PROP"`

### 2. `pkg/compiler/fuse.go`（`:113` 起，10 指令模式）
```go
if match(bytecode.OP_LOAD_LOCAL, bytecode.OP_GET_PROPERTY, bytecode.OP_STORE_LOCAL,
    bytecode.OP_LOAD_LOCAL, bytecode.OP_LOAD_LOCAL, bytecode.OP_INC,
    bytecode.OP_SET_PROPERTY, bytecode.OP_POP, bytecode.OP_LOAD_LOCAL, bytecode.OP_POP) {
    o1 := code[i].Operand
    c1 := code[i+1].Operand
    t1 := code[i+2].Operand
    o2 := code[i+3].Operand
    t2 := code[i+4].Operand
    c2 := code[i+6].Operand
    t3 := code[i+8].Operand
    if o1 == o2 && t1 == t2 && t1 == t3 && c1 == c2 && o1 != t1 {
        *out = bytecode.Instruction{
            Op:      bytecode.OP_INC_PROP,
            Operand: c1,
            Line:    in.Line,
            ICSlot:  code[i+1].ICSlot,
        }
        return 10
    }
    return 0
}
```
正确性条件：对象槽两次加载一致、临时槽三次一致、属性常量一致、对象槽≠临时槽。

### 3. `pkg/interpreter/interpreter.go`
- `:1458` `case bytecode.OP_INC_PROP:` 执行分支
- `:4072` `func callSetter(name, receiver, v, i) bool` —— setter 分派辅助
- `:4094` `func hasSetterFor(o, name) bool` —— 判断原型链上有没有 setter

**执行分支的关键设计**：快路径走 IC 槽直写数字；慢路径**必须**调用 `callSetter`，
因为 `Object.Set()` **不走原型链 setter**（见 `value.go` 的 Set 实现，只写自身
HiddenClass/Properties）。而 `OP_SET_PROPERTY` 是自己手动遍历原型链找 setter 的。

> **本轮踩到的真实 bug**：最初慢路径直接调 `o.Set()`，导致
> `Object.create({set n(v){...}})` 上做 `o.n++` 会静默创建自有属性而不是调 setter。
> `TestIncPropFusion` 的原型链 setter 用例直接抓到了这个错误（got "41", want "42"）。
> 已用 `callSetter` 修复。

- `pkg/value/value.go:824` 加了注释说明 Set 不走原型链 setter 是已知行为
- `pkg/vm/incprop_test.go` 8 个边界用例 + 1 个 benchmark

### 测试覆盖的 8 个场景
数字累加 / 字符串转数字 / undefined→NaN / 原型链 setter / 数组元素 /
null 抛 TypeError / 循环内两个字段独立 / 删除后重建走慢路径

## 三、性能：本环境无法测量，不要采信

同一份代码连测三次得到：

```
32.04 ms/op    16.80 ms/op    10.99 ms/op    558 ms/op    643 ms/op
```

**波动 50 倍。** 这台机器负载剧烈变化，`go test -bench` 数据完全无效。
**结论：不要基于本环境的基准数据判断融合是否优化。** 需要干净环境重测。

## 四、⚡ 本轮最重要的环境发现：`command` 的 cmd 参数前缀决定执行引擎

同一个 `cmd` 字符串，开头不同走的引擎完全不同：

| 写法 | 引擎 | 结果 |
|---|---|---|
| `echo OK` | `static-direct` | ❌ `libbusybox.so: applet not found`（exit 127）|
| `/bin/sh -c "echo OK"` | 正常 | ✅ |
| `GOROOT=... /usr/lib/go/bin/go ...` | 正常 | ✅ |
| `/bin/echo hi` | 正常 | ✅ |

**规则：`cmd` 必须以 `/` 开头的绝对路径或 `VAR=val /abs/path` 开头**，
裸命令名会掉进残缺的 `static-direct` 引擎。

### 其它硬规则
1. **单次 `command` 上限 120 秒**（`timeout` 参数传更大也没用，会报 tool timeout）。
   长任务用 `background=true` + `command_output`。
2. **`error: empty command` 的高发原因**（都不是真的空命令）：
   - 命令字符串过长（超过约 400 字符）
   - 有 `grep -c` 匹配 0 行（退出码 1，输出被吞）
   - `ls` 通配符无匹配
   - **`/workspace` 挂载间歇消失**
   遇到时先探活 `/bin/sh -c "echo OKN"`，通了再重试同一条命令。
3. **`.git` 对象库损坏**（13 个对象缺失，`git add/commit/log` 全部卡死）。
   **本轮已用 GitHub API 绕过**：直接 POST `/git/blobs` → `/git/trees` →
   `/git/commits` → `PATCH /git/refs/heads/main`，完全不需要本地 git。
4. **GitHub secret scanning 会拦截含明文 token 的 blob**（报 `Secret detected in content`）。
   文档里写凭证必须用 `$GH_TOKEN` 之类占位符。
5. **`write_file` 写的文件不总能到达 `/workspace`**（两个不同物理位置，同步是间歇的）。
   判断文件是否真在 `/workspace`，用 `command` 跑 `/bin/ls /workspace/xxx` 验证。
6. `execute_code`（python-bundle）和 `shell` 语言**都看不到 `/workspace`**，完全隔离。

## 五、当前远程状态

- 仓库：`samaidev/samengine`
- 远程 main HEAD：`6f1d717194a7849969e1f6f41691255e3223ad39`
  （`docs: sanitize token in handoff/worklog; record 249 PASS / 304 match baseline`）
- 该 commit 已把脱敏后的 HANDOFF.md / WORKLOG 推上去，**token 已从文档中清除**

## 六、下一步

1. **把这轮的 4 个源文件通过 GitHub API 提交**（本地 git 不可用）：
   `pkg/bytecode/bytecode.go`、`pkg/compiler/fuse.go`、
   `pkg/interpreter/interpreter.go`、`pkg/vm/incprop_test.go`
   做法：base64 编码 → POST blobs → 建 tree（base_tree 用远程当前 tree）→
   建 commit → PATCH ref。
2. 在干净环境重测 `BenchmarkIncPropCounter`，确认融合收益后再决定保留。
3. 解构赋值（Phase 1 剩余项）。
4. AOT 代码生成 → 分代 GC。

## 七、凭证

- 用户名 `samaidev`，Token 见系统上下文（**文档里一律写 `$GH_TOKEN`，不要贴明文**）
