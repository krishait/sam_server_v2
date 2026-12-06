#!/usr/bin/env python3
"""Merge gs DWARF (C2S layouts) + client C# Marshal/UnMarshal (S2C, C2S check) into gs_spec.json."""
import json,re,sys,datetime
import os
if len(sys.argv) < 4:
    sys.exit('usage: gen_gs_spec.py WORK_DIR CLIENT_CS_DIR OUT_gs_spec.json   (WORK_DIR has gs_dwarf.json, cs_wire.json, cs_enums.json)')
WORK=sys.argv[1];CS=sys.argv[2].rstrip('/\\')+os.sep
cw=json.load(open(os.path.join(WORK,'cs_wire.json')));en=json.load(open(os.path.join(WORK,'cs_enums.json')));dw=json.load(open(os.path.join(WORK,'gs_dwarf.json')))
SIZE={'u8':1,'i8':1,'i16':2,'u16':2,'i32':4,'u32':4,'i64':8,'u64':8,'f32':4,'f64':8}
BASE={('unsigned char',1):'u8',('char',1):'i8',('signed char',1):'i8',('bool',1):'u8',('short unsigned int',2):'u16',('short int',2):'i16',
      ('int',4):'i32',('unsigned int',4):'u32',('long int',8):'i64',('long unsigned int',8):'u64',('long long int',8):'i64',('long long unsigned int',8):'u64',('float',4):'f32',('double',8):'f64'}
def consts(f):
    return {int(v):k for k,v in re.findall(r'const ushort (\w+) = (\d+);',open(CS+f,encoding='utf-8-sig').read())}
cl_c2s=consts('UEGSCmdC2S.cs');cl_s2c=consts('UEGSCmdS2C.cs')

def resolve_label(l):
    if l=='default': return 'default'
    l=re.sub(r'^\((\w+)\)\s*','',l.strip())
    try: return int(l.rstrip('uUlL'),0)
    except ValueError: pass
    p=l.split('.')
    if len(p)>=2 and p[-2] in en and p[-1] in en[p[-2]]: return en[p[-2]][p[-1]]
    return l

# ---- client tree -> spec nodes ----
def conv(items):
    out=[]
    for it in items:
        t=it['t']
        if t in SIZE: out.append({'n':it['n'],'t':t,**({'const':it['const']} if 'const' in it else {})})
        elif t=='str': out.append({'n':it['n'],'t':'str'})
        elif t=='vec3': out+= [{'n':it['n']+'_'+a,'t':'f32'} for a in 'xyz']
        elif t=='array':
            el=conv(it['elem'])
            node={'n':it['n'],'t':'array','count':it['count']}
            if it.get('count_guess'): node['count_guess']=True
            if len(el)==1 and el[0]['t']=='u8': node['t']='bytes'; 
            else: node['elem']=el
            if 'text' in it: node['text']=it['text']
            out.append(node)
        elif t=='struct': out.append({'n':it['n'],'t':'struct','fields':conv(it['fields'])})
        elif t=='if': out.append({'t':'if','cond':it['cond'],'src':it['raw'],'then':conv(it['then']),'else':conv(it['else'])})
        elif t=='switch':
            out.append({'t':'switch','on':it['on'],'cases':[{'values':[resolve_label(l) for l in c['labels']],'items':conv(c['items'])} for c in it['cases']]})
        else: out.append({'n':it.get('n','?'),'t':'unknown','why':it.get('why') or it.get('class') or t})
    return out

# ---- dwarf -> spec nodes ----
def dconv(members):
    out=[];ms=[m for m in members]
    for i,m in enumerate(ms):
        t=m['t'];n=m['n'] or f'f{m["off"]}'
        out+=dnode(n,t,ms,i,out)
    return out
def dnode(n,t,ms,i,prev):
    k=t.get('k')
    if k=='base':
        b=BASE.get((t['n'],t['sz']))
        return [{'n':n,'t':b or 'u%d'%(t['sz']*8)}]
    if k=='enum': return [{'n':n,'t':{1:'u8',2:'u16',4:'i32',8:'i64'}[t['sz']]}]
    if k=='struct':
        if t.get('n') in ('Vector3','A3DVECTOR','A3DVECTOR3') or (t['sz']==12 and not any(mm.get('n') for mm in t.get('m') or [])):
            return [{'n':n+'_'+a,'t':'f32'} for a in 'xyz']
        mem=t.get('m') or []
        if not mem and t['sz']: return [{'n':n,'t':'bytes','count':t['sz']}]
        return [{'n':n,'t':'struct','fields':dconv(mem)}]
    if k=='array':
        dims=t['dims'];el=t['el']
        last = i==len(ms)-1
        if dims in([0],[1]) and last:
            cnt=None
            for p in reversed(prev):
                if p['t'] in('u8','u16','u32','i32','i16','i8') : cnt=p['n'];break
            node={'n':n,'t':'array','count':cnt or '@rest'}
            if cnt: node['count_guess']=True
        else:
            c=1
            for d in dims: c*=d
            node={'n':n,'t':'array','count':c}
        e=dnode('v',el,[],0,[])
        if len(e)==1 and e[0]['t'] in('u8','i8'): node['t']='bytes'
        else: node['elem']=e if not(len(e)==1 and e[0]['t']=='struct') else e[0]['fields']
        return [node]
    return [{'n':n,'t':'unknown','why':str(k)}]

