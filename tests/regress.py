"""Discover independent CLI suites and run them against fresh local builds."""
import argparse
import ast
import os
from pathlib import Path
import shlex
import subprocess
import sys
from time import monotonic

ROOT = Path(__file__).resolve().parents[1]
# Helpers and tools that need an explicit trial directory never run as suites.
NON_SUITES = {'regress.py', 'docdb_common.py', 'review_trial.py'}
EXTRA_RUNS = {'agent_scale': [('--batch',)]}
ENTRY = ast.dump(ast.parse('__name__ == "__main__"', mode='eval').body)


def has_entry(file):
    # A snippet in a comment, docstring or nested function is not an entry point.
    tree = ast.parse(file.read_text(encoding='utf-8-sig'), filename=str(file))
    return any(isinstance(stmt, ast.If) and ast.dump(stmt.test) == ENTRY for stmt in tree.body)


def discover(folder):
    """Every standalone suite runs once, even if other tests also import it."""
    suites = {}
    for file in sorted(folder.glob('*.py')):
        if file.name in NON_SUITES:
            continue
        if not has_entry(file):
            raise ValueError(f'{file.name} 缺少独立执行入口，请补入口或明确登记为辅助文件')
        suites[file.stem] = [(), *EXTRA_RUNS.get(file.stem, [])]
    for name in EXTRA_RUNS:
        if name not in suites:
            raise ValueError(f'额外运行配置找不到测试 {name}')
    return suites


def commands(names=(), full=False):
    suites = discover(ROOT / 'tests')
    if full and names:
        raise ValueError('--full 不接受专项名称')
    if len(set(names)) != len(names) or set(names) - suites.keys():
        raise ValueError('测试名重复或不存在，请用 --list 核对')
    if full:
        yield 'third_party/docdb', ['shasum', '-a', '256', '-c', 'EMBEDDED.sha256']
        yield '.', ['go', 'test', '-count=1', './...']
        yield '.', ['go', 'vet', './...']
    yield '.', ['go', 'build', '-trimpath', '-o', 'bin/studio', './cmd/studio']
    yield '.', ['go', 'build', '-trimpath', '-ldflags=-s -w', '-o', 'bin/docdb', './cmd/docdb']
    for name in names or suites:
        for extra in suites[name]:
            yield '.', [sys.executable, '-B', f'tests/{name}.py', *extra]


def execute(steps):
    # Several acceptance suites use Python assert. Do not inherit an
    # environment that silently disables them or a user's live session.
    env = {k: v for k, v in os.environ.items()
           if k != 'PYTHONOPTIMIZE' and not k.startswith(('STUDIO_', 'DOCDB_'))}
    env['PYTHONDONTWRITEBYTECODE'] = '1'
    start = monotonic()
    for index, (cwd, argv) in enumerate(steps, 1):
        title = shlex.join(argv)
        print(f'[{index}/{len(steps)}] {title}', flush=True)
        before = monotonic()
        rc = subprocess.run(argv, cwd=ROOT / cwd, env=env).returncode
        if rc:
            print(f'失败 {title}，退出码 {rc}，后续 {len(steps) - index} 项未执行', file=sys.stderr)
            return rc
        print(f'通过 {monotonic() - before:.2f}s', flush=True)
    print(f'{len(steps)} 项全部通过，耗时 {monotonic() - start:.2f}s')
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--full', action='store_true', help='加上内嵌库摘要、全量 Go 测试和 go vet')
    parser.add_argument('--list', action='store_true', help='只列命令，不构建或执行')
    parser.add_argument('names', nargs='*', help='指定测试文件名，不带 .py。默认运行全部 Python 回归')
    args = parser.parse_args()
    try:
        steps = list(commands(args.names, args.full))
    except (SyntaxError, ValueError) as err:
        parser.error(str(err))
    if args.list:
        for cwd, argv in steps:
            print(('' if cwd == '.' else f'(cd {cwd} && ') + shlex.join(argv) + ('' if cwd == '.' else ')'))
        return 0
    return execute(steps)


if __name__ == '__main__':
    sys.exit(main())
