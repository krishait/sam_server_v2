#!/usr/bin/env python3
"""Parse decompiled client C# (UEGSC2S*/UEGSS2C*) Marshal/UnMarshal into wire descriptions."""
import re, sys, os, json, glob

def strip_comments(s):
    out=[];i=0;n=len(s)
    while i<n:
        c=s[i]
        if s.startswith('//',i):
            j=s.find('\n',i); i=n if j<0 else j; continue
        if s.startswith('/*',i):
            j=s.find('*/',i+2); i=n if j<0 else j+2; continue
        if c=='"' or (c=='@' and i+1<n and s[i+1]=='"'):
            verb = c=='@'
            j=i+(2 if verb else 1)
            while j<n:
                if not verb and s[j]=='\\': j+=2; continue
                if s[j]=='"':
                    if verb and j+1<n and s[j+1]=='"': j+=2; continue
                    break
                j+=1
            out.append('""'); i=j+1; continue
        if c=="'":
            j=i+1
            while j<n and s[j]!="'":
                if s[j]=='\\': j+=1
                j+=1
            out.append("'c'"); i=j+1; continue
        out.append(c); i+=1
    return ''.join(out)

def match(s,i,o,c):
    d=0
    for j in range(i,len(s)):
        if s[j]==o: d+=1
        elif s[j]==c:
            d-=1
            if d==0: return j
    raise ValueError('unbalanced')

CLASS_RE=re.compile(r'\b(?:public|private|internal|protected)?\s*(?:static\s+|sealed\s+|abstract\s+|partial\s+)*(class|struct)\s+(\w+)\s*(?::\s*([\w.<>, ]+?))?\s*\{')
METHOD_RE=re.compile(r'(?:public|private|internal|protected)\s+(?:static\s+|override\s+|virtual\s+|new\s+|sealed\s+)*([\w.<>\[\], ]+?)\s+(\w+)\s*\(([^)]*)\)\s*(?::\s*(?:base|this)\s*\([^)]*\)\s*)?\{')
FIELD_RE=re.compile(r'(?:(?:public|private|internal|protected)\s+)?(?:static\s+|readonly\s+|const\s+|new\s+)*([\w.<>\[\], ]+?)\s+(\w+)\s*(?:=[^;{}]*)?;')

class Cls:
    def __init__(s,name,base,parent):
        s.name=name;s.base=base;s.parent=parent;s.fields={};s.methods={};s.nested={};s.ctor_id=None;s.file=None

CLASSES={}
ENUMS={}
ENUM_RE=re.compile(r'\benum\s+(\w+)\s*(?::\s*\w+\s*)?\{')
def strip_enums(text,prefix=''):
    out=[];i=0
    while True:
        m=ENUM_RE.search(text,i)
        if not m: out.append(text[i:]);break
        b=m.end()-1;e=match(text,b,'{','}')
        vals={};cur=-1
        for part in text[b+1:e].split(','):
            part=part.strip()
            if not part: continue
            mm=re.match(r'(\w+)\s*(?:=\s*(.+))?$',part,re.S)
            if not mm: continue
            if mm.group(2) is not None:
                try: cur=int(eval(re.sub(r'([0-9a-fA-Fx]+)[uUlL]+',r'\1',mm.group(2)),{},{k2:v2 for k2,v2 in vals.items()}))
                except Exception: cur=cur+1
            else: cur+=1
            vals[mm.group(1)]=cur
        ENUMS.setdefault(m.group(1),vals)
        out.append(text[i:m.start()]+';');i=e+1
    return ''.join(out)
