"""Bundled studio asset command. Only query saved data and prepare proposed edits."""
import json
import re
from collections import Counter, defaultdict
from pathlib import Path

from graphlib import CycleError, TopologicalSorter

EDITION = 'v4'
STYLE = 'art-style-v1'
EL, USE = 'element-' + EDITION, 'shot-use-' + EDITION
KINDS = ('character', 'prop', 'location')
GROUPS = ('profile', 'visual', 'voice')
SLUG = re.compile(r'[a-z][a-z0-9_-]{0,79}')
STR = {'type': 'string', 'minLength': 1, 'pattern': r'\S'}
KEY = {'type': 'string', 'pattern': '^' + SLUG.pattern + '$'}
COMPONENT = {
    'type': 'object', 'additionalProperties': False,
    'properties': {'asset': KEY, 'role': STR, 'note': STR},
    'required': ['asset', 'role'],
}
STYLE_SCHEMA = {
    'type': 'object', 'additionalProperties': False,
    'properties': {'description': STR}, 'required': ['description'],
}
SCHEMAS = {
    EL: {
        'type': 'object', 'additionalProperties': False,
        'properties': {
            'name': STR, 'kind': {'enum': list(KINDS)},
            'origin': {'enum': ['original', 'commission']},
            **dict.fromkeys(GROUPS, STR),
            'aliases': {'type': 'array', 'items': STR, 'uniqueItems': True},
            'base': KEY,
            'references': {'type': 'array', 'items': COMPONENT, 'uniqueItems': True},
        },
        'required': ['name', 'kind', 'aliases', 'references'],
        'if': {'properties': {'kind': {'const': 'character'}}},
        'then': {'anyOf': [{'required': [group]} for group in GROUPS]},
        'else': {'required': ['visual'], 'not': {'required': ['voice']}},
    },
    USE: {
        'type': 'object', 'additionalProperties': False,
        'properties': {'boardId': STR, 'detail': STR}, 'required': ['boardId'],
    },
}


class AssetInputError(ValueError):
    """Validation failure in the asset command's input."""


def need(ok, msg):
    if not ok:
        raise AssetInputError(msg)


def unique_fields(pairs):
    obj = dict(pairs)
    need(len(obj) == len(pairs), 'JSON 重复键')
    return obj


def asset(key, kind=EL):
    need(isinstance(key, str) and SLUG.fullmatch(key), '无效的元素短名 ' + str(key))
    return f'assets/{kind}/{key}.json'


def short(path):
    return Path(path).stem


def refs(obj, role):
    return [r for r in obj['refs'] if r['kind'] == role]


def parent(obj):
    return next((r['target'] for r in refs(obj, 'variant_of')), None)


def dependencies(obj):
    return [r for r in obj['refs'] if r['kind'] in ('variant_of', 'component')]


def declared(data, kind=EL):
    """Compile public short names into generic, versioned CLI links."""
    links = []
    if 'base' in data:
        links.append(dict(kind='variant_of', target=asset(data['base'], kind)))
    seen, targets = set(), set()
    need(isinstance(data.get('references'), list), 'references 必须是列表')
    for item in data['references']:
        need(isinstance(item, dict) and set(item) <= {'asset', 'role', 'note'},
             '引用只接受 asset、role 和可选 note')
        target = asset(item.get('asset'), kind)
        need(isinstance(item.get('role'), str) and item['role'].strip(), '缺少引用用途 ' + target)
        if 'note' in item:
            need(isinstance(item['note'], str) and item['note'].strip(), '引用说明为空 ' + target)
        need(item['asset'] != data.get('base'), '组成引用与派生来源重复 ' + target)
        # One resource may serve several purposes. Only one version link is needed.
        identity = (target, item['role'], item.get('note'))
        need(identity not in seen, '重复引用 ' + target)
        seen.add(identity)
        if target not in targets:
            targets.add(target)
            links.append(dict(kind='component', target=target))
    return links


def ordered(edges):
    try:
        return list(TopologicalSorter(edges).static_order())
    except CycleError as err:
        raise AssetInputError('循环依赖 ' + ' → '.join(map(str, err.args[1]))) from None


class Graph:
    """Index base and composition separately. A dependency does not imply visibility."""
    def __init__(self, cards, kind=EL):
        self.cards = cards
        self.reverse = defaultdict(list)
        edges = {}
        for key, obj in cards.items():
            data = obj['data']
            actual = [(r['kind'], r['target']) for r in dependencies(obj)]
            expected = [(r['kind'], r['target']) for r in declared(data, kind)]
            need(sorted(actual) == sorted(expected), '资产正文和版本引用不一致 ' + key)
            edges[key] = []
            for link in dependencies(obj):
                target = link['target']
                need(target in cards, '缺少被引用资产 ' + target + ' ← ' + key)
                if link['kind'] == 'variant_of':
                    need(data['kind'] == cards[target]['data']['kind'], '派生须与来源同类 ' + key)
                edges[key].append(target)
                self.reverse[target].append((key, link['kind']))
        self.order = ordered(edges)
        self.depth = {}
        self.review = set()
        for key in self.order:
            obj = cards[key]
            base = parent(obj)
            self.depth[key] = 1 + self.depth[base] if base else 0
            if (any(r.get('version') != r.get('observedVersion') for r in obj['refs'])
                    or self.review.intersection(edges[key])):
                self.review.add(key)

    def consumers(self, key, include_components=False, *, with_paths=False):
        """Trace one shortest path per current consumer, including the queried card."""
        queue = [key]
        paths = {key: []}
        for src in queue:
            for child, kind in self.reverse[src]:
                if child in paths or (kind == 'component' and not include_components):
                    continue
                paths[child] = [dict(kind=kind, target=short(src))] + paths[src] if with_paths else []
                queue.append(child)
        return paths

    def expand(self, roots, history=None):
        """Resolve either the live graph or the exact recorded versions, without mixing."""
        pending, records, edges = list(roots), {}, {}
        while pending:
            key, version = pending.pop()
            ident = (key, version)
            if ident in records:
                continue
            obj = self.cards[key]
            if version != obj['version']:
                need(history is not None, '展开时版本不匹配 ' + key)
                obj = history(key, version)
            records[ident] = obj
            edges[ident] = [(r['target'], r['version'] if history else self.cards[r['target']]['version'])
                            for r in dependencies(obj)]
            pending.extend(edges[ident])
        nodes = []
        for ident in ordered(edges):
            key, version = ident
            obj = records[ident]
            data = obj['data']
            resolved = {short(k): v for k, v in edges[ident]}
            node = dict(key=short(key), version=version, name=data['name'], kind=data['kind'])
            node.update({g: data[g] for g in (*GROUPS, 'description') if g in data})
            if parent(obj):
                p = short(parent(obj))
                node['base'] = dict(asset=p, version=resolved[p])
            if data.get('references'):
                node['references'] = [dict(r, version=resolved[r['asset']]) for r in data['references']]
            nodes.append(node)
        return nodes


STYLE_ID = asset('global', STYLE)
ROLES = ('setting', 'visible', 'screen', 'voice')


def usage(sid, kind=USE):
    return f'assets/{kind}/s-{sid}.json'


def elements(obj):
    return [r for r in obj['refs'] if r['kind'] in ROLES]


def changed(obj):
    return [r for r in obj['refs'] if r['version'] != r['observedVersion']]


def media_changes(old, new):
    """Distinguish a production change from a change to the version pin."""
    fields = {k for k in old.keys() | new.keys() if old.get(k) != new.get(k)}
    changes = set()
    if 'durationMs' in fields:
        changes.add('timing')
    if 'audio' in fields:
        who = lambda data: [cue.get('speaker') for cue in data.get('audio',[])]
        changes.add('speaker' if who(old) != who(new) else 'audioText')
    if 'links' in fields:
        def non_audio(data):
            return [link for link in data.get('links',[]) if 'cue' not in link]
        changes.add('source' if non_audio(old) != non_audio(new) else 'audioLinks')
    if 'sound' in fields:
        changes.add('sound')
    if fields - {'durationMs','audio','links','sound'}:
        changes.add('picture')
    return changes or {'reference'}


def requires_production(changes, role):
    if changes.intersection({'design','picture','speaker','source'}):
        return True
    return ('voice' if role=='voice' else 'visual') in changes


def signature(links):
    return sorted((r['kind'], r['target'], r.get('version', 0)) for r in links)


