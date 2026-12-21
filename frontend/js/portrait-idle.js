// Pre-generated silent idle clip, not a live speech-driven render.
const reduced=matchMedia("(prefers-reduced-motion: reduce)");
function setupIdle(id, required, foreground){
  const video=document.getElementById(id);
  const containers=required.map(function select(name){return document.getElementById(name);});
  const playing=document.getElementById(foreground);
  let failed=false;
  function allowed(){return !failed&&!reduced.matches&&!document.hidden&&containers.every(function visible(node){return !node.hidden;})&&(!playing||playing.hidden);}
  async function sync(){
    if(!allowed()){video.pause();video.hidden=true;return;}
    try{
      await video.play();
      if(allowed())video.hidden=false;
      else {video.pause();video.hidden=true;}
    }catch{video.hidden=true;}
  }
  function error(){failed=true;video.hidden=true;video.pause();}
  video.addEventListener("error",error);
  const observer=new MutationObserver(sync);
  for(const node of containers)observer.observe(node,{attributes:true,attributeFilter:["hidden"]});
  if(playing)observer.observe(playing,{attributes:true,attributeFilter:["hidden"]});
  document.addEventListener("visibilitychange",sync);
  reduced.addEventListener("change",sync);
  sync();
}
setupIdle("login-idle",["login-panel"],null);
setupIdle("agent-idle",["dashboard","agent-view"],"portrait-video");
