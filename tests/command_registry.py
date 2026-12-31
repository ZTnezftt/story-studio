"""Check CLI examples and an extra bundled command in disposable projects."""
import json
import os
import shlex
import subprocess
import tempfile
from pathlib import Path

from docdb_common import ROOT, ENV, STUDIO, Project, cmd, dump


MANIFEST = {
    "description": "试验镜头统计",
    "example": "shots --limit 1",
    "actions": [
        {"name": "shots", "description": "短名和总数", "example": "--limit 2",
         "arguments": [{"name": "--limit", "type": "positive"}]},
        {"name": "denied", "description": "测试只读边界"},
    ],
}

SCRIPT = """
func probe(read asset.Read, action string, args studio.M) (studio.M, error) {
    if action=="denied" {
        reply:=read("save",studio.M{"preview":true,"ops":[]any{}})
        return nil,fmt.Errorf("%v",reply["error"])
    }
    brief:=read("brief",studio.M{"limit":1})
    at:=brief["data"].(studio.M)["through"]
    page:=read("find",studio.M{"collection":"shots","at":at,"select":[]string{"key"},"limit":args["limit"]})
    report:=read("aggregate",studio.M{"collection":"shots","at":at,"metrics":studio.M{"n":studio.M{"count":true}}})
    if page["ok"]!=true||report["ok"]!=true{return nil,fmt.Errorf("%v %v",page,report)}
    raw,_:=json.Marshal(report)
    result,_:=studio.Parse(raw)
    item:=result["data"].(studio.M)["items"].([]any)[0].(studio.M)
    return studio.M{"at":at,"total":item["metrics"].(studio.M)["n"],"data":page["data"].(studio.M)["items"]},nil
}
"""


def check_examples(tmp):
    def help_page(*path):
        return cmd(STUDIO, 'help', *path, '--format', 'json')

    def example(op):
        prefix, directory, command, request = shlex.split(help_page(op)['example'])
        assert (prefix, directory, command) == ('studio', 'DIR', op)
        return json.loads(request)

    # The offline template belongs only to the action that accepts the file.
    batch = help_page('asset', 'plan')['fileExample']
    assert 'fileExample' not in help_page('asset')
    assert 'fileExample' not in help_page('asset', 'uses')
    for fmt in ([], ['--format', 'agent']):
        text = subprocess.check_output([STUDIO, 'help', 'asset', 'plan', *fmt], env=ENV, text=True)
        assert json.JSONDecoder().raw_decode(text[text.index('{'):])[0] == batch

    p = Project(tmp/'help-examples')
    demo = cmd(STUDIO, p.path, 'demo')['data']
    shot = p.asset('shot', 1, 8)
    obj = shot['data']
    batch.update(project=shot['project'], at=shot['at'], board=obj['board'], requestId='help-plan')
    for card in batch['elements']:
        card['evidence'] = [obj['shotId']]
    batch['shots'] = {obj['key']: batch['shots']['SHOT_KEY']}
    path = tmp/'batch.json'
    dump(path, batch)
    plan = p.call('preview', **p.asset('plan', path))['plan']
    refs = [ref for edit in plan['written'] for ref in edit['after'].get('refs', [])]
    assert {'evidence', 'of_shot', 'setting', 'visible'} <= {ref['kind'] for ref in refs}
    assert p.call('brief')['through'] == shot['at'] and not p.asset('shot', 1, 8)['data']['linked']

    export = example('export')
    export['target'] = demo['board']
    assert p.call('export', **export)['format'] == 'md'
    p.request('export', error='INVALID_REQUEST', preview=True, **export)
    assert p.call('export', target=demo['board'], format='shotlist')['format'] == 'shotlist'

    with p.lock('agent/help-example'):
        target = obj['shotId']
        original = p.call('get', id=target)
        edit = example('save')
        op, = edit['ops']
        op.update(id=target, ifMatch=original['ifMatch'])
        row, = p.call('save', **edit)['plan']['written']
        assert row['before']['durationMs'] == original['durationMs']
        assert row['after']['durationMs'] == op['set']['durationMs']
        del edit['preview']
        p.call('save', requestId='help-save', **edit)

        restore = example('restore')
        restore['target'] = target
        preview = p.call('restore', **restore)
        row, = preview['plan']['written']
        assert row['before']['fields']['durationMs'] == op['set']['durationMs']
        assert row['source']['fields']['durationMs'] == original['durationMs']
        p.call('restore', **restore, confirm=True, previewId=preview['previewId'], requestId='help-restore')
        restored = p.call('get', id=target)
        assert restored['version'] == 3 and restored['durationMs'] == original['durationMs']


def verify(tmp):
    # A manifest and function are the entire extension. Go's overlay changes
    # only this temporary build, leaving the main executable untouched.
    manifest, script = tmp/'probe.json', tmp/'script.go'
    dump(manifest, MANIFEST)
    registry = ROOT/'cmd/studio/script.go'
    script.write_text(registry.read_text().replace('"asset": asset.Run,', '"asset": asset.Run, "probe": probe,') + SCRIPT)
    overlay, binary = tmp/'overlay.json', tmp/'studio'
    dump(overlay, {"Replace": {str(ROOT/'cmd/studio/scripts'/manifest.name): str(manifest), str(registry): str(script)}})
    subprocess.run(['go', 'build', '-trimpath', '-overlay', overlay, '-o', binary, './cmd/studio'],
                   cwd=ROOT, env=dict(ENV, PWD=str(ROOT)), check=True, timeout=240)

    def invoke(*argv, failure=False, lines=None, exe=binary):
        result = subprocess.run([exe,*argv], cwd=tmp, text=True, capture_output=True,
                                env=dict(ENV, STUDIO_TOKEN='test-only', STUDIO_SESSION='test-only'),
                                input=lines, timeout=30)
        assert bool(result.returncode)==failure, (argv, result.stdout[:300], result.stderr[:300])
        return result.stdout

    p = Project(tmp/'project')
    directory = json.loads(invoke('help','--format','json'))['groups']
    assert any('probe' in g['commands'] for g in directory if g['name']=='business')
    desc = json.loads(invoke('help','probe','shots','--format','json'))
    assert desc['permission']=='read' and desc['handler']=='script' and desc['parameters']==['--limit']
    assert invoke('help','find')==invoke(p.path,'find','--help')
    assert 'probe' in invoke('help','business','--format','agent')
    assert '<result op="help"' in invoke('help','find','--format','agent')
    assert not p.path.exists()
    cmd(STUDIO,p.path,'demo')
    before = p.call('brief')['through']
    # A same-named script in cwd cannot register a command on the normal build.
    invoke('help','probe',failure=True,exe=STUDIO)
    stream = invoke(p.path,lines='{"op":"probe","action":"shots"}\n{"op":"brief"}\n',failure=True)
    blocked, valid = map(json.loads,stream.splitlines())
    assert not blocked['ok'] and valid['ok']
    result = tmp/'result.json'
    text = invoke(p.path,'probe','shots','--limit','2','--format','agent','--json-out',result)
    data = json.loads(result.read_text())
    assert data['total']==8 and len(data['data'])==2 and data['at']==before
    assert 'op="probe shots"' in text and 'returned="2"' in text
    denial = json.loads(invoke(p.path,'probe','denied','--format','json',failure=True))
    assert not denial['ok'] and '无权调用 save' in denial['error']['message']
    assert before==p.call('brief')['through'] and not p.call('lock-status')['locked']


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as root:
        check_examples(Path(root).resolve())
        verify(Path(root).resolve())
    print('Studio help examples, registry, offline extension and read-only boundaries verified')
