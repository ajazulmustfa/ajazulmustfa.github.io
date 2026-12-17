// Independent holographic mascot; no changes to the existing React bundle.
const canvas=document.createElement('canvas');
canvas.setAttribute('aria-hidden','true');
Object.assign(canvas.style,{position:'fixed',inset:'0',width:'100%',height:'100%',pointerEvents:'none',zIndex:'30'});
document.body.append(canvas);
const ctx=canvas.getContext('2d');
if(ctx && !matchMedia('(prefers-reduced-motion: reduce)').matches){
let w,h,x,y,tx,ty,last=performance.now(),face=1,phase=0,burst=0,prev=last;
const resize=()=>{w=innerWidth;h=innerHeight;const d=Math.min(devicePixelRatio,2);canvas.width=w*d;canvas.height=h*d;ctx.setTransform(d,0,0,d,0,0);x=Math.min(x??w*.8,w-65);y=Math.min(y??h-65,h-65);tx=x;ty=y;};
resize();addEventListener('resize',resize);
addEventListener('pointermove',e=>{tx=Math.max(60,Math.min(w-60,e.clientX-75));ty=Math.max(55,Math.min(h-55,e.clientY+45));last=performance.now();},{passive:true});
addEventListener('pointerdown',e=>{if(Math.hypot(e.clientX-x,e.clientY-y)<95)burst=1;},{passive:true});
function line(points){ctx.beginPath();points.forEach(([a,b],i)=>i?ctx.lineTo(a,b):ctx.moveTo(a,b));ctx.stroke();}
function ellipse(a,b,r,s){ctx.beginPath();ctx.ellipse(a,b,r,s,0,0,Math.PI*2);ctx.fill();ctx.stroke();}
function frame(t){const dt=Math.min(40,t-prev);prev=t;ctx.clearRect(0,0,w,h);const dx=tx-x,dy=ty-y,d=Math.hypot(dx,dy),speed=Math.min(d*.006, .48);if(d>5){x+=dx/d*Math.min(d,speed*dt);y+=dy/d*Math.min(d,speed*dt);if(Math.abs(dx)>3)face=dx>0?1:-1;phase+=dt*(.008+speed*.035);}
const idle=t-last>4000,sleep=t-last>12000,walk=d>8&&!idle,bob=walk?Math.sin(phase*2)*2:Math.sin(t*.003)*1.2;burst=Math.max(0,burst-dt/600);
ctx.save();ctx.translate(x,y+bob-Math.sin(burst*Math.PI)*24);ctx.scale(face*(w<600?.65:1),w<600?.65:1);
ctx.strokeStyle='#63e9ff';ctx.fillStyle='rgba(20,120,190,.16)';ctx.lineWidth=1.2;ctx.shadowColor='#00bfff';ctx.shadowBlur=9;
ellipse(-8,-5,28,15);ellipse(23,-18,16,15);
line([[11,-28],[12,-43],[23,-32],[31,-43],[36,-26]]);
for(let i=0;i<4;i++){const a=-26+i*13,k=walk?Math.sin(phase+i*Math.PI)*9:0;line([[a,3],[a+k*.5,13],[a+k,idle?13:24],[a+k+5,idle?13:24]]);}
ctx.beginPath();ctx.moveTo(-34,-8);ctx.bezierCurveTo(-52,-8,-62,-35+Math.sin(t*.005)*12,-48,-39+Math.sin(t*.005)*8);ctx.stroke();
ctx.globalAlpha=.45;for(let i=-24;i<=12;i+=9){line([[i,-16],[i+8,7],[i+16,-15]]);}for(let i=-29;i<30;i+=7)line([[i,-5],[i+3,0]]);
ctx.globalAlpha=1;ctx.fillStyle='#b8ffff';for(const a of [20,31]){ctx.beginPath();ctx.ellipse(a,-19,2.4,sleep?.5:3,0,0,Math.PI*2);ctx.fill();}
ctx.shadowBlur=0;ctx.globalAlpha=.35;line([[-38,((t*.025)%36)-30],[40,((t*.025)%36)-30]]);
ctx.restore();for(let i=0;i<12;i++){const a=i*2.4+t*.002,r=walk?20+i*3:10+i*2;ctx.fillStyle='rgba(70,210,255,'+(0.15+0.15*Math.sin(t*.004+i))+')';ctx.beginPath();ctx.arc(x+Math.cos(a)*r-face*(walk?25:0),y+Math.sin(a)*r*.5,1.3,0,7);ctx.fill();}
requestAnimationFrame(frame);}
requestAnimationFrame(frame);
}else{canvas.remove();}
