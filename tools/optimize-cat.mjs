import { readFileSync, statSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import assert from "node:assert/strict";

function readModel(path) {
  const file = readFileSync(path);
  assert.equal(file.subarray(0, 4).toString(), "glTF");
  assert.equal(file.readUInt32LE(4), 2);
  assert.equal(file.readUInt32LE(8), file.length);
  assert.equal(file.subarray(16, 20).toString(), "JSON");
  return JSON.parse(file.subarray(20, 20 + file.readUInt32LE(12)).toString());
}

function triangles(model) {
  let count = 0;
  for (const mesh of model.meshes) {
    for (const primitive of mesh.primitives) {
      assert.equal(primitive.mode ?? 4, 4);
      count += model.accessors[primitive.indices].count / 3;
    }
  }
  return count;
}

function durations(model) {
  const result = new Map();
  for (const animation of model.animations) {
    let duration = 0;
    for (const sampler of animation.samplers) {
      duration = Math.max(duration, ...model.accessors[sampler.input].max);
    }
    result.set(animation.name, duration);
  }
  return result;
}

function verifyModel(input, output) {
  const original = readModel(input);
  const optimized = readModel(output);
  assert.ok(statSync(output).size < statSync(input).size * 0.45, "model is not substantially smaller");
  assert.ok(triangles(optimized) < triangles(original) * 0.45, "mesh is not sufficiently simplified");
  assert.deepEqual(optimized.skins.map(skin => skin.joints.length), original.skins.map(skin => skin.joints.length));
  const oldDurations = durations(original);
  const newDurations = durations(optimized);
  assert.deepEqual([...newDurations.keys()].sort(), [...oldDurations.keys()].sort());
  for (const [name, duration] of oldDurations) {
    assert.ok(Math.abs(newDurations.get(name) - duration) < 0.1, "animation duration changed: " + name);
  }
  assert.equal(optimized.images.length, original.images.length);
  for (const ext of optimized.extensionsRequired ?? []) {
    assert.ok(["KHR_mesh_quantization", "KHR_texture_transform"].includes(ext), "unsupported extension: " + ext);
  }
  console.log("Cat model optimized:", statSync(input).size, "→", statSync(output).size, "bytes;",
    triangles(original), "→", triangles(optimized), "triangles;", newDurations.size, "animations preserved.");
}

function main() {
  const [input, output] = process.argv.slice(2);
  if (!input || !output || resolve(input) === resolve(output)) throw new Error("Provide distinct input and output GLB paths");
  // Preserve the source asset and named rig. Limit geometric deviation to 0.5%.
  // No decoder-specific compression: the existing Three.js loader handles the output.
  const result = spawnSync("npm", ["exec", "--yes", "--package=gltfpack@1.3.0", "--", "gltfpack",
    "-i", input, "-o", output, "-si", "0.12", "-se", "0.005", "-kn", "-km", "-ke", "-af", "0"], {stdio: "inherit"});
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error("gltfpack failed");
  verifyModel(input, output);
}

main();