ALLCLS=[]
def parse_classes(text,parent=None,fname=None):
    i=0;res=[]
    while True:
        m=CLASS_RE.search(text,i)
        if not m: break
        b=m.end()-1;e=match(text,b,'{','}')
        c=Cls(m.group(2),(m.group(3) or '').split(',')[0].strip() or None,parent);c.file=fname
        body=text[b+1:e]
        # nested classes first, blank them out
        inner=[];j=0;flat=[]
        while True:
            mm=CLASS_RE.search(body,j)
            if not mm: flat.append(body[j:]);break
            # ensure depth 0
            if body[:mm.start()].count('{')-body[:mm.start()].count('}')!=0:
                flat.append(body[j:mm.end()]);j=mm.end();continue
            bb=mm.end()-1;ee=match(body,bb,'{','}')
            flat.append(body[j:mm.start()])
            for n in parse_classes(body[mm.start():ee+1],c,fname): c.nested[n.name]=n
            j=ee+1
        flatb=''.join(flat)
        # methods
        k=0;rest=[]
        while True:
            mm=METHOD_RE.search(flatb,k)
            if not mm: rest.append(flatb[k:]);break
            if flatb[:mm.start()].count('{')-flatb[:mm.start()].count('}')!=0:
                rest.append(flatb[k:mm.end()]);k=mm.end();continue
            bb=mm.end()-1;ee=match(flatb,bb,'{','}')
            c.methods.setdefault(mm.group(2),[]).append((mm.group(1).strip(),mm.group(3),flatb[bb+1:ee]))
            rest.append(flatb[k:mm.start()]);k=ee+1
        restt=''.join(rest)
        c.fixed={}
        for fm in FIELD_RE.finditer(restt):
            c.fields[fm.group(2)]=fm.group(1).strip()
            mi=re.search(r'\b'+fm.group(2)+r'\s*=\s*new\s+[\w.]+\s*\[\s*(0x[0-9a-fA-F]+|\d+)\s*\]',fm.group(0))
            if mi: c.fixed[fm.group(2)]=int(mi.group(1),0)
        mid=re.search(r'\b'+re.escape(c.name)+r'\s*\(\s*\)\s*:\s*base\s*\(\s*(\d+)\s*\)',flatb)
        if mid: c.ctor_id=int(mid.group(1))
        res.append(c);ALLCLS.append(c)
        CLASSES.setdefault(c.name,c)
        i=e+1
    return res

# ---------- statements ----------
KW=('for','foreach','while','if','switch','using','lock','fixed')
def skip_ws(s,i):
    while i<len(s) and s[i].isspace(): i+=1
    return i
def word_at(s,i):
    m=re.match(r'[A-Za-z_]\w*',s[i:]);return m.group(0) if m else ''

def parse_stmts(s):
    i=0;out=[]
    while True:
        i=skip_ws(s,i)
        if i>=len(s): break
        st,i=parse_stmt(s,i)
        if st: out.append(st)
    return out

def parse_stmt(s,i):
    i=skip_ws(s,i);w=word_at(s,i)
    if s[i]=='{':
        e=match(s,i,'{','}');return ('block',parse_stmts(s[i+1:e])),e+1
    if s[i]==';': return None,i+1
    if w in KW:
        j=skip_ws(s,i+len(w))
        if s[j]!='(': pass
        else:
            e=match(s,j,'(',')');hdr=s[j+1:e].strip()
            if w=='switch':
                k=skip_ws(s,e+1);ee=match(s,k,'{','}')
                return ('switch',hdr,parse_cases(s[k+1:ee])),ee+1
            body,k=parse_stmt(s,e+1)
            if w=='if':
                kk=skip_ws(s,k)
                if word_at(s,kk)=='else':
                    eb,k2=parse_stmt(s,kk+4);return ('if',hdr,body,eb),k2
                return ('if',hdr,body,None),k
            return (w,hdr,body),k
    if w=='do':
        body,k=parse_stmt(s,i+2);k=skip_ws(s,k)
        j=s.index('(',k);e=match(s,j,'(',')');k=s.index(';',e)
        return ('while',s[j+1:e],body),k+1
    if w=='try':
        body,k=parse_stmt(s,i+3)
        while True:
            kk=skip_ws(s,k);ww=word_at(s,kk)
            if ww=='catch':
                kk=skip_ws(s,kk+5)
                if s[kk]=='(': kk=match(s,kk,'(',')')+1
                _,k=parse_stmt(s,kk)
            elif ww=='finally': _,k=parse_stmt(s,kk+7)
            else: break
        return body,k
    # simple statement until ; at depth 0
    d=0;j=i
    while j<len(s):
        c=s[j]
        if c in '({[': d+=1
        elif c in ')}]': d-=1
        elif c==';' and d==0: break
        j+=1
    return ('expr',s[i:j].strip()),j+1

