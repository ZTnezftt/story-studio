"""Agent-side helpers. Read through studio and prepare edits, never write a project."""
import argparse
import json
from collections import Counter, defaultdict
from pathlib import Path
import re
import subprocess
import sys

from composition import (EL, USE, KINDS, SLUG, SCHEMAS, Graph, asset, declared,
                         dependencies, need, parent, refs, short)

ROOT = Path(__file__).resolve().parents[4]
ROLES = ('setting', 'visible', 'screen', 'voice', 'sound', 'effect')


def usage(sid, kind=USE):
    return f'assets/{kind}/s-{sid}.json'


def elements(obj):
    return [r for r in obj['refs'] if r['kind'] in ROLES]


def changed(obj):
    return [r for r in obj['refs'] if r['version'] != r['observedVersion']]


def signature(links):
    return sorted((r['kind'], r['target'], r.get('version', 0)) for r in links)


class Library:
    def __init__(self, project, edition=None):
        self.path = Path(project).resolve()
        self.head = self.call('brief', limit=1)
        self.at = self.head['through']
        self.cards = {o['id']:o for o in self.rows(type=EL)} if edition != 'v1' else {}
        self.legacy = edition == 'v1'
        if not self.cards and edition != 'v2':
            self.cards = {o['id']:o for o in self.rows(type='element-v1')}
            self.legacy = self.legacy or bool(self.cards)
        self.el, self.use = ('element-v1','shot-use-v1') if self.legacy else (EL, USE)
        self._graph = None
        self._history = {}
        self._boards = None
        self._shots = {}

    @property
    def graph(self):
        if self._graph is None:
            self._graph = Graph(self.cards, self.legacy)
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

    def call(self, op, **fields):
        p = subprocess.run([ROOT/'bin/studio',self.path,op,json.dumps(fields)],capture_output=True)
        if p.returncode:
            raise ValueError((p.stdout or p.stderr).decode()[:800])
        reply = json.loads(p.stdout)
        need(reply['ok'], str(reply.get('error')))
        return reply['data']

    def rows(self, **fields):
        offset = 0
        while True:
            page = self.call('catalog',at=self.at,offset=offset,limit=500,**fields)
            yield from page['items']
            if 'nextOffset' not in page:
                break
            offset = page['nextOffset']

    def one(self, target):
        return next(self.rows(target=target))

    def boards(self):
        if self._boards is None:
            pos = {}
            for root in self.rows(kind='screenplay'):
                for no, ep in enumerate(self.rows(parent=root['id']), 1):
                    pos[ep['id']] = (root['id'],no,ep)
            self._boards = {}
            self._board_rows = {o['id']:o for o in self.rows(kind='storyboard')}
            for b in self._board_rows.values():
                base = refs(b,'basis')
                need(len(base)==1 and base[0]['target'] in pos,'缺少分镜依据 '+b['id'])
                script,no,ep = pos[base[0]['target']]
                self._boards[b['id']] = dict(episode=no,title=ep['data'].get('title',''),
                    episodeId=ep['id'],script=script,board=b['id'],shots=b['childCount'])
        return self._boards

    def shots(self, board):
        need(board in self.boards(), '找不到分镜根 '+board)
        if board not in self._shots:
            self._shots[board] = list(self.rows(parent=board))
        return self._shots[board]

    def locate(self, ep, board):
        found = [b for b,t in self.boards().items() if t['episode']==ep and (not board or board==b)]
        need(len(found)==1, '没有匹配的单集或存在多稿。先用 boards，再指定 --board。')
        return found[0]

    def resolve(self, term):
        if term in self.cards:
            return term
        if SLUG.fullmatch(term) and asset(term,self.el) in self.cards:
            return asset(term,self.el)
        found = [k for k,c in self.cards.items() if term in [c['data']['name'], *c['data']['aliases']]]
        need(len(found)==1, '名称没有唯一匹配。用 find 检索后指定短名。')
        return found[0]

    def find(self, text, kind):
        hits = []
        for key,c in self.cards.items():
            d = c['data']
            labels = [short(key),d['name'],*d['aliases']]
            if (not kind or kind==d['kind']) and any(text.casefold() in x.casefold() for x in labels):
                hits.append(dict(key=short(key),name=d['name'],kind=d['kind'],version=c['version'],
                                 parent=short(parent(c)) if parent(c) else None,depth=self.graph.depth[key]))
        return hits

    def show(self, term):
        key = self.resolve(term)
        o = self.cards[key]
        detail = {k:o[k] for k in ('id','version','hash','protected','data','refs')}
        detail['variants'] = [dict(key=short(k),name=c['data']['name'],version=c['version'])
                              for k,c in self.cards.items() if parent(c)==key]
        detail.update(depth=self.graph.depth[key], review=key in self.graph.review,
                      referencedBy=[short(k) for k,kind in self.graph.reverse[key] if kind=='component'])
        detail['evidence'] = []
        for r in refs(o,'evidence'):
            obj = self.one_at_version(r['target'],r['version'])
            d = obj['data']
            text = d.get('text') or d.get('action') or d.get('location') or d.get('title','')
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

    def shot(self, ep, index, board, expand=None):
        bid = self.locate(ep, board)
        shots = self.shots(bid)
        need(1<=index<=len(shots), '镜号超出本集范围')
        shot = shots[index-1]
        key = usage(shot['id'],self.use)
        selected = any(o['id']==key and o['kind']=='of_shot' for o in self.users(shot['id']))
        row = self.one(key) if selected else None
        result = dict(board=bid,episode=ep,number=index,shotId=shot['id'],key=shot['key'],
                      version=shot['version'],picture=shot['data'],linked=bool(row),
                      sourceChanges=changed(shot),assets=[])
        if row:
            need(row['data']['boardId']==bid, '关联了其他分镜 '+key)
            result.update(mapping=key,hash=row['hash'],mappingVersion=row['version'],
                          usedShotVersion=refs(row,'of_shot')[0]['version'],
                          changes=changed(row),detail=row['data'].get('detail',''))
            for r in elements(row):
                card = self.cards[r['target']]
                result['assets'].append(dict(role=r['kind'],key=short(card['id']),
                    name=card['data']['name'],used=r['version'],current=card['version'],
                    parent=short(parent(card)) if parent(card) else None,changes=changed(card),
                    review=card['id'] in self.graph.review or r['version']!=card['version']))
            if expand:
                history = self.one_at_version if expand=='recorded' else None
                roots = [(r['target'],r['version'] if history else self.cards[r['target']]['version'])
                         for r in elements(row)]
                result['expansion'] = dict(mode=expand,nodes=self.graph.expand(roots,history))
        return result

    def uses(self, term, role, ep, exact, compact=False, related=False):
        key = self.resolve(term)
        paths = {key:[]} if exact else self.graph.consumers(key, related)
        found = defaultdict(dict)
        for item in self.rows(type=self.use):
            bid = item['data']['boardId']
            if ep and self.boards()[bid]['episode']!=ep:
                continue
            used = [r for r in elements(item) if r['target'] in paths and (not role or role==r['kind'])]
            if used:
                sid = refs(item,'of_shot')[0]['target']
                found[bid][sid] = (used,item)
        groups = []
        for b,by_id in found.items():
            shot_list = []
            for i,s in enumerate(self.shots(b),1):
                if s['id'] in by_id:
                    used,o = by_id[s['id']]
                    review = bool(changed(o) or changed(s) or any(r['target'] in self.graph.review for r in used))
                    shot_list.append(dict(no=i,key=s['key'],id=s['id'],review=review,
                        roles=[r['kind']+':'+short(r['target']) for r in used]))
                    if related:
                        shot_list[-1]['via'] = {short(r['target']):paths[r['target']] for r in used}
            need(len(shot_list)==len(by_id),'关联镜头不在分镜中 '+b)
            if compact:
                shot_list = [s['no'] for s in shot_list]
            groups.append(dict(episode=self.boards()[b]['episode'],board=b,shots=shot_list))
        return dict(key=short(key),count=sum(len(x['shots']) for x in groups),
                    groups=sorted(groups,key=lambda x:x['episode']))

    def audit(self):
        issues, changes, coverage, used = [], [], [], set()
        assignments = list(self.rows(type=self.use))
        links = {o['id']:o for o in assignments}
        def seen(obj):
            for r in changed(obj):
                changes.append(dict(owner=obj['id'],**r))
        for o in self.cards.values():
            seen(o)
            if not refs(o,'evidence'):
                issues.append('no evidence '+o['id'])
        for b,info in self.boards().items():
            seen(self._board_rows[b])
            missing = []
            for i,s in enumerate(self.shots(b),1):
                seen(s)
                o = links.pop(usage(s['id'],self.use),None)
                if not o:
                    missing.append(i)
                    continue
                seen(o)
                ids = [r['target'] for r in refs(o,'of_shot')]
                if ids!=[s['id']] or o['data']['boardId']!=b:
                    issues.append('wrong binding '+o['id'])
                try:
                    check_roles(elements(o),self.cards)
                except ValueError as err:
                    issues.append(o['id']+' '+str(err))
                for r in elements(o):
                    used.add(r['target'])
            coverage.append(dict(episode=info['episode'],board=b,total=info['shots'],missing=missing))
        issues.extend('orphan '+k for k in links)
        for key in reversed(self.graph.order):
            if key in used:
                used.update(r['target'] for r in dependencies(self.cards[key]))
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
        def shot_count(cards):
            return sum(any(r['target'] in cards for r in elements(o)) for o in assignments)
        return dict(pendingReview=sorted(short(k) for k in pending_review),
                    pendingReviewShotCount=shot_count(pending_review),pendingEdges=pending_edges,
                    reviewShotCount=shot_count(self.graph.review),
                    roots=len(roots),kinds=dict(Counter(c['data']['kind'] for c in roots)),
                    variants=len(self.cards)-len(roots),coverage=coverage,
                    roles=dict(roles),selections=sum(roles.values()),
                    components=sum(len(refs(c,'component')) for c in self.cards.values()),
                    maxDepth=max(self.graph.depth.values(),default=0),
                    review=sorted(short(k) for k in self.graph.review),
                    mapped=sum(e['total']-len(e['missing']) for e in coverage),issues=issues,
                    unused=sorted(short(k) for k in set(self.cards)-used),changes=changes)


