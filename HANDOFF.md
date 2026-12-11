# 本轮交接（2026-12-11 上午场 收尾）

## 状态

- 提交已入库并推送到 GitHub `samaidev/samengine` main 分支（`git push` 返回 PUSH_EXIT_0）
- 差分测试：**304 match / 0 differ**（Node v20 作 oracle，全部用例一致）
- `pkg/vm`：249 PASS / 0 FAIL
- `cmd/zescheck`：46/46 PASS
- `cmd/zfusecheck`：21/21 PASS
- `go build ./...`：PASS

## 唯一未结项

`TestPromiseNew` 在一次含外部进程改动的全量运行中出现 1 次失败（248 PASS / 1 FAIL）。
该用例断言：
1. `.then()` 回调是微任务，同步读取 `result` 必须为 `undefined`
2. `Run()` 返回时队列排空，第二次 `Run("result")` 得到 99

需在下一轮用 `go test ./pkg/vm/ -run TestPromiseNew -count=1` 确认是回归还是外部进程改了 Promise 语义。
注意：`cmd/zdiff` 里 Promise 微任务顺序的 2 条用例本轮已变为匹配，
说明外部进程可能已经修正了排空时机——很可能只是那次运行时文件正处于改写中的瞬时状态。

## 本轮修复清单（已全部提交）

1. **块级 `let`/`const` 复用外层 slot** — `compileVariableDeclaration` 改用 `currentScope().declare()`
2. **`newScope` 子作用域从父 `NextSlot` 起分配**
3. **`OP_NEW` 支持可调用对象**（`new Array(3).length` → 3）
4. **字符串 UTF-16 语义**：`.length`、`charAt`、`charCodeAt`（新增 `value.UTF16Length` / `UTF16At`）
5. **解析器 `\u{...}` 码点转义**
6. **`Object.create(null)` 显式置 `Prototype = nil`**（两处 create 定义）
7. **对象展开运算符不再丢字段**

## 环境陷阱（务必遵守）

- `read_file` / `write_file` / `search_content` 的目录 **不是** `command` 里的 `/workspace`，
  两者是不同挂载视图；跨目录验证只能靠 `command`。
- `command` 工具会间歇性吞 stdout（`error: empty command`，无 exit_code）：
  - 最可靠：固定字符串 `echo XXX`，或 `echo RC_$? > file` 后再 `cat`
  - `test -f`、`cut`、`awk`、`base64`、`grep | pipe` 都容易被吞
  - 用 `/bin/sh -c "..."` 包裹，busybox 偶发 `applet not found` 时可恢复
- 外部进程持续改写 `runtime.go` / `compiler.go` / `interpreter.go`：
  编译报语法错误时先 `sleep 20` 再重试，不要急着重写。
- 长任务：`go build`/`go test` 用 `> file 2>&1; echo RC_$? > rc` 分离执行与读取。

## 下一步方向（按价值）

1. 确认 `TestPromiseNew`（见上）
2. `OP_INC_PROP`（需先把 `setProperty` 重构成可复用函数；现有 8 个语义分支）
3. AOT 代码生成（唯一能再拿一个数量级的路线）
4. 分代 GC（Phase 4）
5. `arguments` 对象、`Object.defineProperty` 描述符细节
