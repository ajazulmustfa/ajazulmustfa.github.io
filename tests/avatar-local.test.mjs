import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

test("local avatar uses explicit consent and clears private state", async function testLocalAvatar() {
  const els=new Map();
  function el(id) {
    if (!els.has(id)) els.set(id,{hidden:false,checked:false,value:"",disabled:false,textContent:"",
      events:{},addEventListener(name,cb){this.events[name]=cb;},pause(){},load(){},removeAttribute(name){delete this[name];},
      async play(){this.played=true;}});
    return els.get(id);
  }
  globalThis.document={hidden:false,getElementById:el,querySelectorAll(){return [{textContent:"A real reply"}];},addEventListener(){}};
  globalThis.window={addEventListener(){}};
  globalThis.stopVoiceForTest=function stopVoiceForTest(){};
  const originalFetch=globalThis.fetch;
  let request;
  globalThis.fetch=async function mockFetch(url,options){
    request={url,options};
    return new Response(new Uint8Array([1,2,3]),{headers:{"Content-Type":"video/mp4","Content-Length":"3"}});
  };
  try {
    let source=await readFile(new URL("../frontend/js/avatar-local.js",import.meta.url),"utf8");
    source=source.replace('import { stopVoice } from "./voice.js";','const stopVoice = globalThis.stopVoiceForTest;');
    const api=await import("data:text/javascript;base64,"+Buffer.from(source).toString("base64"));
    el("avatar-reply").events.click();
    assert.equal(request,undefined);
    el("avatar-token").value="a".repeat(43);
    el("voice-language").value="hi-IN";
    assert.equal(api.renderNewAvatarReply([{role:"assistant",content:"New answer"}]),false);
    el("avatar-auto").checked=true;
    assert.equal(api.renderNewAvatarReply([{role:"assistant",content:"New answer"}]),true);
    await new Promise(function settle(resolve){setTimeout(resolve,20);});
    assert.equal(request.url,"http://127.0.0.1:8766/render");
    assert.equal(request.options.credentials,"omit");
    assert.equal(request.options.headers.Authorization,"Bearer "+"a".repeat(43));
    assert.deepEqual(JSON.parse(request.options.body),{text:"New answer",language:"hi-IN"});
    assert.equal(el("avatar-video").hidden,false);
    assert.equal(el("avatar-video").played,true);
    api.resetAvatar();
    assert.equal(el("avatar-token").value,"");
    assert.equal(el("avatar-auto").checked,false);
    assert.equal(el("avatar-video").hidden,true);
    assert.equal(el("avatar-video").src,undefined);
  } finally {
    globalThis.fetch=originalFetch;
    delete globalThis.document; delete globalThis.window; delete globalThis.stopVoiceForTest;
  }
});
