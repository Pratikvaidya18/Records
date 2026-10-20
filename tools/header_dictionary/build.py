#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Build backend/platform/ownerref/records_header_dictionary.v1.json from the source tables.

The source tables (source/*.txt) are hand-authored from public knowledge: statutory form
wording, government allowance names and common Indian payroll/HRMS column styles. Nothing is
read from client files. The output is reproducible: same sources, same bytes.

Source format (one concept per block):

    @ <concept_id> <records_target> <kind> [ambiguous=<target>,<target>...]
    hint: <s.2(y)/wage-code treatment hint; omit when not well established>
    basis: <public source or "common usage">
    note: <shown to the user, e.g. why a label is ambiguous>
    vars: NAME=a|b|c                (labels may use {NAME}; expanded as a product)
    <lang>[-<Script>] <HIGH|MEDIUM|LOW> [FLAGS]: label | label | ...

Flags expand each listed label once (never combined with one another; the mapper's
deterministic fallback covers combinations):
    X dotted acronym (HRA -> H.R.A.)         A "Allowance" spellings and short forms
    M amount suffixes (Amt, Amount)  D deduction suffixes (Deduction, Ded, Recovery)
    C employee-share forms (EE PF, PF Employee Share)
    E employer-share forms (ER PF, PF Employer Share); the bare label itself is not emitted
    Y day-count forms (No of X, Total X)      H hour forms (X Hrs, X Hours)
    P plural (+s)                             N number forms (X No, X Number)
    V variants only: the bare label is not emitted (it belongs to another concept)

Usage: python3 -I build.py [--check]
"""
import hashlib
import itertools
import json
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
OUT = ROOT / 'backend' / 'platform' / 'ownerref' / 'records_header_dictionary.v1.json'
KINDS = {'earning', 'deduction', 'attendance', 'identity', 'other'}
CONF = {'HIGH', 'MEDIUM', 'LOW'}
LANG_NAMES = {'en': 'English', 'hi': 'Hindi', 'mr': 'Marathi', 'gu': 'Gujarati', 'ta': 'Tamil', 'te': 'Telugu',
              'kn': 'Kannada', 'ml': 'Malayalam', 'bn': 'Bengali', 'pa': 'Punjabi', 'or': 'Odia'}

ALLOW = ['Allowances', 'Allow', 'Alw']
ALLOW_MISSPELT = ['Allowence']
MONEY = ['Amt', 'Amount']
DEDUCT = ['Deduction', 'Ded', 'Recovery']
EMPLOYEE = ['Employee {x}', 'Emp {x}', 'EE {x}', '{x} Employee', '{x} EE', '{x} Employee Share',
            '{x} Employee Contribution', '{x} Contribution', '{x} Contri', '{x} Emp Share', '{x} Emp']
EMPLOYER = ['Employer {x}', 'ER {x}', '{x} Employer', '{x} ER', '{x} Employer Share',
            '{x} Employer Contribution', "Employer's {x}", '{x} ER Share', '{x} (Employer)']
NUMBER = ['{x} No', '{x} Number', '{x} Num']

_PUNCT = {'_': ' ', '-': ' ', '.': ' ', '/': ' ', "'": '', '’': '', '(': ' ', ')': ' ', ':': ' ', '#': ' no ', '&': ' and '}


def map_label(s):
    """Mirror of mapLabel in backend/platform/mapping_v2.go (lookup normalisation)."""
    s = s.strip().lower()
    s = ''.join(_PUNCT.get(ch, ch) for ch in s)
    return ' '.join(s.split())


def expand_flags(label, flags):
    """Yield (display, misspelt) variants for one source label."""
    # An employer-share line names the base only to build its variants: the
    # bare label ("PF") belongs to the employee-share concept.
    out = [] if ('E' in flags or 'V' in flags) else [(label, False)]
    low = label.lower()
    if 'X' in flags:
        toks = label.split(' ')
        for i, t in enumerate(toks):
            if re.fullmatch(r'[A-Z]{2,5}', t):
                out.append((' '.join(toks[:i] + ['.'.join(t) + '.'] + toks[i + 1:]), False))
                break
    if 'A' in flags and re.search(r'\ballowance\b', low):
        for a in ALLOW:
            out.append((re.sub(r'(?i)\ballowance\b', a, label, count=1), False))
        for a in ALLOW_MISSPELT:
            out.append((re.sub(r'(?i)\ballowance\b', a, label, count=1), True))
    if 'M' in flags:
        out += [(label + ' ' + m, False) for m in MONEY]
    if 'D' in flags:
        out += [(label + ' ' + d, False) for d in DEDUCT] + [('Less ' + label, False)]
    if 'C' in flags:
        out += [(f.format(x=label), False) for f in EMPLOYEE]
    if 'E' in flags:
        out += [(f.format(x=label), False) for f in EMPLOYER]
    if 'Y' in flags:
        out += [('No of ' + label, False), ('Total ' + label, False)]
        if not re.search(r'(?i)\bdays?$', label):
            out.append((label + ' (Days)', False))
    if 'H' in flags and not re.search(r'(?i)\b(hrs?|hours?)$', label):
        out += [(label + ' Hrs', False), (label + ' Hours', False)]
    if 'P' in flags and not low.endswith('s'):
        out.append((label + 's', False))
    if 'N' in flags:
        out += [(f.format(x=label), False) for f in NUMBER]
    return out


class SourceError(Exception):
    pass


def parse(path):
    concepts = []
    cur = None
    for n, raw in enumerate(path.read_text(encoding='utf-8').splitlines(), 1):
        line = raw.strip()
        where = f'{path.name}:{n}'
        if not line or line.startswith('#'):
            continue
        if line.startswith('@'):
            parts = line[1:].split()
            if len(parts) < 3 or parts[2] not in KINDS:
                raise SourceError(f'{where}: bad concept line')
            cur = {'id': parts[0], 'target': parts[1], 'kind': parts[2], 'ambiguous': False, 'candidates': [],
                   'hint': '', 'basis': 'common usage', 'note': '', 'vars': {}, 'terms': [], 'where': where}
            for extra in parts[3:]:
                if extra.startswith('ambiguous='):
                    cur['ambiguous'] = True
                    cur['candidates'] = extra.split('=', 1)[1].split(',')
                else:
                    raise SourceError(f'{where}: unknown option {extra}')
            if cur['ambiguous'] and cur['candidates'][0] != cur['target']:
                raise SourceError(f'{where}: an ambiguous concept lists its target first')
            concepts.append(cur)
            continue
        if cur is None:
            raise SourceError(f'{where}: text before the first concept')
        key, sep, rest = line.partition(':')
        if key in ('hint', 'basis', 'note'):
            cur[key] = rest.strip()
            continue
        if key == 'vars':
            name, _, vals = rest.strip().partition('=')
            cur['vars'][name.strip()] = [v.strip() for v in vals.split('|') if v.strip()]
            continue
        head = key.split()
        if not sep or len(head) not in (2, 3) or head[1] not in CONF:
            raise SourceError(f'{where}: bad term line')
        tag = head[0]
        lang, _, script = tag.partition('-')
        if lang not in LANG_NAMES:
            raise SourceError(f'{where}: unknown language {lang}')
        flags = head[2] if len(head) == 3 else ''
        if set(flags) - set('XAMDCEYHPNV'):
            raise SourceError(f'{where}: unknown flag in {flags}')
        for label in (x.strip() for x in rest.split('|')):
            if label:
                cur['terms'].append({'label': label, 'lang': lang, 'script': script or 'Latn', 'conf': head[1],
                                     'flags': flags, 'where': where})
    return concepts


def substitute(label, variables):
    names = re.findall(r'\{(\w+)\}', label)
    if not names:
        return [label]
    for nm in names:
        if nm not in variables:
            raise SourceError(f'undefined variable {{{nm}}} in "{label}"')
    out = []
    uniq = list(dict.fromkeys(names))
    for combo in itertools.product(*(variables[nm] for nm in uniq)):
        s = label
        for nm, v in zip(uniq, combo):
            s = s.replace('{' + nm + '}', v)
        out.append(s)
    return out


def build():
    files = sorted((HERE / 'source').glob('*.txt'))
    digest = hashlib.sha256()
    concepts = []
    for f in files:
        digest.update(f.name.encode() + b'\0' + f.read_bytes())
        concepts += parse(f)
    ids = [c['id'] for c in concepts]
    dup = {i for i in ids if ids.count(i) > 1}
    if dup:
        raise SourceError(f'duplicate concept ids: {sorted(dup)}')
    entries = {}
    explicit = {}
    dropped = []
    conflicts = []
    rank = {'HIGH': 0, 'MEDIUM': 1, 'LOW': 2}
    for c in concepts:
        for t in c['terms']:
            for label in substitute(t['label'], c['vars']):
                for display, misspelt in expand_flags(label, t['flags']):
                    key = map_label(display)
                    if not key:
                        continue
                    conf = t['conf']
                    if misspelt and conf == 'HIGH':
                        conf = 'MEDIUM'
                    is_explicit = display == label and not set('EV') & set(t['flags'])
                    e = {'label': key, 'display': display, 'target': c['target'], 'concept': c['id'], 'kind': c['kind'],
                         'lang': t['lang'], 'script': t['script'], 'confidence': conf}
                    if c['ambiguous']:
                        e['ambiguous'] = True
                        e['candidates'] = c['candidates']
                    old = entries.get(key)
                    if old is None:
                        entries[key] = e
                        explicit[key] = (is_explicit, t['where'])
                        continue
                    same = old['target'] == e['target'] and old.get('ambiguous', False) == e.get('ambiguous', False)
                    if same:
                        if rank[e['confidence']] < rank[old['confidence']]:
                            old['confidence'] = e['confidence']
                        continue
                    old_explicit, old_where = explicit[key]
                    if is_explicit and old_explicit:
                        conflicts.append(f'"{display}" ({t["where"]}, {c["id"]}) and {old_where} ({old["concept"]}) '
                                          'normalise to the same label with different targets; make it one ambiguous concept')
                        continue
                    if is_explicit and not old_explicit:
                        dropped.append(old['display'])
                        entries[key] = e
                        explicit[key] = (True, t['where'])
                    else:
                        dropped.append(display)
    if conflicts:
        raise SourceError('\n'.join(conflicts))
    out_entries = sorted(entries.values(), key=lambda e: (e['kind'], e['concept'], e['label']))

    def count(field):
        m = {}
        for e in out_entries:
            m[e[field]] = m.get(e[field], 0) + 1
        return dict(sorted(m.items()))

    used = {e['concept'] for e in out_entries}
    columns = ['label', 'display', 'target', 'concept', 'kind', 'lang', 'script', 'confidence', 'ambiguous']
    header = {
        'version': 'records-header-dictionary-v1',
        'provenance': 'records_research_unverified',
        'generator': 'tools/header_dictionary/build.py',
        'source_sha256': digest.hexdigest(),
        'note': ('Records research from public knowledge (statutory form wording, government allowance names, common '
                 'Indian payroll and HRMS column styles). Unverified: a match proposes a field, it never classifies '
                 'a component under s.2(y). Hints are hints; verify against the law and the employer\'s own terms.'),
        'languages': {k: v for k, v in LANG_NAMES.items() if k in count('lang')},
        'counts': {'entries': len(out_entries), 'concepts': len(used), 'ambiguous': sum(1 for e in out_entries if e.get('ambiguous')),
                   'by_kind': count('kind'), 'by_language': count('lang'), 'by_script': count('script'),
                   'by_confidence': count('confidence'), 'expansion_collisions_dropped': len(dropped)},
        'concepts': [{k: c[k] for k in ('id', 'target', 'kind', 'ambiguous', 'candidates', 'hint', 'basis', 'note')}
                     for c in concepts if c['id'] in used],
        'entry_columns': columns,
    }
    # One entry per line, as a row of entry_columns: readable diffs, half the size of objects.
    head = json.dumps(header, ensure_ascii=False, indent=1)
    rows = [json.dumps([e.get(k, False) for k in columns], ensure_ascii=False, separators=(',', ':')) for e in out_entries]
    return head[:-2] + ',\n "entries": [\n' + ',\n'.join(rows) + '\n ]\n}\n'


def main():
    text = build()
    if '--check' in sys.argv[1:]:
        if OUT.read_text(encoding='utf-8') != text:
            sys.exit(f'{OUT} is stale; run build.py')
        return
    OUT.write_text(text, encoding='utf-8')
    d = json.loads(text)
    print(json.dumps(d['counts'], indent=1))


if __name__ == '__main__':
    try:
        main()
    except SourceError as err:
        sys.exit(f'header dictionary source error: {err}')
