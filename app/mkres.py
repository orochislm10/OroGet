import struct,sys
png=open(sys.argv[1],'rb').read()
man=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?><assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware><dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness></windowsSettings></application></assembly>'''
grp=struct.pack('<HHH',0,1,1)+struct.pack('<BBBBHHIH',0,0,0,0,1,32,len(png),1)
res=[(3,1,png),(14,1,grp),(24,1,man)]  # icon, icon group, manifest
n=len(res);D=lambda c:struct.pack('<IIHHHH',0,0,0,0,0,c)
off_t=16+8*n;off_l=off_t+24*n;off_e=off_l+24*n;off_d=off_e+16*n
root=D(n);types=names=ents=data=b'';rel=[]
for i,(t,name,b) in enumerate(res):
    root+=struct.pack('<II',t,0x80000000|(off_t+24*i));types+=D(1)+struct.pack('<II',name,0x80000000|(off_l+24*i));names+=D(1)+struct.pack('<II',1033,off_e+16*i)
    rel.append(off_e+16*i);ents+=struct.pack('<IIII',off_d+len(data),len(b),0,0);data+=b+b'\0'*(-len(b)%8)
sec=root+types+names+ents+data
o=struct.pack('<HHIIIHH',0x8664,1,0,60+len(sec)+10*n,1,0,0)+b'.rsrc\0\0\0'+struct.pack('<IIIIIIHHI',0,0,len(sec),60,60+len(sec),0,n,0,0x40000040)+sec
o+=b''.join(struct.pack('<IIH',r,0,3) for r in rel)+b'.rsrc\0\0\0'+struct.pack('<IhHBB',0,1,0,3,0)+struct.pack('<I',4)
open(sys.argv[2],'wb').write(o)
