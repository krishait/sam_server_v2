# Generates stubs.s (section skstubs): every gs symbol libskill.so and libtask.so import (nm -D --undefined-only
# without a version, written to undef_all.txt by build.sh) that host.cpp does
# not define gets a stub that logs its name once (-v) and returns 0.
import subprocess,sys
defined=set()
for impl in sys.argv[1:]:
    defined|=set(l.split()[-1] for l in subprocess.run(['nm','--defined-only',impl],capture_output=True,text=True).stdout.splitlines() if len(l.split())>=3)
data={'MAX_SUBOBJECT_LIVING_MSTIME':64,'_ZN4Buff11m_classBuffE':256,'_ZTI4Buff':64,'_ZTI9Substance':64,'_ZTV4Buff':1024,'_ZTV9Substance':256,'_ZN5UENET6Octets3Rep4nullE':24}
skip={'_Jv_RegisterClasses','__gmon_start__','pthread_cancel'}
syms=sorted(set(l.strip() for l in open('undef_all.txt') if l.strip() and l.strip() not in skip and l.strip() not in defined))
out=['.section .note.GNU-stack,"",@progbits','.section skstubs,"awx",@progbits','stub_common:','  sub $8,%rsp','  call stub_log','  add $8,%rsp','  xor %eax,%eax','  xor %edx,%edx','  xorps %xmm0,%xmm0','  ret']
strs=[]
for i,s in enumerate(syms):
    if s in data: continue
    out+=[f'.globl {s}',f'.type {s},@function',f'{s}:',f'  lea .Lname{i}(%rip),%rdi','  jmp stub_common']
    strs.append(f'.Lname{i}: .asciz "{s}"')
out.append('.section .rodata'); out+=strs
out.append('.section skstubs,"awx",@progbits')
for s,n in data.items():
    if s in defined: continue
    out+=[f'.globl {s}',f'.type {s},@object',f'.size {s},{n}','.p2align 4',f'{s}:',f'  .zero {n}']
open('stubs.s','w').write('\n'.join(out)+'\n')
print(len(syms),'stubs')
