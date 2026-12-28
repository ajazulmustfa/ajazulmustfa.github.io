// Local WebGL2 holographic rendering of the attributed Ally geometry.

const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const source = new URL("../assets/ally-head.bin.gz",import.meta.url);
let modelPromise, imagePromise;
function sharedModel(){
  if(!modelPromise)modelPromise=readModel();
  return modelPromise;
}
function sharedTextureImage(){
  if(!imagePromise)imagePromise=decodeTextureImage();
  return imagePromise;
}
async function decodeTextureImage(){
  const image=new Image();
  image.src=new URL("../assets/ally-texture.webp",import.meta.url).href;
  await image.decode();
  return image;
}

const shapeNames=["AA","EE","IH","OH","OU","pp","EyeBlink_L","EyeBlink_R","smile"];
// The projector and clipped neck share one world-space plane and camera.
export const projector = Object.freeze({height:-1.02,radius:1.07,cameraPitch:.20});
const tau=2*Math.PI;
export function orbitAngle(angle,delta,width){
  return ((angle+delta*tau/Math.max(1,width))%tau+tau)%tau;
}
const projectionSource = `
vec3 pitch(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(p.x,c*p.y-s*p.z,s*p.y+c*p.z);}
vec4 project(vec3 p){
  vec3 view=pitch(p,${projector.cameraPitch});
  float scale=1.40*max(1.0,.94/uAspect);
  return vec4(view.x/(scale*uAspect),view.y/scale,-view.z/3.0,1.0);
}`;
const vertexSource = `#version 300 es
in vec3 aPosition;
in vec3 aNormal;
in vec2 aUV;
${shapeNames.map(function attribute(name){return "in vec3 m"+name+";";}).join("\n")}
uniform float uWeights[9];
uniform float uAspect;
uniform vec2 uHead;
out vec2 vUV;
out vec3 vNormal;
out vec3 vPosition;
vec3 yaw(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(c*p.x+s*p.z,p.y,-s*p.x+c*p.z);}
${projectionSource}
void main(){
  vec3 p=aPosition;
  ${shapeNames.map(function morph(name,i){return "p+=m"+name+"*uWeights["+i+"];";}).join("\n")}
  p=yaw(pitch(p,uHead.y),uHead.x);
  vNormal=pitch(yaw(pitch(aNormal,uHead.y),uHead.x),${projector.cameraPitch});vUV=aUV;vPosition=p;
  gl_Position=project(p);
}`;
const fragmentSource = `#version 300 es
precision highp float;
in vec2 vUV;
in vec3 vNormal;
in vec3 vPosition;
uniform sampler2D uTexture;
uniform vec3 uTint;
uniform float uTime;
uniform float uWire;
out vec4 color;
void main(){
  // Texture is only a silhouette mask and monochrome detail; never draw skin colors.
  vec4 tex=texture(uTexture,vUV);
  if(tex.a<0.35||vPosition.y<${projector.height})discard;
  // Fade into the opening instead of exposing the dangling underside.
  float emergence=smoothstep(${projector.height},${projector.height+.13},vPosition.y);
  vec3 n=normalize(vNormal);
  float rim=pow(1.0-clamp(abs(n.z),0.0,1.0),2.0);
  float key=max(dot(n,normalize(vec3(-0.5,0.7,1.0))),0.0);
  float detail=dot(tex.rgb,vec3(.2126,.7152,.0722));
  float scan=exp(-pow((vPosition.y-(fract(uTime*.16)*2.8-1.4))*15.0,2.0));
  float stripe=.5+.5*sin(vPosition.y*125.0);
  vec3 tint=mix(uTint,vec3(.46,.28,1.0),smoothstep(.0,.9,vPosition.x)*.4);
  if(uWire>.5){
    color=vec4(tint*(.52+.28*rim+.45*scan),(.32+.34*rim+.22*scan)*emergence);
  }else{
    vec3 core=vec3(.016,.035,.07)+tint*(.10+.20*key)*(.38+.62*detail);
    core+=tint*(.24*rim+.025*stripe+.32*scan);
    color=vec4(core,.99*emergence);
  }
}`;

// Two soft-edged concentric rings drawn in the same scene as the neck.
const ringVertexSource=`#version 300 es
uniform float uAspect;
uniform float uRadius;
uniform float uBand;
out float vAcross;
${projectionSource}
void main(){
  float angle=float(gl_VertexID/2)*6.28318530718/128.0;
  vAcross=float(gl_VertexID%2)*2.0-1.0;
  float radius=uRadius+vAcross*uBand;
  gl_Position=project(vec3(cos(angle)*radius,${projector.height},sin(angle)*radius));
}`;
const ringFragmentSource=`#version 300 es
precision highp float;
in float vAcross;
uniform vec3 uTint;
uniform float uOpacity;
out vec4 color;
void main(){color=vec4(uTint,uOpacity*(1.0-smoothstep(0.0,1.0,abs(vAcross))));}
`;

