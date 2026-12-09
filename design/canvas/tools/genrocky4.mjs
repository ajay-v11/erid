import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const bg='Centred on a pure solid black background (#000000), generous empty space around the whole creature, entire creature visible including all feet, no text, no watermark. ';
const body='A friendly alien creature made of brown sandstone-like rock with fine cracks. Anatomy (important, follow exactly): the body is a TALL carapace shaped like a heraldic shield or inverted trapezoid, wider at the top and narrowing to a blunt point at the bottom, taller than it is wide, built from a few large flat rock plates; on the front plates there are two small clusters of round dark vent holes; FIVE legs attach high on the sides of the carapace; each leg is made of two LONG, FLAT, PLANK-LIKE rock segments (thick slabs, not round tubes), the upper segment going out and slightly up from the shoulder, the lower segment dropping straight down to the ground; leg length about twice the height of the carapace, so the body hangs suspended between the legs; small glossy teal-green glassy mineral patches at the joints and on the plates; each leg ends in a small claw of three short pointed rock fingers. No head, no eyes, no mouth, no tail. Pose: standing on four legs, the fifth leg raised high with its claw up in a cheerful greeting. ';
const S=[
 ['rocky4-3d', bg+body+'Style: high-quality 3D render, matte sandstone material, soft warm key light and cool rim light, subtle shadow on the ground, premium app mascot.'],
 ['rocky4-plush', bg+body+'Style: cute soft collectible figurine, slightly chunkier proportions but still long arched legs, warm sandstone colour, gentle studio light.'],
 ['rocky4-flat', bg+body+'Style: flat geometric vector illustration, low-poly facets in 4 warm stone tones, crisp edges, minimal, three-quarter view.'],
 ['rocky4-line', bg+body+'Style: clean flat cartoon illustration with bold black outlines and flat warm-brown fills, teal mineral patches, simple shading, like a friendly animated-series character, three-quarter front view.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1536x1024'};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-200)));res();});};go(2);
});
await Promise.all(S.map(run));
