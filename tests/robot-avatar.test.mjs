import test from "node:test";
import assert from "node:assert/strict";
import {buildRobotMesh,projector,orbitAngle,motionAt,hologramState,setFaceDisplay} from "../frontend/js/robot-avatar.js";

test("original robot mesh is finite, indexed, compact and contains all mechanical and LED groups",function testMesh(){
  const {vertices,indices}=buildRobotMesh();
  assert.equal(vertices.length%9,0);
  assert.ok(vertices.length/9>1000&&vertices.length/9<20000);
  assert.ok(vertices.every(Number.isFinite));
  assert.equal(indices.length%3,0);
  assert.ok(indices.length/3<25000);
  assert.ok(indices.every(function inBounds(i){return i<vertices.length/9;}));
  const materials=new Set(),groups=new Set(),leds=new Set();
  for(let i=0;i<vertices.length;i+=9){
    assert.ok(Math.abs(Math.hypot(...vertices.slice(i+3,i+6))-1)<1e-5);
    materials.add(vertices[i+6]);groups.add(vertices[i+7]);leds.add(vertices[i+8]);
    if(vertices[i+1]<=projector.height+.01){
      assert.ok(Math.hypot(vertices[i],vertices[i+2])<projector.radius);
      assert.equal(vertices[i+7],0,"projector collar remains fixed");
    }
  }
  assert.deepEqual([...materials].sort(),[0,1,2,3,4]);
  assert.deepEqual([...groups].sort(),[0,1]);
  assert.equal(leds.size,11);
  assert.ok([...Array(11).keys()].every(function present(i){return leds.has(i);}));
  assert.deepEqual(buildRobotMesh(),{vertices,indices});
});

test("drag supports full yaw in both directions and viewport-relative rotation",function testOrbit(){
  assert.ok(Math.abs(orbitAngle(0,200,400)-Math.PI)<1e-10);
  assert.ok(Math.abs(orbitAngle(0,-200,400)-Math.PI)<1e-10);
  assert.equal(orbitAngle(Math.PI,200,400),0);
  assert.equal(orbitAngle(0,-400,400),0);
  assert.ok(Math.abs(orbitAngle(0,1,24)-Math.PI/12)<1e-10);
});

test("voice LEDs and blinking change with real voice states, respecting reduced motion",function testMotion(){
  assert.ok(motionAt(.09,"idle","rest").blink>.99);
  assert.equal(motionAt(.3,"idle","rest").blink,0);
  assert.ok(motionAt(.1,"listening","rest").wave>motionAt(.1,"idle","rest").wave);
  assert.ok(motionAt(.1,"speaking","open").wave>motionAt(.1,"speaking","closed").wave);
  assert.notEqual(motionAt(.1,"speaking","open").wave,motionAt(.2,"speaking","open").wave);
  const calm=motionAt(.09,"speaking","open",true);
  assert.equal(calm.blink,0);assert.equal(calm.yaw,0);assert.equal(calm.pitch,0);
  assert.equal(calm.wave,motionAt(.4,"speaking","open",true).wave);
  assert.equal(hologramState("idle","true"),"thinking");
  assert.equal(hologramState("speaking","true"),"speaking");
  assert.equal(hologramState("listening","false"),"listening");
  assert.equal(hologramState("idle","false"),"idle");
});

test("CSS fallback stays visible until the first successful frame and returns on failure",function testFallback(){
  const canvas={hidden:true,dataset:{}},fallback={hidden:false};
  setFaceDisplay(canvas,fallback,"loading");
  assert.equal(canvas.hidden,false);assert.equal(fallback.hidden,false);
  assert.equal(canvas.tabIndex,-1);
  setFaceDisplay(canvas,fallback,"rendered");
  assert.equal(canvas.dataset.rendered,"true");assert.equal(fallback.hidden,true);
  assert.equal(canvas.tabIndex,0);
  setFaceDisplay(canvas,fallback,"fallback");
  assert.equal(canvas.hidden,true);assert.equal(fallback.hidden,false);
  assert.equal(canvas.dataset.rendered,undefined);
});
