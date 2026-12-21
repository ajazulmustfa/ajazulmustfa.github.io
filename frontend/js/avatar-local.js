import { stopVoice } from "./voice.js";

const endpoint = "http://127.0.0.1:8766/render";
const maxText = 1200;
const maxVideo = 32 * 1024 * 1024;
let controller = null;
let videoURL = null;
let timeout = null;

function el(id) { return document.getElementById(id); }
function accessible() { return !el("dashboard").hidden && !el("agent-view").hidden && !document.hidden; }
function status(message) { el("avatar-status").textContent = message; }
function setBusy(busy) {
  el("avatar-test").disabled = el("avatar-reply").disabled = busy;
  el("avatar-stop").disabled = !busy;
}
export function stopAvatar() {
  if (controller) { controller.abort(); controller = null; }
  clearTimeout(timeout);
  const video = el("avatar-video");
  video.pause();
  video.hidden = true;
  video.removeAttribute("src");
  video.load();
  if (videoURL) { URL.revokeObjectURL(videoURL); videoURL = null; }
  setBusy(false);
}
export function resetAvatar() {
  stopAvatar();
  el("avatar-token").value = "";
  el("avatar-auto").checked = false;
  status("Local rendering is optional. No paid service is configured.");
}
function stopButton() { stopAvatar(); status("Playback/request stopped. A running GPU job may finish in the background."); }
function stopOnVoiceControl() { if (controller || videoURL) stopButton(); }
function stopWhenHidden() { if (document.hidden) stopOnVoiceControl(); }

async function render(text) {
  if (!accessible() || controller) return;
  const token = el("avatar-token").value.trim();
  if (!/^[A-Za-z0-9_-]{43}$/.test(token)) {
    status("Start the local renderer and paste its temporary token."); return;
  }
  if (!text || text.length > maxText) {
    status("Select an AI reply of 1–1200 characters. Long replies are not silently shortened."); return;
  }
  stopAvatar();
  stopVoice();
  const active = new AbortController();
  controller = active;
  setBusy(true);
  // TTS and GPU rendering can take several minutes on a laptop.
  timeout = setTimeout(function requestTimeout() {
    if (controller !== active) return;
    stopAvatar(); status("Local render timed out. Try a shorter reply.");
  }, 12 * 60 * 1000);
  status("Generating an audio-synchronized video on your computer…");
  try {
    const response = await fetch(endpoint, {
      method:"POST", mode:"cors", credentials:"omit", redirect:"error", cache:"no-store",
      headers:{"Authorization":"Bearer "+token,"Content-Type":"application/json"},
      body:JSON.stringify({text,language:el("voice-language").value}),
      signal:active.signal
    });
    if (controller !== active) return;
    if (!response.ok) {
      let message = "Local renderer rejected the request ("+response.status+").";
      try { const data = await response.json(); if (typeof data.error === "string") message = data.error.slice(0,200); } catch {}
      throw new Error(message);
    }
    if (response.headers.get("Content-Type")?.split(";")[0] !== "video/mp4") throw new Error("Renderer did not return an MP4.");
    const size = Number(response.headers.get("Content-Length"));
    if (size > maxVideo) throw new Error("Rendered video exceeds the size limit.");
    const blob = await response.blob();
    if (controller !== active || !accessible()) return;
    if (!blob.size || blob.size > maxVideo) throw new Error("Invalid rendered video size.");
    clearTimeout(timeout);
    controller = null;
    videoURL = URL.createObjectURL(blob);
    const video = el("avatar-video");
    video.src = videoURL;
    video.hidden = false;
    status("Talking avatar ready.");
    try { await video.play(); }
    catch { if (videoURL) status("Video ready. Press Play to start."); }
  } catch (error) {
    if (controller !== active) return;
    stopAvatar();
    status(error.name === "TypeError" ? "Cannot reach the local renderer. Start it and allow local network access if your browser asks." : error.message);
  }
}

// Enabled only through the explicit local rendering opt-in in this tab.
export function renderNewAvatarReply(messages) {
  if (!el("avatar-auto").checked || !accessible()) return false;
  const last = messages[messages.length-1];
  if (!last || last.role !== "assistant") return false;
  if (!/^[A-Za-z0-9_-]{43}$/.test(el("avatar-token").value.trim()) || !last.content || last.content.length > maxText) {
    status("Cannot auto-render this reply; check the token and 1200-character limit.");
    return false;
  }
  render(last.content);
  return true;
}

function testAvatar() {
  const language = el("voice-language").value;
  render(language === "hi-IN" ? "नमस्ते अजाज़ुल! मैं आई डी सेवन एम हूँ।" : "Hello Ajazul. I am ID7M.");
}
function animateReply() {
  const replies = document.querySelectorAll('#chat-history [data-role="assistant"] p');
  if (!replies.length) { status("No real AI reply yet. Use Test talking avatar."); return; }
  render(replies[replies.length-1].textContent);
}
function videoEnded() { stopAvatar(); status("Talking avatar playback complete."); }
function videoError() { if (videoURL) { stopAvatar(); status("Could not play the generated video."); } }
el("avatar-test").addEventListener("click",testAvatar);
el("avatar-reply").addEventListener("click",animateReply);
el("avatar-stop").addEventListener("click",stopButton);
el("avatar-video").addEventListener("ended",videoEnded);
el("avatar-video").addEventListener("error",videoError);
for (const id of ["voice-mic","voice-read","voice-test"]) el(id).addEventListener("click",stopOnVoiceControl,true);
el("chat-form").addEventListener("submit",stopOnVoiceControl,true);
document.addEventListener("visibilitychange",stopWhenHidden);
window.addEventListener("pagehide",stopAvatar);