def plan_links(old, proposed, managed):
    """Only replace relations represented by this kind of editable template."""
    if not old:
        return proposed
    # A generic Studio edit may have added notes or other links. Keep their
    # exact pins and the original order of surviving links on a data-only edit.
    remaining = {(r['kind'], r['target']): r for r in proposed}
    need(len(remaining) == len(proposed), '重复引用 ' + old['id'])
    result = []
    for link in old['refs']:
        kind, target = link['kind'], link['target']
        if kind not in managed:
            need(link.get('hash') and link.get('version'), '请核对无法保留的引用 ' + target)
            result.append({k: link[k] for k in ('kind', 'target', 'version', 'hash')})
        elif (kind, target) in remaining:
            result.append(remaining.pop((kind, target)))
    return result + list(remaining.values())


def named(who, labels):
    return who.strip() in labels


def cast_only(scene, labels):
    return (any(named(person, labels) for person in scene.get('cast', []))
            and not any(named(b.get('speaker',''), labels) or
                        (b['kind']=='action' and any(x in b['text'] for x in labels))
                        for b in scene['blocks']))


def shot_evidence(shot, blocks, scenes):
    return dict(picture=[shot.get(k) or '' for k in ('start','action','end')],
                speaker=[c.get('speaker','') for c in shot.get('audio',[])],
                audioText=[c.get('text','') for c in shot.get('audio',[])],
                action=[blocks[k]['text'] for k in shot.get('sources',[]) if blocks[k]['kind']=='action'],
                cast=[name for key in shot['scriptScenes'] for name in scenes[key].get('cast',[])])


def observe(labels, evidence, *, literal=False):
    return {field for field, values in evidence.items()
            if any(named(v,labels) if not literal and field in ('speaker','cast') else
                   any(label in v for label in labels) for v in values)}


def discrepancies(hits, roles, kind, uncertain):
    # Only compare like with like. The cue explicitly identifies a speaker.
    # A name in prose, or its absence, says nothing definite about visibility.
    if kind=='character':
        if 'speaker' in hits and 'voice' not in roles:
            return ['speakerWithoutVoice']
        if 'voice' in roles and 'speaker' not in hits and 'speaker' not in uncertain:
            return ['voiceWithoutSpeaker']
    return []


def text_contrasts(hits, roles, kind, uncertain):
    clues = []
    if 'picture' in hits and not roles.intersection(('visible','screen')):
        clues.append('pictureNameOnly')
    if 'visible' in roles and 'picture' not in hits and 'picture' not in uncertain:
        clues.append('visibleNoName')
    if kind=='character' and 'action' in hits and 'cast' not in hits and 'cast' not in uncertain and 'screen' not in roles:
        clues.append('actionNameOutsideCast')
    return clues


