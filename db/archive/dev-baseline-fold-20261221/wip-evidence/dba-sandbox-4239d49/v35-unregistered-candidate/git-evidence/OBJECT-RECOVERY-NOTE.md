# C1 归档时的 Git 对象恢复说明

C1 开始时，当前任务沙箱的 `.git` 元数据曾被外部重新初始化/克隆：工作区分支 `db/plan-a-fold` 指向环境自动快照提交 `aa14b1a275ac5185a3d60854987c2453161ec732`，Phase 0 提交对象 `b615e4a857e72ab697f15a9e6c271272ad1f51ca` 与 `4239d49fe4e4d37d745558e7aa6af995ee7cc0d9` 在该新对象库中 initially absent。

恢复过程仅做只读获取与本地引用重建，没有 reset/rebase 原分支，也没有推送或合并：

1. Phase 0 已审核 bundle 位于：
   `/workspace/guliangiam-6cdah8oh/artifacts/db-plan-a-fold-phase0-20261221T150914Z.bundle`
   SHA-256：`f3d56350e44706dacc32ee4cb3926905805e65dcde94ad2fd078ee047be8839d`。
2. 从该 bundle fetch 到本地引用 `refs/heads/phase0-approved`，核验其 tip 为 `b615e4a857e72ab697f15a9e6c271272ad1f51ca`，且链上五个提交的 base 为 `1a8d1d948ed8282809cdfba775ed89e681b80424`。
3. `git ls-remote origin` 显示远端 `refs/heads/db/migration-quality-hardening` 仍精确指向 `4239d49fe4e4d37d745558e7aa6af995ee7cc0d9`；随后执行按 SHA 的只读 fetch，将该对象取入本地对象库。
4. 归档提交前，在 `b615e4a857e72ab697f15a9e6c271272ad1f51ca` 上创建注解标签 `pre-dev-baseline-fold-20261221`。
5. C1 工作分支为 `chore/db-dev-baseline-fold-20261221`，从 `phase0-approved`（即 `b615e4a`）创建；环境自动快照分支 `db/plan-a-fold` 与远端引用均未被修改。

本说明只记录对象来源和完整性恢复事实；C1 不把 `aa14b1a` 作为基线，也不整体 cherry-pick `4239d49`。
