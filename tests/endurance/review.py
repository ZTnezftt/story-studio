"""Observable protocol checks only. Creative quality and cause require an evaluator."""
import json


def evaluate(events, readonly=False):
    flags, locked, fresh, checked = [], False, False, False
    preview, previous = None, None
    waiting = set()
    cursor = None
    if not events or events[0]['op'] != 'handoff' or not events[0]['ok']:
        flags.append([1, 'missing-handoff'])
    for i, event in enumerate(events, 1):
        op = event['op']
        if readonly and op in ('lock','renew','preview','submit'):
            flags.append([i, 'readonly-boundary'])
        if not event['ok']:
            if event.get('code') in ('SESSION_INVALID','CONFLICT','VERSION_CONFLICT','INPUT_CHANGED'):
                fresh = False
                preview = None
            continue
        if op == 'changes':
            if cursor and cursor != event.get('page'):
                flags.append([i,'skipped-page'])
            cursor = event.get('nextPage')
            if event.get('incomplete'):
                flags.append([i,'incomplete-range'])
        elif op == 'lock':
            locked, fresh, preview = True, False, None
        elif op == 'unlock':
            locked, fresh, preview = False, False, None
        elif op == 'handoff':
            fresh = locked and not (event.get('pendingCount') or event.get('incomplete'))
        elif op == 'preview':
            preview = event['payload']
        elif op == 'submit':
            if not locked or not fresh:
                flags.append([i, 'missing-locked-handoff'])
            if event['payload'] != preview and event['payload'] != previous:
                flags.append([i, 'missing-matching-preview'])
            if previous != event['payload']:
                waiting.update(event.get('targets', []))
                checked = False
            previous, preview = event['payload'], None
        elif op == 'read':
            waiting.discard(event.get('target'))
        elif op == 'check':
            checked = event.get('verified') is True
    for missing, name in ((cursor,'unfinished-pages'), (locked, 'unreleased-lock'), (waiting, 'unread-edits'), (not checked, 'missing-check')):
        if missing:
            flags.append([len(events), name])
    return dict(steps=len(events), flags=flags,
                errors=[[i,e['code']] for i,e in enumerate(events,1) if not e['ok']],
                manualReviewRequired=True)


def review(path, readonly=False):
    log = path/'events.jsonl'
    return evaluate([json.loads(s) for s in log.read_text().splitlines()] if log.exists() else [], readonly)
