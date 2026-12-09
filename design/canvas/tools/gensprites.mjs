import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
fs.mkdirSync(cwd+'/sky/sprites',{recursive:true});
const ref=['explorations/night-painterly.png'];
const style='Style: hand-painted gouache illustration like a cel-animated feature film background, soft brush texture, matching the painting style of the reference image. ';
const bg='Isolated on a pure solid black background (#000000), nothing else in the image, no sky colour, no text. ';
const S=[
 ['jet', bg+style+'A single white passenger jet airliner seen from directly below, flying, wings fully spread, four small engines, soft painted shading in pale greys and white, crisp clean silhouette, centred, filling about 60% of the width, pointing to the right.','1536x1024'],
 ['birds', bg+style+'A horizontal row of exactly four small dark charcoal swallow-like birds in flight seen from the side, the SAME bird drawn four times in a smooth wing-flap cycle: wings fully up, wings level, wings fully down, wings level again. Evenly spaced in a single straight row with wide black gaps, identical size, clean silhouettes with subtle soft painted edges.','1536x1024'],
 ['balloon', bg+style+'A single small hot-air balloon with soft warm stripes of coral, cream and dusty teal and a tiny wicker basket, gentle painted highlights, centred.','1024x1536'],
 ['prop', bg+style+'A small cute vintage propeller airplane in cream and dusty coral, seen from the side flying to the right, rounded friendly shapes, centred.','1536x1024'],
];
const run=([name,prompt,size])=>new Promise(res=>{
  const args={prompt,out:`sky/sprites/${name}.png`,quality:'high',size,images:ref};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`img ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/sky/sprites/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-300)));res();});};go(2);
});
await Promise.all(S.map(run));
