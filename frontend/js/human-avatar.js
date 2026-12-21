// Self-contained WebGL2 renderer for the original ID7M mesh (no external JS or GPU server).
const canvas = document.getElementById("human-avatar");
const fallback = document.getElementById("avatar-fallback");
const panel = document.getElementById("voice-console");
const renderStatus = document.getElementById("avatar-render-status");
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const source = new URL("../assets/id7m-human.bin.gz",import.meta.url);

const vertexSource = `#version 300 es
in vec3 aPosition;
in vec3 aNormal;
uniform float uAspect;
uniform vec2 uHead;
uniform vec2 uMouth;
uniform float uBlink;
uniform int uGroup;
out vec3 vNormal;
out vec3 vPosition;
vec3 yaw(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(c*p.x+s*p.z,p.y,-s*p.x+c*p.z);}
vec3 pitch(vec3 p,float a){float c=cos(a),s=sin(a);return vec3(p.x,c*p.y-s*p.z,s*p.y+c*p.z);}
void main(){
  vec3 p=aPosition,n=aNormal;
  if(uGroup==2 || uGroup==3){
    p.y=1.765+(p.y-1.765)*uBlink;
  }
  if(uGroup>=4){
    p.x*=uMouth.y;
    if(uGroup==4){p.y=1.287+(p.y-1.287)*(0.14+uMouth.x*2.0)-uMouth.x*0.025;}
    if(uGroup==5){p.y+=0.007;}
    if(uGroup==6){p.y+=uMouth.x*0.012;}
    if(uGroup==7){p.y-=uMouth.x*0.065;}
  }
  if(uGroup>0){
    vec3 pivot=vec3(0.0,1.03,0.0);
    p=yaw(pitch(p-pivot,uHead.y),uHead.x)+pivot;
    n=yaw(pitch(n,uHead.y),uHead.x);
  }
  vNormal=n;vPosition=p;
  float scale=1.48;
  gl_Position=vec4(p.x/(scale*max(uAspect,0.72)),(p.y-1.23)/scale,-p.z/3.0,1.0);
}`;
const fragmentSource = `#version 300 es
precision highp float;
in vec3 vNormal;
in vec3 vPosition;
uniform vec3 uColor;
out vec4 color;
void main(){
  vec3 n=normalize(vNormal);
  if(!gl_FrontFacing) n=-n;
  vec3 key=normalize(vec3(-0.45,0.78,0.85));
  vec3 fill=normalize(vec3(0.7,0.15,0.65));
  vec3 rim=normalize(vec3(0.7,0.3,-0.6));
  float d=max(dot(n,key),0.0);
  float f=max(dot(n,fill),0.0);
  float r=pow(max(dot(n,rim),0.0),2.0);
  float spec=pow(max(dot(n,normalize(key+vec3(0.0,0.0,1.0))),0.0),26.0);
  vec3 base=uColor*(0.29+0.62*d+0.24*f)+vec3(0.025,0.12,0.19)*r+vec3(0.08)*spec;
  color=vec4(pow(clamp(base,0.0,1.0),vec3(1.0/2.2)),1.0);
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
  const vertex=gl.createBuffer(),index=gl.createBuffer();
  gl.bindVertexArray(vao);
  gl.bindBuffer(gl.ARRAY_BUFFER,vertex);
  gl.bufferData(gl.ARRAY_BUFFER,info.vertices,gl.STATIC_DRAW);
  for(const [name,offset] of [["aPosition",0],["aNormal",12]]) {
    const location=gl.getAttribLocation(p,name);
    gl.enableVertexAttribArray(location);
    gl.vertexAttribPointer(location,3,gl.FLOAT,false,24,offset);
  }
  gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,index);
  gl.bufferData(gl.ELEMENT_ARRAY_BUFFER,info.indices,gl.STATIC_DRAW);
  gl.bindVertexArray(null);
  return {vao,count:info.indices.length,color:info.color,group:info.group};
}
async function readModel() {
  const response=await fetch(source,{credentials:"same-origin"});
  if(!response.ok || !response.body) throw new Error("3D model unavailable.");
  // The model is committed gzip-compressed to keep static downloads small.
  const bytes=await response.arrayBuffer();
  if(bytes.byteLength>=4&&new DataView(bytes).getUint32(0)===0x4944374d)return decodeMesh(bytes);
  const decompressed=new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));
  return decodeMesh(await new Response(decompressed).arrayBuffer());
}
export function decodeMesh(bytes) {
  const view=new DataView(bytes);
  if(view.byteLength<6||view.getUint32(0)!==0x4944374d)throw new Error("Invalid 3D mesh header.");
  const count=view.getUint16(4,true),meshes=[];
  let offset=6;
  if(!count||count>128)throw new Error("Invalid mesh count.");
  for(let i=0;i<count;i++){
    if(offset+12>view.byteLength)throw new Error("Truncated mesh header.");
    const group=view.getUint8(offset),color=[view.getUint8(offset+1)/255,view.getUint8(offset+2)/255,view.getUint8(offset+3)/255];
    const verticesCount=view.getUint32(offset+4,true),indicesCount=view.getUint32(offset+8,true);
    offset+=12;
    if(group>7||!verticesCount||verticesCount>65535||!indicesCount||indicesCount%3||offset+verticesCount*12+indicesCount*2>view.byteLength)throw new Error("Invalid geometry.");
    const vertices=new Float32Array(verticesCount*6),indices=new Uint16Array(indicesCount);
    for(let j=0;j<vertices.length;j++){vertices[j]=view.getInt16(offset,true)/4096;offset+=2;}
    for(let j=0;j<indices.length;j++){indices[j]=view.getUint16(offset,true);offset+=2;if(indices[j]>=verticesCount)throw new Error("Invalid index.");}
    meshes.push({group,color,vertices,indices});
  }
  if(offset!==view.byteLength)throw new Error("Unexpected mesh data.");
  return meshes;
}
export function motionAt(seconds,state,viseme,reduceMotion=false) {
  const speaking=state==="speaking",listening=state==="listening";
  const wave=speaking?Math.pow((Math.sin(seconds*15)+1)/2,1.5):0;
  const openness=viseme==="closed"?.12:viseme==="round"?.58:viseme==="wide"?.45:.85;
  const width=viseme==="round"?.78:viseme==="wide"?1.10:1.0;
  const blinkPhase=seconds%4.7;
  const blink=!reduceMotion&&blinkPhase<.15?Math.max(.08,Math.abs(blinkPhase-.075)/.075):1;
  return {mouth:speaking?wave*openness:0,width:speaking?width:1,blink,
    yaw:reduceMotion?0:Math.sin(seconds*.66)*(listening?.09:.055),
    pitch:reduceMotion?0:Math.sin(seconds*.92)*(speaking?.022:.012)};
}
function showFallback() {
  canvas.hidden=true;fallback.hidden=false;
  renderStatus.textContent="3D rendering is unavailable on this browser. Voice controls still work.";
}
async function initialize() {
  if(!canvas || !fallback) return;
  const gl=canvas.getContext("webgl2",{alpha:true,antialias:true,premultipliedAlpha:false});
  if(!gl || typeof DecompressionStream==="undefined") {showFallback();return;}
  const data=await readModel();
  const p=program(gl);
  const buffers=data.map(function build(info){return meshBuffer(gl,p,info);});
  const uniforms=Object.fromEntries(["uAspect","uHead","uMouth","uBlink","uGroup","uColor"].map(function location(name){return [name,gl.getUniformLocation(p,name)];}));
  gl.useProgram(p);gl.enable(gl.DEPTH_TEST);gl.clearColor(0,0,0,0);
  let frame=0,visible=false,failed=false;
  function shouldDraw(){return visible&&!document.hidden&&!document.getElementById("dashboard").hidden&&!document.getElementById("agent-view").hidden&&!failed;}
  function draw(now) {
    frame=0;if(!shouldDraw())return;
    const bounds=canvas.getBoundingClientRect();
    const ratio=Math.min(devicePixelRatio||1,1.5);
    const w=Math.max(1,Math.round(bounds.width*ratio)),h=Math.max(1,Math.round(bounds.height*ratio));
    if(canvas.width!==w||canvas.height!==h){canvas.width=w;canvas.height=h;}
    gl.viewport(0,0,w,h);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT);
    const m=motionAt(now/1000,panel.dataset.voiceState,panel.dataset.avatarViseme,reduced.matches);
    gl.uniform1f(uniforms.uAspect,w/h);
    gl.uniform2f(uniforms.uHead,m.yaw,m.pitch);
    gl.uniform2f(uniforms.uMouth,m.mouth,m.width);
    gl.uniform1f(uniforms.uBlink,m.blink);
    for(const mesh of buffers){
      // Teeth remain hidden when the mouth is closed.
      if(mesh.group===5&&m.mouth<.16)continue;
      gl.uniform1i(uniforms.uGroup,mesh.group);
      gl.uniform3fv(uniforms.uColor,mesh.color);
      gl.bindVertexArray(mesh.vao);
      gl.drawElements(gl.TRIANGLES,mesh.count,gl.UNSIGNED_SHORT,0);
    }
    gl.bindVertexArray(null);
    if(!reduced.matches||panel.dataset.voiceState==="speaking")frame=requestAnimationFrame(draw);
  }
  function wake(){
    if(shouldDraw()&&!frame)frame=requestAnimationFrame(draw);
    else if(!shouldDraw()&&frame){cancelAnimationFrame(frame);frame=0;}
  }
  canvas.addEventListener("webglcontextlost",function contextLost(event){event.preventDefault();failed=true;wake();showFallback();});
  const observer=new IntersectionObserver(function onIntersection(entries){visible=entries[0].isIntersecting;wake();});
  const mutations=new MutationObserver(wake);
  mutations.observe(panel,{attributes:true,attributeFilter:["data-voice-state","data-avatar-viseme"]});
  mutations.observe(document.getElementById("dashboard"),{attributes:true,attributeFilter:["hidden"]});
  mutations.observe(document.getElementById("agent-view"),{attributes:true,attributeFilter:["hidden"]});
  document.addEventListener("visibilitychange",wake);
  reduced.addEventListener("change",wake);
  window.addEventListener("resize",wake);
  canvas.hidden=false;fallback.hidden=true;
  renderStatus.textContent="3D avatar active · approximate lip-sync uses browser voice timing.";
  observer.observe(canvas);
}
function lazyInitialize(){
  const dashboard=document.getElementById("dashboard"),agent=document.getElementById("agent-view");
  function start(){
    if(dashboard.hidden||agent.hidden)return;
    observer.disconnect();initialize().catch(showFallback);
  }
  const observer=new MutationObserver(start);
  observer.observe(dashboard,{attributes:true,attributeFilter:["hidden"]});
  observer.observe(agent,{attributes:true,attributeFilter:["hidden"]});
  start();
}
if(canvas)lazyInitialize();
