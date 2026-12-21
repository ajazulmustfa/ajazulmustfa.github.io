# ID7M local talking avatar (MuseTalk 1.5)

This optional Windows companion generates a **lip-synchronized MP4 of the fictional ID7M portrait** from an explicit test or the latest actual AI reply. It does not change the Go API, PostgreSQL, EC2 instance or GitHub Pages deployment architecture. It is off until the user starts the companion and enters the temporary token. No paid service or external avatar API is used.

This first integration is **clip-based, not a low-latency live video stream**. MuseTalk loads the model for each request and renders before playback. Real-time streaming needs a warmed GPU process, a streaming transport and performance measurements on the target laptop. A still portrait can produce lip movement, but does not guarantee natural independent eye/head movement or expressions.

## 1. Check the Windows laptop

In PowerShell:
    nvidia-smi
    ffmpeg -version

If NVIDIA CUDA is unavailable, do not expect this configuration to render on the CPU. The upstream project reports 30+ FPS on a Tesla V100 and approximately five minutes for an 8-second clip on a tested 4 GB RTX 3050 Ti laptop. Those are upstream measurements, not an ID7M benchmark.

## 2. Prepare the official model

Follow the installation and weight instructions for **MuseTalk 1.5** at https://github.com/TMElyralab/MuseTalk. Review the upstream license and all component/model licenses for your use. Use a separate Conda environment, Python 3.10, and a CUDA-compatible PyTorch version per upstream instructions. Install FFmpeg and put its executable on PATH. Clone the official repo into a simple path with no spaces (e.g. C:/MuseTalk). Download the official weights according to the upstream guide. Record the source commit you tested (git rev-parse HEAD inside MuseTalk). Do not install it on the EC2 instance.

Windows built-in **desktop SAPI/System.Speech** voices generate the WAV locally. In Windows settings, install an appropriate Hindi or English voice if needed. Some modern Windows voices are not exposed via System.Speech. The companion prefers a compatible female voice, otherwise uses another matching installed voice. Mixed Roman Hindi pronunciation is dependent on the voice. No language-model translation or voice clone is added.

## 3. Check and run

From the ID7M repository directory using the active MuseTalk Conda environment:
    python local-avatar/server.py --musetalk-dir C:/MuseTalk --check
    python local-avatar/server.py --musetalk-dir C:/MuseTalk

The preflight checks key model files, CUDA and executable availability; a successful preflight is not a complete inference or voice test. Review the local script before running. If Windows blocks script execution, review the PowerShell execution policy and script trust; do not disable execution security globally.

The server binds to 127.0.0.1:8766 only, prints a temporary 43-character access token (not your site login token), and accepts one GPU render at a time. It never receives the site admin token and it does not persist reply text or media beyond the temporary render directory. Ctrl+C stops it. Use a trusted single-user machine.

## 4. Use the ID7M dashboard

After the frontend changes are reviewed and deployed by you, open the AI Agent and expand **Advanced talking avatar · local MuseTalk**. Paste the temporary token and select Test talking avatar to verify a real generated clip, or Animate last reply after getting an AI response. Optional auto-render replaces browser speech for new eligible replies; it is off by default. Select Hindi/Hinglish or English in the voice controls. The browser may require local network access permission to reach the loopback server; allow it only for ID7M if you choose to use this feature. If unavailable, use the regular voice assistant; the local frontend test origin http://127.0.0.1:8765 is also explicitly supported.

Reply text is sent only to your localhost renderer after an explicit button click, or for new replies after you explicitly enable automatic rendering for the current tab. A 1200-character limit and single-job lock constrain usage. The temporary token is kept only in the open workspace and cleared on sign-out; nothing is placed in local storage. Stopping playback or leaving the page cancels the browser request; an active local GPU process may still finish. Do not expose port 8766 with a reverse proxy, router forwarding, public tunnel or cloud firewall. No additional IAM access is needed.

## 5. Verification and next phase

Unit tests mock inference and cover request validation, authorization and successful MP4 delivery:
    python -m unittest discover -s local-avatar -p "test_*.py"

Actual CUDA inference, Windows SAPI voice availability, HTTPS-to-loopback permission, visual quality and latency need to be verified on the home PC. Once measured, a later change can keep the model warm and implement frame/audio streaming if hardware permits. Browser voice-only fallback remains available in ID7M.
