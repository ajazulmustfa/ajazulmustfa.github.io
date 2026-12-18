import { get, getProjects, getProject, sendContact, hasLiveAPI } from "./api.js";
import { animateRole, revealOnScroll } from "./animations.js";

const byId = id => document.getElementById(id);
const text = (id, value) => { byId(id).textContent = value; };

function template(id) {
  return byId(id).content.firstElementChild.cloneNode(true);
}

function fillList(container, values, tagName) {
  container.replaceChildren();
  for (const value of values) {
    const element = document.createElement(tagName);
    element.textContent = value;
    container.append(element);
  }
}

function setStatus(id, message, error = false) {
  const element = byId(id);
  element.textContent = message;
  element.hidden = !message;
  element.classList.toggle("error", error);
}

function renderProfile(profile) {
  document.querySelectorAll("[data-name]").forEach(element => {
    element.textContent = profile.name;
  });
  text("first-name", profile.firstName);
  text("last-name", profile.lastName);
  text("availability", profile.availability);
  text("location", profile.location);
  text("role-label", profile.role);
  text("profile-description", profile.description);
  animateRole(byId("role-text"), profile.roles);

  const metrics = byId("metrics");
  for (const highlight of profile.highlights) {
    const item = template("metric-template");
    item.querySelector("strong").textContent = highlight.value;
    item.querySelector("span").textContent = highlight.label;
    metrics.append(item);
  }

  const email = byId("email-link");
  email.href = "mailto:" + profile.email;
  email.textContent = profile.email;
  const resume = byId("resume-link");
  resume.href = "./" + profile.resume;
  resume.hidden = false;

  byId("copy-email").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(profile.email);
      text("copy-email", "Copied email");
      setTimeout(() => text("copy-email", "Copy email address"), 2000);
    } catch {
      setStatus("contact-status", "Please copy the email address directly.", true);
    }
  });
}

function renderExperience(experience) {
  fillList(byId("about-text"), experience.about, "p");
  text("experience-period", experience.period);
  text("experience-role", experience.role);
  text("company", experience.company);
  fillList(byId("responsibilities"), experience.responsibilities, "li");
}

function renderSkills(skills) {
  const grid = byId("skill-grid");
  for (const skill of skills) {
    const card = template("skill-template");
    card.querySelector(".stack-symbol").textContent = skill.symbol;
    card.querySelector("strong").textContent = skill.name;
    card.querySelector("small").textContent = skill.category;
    grid.append(card);
  }
}

function renderExpertise(expertise) {
  const icons = { code: "</>", api: "↔", db: "▤", cloud: "☁", shield: "✓", git: "⑂" };
  const grid = byId("expertise-grid");

  for (const service of expertise) {
    const card = template("expertise-template");
    card.querySelector(".service-icon").textContent = icons[service.icon] || "•";
    card.querySelector("h3").textContent = service.title;
    card.querySelector("p").textContent = service.description;
    card.querySelector("button").addEventListener("click", () => {
      byId("contact-type").value = service.title;
      byId("contact").scrollIntoView();
    });
    grid.append(card);
  }
}

function renderSocialLinks(links) {
  for (const item of links) {
    const link = document.createElement("a");
    link.href = item.url;
    link.textContent = item.name + " profile";
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    byId("social-links").append(link);
  }
}

function renderProjects(projects) {
  const grid = byId("project-grid");
  grid.replaceChildren();

  for (const project of projects) {
    const card = template("project-template");
    card.querySelector("img").src = "./" + project.image;
    card.querySelector(".project-category").textContent = project.type;
    card.querySelector("h3").textContent = project.title;
    card.querySelector(".project-description").textContent = project.description;
    fillList(card.querySelector(".tags"), project.tags, "span");

    const button = card.querySelector("button");
    button.addEventListener("click", () => showProject(project.id, button));
    grid.append(card);
  }
  revealOnScroll(grid.children);
}

