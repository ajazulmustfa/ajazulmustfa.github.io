# ID7M browser digital human

The stylized female bust is original procedural geometry. No external model, image licensing dependency, paid rendering service or third-party runtime is required. The WebGL2 renderer draws actual indexed 3D geometry from the compressed asset in frontend/assets/id7m-human.bin.gz; the previous portrait stays as a fallback for unsupported browsers. GPU rendering here means the visitor's browser graphics hardware, not an AWS GPU server.

The generator uses Blender 4.3 and is reproducible from the repository root:
    blender -b -t 4 --python tools/build-avatar.py

It outputs the compressed binary mesh plus a Blender preview (avatar-preview.png). The binary uses 16-bit quantized positions/normals and indexed triangles, with separate groups for eyes, mouth, lips and body. The preview is of the Blender model, not a browser screenshot. The browser renderer uses a simpler lighting shader.

Lip-sync uses the browser's real speaking state, approximate word-boundary vowel shapes if available, and a procedural mouth motion between boundaries. This is not audio-derived phoneme-accurate lip-sync; the quality of mixed Hindi/English voices depends on browser support. Idle blinking and head motion stop under reduced-motion settings, and rendering pauses when hidden/off-page. Speech only moves the mouth during speaking, not while listening.

The model is intentionally stylized and is not a photorealistic 3D reconstruction of the old 2D face. Existing provider-gated AI chat, browser recognition and logout behavior remain unchanged. No MuseTalk or server-side changes are included. This can replace the local MuseTalk PR as a zero-additional-hosting-cost alternative.

Run tests: node --test tests/human-avatar.test.mjs