def parse_cases(s):
    # split at top-level case/default labels
    labels=[];i=0;d=0;n=len(s);starts=[]
    while i<n:
        c=s[i]
        if c in '({[': d+=1
        elif c in ')}]': d-=1
        elif d==0 and (s.startswith('case',i) or s.startswith('default',i)) and (i==0 or not (s[i-1].isalnum() or s[i-1] in '_.')):
            w='case' if s.startswith('case',i) else 'default'
            if i+len(w)<n and not (s[i+len(w)].isalnum() or s[i+len(w)]=='_'):
                j=i
                # find ':' not part of '::'
                k=s.index(':',i)
                starts.append((i,k,s[i+len(w):k].strip() if w=='case' else 'default'))
                i=k+1;continue
        i+=1
    cases=[];cur=None
    for idx,(a,k,lab) in enumerate(starts):
        end=starts[idx+1][0] if idx+1<len(starts) else n
        body=s[k+1:end]
        if cur is not None and body.strip()=='' : cur[0].append(lab);continue
        if cur is not None and cur[1] is None: cur[0].append(lab); cur[1]=parse_stmts(body); cases.append(cur); cur=None; continue
        if body.strip()=='':
            cur=[[lab],None];continue
        cases.append([[lab],parse_stmts(body)])
    return cases

# ---------- interpreter ----------
TMAP={'byte':'u8','sbyte':'i8','bool':'u8','boolean':'u8','short':'i16','ushort':'u16','int':'i32','uint':'u32','long':'i64','ulong':'u64','float':'f32','double':'f64','String':'str','string':'str','char':'u16'}
SIZE={'u8':1,'i8':1,'i16':2,'u16':2,'i32':4,'u32':4,'i64':8,'u64':8,'f32':4,'f64':8}
UN_RE=re.compile(r'(\w+)\.unmarshal_(\w+)\s*\(\s*(?:"")?\s*\)')

class Ctx:
    def __init__(s,cls,stream):
        s.cls=cls;s.stream=stream;s.locals={};s.arrays={};s.objtypes={};s.issues=[];s.names=set();s.byname={}

def lookup_class(name,ctx_cls):
    name=name.split('.')[-1]
    c=ctx_cls
    while c:
        if name in c.nested: return c.nested[name]
        b=CLASSES.get(c.base) if c.base else None
        if b and name in b.nested: return b.nested[name]
        c=c.parent
    return CLASSES.get(name)

def field_type(name,cls):
    c=cls
    while c:
        if name in c.fields: return c.fields[name]
        c=CLASSES.get(c.base) if c.base else None
    return None

def elem_type(t):
    if not t: return None
    t=t.strip()
    m=re.match(r'(?:List|IList)<\s*([\w.]+)\s*>',t)
    if m: return m.group(1)
    if t.endswith('[]'): return t[:-2].strip()
    return t

def lhs_name(expr):
    m=re.match(r'\s*(?:[\w.<>\[\]]+\s+)?([\w.\[\]]+)\s*(?:\+|-|\|)?=(?!=)',expr)
    if not m: return None
    n=m.group(1)
    n=re.sub(r'\[[^\]]*\]','',n)
    return n.split('.')[-1]

def uniq(ctx,n):
    base=n or 'v';k=base;i=2
    while k in ctx.names: k=f'{base}_{i}';i+=1
    ctx.names.add(k);return k

def count_ref(expr,ctx):
    e=expr.strip()
    e=re.sub(r'^\(\w+\)','',e).strip()
    e=re.sub(r'\[[^\]]*\]','',e)
    e=re.sub(r'^(?:this\.)?(?:\w+\.)+(?=\w+$)','',e) if not e.endswith(('.Length','.Count')) else re.sub(r'^(?:this\.)?(?:\w+\.)+(?=\w+\.(?:Length|Count)$)','',e)
    if re.fullmatch(r'(0x[0-9a-fA-F]+|\d+)u?',e): return int(e.rstrip('u'),0)
    m=re.fullmatch(r'(?:this\.)?([\w]+)\.(?:Length|Count)',e)
    if m:
        a=m.group(1)
        if a in ctx.arrays: return ctx.arrays[a]
        c=ctx.cls
        while c:
            if a in getattr(c,'fixed',{}): return c.fixed[a]
            c=CLASSES.get(c.base) if c.base else None
        cands={cc.fixed[a] for cc in ALLCLS if a in getattr(cc,'fixed',{})}
        if len(cands)==1: return cands.pop()
        return None
    m=re.fullmatch(r'(?:this\.)?(\w+)',e)
    if m:
        n=m.group(1)
        if n in ctx.locals: return ctx.locals[n]
        return None
    return None


def interp(stmts,ctx,depth=0):
    items=[]
    for st in stmts:
        items+=interp1(st,ctx,depth)
    return items

