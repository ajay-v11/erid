# Procedural dark-silk hero textures (fallback when image generation is unavailable).
import numpy as np, sys
from PIL import Image
W,H=1536,1024
y,x=np.mgrid[0:H,0:W].astype(np.float32)
x/=W; y/=W
def tex(name, ramp, seed, ang):
    r=np.random.default_rng(seed)
    p=r.uniform(0,6.28,6)
    c,s=np.cos(ang),np.sin(ang)
    u=x*c+y*s; v=-x*s+y*c
    w=0.22*np.sin(2.3*v+p[0])+0.12*np.sin(4.1*u-1.7*v+p[1])+0.05*np.sin(7.3*v+p[2])
    h=np.sin(5.2*(u+w)+p[3])+0.45*np.sin(9.0*(u+0.7*w)+2.1*v+p[4])+0.18*np.sin(15*(u+0.4*w)+p[5])
    gy,gx=np.gradient(h)
    k=420.0
    n=np.stack([-gx*k,-gy*k,np.ones_like(h)]); n/=np.linalg.norm(n,axis=0)
    L=np.array([0.55,-0.45,0.70]); L/=np.linalg.norm(L)
    V=np.array([0,0,1.0]); Hh=(L+V)/np.linalg.norm(L+V)
    diff=np.clip(np.tensordot(L,n,1),0,1)
    spec=np.clip(np.tensordot(Hh,n,1),0,1)**38
    shade=0.08+0.62*diff**1.6+0.75*spec
    # darker on the left, like the reference cards
    shade*=0.30+0.85*np.clip(x*1.25,0,1)**1.3
    shade=np.clip(shade,0,1)
    stops=np.array([0,.25,.55,.8,1.0])
    cols=np.array(ramp,dtype=np.float32)
    out=np.stack([np.interp(shade,stops,cols[:,i]) for i in range(3)],-1)
    out+=r.normal(0,2.2,out.shape)  # fine grain
    Image.fromarray(np.clip(out,0,255).astype(np.uint8)).save(f'/Users/ajay/code/companion/design/v4/tex/{name}.jpg',quality=86)
T={
 'gold':  [(6,4,2),(48,28,10),(140,88,34),(212,150,72),(255,226,170)],
 'violet':[(5,4,12),(30,22,70),(78,62,170),(150,132,240),(226,218,255)],
 'ember': [(8,3,2),(60,18,8),(168,64,30),(236,128,80),(255,214,186)],
 'ocean': [(2,5,12),(10,30,80),(30,82,190),(92,160,240),(210,236,255)],
 'jade':  [(2,8,6),(8,44,32),(24,120,82),(80,200,150),(206,250,226)],
}
for i,(k,v) in enumerate(T.items()):
    tex(k,v,11+i*7,0.5+0.15*i)
print('done')
