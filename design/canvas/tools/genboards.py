import math, random, json
from string import Template
OUT='/private/tmp/claude-501/s/469727809880/scratchpad/canvas2/project/'
B=dict(dawn='/_blob/d7e724c8e13eac3d9ecfc7cf08128206',noon='/_blob/1875d8490e70c488815d72c660c20137',golden='/_blob/5fcecd530d527d79828ac56b5f602b46',night='/_blob/3a81e6acdfde6309f15667b15ca715f1',
 cum='/_blob/d54833e50aa3461ccdce32c023da30d6',wisp='/_blob/c32440ea50443227da9c02d03f883d8f',jet='/_blob/b7251e982e90158c32264487e142f3c3',birds='/_blob/3f30a31ad9607e2eb186f78c6c76d479',balloon='/_blob/16fd32febb26ccd979d7a6afb95cd058',prop='/_blob/d10f805aa9e1c6007d77ab76cb219dd7')
FONTS="""@font-face{font-family:'Gambetta';src:url(/_blob/a6883a5034719ae82f2f285179f50f39) format('woff2');font-weight:400;font-style:normal}
@font-face{font-family:'Gambetta';src:url(/_blob/86ae41a1342008b224a535f770ad8485) format('woff2');font-weight:400;font-style:italic}
@font-face{font-family:'General Sans';src:url(/_blob/1a46aafb7ede16108365e0befa20a97f) format('woff2');font-weight:400}
@font-face{font-family:'General Sans';src:url(/_blob/0f4e7a920b84824314877b5784a4f13f) format('woff2');font-weight:500}
@font-face{font-family:'General Sans';src:url(/_blob/6481d3bb899243fd19d02979d8c45ae0) format('woff2');font-weight:600}"""
WAKE,SLEEP=390,1410
AW,AH=358,156; X0,X1,BASE,APEX=14,AW-14,AH-30,20
def pt(t): return (X0+t*(X1-X0), BASE-(BASE-APEX)*math.sin(math.pi*t))
def tof(m): return min(1,max(0,(m-WAKE)/(SLEEP-WAKE)))
def path(a,b):
    return ''.join(('M' if i==0 else 'L')+'%.1f %.1f'%pt(a+(b-a)*i/48) for i in range(49))
TASKS=[('BFS & DFS, 3 problems','Graphs','DSA · Graphs','7:30a',450,'#7B6CF6','dsa'),
 ('Revise topological sort','Topo sort','DSA · 15 min','4:00p',960,'#7B6CF6','dsa'),
 ('Push day','Push day','Gym · moved from yesterday','7:15p',1155,'#F2643F','gym'),
 ('Read 20 pages','Read','Life · before bed','9:30p',1290,'#1E9E70','read')]
random.seed(7)
def stars(n,maxy):
    return ','.join('%dpx %dpx 0 %s rgba(255,255,255,%.2f)'%(random.randint(4,386),random.randint(4,maxy),random.choice(['0','0','0.5px','1px']),random.uniform(.45,1)) for _ in range(n))