def has_wire(st,ctx):
    t=json.dumps(st)
    return ('unmarshal_' in t or 'UnMarshal(' in t or '.marshal(' in t or 'Marshal(' in t)

def rename(ctx,old,new,extra=None):
    it=ctx.byname.get(old)
    if it is None or new in ctx.names: return
    ctx.names.discard(old);ctx.names.add(new);it['n']=new;ctx.byname[new]=it
    for k,v in list(ctx.locals.items()):
        if v==old: ctx.locals[k]=new
    for k,v in list(ctx.arrays.items()):
        if v==old: ctx.arrays[k]=new
    ctx.locals[new]=new
    if extra: it.update(extra)

def interp1(st,ctx,depth):
    k=st[0]
    if k=='block': return interp(st[1],ctx,depth)
    if k=='expr': return interp_expr(st[1],ctx)
    if k=='for':
        hdr=st[1];parts=hdr.split(';')
        body=st[2]
        if not has_wire(body,ctx): return []
        if len(parts)==3:
            m=re.search(r'\w+\s*<\s*(.+)$',parts[1].strip())
            cnt=count_ref(m.group(1),ctx) if m else None
            sub=interp([body] if body[0]!='block' else body[1],ctx,depth+1)
            if cnt is None and ctx.stream=='m' and getattr(ctx,'last_scalar',None):
                return [{'n':(sub[0]['n'] if len(sub)==1 else 'items'),'t':'array','count':ctx.last_scalar[0]['n'],'count_guess':True,'elem':sub}]
            if cnt is None:
                ctx.issues.append('loop count: '+parts[1].strip())
                return [{'n':'?','t':'loop','count':None,'cond':parts[1].strip(),'elem':sub}]
            it={'n':(sub[0]['n'] if len(sub)==1 else 'items'),'t':'array','count':cnt,'elem':sub}
            if m and re.match(r'(\w+)\.Length',m.group(1).strip()):
                an=m.group(1).strip().split('.')[0]
                if an not in ctx.names: it['n']=an
            ctx.names.add(it['n']);ctx.byname[it['n']]=it
            return [it]
        ctx.issues.append('for: '+hdr);return [{'n':'?','t':'unknown','why':'for '+hdr}]
    if k=='foreach' or k=='while':
        if not has_wire(st[2],ctx): return []
        ctx.issues.append(k+': '+st[1]);return [{'n':'?','t':'unknown','why':k+' '+st[1]}]
    if k=='if':
        if not has_wire(st,ctx): return []
        a=interp([st[2]],ctx,depth+1);b=interp([st[3]],ctx,depth+1) if st[3] else []
        cond=norm_cond(st[1],ctx)
        if cond is None: ctx.issues.append('if: '+st[1])
        return [{'n':'?','t':'if','cond':cond,'raw':st[1],'then':a,'else':b}]
    if k=='switch':
        if not has_wire(st,ctx): return []
        on=norm_operand(st[1],ctx)
        cases=[]
        for labs,body in st[2]:
            cases.append({'labels':labs,'items':interp(body,ctx,depth+1)})
        if on is None: ctx.issues.append('switch: '+st[1])
        return [{'n':'?','t':'switch','on':on,'raw':st[1],'cases':cases}]
    if k in ('using','lock','fixed'): return interp([st[2]],ctx,depth)
    return []

def norm_operand(e,ctx):
    e=re.sub(r'\[[^\]]*\]','',e.strip())
    e=re.sub(r'^(?:\w+\.)+(?=\w+\.\w+$)','',e)
    while e.startswith('(') and e.endswith(')') and match(e,0,'(',')')==len(e)-1: e=e[1:-1].strip()
    e=re.sub(r'^\((?:int|uint|byte|long|short|ushort|sbyte)\)\s*','',e)
    m=re.fullmatch(r'(?:this\.)?(\w+)(?:\.(\w+))?',e)
    if not m: return None
    n=m.group(2) or m.group(1)
    if m.group(2) is None and n in ctx.locals and isinstance(ctx.locals[n],str): return ctx.locals[n]
    if m.group(2): return m.group(2)
    if n in ctx.locals and isinstance(ctx.locals[n],str): return ctx.locals[n]
    if m.group(2) is None: return n
    return None