def flat_sizes(nodes):
    """scalar size sequence of the fixed prefix; stops at first variable thing"""
    seq=[]
    for x in nodes:
        if x['t'] in SIZE: seq.append(SIZE[x['t']])
        elif x['t']=='struct':
            s,ok=flat_sizes(x['fields']);seq+=s
            if not ok: return seq,False
        elif x['t'] in('array','bytes') and isinstance(x['count'],int):
            if x['t']=='bytes': seq+=[1]*x['count']
            else:
                s,ok=flat_sizes(x['elem'])
                if not ok: return seq,False
                seq+=s*x['count']
        else: return seq,False
    return seq,True

spec={'version':1,'generated':datetime.date.today().isoformat(),
 'about':'gs LineData command layouts. Data = u16 LE cmd id + fields, little-endian, packed. c2s from gs DWARF (C2S::CMD::*) where present, else client Marshal; s2c from client UnMarshal.',
 'types':['u8','i8','u16','i16','u32','i32','u64','i64','f32','f64','bytes','str','array','struct','if','switch'],
 'c2s':{},'s2c':{}}
cls_by_id={'c2s':{},'s2c':{}}
for cn,v in cw.items(): cls_by_id[v['dir']][v['id']]=(cn,v)

stats={'c2s_gs':0,'c2s_client':0,'c2s_none':0,'c2s_check_ok':0,'c2s_check_diff':[],'s2c_client':0,'s2c_none':0}
ids=set(dw['C2S']['enums']['anon'].values())|set(cl_c2s)|set(cls_by_id['c2s'])
inv={v:k for k,v in dw['C2S']['enums']['anon'].items()}
for i in sorted(ids):
    name=(inv.get(i) or cl_c2s.get(i) or 'C2S_%d'%i)
    e={'name':name.lower()}
    if i in cl_c2s and cl_c2s[i]!=name: e['client_name']=cl_c2s[i]
    st=dw['C2S']['structs'].get('CMD::'+name.lower())
    cli=cls_by_id['c2s'].get(i)
    cfields=conv(cli[1]['wire']) if cli and cli[1]['wire'] is not None else None
    if cli: e['client']=cli[0]
    if st:
        e['fields']=dconv([m for m in st['m'] if m['n']!='header']);e['src']='gs';e['size']=st['sz'];stats['c2s_gs']+=1
        if cfields is not None:
            a,_=flat_sizes(e['fields']);b,_=flat_sizes(cfields)
            n=min(len(a),len(b))
            if a[:n]==b[:n] and (len(a)==len(b) or n>0): e['client_check']='ok';stats['c2s_check_ok']+=1
            else:
                e['client_check']='diff';e['client_fields']=cfields;stats['c2s_check_diff'].append(name)
    elif cfields is not None:
        e['fields']=cfields;e['src']='client';stats['c2s_client']+=1
    else:
        e['src']='none';stats['c2s_none']+=1
    spec['c2s'][str(i)]=e
ids=set(dw['S2C']['enums']['anon'].values())|set(cl_s2c)|set(cls_by_id['s2c'])
inv={v:k for k,v in dw['S2C']['enums']['anon'].items()}
for i in sorted(ids):
    name=(inv.get(i) or cl_s2c.get(i) or 'S2C_%d'%i)
    e={'name':name.lower()}
    if i in cl_s2c and cl_s2c[i]!=name: e['client_name']=cl_s2c[i]
    cli=cls_by_id['s2c'].get(i)
    if cli and cli[1]['wire'] is not None:
        e['client']=cli[0];e['fields']=conv(cli[1]['wire']);e['src']='client';stats['s2c_client']+=1
    else: e['src']='none';stats['s2c_none']+=1
    spec['s2c'][str(i)]=e
spec['stats']={k:(len(v) if isinstance(v,list) else v) for k,v in stats.items()}
json.dump(spec,open(sys.argv[3],'w',encoding='utf-8'),indent=1,ensure_ascii=False)
print(json.dumps(spec['stats']));print('diff:',stats['c2s_check_diff'])
