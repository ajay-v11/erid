import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const bg='Centred on a pure solid black background (#000000), generous empty space around the whole creature, entire creature visible including all feet, no text, no watermark. ';
const body='An ORIGINAL friendly alien creature made of rough brown-grey stone with fine cracks and faint teal-green mineral flecks. Anatomy (important): a SMALL rounded-pentagon carapace, slightly domed, flat underneath, about the size of a fist relative to the legs, held HIGH in the middle; FIVE LONG jointed legs radiating evenly from the carapace edge, each leg first arching UP above the carapace and then bending DOWN steeply to the ground, like a harvestman spider; each leg is two long thick stone segments with a knobbly joint, and ends in a small three-fingered stone hand touching the ground; legs are roughly three times as long as the carapace is wide. No head, no eyes, no mouth, no tail. Looks nothing like a turtle or tortoise. Pose: standing, one leg lifted with the hand raised as if waving hello. ';
const S=[
 ['rocky2-3d', bg+body+'Style: high-quality 3D render, matte stone material, soft warm key light and cool rim light, subtle shadow on the ground, premium app mascot.'],
 ['rocky2-plush', bg+body+'Style: cute soft collectible figurine, slightly chunkier proportions but still long arched legs, warm sandstone colour, gentle studio light.'],
 ['rocky2-flat', bg+body+'Style: flat geometric vector illustration, low-poly facets in 4 warm stone tones, crisp edges, minimal, three-quarter view.'],
 ['rocky2-line', bg+body+'Style: minimal single-weight white monoline drawing on black, elegant icon, rounded strokes, view from slightly above so all five legs are visible radially.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1536x1024'};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-200)));res();});};go(2);
});
await Promise.all(S.map(run));
