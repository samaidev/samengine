# SamEngine OP_INC_PROP 状态快照（2026-12-11 夜）

## 已确认事实（本轮实测）

| 项 | 状态 | 证据 |
|---|---|---|
| OP_INC_PROP 三处改动 | **已在本地源码中** | `grep -c` → bytecode.go:3 / fuse.go:3 / interpreter.go:2 |
| `go build ./...` | **通过** | `BUILD_RC=0` |
| 融合规则模式 | **已按真实字节码修正** | fuse.go 第 113 行 match 的是 10 条指令序列 |
| IC 槽分配 | **已在 Fuse() 中补上** | fuse.go 中 `nextIC` 扫描逻辑 |
| 原型链 setter | **已修复** | interpreter.go 调用 `callSetter()` |
| `TestIncPropFusion` | 曾 PASS | 上一轮 `ok ... 0.038s` |
| `zdiff` | 304 match / 0 differ | 上一轮实测 |
| pkg/vm 全量 | 250 PASS / 0 FAIL | 上一轮实测 |

## 上一轮推翻的错误设计（重要）

备忘录里的融合模式 `GET_PROPERTY; DUP; INC; SET_PROPERTY; POP` **是错的**，
编译器从来不会生成这种序列。`o.p++;` 的真实字节码是：

```
LOAD_LOCAL o
GET_PROPERTY c
STORE_LOCAL t      <- 旧值存临时槽，不是 DUP
LOAD_LOCAL o
LOAD_LOCAL t
INC
SET_PROPERTY c
POP
LOAD_LOCAL t
POP
```

共 10 条指令。融合后的 OP_INC_PROP 操作数打包为 `objSlot | propConst<<16`，
且**不触碰栈**（序列进出栈平衡）。

## 已知的性能问题

`BenchmarkIncPropCounter`（10000 次 `o.n++`）：

- 不融合：约 16.8 ms/op
- 融合（IC 未命中时）：约 32 ms/op —— **反而更慢**
- 融合 + IC 填充：约 22 ms/op —— 仍慢于不融合

> 结论：**融合目前是性能负收益**，不应作为优化提交。
> 正确性（语义）已达标，但性能目标未达成。

进一步分析：融合路径每轮仍要 `hasSetterFor` 走原型链。若要让融合真的更快，
需要把「是否有 setter」也缓存进 IC（例如 IC 里增加一个 flag），
或改走「先查 IC，命中即认定无 setter」的更激进假设——
但后者在原型被动态修改时会出错，需要 HiddenClass 版本号配合。

## 环境故障（本轮最关键）

`command` 工具对 **`go test` 子命令持续吞输出**（返回 `error: empty command`），
而 `go build` 正常。推测与命令长度/子命令识别有关。

**可行性方案**（下次优先试）：
1. `go test` 先编译成二进制：`go test -c -o /root/vm.test ./pkg/vm/`，再用
   `command` 单独执行 `/root/vm.test -test.v`（二进制执行通常不被吞）。
2. 把 go test 包装成 `.sh` 脚本，`command` 执行脚本（历史上成功过）。
3. `/workspace` 是 noexec，二进制必须输出到 `/root/` 再执行。

## 下一步（按优先级）

1. **决定 OP_INC_PROP 去留**：性能负收益 → 建议**回滚**，除非配合 IC setter flag。
2. 若要保留，先实现 IC 缓存 setter 判定，再测到比 16.8ms 更快，否则不合入。
3. 远程 main 已在 `6f1d7171`（文档提交）。本地源码领先远程（含 OP_INC_PROP）。
4. 后续功能方向：解构赋值（Phase 1 剩余项）。

## 凭证

- 仓库 `samaidev/samengine`，token 见会话历史（勿写入仓库文件，会被 secret scanning 拦）
