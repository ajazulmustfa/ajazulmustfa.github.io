import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { gunzipSync } from "node:zlib";

test("original 3D asset, mouth movement, blinking and reduced motion",async function testAvatar() {
  globalThis.document={getElementById(){return null;}};
  globalThis.matchMedia=function matchMedia(){return {matches:false};};
  try {
    const avatar=await import("../frontend/js/human-avatar.js");
    const raw=gunzipSync(await readFile(new URL("../frontend/assets/id7m-human.bin.gz",import.meta.url)));
    const meshes=avatar.decodeMesh(raw.buffer.slice(raw.byteOffset,raw.byteOffset+raw.byteLength));
    assert.ok(meshes.length>20);
    assert.deepEqual([...new Set(meshes.map(function group(m){return m.group;}))].sort(),[0,1,2,3,4,5,6,7]);
    for(const mesh of meshes){
      assert.equal(mesh.vertices.length%6,0);
      assert.equal(mesh.indices.length%3,0);
      assert.ok(mesh.vertices.every(Number.isFinite));
    }
    assert.equal(avatar.motionAt(.25,"idle","open").mouth,0);
    assert.ok(avatar.motionAt(.1,"speaking","open").mouth>.5);
    assert.ok(avatar.motionAt(.1,"speaking","round").width<1);
    assert.ok(avatar.motionAt(.1,"speaking","closed").mouth<.2);
    assert.ok(avatar.motionAt(.075,"idle","rest").blink<.2);
    assert.equal(avatar.motionAt(.075,"idle","rest",true).blink,1);
    assert.equal(avatar.motionAt(.25,"idle","rest",true).yaw,0);
    assert.throws(function invalid(){avatar.decodeMesh(new ArrayBuffer(2));});
  } finally { delete globalThis.document; delete globalThis.matchMedia; }
});
