// Optional browser voice layer. No audio endpoints or paid providers are added.
const Recognition = window.SpeechRecognition || window.webkitSpeechRecognition;
const synth = window.speechSynthesis;
const canSpeak = Boolean(synth && window.SpeechSynthesisUtterance);
let recognition = null;
let utterance = null;

function el(id) { return document.getElementById(id); }
function status(message) { el("voice-status").textContent = message; }
function accessible() {
  return !el("dashboard").hidden && !el("agent-view").hidden && !document.hidden;
}
function state(value) {
  el("voice-console").dataset.voiceState = value;
  if (value !== "speaking") el("voice-console").dataset.avatarViseme = "rest";
  el("voice-mic").setAttribute("aria-pressed", String(value === "listening"));
  el("voice-mic-label").textContent = value === "listening" ? "Stop listening" : "Start listening";
  el("voice-read-label").textContent = value === "speaking" ? "Stop speaking" : "Read last reply";
}
function stopRecognition() {
  if (!recognition) return;
  const active = recognition;
  recognition = null;
  try { active.abort(); } catch { /* Already ended. */ }
}
function stopSpeech() {
  if (!utterance) return;
  utterance = null;
  try { synth.cancel(); } catch { /* Browser voices may be unavailable. */ }
}
export function stopVoice() {
  stopRecognition();
  stopSpeech();
  state("idle");
}
export function resetVoice() {
  stopVoice();
  el("voice-transcript").value = "";
  el("voice-auto").checked = false;
  el("voice-use").disabled = true;
  el("voice-language").value = "hi-IN";
  status(Recognition ? "Press Start listening to use your microphone." : "Microphone recognition is unavailable in this browser. You can type a command instead.");
}
function updateTranscript() {
  el("voice-use").disabled = !el("voice-transcript").value.trim();
}
function recognitionError(event) {
  if (event.error === "not-allowed" || event.error === "service-not-allowed") return "Microphone permission or browser speech service denied. Use text instead.";
  if (event.error === "no-speech") return "No speech detected. Try again.";
  return "Speech recognition unavailable (" + event.error + "). Use text instead.";
}
function toggleMicrophone() {
  if (!Recognition || !accessible()) return;
  if (recognition) {
    stopRecognition(); state("idle"); status("Listening stopped."); return;
  }
  stopSpeech();
  let active;
  try {
    active = new Recognition();
    recognition = active;
    active.lang = el("voice-language").value;
    active.continuous = false;
    active.interimResults = false;
    active.maxAlternatives = 1;
    active.onstart = function onStart() {
      if (recognition !== active || !accessible()) return;
      state("listening"); status("Listening…");
    };
    active.onresult = function onResult(event) {
      if (recognition !== active || !accessible()) return;
      const parts = [];
      for (let i = event.resultIndex; i < event.results.length; i++) {
        if (event.results[i].isFinal) parts.push(event.results[i][0].transcript);
      }
      if (!parts.length) return;
      el("voice-transcript").value = parts.join(" ").slice(0,2500);
      updateTranscript();
      status("Review your transcript, then select Continue.");
    };
    active.onerror = function onError(event) {
      if (recognition !== active) return;
      recognition = null; state("idle"); status(recognitionError(event));
    };
    active.onend = function onEnd() {
      if (recognition !== active) return;
      recognition = null; state("idle");
      if (el("voice-status").textContent === "Listening…") status("Listening ended. Try again or type a command.");
    };
    status("Requesting microphone access…");
    state("listening");
    active.start();
  } catch {
    recognition = null; state("idle");
    status("Could not start microphone recognition. Use text instead.");
  }
}