def norm_cond(c,ctx):
    c=c.strip()
    parts=[x.strip() for x in c.split('&&')]
    parts=[x for x in parts if not re.search(r'!=\s*null$',x)]
    if not parts: return {'always':True}
    c=' && '.join(parts)
    c=re.sub(r'0x[0-9a-fA-F]+[uUlL]*',lambda m:str(int(m.group(0).rstrip('uUlL'),16)),c)
    c=re.sub(r'(\d+)[uUlL]+\b',r'\1',c)
    mm=re.fullmatch(r'(!?)UENetDef\.(Is\w+ID)\((.+)\)',c)
    if mm:
        a=norm_operand(mm.group(3),ctx)
        if a: return {'v':a,'fn':mm.group(2),'not':mm.group(1)=='!'}
    if '||' in c:
        alts=[norm_cond(x,ctx) for x in c.split('||')]
        if all(alts): return {'any':alts}
        return None
    m=re.fullmatch(r'(.+?)\s*(==|!=|>=|<=|>|<)\s*(-?[\w.]+)',c)
    if m and '&&' not in c and '||' not in c:
        a=norm_operand(m.group(1),ctx)
        if a is None:
            mm=re.fullmatch(r'\(?\s*(?:\w+\.)?(\w+)\s*&\s*(\d+)\s*\)?',m.group(1).strip())
            if mm: return {'v':mm.group(1),'mask':int(mm.group(2)),'op':m.group(2),'k':m.group(3)}
            return None
        return {'v':a,'op':m.group(2),'k':m.group(3)}
    a=norm_operand(c,ctx)
    if a: return {'v':a,'op':'!=','k':'0'}
    if c.startswith('!'):
        a=norm_operand(c[1:],ctx)
        if a: return {'v':a,'op':'==','k':'0'}
    return None

def interp_expr(e,ctx):
    items=[]
    # local array allocation tracking: arr = new T[count]
    m=re.match(r'\s*(?:int|uint|byte|short|ushort|long)\s+(\w+)\s*=\s*(0x[0-9a-fA-F]+|\d+)\s*$',e)
    if m: ctx.locals[m.group(1)]=int(m.group(2),0);return []
    m=re.match(r'\s*(?:[\w.<>\[\]]+\s+)?([\w.\[\], ]+?)\s*=\s*new\s+([\w.]+)\s*\[\s*\w+\.remain\(\)\s*\]\s*$',e)
    if m:
        ctx.arrays[re.sub(r'\[[^\]]*\]','',m.group(1)).split('.')[-1]]='@rest';return []
    m=re.match(r'\s*(?:[\w.<>\[\]]+\s+)?([\w.\[\], ]+?)\s*=\s*new\s+([\w.]+)\s*\[\s*(.+?)\s*\](?:\s*\[\s*\])*\s*$',e)
    if m:
        cnt=count_ref(m.group(3),ctx)
        name=re.sub(r'\[[^\]]*\]','',m.group(1)).split('.')[-1]
        if cnt is not None: ctx.arrays[name]=cnt
        ctx.objtypes[name]=m.group(2)
        return []
    m=re.match(r'\s*(?:[\w.<>\[\]]+\s+)?([\w.\[\]]+)\s*=\s*new\s+([\w.]+)\s*\(\s*\)\s*$',e)
    if m:
        name=re.sub(r'\[[^\]]*\]','',m.group(1)).split('.')[-1]
        ctx.objtypes[name]=m.group(2);return []
    if ctx.stream=='un':
        m=re.fullmatch(r'\s*(?:this\.)?(\w+)\s*=\s*(?:\([\w.]+\)\s*)?(\w+)\s*',e)
        if m and m.group(2) in ctx.locals and isinstance(ctx.locals[m.group(2)],str) and m.group(1)!=m.group(2):
            rename(ctx,ctx.locals[m.group(2)],m.group(1));return []
        m=re.fullmatch(r'\s*(?:[\w.\[\]]+\.)?(\w+)\s*=\s*Encoding\.(\w+)\.GetString\(\s*(\w+)\s*\).*',e)
        if m and m.group(3) in ctx.byname:
            rename(ctx,m.group(3),m.group(1),{'text':{'Unicode':'utf16','UTF8':'utf8','ASCII':'ascii','Default':'utf8'}.get(m.group(2),m.group(2))})
            return []
        calls=list(UN_RE.finditer(e))
        if calls:
            ln=lhs_name(e)
            for c in calls:
                t=TMAP.get(c.group(2),c.group(2))
                n=uniq(ctx,ln if len(calls)==1 else None)
                it={'n':n,'t':t};items.append(it);ctx.byname[n]=it
                if ln and len(calls)==1:
                    ctx.locals[ln]=n
            return items
        m=re.match(r'\s*(base|[\w.\[\]]+)\s*\.\s*UnMarshal\s*\(\s*\w+\s*\)\s*$',e)
        if m: return sub_struct(m.group(1),ctx)
        m=re.match(r'\s*new\s+([\w.]+)\s*\(\s*\)\s*\.\s*UnMarshal',e)
        if m: return inline_class(m.group(1),ctx,m.group(1))
        if 'UnMarshal' in e or 'unmarshal' in e:
            ctx.issues.append('expr: '+e);items.append({'n':'?','t':'unknown','why':e})
        return items
    else:
        m=re.match(r'\s*(?:return\s+)?(\w+)\s*\.\s*marshal\s*\((.*)\)\s*$',e,re.S)
        if m:
            # may be chained: os.marshal(a).marshal(b)
            args=split_chain(e)
            for a in args:
                it=marshal_arg(a,ctx);items.append(it)
                ab=re.sub(r'^\(\w+\)\s*','',a.strip())
                mm=re.fullmatch(r'(?:this\.)?(\w+)\.(?:Length|Count)',ab)
                if mm: ctx.arrays[mm.group(1)]=it['n']
                else:
                    li=last_ident(ab)
                    if li and it['t'] in SIZE: ctx.locals[li]=it['n']
            ctx.last_scalar=[x for x in items if x.get('t') in SIZE][-1:] or getattr(ctx,'last_scalar',[])
            return items
        m=re.match(r'\s*(base|[\w.\[\]]+)\s*\.\s*Marshal\s*\(\s*\w*\s*\)\s*$',e)
        if m:
            if m.group(1)=='base': return sub_struct('base',ctx)
            return sub_struct(m.group(1),ctx)
        m=re.match(r'\s*(?:[\w.<>]+\s+)?\w+\s*=\s*base\.Marshal\(\)\s*$',e)
        if m: return []
        if re.fullmatch(r'\s*return\s+base\.Marshal\(\)\s*',e): return []
        m=re.fullmatch(r'\s*return\s+([\w.\[\]]+)\.Marshal\(\s*\w*\s*\)\s*',e)
        if m: return sub_struct(m.group(1),ctx)
        if re.search(r'\.marshal\(|Marshal\(',e):
            ctx.issues.append('expr: '+e);items.append({'n':'?','t':'unknown','why':e})
        return items

