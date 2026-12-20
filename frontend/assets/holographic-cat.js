// The 3D cat is a visual effect. Rendering and pointer tracking belong in the browser.
async function startCat() {
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  const mobile = matchMedia("(pointer: coarse)").matches;
  const modelURL = new URL("./maine-coon-cat-rigged.glb", import.meta.url).href;
  const [THREE, { GLTFLoader }] = await Promise.all([
    import("https://esm.sh/three@0.170.0"),
    import("https://esm.sh/three@0.170.0/examples/jsm/loaders/GLTFLoader.js"),
  ]);
  const model = await new GLTFLoader().loadAsync(modelURL);

  const renderer = new THREE.WebGLRenderer({ alpha: true, antialias: !mobile });
  renderer.setPixelRatio(Math.min(devicePixelRatio, mobile ? 1 : 1.5));
  Object.assign(renderer.domElement.style, {
    position: "fixed",
    inset: "0",
    pointerEvents: "none",
    zIndex: "30",
  });
  renderer.domElement.setAttribute("aria-hidden", "true");
  document.body.append(renderer.domElement);

  const scene = new THREE.Scene();
  const camera = new THREE.OrthographicCamera(-1, 1, 1, -1, .1, 2000);
  camera.position.z = 500;

  function resize() {
    renderer.setSize(innerWidth, innerHeight);
    Object.assign(camera, {
      left: -innerWidth / 2,
      right: innerWidth / 2,
      top: innerHeight / 2,
      bottom: -innerHeight / 2,
    });
    camera.updateProjectionMatrix();
  }
  resize();
  addEventListener("resize", resize);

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
    currentAction?.fadeOut(.25);
    action.reset().fadeIn(.25).play();
    currentAction = action;
  }

  let x = innerWidth / 2 - 100;
  let y = -innerHeight / 2 + 100;
  let targetX = x;
  let targetY = y;
  let lastMovement = performance.now();
  let reactionUntil = 0;

  function follow(event) {
    targetX = Math.max(-innerWidth / 2 + 75, Math.min(innerWidth / 2 - 75, event.clientX - innerWidth / 2 - 65));
    targetY = Math.max(-innerHeight / 2 + 75, Math.min(innerHeight / 2 - 75, innerHeight / 2 - event.clientY - 45));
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
    if (mobile && now - previousFrame < 32) return;

    const delta = Math.min((now - previousFrame) / 1000, .05);
    previousFrame = now;
    const dx = targetX - x;
    const dy = targetY - y;
    const distance = Math.hypot(dx, dy);

    if (distance > 35) {
      const step = Math.min(distance - 35, (distance > 180 ? 240 : 100) * delta);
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

    position.position.set(x, y, 0);
    mixer.update(delta);
    renderer.render(scene, camera);
  }
  renderer.setAnimationLoop(animateFrame);
}

function findAnimation(animations, name) {
  for (const clip of animations) {
    if (clip.name.toLowerCase().includes(name)) return clip;
  }
}

function reportCatError(error) {
  console.warn("3D companion unavailable:", error.message);
}

startCat().catch(reportCatError);
