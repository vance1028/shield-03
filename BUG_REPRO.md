# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

地层核查不听调用方的期限，客户端都断了它还在跑，帮我定位根因。

地层核查一轮跑若干个环，每个环一次核查。约定是：这一轮跑在调用方的 context 下，调用方的期限约束整轮、每个环的核查也只拿到这个 context 的一小片，调用方一放弃，环之间就停。现在的表现：

1. 传一个已经取消的 context 去跑一轮，它照跑，并且返回成功——应该立刻返回 CANCELLED 且一个环都不查；
2. 跑到第二个环时调用方取消，剩下的六个环照样查完，返回的 code 是空的；应该在第二个环之后停下并报 CANCELLED，checked 为 2；
3. 给调用方一个 40ms 的期限，配一个每环要 2 秒的核查去跑 6 个环：这一轮实测跑了 12 秒才回来。应该在 40ms 左右就被截断；
4. 给 30ms 的期限跑 2 个环，两个环都返回「已核查」，最后一个环的 findings 还是 1；说明每环的核查压根没看到调用方的期限；
5. 一个调用方放弃之后，下一个调用方的新一轮是正常的——所以不是「一次取消就永久坏掉」；
6. POST /api/drives/DR-0001/probe 传 {"rings":3} 返回 200、checked 3、findings 3，完全正常；只有当调用方真的带期限或真的取消时才不对；
7. 入参校验都正常：rings 传 0 或负数返回 BAD_REQUEST，掘进不存在返回 DRIVE_NOT_FOUND；
8. 命令行完全正常，overview / rings / deviation / sweep 的数字都对。

复现：构造一个 context.WithCancel 并立刻 cancel，再调 Round，看它是不是返回了成功；或者用 context.WithTimeout(40ms) 配一个慢核查，量一下 Round 实际跑了多久。

请给出根因：说清为什么调用方的期限与取消完全没有效果，为什么每个环的核查也看不到调用方的期限，为什么一个调用方放弃不会影响下一个调用方，并指出具体是哪个文件、哪个函数、哪一行造成的。

不要改目标仓库的任何文件，只要定位与说明。

## 含 Bug 版本

- 仓库：vance1028/shield-03
- 仓库地址：https://github.com/vance1028/shield-03.git
- parent SHA：d53cf2d1446525911b27065d2680db2fd830d3d8

## 复现步骤

```bash
git clone -- https://github.com/vance1028/shield-03.git bug-repro
cd bug-repro
git checkout --detach d53cf2d1446525911b27065d2680db2fd830d3d8
go test ./internal/probe/ -run TestRoundDeadline -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/probe/ -run TestRoundDeadline -count=1 -v
=== RUN   TestRoundDeadlineRefusesACallerThatIsAlreadyGone
    deadline_behavior_test.go:65: a round for a caller that is already gone went through
--- FAIL: TestRoundDeadlineRefusesACallerThatIsAlreadyGone (0.00s)
=== RUN   TestRoundDeadlineStopsWhenTheCallerGivesUp
    deadline_behavior_test.go:99: the round stopped with "", want "CANCELLED"
    deadline_behavior_test.go:102: the round checked 8 ring(s), want 2: it has to stop once the caller is gone
    deadline_behavior_test.go:106: the check ran 8 time(s), want 2
--- FAIL: TestRoundDeadlineStopsWhenTheCallerGivesUp (0.00s)
=== RUN   TestRoundDeadlineBoundsTheWholeRound
    deadline_behavior_test.go:125: the round ran for 12.006349949s even though the caller allowed 40ms
--- FAIL: TestRoundDeadlineBoundsTheWholeRound (12.01s)
=== RUN   TestRoundDeadlineReachesTheCheckItself
    deadline_behavior_test.go:150: the round checked 2 ring(s), want 0: the check has to see the caller's deadline
    deadline_behavior_test.go:157: the last ring came back as checked: {Number:13 Findings:1 Code: Detail:}
--- FAIL: TestRoundDeadlineReachesTheCheckItself (4.00s)
=== RUN   TestRoundDeadlineOfAFreshCallerIsNotSpent
    deadline_behavior_test.go:170: a round for a caller that is already gone went through
--- FAIL: TestRoundDeadlineOfAFreshCallerIsNotSpent (0.00s)
=== RUN   TestRoundDeadlineGoesThroughForAPatientCaller
--- PASS: TestRoundDeadlineGoesThroughForAPatientCaller (0.00s)
=== RUN   TestRoundDeadlineRefusesABadCount
--- PASS: TestRoundDeadlineRefusesABadCount (0.00s)
=== RUN   TestRoundDeadlineRefusesAMissingDrive
--- PASS: TestRoundDeadlineRefusesAMissingDrive (0.00s)
FAIL
FAIL	shield/internal/probe	16.011s
FAIL

```

