import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

test("voice dictation, confirmed navigation, playback and cleanup", async function testVoice() {
  const elements = new Map();
  function getElement(id) {
    if (!elements.has(id)) {
      elements.set(id, {
        id, hidden:false, disabled:false, checked:false, value:"", textContent:"", dataset:{}, maxLength:2500,
        actions:{}, addEventListener(name,handler){this.actions[name]=handler;},
        setAttribute(name,value){this[name]=value;}, focus(){this.focused=true;},
        click(){this.clicked=true; this.actions.click?.();}
      });
    }
    return elements.get(id);
  }
  let recognition, spoken;
  class Recognition {
    start(){recognition=this;this.onstart();}
    abort(){this.aborted=true;this.onend();}
  }
  class Utterance { constructor(text){this.text=text;} }
  const document = {
    hidden:false, getElementById:getElement, addEventListener(){},
    querySelectorAll(){return [{textContent:"Latest assistant response"}];}
  };
  const window = {
    SpeechRecognition:Recognition, SpeechSynthesisUtterance:Utterance,
    speechSynthesis:{getVoices(){return [];},speak(item){spoken=item;item.onstart();},cancel(){spoken=null;}},
    addEventListener(){}
  };
  globalThis.window=window; globalThis.document=document;
  globalThis.SpeechSynthesisUtterance=Utterance;
  try {
    const code=await readFile(new URL("../frontend/js/voice.js",import.meta.url),"utf8");
    const voice=await import("data:text/javascript;base64,"+Buffer.from(code).toString("base64"));
    const e=getElement;
    e("voice-mic").click();
    assert.equal(recognition.lang,"hi-IN");
    assert.equal(e("voice-console").dataset.voiceState,"listening");
    const result=[{transcript:"open saved jobs"}]; result.isFinal=true;
    recognition.onresult({resultIndex:0,results:[result]});
    recognition.onend();
    assert.equal(e("voice-transcript").value,"open saved jobs");
    assert.ok(!e("nav-saved").clicked);
    e("voice-use").click();
    assert.ok(e("nav-saved").clicked);
    e("voice-transcript").value="Find Go opportunities";
    e("voice-use").click();
    assert.equal(e("agent-prompt").value,"Find Go opportunities");
    assert.equal(e("agent-prompt").focused,true);
    e("voice-test").click();
    assert.equal(spoken.lang,"hi-IN");
    assert.equal(e("voice-console").dataset.voiceState,"speaking");
    e("voice-read").click();
    assert.equal(spoken,null);
    e("voice-auto").checked=true;
    voice.speakNewReply([{role:"assistant",content:"Real provider reply"}]);
    assert.equal(spoken.text,"Real provider reply");
    voice.resetVoice();
    assert.equal(spoken,null);
    assert.equal(e("voice-auto").checked,false);
    e("voice-mic").click();
    voice.resetVoice();
    assert.equal(recognition.aborted,true);
    recognition.onresult({resultIndex:0,results:[result]});
    assert.equal(e("voice-transcript").value,"");
    e("voice-mic").click();
    recognition.onerror({error:"not-allowed"});
    assert.match(e("voice-status").textContent,/denied/);
    assert.equal(e("voice-console").dataset.voiceState,"idle");
  } finally {
    delete globalThis.document; delete globalThis.window; delete globalThis.SpeechSynthesisUtterance;
  }
});


test("optional avatar renderer uses authenticated API and validates MP4 response",async function testAvatarAPI(){
  const savedWindow=globalThis.window,savedFetch=globalThis.fetch;
  const calls=[];
  globalThis.window={PORTFOLIO_API_BASE:"https://api.example.test/api/v1"};
  globalThis.fetch=async function mock(url,options){
    calls.push({url,options});
    if(url.endsWith("/status"))return new Response(JSON.stringify({configured:false}),{headers:{"Content-Type":"application/json"}});
    return new Response(new Uint8Array([0,0,0,12,102,116,121,112,105,115,111,109]),{headers:{"Content-Type":"video/mp4"}});
  };
  try {
    const api=await import("../frontend/js/agent-api.js?portrait-test");
    assert.deepEqual(await api.avatarStatus(function token(){return "test-token";}),{configured:false});
    const blob=await api.renderAvatar(function token(){return "test-token";},"Hello","en-IN",new AbortController().signal);
    assert.equal(blob.type,"video/mp4");
    assert.equal(calls[1].options.headers.Authorization,"Bearer test-token");
    assert.equal(calls[1].options.cache,"no-store");
    assert.deepEqual(JSON.parse(calls[1].options.body),{text:"Hello",language:"en-IN"});
  }finally{globalThis.window=savedWindow;globalThis.fetch=savedFetch;}
});