def split_chain(e):
    out=[];i=0
    for m in re.finditer(r'\.marshal\s*\(',e):
        j=m.end()-1;k=match(e,j,'(',')');out.append(e[j+1:k].strip())
    return out

def marshal_arg(a,ctx):
    a=a.strip()
    m=re.match(r'^\((\w+)\)\s*(.+)$',a)
    if m and m.group(1) in TMAP:
        return {'n':uniq(ctx,last_ident(m.group(2))),'t':TMAP[m.group(1)]}
    if re.fullmatch(r'-?\d+',a): return {'n':uniq(ctx,'const'),'t':'i32','const':int(a)}
    if re.fullmatch(r'-?\d+L',a): return {'n':uniq(ctx,'const'),'t':'i64','const':int(a[:-1])}
    if a in('true','false'): return {'n':uniq(ctx,'const'),'t':'u8','const':int(a=='true')}
    # field path
    parts=re.sub(r'\[[^\]]*\]','',a).split('.')
    t=resolve_path_type(parts,ctx)
    n=uniq(ctx,'_'.join(p for p in parts if p!='this'))
    if t is None:
        ctx.issues.append('marshal type: '+a);return {'n':n,'t':'?'}
    return {'n':n,'t':t}

def last_ident(x):
    ids=re.findall(r'[A-Za-z_]\w*',x);return ids[-1] if ids else None

