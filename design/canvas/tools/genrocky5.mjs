import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const ref=['brand/ref/13.png','brand/ref/11.png'];
const base='Draw Rocky, the five-legged rock-skinned alien from Project Hail Mary, matching the reference images exactly in anatomy: tall shield-shaped carapace narrowing at the bottom, built from flat rock plates, clusters of round vent holes on the front, five long flat plank-like jointed legs attached high on the sides, body suspended between them, teal-green glassy mineral patches, small three-pronged claws, no head, no eyes. One leg raised in a happy wave. Full body visible, centred on a pure solid black background (#000000), plenty of empty space, no text. ';
const S=[
 ['rocky5-3d', base+'Style: high-quality 3D render, realistic matte sandstone material, soft warm key light and cool rim light, like a premium app mascot.'],
 ['rocky5-cartoon', base+'Style: clean flat cartoon with bold black outlines and flat brown fills with teal patches, like the first reference image.'],
 ['rocky5-plush', base+'Style: cute soft collectible figurine version, slightly rounded, warm studio light.'],
 ['rocky5-icon', base+'Style: simplified flat icon, minimal shapes, warm brown and teal, no outlines, readable at small size.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1536x1024',images:ref};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-200)));res();});};go(2);
});
await Promise.all(S.map(run));
