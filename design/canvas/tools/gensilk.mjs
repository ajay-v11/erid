import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/companion/design';
const base='Abstract premium background texture for a fintech app card: smooth flowing folded silk / liquid satin waves with soft light and deep shadow, very subtle fine grain, elegant, minimal, photographic quality, no objects, no text, no logos, no people. Large calm forms, one big sweeping curve. ';
const S=[
 ['gold', base+'Colour: warm burnished gold, amber and deep bronze-brown, shadows nearly black on the left side.'],
 ['violet', base+'Colour: deep indigo and violet with soft lavender highlights, shadows nearly black on the left side.'],
 ['ember', base+'Colour: deep ember orange and burnt terracotta with peach highlights, shadows nearly black on the left side.'],
 ['ocean', base+'Colour: deep ocean blue and royal blue with pale cyan highlights, shadows nearly black on the left side.'],
 ['jade', base+'Colour: deep jade and emerald green with soft mint highlights, shadows nearly black on the left side.'],
];
const run=([name,prompt])=>new Promise(res=>{
  const args={prompt,out:`v4/tex/gpt/${name}.png`,quality:'high',size:'1536x1024'};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`silk ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/v4/tex/gpt/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-300)));res();});};go(2);
});
await Promise.all(S.map(run));
