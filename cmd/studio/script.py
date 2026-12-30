"""Local runtime for the bundled read-only Studio commands."""
import json
import subprocess
import sys
from pathlib import Path


if sys.version_info < (3, 9):
    sys.exit('Studio requires Python 3.9+ (python3)')


class StudioReadError(ValueError):
    def __init__(self, op, error):
        super().__init__(f"{op} {error['code']} {error['message']}")
        self.code = error['code']


class ScriptInputError(ValueError):
    def __init__(self, code, path, message):
        super().__init__(message)
        self.code, self.path = code, path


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
                raise StudioReadError(op, error)
            return reply['data']

        result = run(call, spec['action'], spec['arguments'])
    if child.returncode:
        raise ValueError('Studio 读取失败')
    print(json.dumps(result, ensure_ascii=False, allow_nan=False, separators=(',', ':')))


def _studio_start():
    try:
        _studio_main()
    except ScriptInputError as exc:
        print(json.dumps(dict(code=exc.code, path=exc.path, message=str(exc)), ensure_ascii=False))
        raise SystemExit(1)
    except (KeyError, ValueError, OSError, IndexError, AttributeError, TypeError, StopIteration) as exc:
        sys.exit(str(exc))