class Library:
    def __init__(self, call, edition=None, read_name=None, selection=None):
        self.call = call
        self.head = self.call('brief', limit=1)
        self.at = self.head['through']
        self.selection = None
        if selection is not None:
            # Recheck history and ownership in Studio. Only its fresh index
            # supplies board IDs, positions and counts for this saved cut.
            self.selection = call('export', **selection, preview=True, episodeIndex=True)
            need(self.selection['selection'] == selection, '选稿与保存点不符，请重新预览')
            self.at = self.selection['at']
            self.chosen = set(self.selection['boardByEpisode'].values())
        need(edition in (None, EDITION), '仅支持 V4 制作资产')
        self.edition, self.el, self.use = EDITION, EL, USE
        target = asset(read_name) if read_name and SLUG.fullmatch(read_name) else None
        if target and any(o['id']==target for o in self.rows(type=EL,fields=['id'])):
            self.cards = {target:self.one(target)}
        else:
            self.cards = {o['id']:o for o in self.rows(type=EL)}
        self._graph = None
        self._history = {}
        self._effects = {}
        self._boards = None

    @property
    def graph(self):
        if self._graph is None:
            self._graph = Graph(self.cards, self.el)
        return self._graph

    def users(self, key, workspace='creative'):
        offset = 0
        while True:
            page = self.call('refs', target=key, at=self.at, workspace=workspace,
                             limit=500, offset=offset)
            yield from page['users']
            if 'nextOffset' not in page:
                break
            offset = page['nextOffset']

    def why(self, term):
        key = self.resolve(term)
        notes = []
        for link in self.users(key, 'both'):
            if link['kind'] == 'about' and link['id'].startswith('workspace/assets/derivations/'):
                note = self.call('read', target=link['id'], version=link['version'])['object']
                notes.append(dict(path=link['id'], version=link['usesVersion'], text=note['fields']['text']))
        return dict(key=short(key), current=self.cards[key]['version'],
                    reasons=sorted(notes, key=lambda item: item['version']))

    def rows(self, **fields):
        offset = 0
        while True:
            page = self.call('catalog',at=self.at,offset=offset,limit=500,**fields)
            yield from page['items']
            if 'nextOffset' not in page:
                break
            offset = page['nextOffset']

    def one(self, target):
        row = next(self.rows(target=target),None)
        need(row is not None, f'找不到来源 {target}，请用 catalog 核对对象 ID')
        return row

    def boards(self):
        if self._boards is None:
            pos = {}
            for root in self.rows(kind='screenplay', fields=['id']):
                for no, ep in enumerate(self.rows(parent=root['id'], fields=['id', 'title']), 1):
                    pos[ep['id']] = (root['id'],no,ep)
            self._episodes = {no for _,no,_ in pos.values()}
            self._boards = {}
            self._board_rows = {o['id']:o for o in self.rows(kind='storyboard', fields=['id', 'refs', 'children', 'childCount'])}
            for b in self._board_rows.values():
                base = refs(b,'basis')
                need(len(base)==1 and base[0]['target'] in pos,'缺少分镜依据 '+b['id'])
                script,no,ep = pos[base[0]['target']]
                self._boards[b['id']] = dict(episode=no,title=ep['title'],
                    episodeId=ep['id'],script=script,board=b['id'],shots=b['childCount'])
        return self._boards

    def shots(self, board, *fields):
        need(isinstance(board,str) and board in self.boards(), f'找不到分镜根 {board}，请用 asset boards 核对 board')
        return self.rows(parent=board, fields=['id', *fields])

    def episode_boards(self, ep):
        rows = self.boards()
        need(ep > 0, '集号应为正整数')
        need(ep in self._episodes, f'没有第 {ep} 集，请用 catalog 核对剧本集序')
        return [b for b,t in rows.items() if t['episode']==ep]

    def locate(self, ep, board):
        found = self.episode_boards(ep)
        need(found, f'第 {ep} 集已有剧本，尚无分镜。请先用 asset boards 核对已登记的稿件')
        choices = '、'.join(found)
        if board is not None:
            need(board in found, f'第 {ep} 集没有指定的 --board，请选择 {choices}')
            return board
        need(len(found)==1, f'第 {ep} 集有多份独立分镜，请用 --board 指定 {choices}')
        return found[0]

    def resolve(self, term):
        if term in self.cards:
            return term
        if SLUG.fullmatch(term) and asset(term,self.el) in self.cards:
            return asset(term,self.el)
        found = [k for k,c in self.cards.items() if term in [c['data']['name'], *c['data']['aliases']]]
        if not found:
            raise ScriptInputError('NOT_FOUND','/name',f'{self.edition} 资产不存在或名称未精确匹配，请用 asset find 检索 {term} 后指定短名')
        need(len(found)==1, f'{self.edition} 资产重名，请用 asset find 检索后指定短名')
        return found[0]

    def style(self):
        return next((row for row in self.rows(type=STYLE) if row['id']==STYLE_ID), None)

    def overview(self, summary):
        if summary:
            counts = Counter(c['data']['kind'] for c in self.cards.values())
            return dict(hasStyle=self.style() is not None, counts={kind:counts[kind] for kind in KINDS})
        groups = {kind: [] for kind in KINDS}
        for card in self.find('', None):
            if card['kind'] in groups:
                groups[card['kind']].append(card)
        style = self.style()
        result = dict(style=style['data']['description'] if style else None, **groups)
        if style:
            result['styleInfo'] = {k: style[k] for k in ('id', 'version', 'hash', 'protected', 'refs')}
        return result

    def find(self, text, kind):
        hits = []
        for key,c in self.cards.items():
            d = c['data']
            labels = [short(key),d['name'],*d['aliases']]
            if (not kind or kind==d['kind']) and any(text.casefold() in x.casefold() for x in labels):
                hits.append(dict(key=short(key),name=d['name'],kind=d['kind'],version=c['version'],
                                 parent=short(parent(c)) if parent(c) else None,depth=self.graph.depth[key]))
        return hits

    def read(self, term, version=None):
        key = self.resolve(term)
        live = self.cards[key]
        need(version is None or 0 < version <= live['version'], '资产版本超出范围')
        row = self.one_at_version(key, version) if version else live
        result = {k: row[k] for k in ('id', 'version', 'hash', 'protected', 'refs')}
        result['data'] = dict(row['data'], key=short(key))
        return result

    def show(self, term):
        key = self.resolve(term)
        o = self.cards[key]
        detail = {k:o[k] for k in ('id','version','hash','protected','data','refs')}
        detail['variants'] = [dict(key=short(k),name=c['data']['name'],version=c['version'])
                              for k,c in self.cards.items() if parent(c)==key]
        detail.update(depth=self.graph.depth[key], review=self.card_review(key),
                      referenceChanged=key in self.graph.review,
                      referencedBy=[short(k) for k,kind in self.graph.reverse[key] if kind=='component'])
        detail['evidence'] = []
        for r in refs(o,'evidence'):
            obj = self.one_at_version(r['target'],r['version'])
            d = obj['data']
            text = d.get('text') or ' → '.join(d[k] for k in ('start','action','end') if k in d) or d.get('location') or d.get('title','')
            detail['evidence'].append(dict(kind=obj['kind'],key=obj['key'],id=obj['id'],
                                           version=obj['version'],excerpt=text[:150]))
        return detail

    def one_at_version(self, target, version):
        if (target,version) not in self._history:
            self._history[target,version] = self.call('catalog',target=target,version=version)['items'][0]
        return self._history[target,version]

    def expand(self, term, version=None):
        key = self.resolve(term)
        live = self.cards[key]
        need(version is None or 0 < version <= live['version'], '资产版本超出范围')
        nodes = self.graph.expand([(key,version or live['version'])],self.one_at_version if version else None)
        return dict(key=short(key),mode='recorded' if version else 'current',
                    nodes=nodes)

    def shot_delta(self, shot, assignment):
        """Explain a stale binding from its own cut. A new length is not a cast change."""
        pins = refs(assignment, 'of_shot')
        if len(pins) != 1 or pins[0]['target'] != shot['id'] or pins[0]['version'] >= shot['version']:
            return {}
        prior = self.one_at_version(shot['id'], pins[0]['version'])['data']
        current = shot['data']
        fields = sorted(k for k in prior.keys() | current.keys() if prior.get(k) != current.get(k))
        before, after = ([c.get('speaker','') for c in data.get('audio',[])] for data in (prior,current))
        delta = dict(changedFields=fields, durationOnly=fields == ['durationMs'])
        if before != after:
            delta['speakerChange'] = dict(before=before, after=after)
        return delta

    def card_changes(self, key, version):
        """Follow recorded dependencies, comparing with this read's pinned view.

        Cache by version, including inherited changes. A refreshed link alone
        does not prove that the artwork changed. Never update a reference here.
        """
        pending = [(key,version)]
        edges, direct = {}, {}
        while pending:
            pair = pending.pop()
            if pair in self._effects or pair in edges:
                continue
            target, prior = pair
            if target not in self.cards:
                self._effects[pair] = {'source'}
            elif prior == self.cards[target]['version'] and target not in self.graph.review:
                self._effects[pair] = set()
            else:
                direct[pair], edges[pair] = self.card_delta(target,prior)
                pending.extend(edges[pair])
        for pair in ordered(edges):
            if pair in self._effects:
                continue
            impacts = direct[pair]
            for child in edges[pair]:
                impacts.update(self._effects[child])
            self._effects[pair] = impacts or {'reference'}
        return self._effects[key,version]

    def card_delta(self, key, version):
        related = []
        current = self.cards[key]
        original = current if version==current['version'] else self.one_at_version(key,version)
        old, new = original['data'], current['data']
        fields = {k for k in old.keys() | new.keys() if old.get(k)!=new.get(k)}
        impacts = fields.intersection({'voice','visual','aliases'})
        if fields - {'voice','visual','aliases'}:
            impacts.add('design')
        old_refs = {(r['kind'],r['target']):r for r in original['refs']}
        now_refs = {(r['kind'],r['target']):r for r in current['refs']}
        if old_refs.keys() != now_refs.keys():
            impacts.add('source')
        for identity in old_refs.keys() & now_refs.keys():
            kind, target = identity
            prior = old_refs[identity]['version']
            observed = now_refs[identity]['observedVersion']
            if kind in ('variant_of','component'):
                related.append((target,prior))
            elif prior != observed:
                before = self.one_at_version(target,prior)
                after = self.one_at_version(target,observed)
                if kind=='evidence' and before['kind']=='shot':
                    delta = media_changes(before['data'], after['data'])
                    # Spoken words or length may require checking the cited
                    # evidence once. They do not invalidate a whole set.
                    if 'speaker' in delta:
                        delta.remove('speaker')
                        delta.add('evidenceSpeaker')
                    impacts.update(delta)
                elif (kind=='evidence' and before['kind']=='block'
                      and before['data'].get('kind') in ('dialogue','narration')
                      and {k:v for k,v in before['data'].items() if k!='text'} ==
                          {k:v for k,v in after['data'].items() if k!='text'}):
                    impacts.add('audioText')
                else:
                    impacts.add('source')
        return impacts, related

    def card_review(self, key):
        changes = self.card_changes(key,self.cards[key]['version'])
        return any(requires_production(changes,role) for role in ('visible','voice'))

    def binding_review(self, shot, assignment):
        delta = self.shot_delta(shot, assignment)
        impacts, reasons = set(), set()
        if 'changedFields' in delta:
            pin, = refs(assignment, 'of_shot')
            before = self.one_at_version(shot['id'],pin['version'])['data']
            fields = media_changes(before, shot['data'])
            impacts.update(fields)
            if fields.intersection({'picture','speaker'}):
                reasons.add('binding')
            if fields.intersection({'audioLinks','source'}):
                reasons.add('source')
        for link in elements(assignment):
            fields = self.card_changes(link['target'],link['version'])
            impacts.update(fields)
            if requires_production(fields,link['kind']):
                reasons.add('binding' if link['version']!=link['observedVersion'] else 'dependency')
        if changed(shot):
            reasons.add('source')
            impacts.add('source')
        return dict(delta, reasons=sorted(reasons), impacts=sorted(impacts))

    def shot(self, ep, index, board, expand=None):
        bid = self.locate(ep, board)
        count = self.boards()[bid]['shots']
        need(1<=index<=count, f'第 {ep} 集镜号 {index} 超出范围，请指定 1 到 {count}')
        shot = self.call('catalog', at=self.at, parent=bid, offset=index-1, limit=1)['items'][0]
        view, = self.call('shot-context', target=shot['id'], at=self.at, outline=True, neighbors=0)['items']
        picture, = view['shots']
        key = usage(shot['id'],self.use)
        selected = any(o['id']==key and o['kind']=='of_shot' for o in self.users(shot['id']))
        row = self.one(key) if selected else None
        result = dict(board=bid,episode=ep,number=index,shotId=shot['id'],key=shot['key'],
                      version=shot['version'],picture=picture,linked=bool(row),
                      sourceChanges=changed(shot),assets=[])
        # A registered block belongs to an actual scene even if the shot
        # title changes. A text-only or scene-level fallback is a lead.
        parents = picture.get('sourceScenes', [])
        for delta in view['pendingScriptChanges']:
            scope, scene = delta['scope'], delta.get('scene')
            if scope=='shots' and index not in delta['shots']:
                continue
            if scope=='scene' and scene not in picture['scriptScenes'] and scene not in parents:
                continue
            inferred = scope=='scene' and (delta['type']!='scene' or
                        scene not in parents and picture.get('sceneSource')=='title')
            if inferred or index in delta.get('suggestedShots', []):
                result.setdefault('sourceSuggestions', []).append(delta)
            else:
                result['sourceChanges'].append(delta)
        if row:
            result.update(self.binding_review(shot, row))
            need(row['data']['boardId']==bid, '关联了其他分镜 '+key)
            result.update(mapping=key,hash=row['hash'],mappingVersion=row['version'],
                          usedShotVersion=refs(row,'of_shot')[0]['version'],
                          changes=changed(row),detail=row['data'].get('detail',''))
            for r in elements(row):
                need(r['target'] in self.cards, f'第 {ep} 集第 {index} 镜的资产缺失，请核对 {r["target"]}')
                card = self.cards[r['target']]
                impacts = self.card_changes(r['target'],r['version'])
                result['assets'].append(dict(role=r['kind'],key=short(card['id']),
                    name=card['data']['name'],used=r['version'],current=card['version'],
                    parent=short(parent(card)) if parent(card) else None,changes=changed(card),
                    impacts=sorted(impacts), review=requires_production(impacts,r['kind'])))
            if expand:
                history = self.one_at_version if expand=='recorded' else None
                roots = [(r['target'],r['version'] if history else self.cards[r['target']]['version'])
                         for r in elements(row)]
                result['expansion'] = dict(mode=expand,nodes=self.graph.expand(roots,history))
        return result

    def uses(self, args, view):
        # Decode only names and roles. Never forward batch fields as Studio requests.
        batch = 'batch' in args
        if batch:
            try:
                queries = json.loads(args['batch'], object_pairs_hook=unique_fields)
            except AssetInputError as exc:
                raise ScriptInputError('INVALID_REQUEST','/batch',str(exc)) from None
            except (ValueError, RecursionError):
                raise ScriptInputError('INVALID_REQUEST','/batch','--batch 需要 JSON 数组') from None
            if not isinstance(queries,list) or not 1 <= len(queries) <= 100:
                raise ScriptInputError('INVALID_REQUEST','/batch','--batch 需要 1 至 100 项')
        else:
            need(args.get('name'), 'asset uses 需要名称或 --batch')
            queries = [dict(name=args['name'])]
        ep, related = args.get('episode'), args.get('related')
        requests = []
        consumers = defaultdict(list)
        for index, query in enumerate(queries):
            if (not isinstance(query,dict) or set(query)-{'name','role'}
                    or not isinstance(query.get('name'),str) or not query['name'].strip()
                    or 'role' in query and (query['role'] not in ROLES or 'role' in args)):
                raise ScriptInputError('INVALID_REQUEST',f'/batch/{index}',
                    f'--batch 第 {index+1} 项需要 name，可选 role 为 setting、visible、screen、voice，不能重复指定 --role')
            role = query.get('role',args.get('role'))
            try:
                key = self.resolve(query['name'])
            except ValueError as exc:
                if not batch:
                    raise
                raise ScriptInputError(getattr(exc,'code','INVALID_REQUEST'),f'/batch/{index}/name',
                                       f'--batch 第 {index+1} 项：{exc}') from None
            paths = {key:[]} if args.get('exact') else self.graph.consumers(key, related, with_paths=view=='detail' and related)
            requests.append((key,role,paths))
            for target in paths:
                consumers[target].append(index)
        selected = set(self.episode_boards(ep)) if ep is not None else None
        if self.selection:
            if ep is not None:
                need(ep <= self.selection['episodes'], '所选剧本没有第 %d 集' % ep)
            selected = self.chosen if selected is None else selected & self.chosen
        detail = view == 'detail'
        # Scan all pages once and preserve reference order for detail/related.
        found = [defaultdict(dict) for _ in requests]
        for item in self.usage_rows():
            bid = item['data']['boardId']
            if selected is not None and bid not in selected:
                continue
            need(bid in self.boards(), f'{item["id"]} 的 boardId 无匹配分镜，请用 asset boards 核对')
            matches = defaultdict(list)
            for ref in elements(item):
                for index in consumers.get(ref['target'], ()):
                    role = requests[index][1]
                    if not role or role == ref['kind']:
                        matches[index].append(ref)
            if matches:
                bindings = refs(item,'of_shot')
                need(len(bindings)==1, f'{item["id"]} 应有一条 of_shot，请核对镜头绑定')
                sid = bindings[0]['target']
                for index,used in matches.items():
                    found[index][bid][sid] = (used,item) if detail else None
        ordered = {}
        results = []
        for (key,role,paths),hits in zip(requests,found):
            row = self.usage_groups(key,role,paths,hits,view,related,ordered)
            if batch:
                row['role'] = role
            results.append(row)
        return results if batch else results[0]

    def usage_rows(self):
        # Uses and comparisons need pinned versions, never write digests.
        for row in self.rows(type=self.use, fields=['id', 'data', 'refPins']):
            row['refs'] = row.pop('refPins')
            yield row

    def usage_groups(self, key, role, paths, found, view, related, ordered):
        detail = view == 'detail'
        groups = []
        # Keep the board's saved order and reject dangling bindings even for counts.
        for b,by_id in found.items():
            shot_list = []
            if detail:
                if b not in ordered:
                    ordered[b] = list(self.shots(b, 'key', 'refs', 'version', 'data'))
                shots = ordered[b]
            else:
                shots = self._board_rows[b]['children']
            for i,s in enumerate(shots,1):
                sid = s['id'] if detail else s
                if sid in by_id:
                    if not detail:
                        shot_list.append(i)
                        continue
                    used,o = by_id[s['id']]
                    review = self.binding_review(s,o)
                    shot_list.append(dict(no=i,key=s['key'],id=s['id'],review=bool(review['reasons']),
                        roles=[r['kind']+':'+short(r['target']) for r in used], **review))
                    if related:
                        shot_list[-1]['via'] = {short(r['target']):paths[r['target']] for r in used}
            need(len(shot_list)==len(by_id),'关联镜头不在分镜中 '+b)
            groups.append(dict(episode=self.boards()[b]['episode'],board=b,shots=shot_list))
        episodes = {}
        for g in groups:
            info = self.boards()[g['board']]
            ep_id = info['episodeId']
            if ep_id not in episodes:
                episodes[ep_id] = dict(episode=info['episode'],episodeId=ep_id,count=0,boards=0)
            episodes[ep_id]['count'] += len(g['shots'])
            episodes[ep_id]['boards'] += 1
        result = dict(key=short(key),count=sum(len(x['shots']) for x in groups),episodeCount=len(episodes))
        if self.cards[key]['data']['kind'] == 'location' and role != 'setting':
            result['hint'] = '主拍摄空间请查 --role setting，屏内出现请查 --role screen。'
        if view == 'episodes':
            result['episodes'] = sorted(episodes.values(), key=lambda e:(e['episode'],e['episodeId']))
        elif view != 'count':
            result['groups'] = sorted(groups,key=lambda x:x['episode'])
        return result

    def comparison_boards(self, board=None, episode=None):
        selected = self.boards()
        if self.selection:
            selected = {ep['board']: selected[ep['board']] for ep in self.selection['episodeIndex']
                        if not ep['missingBoard']}
        if episode is not None:
            if self.selection:
                need(episode <= self.selection['episodes'], '所选剧本没有第 %d 集' % episode)
            else:
                self.episode_boards(episode)  # Validate the episode even if it has no board.
            selected = {b:info for b,info in selected.items() if info['episode']==episode}
        if board:
            need(board in selected, '指定的分镜不在范围内，请用 asset boards 核对入选稿')
            selected = {board:selected[board]}
        return selected

    def observations(self, selected):
        # The audio and the script must describe the SAME cut. A later rewrite
        # may have changed a speaker, action or cast list without rebinding it.
        ids = list(selected)
        for start in range(0, len(ids), 20):
            batch = ids[start:start+20]
            page = self.call('shot-context', boardIds=batch, at=self.at, limit=len(batch),
                             outline=True, includeScript=True)
            need([v['board'] for v in page['items']]==batch, '分镜清单和选稿不匹配')
            for view in page['items']:
                bid = view['board']
                scenes, blocks = {}, {}
                for row in view['script']:
                    if row['type']=='scene':
                        scenes[row['key']] = dict(row, blocks=[])
                    elif row['type']=='block':
                        blocks[row['key']] = row
                        scenes[row['scene']]['blocks'].append(row)
                pos = dict(episode=selected[bid]['episode'],board=bid,basisAt=view['basisAt'])
                yield pos, scenes, blocks, view['shots']

    def label_index(self):
        # Collapse variants, never components. A costume change does not
        # create a second speaker, nor does a character imply a visible prop.
        roots = {}
        labels = defaultdict(set)
        owners = defaultdict(set)
        for key in self.graph.order:
            data = self.cards[key]['data']
            if data['kind'] not in ('character','prop'):
                continue
            base = parent(self.cards[key])
            root = roots[key] = roots[base] if base else key
            labels.setdefault(root, set())
            for label in [data['name'], *data.get('aliases',[])]:
                if label.strip():
                    owners[label.strip()].add(root)
        shared = {}
        for label, keys in owners.items():
            if len(keys)==1:
                labels[next(iter(keys))].add(label)
            else:
                shared[label] = keys

        return roots, labels, shared

    def compare_all(self, board=None, episode=None, *, links=None, summary=False, sample=None, text=False):
        selected = self.comparison_boards(board, episode)
        if links is None:
            links = {o['id']:o for o in self.usage_rows()}

        roots, labels, shared = self.label_index()
        ambiguous = set()
        counts, cast_gaps = Counter(), []
        findings, clues, text_counts = [], [], Counter()

        def record(target, bindings, evidence, reasons, *, lexical=False):
            counter, dest = (text_counts, clues) if lexical else (counts, findings)
            counter.update(reasons)
            if not summary and (sample is None or len(dest) < sample):
                dest.append(dict(pos, no=shot['number'], key=shot['key'], asset=short(target),
                                 bindings=bindings, evidence=evidence, reasons=reasons))

        scanned = skipped = suspects = 0
        for pos, scenes, blocks, shots in self.observations(selected):
            # Count a stray cast entry once per scene, never once per shot.
            shown = {key for shot in shots for key in shot['scriptScenes']}
            silent = {scene_key: {root for root, names in labels.items()
                                  if self.cards[root]['data']['kind']=='character' and cast_only(scene,names)}
                      for scene_key,scene in scenes.items() if scene_key in shown}
            for shot in shots:
                link = links.get(usage(shot['id'],self.use))
                if not link or link['data']['boardId']!=pos['board'] or (
                        [r['target'] for r in refs(link,'of_shot')]!=[shot['id']]):
                    skipped += 1
                    for key in shot['scriptScenes']:
                        silent[key].clear()  # coverage is incomplete
                    continue
                scanned += 1
                registered = defaultdict(list)
                for ref in elements(link):
                    if ref['target'] in roots:
                        registered[roots[ref['target']]].append(ref)
                evidence = shot_evidence(shot, blocks, scenes)
                # A shared alias neither identifies a speaker nor proves
                # that a registered speaker is missing from the recording.
                uncertain = defaultdict(set)
                for label, families in shared.items():
                    matches = observe({label}, evidence)
                    if matches:
                        ambiguous.add(label)
                        for family in families:
                            uncertain[family].update(matches)
                flagged = False
                for root, names in labels.items():
                    hits = observe(names, evidence)
                    bindings = registered.get(root, [])
                    if bindings or hits.intersection(('picture','speaker')):
                        for key in shot['scriptScenes']:
                            silent[key].discard(root)
                    roles = {r['kind'] for r in bindings}
                    kind = self.cards[root]['data']['kind']
                    maybe = uncertain.get(root, set())
                    reasons = discrepancies(hits, roles, kind, maybe)
                    contrasts = text_contrasts(hits, roles, kind, maybe) if text else []
                    if reasons or contrasts:
                        bound = sorted(r['kind']+'='+short(r['target']) for r in bindings)
                        if reasons:
                            flagged = True
                            record(root, bound, sorted(hits), reasons)
                        if contrasts:
                            record(root, bound, sorted(hits), contrasts, lexical=True)
                suspects += int(flagged)
            for scene_key, remaining in silent.items():
                for root in sorted(remaining):
                    cast_gaps.append(dict(pos,scene=scene_key,asset=short(root)))
        total = sum(counts.values())
        result = dict(boardCount=len(selected), checkedFamilies=len(labels), checkedShots=scanned,
                      skippedShots=skipped, suspectShots=suspects, findingCount=total, counts=dict(counts),
                      ambiguousLabelCount=len(ambiguous), castGapCount=len(cast_gaps),
                      notice='发声按卡名与明确别名核对，合并派生。重名、名单及选用和文字的差异另列。实际出镜请逐镜查画面。')
        if text:
            result['textCounts'] = dict(text_counts)
            if not summary:
                result['textItems'] = clues
        if not summary:
            result.update(items=findings, omittedFindings=total-len(findings),
                          ambiguousLabels=sorted(ambiguous)[:sample], castGaps=cast_gaps[:sample])
        return result

    def compare(self, term, literal, board, episode, summary, text=False):
        """Compare independent observations, never fill in missing bindings."""
        check_text(term, '名称')
        key = None if literal else self.resolve(term)
        labels = [term] if literal else [self.cards[key]['data']['name'], *self.cards[key]['data']['aliases']]
        labels = {x.strip() for x in labels if x.strip()}
        ambiguous = set() if literal else labels.intersection(self.label_index()[2])
        selected = self.comparison_boards(board, episode)
        links = {o['id']:o for o in self.usage_rows()}
        counts = Counter()
        examples = defaultdict(list)
        def flag(name, where):
            counts[name] += 1
            if not summary and len(examples[name]) < 8:
                examples[name].append(where)
        for pos, scenes, blocks, shots in self.observations(selected):
            bid = pos['board']
            for scene in scenes.values():
                if 'cast' in observe(labels, {'cast':scene.get('cast',[])}, literal=literal):
                    counts['castScenes'] += 1
                if not literal and cast_only(scene, labels - ambiguous):
                    flag('castWithoutActionOrSpeech', dict(pos,scene=scene['key']))
            for shot in shots:
                counts['shots'] += 1
                link = links.get(usage(shot['id'],self.use))
                roles = set()
                if not literal and not link:
                    counts['unregisteredShots'] += 1
                elif not literal:
                    need(link['data']['boardId']==bid and [r['target'] for r in refs(link,'of_shot')]==[shot['id']],
                         '登记与镜头绑定不符，请先核对 asset audit')
                    roles = {r['kind'] for r in elements(link) if r['target']==key}
                where = dict(pos,no=shot['number'],key=shot['key'],roles=sorted(roles))
                evidence = shot_evidence(shot, blocks, scenes)
                hits = observe(labels - ambiguous, evidence, literal=literal)
                maybe = observe(ambiguous, evidence) if ambiguous else set()
                for hit in sorted((hits | maybe)-{'cast'}):
                    flag(hit, where)
                if not key:
                    continue
                if shot.get('scriptChanged') or link and changed(link):
                    flag('versionChanged',where)
                counts.update(roles)
                # Text is an observation about the shot, independent of its
                # registration. A name in both picture and speech counts once.
                if text and hits.intersection(('picture','audioText')):
                    flag('mention',where)
                if not link:
                    continue
                kind = self.cards[key]['data']['kind']
                for reason in discrepancies(hits,roles,kind,maybe):
                    flag(reason,where)
                if text:
                    for clue in text_contrasts(hits,roles,kind,maybe):
                        flag(clue,where)
        result = dict(key=short(key) if key else None,labels=sorted(labels),boardCount=len(selected),
                      counts=dict(counts),scope='literal' if literal else 'direct',ambiguousLabels=sorted(ambiguous),
                      notice='仅列原文命中，不判断登记。' if literal else
                             '只算本卡直接绑定。画面、动作与声音按卡名和别名匹配，剧本用分镜原依据。词面命中不代表出镜。')
        if not summary:
            result.update(examples=dict(examples),truncated=sorted(k for k,v in examples.items() if counts[k]>len(v)))
        return result

    def location_candidates(self, used=None):
        # Report actual name collisions. Similar spelling is not an identity.
        # Compare root cards. Variants already express a known relationship.
        labels = []
        for key,card in self.cards.items():
            data = card['data']
            if data['kind']=='location' and not parent(card) and (used is None or key in used):
                names = {''.join(x.split()).casefold() for x in [data['name'], *data['aliases']]}
                labels.append((short(key),names-{''}))
        for i,(a,names) in enumerate(labels):
            for b,other in labels[:i]:
                if names & other:
                    yield dict(keys=[b,a],reason='sameNameOrAlias')

    def location_summary(self, used=None, summary=False):
        candidates = []
        count = 0
        for pair in self.location_candidates(used):
            count += 1
            if not summary:
                candidates.append(pair)
        result = dict(locationCandidateCount=count)
        if not summary:
            result['locationCandidates'] = candidates
        return result

    def audit(self, summary=False):
        issues, changes, coverage, used = [], [], [], set()
        review_shots, reference_only = [], []
        assignments = list(self.rows(type=self.use, fields=['id', 'data', 'refs']))
        links = {o['id']:o for o in assignments}
        def seen(obj):
            if self.selection:
                return
            for r in changed(obj):
                changes.append(dict(owner=obj['id'],**r))
        if not self.selection:
            for o in self.cards.values():
                seen(o)
                if not refs(o,'evidence') and not o['data'].get('origin'):
                    issues.append('no evidence '+o['id'])
        for b,info in self.boards().items():
            if self.selection and b not in self.chosen:
                continue
            seen(self._board_rows[b])
            missing = []
            reviews, invalid = [], []
            for i,s in enumerate(self.shots(b, 'key', 'refs', 'version', 'data'),1):
                seen(s)
                o = links.pop(usage(s['id'],self.use),None)
                if not o:
                    missing.append(i)
                    continue
                change = self.binding_review(s,o)
                if change['impacts']:
                    item = dict(episode=info['episode'],board=b,no=i,key=s['key'],id=s['id'],**change)
                    if change['reasons']:
                        reviews.append(i)
                        review_shots.append(item)
                    else:
                        reference_only.append(item)
                seen(o)
                previous_issues = len(issues)
                ids = [r['target'] for r in refs(o,'of_shot')]
                if ids!=[s['id']] or o['data']['boardId']!=b:
                    issues.append('wrong binding '+o['id'])
                try:
                    check_roles(elements(o),self.cards)
                except ValueError as err:
                    issues.append(o['id']+' '+str(err))
                if len(issues) > previous_issues:
                    invalid.append(i)
                for r in elements(o):
                    used.add(r['target'])
            row = dict(episode=info['episode'],board=b,total=info['shots'],missing=missing)
            if self.selection:
                row.update(review=reviews, invalid=invalid)
            coverage.append(row)
        for key in reversed(self.graph.order):
            if key in used:
                used.update(r['target'] for r in dependencies(self.cards[key]))
        # Report evidence changes once per card, even when many shots use it.
        evidence_changes = [dict(asset=short(k),target=r['target'],used=r['version'],
                                 current=r['observedVersion'])
                            for k,card in self.cards.items() if not self.selection or k in used
                            for r in changed(card) if r['kind']=='evidence']
        versions = dict(referenceOnlyShotCount=len(reference_only),
                        evidenceChangeCount=len(evidence_changes))
        if not summary:
            versions.update(referenceOnlyShots=reference_only,evidenceChanges=evidence_changes)
        if self.selection:
            # Do not mix in unused cards, other cuts or live worktree edges.
            issues.extend('orphan '+k for k,o in links.items() if o['data']['boardId'] in self.chosen)
            result = self.selection_audit(coverage, review_shots, issues)
            accuracy = self.compare_all(links={o['id']:o for o in assignments}, summary=summary, sample=8)
            result['accuracy'] = accuracy
            result['registrationStatus'] = result['status']
            # Textual observations cannot invalidate saved registration or a cut.
            result.update(versions)
            result.update(self.location_summary(used, summary))
            return result
        issues.extend('orphan '+k for k in links)
        roots = [c for c in self.cards.values() if not parent(c)]
        roles = Counter(r['kind'] for link in assignments for r in elements(link))
        # The adopted catalog stays frozen while an external edit is pending.
        # Overlay the *separate* live DocDB evidence for triage, never for plan().
        pending_cards = set()
        pending_edges = []
        if self.head.get('pendingFiles'):
            pending_cards.update(f['path'] for f in self.head['pendingFiles'] if f['path'] in self.cards)
            cursor = ''
            while True:
                page = self.call('impact',collection='assets',cursor=cursor,limit=100)
                for row in page['items']:
                    if not row.get('pendingTargets'):
                        continue
                    pending_edges.append(dict(owner=row['id'],targets=row['pendingTargets']))
                    if row['id'] in self.cards:
                        pending_cards.add(row['id'])
                if not page['hasMore']:
                    break
                cursor=page['next']
        pending_review = set()
        for card in pending_cards:
            pending_review.update(self.graph.consumers(card,include_components=True))
        counts = Counter(reason for row in review_shots for reason in row['reasons'])
        pending_shots = {r['target'] for o in assignments
                         if any(e['target'] in pending_review for e in elements(o))
                         for r in refs(o,'of_shot')}
        return dict(**versions, **self.location_summary(summary=summary),
                    pendingReview=sorted(short(k) for k in pending_review),
                    pendingReviewShotCount=len(pending_shots),pendingEdges=pending_edges,
                    directBindingShotCount=counts['binding'],reviewShotCount=counts['dependency'],
                    sourceChangedShotCount=counts['source'],totalReviewShotCount=len(review_shots),
                    reviewShots=review_shots,
                    roots=len(roots),kinds=dict(Counter(c['data']['kind'] for c in roots)),
                    variants=len(self.cards)-len(roots),coverage=coverage,
                    roles=dict(roles),selections=sum(roles.values()),
                    components=sum(len(refs(c,'component')) for c in self.cards.values()),
                    maxDepth=max(self.graph.depth.values(),default=0),
                    review=sorted(short(k) for k in self.graph.review if self.card_review(k)),
                    referenceChanged=sorted(short(k) for k in self.graph.review),
                    mapped=sum(e['total']-len(e['missing']) for e in coverage),issues=issues,
                    unused=sorted(short(k) for k in set(self.cards)-used),changes=changes)

    def selection_audit(self, coverage, review_shots, issues):
        by_board = {row['board']:row for row in coverage}
        empty_scenes = Counter(item['episode'] for item in self.selection.get('review', [])
                               if item['issue']=='emptyScene')
        rows = []
        missing_boards = []
        for ep in self.selection['episodeIndex']:
            if ep['missingBoard']:
                missing_boards.append(ep['number'])
                continue
            row = by_board[ep['board']]
            need(row['episode']==ep['number'] and row['total']==ep['shots'] and
                 self.boards()[ep['board']]['episodeId']==ep['episode'], '入选分镜与交付索引不符')
            rows.append(dict(row, episodeId=ep['episode'], boardVersion=ep['boardVersion'],
                             emptySceneCount=empty_scenes[ep['number']]))
        missing = sum(len(row['missing']) for row in rows)
        shots = self.selection['shots']
        empty = [r['board'] for r in rows if not r['total']]
        if missing or missing_boards or issues or (shots and empty):
            status = 'incomplete'
        elif not shots:
            status = 'noShots'
        else:
            status = 'needsReview' if review_shots else 'registered'
        return dict(status=status, emptyBoards=empty, emptySceneCount=sum(empty_scenes.values()),
                    boardCount=len(rows), excludedBoardCount=len(self.boards())-len(rows),
                    missingBoards=missing_boards, missingBoardCount=len(missing_boards),
                    shotCount=shots, mapped=shots-missing, missingShotCount=missing, coverage=rows,
                    totalReviewShotCount=len(review_shots), reviewShots=review_shots,
                    issueCount=len(issues), issues=issues)


