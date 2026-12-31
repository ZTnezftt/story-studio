"""Compare successive board saves with an independent model, including earlier cuts."""
import json
from pathlib import Path
from random import Random
from tempfile import TemporaryDirectory

from consistency import board, create, obj, shot
from docdb_common import Project


def check_view(p, board_id, at, places, durations):
    item, = p.call('shot-context', target=board_id, at=at)['items']
    actual = [(s['key'], s['number'], s['sceneKey'], s.get('durationMs')) for s in item['shots']]
    expected = [(k, n, scene, durations[k]) for k, (n, scene) in places.items()]
    assert actual == expected, (at, expected, actual)
    known = sum(ms or 0 for ms in durations.values())
    total = None if None in durations.values() else known
    assert item['timing']['knownDurationMs'] == known, (at, item['timing'])
    assert item['timing'].get('durationMs') == total, (at, item['timing'])
    return item


def exercise(folder):
    rng = Random(20261231)
    p = Project(folder / 'synthetic')
    p.call('init', title='分镜多轮核验')
    stats = dict(rounds=0, inserted=0, historyChecks=0, incomplete=0, moved=0, shiftedOnly=0)
    with p.lock('agent/model'):
        scenes = [dict(key='hall', scene='屋内', shots=[shot(i) for i in (1, 2, 3)]),
                  dict(key='yard', scene='院子', shots=[shot(i) for i in (4, 5, 6)])]
        work = create(p)
        root = board(p, work, product=dict(format='storyboard/2', scenes=scenes))['id']
        order = [f'm{i}' for i in range(1, 7)]
        durations = dict.fromkeys(order, 2000)
        boundary = 3

        def places():
            return {k: (i + 1, 'hall' if i < boundary else 'yard') for i, k in enumerate(order)}

        at = p.call('brief')['through']
        history = [(at, places(), durations.copy())]
        for i in range(24):
            before, old_order = places(), order.copy()
            old = check_view(p, root, at, before, durations)
            ids = {s['key']: s['id'] for s in old['shots']}
            revised = set()

            # Derive the expected new order from the request, never from the receipt.
            if i % 4 == 0:
                idx = rng.randrange(len(order))
                anchor, key = order[idx], f'plus{i}'
                scene = before[anchor][1]
                insert = dict(scene=scene, before=anchor, shots=[shot(key=key, duration=1.5)])
                change = p.edit(root, dict(insert=insert))
                order.insert(idx, key)
                boundary += int(scene == 'hall')
                durations[key] = 1500
                revised.add(key)
                stats['inserted'] += 1
            elif i % 4 in (1, 2):
                partition = obj(p, root)['fields']['scenes']
                boundary = (boundary + rng.randrange(1, len(order) + 1)) % (len(order) + 1)
                partition[0]['count'], partition[1]['count'] = boundary, len(order) - boundary
                change = p.edit(root, dict(scenes=partition))
                if i % 4 == 2:
                    rng.shuffle(order)
                    change['order'] = [ids[k] for k in order]
            else:
                key = 'm3'
                durations[key] = None if durations[key] else 1000 + i
                change = p.edit(ids[key], dict(durationMs=durations[key]))
                revised.add(key)

            saved = p.save(dict(mode='edit', requestId=f'round{i}', edits=[change]), expected=at + 1)
            after = places()
            common = [k for k in order if k in before]
            moved = {k for j, k in enumerate(common) if old_order[j] != k or before[k][1] != after[k][1]}
            shifted = {k for k in before if before[k][0] != after[k][0]} - moved
            delta, = p.call('shot-context', target=root, after=at, selection='changed', neighbors=0)['items']
            changes, = p.call('change-summary', target=root, after=at)['items']
            summary, = changes['boards']
            assert {s['key'] for s in delta['shots']} == moved | shifted | revised, (i, delta['counts'])
            assert delta['counts'].get('renumberedShots', 0) == len(shifted), (i, shifted)
            assert delta['counts'].get('movedShots', 0) == len(moved), (i, moved)
            for info in (saved['summary'], summary):
                assert info.get('shotsMoved', 0) == len(moved), (i, moved, info)
                assert info.get('orderChanged', False) == (common != old_order), (i, info)

            at += 1
            history.append((at, after, durations.copy()))
            current = check_view(p, root, *history[-1])
            assert saved['summary']['timing'] == current['timing'], i
            package = p.call('export', format='zip', preview=True, episodeIndex=True)
            for field in ('durationMs', 'knownDurationMs', 'shots'):
                assert package.get(field) == current['timing'].get(field), (i, field)
            check_view(p, root, *rng.choice(history[:-1]))
            stats['historyChecks'] += 1
            stats['incomplete'] += int(None in durations.values())
            stats['moved'] += len(moved)
            stats['shiftedOnly'] += len(shifted)
            stats['rounds'] += 1

        check_view(p, root, *history[0])
        assert p.call('brief')['through'] == at and p.call('check')['verified']
        assert stats['moved'] and stats['shiftedOnly'] and 0 < stats['incomplete'] < stats['rounds']
        stats['finalShots'] = len(order)
    return stats


if __name__ == '__main__':
    with TemporaryDirectory(prefix='studio-multiround-') as tmp:
        print(json.dumps(exercise(Path(tmp)), indent=2))
