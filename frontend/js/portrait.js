// Optional, explicit server rendering. Browser speech remains independent.
import { avatarStatus, renderAvatar } from "./agent-api.js";
import { stopVoice } from "./voice.js";
let tokenProvider=null, enabled=false, generation=0, request=null, mediaUrl=null;
function el(id){return document.getElementById(id);}
function status(message){el("avatar-render-status").textContent=message;}
function visible(){return !el("dashboard").hidden&&!el("agent-view").hidden&&!document.hidden;}
function controls(){
  el("portrait-test").disabled=!enabled||Boolean(request);
  el("portrait-reply").disabled=!enabled||Boolean(request);
  el("portrait-stop").hidden=!request&&!mediaUrl;
}
export function stopPortrait(){
  if(request){request.abort();request=null;}
  const video=el("portrait-video");
  video.pause();video.removeAttribute("src");video.hidden=true;
  el("avatar-fallback").hidden=false;
  if(mediaUrl){URL.revokeObjectURL(mediaUrl);mediaUrl=null;}
  controls();
  if(enabled)status("MuseTalk connected. Choose an animation.");
}
export function closePortrait(){
  generation++;enabled=false;tokenProvider=null;
  stopPortrait();status("Checking optional MuseTalk renderer…");
}
export async function openPortrait(provider){
  closePortrait();tokenProvider=provider;
  const version=generation;
  try{
    const data=await avatarStatus(provider);
    if(version!==generation)return;
    enabled=data.configured===true;
  }catch{if(version!==generation)return;enabled=false;}
  controls();
  status(enabled?"MuseTalk configured · renders a talking video on request.":"MuseTalk unavailable until the GPU renderer is configured. Browser voice still works.");
}
async function animate(text){
  if(!enabled||!tokenProvider||!visible()||!text)return;
  if(Array.from(text).length>1200){status("Reply too long for animation (maximum 1200 characters).");return;}
  stopPortrait();stopVoice();
  const controller=new AbortController();request=controller;
  controls();status("Rendering talking portrait… this may take time.");
  try{
    const blob=await renderAvatar(tokenProvider,text,el("voice-language").value,controller.signal);
    if(request!==controller||!visible())return;
    mediaUrl=URL.createObjectURL(blob);
    const video=el("portrait-video");
    video.src=mediaUrl;video.hidden=false;el("avatar-fallback").hidden=true;
    status("Talking clip ready. Press Play if playback does not start automatically.");
    try{await video.play();}catch{/* Explicit media controls remain available. */}
  }catch{
    if(request===controller)status("Animation failed or renderer unavailable. Browser voice remains available.");
  }finally{
    if(request===controller){request=null;controls();}
  }
}
function testAnimation(){
  animate(el("voice-language").value==="hi-IN"?"नमस्ते अजाज़ुल! मैं आई डी सेवन एम हूँ।":"Hello Ajazul, I am ID7M, your career assistant.");
}
function animateReply(){
  const replies=document.querySelectorAll('#chat-history [data-role="assistant"] p');
  if(!replies.length){status("No AI reply yet. Try Test animation.");return;}
  animate(replies[replies.length-1].textContent);
}
function stopOnHide(){if(document.hidden)stopPortrait();}
function endClip(){stopPortrait();}
el("portrait-test").addEventListener("click",testAnimation);
el("portrait-reply").addEventListener("click",animateReply);
el("portrait-stop").addEventListener("click",stopPortrait);
el("portrait-video").addEventListener("ended",endClip);
for(const id of ["voice-test","voice-read","voice-mic"])el(id).addEventListener("click",stopPortrait,true);
document.addEventListener("visibilitychange",stopOnHide);
window.addEventListener("pagehide",stopPortrait);
function silencePortraitForBrowserVoice(){
  const current=el("voice-console").dataset.voiceState;
  if((request||mediaUrl)&&(current==="speaking"||current==="listening"))stopPortrait();
}
new MutationObserver(silencePortraitForBrowserVoice).observe(el("voice-console"),{attributes:true,attributeFilter:["data-voice-state"]});
