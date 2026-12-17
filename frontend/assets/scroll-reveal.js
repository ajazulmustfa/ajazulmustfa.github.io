// Progressive viewport reveals; content stays visible if animation is unavailable.
const reduced=matchMedia('(prefers-reduced-motion: reduce)');
if(!reduced.matches && 'IntersectionObserver' in window && Element.prototype.animate){
 const seen=new WeakSet();
 const observer=new IntersectionObserver(entries=>{for(const e of entries){if(!e.isIntersecting)continue;const el=e.target;observer.unobserve(el);if(reduced.matches)continue;
 const direction=el.matches('.about-copy,.contact-copy')?-1:el.matches('.timeline-card,.contact-form')?1:0;
 const delay=Math.min(Number(el.dataset.revealOrder||0)*85,340);
 el.animate([{opacity:0,translate:direction*38+'px '+(direction?0:32)+'px'},{opacity:1,translate:'0px 0px'}],{duration:720,delay,easing:'cubic-bezier(.2,.75,.25,1)',fill:'backwards'});
 }},{threshold:0.08});
 const selector='.hero-copy > *, .metrics > div, .section > h2, .section > header, .section > .filter, .project-grid > *, .about-copy, .timeline-card, .stack-grid > *, .service-grid > *, .contact-copy, .contact-form, .footer';
 function scan(){document.querySelectorAll(selector).forEach(el=>{if(seen.has(el))return;seen.add(el);el.dataset.revealOrder=String(Array.from(el.parentElement.children).indexOf(el)%5);observer.observe(el);});}
 const root=document.getElementById('root');
 let queued=false;
 function schedule(){if(queued)return;queued=true;requestAnimationFrame(()=>{queued=false;scan();});}
 function init(){scan();new MutationObserver(records=>{if(records.some(r=>Array.from(r.addedNodes).some(n=>n.nodeType===1)))schedule();}).observe(root,{childList:true,subtree:true});}
 // Prioritize the first 3D frame; do not animate already-visible content during startup.
 let started=false;
 function begin(){if(started)return;started=true;document.querySelectorAll(selector).forEach(el=>{const r=el.getBoundingClientRect();if(r.top<innerHeight&&r.bottom>0)seen.add(el);});init();}
 if(window.portfolioCatReady)begin();else{window.addEventListener('portfolio-cat-ready',begin,{once:true});setTimeout(begin,4500);}
}
