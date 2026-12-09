# Validate v4 boards: format rules + v4 visual bans.
import re, glob, os, sys
emoji=re.compile('[\U0001F300-\U0001FAFF☀-➿]')
bad_fmt=['<iframe','<object','<embed','data:image','data:font','innerHTML','appendChild','http://']
bad_v4=['backdrop-filter: blur(20px)','class="stars"','.stars{','Bloom','topGlow','border-radius: 24px','border-radius: 999px','#090C1A','#FF9A8B','filter: blur(30px)']
ok=True
for p in sorted(glob.glob((sys.argv[1] if len(sys.argv)>1 else '/Users/ajay/code/companion/design/v4/boards')+'/*.dc.html')):
    s=open(p).read(); n=os.path.basename(p); probs=[]
    if '<script src="./support.js"></script>' not in s: probs.append('support.js line')
    if not re.search(r'"\$preview":\{"width":\d+,"height":\d+\}',s): probs.append('no $preview')
    if '"theme":{"editor":"enum"' not in s: probs.append('no theme tweak')
    if s.count('<helmet>')!=s.count('</helmet>') or s.count('<style>')!=s.count('</style>'): probs.append('unclosed helmet/style')
    probs+=['has '+b for b in bad_fmt if b in s]
    if 'https://' in s.replace('https://fonts.googleapis.com/css2',''): probs.append('external https')
    if emoji.search(s): probs.append('emoji')
    if 'onInput=' in s: probs.append('onInput')
    probs+=['v3 leftover: '+b for b in bad_v4 if b in s]
    m=re.search(r'"\$preview":\{"width":(\d+),"height":(\d+)\}',s)
    print(('OK   ' if not probs else 'FAIL ')+n, m.groups() if m else '', '; '.join(probs))
    ok&=not probs
sys.exit(0 if ok else 1)