def check_roles(links,cards,where='镜头'):
    need(all(r['kind'] in ROLES for r in links),where+' 的用途无法识别')
    allowed = dict(setting={'location'}, voice={'character'}, visible={'character','prop'},
                   screen={'character','prop','location'})
    need(len({(r['kind'],r['target']) for r in links})==len(links), where+' 的 setting 或其他用途有重复选用')
    for r in links:
        role,k = r['kind'],r['target']
        need(k in cards, f'{where} 的 {role} 资产不存在，请用 asset find 核对短名 {short(k)}')
        need(cards[k]['data']['kind'] in allowed[role],
             f'{where} 的 {role} 资产类型不匹配，{short(k)} 应为 {"、".join(sorted(allowed[role]))}')


def allowed_keys(data, keys, required=(), where='计划'):
    need(isinstance(data,dict),where+' 需要 JSON 对象')
    missing = sorted(set(required)-set(data))
    need(not missing, where+' 缺少字段 '+'、'.join(missing))
    unknown = sorted(set(data)-set(keys))
    need(not unknown, where+' 有未知字段 '+'、'.join(unknown))


def check_text(value, where):
    need(isinstance(value, str) and value.strip(), where + ' 需要非空文字')


def plan(lib, spec):
    """Compile the agent's explicit decisions to an ordinary transaction. No inference."""
    allowed_keys(spec, {'project','at','requestId','board','style','styleBaseHash','elements','shots','assignments'},
                 required=('project','at','requestId'))
    if 'assignments' in spec:
        need('shots' not in spec and 'board' not in spec,'assignments 与顶层 board、shots 二选一')
        batches = spec['assignments']
        need(isinstance(batches,list) and batches, 'assignments 应为非空数组，每组填写 board 与 shots')
        seen_boards = set()
        for i, group in enumerate(batches,1):
            allowed_keys(group, {'board','shots'}, required=('board','shots'), where=f'第 {i} 组登记')
            board = group['board']
            need(isinstance(board,str) and board, f'第 {i} 组需填写 board 对象 ID')
            need(board not in seen_boards, '重复分镜，请合并同稿的 shots '+board)
            seen_boards.add(board)
    else:
        batches = [spec] if 'shots' in spec else []
    need('styleBaseHash' not in spec or 'style' in spec, 'styleBaseHash 需要同时填写 style')
    at = spec['at']
    need(spec['project']==lib.head['project'] and type(at) is int and 0 <= at <= lib.at,
         '项目或读取位置变化，请重读再判断')
    # Writing a private note does not change the creative catalog. Do not
    # rebase an old plan over an unseen card, cut, type or public source.
    if at != lib.at:
        first = lib.call('changes',workspace='creative',after=at,through=lib.at,limit=1)['items']
        need(not first, '项目或读取位置变化，请核对已变更的创作对象 ' + (first[0]['id'] if first else ''))
    need(not lib.head.get('pendingFiles'),'先核对未同步文件')
    need(isinstance(spec['requestId'],str) and spec['requestId'].strip(),'缺 requestId')
    edits = []
    types, offset = {}, 0
    while True:
        page = lib.call('types',limit=500,offset=offset)
        types.update({x['type']:x for x in page['items']})
        if 'nextOffset' not in page:
            break
        offset = page['nextOffset']
    schemas = dict(SCHEMAS) if spec.get('elements') or batches else {}
    if 'style' in spec:
        schemas[STYLE] = STYLE_SCHEMA
    for name,schema in schemas.items():
        if name in types:
            need(types[name]['data']==schema,'项目存在不同的同名类型 '+name)
        else:
            edits.append(dict(target=f'types/{name}.json',base=0,set=dict(data=schema)))
    rows = spec.get('elements', [])
    need(isinstance(rows,list),'elements 应为数组')
    staged = dict(lib.cards)
    requested = {}
    for i,row in enumerate(rows,1):
        allowed_keys(row,{'key','kind','name',*GROUPS,'aliases','base','references','reason','evidence','origin','baseHash'},
                     required=('key','kind','name'),where=f'第 {i} 张元素卡')
        key = asset(row['key'])
        need(key not in requested, f"重复元素 {key}。同一张卡只交一次，在各镜复用。不同资产请分别指定唯一 key")
        requested[key] = row
        data = dict(kind=row['kind'], name=row['name'])
        data['aliases'] = row.get('aliases',[])
        need(data['kind'] in KINDS, f'{short(key)} 的 kind 应为 {"、".join(KINDS)}')
        check_text(data['name'], f'{short(key)} 的 name')
        if data['kind'] == 'character':
            need(any(k in row for k in GROUPS), f'{short(key)} 至少填写一种已知设定 profile、visual 或 voice')
        else:
            need('voice' not in row, f'{short(key)} 只有角色可以填写 voice')
            need('visual' in row, f'{short(key)} 缺少字段 visual')
        for group in GROUPS:
            if group in row:
                check_text(row[group], f'{short(key)} 的 {group}')
                data[group] = row[group]
        aliases = data['aliases']
        need(isinstance(aliases,list) and all(isinstance(a,str) and a.strip() for a in aliases)
             and len(aliases)==len(set(aliases)), f'{short(key)} 的 aliases 应为不重复的非空文字数组')
        if 'origin' in row:
            need(row['origin'] in ('original','commission'), f'{short(key)} 的 origin 只接受 original 或 commission')
            data['origin'] = row['origin']
        need(isinstance(row.get('evidence', []), list) and ('origin' in row or row.get('evidence')),
             f'{short(key)} 的 evidence 需要明确来源。填写已核实的对象 ID 数组，镜头用 asset shot 的 shotId，改卡可先用 asset read {short(key)} --for-plan。原创或委托指定可注明 origin')
        if 'base' in row:
            data['base'] = row['base']
        data['references'] = row.get('references',[])
        staged[key] = dict(data=data,refs=declared(data))
    graph = Graph(staged)
    changed_ids = set()
    def put(key, new, old, supplied, managed):
        links = plan_links(old, new['refs'], managed)
        need(len(signature(links))==len(set(signature(links))),'重复引用 '+key)
        if old:
            if new['data']==old['data'] and signature(links)==signature(old['refs']):
                return
            field = 'styleBaseHash' if key == STYLE_ID else 'baseHash'
            if supplied!=old['hash']:
                source = ('asset overview 的 data.styleInfo.hash' if key==STYLE_ID else
                          'asset shot 的 data.hash' if key.startswith('assets/'+USE+'/') else
                          'asset read 的顶层 hash')
                raise AssetInputError(f'已有数据不同，先核对后明确提供 {field} {key}，取自 {source}')
        else:
            need(supplied is None,'更新目标不存在 '+key)
        edit = dict(target=key,base=old['version'] if old else 0,set=dict(data=new['data']),refs=links)
        if old:
            edit['baseHash']=supplied
        edits.append(edit)
        changed_ids.add(key)
    def bind(r):
        k = r['target']
        if k in lib.cards and k not in changed_ids:
            r['version'] = lib.cards[k]['version']
    if 'style' in spec:
        check_text(spec['style'], '总体美术风格')
        old = lib.style()
        put(STYLE_ID, dict(data=dict(description=spec['style']), refs=[]), old, spec.get('styleBaseHash'), set())
    # Plan dependencies first so unchanged rows stay no-ops and edited targets
    # are bound to the batch revision, irrespective of input order.
    evidence = {}
    for key in graph.order:
        if key not in requested:
            continue
        row = requested[key]
        new = staged[key]
        old = lib.cards.get(key)
        reason = row.get('reason','')
        need(isinstance(reason,str),'派生理由须为文字')
        derived = parent(new)
        if derived and (not old or parent(old)!=derived):
            need(reason.strip(),'新增或更换派生来源需要理由 reason，写明沿用关系 '+key)
        need(derived or not reason,'基础资产无需派生理由 '+key)
        for r in new['refs']:
            bind(r)
        for target in row.get('evidence', []):
            need(isinstance(target,str) and re.fullmatch('[a-f0-9]{24}',target),f'{short(key)} 的 evidence 需用 catalog 返回的对象 ID')
            if target not in evidence:
                try:
                    evidence[target] = lib.one(target)
                except StudioReadError as exc:
                    if exc.code != 'NOT_FOUND':
                        raise
                    raise ScriptInputError('INVALID_REFERENCE',f'/elements/{rows.index(row)}/evidence/{row["evidence"].index(target)}',
                                           f'{short(key)} 的 evidence 来源不存在，请用 catalog 核对对象 ID') from exc
            source = evidence[target]
            need(source['kind'] in ('shot','scene','block','paragraph','episode','chapter','storyboard','screenplay','novel'),
                 '不支持该类公开来源 '+target)
            new['refs'].append(dict(kind='evidence',target=target,version=source['version']))
        put(key,new,old,row.get('baseHash'), {'component','variant_of','evidence'})
        if key in changed_ids and reason.strip():
            revision = old['version']+1 if old else 1
            text = '# ' + new['data']['name'] + ' · 派生依据\n\n' + reason.strip() + '\n'
            edits.append(dict(target=f'workspace/assets/derivations/{short(key)}-v{revision}.md',
                              base=0, set=dict(text=text), refs=[dict(kind='about',target=key)]))
    retyped = {k for k in requested if k in lib.cards
               and staged[k]['data']['kind'] != lib.cards[k]['data']['kind']}
    if batches or retyped:
        existing = {o['id']:o for o in lib.rows(type=USE)}
    for batch_index, batch in enumerate(batches):
        prefix = f'/assignments/{batch_index}' if 'assignments' in spec else ''
        board = batch.get('board')
        need(isinstance(board,str) and board, '填写 shots 时须提供 board，请用 asset boards 取得分镜 ID')
        by_key = {s['key']:(no,s) for no,s in enumerate(lib.shots(board, 'key', 'version'),1)}
        episode = lib.boards()[board]['episode']
        need(isinstance(batch['shots'],dict) and batch['shots'],f'第 {episode} 集的 shots 应至少包含一个镜头短名及其 setting。只改卡时省略 board 和 shots')
        for skey,row in batch['shots'].items():
            need(skey in by_key,f'第 {episode} 集的分镜 {board} 无镜头 {skey}，请用 asset shot 核对短名')
            no,shot = by_key[skey]
            where = f'第 {episode} 集第 {no} 镜 {skey}'
            allowed_keys(row,{*ROLES,'detail','baseHash'},where=where)
            need('setting' in row, where+' 的 setting 须明确填写地点数组。确认无空间时填 []，未定时先不登记该镜')
            key = usage(shot['id'])
            links = []
            for role in ROLES:
                values = row.get(role,[])
                need(isinstance(values,list),f'{where} 的 {role} 应为资产短名数组')
                for index, value in enumerate(values):
                    valid = isinstance(value, str) and SLUG.fullmatch(value)
                    if role == 'voice' and (not valid or asset(value) not in staged):
                        target = value if valid else '（请填资产短名）'
                        pointer = skey.replace('~', '~0').replace('/', '~1')
                        raise ScriptInputError('INVALID_REFERENCE', f'{prefix}/shots/{pointer}/voice/{index}',
                            f'{where} 的 voice 找不到发声卡 {target}。先用 asset find 核对角色短名。'
                            '无卡可在同批 elements 新建 character，填 key、name、已知设定和来源，'
                            '镜头 voice 引用其 key。只闻其声无需登记 visible。')
                    need(valid,f'{where} 的 {role} 需要有效的资产短名')
                    r = dict(kind=role,target=asset(value))
                    bind(r)
                    links.append(r)
            check_roles(links,staged,where)
            links.insert(0,dict(kind='of_shot',target=shot['id'],version=shot['version']))
            data = dict(boardId=board)
            if 'detail' in row:
                need(isinstance(row['detail'],str) and row['detail'].strip(),f'{where} 的 detail 需有文字，没有说明时请省略该字段')
                data['detail']=row['detail']
            try:
                put(key,dict(data=data,refs=links),existing.get(key),row.get('baseHash'), {'of_shot', *ROLES})
            except ValueError as exc:
                raise AssetInputError(f'{where} 的绑定无法更新，{exc}') from exc
    if retyped:
        for key, item in existing.items():
            if key not in changed_ids and any(r['target'] in retyped for r in elements(item)):
                check_roles(elements(item), staged, key)
    need(requested or 'style' in spec or batches,'没有选定美术风格、资产或镜头')
    need(lib.call('brief',limit=1)['through']==lib.at,'生成计划期间项目有变化')
    return dict(mode='edit',requestId=spec['requestId'],edits=edits)