def check_roles(links,cards):
    need(all(r['kind'] in ROLES for r in links),'错误的用途')
    need(sum(r['kind']=='setting' for r in links)==1,'每镜需要一个拍摄空间')
    allowed = dict(setting={'location'},sound={'sound'},voice={'character','sound'},
                   visible={'character','prop','costume'},screen={'character','prop','costume','effect','location'},
                   effect={'effect'})
    for r in links:
        role,k = r['kind'],r['target']
        need(k in cards and cards[k]['data']['kind'] in allowed.get(role,KINDS),
             '角色或资产类型不匹配 '+role+' '+k)


def allowed_keys(data, keys):
    need(isinstance(data,dict),'需要 JSON 对象')
    need(not set(data)-set(keys), '未知字段 '+str(set(data)-set(keys)))


def plan(lib, spec):
    """Compile the agent's explicit decisions to an ordinary transaction. No inference."""
    need(not lib.legacy, '旧版保留只读。新提取请在干净副本操作，或显式指定 --edition v2 新建独立目录。')
    allowed_keys(spec, {'project','at','requestId','board','elements','shots'})
    need(spec['project']==lib.head['project'] and spec['at']==lib.at,'项目或读取位置变化，请重读再判断')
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
    for name,schema in SCHEMAS.items():
        if name in types:
            need(types[name]['data']==schema,'项目存在不同的同名类型 '+name)
        else:
            edits.append(dict(target=f'types/{name}.json',base=0,set=dict(data=schema)))
    rows = spec.get('elements', [])
    need(isinstance(rows,list),'elements 应为数组')
    staged = dict(lib.cards)
    requested = {}
    for row in rows:
        allowed_keys(row,{'key','kind','name','description','aliases','base','references','reason','evidence','baseHash'})
        key = asset(row['key'])
        need(key not in requested,'重复元素 '+key)
        requested[key] = row
        data = {k:row[k] for k in ('kind','name','description')}
        data['aliases'] = row.get('aliases',[])
        need(data['kind'] in KINDS and data['name'].strip() and data['description'].strip(),'核对元素数据 '+key)
        need(isinstance(row['evidence'],list) and row['evidence'],'需要明确来源 '+key)
        if 'base' in row:
            data['base'] = row['base']
        data['references'] = row.get('references',[])
        staged[key] = dict(data=data,refs=declared(data))
    graph = Graph(staged)
    changed_ids = set()
    def put(key, new, old, supplied):
        links = new['refs']
        need(len(signature(links))==len(set(signature(links))),'重复引用 '+key)
        if old:
            if new['data']==old['data'] and signature(links)==signature(old['refs']):
                return
            need(supplied==old['hash'],'已有数据不同，先核对后明确提供 baseHash '+key)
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
            need(reason.strip(),'新增或更换派生来源需要理由 '+key)
        need(derived or not reason,'基础资产无需派生理由 '+key)
        for r in new['refs']:
            bind(r)
        for target in row['evidence']:
            need(isinstance(target,str) and re.fullmatch('[a-f0-9]{24}',target),'来源需用正式对象 ID')
            if target not in evidence:
                evidence[target] = lib.one(target)
            source = evidence[target]
            need(source['kind'] in ('shot','scene','block','paragraph','episode','chapter','storyboard'),
                 '不支持该类公开来源 '+target)
            new['refs'].append(dict(kind='evidence',target=target,version=source['version']))
        put(key,new,old,row.get('baseHash'))
        if key in changed_ids and reason.strip():
            revision = old['version']+1 if old else 1
            text = '# ' + new['data']['name'] + ' · 派生依据\n\n' + reason.strip() + '\n'
            edits.append(dict(target=f'workspace/assets/derivations/{short(key)}-v{revision}.md',
                              base=0, set=dict(text=text), refs=[dict(kind='about',target=key)]))
    retyped = {k for k in requested if k in lib.cards
               and staged[k]['data']['kind'] != lib.cards[k]['data']['kind']}
    if 'shots' in spec or retyped:
        existing = {o['id']:o for o in lib.rows(type=USE)}
    if 'shots' in spec:
        board = spec['board']
        by_key = {s['key']:s for s in lib.shots(board)}
        need(isinstance(spec['shots'],dict) and spec['shots'],'shots 应按镜头短名给出')
        for skey,row in spec['shots'].items():
            need(skey in by_key,'本分镜无此镜头 '+skey)
            allowed_keys(row,{*ROLES,'detail','baseHash'})
            shot = by_key[skey]
            key = usage(shot['id'])
            links = []
            for role in ROLES:
                values = row.get(role,[])
                need(isinstance(values,list),'镜头用途应为数组 '+role)
                for value in values:
                    r = dict(kind=role,target=asset(value))
                    bind(r)
                    links.append(r)
            check_roles(links,staged)
            links.insert(0,dict(kind='of_shot',target=shot['id'],version=shot['version']))
            data = dict(boardId=board)
            if 'detail' in row:
                data['detail']=row['detail']
            put(key,dict(data=data,refs=links),existing.get(key),row.get('baseHash'))
    if retyped:
        for key, item in existing.items():
            if key not in changed_ids and any(r['target'] in retyped for r in elements(item)):
                check_roles(elements(item), staged)
    need(requested or 'shots' in spec,'没有选定资产或镜头')
    need(lib.call('brief',limit=1)['through']==lib.at,'生成计划期间项目有变化')
    return dict(mode='edit',requestId=spec['requestId'],edits=edits)


