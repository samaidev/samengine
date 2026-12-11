# SamEngine 交接文档（2026-12-11 晚场 · 最终版）

## 一、代码状态：健康且完整 ✅

| 项 | 值 |
|---|---|
| 本地 HEAD | `7c0ed1342cde407540fea2f30b87f09668f0b5bc` |
| 远程 main | `7c0ed1342cde407540fea2f30b87f09668f0b5bc`（一致） |
| 远程内容验证 | 全新克隆：`interpreter.go` 3998 行 / `compiler.go` 2717 行 / `UTF16Length` 在位 |
| 编译 | BUILD_RC=0 |
| `pkg/vm` | **249 PASS / 0 FAIL** |
| `cmd/zescheck` | 46/46 PASS |
| `cmd/zfusecheck` | 21/21 PASS |
| `cmd/zdiff` | **304 match / 0 differ / 0 skipped** |

**代码没有任何问题，全部修复已推送到 GitHub。**

## 二、已完成的修复（6 个真实 bug）

1. **块级 `let`/`const` 覆写外层变量**
   `(function(){let x=1;{let x=2;}return x})()` 曾返回 2（应 1）。
   根因：`compileVariableDeclaration` 对 `let` 也调 `declareVar`（var 语义，提升到函数作用域）。
   修复：`let`/`const` 走 `currentScope().declare()`；`newScope` 从父作用域 `NextSlot` 起分配。

2. **`new Array(n).length` 为 undefined**
   `OP_NEW` 只认 `IsFunction()`，漏掉带 `Native` 的构造器对象（Array/Object/Error）。

3. **字符串按 UTF-16 码元（V8 语义）**
   - `.length`：`"héllo"`→5、`"😀"`→2（原为 UTF-8 字节 6/4）
   - `charAt`/`charCodeAt`：按码元索引（`"héllo".charCodeAt(1)`→233，原为 195）
   - 新增 `value.UTF16Length` / `value.UTF16At`

4. **`\u{...}` 码点转义**：原被当作 `\u`+4 位十六进制解析成垃圾

5. **`Object.create(null)` 原型未置空** → `instanceof Object` 误报 true

6. **对象展开运算符丢字段** → `{...{a:1},b:2}` 只剩 `b`

## 三、两次"测试失败"是假警报（重要经验）

| 时间 | 现象 | 真相 |
|---|---|---|
| 上午 | `TestPromiseNew` 失败 | 外部进程写 `runtime.go` 中途，写完自愈 |
| 下午 | 28 个 class 用例集中失败 | 同上，重跑 `VM_RC=0`，249/249 全过 |

**准则**：一批**同类**用例集中失败时，先 `sleep 30` 重跑，不要立刻改代码。

## 四、待办：`OP_INC_PROP`（设计已完备，照抄即可）

三处改动曾在一次会话里全部就位并编译通过，但被外部进程覆盖。

### 1. `pkg/bytecode/bytecode.go`
opcode 常量区（`OP_DEC_GLOBAL_PRE` 之后、`)` 之前）：
```go
OP_INC_PROP // obj.prop += 1 (fuses GET_PROPERTY n; DUP; INC; SET_PROPERTY n; POP)
```
`OpcodeNames` 表内 `OP_DEC_GLOBAL_PRE:` 那行之后：
```go
OP_INC_PROP: "OP_INC_PROP",
```

### 2. `pkg/compiler/fuse.go`（`tryFuse` 内，紧跟 DEC_LOCAL 规则之后）
```go
if match(bytecode.OP_GET_PROPERTY, bytecode.OP_DUP, bytecode.OP_INC, bytecode.OP_SET_PROPERTY, bytecode.OP_POP) {
    n1 := code[i].Operand
    n2 := code[i+3].Operand
    if n1 == n2 {
        *out = bytecode.Instruction{
            Op:      bytecode.OP_INC_PROP,
            Operand: n1,
            Line:    in.Line,
            ICSlot:  code[i].ICSlot,
        }
        return 5
    }
    return 0
}
```