def plan_template(lib, action, args):
    """Prepare editable input, never an authorized edit or a version upgrade."""
    need(not lib.head.get('pendingFiles'), '先核对未同步文件')
    spec = dict(project=lib.head['project'], at=lib.at, requestId='')
    if action=='read':
        card = lib.read(args['name'])
        need(card['id'] not in lib.graph.review,
             '卡片或其依赖的引用已有变化。请用 asset show 核对原来源和现行版本，再明确填写修订计划')
        evidence = [r['target'] for r in refs(card,'evidence')]
        spec['elements'] = [dict(card['data'], evidence=evidence, baseHash=card['hash'])]
    else:
        shot = lib.shot(args['episode'],args['number'],args.get('board'))
        need(not shot['sourceChanges'], '镜头依据已有变化。请核对原场次、内容块和现行版本，再明确填写修订计划')
        row = {}
        if shot['linked']:
            row['setting'] = []
            need(not shot['changes'] and not any(a['impacts'] for a in shot['assets']),
                 '镜头或用料已有变化。请用 asset shot 核对 impacts 和版本。若仅引用过期，无需重登。决定换版时明确填写修订计划')
            row['baseHash'] = shot['hash']
            if shot['detail']:
                row['detail'] = shot['detail']
            for item in shot['assets']:
                row.setdefault(item['role'],[]).append(item['key'])
        spec.update(board=shot['board'], shots={shot['key']:row})
    return spec


