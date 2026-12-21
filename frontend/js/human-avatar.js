// Self-contained WebGL2 renderer for the licensed Ally face (no external JS or GPU server).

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
vec3 yaw(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(c*p.x+s*p.z,p.y,-s*p.x+c*p.z);}
vec3 pitch(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(p.x,c*p.y-s*p.z,s*p.y+c*p.z);}
void main(){
  vec3 p=aPosition;
  ${shapeNames.map(function morph(name,i){return "p+=m"+name+"*uWeights["+i+"];";}).join("\n")}
  p=yaw(pitch(p,uHead.y),uHead.x);
  vNormal=yaw(pitch(aNormal,uHead.y),uHead.x);vUV=aUV;
  float scale=1.34*max(1.0,0.95/uAspect);
  gl_Position=vec4(p.x/(scale*uAspect),p.y/scale,-p.z/3.0,1.0);
}`;
const fragmentSource = `#version 300 es
precision highp float;
in vec2 vUV;
in vec3 vNormal;
uniform sampler2D uTexture;
out vec4 color;
void main(){
  vec4 tex=texture(uTexture,vUV);
  if(tex.a<0.35)discard;
  float light=0.94+0.06*max(dot(normalize(vNormal),normalize(vec3(-.4,.7,1.0))),0.0);
  color=vec4(tex.rgb*light,1.0);
}`;

function shader(gl,type,sourceCode) {
  const item=gl.createShader(type);
  gl.shaderSource(item,sourceCode);gl.compileShader(item);
  if(!gl.getShaderParameter(item,gl.COMPILE_STATUS)) {
    gl.deleteShader(item);throw new Error("3D shader could not compile.");
  }
  return item;
}
function program(gl) {
  const p=gl.createProgram(),vs=shader(gl,gl.VERTEX_SHADER,vertexSource),fs=shader(gl,gl.FRAGMENT_SHADER,fragmentSource);
  gl.attachShader(p,vs);gl.attachShader(p,fs);gl.linkProgram(p);
  gl.deleteShader(vs);gl.deleteShader(fs);
  if(!gl.getProgramParameter(p,gl.LINK_STATUS)) throw new Error("3D shader could not link.");
  return p;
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
  gl.bindVertexArray(null);
  return {vao,count:info.indices.length};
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
  const speaking=state==="speaking",listening=state==="listening";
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
  return {weights,yaw:reduceMotion?0:Math.sin(seconds*.66)*(listening?.085:.055),
    pitch:reduceMotion?0:Math.sin(seconds*.92)*(speaking?.022:.012)};
}
function showFallback(canvas,fallback,renderStatus) {
  canvas.hidden=true;fallback.hidden=false;
  if(renderStatus)renderStatus.textContent="3D rendering is unavailable on this browser. Voice controls still work.";
}
async function initialize(canvas,fallback,panel,renderStatus,containers) {
  if(!canvas || !fallback) return;
  const gl=canvas.getContext("webgl2",{alpha:true,antialias:true,premultipliedAlpha:false});
  function fallbackView(){showFallback(canvas,fallback,renderStatus);}
  if(!gl || typeof DecompressionStream==="undefined") {fallbackView();return;}
  const data=await sharedModel();
  const p=program(gl);
  const mesh=meshBuffer(gl,p,data);
  await loadTexture(gl);
  const uniforms=Object.fromEntries(["uAspect","uHead","uWeights[0]","uTexture"].map(function location(name){return [name,gl.getUniformLocation(p,name)];}));
  gl.useProgram(p);gl.uniform1i(uniforms.uTexture,0);gl.enable(gl.DEPTH_TEST);gl.clearColor(0,0,0,0);
  let frame=0,visible=false,failed=false;
  function shouldDraw(){return visible&&!document.hidden&&containers.every(function shown(node){return !node.hidden;})&&!failed;}
  function draw(now) {
    frame=0;if(!shouldDraw())return;
    const bounds=canvas.getBoundingClientRect();
    const ratio=Math.min(devicePixelRatio||1,1.5);
    const w=Math.max(1,Math.round(bounds.width*ratio)),h=Math.max(1,Math.round(bounds.height*ratio));
    if(canvas.width!==w||canvas.height!==h){canvas.width=w;canvas.height=h;}
    gl.viewport(0,0,w,h);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);
    const m=motionAt(now/1000,panel?.dataset.voiceState,panel?.dataset.avatarViseme,reduced.matches);
    gl.uniform1f(uniforms.uAspect,w/h);
    gl.uniform2f(uniforms.uHead,m.yaw,m.pitch);
    gl.uniform1fv(uniforms["uWeights[0]"],m.weights);
    gl.bindVertexArray(mesh.vao);
    gl.drawElements(gl.TRIANGLES,mesh.count,gl.UNSIGNED_SHORT,0);
    gl.bindVertexArray(null);
    if(!reduced.matches||panel?.dataset.voiceState==="speaking")frame=requestAnimationFrame(draw);
  }
  function wake(){
    if(shouldDraw()&&!frame)frame=requestAnimationFrame(draw);
    else if(!shouldDraw()&&frame){cancelAnimationFrame(frame);frame=0;}
  }
  canvas.addEventListener("webglcontextlost",function contextLost(event){event.preventDefault();failed=true;wake();fallbackView();});
  const observer=new IntersectionObserver(function onIntersection(entries){visible=entries[0].isIntersecting;wake();});
  const mutations=new MutationObserver(wake);
  if(panel)mutations.observe(panel,{attributes:true,attributeFilter:["data-voice-state","data-avatar-viseme"]});
  for(const node of containers)mutations.observe(node,{attributes:true,attributeFilter:["hidden"]});
  document.addEventListener("visibilitychange",wake);
  reduced.addEventListener("change",wake);
  window.addEventListener("resize",wake);
  canvas.hidden=false;fallback.hidden=true;
  if(renderStatus)renderStatus.textContent="Ally 3D avatar active · facial animation follows approximate browser voice timing.";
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
lazyInitialize("login-human-avatar","login-avatar-fallback",null,null,["login-panel"]);
lazyInitialize("human-avatar","avatar-fallback","voice-console","avatar-render-status",["dashboard","agent-view"]);
