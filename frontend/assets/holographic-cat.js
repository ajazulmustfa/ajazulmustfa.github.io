// The 3D cat is a visual effect. Rendering and pointer tracking belong in the browser.
async function startCat() {
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  const mobile = matchMedia("(pointer: coarse)").matches;
  const modelURL = new URL("./maine-coon-cat-rigged.glb", import.meta.url).href;
  // Start the model transfer while the rendering modules are downloading.
  const [THREE, { GLTFLoader }, modelBytes] = await Promise.all([
    import("https://esm.sh/three@0.170.0"),
    import("https://esm.sh/three@0.170.0/examples/jsm/loaders/GLTFLoader.js"),
    downloadCatModel(modelURL),
  ]);
  const model = await new GLTFLoader().parseAsync(modelBytes, new URL(".", modelURL).href);

  const renderer = new THREE.WebGLRenderer({ alpha: true, antialias: !mobile });
  const stageSize = mobile ? 200 : 260;
  renderer.setPixelRatio(Math.min(devicePixelRatio, mobile ? 1 : 1.5));
  renderer.setSize(stageSize, stageSize);
  Object.assign(renderer.domElement.style, {
    position: "fixed",
    left: "0",
    top: "0",
    pointerEvents: "none",
    zIndex: "30",
    willChange: "transform",
  });
  renderer.domElement.setAttribute("aria-hidden", "true");
  document.body.append(renderer.domElement);

  const scene = new THREE.Scene();
  const halfStage = stageSize / 2;
  const camera = new THREE.OrthographicCamera(-halfStage, halfStage, halfStage, -halfStage, .1, 2000);
  camera.position.z = 500;

  scene.add(new THREE.HemisphereLight(0xdffaff, 0x26364a, 2));
  const light = new THREE.DirectionalLight(0x77ddff, 3);
  light.position.set(100, 200, 300);
  scene.add(light);

  const cat = model.scene;
  const bounds = new THREE.Box3().setFromObject(cat);
  const size = bounds.getSize(new THREE.Vector3());
  const position = new THREE.Group();
  const body = new THREE.Group();
  body.add(cat);
  cat.position.sub(bounds.getCenter(new THREE.Vector3()));
  body.scale.setScalar((mobile ? 100 : 145) / Math.max(size.x, size.y, size.z));
  body.rotation.x = .18;
  position.add(body);
  scene.add(position);

  function lightMesh(object) {
    if (!object.isMesh) return;
    for (const material of [].concat(object.material)) {
      if (material.emissive) {
        material.emissive.setHex(0x07566b);
        material.emissiveIntensity = .25;
      }
    }
  }
  cat.traverse(lightMesh);

  const mixer = new THREE.AnimationMixer(cat);
  let currentAction;
  function play(name) {
    const clip = findAnimation(model.animations, name)
      || findAnimation(model.animations, "idle")
      || model.animations[0];
    if (!clip) return;

    const action = mixer.clipAction(clip);
    if (action === currentAction) return;
    currentAction?.fadeOut(.15);
    action.reset().setEffectiveTimeScale(name === "run" ? 1.25 : name === "walk" ? 1.15 : 1).fadeIn(.15).play();
    currentAction = action;
  }

  let x = clampCatAxis(innerWidth / 2 - 100, innerWidth);
  let y = clampCatAxis(-innerHeight / 2 + 100, innerHeight);
  let targetX = x;
  let targetY = y;
  let lastMovement = performance.now();
  let reactionUntil = 0;

  let lastTransform = "";
  function placeCanvas() {
    const transform = catCanvasTransform(x, y, innerWidth, innerHeight, stageSize);
    if (transform !== lastTransform) {
      renderer.domElement.style.transform = transform;
      lastTransform = transform;
    }
  }

  function resize() {
    x = clampCatAxis(x, innerWidth);
    y = clampCatAxis(y, innerHeight);
    targetX = clampCatAxis(targetX, innerWidth);
    targetY = clampCatAxis(targetY, innerHeight);
    placeCanvas();
  }
  placeCanvas();
  addEventListener("resize", resize);

  function follow(event) {
    targetX = clampCatAxis(event.clientX - innerWidth / 2 - 65, innerWidth);
    targetY = clampCatAxis(innerHeight / 2 - event.clientY - 45, innerHeight);
    lastMovement = performance.now();
  }

  addEventListener("pointermove", follow, { passive: true });
  if (mobile) addEventListener("pointerdown", follow, { passive: true });

  function reactToClick(event) {
    if (Math.hypot(event.clientX - innerWidth / 2 - x, innerHeight / 2 - event.clientY - y) < 130) {
      reactionUntil = performance.now() + 1800;
    }
  }
  addEventListener("click", reactToClick);

  let previousFrame = performance.now();
  function animateFrame() {
    const now = performance.now();
    if (document.hidden) {
      previousFrame = now;
      return;
    }
    const dx = targetX - x;
    const dy = targetY - y;
    const distance = Math.hypot(dx, dy);
    const active = distance > 35 || now < reactionUntil;
    // Render less frequently while stationary, but react immediately to the pointer.
    if (!active && now - previousFrame < 32) return;

    const delta = Math.min((now - previousFrame) / 1000, .1);
    previousFrame = now;

    if (distance > 35) {
      const step = catTravelStep(distance, delta);
      x += dx / distance * step;
      y += dy / distance * step;
      const direction = dx > 0 ? Math.PI / 2 : -Math.PI / 2;
      const difference = direction - body.rotation.y;
      body.rotation.y += Math.atan2(Math.sin(difference), Math.cos(difference)) * Math.min(1, delta * 7);
    }

    if (now < reactionUntil) play("cute");
    else if (distance > 180) play("run");
    else if (distance > 35) play("walk");
    else if (now - lastMovement > 12000) play("sleep");
    else play("idle");

    placeCanvas();
    mixer.update(delta);
    renderer.render(scene, camera);
  }
  // Reset elapsed time when coming back from a hidden tab.
  function resetFrameClock() {
    previousFrame = performance.now();
  }
  document.addEventListener("visibilitychange", resetFrameClock);
  renderer.setAnimationLoop(animateFrame);
}

async function downloadCatModel(url) {
  const response = await fetch(url);
  if (!response.ok) throw new Error("Cat model download failed");
  return response.arrayBuffer();
}

export function clampCatAxis(value, viewportSize) {
  const extent = Math.max(0, viewportSize / 2 - 75);
  return Math.max(-extent, Math.min(extent, value));
}

export function catTravelStep(distance, delta) {
  return Math.max(0, Math.min(distance - 35, (distance > 180 ? 520 : 220) * delta));
}

export function catCanvasTransform(x, y, width, height, stageSize) {
  return "translate3d(" + (width / 2 + x - stageSize / 2) + "px, " +
    (height / 2 - y - stageSize / 2) + "px, 0)";
}

function findAnimation(animations, name) {
  for (const clip of animations) {
    if (clip.name.toLowerCase().includes(name)) return clip;
  }
}

function reportCatError(error) {
  console.warn("3D companion unavailable:", error.message);
}

if (typeof document !== "undefined" && typeof matchMedia === "function") {
  startCat().catch(reportCatError);
}
