"""Check discovery, exclusions, the two scale modes and failure propagation."""
import os
import sys
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import regress


class RegressionPlan(unittest.TestCase):
    def test_standalone_and_imported(self):
        steps = list(regress.commands(full=True))
        self.assertEqual(steps[:3], [
            ('third_party/docdb', ['shasum', '-a', '256', '-c', 'EMBEDDED.sha256']),
            ('.', ['go', 'test', '-count=1', './...']),
            ('.', ['go', 'vet', './...']),
        ])
        self.assertEqual([args[-1] for _, args in steps[3:5]], ['./cmd/studio', './cmd/docdb'])
        suites = [args[2:] for _, args in steps if args[1] == '-B']
        self.assertEqual(len(steps), 5 + len(suites))
        self.assertEqual(suites.count(['tests/agent_batch.py']), 1)
        self.assertEqual(suites.count(['tests/agent_scale.py']), 1)
        self.assertEqual(suites.count(['tests/agent_scale.py', '--batch']), 1)
        self.assertFalse(any(Path(argv[0]).name in regress.NON_SUITES for argv in suites))
        self.assertEqual(len(list(regress.commands(['agent_scale']))), 4)
        for names, full in [(['absent'], False), (['agent_io'] * 2, False), (['agent_io'], True)]:
            with self.assertRaises(ValueError):
                list(regress.commands(names, full))

    def test_new_suite_cannot_go_missing(self):
        with TemporaryDirectory() as tmp:
            tests = Path(tmp)
            entry = 'if __name__ == "__main__":\n    pass\n'
            (tests / 'agent_scale.py').write_text(entry)
            extra = tests / 'another.py'
            extra.write_text(entry)
            self.assertIn('another', regress.discover(tests))
            for no_entry in ('def verify(): pass\n', '"""\n' + entry + '"""\n'):
                extra.write_text(no_entry)
                with self.assertRaisesRegex(ValueError, 'another'):
                    regress.discover(tests)

    def test_real_child_keeps_assertions_and_stops(self):
        with TemporaryDirectory() as tmp, patch('builtins.print'), patch.dict(
                os.environ, PYTHONOPTIMIZE='2', STUDIO_SESSION='test', DOCDB_TEST='test'):
            marker = Path(tmp) / 'unexpected'
            code = ('import os,sys\n'
                    'assert not any(k.startswith(("STUDIO_", "DOCDB_")) for k in os.environ)\n'
                    'sys.exit(17 if __debug__ else 0)')
            commands = [('.', [sys.executable, '-c', code]),
                        ('.', [sys.executable, '-c', 'import sys; open(sys.argv[1], "w").close()', str(marker)])]
            self.assertEqual(regress.execute(commands), 17)
            self.assertFalse(marker.exists())

    def test_nonzero_and_isolation(self):
        with patch.dict(os.environ, PYTHONOPTIMIZE='1', STUDIO_SESSION='local-test'), \
                patch('regress.subprocess.run') as run, patch('builtins.print'):
            run.return_value.returncode = 7
            self.assertEqual(regress.execute([('.', ['one']), ('.', ['two'])]), 7)
            run.assert_called_once()
            self.assertNotIn('PYTHONOPTIMIZE', run.call_args.kwargs['env'])
            self.assertNotIn('STUDIO_SESSION', run.call_args.kwargs['env'])


if __name__ == '__main__':
    unittest.main()
