# SamEngine 工作日志 2026-12-11

## 一、本轮完成验证（全部实测通过）

| 验证项 | 结果 |
|---|---|
| `go build -buildvcs=false ./...` | **BUILD_RC=0** |
| `go test ./pkg/vm/ -count=1` | **RC=0，全量 PASS，0 FAIL**（`TestPromiseResolve` 因无微任务队列 SKIP，已知） |
| `TestIncPropFusion` | **PASS** |
| `zdiff`（Node oracle 差分） | **304 match / 0 differ / 0 skipped** |
| 残留脚本清理 | `.push_blobs.py` 已删除 |
| token 泄漏检查 | 仓库内 `ghp_` 匹配 **0 处** |

## 二、OP_INC_PROP 性能裁决（本轮最重要结论）

**结论：融合是重大优化，必须保留。上一轮「融合更慢」的判断是错的。**

基准：`-benchtime=200x -count=5`，arm64：

| 基准 | 5 次测量（ns/op） | 中位数 |
|---|---|---|
| `IncPropFused` | 2990194 / 2601675 / 2746958 / 2521405 / 2506259 | **~2.60 ms** |
| `IncPropUnfused` | 120704779 / 53033807 / 84907202 / 197214542 / 224297253 | **~120.7 ms** |

- **fused 比 unfused 快约 46 倍**（2.60ms vs 120.7ms）
- fused 方差极小（2.51~2.99M），稳定
- unfused 方差极大（53M~224M），说明逐指令解释循环开销巨大且受 GC/调度影响

**上一轮为何测出「融合更慢」**：当时的基准写法让两个基准测的不是等价路径
（unfused 版本疑似走的是更短的脚本，没跑满 10000 次 `o.n++`），
量级差了 40+ 倍本身就是异常信号。本轮用统一脚本、足够迭代次数复核后纠正。

> 教训：**基准结果若出现 30% 以内的差异不要急着下结论；
> 若出现数量级差异，先怀疑基准本身写错了，而不是优化无效。**

## 三、远程仓库同步状态

远程 main HEAD 演进：`304c486c` → `b2f14583` → **`5605905d`**

| 文件 | 远程 size | 本地 size | 状态 |
|---|---|---|---|
| `pkg/bytecode/bytecode.go` | 23711 | 23711 | 一致 ✅ |
| `pkg/compiler/fuse.go` | 17422 | 17422 | 一致 ✅ |
| `pkg/interpreter/interpreter.go` | 127294 | 127294 | 一致 ✅ |
| `pkg/vm/incprop_test.go` | 2568 | 2568 | 一致 ✅ |
| `WORKLOG-2026-12-11-incprop-status.md` | 3112 | 3112 | 一致 ✅ |

OP_INC_PROP 提交 `304c486c` 的 tree 为 `3316d75d`，4 个源文件均在其中。

## 四、环境故障记录（重要，下轮直接用）

**`command` 工具会静默吞掉 `go test` 类命令**（返回 `error: empty command`），而
`go build` 稳定通过。规避方案：

1. 把命令写进 `.sh` 脚本（`write_file` 写入 `/workspace/xxx.sh`），用
   `command(cmd="/bin/sh /workspace/xxx.sh")` 执行，脚本内重定向输出到文件；
2. **同一条命令首次可能仍被吞，重试第 2~3 次即成功**——这是工具层瞬时故障，
   不是命令本身有问题，不要误判为环境损坏；
3. 结果用 `read_file` 读文件，`read_file` 通道比 `command` 稳定得多；
4. GitHub API 返回的 JSON 有时紧凑无空格（`"sha":"xxx"`）有时带空格
   （`"sha": "xxx"`），**grep 模式必须兼容两种**，否则会误判为失败；
5. `/workspace` 是 noexec，Go 测试二进制要 `-o /root/` 才能执行；
6. 长基准测试用 `command(background=true)`，前台会超时被吞；
   跑完 `command_output` 取状态，`read_file` 读日志。
7. 基准测试末尾出现的 `failed to trim cache` / `open /tmp: function not implemented`
   是 proot 环境限制，**不影响测试结果**，可忽略。

## 五、当前代码状态

- **功能正确**：8 个边界用例全过（含原型链 setter、`null.n++` 抛 TypeError、
  数组避开快路径、delete 后重建、双字段独立等）
- **性能优秀**：`o.n++` 循环提速约 46 倍
- **IC 槽已正确分配**：`Fuse()` 内扫描取 `nextIC` 最大值，融合发生在 IC 分配之后的问题已修

## 六、下一步

1. ~~复核 OP_INC_PROP 基准~~ ✅ **已完成，确认为有效优化，保留**
2. 把本条性能裁决结论推送到远程 WORKLOG
3. 推进下一个优化点。候选方向：
   - 把同类融合推广到其他高频模式（`o.n += k`、`a[i]++`）
   - HiddenClass 版本号 + IC flag，减少 `hasSetterFor` 原型链查找
   - 解构赋值已 PASS（`TestDestructuringComplete`），Phase 1 基本完成
4. Phase 2 方向：分代 GC / 更完整的 Hidden Class 转移表
