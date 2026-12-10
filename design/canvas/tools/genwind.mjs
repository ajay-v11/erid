// Summer-wind assets for the sign-in screens: sky plate, grass strip, two historical aircraft.
import {spawn} from 'node:child_process';
import fs from 'node:fs';
const cwd='/Users/ajay/code/erid/design';
fs.mkdirSync(cwd+'/sky/wind',{recursive:true});
const ref=['sky/plates/noon.png'];
const style='Style: hand-painted gouache background painting like a classic cel-animated feature film, soft visible brush texture, clean flat colour areas with painted soft shading, luminous and calm, matching the painting style of the reference image. ';
const black='Isolated on a pure solid black background (#000000), nothing else in the image, no sky, no ground, no text. ';
const S=[
 ['summer', style+'Vertical portrait landscape painting, no people, no animals, no text. A bright high-summer afternoon sky of deep saturated cerulean blue, darker at the top. One enormous towering cumulus cloud rises from the middle of the frame, sunlit brilliant white on its upper-left side with soft lavender-blue shadowed undersides, built from big rounded billows. Very low horizon: only the bottom 14% is a gentle green grassy hill sloping up from left to right, with tall grass leaning to the right in a strong wind. A few small far cumulus near the horizon. Lots of open blue sky in the upper third.','1024x1536'],
 ['grass', black+style+'A wide horizontal strip of tall meadow grass and a few wild flowers seen from the side, all blades bending to the right in a strong wind, fresh summer greens from yellow-green to deep green, sunlit tips, soft painted edges along the top. The strip fills the full width and the bottom 40% of the image; everything above it is black.','1536x1024'],
 ['caproni', black+style+'A historically accurate 1930s Italian Caproni Ca.309 Ghibli light reconnaissance monoplane: low wing, twin engines on the wings and one in the nose, long slender fuselage, fixed spatted landing gear, in a plain civilian livery of pale sand and cream with a soft blue-grey underside, NO insignia, NO roundels, NO flags, NO emblems, NO letters or numbers anywhere. Seen from the side, slightly from below, flying to the right, centred, filling about 70% of the width.','1536x1024'],
 ['glider', black+style+'A slender white wooden glider from the 1920s seen from slightly below, flying to the right, long straight thin wings, small tail, a closed smooth cockpit canopy with no visible pilot, NO people anywhere, soft painted shading in white and pale grey-blue, crisp clean silhouette, centred, filling about 70% of the width.','1536x1024'],
 ['glider-side', black+style+'A slender white wooden sailplane from the 1930s in pure side profile, flying level to the right, seen exactly from the side at the same height: long thin fuselage tapering to a tall rounded tail fin, small closed canopy with no visible pilot and NO people, the long straight wing seen almost edge-on as a thin pale shape with just a sliver of its underside visible. Soft painted shading in white, cream and pale grey-blue, crisp clean silhouette, centred, filling about 70% of the width.','1536x1024'],
 ['glider-low', black+style+'A slender white wooden sailplane from the 1930s seen from the side and only slightly from below (about 10 degrees), flying level to the right: long thin fuselage, tall rounded tail fin, small closed canopy with no visible pilot and NO people, long straight thin wings showing a narrow strip of their pale underside, wings level, not foreshortened. Soft painted shading in white, cream and pale grey-blue, crisp clean silhouette, centred, filling about 75% of the width.','1536x1024'],
];
const run=([name,prompt,size])=>new Promise(res=>{
  const args={prompt,out:`sky/wind/${name}.png`,quality:'high',size,images:ref};
  const msg=`Call the gpt_imagegen tool exactly once with exactly these JSON arguments (copy them verbatim, do not change anything), then reply only with the saved path:\n${JSON.stringify(args)}`;
  const go=(tries)=>{const p=spawn('opencode',['run','--auto','--archived','--title',`img ${name}`,'-m','openai/gpt-6-luna-fast',msg],{cwd});
  let out='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>out+=d);
  p.on('close',()=>{const ok=fs.existsSync(`${cwd}/sky/wind/${name}.png`);if(!ok&&tries>1)return go(tries-1);console.log((ok?'ok   ':'FAIL ')+name+(ok?'':'\n'+out.slice(-300)));res();});};go(2);
});
const only=process.argv.slice(2);
await Promise.all(S.filter(s=>!only.length||only.includes(s[0])).map(run));
