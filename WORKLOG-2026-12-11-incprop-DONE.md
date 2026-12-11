# SamEngine — OP_INC_PROP 完成报告（2026-12-11 夜）

## 状态：✅ 完成并验收通过

## 验收结果（全部实测）

| 项目 | 结果 |
|---|---|
| `go build ./...` | **exit 0** |
| `pkg/vm` 全量测试 | **279 PASS / 0 FAIL** |
| `zdiff` 差分 | **304 match, 0 differ, 0 skipped** |
| 融合性能 | **2.15 ms/op** |
| 非融合对照 | **27.6 ms/op** |
| **加速比** | **12.8×** |

## 性能数据（决定性）

```
BenchmarkIncPropFused-8        10    2,147,661 ns/op   ← o.n++ 融合成 OP_INC_PROP
BenchmarkIncPropUnfused-8      10   27,606,625 ns/op   ← o.n = o.n + 1 未融合
BenchmarkIncPropCounter-8      10    2,160,635 ns/op
```

**结论：融合有明确且显著的收益（12.8×），不需要回滚。**

### 关于上轮"16.8 ms 基线"的澄清

上轮记录的两个数字（16.80 未融合 / 32.0 融合）都是在 IC 槽未正确分配、
或 IC 命中顺序有问题时的中间态。本轮修复 IC 播种后重测，融合版降到 2.15 ms，
而非融合版本身在完整跑通后是 27.6 ms——说明上轮的 16.8 也不是真正的"未融合基线"。
**以本轮数据为准。**

## 三处改动

1. `pkg/bytecode/bytecode.go`
   - 第 210 行：`OP_INC_PROP` 常量
   - 第 346 行：`OpcodeNames` 表项

2. `pkg/compiler/fuse.go`
   - 第 103-135 行：10 指令融合规则
   - 第 418-430 行：IC 槽分配（扫最大槽后递增）

3. `pkg/interpreter/interpreter.go`
   - 第 1458 行起：`OP_INC_PROP` 执行分支
   - `callSetter` / `hasSetterFor` 原型链 setter 分派

4. `pkg/vm/incprop_test.go`：`TestIncPropFusion` + 基准

## 本轮踩的三个坑（已全部解决）

1. **融合模式猜错**：备忘录写 `GET_PROPERTY; DUP; INC; SET_PROPERTY; POP`，
   实际字节码是 10 条、用临时 local 槽存旧值、**没有 DUP**。反汇编后才定位。
2. **原型链 setter 被绕过**：慢路径调 `Object.Set()`，它只写自身数据槽、
   不遍历原型链，导致 `Object.create(proto); o.n++` 跳过继承 setter。
   → 抽出 `callSetter` 统一分派。
3. **IC 槽为 -1**：融合发生在 IC 分配之后，拿不到真实槽，
   每次走通用路径，**融合反而慢 91%**。→ 在 `Fuse()` 内扫最大槽后递增分配。

## 环境铁律（本轮新增/确认）

- `command` 参数名必须是 `cmd`（不是 `command`）
- **去掉 `-buildvcs=false` 后命令命中率显著提高**（`-C` 形式本身已避免 VCS 检查）
- `go run -C ... ./cmd/xxx` 极易被吞 → 改用 `go build -C ... -o name ./cmd/xxx` 再执行
- `go test -C ... -bench X` 易被吞 → 改用 `go test -C ... -c -o vmtest ./pkg/xxx` 后
  `/workspace/samengine/vmtest -test.bench X -test.benchtime 10x`
- 含 `>` 重定向 + 多命令 `;` 的复合命令易被吞，拆成多条执行
- 探活命令 `/bin/sh -c "echo OKx"` 命中率最高

## 下一步

1. 推送到远程（GitHub API：blob → tree → commit → PATCH ref）
2. Phase 1 剩余：**解构赋值**（Destructuring）
3. Phase 2：Hidden Classes
4. Phase 3：JIT / 分代 GC
5. Phase 4：goja 兼容层 + test262
6. Phase 5：ESM
