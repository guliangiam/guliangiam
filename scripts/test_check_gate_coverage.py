"""check-gate-coverage.py R4 规则的单元测试。

覆盖方案 B 的三条核心判定（临时 git 仓库，不触碰真实工作区）：

1. 命中 .gitignore 且未被跟踪的 CI/本地产物（如
   ``web/coverage/coverage-summary.json``）在全新检出中缺失 -> 豁免（NOTE），
   不进入 problems；
2. 被 git 跟踪的路径即使工作区文件被删（索引仍有条目，等价检出不完整）->
   仍判红；
3. 从未创建、也不命中 .gitignore 的虚构路径 -> 仍判红。

另含：git_path_state 分类直测、非 git 目录 fail-closed、被跟踪文件在位时放行。

运行：
    PYTHONPATH=. python3 scripts/test_check_gate_coverage.py
"""

from __future__ import annotations

import importlib.util
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).resolve().with_name("check-gate-coverage.py")
_SPEC = importlib.util.spec_from_file_location("check_gate_coverage", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
gate = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(gate)

DOC_REFS = """# R4 测试文档

- 生成物：`web/coverage/coverage-summary.json`
- 被跟踪后删除：`web/src/deleted-tracked.json`
- 虚构路径：`web/src/fictional.json`
"""


def _git(args: list[str], cwd: str) -> None:
    subprocess.run(
        ["git", *args],
        cwd=cwd,
        check=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )


class GateCoverageR4GitIgnoreTest(unittest.TestCase):
    """在临时 git 仓库中端到端验证 check_doc_path_references 的 R4 判定。"""

    def setUp(self) -> None:
        self.root = tempfile.mkdtemp(prefix="gate-cov-r4-")
        self.docs = os.path.join(self.root, "docs")
        os.makedirs(self.docs)
        # 仓库边界与本地身份（避免继承宿主/全局配置导致提交失败）
        _git(["init", "-q"], self.root)
        _git(["config", "user.email", "gate-cov-test@example.invalid"], self.root)
        _git(["config", "user.name", "gate-cov-test"], self.root)
        _git(["config", "commit.gpgsign", "false"], self.root)

        # 与 web/.gitignore 同款口径：忽略 coverage/ 目录
        with open(os.path.join(self.root, ".gitignore"), "w", encoding="utf-8") as handle:
            handle.write("coverage/\n")

        os.makedirs(os.path.join(self.root, "web", "src"))
        os.makedirs(os.path.join(self.root, "web", "coverage"))

        # 被跟踪文件：先提交，再从工作区删除（git 索引仍保留条目）
        tracked = os.path.join(self.root, "web", "src", "deleted-tracked.json")
        with open(tracked, "w", encoding="utf-8") as handle:
            handle.write('{"tracked": true}\n')
        _git(["add", ".gitignore", "web/src/deleted-tracked.json"], self.root)
        _git(["commit", "-q", "-m", "fixture: track file later deleted in worktree"], self.root)
        os.remove(tracked)

        # 文档放在 docs/ 下，三条反引号引用均满足 DOC_PATH_REF_FULL_RE
        with open(os.path.join(self.docs, "refs.md"), "w", encoding="utf-8") as handle:
            handle.write(DOC_REFS)

    def tearDown(self) -> None:
        shutil.rmtree(self.root, ignore_errors=True)

    def _run_r4(self) -> tuple[list[str], list[str]]:
        return gate.check_doc_path_references(self.root, self.docs)

    def test_ignored_generated_artifact_is_exempted(self) -> None:
        """用例 1：gitignore 且未跟踪的生成物缺失 -> exemptions，不判红。"""
        problems, exemptions = self._run_r4()
        exemption_text = "\n".join(exemptions)
        problem_text = "\n".join(problems)

        self.assertTrue(
            any("web/coverage/coverage-summary.json" in item for item in exemptions),
            f"期望 coverage-summary.json 进入豁免清单，实际 exemptions={exemptions!r}",
        )
        self.assertIn(".gitignore", exemption_text)
        self.assertNotIn("web/coverage/coverage-summary.json", problem_text)

    def test_tracked_path_missing_still_red(self) -> None:
        """用例 2：被 git 跟踪的路径工作区缺失 -> 必须仍在 problems。"""
        problems, _ = self._run_r4()
        problem_text = "\n".join(problems)
        self.assertIn("web/src/deleted-tracked.json", problem_text)
        self.assertIn("被跟踪", problem_text)

    def test_non_ignored_fictional_path_still_red(self) -> None:
        """用例 3：从未创建且不命中 gitignore 的虚构路径 -> 必须判红。"""
        problems, _ = self._run_r4()
        problem_text = "\n".join(problems)
        self.assertIn("web/src/fictional.json", problem_text)
        self.assertIn("未被 .gitignore 忽略", problem_text)

    def test_only_two_problems_and_one_exemption(self) -> None:
        """三路径的总数守恒：恰好 2 红 + 1 豁免，没有额外误报。"""
        problems, exemptions = self._run_r4()
        self.assertEqual(len(problems), 2, msg=f"problems={problems!r}")
        self.assertEqual(len(exemptions), 1, msg=f"exemptions={exemptions!r}")

    def test_git_path_state_classification(self) -> None:
        """git_path_state 对三类路径的 (tracked, ignored) 直测。"""
        self.assertEqual(
            gate.git_path_state("web/coverage/coverage-summary.json", self.root),
            (False, True),
        )
        # 工作区已删但索引仍在：tracked=True，且不命中 ignore
        self.assertEqual(
            gate.git_path_state("web/src/deleted-tracked.json", self.root),
            (True, False),
        )
        # 从未存在的普通路径：(False, False)
        self.assertEqual(
            gate.git_path_state("web/src/fictional.json", self.root),
            (False, False),
        )

    def test_present_tracked_file_passes(self) -> None:
        """对照：被跟踪文件恢复到工作区后不再判红，仅剩虚构路径 1 红。"""
        tracked = os.path.join(self.root, "web", "src", "deleted-tracked.json")
        with open(tracked, "w", encoding="utf-8") as handle:
            handle.write('{"tracked": true}\n')
        problems, exemptions = self._run_r4()
        self.assertEqual(len(problems), 1, msg=f"problems={problems!r}")
        self.assertIn("web/src/fictional.json", problems[0])
        self.assertEqual(len(exemptions), 1)

    def test_fail_closed_outside_git_repo(self) -> None:
        """非 git 目录下 git_path_state 返回 (False, False)，不得抛异常或放行。"""
        plain_dir = tempfile.mkdtemp(prefix="gate-cov-nongit-")
        try:
            self.assertEqual(
                gate.git_path_state("web/coverage/coverage-summary.json", plain_dir),
                (False, False),
            )
            # 无 git 元数据时，缺失路径按普通虚构路径判红（fail-closed）
            docs = os.path.join(plain_dir, "docs")
            os.makedirs(docs)
            with open(os.path.join(docs, "refs.md"), "w", encoding="utf-8") as handle:
                handle.write("`web/coverage/coverage-summary.json`\n")
            problems, exemptions = gate.check_doc_path_references(plain_dir, docs)
            self.assertEqual(exemptions, [])
            self.assertEqual(len(problems), 1)
        finally:
            shutil.rmtree(plain_dir, ignore_errors=True)


if __name__ == "__main__":
    unittest.main(verbosity=2)