PLANE_SVG='<svg width="{w}" height="{h}" viewBox="0 0 26 18" aria-hidden="true"><path d="M25 8.5 1 1l5 7.5z" fill="#FFFFFF"/><path d="M25 8.5 1 16l5-7.5z" fill="#DCE3F2"/><path d="M25 8.5H6l-2 3.5z" fill="#AEBBDA"/></svg>'
BOARDS={
 'dawn':dict(file='HomeDawn.dc.html',title='Home · dawn 7:05 am',now=425,done=[],greet='Good morning',sub='A fresh one. Four things, no rush.',date='Tuesday, 8 Dec',wx='17° · Clear',night=False,
   note='Slept well? I kept the morning light: one graph set, then breakfast.',
   tint='linear-gradient(180deg, rgba(255,190,150,0) 40%, rgba(255,170,120,.18))',
   clouds=[('wisp',-40,120,330,150,.85,'sepia(.5) saturate(1.6) hue-rotate(-20deg) brightness(1.05)',70),('wisp',170,250,300,130,.7,'sepia(.6) saturate(1.8) hue-rotate(-25deg)',90)],
   flyers='birds'),
 'noon':dict(file='HomeMidday.dc.html',title='Home · midday 12:40 pm',now=760,done=[0],greet='Good afternoon',sub='Morning done. Three left, all light.',date='Tuesday, 8 Dec',wx='27° · Few clouds',night=False,
   note='Nice work on graphs. Topo sort is a quick 15 minute revision after lunch.',
   tint='none',
   clouds=[('cum',150,170,330,220,.95,'none',60),('wisp',-60,90,280,120,.75,'none',80),('cum',-120,250,260,170,.8,'brightness(1.03)',75)],
   flyers='jet balloon'),
 'golden':dict(file='HomeGolden.dc.html',title='Home · golden hour 5:20 pm',now=1040,done=[0,1],greet='Good evening',sub='Two left. Push day is next.',date='Tuesday, 8 Dec',wx='24° · Clear',night=False,
   note='Gym slipped yesterday, so I moved push day here and kept Thursday light.',
   tint='linear-gradient(180deg, rgba(255,170,90,0), rgba(255,150,80,.12))',
   clouds=[('cum',170,150,300,200,.9,'sepia(.55) saturate(2.2) hue-rotate(-18deg) brightness(.98)',65),('wisp',-50,230,300,130,.8,'sepia(.6) saturate(2) hue-rotate(-22deg)',85)],
   flyers='prop'),
 'night':dict(file='HomeNight.dc.html',title='Home · night 10:20 pm',now=1340,done=[0,1,2],greet='Winding down',sub='Three of four done. A good day.',date='Tuesday, 8 Dec',wx='19° · Clear',night=True,
   note='Want to plan tomorrow now? It takes about thirty seconds.',
   tint='none',
   clouds=[('wisp',150,200,300,130,.45,'brightness(.32) saturate(.6)',90)],
   flyers='nightjet meteor fireflies'),
}
def flyers(kind):
    h=''
    if 'birds' in kind:
        bs=''.join('<div class="bird" style="position: absolute; left: %dpx; top: %dpx; animation-delay: -%.2fs"></div>'%(x,y,d) for x,y,d in [(0,10,0),(-30,-6,.13),(-34,26,.31),(-62,-18,.22),(-66,38,.05),(-94,4,.4)])
        h+='<div class="flock" aria-hidden="true">'+bs+'</div>'
    if 'jet' in kind and 'nightjet' not in kind:
        h+='<div class="jetpath" aria-hidden="true"><div class="trail" style="top: 9px"></div><div class="trail" style="top: 17px"></div><img src="%s" alt="" style="position: absolute; right: 0; top: 0; width: 34px"></div>'%B['jet']
    if 'balloon' in kind:
        h+='<img class="balloon" src="%s" alt="" aria-hidden="true">'%B['balloon']
    if 'prop' in kind:
        h+='<img class="prop" src="%s" alt="" aria-hidden="true">'%B['prop']
    if 'nightjet' in kind:
        h+='<div class="jetpath night" aria-hidden="true"><img src="%s" alt="" style="position: absolute; right: 0; top: 0; width: 30px; filter: brightness(.3) saturate(.5)"></div>'%B['jet']
    if 'meteor' in kind:
        h+='<div class="meteor" aria-hidden="true"></div>'
    if 'fireflies' in kind:
        for i,(x,y) in enumerate([(22,600),(366,520),(30,744),(360,700),(196,752),(352,600),(14,420),(374,440)]):
            h+='<div class="fly" aria-hidden="true" style="left: %dpx; top: %dpx; animation-delay: -%.1fs, -%.1fs"></div>'%(x,y,i*0.9,i*1.7)
    return h
