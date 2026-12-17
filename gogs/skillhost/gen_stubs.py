# Generates stubs.s (section skstubs): every gs symbol libskill.so and libtask.so import (nm -D --undefined-only
# without a version, written to undef_all.txt by build.sh) that host.cpp does
# not define gets a stub that logs its name once (-v) and returns 0.
import subprocess,sys
defined=set()
for impl in sys.argv[1:]:
    defined|=set(l.split()[-1] for l in subprocess.run(['nm','--defined-only',impl],capture_output=True,text=True).stdout.splitlines() if len(l.split())>=3)
data={'MAX_SUBOBJECT_LIVING_MSTIME':64,'_ZN4Buff11m_classBuffE':256,'_ZN5UENET6Octets3Rep4nullE':24}
# real typeinfo for the gs classes libskill derives from (dynamic_cast<SkillBuff*> walks it)
rtti={'_ZTI4Buff','_ZTI9Substance','_ZTV4Buff','_ZTV9Substance'}
skip={'_Jv_RegisterClasses','__gmon_start__','pthread_cancel'}
syms=sorted(set(l.strip() for l in open('undef_all.txt') if l.strip() and l.strip() not in skip and l.strip() not in defined))
out=['.section .note.GNU-stack,"",@progbits','.section skstubs,"awx",@progbits','stub_common:','  sub $8,%rsp','  call stub_log','  add $8,%rsp','  xor %eax,%eax','  xor %edx,%edx','  xorps %xmm0,%xmm0','  ret']
strs=[]
for i,s in enumerate(syms):
    if s in data or s in rtti: continue
    out+=[f'.globl {s}',f'.type {s},@function',f'{s}:',f'  lea .Lname{i}(%rip),%rdi','  jmp stub_common']
    strs.append(f'.Lname{i}: .asciz "{s}"')
out.append('.section .rodata'); out+=strs
out.append('.section skstubs,"awx",@progbits')
for s,n in data.items():
    if s in defined: continue
    out+=[f'.globl {s}',f'.type {s},@object',f'.size {s},{n}','.p2align 4',f'{s}:',f'  .zero {n}']
out.append('.section .rodata')
out+=['_ZTS9Substance: .asciz "9Substance"','_ZTS4Buff: .asciz "4Buff"']
out.append('.section skstubs,"awx",@progbits')
out+=['.p2align 4','.globl _ZTI9Substance','.type _ZTI9Substance,@object','.size _ZTI9Substance,16','_ZTI9Substance:',
      '  .quad _ZTVN10__cxxabiv117__class_type_infoE+16','  .quad _ZTS9Substance',
      '.p2align 4','.globl _ZTI4Buff','.type _ZTI4Buff,@object','.size _ZTI4Buff,24','_ZTI4Buff:',
      '  .quad _ZTVN10__cxxabiv120__si_class_type_infoE+16','  .quad _ZTS4Buff','  .quad _ZTI9Substance']
# vtables of the abstract bases: offset-to-top, typeinfo, then slots that log and return 0
for vt,ti,n in (('_ZTV4Buff','_ZTI4Buff',34),('_ZTV9Substance','_ZTI9Substance',8)):
    out+=['.p2align 4',f'.globl {vt}',f'.type {vt},@object',f'.size {vt},{8*(n+2)}',f'{vt}:','  .quad 0',f'  .quad {ti}']
    out+=[f'  .quad {vt}_slot']*n
    out+=[f'{vt}_slot:',f'  lea {vt}_name(%rip),%rdi','  jmp stub_common']
    out+=['.section .rodata',f'{vt}_name: .asciz "{vt} slot"','.section skstubs,"awx",@progbits']
open('stubs.s','w').write('\n'.join(out)+'\n')
print(len(syms),'stubs')
