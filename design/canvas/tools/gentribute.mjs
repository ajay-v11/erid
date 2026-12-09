import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const base='Cinematic tribute to the Astrophage spacewalk scene from Project Hail Mary, matching the mood of the first reference image: an astronaut in a white EVA suit seen from behind, standing on the curved, ribbed metal hull of the Hail Mary spacecraft in the lower part of the frame, looking up into a vast glowing cloud of Astrophage: thousands of tiny glowing magenta-red specks and soft out-of-focus bokeh orbs of different sizes, deep crimson and wine-dark space, the whole scene bathed in infrared magenta-pink light, filmic grain, shallow depth of field, awe and quiet. Vertical composition, upper 55% mostly glowing particles and darkness (room for text), lower part the hull. No text, no logos. ';
const S=[
 ['tribute-a', base, ['brand/ref/21-astrophage.png']],
 ['tribute-b', base+'Beside the astronaut on the hull stands Rocky, the five-legged rock alien from the second reference image (shield-shaped carapace with vent holes, plank legs, teal patches), smaller than the astronaut, one claw raised toward the glow.', ['brand/ref/21-astrophage.png','brand/ref/11.png']],
];
const run=([name,prompt,images])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1024x1536',images};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-300)));res();});};go(2);
});
await Promise.all(S.map(run));