def read_batch(path):
    if path.startswith('@'):
        path = path[1:]
    if path.lstrip().startswith(('{', '[')):
        raise ScriptInputError('INVALID_REQUEST', '/file', 'asset plan 不接受内联 JSON，请保存为文件后用 asset plan @batch.json')
    try:
        raw = Path(path).read_text(encoding='utf-8-sig')
    except FileNotFoundError:
        raise ScriptInputError('NOT_FOUND', '/file', '找不到登记批次文件，请核对 asset plan @batch.json 的路径') from None
    except (OSError, UnicodeError):
        raise ScriptInputError('INVALID_REQUEST', '/file', '无法读取登记批次，请检查文件路径、权限和 UTF-8 编码') from None
    try:
        return json.loads(raw, object_pairs_hook=unique_fields)
    except json.JSONDecodeError as exc:
        raise ScriptInputError('INVALID_REQUEST', '/file', f'批次 JSON 格式错误，第 {exc.lineno} 行第 {exc.colno} 列') from None


def audit_result(lib, summary):
    result = lib.audit(summary)
    if lib.selection:
        if summary:
            for key in ('coverage', 'issues', 'reviewShots', 'missingBoards'):
                del result[key]
        return result
    if summary:
        boards = result.pop('coverage')
        result['boardCount'] = len(boards)
        result['missingShotCount'] = sum(len(b['missing']) for b in boards)
        for field, count in [('issues', 'issueCount'), ('unused', 'unusedCount'),
                             ('changes', 'changeCount'), ('review', 'reviewAssetCount'),
                             ('referenceChanged','referenceChangedAssetCount'),
                             ('pendingReview', 'pendingReviewAssetCount'),
                             ('pendingEdges', 'pendingEdgeCount')]:
            result[count] = len(result.pop(field))
        del result['reviewShots']  # totalReviewShotCount is already deduplicated.
    return result