function shader(gl,type,sourceCode) {
  const item=gl.createShader(type);
  gl.shaderSource(item,sourceCode);gl.compileShader(item);
  if(!gl.getShaderParameter(item,gl.COMPILE_STATUS)) {
    gl.deleteShader(item);throw new Error("3D shader could not compile.");
  }
  return item;
}
function program(gl,vertex=vertexSource,fragment=fragmentSource) {
  const p=gl.createProgram(),vs=shader(gl,gl.VERTEX_SHADER,vertex),fs=shader(gl,gl.FRAGMENT_SHADER,fragment);
  gl.attachShader(p,vs);gl.attachShader(p,fs);gl.linkProgram(p);
  gl.deleteShader(vs);gl.deleteShader(fs);
  if(!gl.getProgramParameter(p,gl.LINK_STATUS)) throw new Error("3D shader could not link.");
  return p;
}
function createProjector(gl){
  const p=program(gl,ringVertexSource,ringFragmentSource);
  const uniforms=Object.fromEntries(["uAspect","uRadius","uBand","uTint","uOpacity"].map(function location(name){return [name,gl.getUniformLocation(p,name)];}));
  return {p,uniforms,vao:gl.createVertexArray()};
}
function drawProjector(gl,ring,aspect,tint){
  const u=ring.uniforms;
  gl.useProgram(ring.p);gl.bindVertexArray(ring.vao);
  gl.uniform1f(u.uAspect,aspect);gl.uniform3fv(u.uTint,tint);
  gl.depthMask(false);
  for(const [radius,band,opacity] of [[projector.radius,.10,.20],[projector.radius,.019,.95],[projector.radius-.09,.012,.54]]){
    gl.uniform1f(u.uRadius,radius);gl.uniform1f(u.uBand,band);gl.uniform1f(u.uOpacity,opacity);
    gl.drawArrays(gl.TRIANGLE_STRIP,0,258);
  }
  gl.depthMask(true);gl.bindVertexArray(null);
}
export function meshEdges(indices) {
  const pairs=new Set(),edges=[];
  for(let i=0;i<indices.length;i+=3){
    for(const [a,b] of [[indices[i],indices[i+1]],[indices[i+1],indices[i+2]],[indices[i+2],indices[i]]]){
      if(a===b)continue;
      const low=Math.min(a,b),high=Math.max(a,b),key=low*65536+high;
      if(pairs.has(key))continue;
      pairs.add(key);edges.push(low,high);
    }
  }
  return new Uint16Array(edges);
}
function meshBuffer(gl,p,info) {
  const vao=gl.createVertexArray();
  gl.bindVertexArray(vao);
  const vertex=gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER,vertex);
  gl.bufferData(gl.ARRAY_BUFFER,info.vertices,gl.STATIC_DRAW);
  for(const [name,size,offset] of [["aPosition",3,0],["aNormal",3,12],["aUV",2,24]]) {
    const location=gl.getAttribLocation(p,name);
    gl.enableVertexAttribArray(location);
    gl.vertexAttribPointer(location,size,gl.FLOAT,false,32,offset);
  }
  for(let i=0;i<shapeNames.length;i++){
    const buffer=gl.createBuffer(),location=gl.getAttribLocation(p,"m"+shapeNames[i]);
    gl.bindBuffer(gl.ARRAY_BUFFER,buffer);
    gl.bufferData(gl.ARRAY_BUFFER,info.morphs[i],gl.STATIC_DRAW);
    gl.enableVertexAttribArray(location);
    gl.vertexAttribPointer(location,3,gl.FLOAT,false,0,0);
  }
  const index=gl.createBuffer();
  gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,index);
  gl.bufferData(gl.ELEMENT_ARRAY_BUFFER,info.indices,gl.STATIC_DRAW);
  const edges=meshEdges(info.indices),wire=gl.createBuffer();
  gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,wire);
  gl.bufferData(gl.ELEMENT_ARRAY_BUFFER,edges,gl.STATIC_DRAW);
  gl.bindVertexArray(null);
  return {vao,index,wire,count:info.indices.length,edgeCount:edges.length};
}
async function readModel() {
  const response=await fetch(source,{credentials:"same-origin",cache:"force-cache"});
  if(!response.ok)throw new Error("3D model unavailable.");
  const bytes=await response.arrayBuffer();
  if(bytes.byteLength>=4&&new DataView(bytes).getUint32(0)===0x414c4c59)return decodeMesh(bytes);
  const decompressed=new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));
  return decodeMesh(await new Response(decompressed).arrayBuffer());
}
async function loadTexture(gl){
  const image=await sharedTextureImage();
  const texture=gl.createTexture();
  gl.activeTexture(gl.TEXTURE0);
  gl.bindTexture(gl.TEXTURE_2D,texture);
  gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL,true);
  gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,image);
  gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,gl.LINEAR_MIPMAP_LINEAR);
  gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MAG_FILTER,gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE);
  gl.generateMipmap(gl.TEXTURE_2D);
  return texture;
}
export function decodeMesh(bytes) {
  const view=new DataView(bytes);
  if(view.byteLength<16||view.getUint32(0)!==0x414c4c59)throw new Error("Invalid Ally mesh header.");
  const n=view.getUint32(4,true),count=view.getUint32(8,true),shapes=view.getUint32(12,true);
  if(!n||n>65535||!count||count%3||shapes!==shapeNames.length||view.byteLength!==16+n*(16+shapes*6)+count*2)throw new Error("Invalid geometry.");
  let offset=16;
  const vertices=new Float32Array(n*8);
  for(let i=0;i<vertices.length;i++,offset+=2)vertices[i]=view.getInt16(offset,true)/4096;
  const morphs=[];
  for(let k=0;k<shapes;k++){
    const delta=new Float32Array(n*3);
    for(let i=0;i<delta.length;i++,offset+=2)delta[i]=view.getInt16(offset,true)/16384;
    morphs.push(delta);
  }
  const indices=new Uint16Array(count);
  for(let i=0;i<count;i++,offset+=2){
    indices[i]=view.getUint16(offset,true);
    if(indices[i]>=n)throw new Error("Invalid index.");
  }
  return {vertices,morphs,indices};
}
export function motionAt(seconds,state,viseme,reduceMotion=false) {
  const speaking=state==="speaking",listening=state==="listening",thinking=state==="thinking";
  const wave=speaking?(reduceMotion?.65:.25+.65*Math.pow((Math.sin(seconds*15)+1)/2,1.5)):0;
  const weights=new Float32Array(shapeNames.length);
  if(speaking){
    if(viseme==="closed")weights[5]=.8;
    else if(viseme==="round"){weights[3]=wave*.75;weights[4]=wave*.25;}
    else if(viseme==="wide"){weights[1]=wave*.7;weights[2]=wave*.3;}
    else weights[0]=wave;
  }
  const blinkPhase=seconds%4.7;
  const blink=!reduceMotion&&blinkPhase<.18?Math.max(0,1-Math.abs(blinkPhase-.09)/.09):0;
  weights[6]=weights[7]=blink;
  weights[8]=speaking?0:.12;
  return {weights,yaw:reduceMotion?0:Math.sin(seconds*.66)*(listening?.15:thinking?.11:.105),
    pitch:reduceMotion?0:Math.sin(seconds*.92)*(speaking?.042:thinking?.055:.026)};
}
export function hologramState(voice,busy) {
  if(voice==="speaking"||voice==="listening")return voice;
  return busy==="true"?"thinking":"idle";
}
const tints={idle:[.16,.83,1],listening:[.15,1,.76],thinking:[.67,.46,1],speaking:[.40,.91,1]};
const labels={idle:"Standby",listening:"Listening",thinking:"Thinking",speaking:"Speaking"};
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
  if(!gl || typeof DecompressionStream==="undefined") {fallbackView();return;}
  const [data]=await Promise.all([sharedModel(),sharedTextureImage()]);
  const p=program(gl);
  const mesh=meshBuffer(gl,p,data);
  const ring=createProjector(gl);
  await loadTexture(gl);
  const uniforms=Object.fromEntries(["uAspect","uHead","uWeights[0]","uTexture","uTint","uTime","uWire"].map(function location(name){return [name,gl.getUniformLocation(p,name)];}));
  gl.useProgram(p);gl.uniform1i(uniforms.uTexture,0);gl.enable(gl.DEPTH_TEST);gl.enable(gl.BLEND);gl.blendFunc(gl.SRC_ALPHA,gl.ONE_MINUS_SRC_ALPHA);gl.clearColor(0,0,0,0);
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
    gl.uniform1fv(uniforms["uWeights[0]"],m.weights);
    gl.bindVertexArray(mesh.vao);
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,mesh.index);
    gl.uniform1f(uniforms.uWire,0);
    gl.enable(gl.POLYGON_OFFSET_FILL);gl.polygonOffset(1,1);
    gl.drawElements(gl.TRIANGLES,mesh.count,gl.UNSIGNED_SHORT,0);
    gl.disable(gl.POLYGON_OFFSET_FILL);
    gl.depthMask(false);gl.uniform1f(uniforms.uWire,1);
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,mesh.wire);
    gl.drawElements(gl.LINES,mesh.edgeCount,gl.UNSIGNED_SHORT,0);
    gl.depthMask(true);gl.bindVertexArray(null);
    drawProjector(gl,ring,w/h,tints[state]);
    if(canvas.dataset.rendered!=="true"){
      // Do not dismiss the fallback until the first WebGL draw succeeds.
      if(gl.isContextLost()||gl.getError()!==gl.NO_ERROR){failed=true;fallbackView();return;}
      setFaceDisplay(canvas,fallback,"rendered");
      if(renderStatus)renderStatus.textContent="Holographic face active · drag to rotate 360° · approximate voice timing.";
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
const statePanel=document.getElementById("voice-console");
if(statePanel){
  new MutationObserver(updateHoloState).observe(statePanel,{attributes:true,attributeFilter:["data-voice-state","data-chat-busy"]});
  updateHoloState();
}
lazyInitialize("login-human-avatar","login-avatar-fallback",null,null,["login-panel"]);
lazyInitialize("human-avatar","avatar-fallback","voice-console","avatar-render-status",["dashboard","agent-view"]);

