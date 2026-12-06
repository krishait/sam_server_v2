#!/usr/bin/env python3
"""Generate internal/gamedata/schema.json from the gs binary's DWARF (gdb).

usage: gen_schema.py <gs binary> <out schema.json>

For every DATA_TYPE value DT_<NAME> (enum order = section order of
data_base.bytes) the struct <NAME> is printed with `ptype /o` and turned into a
field tree: {name, off, size, type, dims, fields}. Needs gdb.
"""
import json, re, subprocess, sys

def gdb(binary, cmds):
    args = ['gdb', '-batch', '-nx']
    for c in cmds:
        args += ['-ex', c]
    args.append(binary)
    return subprocess.run(args, capture_output=True, text=True).stdout

LEAF = re.compile(r'^/\*\s+(\d+)(?::\s*\d+)?\s*\|\s*(\d+)\s*\*/\s+(.+?)\s+(\w+)((?:\[\d+\])*);$')
OPEN = re.compile(r'^/\*\s+(\d+)\s*\|\s*(\d+)\s*\*/\s+(?:struct|union)\s*(\w*)\s*\{$')
CLOSE = re.compile(r'^\}\s*(\w+)((?:\[\d+\])*);$')

def dims(s):
    return [int(x) for x in re.findall(r'\[(\d+)\]', s)]

def parse(text):
    lines = [l.strip() for l in text.splitlines()]
    root = {'fields': []}
    stack = [root]
    total = None
    for l in lines:
        if not l:
            continue
        m = re.search(r'total size \(bytes\):\s*(\d+)', l)
        if m:
            total = int(m.group(1))
            if len(stack) > 1:
                stack[-1]['size_total'] = total
            continue
        if 'type = struct' in l:
            continue
        m = OPEN.match(l)
        if m:
            node = {'off': int(m.group(1)), 'size': int(m.group(2)), 'type': m.group(3) or 'anon', 'fields': []}
            stack[-1]['fields'].append(node)
            stack.append(node)
            continue
        m = CLOSE.match(l)
        if m and len(stack) > 1:
            node = stack.pop()
            node['name'] = m.group(1)
            d = dims(m.group(2))
            if d:
                node['dims'] = d
            node.pop('size_total', None)
            continue
        m = LEAF.match(l)
        if m:
            f = {'name': m.group(4), 'off': int(m.group(1)), 'size': int(m.group(2)), 'type': m.group(3)}
            d = dims(m.group(5))
            if d:
                f['dims'] = d
            stack[-1]['fields'].append(f)
    return root['fields'], total

def main():
    binary, out = sys.argv[1], sys.argv[2]
    enum = gdb(binary, ['ptype enum DATA_TYPE'])
    names = re.findall(r'DT_(\w+)', enum)
    names = [n for n in names if n not in ('INVALID', 'MAX')]
    types = {}
    batch = 40
    for i in range(0, len(names), batch):
        part = names[i:i + batch]
        cmds = []
        for n in part:
            cmds += ['echo @@@' + n + '\\n', 'ptype /o struct ' + n]
        text = gdb(binary, cmds)
        for chunk in text.split('@@@')[1:]:
            n, _, body = chunk.partition('\n')
            fields, total = parse(body)
            if fields:
                types[n] = {'size': total, 'fields': fields}
    # Second pass: named struct types used as leaf fields (printed by name).
    prim = {'int', 'unsigned int', 'float', 'double', 'char', 'unsigned char', 'short', 'unsigned short',
            'namechar', 'int64_t', 'uint64_t', 'bool', 'long', 'unsigned long', 'struct {...}'}
    for _ in range(3):
        want = set()
        def walk(fs):
            for f in fs:
                if 'fields' in f:
                    walk(f['fields'])
                elif f['type'] not in prim and f['type'] not in types and re.match(r'^[A-Za-z_][\w:]*$', f['type']):
                    want.add(f['type'])
        for t in list(types.values()):
            walk(t['fields'])
        want -= set(types)
        if not want:
            break
        cmds = []
        for n in sorted(want):
            cmds += ['echo @@@' + n + '\\n', "ptype /o '" + n + "'"]
        text = gdb(binary, cmds)
        for chunk in text.split('@@@')[1:]:
            n, _, body = chunk.partition('\n')
            fields, total = parse(body)
            types[n] = {'size': total, 'fields': fields} if fields else {'size': total, 'fields': [], 'scalar': True}
    schema = {'data_types': names, 'structs': types}
    with open(out, 'w') as f:
        json.dump(schema, f, separators=(',', ':'))
    print(f'{len(names)} data types, {len(types)} structs -> {out}')

if __name__ == '__main__':
    main()
