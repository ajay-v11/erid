import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const bg='Centred on a pure solid black background (#000000), generous empty space around the whole creature, entire creature visible including all feet, no text, no watermark. ';
const body='An ORIGINAL friendly alien creature made of rough brown-grey stone with deep cracks, flaky layered rock surface and faint teal-green mineral flecks. Anatomy (important): a MEDIUM rounded-pentagon carapace, slightly domed, like a big rough river stone; FIVE THICK, CHUNKY legs attached around its edge, each leg made of two heavy slab-like stone segments almost as wide as a third of the carapace, with a knobbly joint; each leg rises a little above the carapace then bends down steeply to the ground, hugging the body closely, so the creature looks sturdy and compact, not spidery; leg length only about one and a half times the carapace width; each leg ends in a small blunt three-fingered stone hand. No head, no eyes, no mouth, no tail. Not a turtle, not a spider. Pose: standing, one leg lifted with its hand raised in a friendly wave. ';
const S=[
 ['rocky3-3d', bg+body+'Style: high-quality 3D render, matte stone material, soft warm key light and cool rim light, subtle shadow on the ground, premium app mascot.'],
 ['rocky3-plush', bg+body+'Style: cute soft collectible figurine, slightly chunkier proportions but still long arched legs, warm sandstone colour, gentle studio light.'],
 ['rocky3-flat', bg+body+'Style: flat geometric vector illustration, low-poly facets in 4 warm stone tones, crisp edges, minimal, three-quarter view.'],
 ['rocky3-line', bg+body+'Style: minimal single-weight white monoline drawing on black, elegant icon, rounded strokes, view from slightly above so all five legs are visible radially.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1536x1024'};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-200)));res();});};go(2);
});
await Promise.all(S.map(run));
