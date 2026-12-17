async function start(){
if(matchMedia('(prefers-reduced-motion: reduce)').matches)return;
const mobile=matchMedia('(pointer: coarse)').matches;
async function modelBuffer(url){let cache;try{if('caches' in window){cache=await caches.open('portfolio-cat-model-v1');const hit=await cache.match(url);if(hit)return await hit.arrayBuffer();}}catch{}const response=await fetch(url);if(!response.ok)throw Error('Cat model HTTP '+response.status);if(cache){cache.put(url,response.clone()).catch(()=>{});}return response.arrayBuffer();}
const url=new URL('./maine-coon-cat-rigged.glb',import.meta.url).href;
const [T,{GLTFLoader},buffer]=await Promise.all([import('https://esm.sh/three@0.170.0'),import('https://esm.sh/three@0.170.0/examples/jsm/loaders/GLTFLoader.js'),modelBuffer(url)]);
const g=await new GLTFLoader().parseAsync(buffer,new URL('.',url).href);
const r=new T.WebGLRenderer({alpha:true,antialias:!mobile});r.setPixelRatio(Math.min(devicePixelRatio,mobile?1:1.5));
Object.assign(r.domElement.style,{position:'fixed',inset:'0',pointerEvents:'none',zIndex:'30'});r.domElement.setAttribute('aria-hidden','true');document.body.append(r.domElement);
const s=new T.Scene(),c=new T.OrthographicCamera(-1,1,1,-1,.1,2000);c.position.z=500;
function resize(){r.setSize(innerWidth,innerHeight);Object.assign(c,{left:-innerWidth/2,right:innerWidth/2,top:innerHeight/2,bottom:-innerHeight/2});c.updateProjectionMatrix();}resize();addEventListener('resize',resize);
s.add(new T.HemisphereLight(0xdffaff,0x26364a,2));const l=new T.DirectionalLight(0x77ddff,3);l.position.set(100,200,300);s.add(l);
const cat=g.scene,b=new T.Box3().setFromObject(cat),v=b.getSize(new T.Vector3()),p=new T.Group(),body=new T.Group();body.add(cat);cat.position.sub(b.getCenter(new T.Vector3()));body.scale.setScalar((mobile?100:145)/Math.max(v.x,v.y,v.z));p.add(body);s.add(p);body.rotation.x=.18;
cat.traverse(o=>{if(o.isMesh)for(const m of [].concat(o.material)){if(m.emissive){m.emissive.setHex(0x07566b);m.emissiveIntensity=.25;}}});
const mix=new T.AnimationMixer(cat);let action;function play(n){const clip=g.animations.find(a=>a.name.toLowerCase().includes(n))||g.animations.find(a=>/idle/i.test(a.name))||g.animations[0];if(!clip)return;const a=mix.clipAction(clip);if(a===action)return;action?.fadeOut(.25);a.reset().fadeIn(.25).play();action=a;}
let x=innerWidth/2-100,y=-innerHeight/2+100,tx=x,ty=y,last=performance.now(),reaction=0;
function follow(e){tx=Math.max(-innerWidth/2+75,Math.min(innerWidth/2-75,e.clientX-innerWidth/2-65));ty=Math.max(-innerHeight/2+75,Math.min(innerHeight/2-75,innerHeight/2-e.clientY-45));last=performance.now();}
addEventListener('pointermove',follow,{passive:true});
if(mobile)addEventListener('pointerdown',follow,{passive:true});
addEventListener('click',e=>{if(Math.hypot(e.clientX-innerWidth/2-x,innerHeight/2-e.clientY-y)<130)reaction=performance.now()+1800;});
let previous=performance.now();r.setAnimationLoop(()=>{const now=performance.now();if(document.hidden){previous=now;return;}if(mobile&&now-previous<32)return;const dt=Math.min((now-previous)/1000,.05);previous=now;const dx=tx-x,dy=ty-y,d=Math.hypot(dx,dy);if(d>35){const step=Math.min(d-35,(d>180?240:100)*dt);x+=dx/d*step;y+=dy/d*step;const a=dx>0?Math.PI/2:-Math.PI/2;body.rotation.y+=Math.atan2(Math.sin(a-body.rotation.y),Math.cos(a-body.rotation.y))*Math.min(1,dt*7);}play(now<reaction?'cute':d>180?'run':d>35?'walk':now-last>12000?'sleep':'idle');p.position.set(x,y,0);mix.update(dt);r.render(s,c);if(!window.portfolioCatReady){window.portfolioCatReady=true;window.dispatchEvent(new Event('portfolio-cat-ready'));}});
}
start().catch(e=>console.warn('3D companion unavailable',e));