CSS=Template("""body{margin:0}
$FONTS
.sky{position:absolute;inset:0;background:url($PLATE) center/cover no-repeat}
.cl{position:absolute;background-position:center;background-size:contain;background-repeat:no-repeat;animation:drift var(--d) ease-in-out infinite alternate}
.cl-cum{background-image:url($CUM)}
.cl-wisp{background-image:url($WISP)}
@keyframes drift{from{transform:translateX(-14px)}to{transform:translateX(18px)}}
.glass{background:rgba(9,12,26,.44);-webkit-backdrop-filter:blur(20px) saturate(1.2);backdrop-filter:blur(20px) saturate(1.2);border:1px solid rgba(255,255,255,.12)}
.mono{font-family:'Geist Mono',ui-monospace,monospace;font-weight:500}
.bird{width:26px;height:29px;background:url($BIRDS) 0 0/104px 29px no-repeat;animation:flap .55s steps(4) infinite}
@keyframes flap{to{background-position:-104px 0}}
.flock{position:absolute;left:0;top:150px;animation:across 28s linear infinite;animation-delay:-6s}
@keyframes across{from{transform:translate(-80px,20px)}to{transform:translate(500px,-30px)}}
.jetpath{position:absolute;left:0;top:78px;width:240px;height:26px;animation:jet 46s linear infinite;animation-delay:-14s}
.jetpath.night{top:110px;width:30px;animation-duration:52s;animation-delay:-20s}
.jetpath.night::before,.jetpath.night::after{content:'';position:absolute;width:4px;height:4px;border-radius:50%;top:2px;right:16px;background:#FF5A5A;box-shadow:0 0 8px 2px rgba(255,80,80,.8);animation:blink 1.2s steps(1) infinite}
.jetpath.night::after{top:20px;background:#5CFF9A;box-shadow:0 0 8px 2px rgba(80,255,150,.8);animation-delay:-.6s}
@keyframes blink{50%{opacity:.25}}
.trail{position:absolute;right:24px;height:2px;width:210px;border-radius:2px;background:linear-gradient(90deg,rgba(255,255,255,0),rgba(255,255,255,.75))}
@keyframes jet{from{transform:translate(-260px,10px) rotate(-4deg)}to{transform:translate(420px,-26px) rotate(-4deg)}}
.balloon{position:absolute;left:300px;top:210px;width:28px;animation:bob 7s ease-in-out infinite alternate}
@keyframes bob{from{transform:translate(0,0) rotate(-2deg)}to{transform:translate(-26px,-10px) rotate(2deg)}}
.prop{position:absolute;left:0;top:118px;width:54px;animation:prop 24s linear infinite;animation-delay:-8s}
@keyframes prop{0%{transform:translate(-70px,0) rotate(0)}25%{transform:translate(60px,-8px) rotate(-3deg)}50%{transform:translate(190px,4px) rotate(2deg)}75%{transform:translate(320px,-6px) rotate(-2deg)}100%{transform:translate(460px,0) rotate(0)}}
.stars,.stars2{position:absolute;left:0;top:0;width:1px;height:1px;border-radius:50%;background:transparent}
.stars{box-shadow:$STARS1;animation:tw 4s ease-in-out infinite alternate}
.stars2{box-shadow:$STARS2;animation:tw 2.6s ease-in-out infinite alternate-reverse}
@keyframes tw{from{opacity:1}to{opacity:.45}}
.meteor{position:absolute;left:250px;top:40px;width:110px;height:1.5px;background:linear-gradient(90deg,rgba(255,250,235,.95),rgba(255,250,235,0));transform-origin:left center;opacity:0;animation:meteor 9s ease-out infinite;animation-delay:-3s}
@keyframes meteor{0%,86%{opacity:0;transform:rotate(152deg) translateX(0)}88%{opacity:1}96%{opacity:0;transform:rotate(152deg) translateX(-150px)}100%{opacity:0}}
.fly{position:absolute;width:4px;height:4px;border-radius:50%;background:#FFEFA0;box-shadow:0 0 10px 4px rgba(255,234,140,.55);animation:float 9s ease-in-out infinite alternate,glow 3.2s ease-in-out infinite}
@keyframes float{from{transform:translate(0,0)}to{transform:translate(14px,-22px)}}
@keyframes glow{0%,100%{opacity:.1}50%{opacity:1}}
.mascot{animation:mbob 3.2s ease-in-out infinite}
@keyframes mbob{50%{transform:translateY(-3px) rotate(-6deg)}}
.check{transition:transform .25s cubic-bezier(.2,.8,.2,1.4)}
.check:active{transform:scale(.88)}
.launch{position:absolute;z-index:60;pointer-events:none;animation:launch 1.4s cubic-bezier(.45,.05,.35,1) forwards}
@keyframes launch{0%{transform:translate(0,0) rotate(-10deg) scale(1.2);opacity:1}35%{transform:translate(140px,-120px) rotate(-40deg) scale(1.05)}100%{transform:translate(360px,-470px) rotate(-30deg) scale(.55);opacity:.9}}
.sun{position:absolute;width:30px;height:30px;margin:-15px 0 0 -15px;border-radius:50%;background:radial-gradient(circle,#FFFDF4 0 45%,rgba(255,236,190,.9) 60%,rgba(255,220,160,0) 72%);box-shadow:0 0 40px 18px rgba(255,226,170,.45),0 0 120px 60px rgba(255,214,150,.22)}
.moon{position:absolute;width:24px;height:24px;margin:-12px 0 0 -12px;border-radius:50%;background:#F3EEDD;box-shadow:inset -7px 1px 0 0 rgba(22,30,66,.88),0 0 26px 8px rgba(220,228,255,.22)}
""")
def board(key,c):
    t=tof(c['now']); sx,sy=pt(t)
    gl= 'linear-gradient(155deg,rgba(255,255,255,.16),rgba(255,255,255,.04) 55%,rgba(255,255,255,.09)),rgba(12,16,38,.46)' if c['night'] else 'linear-gradient(155deg,rgba(255,255,255,.55),rgba(255,255,255,.3) 55%,rgba(255,255,255,.42))'
    css=CSS.substitute(FONTS=FONTS,PLATE=B['night' if key=='night' else key],CUM=B['cum'],WISP=B['wisp'],BIRDS=B['birds'],GLASS=gl,GBORDER='rgba(255,255,255,.16)' if c['night'] else 'rgba(255,255,255,.5)',STARS1=stars(70,470) if c['night'] else 'none',STARS2=stars(40,420) if c['night'] else 'none')
    ink='#F4F6FB'; muted='#D3D8E4'
    clouds=''.join('<div class="cl cl-%s" aria-hidden="true" style="left: %dpx; top: %dpx; width: %dpx; height: %dpx; opacity: %s; filter: %s; --d: %ds"></div>'%cl for cl in c['clouds'])
    body_sky=('<div class="stars" aria-hidden="true"></div><div class="stars2" aria-hidden="true"></div>' if c['night'] else '')
    body_sky+=('<div style="position: absolute; inset: 0; background: %s"></div>'%c['tint'] if c['tint']!='none' else '')
    orb=('<div class="moon" style="left: %.1fpx; top: %.1fpx"></div>' if c['night'] else '<div class="sun" style="left: %.1fpx; top: %.1fpx"></div>')%(sx,sy)
    ticks=''
    for m in (397,1053):
        x,y=pt(tof(m)); ticks+='<div aria-hidden="true" style="position: absolute; left: %.1fpx; top: %.1fpx; width: 1px; height: 7px; background: rgba(255,255,255,.7)"></div>'%(x,y+5)
    tasks=[dict(title=a,short=b,meta=m,time=tm,at=at,c=col,kind=k,x=round(pt(tof(at))[0],1),y=round(pt(tof(at))[1],1),done=i in c['done']) for i,(a,b,m,tm,at,col,k) in enumerate(TASKS)]
    tpl=open('/private/tmp/claude-501/s/469727809880/scratchpad/home-tpl.html').read()
    rep=dict(TITLE=c['title'],CSS=css,PAST=path(0,t),FUTURE=path(t,1),CLOUDS=clouds,SKYEXTRA=body_sky,ORB=orb,TICKS=ticks,FLYERS=flyers(c['flyers']),INK=ink,MUTED=muted,
             DATE=c['date'],WX=c['wx'],GREET=c['greet'],SUB=c['sub'],NOTE=c['note'],TASKS=json.dumps(tasks),NOW=str(c['now']),
             PLANE_BIG=PLANE_SVG.format(w=26,h=18),PLANE_FLY=PLANE_SVG.format(w=30,h=21),
             ACTIVE_BG='rgba(255,255,255,.16)',DIV='rgba(255,255,255,.10)',
             RING='rgba(255,255,255,.55)')
    s=Template(tpl).substitute(rep)
    open(OUT+c['file'],'w').write(s)
for k,c in BOARDS.items(): board(k,c)
print('ok')
