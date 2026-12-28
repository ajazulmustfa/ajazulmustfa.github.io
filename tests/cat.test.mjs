import assert from "node:assert/strict";
import { test } from "node:test";
import { clampCatAxis, catTravelStep, catCanvasTransform } from "../frontend/assets/holographic-cat.js";

test("cat follows the pointer more than twice as fast without overshooting", function () {
  assert.equal(catTravelStep(400, 1), 365);
  assert.equal(catTravelStep(400, 0.1), 52);
  assert.equal(catTravelStep(100, 0.1), 22);
  assert.equal(catTravelStep(40, 0.1), 5);
  assert.equal(catTravelStep(30, 0.1), 0);
});

test("cat stays inside the viewport and handles tiny screens", function () {
  assert.equal(clampCatAxis(1000, 800), 325);
  assert.equal(clampCatAxis(-1000, 800), -325);
  assert.equal(clampCatAxis(0, 100), 0);
});

test("small canvas maps centered world coordinates to CSS viewport coordinates", function () {
  assert.equal(catCanvasTransform(0, 0, 1000, 800, 260), "translate3d(370px, 270px, 0)");
  assert.equal(catCanvasTransform(100, 50, 1000, 800, 260), "translate3d(470px, 220px, 0)");
});
