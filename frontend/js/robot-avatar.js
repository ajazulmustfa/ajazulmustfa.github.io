// Original ID7M geometry: rounded metal housing, visor, sensors, LEDs and neck.
// All vertices are generated locally; no downloaded model, texture or runtime library.
export const projector=Object.freeze({height:-1.02,radius:.69,cameraPitch:.20});
const TAU=2*Math.PI;
const visor={center:[0,.32,.32],size:[.765,.485,.39],round:.55};
const EYE_Y=.44,MOUTH_Y=-.015;
let model;
function signedPower(value,exponent){return Math.sign(value)*Math.pow(Math.abs(value),exponent);}
function normal(x,y,z){
  const length=Math.hypot(x,y,z)||1;
  return [x/length,y/length,z/length];
}
function vertex(mesh,p,n,material,group=0,led=0){
  mesh.vertices.push(...p,...n,material,group,led);
  return mesh.vertices.length/9-1;
}
function quad(mesh,a,b,c,d){mesh.indices.push(a,b,c,a,c,d);}
function rounded(mesh,center,size,round,material,group=1,rows=20,cols=40){
  const start=mesh.vertices.length/9,power=2/round-1;
  for(let row=0;row<=rows;row++){
    const lat=-Math.PI/2+Math.PI*row/rows;
    const y=signedPower(Math.sin(lat),round),r=signedPower(Math.cos(lat),round);
    for(let col=0;col<=cols;col++){
      const lon=TAU*col/cols;
      const x=r*signedPower(Math.cos(lon),round),z=r*signedPower(Math.sin(lon),round);
      const n=normal(signedPower(x,power)/size[0],signedPower(y,power)/size[1],signedPower(z,power)/size[2]);
      vertex(mesh,[center[0]+x*size[0],center[1]+y*size[1],center[2]+z*size[2]],n,material,group);
      if(row&&col){
        const i=start+row*(cols+1)+col;
        quad(mesh,i-cols-2,i-1,i,i-cols-1);
      }
    }
  }
}
function axisPoint(axis,a,b,c){
  return axis==="x"?[c,a,b]:[a,c,b];
}
function cylinder(mesh,center,axis,radius,half,material,group,segments=48){
  function point(a,b,c){const v=axisPoint(axis,a,b,c);return v.map(function offset(value,i){return value+center[i];});}
  for(let i=0;i<segments;i++){
    const a=TAU*i/segments,b=TAU*(i+1)/segments;
    const ca=Math.cos(a),sa=Math.sin(a),cb=Math.cos(b),sb=Math.sin(b);
    const n1=axisPoint(axis,ca,sa,0),n2=axisPoint(axis,cb,sb,0);
    const v=vertex(mesh,point(radius*ca,radius*sa,-half),n1,material,group);
    vertex(mesh,point(radius*cb,radius*sb,-half),n2,material,group);
    vertex(mesh,point(radius*cb,radius*sb,half),n2,material,group);
    vertex(mesh,point(radius*ca,radius*sa,half),n1,material,group);
    quad(mesh,v,v+1,v+2,v+3);
    for(const sign of [-1,1]){
      const n=axisPoint(axis,0,0,sign),h=sign*half;
      const j=vertex(mesh,point(0,0,h),n,material,group);
      vertex(mesh,point(radius*ca,radius*sa,h),n,material,group);
      vertex(mesh,point(radius*cb,radius*sb,h),n,material,group);
      mesh.indices.push(j,j+1,j+2);
    }
  }
}
function torus(mesh,center,axis,radius,tube,material,group,segments=48,sides=8){
  const start=mesh.vertices.length/9;
  for(let i=0;i<=segments;i++){
    const a=TAU*i/segments,ca=Math.cos(a),sa=Math.sin(a);
    for(let j=0;j<=sides;j++){
      const b=TAU*j/sides,cb=Math.cos(b),sb=Math.sin(b);
      const rr=radius+tube*cb;
      const offset=axisPoint(axis,rr*ca,rr*sa,tube*sb);
      vertex(mesh,offset.map(function world(v,k){return v+center[k];}),axisPoint(axis,ca*cb,sa*cb,sb),material,group);
      if(i&&j){
        const k=start+i*(sides+1)+j;
        quad(mesh,k-sides-2,k-1,k,k-sides-1);
      }
    }
  }
}
function visorSurface(x,y){
  const pow=2/visor.round;
  const inside=1-Math.pow(Math.abs(x/visor.size[0]),pow)-Math.pow(Math.abs((y-visor.center[1])/visor.size[1]),pow);
  return visor.center[2]+visor.size[2]*Math.pow(Math.max(0,inside),1/pow);
}
function ledVertex(mesh,x,y,material,led){
  return vertex(mesh,[x,y,visorSurface(x,y)+.014],[0,0,1],material,1,led);
}
function hexEye(mesh,x){
  const outline=[[-.185,0],[-.10,.115],[.10,.115],[.185,0],[.10,-.115],[-.10,-.115]];
  for(let i=0;i<outline.length;i++){
    const a=outline[i],b=outline[(i+1)%outline.length];
    const index=ledVertex(mesh,x+a[0],EYE_Y+a[1],3,1);
    ledVertex(mesh,x+b[0],EYE_Y+b[1],3,1);
    ledVertex(mesh,x+b[0]*.72,EYE_Y+b[1]*.65,3,1);
    ledVertex(mesh,x+a[0]*.72,EYE_Y+a[1]*.65,3,1);
    quad(mesh,index,index+1,index+2,index+3);
  }
}
function waveform(mesh){
  for(let i=0;i<9;i++){
    const x=(i-4)*.056,half=.027+.033*(1-Math.abs(i-4)/5),code=i+2;
    // Closed, bevelled LED lozenges, conforming to the curved face screen.
    const outline=[[-.014,-half+.010],[-.006,-half],[.006,-half],[.014,-half+.010],[.014,half-.010],[.006,half],[-.006,half],[-.014,half-.010]];
    const start=ledVertex(mesh,x,MOUTH_Y,3,code);
    for(const [dx,dy] of outline)ledVertex(mesh,x+dx,MOUTH_Y+dy,3,code);
    for(let j=0;j<outline.length;j++)mesh.indices.push(start,start+j+1,start+(j+1)%outline.length+1);
  }
}
export function buildRobotMesh(){
  const m={vertices:[],indices:[]};
  // Lower projection collar: narrow stem seated inside the fixed projector.
  cylinder(m,[0,-.81,0],"y",.27,.21,0,0);
  cylinder(m,[0,-.985,0],"y",.46,.035,1,0);
  cylinder(m,[0,-.904,0],"y",.41,.040,0,0);
  torus(m,[0,-.94,0],"y",.414,.012,3,0);
  for(const y of [-.78,-.69,-.60])torus(m,[0,y,0],"y",.278,.027,1,0);
  torus(m,[0,-.56,0],"y",.29,.013,3,0);
  rounded(m,[0,-.44,0],[.38,.20,.34],.75,0,0,14,28);
  // Obsidian-metal helmet, layered bezel and black optical glass.
  rounded(m,[0,.32,-.02],[.83,.66,.53],.62,0);
  rounded(m,[0,.32,.20],[.815,.56,.405],.53,1);
  rounded(m,[0,.32,.265],[.791,.522,.39],.55,4);
  rounded(m,visor.center,visor.size,visor.round,2);
  // Arc-like status strip and crown hardware.
  rounded(m,[0,.897,.01],[.32,.054,.27],.60,1,1,12,24);
  rounded(m,[0,.924,.20],[.22,.018,.032],.65,3,1,8,24);
  // Symmetric concentric side sensors; designed from simple solids.
  for(const sign of [-1,1]){
    cylinder(m,[sign*.82,.29,-.045],"x",.277,.075,0,1);
    torus(m,[sign*.894,.29,-.045],"x",.238,.035,1,1);
    cylinder(m,[sign*.925,.29,-.045],"x",.205,.035,4,1);
    torus(m,[sign*.965,.29,-.045],"x",.166,.016,3,1);
    cylinder(m,[sign*.965,.29,-.045],"x",.105,.023,0,1);
    torus(m,[sign*.989,.29,-.045],"x",.063,.013,1,1);
    rounded(m,[sign*.99,.29,-.045],[.020,.036,.036],.8,3,1,12,20);
    rounded(m,[sign*.64,-.135,.23],[.093,.10,.26],.60,1,1,12,24);
  }
  // Rear heat vents, small luminous spine, and independent head joint.
  rounded(m,[0,.32,-.50],[.47,.38,.09],.58,4,1,14,32);
  for(const y of [.53,.41,.29,.17])rounded(m,[0,y,-.586],[.33,.024,.015],.50,1,1,8,24);
  rounded(m,[0,.14,-.614],[.10,.018,.014],.6,3,1,8,16);
  hexEye(m,-.315);hexEye(m,.315);waveform(m);
  if(m.vertices.length/9>65535)throw new Error("Robot geometry exceeds index budget.");
  return {vertices:new Float32Array(m.vertices),indices:new Uint16Array(m.indices)};
}
function sharedModel(){return model??(model=buildRobotMesh());}
export function orbitAngle(angle,delta,width){return ((angle+delta*TAU/Math.max(1,width))%TAU+TAU)%TAU;}
export function motionAt(seconds,state,viseme,reduceMotion=false){
  const speaking=state==="speaking",listening=state==="listening",thinking=state==="thinking";
  const phase=seconds%4.7;
  const blink=reduceMotion?0:phase<.18?Math.max(0,1-Math.abs(phase-.09)/.09):0;
  const wave=speaking?(viseme==="closed"?.16:reduceMotion?.65:.37+.60*(Math.sin(seconds*15)+1)/2):listening?.44:.08;
  return {blink,wave,yaw:reduceMotion?0:Math.sin(seconds*.67)*(listening?.13:thinking?.10:.075),
    pitch:reduceMotion?0:Math.sin(seconds*.90)*(speaking?.055:thinking?.035:.018)};
}
export function hologramState(voice,busy){
  if(voice==="speaking"||voice==="listening")return voice;
  return busy==="true"?"thinking":"idle";
}
const reduced=typeof matchMedia==="function"?matchMedia("(prefers-reduced-motion: reduce)"):{matches:false};
const tints={idle:[.13,.88,1],listening:[.10,1,.69],thinking:[.61,.43,1],speaking:[.24,.94,1]};
const labels={idle:"Standby",listening:"Listening",thinking:"Thinking",speaking:"Speaking"};
const projectionSource=`
vec3 pitch(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(p.x,c*p.y-s*p.z,s*p.y+c*p.z);}
vec3 yaw(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(c*p.x+s*p.z,p.y,-s*p.x+c*p.z);}
vec4 project(vec3 p){
  vec3 v=pitch(p,${projector.cameraPitch});
  float scale=1.24*max(1.0,.97/uAspect);
  return vec4(v.x/(scale*uAspect),v.y/scale,-v.z/3.0,1.0);
}`;
export const vertexSource=`#version 300 es
in vec3 aPosition;
in vec3 aNormal;
in float aMaterial;
in float aGroup;
in float aLED;
uniform float uAspect;
uniform vec2 uHead;
uniform float uBlink;
uniform float uWave;
uniform float uTime;
flat out float vMaterial;
out vec3 vNormal;
out vec3 vPosition;
out vec3 vLocal;
${projectionSource}
float screenZ(vec2 p){
  float power=2.0/${visor.round};
  float inside=1.0-pow(abs(p.x/${visor.size[0]}),power)-pow(abs((p.y-${visor.center[1]})/${visor.size[1]}),power);
  return ${visor.center[2]}+${visor.size[2]}*pow(max(0.0,inside),1.0/power)+.014;
}
void main(){
  vec3 p=aPosition,n=aNormal;
  if(aLED==1.0){p.y=${EYE_Y}+(p.y-${EYE_Y})*(1.0-.92*uBlink);p.z=screenZ(p.xy);}
  if(aLED>=2.0){
    float wave=.22+uWave*(.52+.65*pow(.5+.5*sin(uTime*12.0+aLED*.95),2.0));
    p.y=${MOUTH_Y}+(p.y-(${MOUTH_Y}))*wave;p.z=screenZ(p.xy);
  }
  vLocal=p;
  if(aGroup>.5){vec3 pivot=vec3(0.0,-.38,0.0);p=pitch(p-pivot,uHead.y)+pivot;n=pitch(n,uHead.y);}
  p=yaw(p,uHead.x);n=yaw(n,uHead.x);
  vNormal=pitch(n,${projector.cameraPitch});vPosition=p;vMaterial=aMaterial;
  gl_Position=project(p);
}`;
export const fragmentSource=`#version 300 es
precision highp float;
flat in float vMaterial;
in vec3 vNormal;
in vec3 vPosition;
in vec3 vLocal;
uniform vec3 uTint;
out vec4 color;
void main(){
  if(vPosition.y<${projector.height}-.001)discard;
  vec3 n=normalize(vNormal),eye=vec3(0,0,1);
  float rim=pow(1.0-clamp(n.z,0.0,1.0),2.4);
  vec3 key=normalize(vec3(-.55,.86,.78)),fill=normalize(vec3(.85,-.2,.45));
  float light=.28+.72*max(0.0,dot(n,key))+.20*max(0.0,dot(n,fill));
  float spec=pow(max(0.0,dot(n,normalize(key+eye))),42.0);
  float broad=pow(max(0.0,dot(n,normalize(fill+eye))),9.0);
  vec3 result;
  if(vMaterial==3.0){result=mix(uTint,vec3(.85,1.0,1.0),.34); }
  else if(vMaterial==2.0){
    // Dark glossy visor, broad soft-box reflection and restrained cyan rim.
    float reflection=pow(max(0.0,dot(n,normalize(vec3(-.43,.62,1.0)))),24.0);
    float reflection2=pow(max(0.0,dot(n,normalize(vec3(.75,.45,.60)))),65.0);
    result=vec3(.009,.020,.035)+vec3(.12,.22,.30)*reflection*.65+vec3(.25,.42,.53)*reflection2*.55+uTint*rim*.14;
  }else{
    vec3 base=vMaterial==1.0?vec3(.32,.40,.48):vMaterial==4.0?vec3(.055,.078,.105):vec3(.15,.20,.27);
    float brushed=.94+.06*sin(vLocal.y*430.0);
    result=base*light*brushed+vec3(.7,.83,.93)*spec*.60+vec3(.15,.19,.26)*broad*.24+uTint*rim*.16;
  }
  // Let the bottom of the mechanical collar disappear into the projector plane.
  float entry=smoothstep(${projector.height}-.001,${projector.height+.045},vPosition.y);
  color=vec4(result,entry);
}`;
export const ringVertexSource=`#version 300 es
uniform float uAspect;
uniform float uRadius;
uniform float uBand;
out float vAcross;
${projectionSource}
void main(){
  float angle=float(gl_VertexID/2)*6.28318530718/128.0;
  vAcross=float(gl_VertexID%2)*2.0-1.0;
  float r=uRadius+vAcross*uBand;
  gl_Position=project(vec3(cos(angle)*r,${projector.height},sin(angle)*r));
}`;
export const ringFragmentSource=`#version 300 es
precision highp float;
in float vAcross;
uniform vec3 uTint;
uniform float uOpacity;
out vec4 color;
void main(){color=vec4(uTint,uOpacity*(1.0-smoothstep(0.0,1.0,abs(vAcross))));}
`;
function shader(gl,type,code){
  const s=gl.createShader(type);gl.shaderSource(s,code);gl.compileShader(s);
  if(!gl.getShaderParameter(s,gl.COMPILE_STATUS)){gl.deleteShader(s);throw new Error("Robot shader compile failed.");}
  return s;
}
function program(gl,vsCode,fsCode){
  const p=gl.createProgram(),vs=shader(gl,gl.VERTEX_SHADER,vsCode),fs=shader(gl,gl.FRAGMENT_SHADER,fsCode);
  gl.attachShader(p,vs);gl.attachShader(p,fs);gl.linkProgram(p);gl.deleteShader(vs);gl.deleteShader(fs);
  if(!gl.getProgramParameter(p,gl.LINK_STATUS))throw new Error("Robot shader link failed.");
  return p;
}
function locations(gl,p,names){return Object.fromEntries(names.map(function location(name){return [name,gl.getUniformLocation(p,name)];}));}
function meshBuffer(gl,p,info){
  const vao=gl.createVertexArray();gl.bindVertexArray(vao);
  gl.bindBuffer(gl.ARRAY_BUFFER,gl.createBuffer());gl.bufferData(gl.ARRAY_BUFFER,info.vertices,gl.STATIC_DRAW);
  for(const [name,size,offset] of [["aPosition",3,0],["aNormal",3,12],["aMaterial",1,24],["aGroup",1,28],["aLED",1,32]]){
    const loc=gl.getAttribLocation(p,name);gl.enableVertexAttribArray(loc);gl.vertexAttribPointer(loc,size,gl.FLOAT,false,36,offset);
  }
  gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,gl.createBuffer());gl.bufferData(gl.ELEMENT_ARRAY_BUFFER,info.indices,gl.STATIC_DRAW);
  gl.bindVertexArray(null);return {vao,count:info.indices.length};
}
function createProjector(gl){
  const p=program(gl,ringVertexSource,ringFragmentSource);
  return {p,uniforms:locations(gl,p,["uAspect","uRadius","uBand","uTint","uOpacity"]),vao:gl.createVertexArray()};
}
function drawProjector(gl,ring,aspect,tint){
  const u=ring.uniforms;gl.useProgram(ring.p);gl.bindVertexArray(ring.vao);
  gl.uniform1f(u.uAspect,aspect);gl.uniform3fv(u.uTint,tint);gl.depthMask(false);
  for(const [r,band,opacity] of [[projector.radius,.075,.20],[projector.radius,.016,.95],[projector.radius-.065,.012,.55]]){
    gl.uniform1f(u.uRadius,r);gl.uniform1f(u.uBand,band);gl.uniform1f(u.uOpacity,opacity);gl.drawArrays(gl.TRIANGLE_STRIP,0,258);
  }
  gl.depthMask(true);gl.bindVertexArray(null);
}
// Keep a drawable or fallback face visible throughout asynchronous initialization.
export function setFaceDisplay(canvas,fallback,phase) {
  if(phase==="rendered"){
    canvas.hidden=false;canvas.dataset.rendered="true";canvas.tabIndex=0;fallback.hidden=true;
    return;
  }
  fallback.hidden=false;
  delete canvas.dataset.rendered;
  canvas.tabIndex=-1;
  canvas.hidden=phase!=="loading";
}
function showFallback(canvas,fallback,renderStatus) {
  setFaceDisplay(canvas,fallback,"fallback");
  if(renderStatus)renderStatus.textContent="3D unavailable on this browser · voice still works.";
}
async function initialize(canvas,fallback,panel,renderStatus,containers) {
  if(!canvas || !fallback) return;
  const gl=canvas.getContext("webgl2",{alpha:true,antialias:true,premultipliedAlpha:false});
  function fallbackView(){showFallback(canvas,fallback,renderStatus);}
  if(!gl) {fallbackView();return;}
  const data=sharedModel();
  const p=program(gl,vertexSource,fragmentSource);
  const mesh=meshBuffer(gl,p,data);
  const ring=createProjector(gl);
  const uniforms=locations(gl,p,["uAspect","uHead","uTint","uTime","uBlink","uWave"]);
  gl.useProgram(p);gl.enable(gl.DEPTH_TEST);gl.enable(gl.BLEND);gl.blendFunc(gl.SRC_ALPHA,gl.ONE_MINUS_SRC_ALPHA);gl.clearColor(0,0,0,0);
  let frame=0,visible=false,failed=false,lastDraw=-Infinity;
  let orbitYaw=0,dragPointer=null,lastX=0;
  function shouldDraw(){return visible&&!document.hidden&&containers.every(function shown(node){return !node.hidden;})&&!failed;}
  function draw(now) {
    frame=0;if(!shouldDraw())return;
    // Cap work at 30fps and pause entirely in background/hidden sections.
    if(!reduced.matches&&now-lastDraw<30){frame=requestAnimationFrame(draw);return;}
    lastDraw=now;
    const bounds=canvas.getBoundingClientRect();
    if(bounds.width<=0||bounds.height<=0)return;
    const ratio=Math.min(devicePixelRatio||1,1.5,860/Math.max(1,bounds.width,bounds.height));
    const w=Math.max(1,Math.round(bounds.width*ratio)),h=Math.max(1,Math.round(bounds.height*ratio));
    if(canvas.width!==w||canvas.height!==h){canvas.width=w;canvas.height=h;}
    gl.viewport(0,0,w,h);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);
    const state=hologramState(panel?.dataset.voiceState,panel?.dataset.chatBusy);
    const m=motionAt(now/1000,state,panel?.dataset.avatarViseme,reduced.matches);
    gl.useProgram(p);
    gl.uniform3fv(uniforms.uTint,tints[state]);
    gl.uniform1f(uniforms.uTime,reduced.matches?0:now/1000);
    gl.uniform1f(uniforms.uAspect,w/h);
    gl.uniform2f(uniforms.uHead,orbitYaw+(dragPointer===null?m.yaw:0),m.pitch);
    canvas.dataset.orbitYaw=orbitYaw.toFixed(5);
    gl.uniform1f(uniforms.uBlink,m.blink);gl.uniform1f(uniforms.uWave,m.wave);
    gl.bindVertexArray(mesh.vao);gl.drawElements(gl.TRIANGLES,mesh.count,gl.UNSIGNED_SHORT,0);
    gl.bindVertexArray(null);
    drawProjector(gl,ring,w/h,tints[state]);
    if(canvas.dataset.rendered!=="true"){
      // Do not dismiss the fallback until the first WebGL draw succeeds.
      if(gl.isContextLost()||gl.getError()!==gl.NO_ERROR){failed=true;fallbackView();return;}
      setFaceDisplay(canvas,fallback,"rendered");
      if(renderStatus)renderStatus.textContent="3D robot active · drag to rotate 360° · voice-reactive LEDs.";
    }
    if(!reduced.matches)frame=requestAnimationFrame(draw);
  }
  function wake(){
    if(shouldDraw()&&!frame){lastDraw=-Infinity;frame=requestAnimationFrame(draw);}
    else if(!shouldDraw()&&frame){cancelAnimationFrame(frame);frame=0;}
  }
  function beginOrbit(event){
    if(dragPointer!==null||event.button!==0||canvas.dataset.rendered!=="true")return;
    dragPointer=event.pointerId;lastX=event.clientX;
    canvas.setPointerCapture(dragPointer);canvas.dataset.dragging="true";wake();
  }
  function moveOrbit(event){
    if(event.pointerId!==dragPointer)return;
    orbitYaw=orbitAngle(orbitYaw,event.clientX-lastX,canvas.getBoundingClientRect().width);
    lastX=event.clientX;wake();
  }
  function endOrbit(event){
    if(event.pointerId!==dragPointer)return;
    dragPointer=null;delete canvas.dataset.dragging;wake();
  }
  function resetOrbit(){orbitYaw=0;wake();}
  function keyboardOrbit(event){
    if(event.key==="Home")resetOrbit();
    else if(event.key==="ArrowLeft"||event.key==="ArrowRight"){
      orbitYaw=orbitAngle(orbitYaw,event.key==="ArrowRight"?1:-1,24);wake();
    }else return;
    event.preventDefault();
  }
  canvas.addEventListener("pointerdown",beginOrbit);
  canvas.addEventListener("pointermove",moveOrbit);
  canvas.addEventListener("pointerup",endOrbit);
  canvas.addEventListener("pointercancel",endOrbit);
  canvas.addEventListener("lostpointercapture",endOrbit);
  canvas.addEventListener("dblclick",resetOrbit);
  canvas.addEventListener("keydown",keyboardOrbit);
  canvas.addEventListener("webglcontextlost",function contextLost(event){event.preventDefault();failed=true;wake();fallbackView();});
  const observer=new IntersectionObserver(function onIntersection(entries){visible=entries[0].isIntersecting;wake();});
  const mutations=new MutationObserver(wake);
  if(panel)mutations.observe(panel,{attributes:true,attributeFilter:["data-voice-state","data-avatar-viseme","data-chat-busy"]});
  for(const node of containers)mutations.observe(node,{attributes:true,attributeFilter:["hidden"]});
  document.addEventListener("visibilitychange",wake);
  reduced.addEventListener("change",wake);
  window.addEventListener("resize",wake);
  setFaceDisplay(canvas,fallback,"loading");
  observer.observe(canvas);
}
function lazyInitialize(canvasId,fallbackId,panelId,statusId,containerIds){
  const canvas=document.getElementById(canvasId),fallback=document.getElementById(fallbackId);
  if(!canvas||!fallback)return;
  const panel=panelId?document.getElementById(panelId):null;
  const status=statusId?document.getElementById(statusId):null;
  const containers=containerIds.map(function getNode(id){return document.getElementById(id);});
  function start(){
    if(containers.some(function hidden(node){return node.hidden;}))return;
    observer.disconnect();
    initialize(canvas,fallback,panel,status,containers).catch(function failed(){showFallback(canvas,fallback,status);});
  }
  const observer=new MutationObserver(start);
  for(const node of containers)observer.observe(node,{attributes:true,attributeFilter:["hidden"]});
  start();
}
function updateHoloState(){
  const panel=document.getElementById("voice-console"),status=document.getElementById("holo-state");
  if(!panel||!status)return;
  const state=hologramState(panel.dataset.voiceState,panel.dataset.chatBusy);
  panel.dataset.holoState=state;
  // Text node retains the decorative indicator; no markup or user content is injected.
  status.lastChild.textContent=" "+labels[state];
}
const statePanel=typeof document!=="undefined"?document.getElementById("voice-console"):null;
if(statePanel){
  new MutationObserver(updateHoloState).observe(statePanel,{attributes:true,attributeFilter:["data-voice-state","data-chat-busy"]});
  updateHoloState();
}
if(typeof document!=="undefined")lazyInitialize("login-robot-avatar","login-avatar-fallback",null,null,["login-panel"]);
if(typeof document!=="undefined")lazyInitialize("robot-avatar","avatar-fallback","voice-console","avatar-render-status",["dashboard","agent-view"]);

