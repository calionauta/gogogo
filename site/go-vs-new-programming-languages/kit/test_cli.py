import subprocess, sys
M=2**64-1
def ref(b):
    if not b: return (0,b"sum=0 max=0 n=0\n",b"")
    s=b[:-1] if b.endswith(b"\n") else b
    tot=mx=n=0
    for i,l in enumerate(s.split(b"\n"),1):
        if not l or any(c not in b"0123456789" for c in l) or int(l)>M or tot+int(l)>M: return (2,b"",b"error: line %d\n"%i)
        tot+=int(l); mx=max(mx,int(l)); n+=1
    return (0,b"sum=%d max=%d n=%d\n"%(tot,mx,n),b"")
cases=[b"1\n2\n3\n",b"",b"5",b"18446744073709551615\n",b"18446744073709551616\n",b"18446744073709551615\n1\n",b"1\nabc\n",b"1\n\n2\n",b"-1\n",b"1\r\n",b" 1\n",b"007\n",b"1\x00\n",b"\n",b"+1\n",b"1_000\n",b"".join(b"%d\n"%i for i in range(100000))]
failed = False
for exe in sys.argv[1:]:
    fails=[]
    for c in cases:
        r=subprocess.run([exe],input=c,capture_output=True,timeout=10)
        if (r.returncode,r.stdout,r.stderr)!=ref(c): fails.append((c[:30],r.returncode,r.stdout[:60],r.stderr[:80]))
    print(exe,f"{len(cases)-len(fails)}/{len(cases)}",fails[:6])
    failed = failed or bool(fails)
sys.exit(1 if failed else 0)
