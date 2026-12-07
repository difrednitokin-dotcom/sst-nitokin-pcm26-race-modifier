import struct, pathlib
p=pathlib.Path('app.ico').read_bytes(); count=struct.unpack_from('<H',p,4)[0]; items=[]; group=bytearray(p[:6]);
for i in range(count):
    a=6+16*i; w,h,c,res,planes,bpp,sz,off=struct.unpack_from('<BBBBHHII',p,a)
    items.append((i+1,p[off:off+sz])); group.extend(struct.pack('<BBBBHHIH',w,h,c,res,planes,bpp,sz,i+1))
tree={3:{i:{1033:d} for i,d in items},14:{1:{1033:bytes(group)}}}
buf=bytearray(); leaves=[]; rel=[]
def alloc(n):
    o=len(buf);buf.extend(b'\0'*n);return o
def put(o,fmt,*a):struct.pack_into(fmt,buf,o,*a)
def node(t):
    off=alloc(16+8*len(t));put(off+14,'<H',len(t))
    for j,(key,v) in enumerate(sorted(t.items())):
        e=off+16+8*j;put(e,'<I',key)
        if isinstance(v,dict):dest=node(v)|0x80000000
        else:dest=alloc(16);leaves.append((dest,v))
        put(e+4,'<I',dest)
    return off
node(tree)
for o,data in leaves:
    alloc((-len(buf))%4); start=alloc(len(data));buf[start:start+len(data)]=data;put(o,'<IIII',start,len(data),0,0);rel.append(o)
alloc((-len(buf))%4)
# AMD64 COFF resource object: one .rsrc section, section-relative relocations.
raw=20+40; reloc=raw+len(buf); sym=reloc+10*len(rel)
header=struct.pack('<HHIIIHH',0x8664,1,0,sym,1,0,0)
section=struct.pack('<8sIIIIIIHHI',b'.rsrc\0\0\0',0,0,len(buf),raw,reloc,0,len(rel),0,0x40000040)
reloc_data=b''.join(struct.pack('<IIH',o,0,3) for o in rel)
symbol=struct.pack('<8sIhHBB',b'.rsrc\0\0\0',0,1,0,3,0)
pathlib.Path('resource_windows_amd64.syso').write_bytes(header+section+buf+reloc_data+symbol+struct.pack('<I',4))