function getCommand(value) {
  const command = value.toLowerCase().trim().replace(/[.!?।]+$/u,"").replace(/\s+/g," ");
  const commands = {
    "open opportunities":"nav-opportunities", "show opportunities":"nav-opportunities", "opportunities kholo":"nav-opportunities",
    "जॉब दिखाओ":"nav-opportunities", "ओपन ऑपर्च्युनिटीज":"nav-opportunities", "ओपन ऑपर्च्युनिटीज़":"nav-opportunities",
    "open saved jobs":"nav-saved", "show saved jobs":"nav-saved", "saved jobs kholo":"nav-saved", "सेव्ड जॉब्स खोलो":"nav-saved", "ओपन सेव्ड जॉब्स":"nav-saved",
    "open applications":"nav-applications", "show applications":"nav-applications", "applications kholo":"nav-applications", "एप्लीकेशन खोलो":"nav-applications", "ओपन एप्लीकेशन्स":"nav-applications"
  };
  return Object.hasOwn(commands,command) ? commands[command] : null;
}
function applyTranscript() {
  if (!accessible()) return;
  const value = el("voice-transcript").value.trim();
  if (!value) return;
  const id = getCommand(value);
  if (id && !el(id).hidden && !el(id).disabled) {
    el("voice-transcript").value = ""; updateTranscript();
    stopVoice(); status("Opened requested workspace.");
    el(id).click();
    return;
  }
  const prompt = el("agent-prompt");
  if (prompt.disabled) {
    status("AI provider is not ready. Try “open opportunities”, “open saved jobs”, or “open applications”.");
    return;
  }
  const combined = prompt.value.trim() ? prompt.value + " " + value : value;
  if (combined.length > prompt.maxLength) { status("Message is too long. Shorten the transcript first."); return; }
  prompt.value = combined;
  el("voice-transcript").value = ""; updateTranscript();
  status("Added to your message. Review it and press Send when ready.");
  prompt.focus();
}
function chooseVoice(lang) {
  const voices = synth.getVoices();
  const prefix = lang.split("-")[0];
  const matching = voices.filter(function match(voice) { return voice.lang.toLowerCase().startsWith(prefix); });
  const exact = matching.filter(function matchExact(voice) { return voice.lang.toLowerCase() === lang.toLowerCase(); });
  const candidates = exact.length ? exact : matching;
  // The browser does not expose voice gender consistently; prefer known female voice names if present.
  return candidates.find(function prefer(voice) { return /female|neerja|heera|zira|samantha/i.test(voice.name); }) || candidates.find(function local(voice) { return voice.localService; }) || candidates[0];
}
// Browser speech has word boundaries, not guaranteed phoneme timings.
export function avatarViseme(word) {
  const value = String(word).toLowerCase();
  if (/[mmbpमबप]/u.test(value.charAt(0))) return "closed";
  if (/[oouओऔउऊोौुू]/u.test(value)) return "round";
  if (/[iieऐईइएीिेै]/u.test(value)) return "wide";
  return "open";
}
function updateAvatarViseme(text, index = 0) {
  const word = text.slice(index).trim().split(/\s+/u)[0] || "";
  el("voice-console").dataset.avatarViseme = avatarViseme(word);
}
function speak(text) {
  if (!canSpeak || !accessible() || !text) return;
  stopVoice();
  const lang = el("voice-language").value;
  const active = new SpeechSynthesisUtterance(text);
  utterance = active;
  active.lang = lang;
  const voice = chooseVoice(lang);
  if (voice) active.voice = voice;
  active.rate = .95;
  active.onstart = function onStart() {
    if (utterance !== active) return;
    state("speaking"); updateAvatarViseme(text); status("Speaking…");
  };
  active.onboundary = function onBoundary(event) {
    if (utterance === active && Number.isFinite(event.charIndex)) updateAvatarViseme(text, event.charIndex);
  };
  active.onend = function onEnd() {
    if (utterance !== active) return;
    utterance = null; state("idle"); status("Voice playback complete.");
  };
  active.onerror = function onError() {
    if (utterance !== active) return;
    utterance = null; state("idle"); status("Voice playback unavailable in this browser.");
  };
  try { synth.speak(active); status("Starting voice playback…"); }
  catch { utterance = null; state("idle"); status("Voice playback unavailable in this browser."); }
}
function testVoice() {
  if (utterance) { stopVoice(); status("Voice playback stopped."); return; }
  speak(el("voice-language").value === "hi-IN" ? "नमस्ते अजाज़ुल! मैं आई डी सेवन एम हूँ। आपकी करियर जर्नी में मदद करने के लिए तैयार हूँ।" : "Hello Ajazul. I'm ID7M, your career assistant. How can I help today?");
}
function readLastReply() {
  if (utterance) { stopVoice(); status("Voice playback stopped."); return; }
  const replies = document.querySelectorAll('#chat-history [data-role="assistant"] p');
  if (!replies.length) { status("No AI reply yet. Use Test voice to hear the browser voice."); return; }
  speak(replies[replies.length-1].textContent);
}
export function speakNewReply(messages) {
  if (!el("voice-auto").checked || !accessible()) return;
  const last = messages[messages.length-1];
  if (last && last.role === "assistant") speak(last.content);
}
function stopWhenHidden() { if (document.hidden) stopVoice(); }
el("voice-mic").disabled = !Recognition;
el("voice-test").disabled = el("voice-read").disabled = el("voice-auto").disabled = !canSpeak;
el("voice-mic").addEventListener("click",toggleMicrophone);
el("voice-transcript").addEventListener("input",updateTranscript);
el("voice-use").addEventListener("click",applyTranscript);
el("voice-test").addEventListener("click",testVoice);
el("voice-read").addEventListener("click",readLastReply);
document.addEventListener("visibilitychange",stopWhenHidden);
window.addEventListener("pagehide",stopVoice);
resetVoice();

