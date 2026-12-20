const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");

export function animateRole(element, roles) {
  if (!roles.length) return;

  element.textContent = roles[0];
  if (reducedMotion.matches) return;

  let roleIndex = 0;
  let length = roles[0].length;
  let deleting = true;

  function type() {
    if (reducedMotion.matches) {
      element.textContent = roles[0];
      return;
    }

    const role = roles[roleIndex];
    element.textContent = role.slice(0, length);

    if (deleting && length === 0) {
      roleIndex = (roleIndex + 1) % roles.length;
      deleting = false;
    } else if (!deleting && length === role.length) {
      deleting = true;
      setTimeout(type, 1600);
      return;
    } else {
      length += deleting ? -1 : 1;
    }
    setTimeout(type, deleting ? 44 : 78);
  }

  setTimeout(type, 1600);
}

export function revealOnScroll(elements) {
  if (reducedMotion.matches || !("IntersectionObserver" in window)) return;

  const observer = new IntersectionObserver(revealEntries, { threshold: 0.08 });

  for (const element of elements) {
    if (element.getBoundingClientRect().top >= window.innerHeight) observer.observe(element);
  }
}

function revealEntries(entries, observer) {
  for (const entry of entries) {
    if (!entry.isIntersecting) continue;
    observer.unobserve(entry.target);
    if (!reducedMotion.matches && entry.target.animate) {
      entry.target.animate(
        [{ opacity: 0, transform: "translateY(24px)" }, { opacity: 1, transform: "translateY(0)" }],
        { duration: 550, easing: "ease-out" },
      );
    }
  }
}