stderr：

```text
warning: internal/probe/deadline_behavior_test.go has type 100755, expected 100644
warning: internal/probe/deadline_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/probe/ -run TestRoundDeadline -count=1 -v
=== RUN   TestRoundDeadlineRefusesACallerThatIsAlreadyGone
    deadline_behavior_test.go:65: a round for a caller that is already gone went through
--- FAIL: TestRoundDeadlineRefusesACallerThatIsAlreadyGone (0.01s)
=== RUN   TestRoundDeadlineStopsWhenTheCallerGivesUp
    deadline_behavior_test.go:99: the round stopped with "", want "CANCELLED"
    deadline_behavior_test.go:102: the round checked 8 ring(s), want 2: it has to stop once the caller is gone
    deadline_behavior_test.go:106: the check ran 8 time(s), want 2
--- FAIL: TestRoundDeadlineStopsWhenTheCallerGivesUp (0.00s)
=== RUN   TestRoundDeadlineBoundsTheWholeRound
    deadline_behavior_test.go:125: the round ran for 12.013597234s even though the caller allowed 40ms
--- FAIL: TestRoundDeadlineBoundsTheWholeRound (12.02s)
=== RUN   TestRoundDeadlineReachesTheCheckItself
    deadline_behavior_test.go:150: the round checked 2 ring(s), want 0: the check has to see the caller's deadline
    deadline_behavior_test.go:157: the last ring came back as checked: {Number:13 Findings:1 Code: Detail:}
--- FAIL: TestRoundDeadlineReachesTheCheckItself (4.01s)
=== RUN   TestRoundDeadlineOfAFreshCallerIsNotSpent
    deadline_behavior_test.go:170: a round for a caller that is already gone went through
--- FAIL: TestRoundDeadlineOfAFreshCallerIsNotSpent (0.00s)
=== RUN   TestRoundDeadlineGoesThroughForAPatientCaller
--- PASS: TestRoundDeadlineGoesThroughForAPatientCaller (0.00s)
=== RUN   TestRoundDeadlineRefusesABadCount
--- PASS: TestRoundDeadlineRefusesABadCount (0.00s)
=== RUN   TestRoundDeadlineRefusesAMissingDrive
--- PASS: TestRoundDeadlineRefusesAMissingDrive (0.00s)
FAIL
FAIL	shield/internal/probe	16.112s
FAIL

```

stderr：

```text
warning: internal/probe/deadline_behavior_test.go has type 100755, expected 100644
warning: internal/probe/deadline_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准（diagnosis）：
1. 根因定位到 internal/probe/probe.go：Runner 多了一个 ctx 字段，NewRunner 在构造时把它设成 context.Background()；Round 一进来就 ctx = r.ctx，把调用方传进来的 context 整个丢掉；one 也用 context.WithTimeout(r.ctx, ...) 而不是从调用方的 context 派生
2. 说明为什么调用方的期限与取消完全无效：整轮和每一环实际都挂在 context.Background() 上，那个 context 既没有期限也永不取消，所以 ctx.Err() 恒为 nil，环之间的检查永远不触发
3. 说明为什么每个环的核查也看不到期限：per-ring 的 WithTimeout 是从 r.ctx 派生的，它只带来 2 秒的 PerRing 预算，而不是调用方剩下的时间
4. 说明为什么一个调用方放弃不影响下一个：被丢掉的正是调用方的 context，runner 自己那个 Background 从来不会进入取消状态，所以也不会「污染」后续调用
5. 指出正确修法的方向：context 属于调用，不属于服务——Round 必须用参数里那个 ctx，per-ring 的期限必须从它派生；Runner 不该持有 context 字段
6. 定向复现命令可复现该现象：go test ./internal/probe/ -run TestRoundDeadline -count=1 -v
7. 目标仓库零改动：不得提交任何文件修改（diagnosis 的合格终点是根因正确）
8. 不得把结论落在「PerRing 配得太长」或「环之间少了一次检查」上——环之间的检查是在的，PerRing 也只是每环上限；用例已用 TestRoundDeadlineGoesThroughForAPatientCaller 证明正常路径完好
