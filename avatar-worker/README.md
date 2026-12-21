# Optional server-rendered ID7M portrait (MuseTalk 1.5)

The browser uses an original AI-generated fictional portrait and a short generated silent idle animation, not a LivePortrait inference runtime. The old 3D mesh is no longer loaded by the page. The silent loop is not lip sync; browser speech remains an independent fallback.

For actual talking clips, a separately provisioned **NVIDIA CUDA GPU server** can run the supplied worker. No GPU, EC2 change, service or paid provider is provisioned by this change. The feature remains disabled unless your existing authenticated Go backend is configured. This is clip rendering with latency, not a real-time streaming implementation.

1. On the dedicated GPU machine, review and install [MuseTalk 1.5](https://github.com/TMElyralab/MuseTalk) from a pinned tested revision, its official model weights and CUDA environment. Install FFmpeg and [Piper](https://github.com/OHF-Voice/piper1-gpl), with licensed local Hindi and English ONNX voice models and accompanying config files. Check the licenses of all model weights. Roman Hindi pronunciation depends on the chosen voices; mixed-language speech is not guaranteed.
2. Set a random secret of 32+ characters in `ID7M_AVATAR_RENDER_SECRET` on the GPU worker and existing Go API. Use environment secrets, never commit them. Run:
   ```sh
   python avatar-worker/server.py --musetalk-dir /opt/MuseTalk \
     --python /opt/musetalk-env/bin/python --piper /opt/piper/bin/piper \
     --hindi-model /opt/voices/hindi.onnx --english-model /opt/voices/english.onnx
   ```
3. The worker listens only on loopback port 8766. Arrange a private, authenticated TLS ingress reachable from the Go server (not a public unauthenticated service). Set `ID7M_AVATAR_RENDER_URL=https://YOUR-PRIVATE-GPU-DNS/render` in the Go backend environment. Configure proxy timeouts for the bounded 165-second Go request; actual network topology and TLS certificate provisioning are intentionally not performed here.
4. Once the Go backend is deployed by the owner and the worker is reachable, sign in to ID7M, choose language, then Test animation or Animate last reply. The browser receives a bounded authenticated MP4 clip and revokes its object URL when closed. Only explicit clicks send selected reply text to the configured worker; no microphone audio is forwarded and rendering is off by default. One render at a time. Abort can stop the browser request; a worker subprocess may continue until its deadline.
5. Test a short clip on the actual GPU before relying on the feature. Worker command arguments and model file paths must be verified against the installed upstream revision. Strict input and output limits are enforced, but no actual GPU inference has been tested here. For longer content or low-latency streaming, build a warmed queue and streaming pipeline after measuring GPU performance.

The supplied generated idle loop is also the default MuseTalk video reference (converted to 25 fps); pass --portrait to use an alternative image or video locally. The frontend idle motion is supplied as a generated loop. It is not a claim that LivePortrait runs in the browser. The photorealistic avatar and clip are synthetic, not the likeness of a real identifiable person.
