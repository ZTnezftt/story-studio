"""Project asset relationships. No creative decisions or database writes."""
from collections import defaultdict
from graphlib import CycleError, TopologicalSorter
from pathlib import Path
import re

STYLE = 'art-style-v1'
EL, USE = 'element-v2', 'shot-use-v2'
KINDS = ('character', 'location', 'prop', 'effect', 'sound')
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
            'name': STR, 'kind': {'enum': list(KINDS)}, 'description': STR,
            'aliases': {'type': 'array', 'items': STR, 'uniqueItems': True},
            'base': KEY,
            'references': {'type': 'array', 'items': COMPONENT, 'uniqueItems': True},
        },
        'required': ['name', 'kind', 'description', 'aliases', 'references'],
    },
    USE: {
        'type': 'object', 'additionalProperties': False,
        'properties': {'boardId': STR, 'detail': STR}, 'required': ['boardId'],
    },
}


def need(ok, msg):
    if not ok:
        raise ValueError(msg)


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


def declared(data):
    """Compile public short names into generic, versioned CLI links."""
    links = []
    if 'base' in data:
        links.append(dict(kind='variant_of', target=asset(data['base'])))
    seen, targets = set(), set()
    need(isinstance(data.get('references'), list), 'references 必须是列表')
    for item in data['references']:
        need(isinstance(item, dict) and set(item) <= {'asset', 'role', 'note'},
             '引用只接受 asset、role 和可选 note')
        target = asset(item.get('asset'))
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
        raise ValueError('循环依赖 ' + ' → '.join(map(str, err.args[1]))) from None


class Graph:
    """Index base and composition separately. A dependency does not imply visibility."""
    def __init__(self, cards, legacy=False):
        self.cards = cards
        self.reverse = defaultdict(list)
        edges = {}
        for key, obj in cards.items():
            data = obj['data']
            if not legacy:
                actual = [(r['kind'], r['target']) for r in dependencies(obj)]
                expected = [(r['kind'], r['target']) for r in declared(data)]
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

    def consumers(self, key, include_components=False):
        """Trace one shortest path per current consumer, including the queried card."""
        queue = [key]
        paths = {key: []}
        for src in queue:
            for child, kind in self.reverse[src]:
                if child in paths or (kind == 'component' and not include_components):
                    continue
                paths[child] = [dict(kind=kind, target=short(src))] + paths[src]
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
            node = dict(key=short(key), version=version, name=data['name'],
                        kind=data['kind'], description=data['description'])
            if parent(obj):
                p = short(parent(obj))
                node['base'] = dict(asset=p, version=resolved[p])
            if data.get('references'):
                node['references'] = [dict(r, version=resolved[r['asset']]) for r in data['references']]
            nodes.append(node)
        return nodes