VEC={'x':'f32','y':'f32','z':'f32','w':'f32'}
def resolve_path_type(parts,ctx):
    parts=[p for p in parts if p!='this']
    cls=ctx.cls;t=None
    for idx,p in enumerate(parts):
        if idx==0 and p in ctx.locals and not isinstance(ctx.locals[p],str):
            pass
        ft=field_type(p,cls) if cls else None
        if ft is None and idx==0 and p in ctx.localtypes if hasattr(ctx,'localtypes') else False:
            ft=ctx.localtypes[p]
        if ft is None:
            if idx==len(parts)-1 and p in VEC and t in('Vector3','Vector2','Quaternion','Vector4'): return 'f32'
            if idx==len(parts)-1 and p=='Length': return 'i32'
            if idx==len(parts)-1 and p=='Count': return 'i32'
            return None
        et=elem_type(ft)
        if idx==len(parts)-1:
            base=et.split('.')[-1]
            if base in TMAP: return TMAP[base]
            if base in ('Vector3','Vector2'): return 'vec3' if base=='Vector3' else 'vec2'
            return 'enum:'+base
        t=et.split('.')[-1];cls=lookup_class(et,ctx.cls)
    return None

def sub_struct(path,ctx):
    if path=='base':
        b=ctx.cls.base
        if b in ('UEGSCmd',None,'object'): return []
        return inline_class(b,ctx,'base',flatten=True)
    name=re.sub(r'\[[^\]]*\]','',path).split('.')[-1]
    tn=ctx.objtypes.get(name) or elem_type(field_type(name,ctx.cls))
    if tn is None:
        ctx.issues.append('substruct type: '+path);return [{'n':name,'t':'unknown','why':'type of '+path}]
    return inline_class(tn,ctx,name)

def inline_class(tn,ctx,name,flatten=False):
    c=lookup_class(tn,ctx.cls)
    if c is None:
        ctx.issues.append('missing class: '+tn)
        return [{'n':name,'t':'missing','class':tn}]
    sub=class_wire(c,ctx.stream)
    if sub is None:
        ctx.issues.append('no method: '+tn);return [{'n':name,'t':'missing','class':tn}]
    its,iss=sub
    ctx.issues+= [tn+': '+x for x in iss]
    if flatten: return its
    return [{'n':uniq(ctx,name),'t':'struct','class':tn,'fields':its}]

_cache={}
def class_wire(c,stream):
    key=(id(c),stream)
    if key in _cache: return _cache[key]
    _cache[key]=([{'n':'?','t':'unknown','why':'recursion'}],['recursion'])
    meth='UnMarshal' if stream=='un' else 'Marshal'
    ms=c.methods.get(meth)
    if not ms:
        b=CLASSES.get(c.base) if c.base else None
        if c.base=='UEGSCmd' or c.base is None and c.name.startswith('UEGS'):
            _cache[key]=([],[]);return _cache[key]
        if b is not None:
            r=class_wire(b,stream);_cache[key]=r;return r
        _cache[key]=None;return None
    body=ms[0][2]
    ctx=Ctx(c,stream)
    ctx.localtypes={}
    try:
        st=parse_stmts(body)
        its=interp(st,ctx)
    except Exception as ex:
        its=[{'n':'?','t':'unknown','why':'parse error '+str(ex)}];ctx.issues.append('parse error')
    _cache[key]=(its,ctx.issues)
    return _cache[key]

def load(dirs):
    for d in dirs:
        for f in sorted(glob.glob(os.path.join(d,'*.cs'))):
            txt=strip_enums(strip_comments(open(f,encoding='utf-8-sig',errors='replace').read()))
            try: parse_classes(txt,None,os.path.basename(f))
            except Exception as ex: print('ERR',f,ex,file=sys.stderr)

if __name__=='__main__':
    if len(sys.argv) < 3:
        sys.exit('usage: cs_wire.py OUT_DIR CLIENT_CS_DIR [more dirs]')
    outdir=sys.argv[1]
    load(sys.argv[2:])
    out={}
    for n,c in sorted(CLASSES.items()):
        if n.startswith('UEGSC2S') and c.ctor_id is not None:
            r=class_wire(c,'m');out[n]={'id':c.ctor_id,'dir':'c2s','wire':r[0] if r else None,'issues':r[1] if r else ['no Marshal']}
        elif n.startswith('UEGSS2C') and c.ctor_id is not None:
            r=class_wire(c,'un');out[n]={'id':c.ctor_id,'dir':'s2c','wire':r[0] if r else None,'issues':r[1] if r else ['no UnMarshal']}
    json.dump(out,open(os.path.join(outdir,'cs_wire.json'),'w'),indent=1); json.dump(ENUMS,open(os.path.join(outdir,'cs_enums.json'),'w'))
    bad=[n for n,v in out.items() if v['issues']]
    print('classes',len(out),'with issues',len(bad))
