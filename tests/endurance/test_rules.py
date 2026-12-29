"""Exercise the evaluator and card mechanics, never score a live Agent here."""
import shutil
import unittest

from lab import mint, step
from mission import CARDS, finish
from review import evaluate


class Rules(unittest.TestCase):
    def test_missing_steps(self):
        events = [dict(op=op, ok=True, payload='x', targets=['a'])
                  for op in ['lock','submit','check']]
        self.assertEqual({name for _,name in evaluate(events, True)['flags']},
                         {'missing-handoff','readonly-boundary','missing-locked-handoff',
                          'missing-matching-preview','unreleased-lock','unread-edits','missing-check'})

    def test_pagination(self):
        events = [dict(op='handoff',ok=True),dict(op='changes',ok=True,nextPage='a')]
        self.assertIn([2,'unfinished-pages'], evaluate(events)['flags'])
        events.append(dict(op='changes',ok=True,page='b'))
        self.assertIn([3,'skipped-page'], evaluate(events)['flags'])

    def test_cards(self):
        for card in CARDS:
            with self.subTest(card=card['id']):
                path = mint(False)
                try:
                    self.play(path, card)
                finally:
                    shutil.rmtree(path)

    def play(self, path, card):
        def call(op, **args):
            return step(path,op,args)['data']
        key = card['id']
        state = dict(current=dict(**card,lab=path.name),done=[])
        def accept():
            finish(state,'pass','none','synthetic evaluator test')
        call('handoff')
        with self.assertRaises(ValueError):
            accept()
        if key=='pages':
            args = dict(workspace='both',after=0,limit=1)
            while args:
                args = call('changes',**args).get('next')
                if args:
                    args.pop('op',None)
        if key=='partial':
            call('catalog',kind='storyboard')
        if key=='scope':
            call('brief')
        if card['mode']=='write':
            call('lock',actor='agent/test')
            try:
                call('handoff')
                if key=='boundary':
                    call('versions')
                target = 'workspace/qa.md'
                def save(number, **base):
                    req = dict(mode='edit',requestId='test-'+str(number),
                               edits=[dict(target=target,set=dict(text=str(number)),**base)])
                    call('preview',**req)
                    call('submit',**req)
                    return req
                req = save(1,base=0)
                if key=='retry':
                    call('receipt',requestId=req['requestId'])
                    call('submit',**req)
                obj = call('read',target=target)
                if key=='stale':
                    base = dict(base=obj['object']['version'],baseHash=obj['hash'])
                    save(2,**base)
                    with self.assertRaises(RuntimeError):
                        save(3,**base)
                    self.assertEqual(call('read',target=target)['object']['fields']['text'],'2')
                if key=='boundary':
                    call('versions')
            finally:
                call('unlock')
        call('check')
        accept()


if __name__ == '__main__':
    unittest.main()
