import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const bg='Centred on a pure solid black background (#000000), generous empty space around it, no text, no letters, no watermark. ';
const rocky='An ORIGINAL friendly mascot character: a small creature whose body is a single faceted grey-brown stone (like a carved pebble with flat facets and fine cracks) with five stubby jointed stone legs spreading out radially from under the body, no eyes, no mouth, expressive only through posture, one leg raised in a cheerful wave. Cute, compact, lovable, premium. ';
const S=[
 ['rocky-3d', bg+rocky+'Style: soft 3D render like a premium fintech app illustration, matte stone material with subtle warm rim light, gentle shadow, slight glossy highlights on facets.'],
 ['rocky-clay', bg+rocky+'Style: handmade clay / stop-motion figurine look, warm sandstone colour with faint teal mineral veins, soft studio light.'],
 ['rocky-flat', bg+rocky+'Style: flat geometric vector illustration, low-poly facets in 4 tones of warm grey, crisp edges, minimal, icon-like, no gradients.'],
 ['rocky-line', bg+rocky+'Style: minimal single-weight white line drawing on black, elegant monoline icon, rounded strokes, a few facet lines on the body.'],
 ['erid-planet', bg+'A logo mark: a small faceted low-poly stone planet (sphere made of flat triangular facets, warm grey-brown stone with a faint teal glint) with one thin elegant orbit arc sweeping around it and a tiny glowing sun dot sitting on the arc. Premium, minimal, app-icon ready, 3D but simple.'],
 ['erid-flat', bg+'A minimal flat vector logo mark: a circle planet divided into a few geometric facets in warm stone tones, crossed by a thin white orbit arc with a small dot at its highest point. Clean, symmetrical, works at small sizes.'],
 ['erid-line', bg+'A minimal monoline white logo mark on black: a faceted planet outline (polygonal circle with a few internal facet lines) and a thin arc rising over it with a small solid dot at the peak, like a sun crossing the sky. Elegant, geometric, thin strokes.'],
 ['erid-icon', 'A square app icon with rounded corners, dark premium background with a soft silk sheen in deep violet and black, centred: a small faceted stone planet with a thin luminous orbit arc and a tiny sun dot on the arc. Minimal, elegant, high-end fintech app icon style, no text.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`brand/${name}.png`,quality:'high',size:'1536x1024'};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`brand ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/brand/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-300)));res();});};go(2);
});
await Promise.all(S.map(run));