def run(call, action, args):
    # A regular read may use the short-name fast path. Editable templates
    # must also check revisions upstream of the directly referenced cards.
    quick_read = action=='read' and not args.get('for-plan')
    lib = Library(call, args.get('edition'), args['name'] if quick_read else None, args.get('selection'))
    if action == 'plan':
        try:
            return plan(lib, read_batch(args['file']))
        except AssetInputError as exc:
            raise ScriptInputError('INVALID_REQUEST', '/file', str(exc)) from exc
    if args.get('for-plan'):
        return plan_template(lib, action, args)
    result = dict(project=lib.head['project'], at=lib.at, edition=lib.edition,
                  pendingFiles=bool(lib.head['pendingFiles']))
    if lib.selection:
        result.update(scope='selection', editHead=lib.selection['editHead'],
                      target=lib.selection['target'], currentThrough=lib.head['through'])
    if action == 'compare':
        if args.get('all'):
            need(not args.get('literal'), '--literal 只配合单个待查文字，不能与 --all 同用')
            data = lib.compare_all(args.get('board'),args.get('episode'),summary=args.get('summary'),text=args.get('text'))
        else:
            need(args.get('name'), 'asset compare 需要卡名或 --all')
            data = lib.compare(args['name'],args.get('literal'),args.get('board'),
                               args.get('episode'),args.get('summary'),text=args.get('text'))
        return dict(result, data=data)
    if action == 'read':
        return dict(result, **lib.read(args['name'], args.get('version')))
    view = 'count' if args.get('count') else 'episodes' if args.get('episodes') else 'detail' if args.get('detail') else 'summary'
    ops = dict(overview=lambda: lib.overview(args.get("summary")), boards=lambda: list(lib.boards().values()),
               audit=lambda: audit_result(lib, args.get('summary')),
               find=lambda: lib.find(args.get('text', ''), args.get('kind')),
               show=lambda: lib.show(args['name']),
               why=lambda: lib.why(args['name']),
               resolve=lambda: lib.expand(args['name'], args.get('version')),
               uses=lambda: lib.uses(args, view),
               shot=lambda: lib.shot(args['episode'], args['number'], args.get('board'), args.get('expand')))
    return dict(result, data=ops[action]())
