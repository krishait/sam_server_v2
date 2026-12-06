"""Extract C2S/S2C command structs and enums from gs debug info (DWARF).
usage: gsdwarf.py path/to/gs OUT/gs_dwarf.json   (pip install pyelftools)"""
import sys, json
from elftools.elf.elffile import ELFFile

path=sys.argv[1]; out=sys.argv[2]
f=open(path,'rb'); elf=ELFFile(f); dw=elf.get_dwarf_info()

def name(d):
    a=d.attributes.get('DW_AT_name'); return a.value.decode('utf-8','replace') if a else None

def ref(d,attr='DW_AT_type'):
    if attr not in d.attributes: return None
    return d.get_DIE_from_attribute(attr)

def tdesc(d, depth=0):
    """Return type description dict."""
    if d is None: return {"k":"void"}
    t=d.tag
    if t in ('DW_TAG_typedef','DW_TAG_const_type','DW_TAG_volatile_type'):
        inner=tdesc(ref(d),depth)
        if t=='DW_TAG_typedef' and inner.get('k')=='base': inner=dict(inner, alias=name(d))
        return inner
    if t=='DW_TAG_base_type':
        return {"k":"base","n":name(d),"sz":d.attributes['DW_AT_byte_size'].value}
    if t=='DW_TAG_enumeration_type':
        return {"k":"enum","n":name(d),"sz":d.attributes.get('DW_AT_byte_size').value if 'DW_AT_byte_size' in d.attributes else 4}
    if t=='DW_TAG_pointer_type' or t=='DW_TAG_reference_type':
        return {"k":"ptr","sz":8}
    if t=='DW_TAG_array_type':
        dims=[]
        for c in d.iter_children():
            if c.tag=='DW_TAG_subrange_type':
                if 'DW_AT_upper_bound' in c.attributes:
                    ub=c.attributes['DW_AT_upper_bound'].value
                    dims.append(ub+1 if isinstance(ub,int) and ub < 2**31 else 0)
                elif 'DW_AT_count' in c.attributes: dims.append(c.attributes['DW_AT_count'].value)
                else: dims.append(0)
        return {"k":"array","dims":dims,"el":tdesc(ref(d),depth)}
    if t in ('DW_TAG_structure_type','DW_TAG_class_type','DW_TAG_union_type'):
        n=name(d)
        if depth>6: return {"k":"struct","n":n,"sz":d.attributes['DW_AT_byte_size'].value if 'DW_AT_byte_size' in d.attributes else None}
        if d.attributes.get('DW_AT_declaration'):
            dd=DEFS.get(d.offset)
            if dd is None: return {"k":"struct","n":n,"decl":True}
            return struct(dd,depth+1,qual(d))
        return struct(d,depth+1)
    return {"k":t}

DEFS={}
def qual(d):
    parts=[]
    p=d
    while p is not None and p.tag!='DW_TAG_compile_unit':
        n=name(p)
        if n: parts.append(n)
        p=p.get_parent()
    return '::'.join(reversed(parts))
def struct(d,depth=0,qn=None):
    mem=[]
    for c in d.iter_children():
        if c.tag=='DW_TAG_member' and 'DW_AT_data_member_location' in c.attributes and not c.attributes.get('DW_AT_external'):
            loc=c.attributes['DW_AT_data_member_location'].value
            if isinstance(loc,list): loc=loc[-1] if loc else 0
            m={"n":name(c),"off":loc,"t":tdesc(ref(c),depth)}
            if 'DW_AT_bit_size' in c.attributes: m['bits']=c.attributes['DW_AT_bit_size'].value
            mem.append(m)
        elif c.tag=='DW_TAG_inheritance':
            loc=c.attributes['DW_AT_data_member_location'].value
            if isinstance(loc,list): loc=loc[-1] if loc else 0
            mem.append({"n":"(base)","off":loc,"t":tdesc(ref(c),depth)})
    return {"k":"struct","n":qn or name(d),"sz":d.attributes['DW_AT_byte_size'].value if 'DW_AT_byte_size' in d.attributes else None,"m":mem}

res={"C2S":{"structs":{},"enums":{}}, "S2C":{"structs":{},"enums":{}}, "other_ns":{}}
def walk_ns(d, prefix):
    for c in d.iter_children():
        n=name(c)
        if c.tag=='DW_TAG_namespace' and n:
            walk_ns(c, prefix+[n])
        elif c.tag in ('DW_TAG_structure_type','DW_TAG_class_type') and n and not c.attributes.get('DW_AT_declaration'):
            top=prefix[0] if prefix else None
            if top in ('C2S','S2C') or (prefix and prefix[0].endswith(('c2s','s2c'))):
                key='::'.join(prefix[1:]+[n])
                bucket=res.setdefault(prefix[0],{"structs":{},"enums":{}})['structs']
                if key not in bucket: bucket[key]=struct(c)
        elif c.tag=='DW_TAG_enumeration_type' and prefix and (prefix[0] in ('C2S','S2C') or prefix[0].endswith(('c2s','s2c'))):
            vals={name(e):e.attributes['DW_AT_const_value'].value for e in c.iter_children() if e.tag=='DW_TAG_enumerator'}
            key='::'.join(prefix[1:]+[n or 'anon'])
            b=res.setdefault(prefix[0],{"structs":{},"enums":{}})['enums']
            if key not in b or len(b[key])<len(vals): b[key]=vals

ncu=0
for cu in dw.iter_CUs():
    ncu+=1
    top=cu.get_top_DIE()
    specs=[]
    for c in top.iter_children():
        if c.tag in ('DW_TAG_structure_type','DW_TAG_class_type') and 'DW_AT_specification' in c.attributes:
            decl=c.get_DIE_from_attribute('DW_AT_specification')
            DEFS[decl.offset]=c
            specs.append((decl,c))
    for c in top.iter_children():
        if c.tag=='DW_TAG_namespace':
            walk_ns(c,[name(c) or "anon"])
    for decl,c in specs:
        q=qual(decl)
        top0=q.split('::')[0]
        if top0 in ('C2S','S2C','lgame_c2s','lgame_s2c'):
            key=q[len(top0)+2:]
            b=res.setdefault(top0,{"structs":{},"enums":{}})['structs']
            if key not in b: b[key]=struct(c,0,q)
res.pop('other_ns')
json.dump(res,open(out,'w'),indent=1)
for k,v in res.items(): print(k,len(v['structs']),len(v['enums']), file=sys.stderr)
print("CUs",ncu,file=sys.stderr)