function renderFilters(categories) {
  const filters = byId("project-filters");
  for (const category of categories) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = category.label;
    button.dataset.category = category.id;
    button.setAttribute("aria-pressed", String(category.id === "all"));
    button.classList.toggle("active", category.id === "all");
    button.addEventListener("click", () => filterProjects(category.id));
    filters.append(button);
  }
}

async function filterProjects(category) {
  const buttons = byId("project-filters").querySelectorAll("button");
  buttons.forEach(button => { button.disabled = true; });

  setStatus("project-status", "Loading projects…");
  try {
    // The API returns the filtered projects, not the browser.
    const result = await getProjects(category);
    renderProjects(result.items);

    buttons.forEach(button => {
      const active = button.dataset.category === category;
      button.classList.toggle("active", active);
      button.setAttribute("aria-pressed", String(active));
    });
    setStatus("project-status", result.items.length ? "" : "No projects in this category.");
  } catch (error) {
    setStatus("project-status", error.message, true);
  } finally {
    buttons.forEach(button => { button.disabled = false; });
  }
}

async function showProject(id, button) {
  button.disabled = true;
  try {
    const project = await getProject(id);
    byId("case-image").src = "./" + project.image;
    text("case-category", project.type);
    text("case-metric", project.metric);
    text("case-metric-label", project.metricLabel);
    text("case-study-title", project.title);
    text("case-description", project.description);
    text("case-note", project.note);
    fillList(byId("case-details"), project.details, "li");
    fillList(byId("case-tags"), project.tags, "span");
    byId("project-dialog").showModal();
    document.body.classList.add("dialog-open");
  } catch (error) {
    setStatus("project-status", error.message, true);
  } finally {
    button.disabled = false;
  }
}

function setupContact(types) {
  const form = byId("contact-form");
  for (const type of types) {
    byId("contact-type").add(new Option(type, type));
  }

  const submit = byId("send-message");
  submit.disabled = !hasLiveAPI;
  text("contact-note", hasLiveAPI
    ? "Send your inquiry directly from this website."
    : "The contact API is not connected yet. Please email me directly.");

  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (submit.disabled) return;

    submit.disabled = true;
    setStatus("contact-status", "Sending message…");
    try {
      const data = Object.fromEntries(new FormData(form));
      const result = await sendContact(data);
      if (result.status !== "sent") throw new Error("Message delivery was not confirmed.");
      setStatus("contact-status", "Message sent successfully. Thank you!");
      form.reset();
    } catch (error) {
      setStatus("contact-status", error.message, true);
    } finally {
      submit.disabled = false;
    }
  });
}

function setupNavigation() {
  const toggle = byId("menu-toggle");
  const nav = byId("navigation");

  function setOpen(open) {
    nav.classList.toggle("open", open);
    toggle.setAttribute("aria-expanded", String(open));
    toggle.textContent = open ? "×" : "☰";
  }

  toggle.addEventListener("click", () => setOpen(!nav.classList.contains("open")));
  nav.querySelectorAll("a").forEach(link => link.addEventListener("click", () => setOpen(false)));

  const dialog = byId("project-dialog");
  byId("close-dialog").addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", event => {
    if (event.target === dialog) dialog.close();
  });
  dialog.addEventListener("close", () => document.body.classList.remove("dialog-open"));
}

async function loadPortfolio() {
  try {
    const [profile, experience, skills, links, expertise, types, projects] = await Promise.all([
      get("profile"),
      get("experience"),
      get("skills"),
      get("social-links"),
      get("expertise"),
      get("contact-types"),
      getProjects(),
    ]);

    renderProfile(profile);
    renderExperience(experience);
    renderSkills(skills);
    renderSocialLinks(links);
    renderExpertise(expertise);
    setupContact(types);
    renderFilters(projects.categories);
    renderProjects(projects.items);
    byId("load-status").hidden = true;
    revealOnScroll(document.querySelectorAll(".about-copy, .timeline-card, .stack-item, .service-card, .contact-copy, .contact-form"));
  } catch (error) {
    setStatus("load-status", "Portfolio could not load. Please refresh or try again later.", true);
    console.error(error);
  }
}

text("year", new Date().getFullYear());
setupNavigation();
loadPortfolio();
