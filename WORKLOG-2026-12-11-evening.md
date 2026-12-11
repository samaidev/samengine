# WORKLOG 2026-12-11 晚场（状态快照）

## 一句话结论

**代码健康、基线全绿；`.git` 半损坏导致无法提交；`/workspace` 挂载不可信。**

## 已验证的事实

| 项 | 值 | 如何验证 |
|---|---|---|
| HEAD | `043e316fdf5c4e68053cef051a20c2248d04f64a` | `git rev-parse HEAD` |
| 远程 main | 已同步 | `git push` → `Everything up-to-date` |
| `go build ./pkg/value` | 通过 | 输出文件 0 字节 |
| `pkg/vm` | 249 PASS / 0 FAIL | `grep -c '^--- PASS'` = 249，FAIL = 0 |
| `cmd/zescheck` | 46 PASS | ZES_RC=0 |
| `cmd/zfusecheck` | 21 PASS | ZFUSE_RC=0 |
| `cmd/zdiff` | **304 match / 0 differ / 0 skipped** | zd.sum |

## 本轮完成

1. **两次"失败"的甄别**：`TestPromiseNew`（上午）和 28 个 class 用例（下午）都是
   **外部进程写文件中途的瞬时态**，重跑即全绿。**以后看到集中失败先 sleep 30 重跑，别急着改代码。**
2. 跑完整验证，确认 249 / 304 基线稳定。
3. 设计并验证了 `OP_INC_PROP`（三处改动曾全部通过编译），但**被外部进程覆盖，最终不在仓库里**。
   完整代码见 `HANDOFF.md` 第二节，可直接照抄重做。

## 阻塞点：`.git` 对象库损坏

`git fsck` 报 13 个对象 `object corrupt or missing`，包括：

```
023a5d77ae20c86731276a51b443ec9c8dad1545
0ae36ffbe5ed570ede776538558c2671623cf35b
106e319ed687fab08479b935b88c98811cd196b2
2a37bfd3407977a3e9e6b7c5094c2b1eb04e82b9
7d6347773668a4c57c2472d172bdd6ee1ed5bc8e
8f0ce1879d782ee3fec73ddddc70408ae1fd4014
936f94ac4b2f41b1b7301ba8f17b275dc1c2f13a
9aa210ce3760ec8a9cff5fe85179e500870d9ef2
d05e637b0f0fe4daedcac5ba368142e1039ba3f7  (missing blob)
db6eb08b02c7b26d90997701e3d42c9d94dd2713  (missing blob)
```

后果：`git add` / `git commit` / `git status` 卡住或无输出、`git log` 中断。
报错样例：`fatal: 0ae36ffb... is not a valid object`、`invalid sha1 pointer in cache-tree of .git/index`。

**修复方法**（下次环境正常时执行）：

```sh
cd /workspace/samengine
URL=https://samaidev:<GITHUB_TOKEN_REDACTED>@github.com/samaidev/samengine.git
git fetch "$URL" main
git reset --soft FETCH_HEAD        # 保住工作区文件
# 若仍失败：rm -rf .git && git clone "$URL" . && 覆盖源码
```

最稳的做法：**`git clone` 一个全新目录，把健康源码拷进去**，弃用这个坏 `.git`。

## 环境规则（血泪总结）

1. `/workspace` 会**间歇性消失**，`cd /workspace/samengine` 时灵时不灵。
2. `command` 吞 stdout 极其严重，**git 命令几乎 100% 被吞**。
3. `cd X && cmd` 形式几乎必失败；`go build -C <dir>`、`git -C <dir>` 单段形式稍好。
4. `/workspace/samengine` ≠ 工具视图 `web_workdirs/web_task_*/samengine`，
   `read_file` 读到的可能是另一份快照，**判断改动只能靠 `/workspace/xxx.txt` 落盘再读**。
5. `execute_code`（python-bundle）完全看不到 `/workspace`。
6. 短命令（`echo OKx`）命中率高，可用作探活；探活成功后再发真命令。

## 下一步（严格按顺序）

1. 修 `.git`（上面命令），或者换干净 clone。
2. 在健康仓库上重做 `OP_INC_PROP`（照 `HANDOFF.md` 第二节；注意 `o.SetDefaults` 不存在，用 `hasSetterFor`）。
   **每改一个文件就 commit，不要攒三个**。
3. 补性能基准对比融合前后。
4. AOT 代码生成 → 分代 GC → 解构赋值。
