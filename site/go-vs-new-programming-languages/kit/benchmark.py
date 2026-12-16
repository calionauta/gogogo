import subprocess, time, statistics, shutil, os, re
import os
F=os.environ.get('FIRE','fire'); G=os.environ.get('GIG','gig'); L=os.environ.get('GIG_LIB','lib')
def sh(c): 
    r=subprocess.run(c,capture_output=True,text=True)
    if r.returncode and 'inconclusive' in r.stderr:
        print('  (Fire: inconclusive, retried)'); r=subprocess.run(c,capture_output=True,text=True)
    if r.returncode: raise SystemExit(f"{c}\n{r.stdout}{r.stderr}")
    return r.stdout+r.stderr
gig=lambda m,o: [G,'build-exe','--zig-lib-dir',L,'-O',m,f'-femit-bin={o}','kernel.gig']
builds={
 'C -O0':(['gcc','-O0','kernel.c','-o','c0'],'kernel.c'),
 'C -O3':(['gcc','-O3','kernel.c','-o','c3'],'kernel.c'),
 'Go noopt':(['go','build','-gcflags=all=-N -l','-o','go0','kernel.go'],'kernel.go'),
 'Go':(['go','build','-o','go1','kernel.go'],'kernel.go'),
 'Fire dev':([F,'build','kernel.fire','-o','f0'],'kernel.fire'),
 'Fire release':([F,'build','--release','kernel.fire','-o','f1'],'kernel.fire'),
 'Gig Debug':(gig('Debug','g0'),'kernel.gig'),
 'Gig ReleaseFast':(gig('ReleaseFast','g1'),'kernel.gig'),
}
print("BUILD (median of 5 rebuilds after a source edit, seconds)")
for k,(c,src) in builds.items():
    orig=open(src).read(); ts=[]
    cm={'kernel.fire':'--'}.get(src,'//')
    for i in range(6):
        open(src,'w').write(orig+f"{cm} edit {k} {i} {time.time()}\n")
        t=time.perf_counter(); sh(c); ts.append(time.perf_counter()-t)
    open(src,'w').write(orig)
    print(f"{k:18s} first={ts[0]:.3f} median={statistics.median(ts[1:]):.3f}")
runs={'C -O0':['./c0'],'C -O3':['./c3'],'Go noopt':['./go0','100000000'],'Go':['./go1','100000000'],'Fire dev':['./f0'],'Fire release':['./f1'],'Gig Debug':['./g0'],'Gig ReleaseFast':['./g1']}
res={k:[] for k in runs}
for i in range(11):
    for k,c in runs.items():
        t=time.perf_counter(); o=sh(c); res[k].append(time.perf_counter()-t)
        assert '543073857' in o,(k,o)
print("RUN (11 interleaved runs)")
for k,v in res.items():
    m=statistics.median(v); print(f"{k:18s} median={m:.3f}s  Mops={100/m:.0f}  min={min(v):.3f} max={max(v):.3f}")
