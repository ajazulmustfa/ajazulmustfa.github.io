import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { gunzipSync } from "node:zlib";

test("Ally geometry includes real viseme and eye-blink morphs",async function testAvatar() {
  globalThis.document={getElementById(){return null;}};
  globalThis.matchMedia=function matchMedia(){return {matches:false};};
  try {
    const avatar=await import("../frontend/js/human-avatar.js");
    const raw=gunzipSync(await readFile(new URL("../frontend/assets/ally-head.bin.gz",import.meta.url)));
    const bytes=raw.buffer.slice(raw.byteOffset,raw.byteOffset+raw.byteLength);
    const mesh=avatar.decodeMesh(bytes);
    // At the projector cut plane, every intersecting mesh edge must be
    // inside the ring, even at the extrema of the subtle idle pitch.
    const {height,radius}=avatar.projector;
    for(const pitch of [-.055,0,.055]){
      for(let i=0;i<mesh.indices.length;i+=3){
        for(let j=0;j<3;j++){
          const a=mesh.indices[i+j]*8,b=mesh.indices[i+(j+1)%3]*8;
          const ax=mesh.vertices[a],ay=mesh.vertices[a+1],az=mesh.vertices[a+2];
          const bx=mesh.vertices[b],by=mesh.vertices[b+1],bz=mesh.vertices[b+2];
          const c=Math.cos(pitch),s=Math.sin(pitch);
          const y1=c*ay-s*az,y2=c*by-s*bz;
          if((y1<height)===(y2<height))continue;
          const t=(height-y1)/(y2-y1);
          const x=ax+(bx-ax)*t,z=(s*ay+c*az)+(s*(by-ay)+c*(bz-az))*t;
          assert.ok(Math.hypot(x,z)<radius,"mesh crosses outside the projector");
        }
      }
    }
    assert.ok(mesh.vertices.length/8>10000);
    assert.equal(mesh.vertices.length%8,0);
    assert.equal(mesh.indices.length%3,0);
    assert.equal(mesh.morphs.length,9);
    for(const morph of mesh.morphs){
      assert.equal(morph.length,mesh.vertices.length/8*3);
      assert.ok(morph.some(function nonzero(v){return v!==0;}));
    }
    assert.ok(mesh.vertices.every(Number.isFinite));
    assert.ok(mesh.indices.every(function valid(i){return i<mesh.vertices.length/8;}));
    for(const [viseme,index] of [["open",0],["wide",1],["round",3],["closed",5]]) {
      assert.ok(avatar.motionAt(.1,"speaking",viseme).weights[index]>.2);
    }
    assert.ok(avatar.motionAt(.09,"idle","rest").weights[6]>.9);
    assert.equal(avatar.motionAt(.09,"idle","rest",true).weights[6],0);
    assert.equal(avatar.motionAt(.25,"idle","rest",true).yaw,0);
    assert.ok(avatar.motionAt(.25,"idle","open").weights.slice(0,6).every(function zero(v){return v===0;}));
    assert.throws(function invalid(){avatar.decodeMesh(bytes.slice(0,20));});
    const edges=avatar.meshEdges(mesh.indices);
    assert.ok(edges.length>0 && edges.length<=mesh.indices.length*2);
    assert.ok(edges.every(function validEdge(i){return i<mesh.vertices.length/8;}));
    assert.equal(avatar.hologramState("idle","true"),"thinking");
    assert.equal(avatar.hologramState("idle","false"),"idle");
    assert.equal(avatar.hologramState("speaking","true"),"speaking");
    assert.equal(avatar.hologramState("listening","true"),"listening");

  } finally { delete globalThis.document; delete globalThis.matchMedia; }
});



test("holographic wireframe deduplicates shared and degenerate edges",async function testEdges(){
  globalThis.document={getElementById(){return null;}};
  globalThis.matchMedia=function matchMedia(){return {matches:false};};
  try {
    const {meshEdges}=await import("../frontend/js/human-avatar.js");
    assert.deepEqual(Array.from(meshEdges([0,1,2,2,1,3,3,3,3])),[0,1,1,2,0,2,1,3,2,3]);
  } finally {delete globalThis.document;delete globalThis.matchMedia;}
});

test("avatar keeps its fallback visible until first successful frame and restores on failure",async function testFaceDisplay(){
  globalThis.document={getElementById(){return null;}};
  globalThis.matchMedia=function matchMedia(){return {matches:false};};
  try {
    const {setFaceDisplay}=await import("../frontend/js/human-avatar.js");
    const canvas={hidden:true,dataset:{}};
    const fallback={hidden:false};
    setFaceDisplay(canvas,fallback,"loading");
    assert.equal(canvas.hidden,false);
    assert.equal(fallback.hidden,false);
    assert.equal(canvas.dataset.rendered,undefined);
    setFaceDisplay(canvas,fallback,"rendered");
    assert.equal(canvas.hidden,false);
    assert.equal(canvas.dataset.rendered,"true");
    assert.equal(canvas.tabIndex,0);
    assert.equal(fallback.hidden,true);
    setFaceDisplay(canvas,fallback,"fallback");
    assert.equal(canvas.hidden,true);
    assert.equal(canvas.tabIndex,-1);
    assert.equal(canvas.dataset.rendered,undefined);
    assert.equal(fallback.hidden,false);
  } finally {delete globalThis.document;delete globalThis.matchMedia;}
});

test("orbit wraps through a full revolution in both directions",async function testOrbit(){
  const {orbitAngle}=await import("../frontend/js/human-avatar.js");
  const full=2*Math.PI;
  assert.ok(Math.abs(orbitAngle(0,100,400)-Math.PI/2)<1e-8);
  assert.ok(Math.abs(orbitAngle(0,-100,400)-3*Math.PI/2)<1e-8);
  assert.ok(orbitAngle(0,400,400)<1e-8);
  assert.ok(orbitAngle(0,-800,400)<1e-8);
  assert.ok(Math.abs(orbitAngle(Math.PI,100,400)-3*Math.PI/2)<1e-8);
  assert.ok(orbitAngle(0,1,0)<full);
});