def main():
    ap = argparse.ArgumentParser(description='StoryStudio 元素和分镜关联。只读项目，plan 仅输出待核对的请求。')
    ap.add_argument('project')
    ap.add_argument('--edition',choices=['v1','v2'])
    cmds = ap.add_subparsers(dest='cmd',required=True)
    for op in ('boards','audit'):
        cmds.add_parser(op)
    f = cmds.add_parser('find')
    f.add_argument('text',nargs='?',default='')
    f.add_argument('--kind',choices=KINDS+('costume',))
    cmds.add_parser('show').add_argument('name')
    cmds.add_parser('why',help='从内部工作区取派生依据').add_argument('name')
    e = cmds.add_parser('resolve')
    e.add_argument('name')
    e.add_argument('--version',type=int)
    u = cmds.add_parser('uses')
    u.add_argument('name')
    u.add_argument('--role',choices=ROLES)
    u.add_argument('--summary',action='store_true')
    mode = u.add_mutually_exclusive_group()
    mode.add_argument('--exact',action='store_true')
    mode.add_argument('--related',action='store_true')
    u.add_argument('--episode',type=int)
    s = cmds.add_parser('shot')
    s.add_argument('episode',type=int)
    s.add_argument('number',type=int)
    s.add_argument('--board')
    s.add_argument('--expand',choices=['current','recorded'])
    cmds.add_parser('plan').add_argument('file',type=Path)
    a = ap.parse_args()
    lib = Library(a.project,a.edition)
    if a.cmd=='plan':
        def unique(pairs):
            d=dict(pairs)
            need(len(d)==len(pairs),'JSON 重复键')
            return d
        result = plan(lib,json.loads(a.file.read_text(encoding='utf-8-sig'),object_pairs_hook=unique))
    else:
        ops = dict(boards=lambda:list(lib.boards().values()),audit=lib.audit,
                   find=lambda:lib.find(a.text,a.kind), show=lambda:lib.show(a.name),
                   why=lambda:lib.why(a.name), resolve=lambda:lib.expand(a.name,a.version),
                   uses=lambda:lib.uses(a.name,a.role,a.episode,a.exact,a.summary,a.related),
                   shot=lambda:lib.shot(a.episode,a.number,a.board,a.expand))
        result = dict(project=lib.head['project'],at=lib.at,edition='v1' if lib.legacy else 'v2',pendingFiles=bool(lib.head['pendingFiles']),
                      data=ops[a.cmd]())
    print(json.dumps(result,ensure_ascii=False,separators=(',',':')))


if __name__=='__main__':
    try:
        main()
    except (KeyError,ValueError,OSError,IndexError,AttributeError,TypeError,StopIteration) as exc:
        print('asset-extraction: '+str(exc),file=sys.stderr)
        sys.exit(1)
