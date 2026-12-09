import json, re, os, glob, shutil
R='/private/tmp/claude-501/s/469727809880/scratchpad/round2/'
OUT=R+'out/project/'; os.makedirs(OUT,exist_ok=True)
groups={
 'rituals-evening':['EveningHome','EveningReview','MoodB','EveningPlan','Reminder'],
 'rituals-review':['WeekCheckin','WeekReview','WeekPlan','MonthReview','MonthSet','PhaseCreate','PhaseEnd'],
 'plans':['Plans','GoalDSA','GoalFitness','QuickAdd','TaskSheet','RoadmapEdit'],
 'agent':['Chat','AgentMemory','Persona','Settings','DesktopHome'],
}
problems=[]; sizes={}; titles={}
emoji=re.compile('[\U0001F300-\U0001FAFF☀-➿]')
for g,names in groups.items():
    for n in names:
        p=R+g+'/'+n+'.dc.html'
        if not os.path.exists(p): problems.append('MISSING '+p); continue
        s=open(p).read()
        m=re.search(r'"\$preview":\{"width":(\d+),"height":(\d+)\}',s)
        if not m: problems.append(n+': no $preview'); continue
        sizes[n]=(int(m.group(1)),int(m.group(2)))
        t=re.search(r'<title>(.*?)</title>',s); titles[n]=t.group(1) if t else n
        if '<script src="./support.js"></script>' not in s: problems.append(n+': support.js line')
        for bad in ['<iframe','<object','<embed','data:image','data:font','innerHTML','appendChild','http://','https://']:
            if bad in s.replace('https://fonts.googleapis.com/css2',''): problems.append(n+': contains '+bad)
        if emoji.search(s): problems.append(n+': emoji '+repr(emoji.search(s).group()))
        if 'onInput=' in s: problems.append(n+': onInput')
        shutil.copy(p,OUT+n+'.dc.html')
print('\n'.join(problems) or 'no problems')
json.dump({'sizes':sizes,'titles':titles},open(R+'meta.json','w'),indent=1)