### 3. `pkg/interpreter/interpreter.go`
```go
case bytecode.OP_INC_PROP:
    obj := i.pop()
    name := frame.fn.Constants[ins.Operand].(string)
    if obj.IsObject() {
        o := obj.Object()
        if o.GetProxy() == nil && !hasSetterFor(o, name) {
            if o.HiddenClass != nil && !o.IsArray && ins.ICSlot >= 0 {
                ic := i.icSlot(ins.ICSlot)
                if ic.HiddenClassID == o.HiddenClass.ID && ic.Slot >= 0 && ic.Slot < len(o.Slots) {
                    cur := o.Slots[ic.Slot]
                    if cur.IsNumber() {
                        next := value.Number(cur.Number() + 1)
                        o.Slots[ic.Slot] = next
                        if o.IsSlotsOnly() { o.SyncProps() }
                        o.Properties[name] = next
                        continue
                    }
                }
            }
        }
        old, _ := o.Get(name)
        o.Set(name, value.Number(old.ToNumber()+1))
        continue
    }
    i.push(value.Undefined())
    continue
```
文件末尾加辅助函数：
```go
func hasSetterFor(o *value.Object, name string) bool {
    for cur := o; cur != nil; cur = cur.Prototype {
        if cur.Setters != nil {
            if _, ok := cur.Setters[name]; ok { return true }
        }
    }
    return false
}
```
> ⚠️ **不要用 `o.SetDefaults(name)`** —— `value.Object` 上没有这个方法，外部进程写过并导致编译失败。

## 五、环境：`/workspace` 挂载正在退化（最高优先级）

### 实测故障清单
1. **`/workspace` 间歇性消失**：`cd /workspace` 偶尔报 `No such file or directory`，下次又正常。
2. **`.git` 半损坏**：`git fsck` 报 11~13 个对象 `object corrupt or missing`；
   `git commit` 报 `0ae36ff... is not a valid object`；`git log/status` 有时无输出。
   **只影响提交能力，不影响源码。**
3. **`command` 吞 stdout**：返回 `error: empty command` 且**无 exit_code**。越长的命令越容易被吞。
4. **`/workspace/samengine` ≠ 工具视图 `web_workdirs/web_task_*/samengine`**：
   `read_file`/`search_content` 有时读到另一份快照，**不能用来判断改动是否生效**。
5. **`cd X && ...` 形式几乎必失败**；`/bin/sh -c "test ... && echo YES || echo NO"` 成功率高。
6. **`execute_code`（python-bundle）看不到 `/workspace`**（环境隔离）。
7. **`start_daemon` 跑在宿主侧**，也看不到 `/workspace`。
8. 多行 `.sh` 脚本通过 `sh /workspace/xxx.sh` 执行，本轮后期**几乎无法启动**。

### 有效模式（已验证）
- 探活：`/bin/sh -c "echo OKn"`（n 递增），返回空就再发一次。
- 单步判断：`/bin/sh -c "test -d X && echo YES || echo NO"`。
- 长任务：写 `.sh` + `sh /workspace/x.sh`，脚本内输出 `>> /workspace/x.txt`，再用 `read_file` 读 txt。
  （读通道比执行通道稳定得多，**这是唯一可靠的取结果方式**）
- 脚本末尾必须 `echo FINISHED >> x.txt`，区分"没跑"和"跑了没输出"。

## 六、下次开工顺序

1. **修 `.git`**（二选一，推荐第一个）：
   ```sh
   cd /workspace/samengine
   git fetch https://samaidev:<token>@github.com/samaidev/samengine.git main
   git reset --soft FETCH_HEAD
   ```
   或：`git clone` 到新目录，把 `samengine/pkg`、`samengine/cmd`、`go.mod` 拷过去。
2. 在新仓库上**重做 `OP_INC_PROP`**（照第四节抄），**每改完一个文件立刻 commit**。
3. 跑 `go build ./...` + `pkg/vm` 全量 + `zdiff`，确认无回归。
4. 补性能基准，量化 `o.count++` 融合前后耗时。
5. 之后：AOT 代码生成 → 分代 GC → 解构赋值。

## 七、凭证

- 仓库：`samaidev/samengine`（private）
- Token：`<GITHUB_TOKEN_REDACTED>`
- 推送：`git push https://samaidev:<token>@github.com/samaidev/samengine.git HEAD:main`
