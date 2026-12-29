"""Local runtime for the bundled read-only Studio commands."""
import json
import subprocess
import sys
from pathlib import Path


if sys.version_info < (3, 9):
    sys.exit('Studio requires Python 3.9+ (python3)')


def _studio_main():
    executable, project, request = sys.argv[1:]
    spec = json.loads(request)
    # Reuse one pinned Studio executable and its cache across all lookups.
    with subprocess.Popen([executable, Path(project).resolve()], stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, encoding='utf-8') as child:
        def call(op, **fields):
            if op not in spec['reads'] or 'session' in fields:
                raise ValueError(f'脚本无权调用 {op}')
            child.stdin.write(json.dumps(dict(op=op, **fields), ensure_ascii=False) + '\n')
            child.stdin.flush()
            line = child.stdout.readline()
            if not line:
                raise ValueError('Studio 未返回结果，请检查作品目录')
            reply = json.loads(line)
            if not reply['ok']:
                error = reply['error']
                raise ValueError(f"{op} {error['code']} {error['message']}")
            return reply['data']

        result = run(call, spec['action'], spec['arguments'])
    if child.returncode:
        raise ValueError('Studio 读取失败')
    print(json.dumps(result, ensure_ascii=False, allow_nan=False, separators=(',', ':')))


def _studio_start():
    try:
        _studio_main()
    except (KeyError, ValueError, OSError, IndexError, AttributeError, TypeError, StopIteration) as exc:
        sys.exit(str(exc))
