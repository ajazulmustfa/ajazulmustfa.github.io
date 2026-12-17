// Progressive viewport reveals; content stays visible if animation is unavailable.
const reduced=matchMedia('(prefers-reduced-motion: reduce)');
if(!reduced.matches && 'IntersectionObserver' in window && Element.prototype.animate){
 const seen=new WeakSet();
 const observer=new IntersectionObserver(entries=>{for(const e of entries){if(!e.isIntersecting)continue;const el=e.target;observer.unobserve(el);if(reduced.matches)continue;
 const direction=el.matches('.about-copy,.contact-copy')?-1:el.matches('.timeline-card,.contact-form')?1:0;
 const delay=Math.min(Number(el.dataset.revealOrder||0)*85,340);
 el.animate([{opacity:0,translate:direction*38+'px '+(direction?0:32)+'px',filter:'blur(3px)'},{opacity:1,translate:'0px 0px',filter:'blur(0px)'}],{duration:720,delay,easing:'cubic-bezier(.2,.75,.25,1)',fill:'backwards'});
 if(el.parentElement?.matches('.metrics')){const n=el.querySelector('strong');const m=n?.textContent.match(/^(~?)(\\d+)([+%]?)$/);if(m&&m[2]!=='2024'){const end=Number(m[2]),start=performance.now();function tick(t){if(!n.isConnected)return;const p=reduced.matches?1:Math.min(1,(t-start)/850);n.textContent=m[1]+Math.round(end*(1-Math.pow(1-p,3)))+m[3];if(p<1)requestAnimationFrame(tick);}requestAnimationFrame(tick);}}
 }},{threshold:0.08});
 const selector='.hero-copy > *, .metrics > div, .section > h2, .section > header, .section > .filter, .project-grid > *, .about-copy, .timeline-card, .stack-grid > *, .service-grid > *, .contact-copy, .contact-form, .footer';
 function scan(){document.querySelectorAll(selector).forEach(el=>{if(seen.has(el))return;seen.add(el);el.dataset.revealOrder=String(Array.from(el.parentElement.children).indexOf(el)%5);observer.observe(el);});}
 const root=document.getElementById('root');scan();new MutationObserver(scan).observe(root,{childList:true,subtree:true});
}
