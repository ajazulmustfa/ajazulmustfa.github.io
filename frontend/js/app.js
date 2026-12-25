import { get, getProjects, getProject, sendContact, hasLiveAPI } from "./api.js";
import { animateRole, revealOnScroll } from "./animations.js";

function byId(id) {
  return document.getElementById(id);
}

function setText(id, value) {
  byId(id).textContent = value;
}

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
  for (const element of document.querySelectorAll("[data-name]")) {
    element.textContent = profile.name;
  }
  setText("first-name", profile.firstName);
  setText("last-name", profile.lastName);
  setText("availability", profile.availability);
  setText("location", profile.location);
  setText("role-label", profile.role);
  setText("profile-description", profile.description);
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

  byId("copy-email").addEventListener("click", copyEmail.bind(null, profile.email));
}

async function copyEmail(email) {
  try {
    await navigator.clipboard.writeText(email);
    setText("copy-email", "Copied email");
    setTimeout(resetCopyLabel, 2000);
  } catch {
    setStatus("contact-status", "Please copy the email address directly.", true);
  }
}

function resetCopyLabel() {
  setText("copy-email", "Copy email address");
}

function renderExperience(experience) {
  fillList(byId("about-text"), experience.about, "p");
  setText("experience-period", experience.period);
  setText("experience-role", experience.role);
  setText("company", experience.company);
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
    card.querySelector("button").addEventListener("click", discussExpertise.bind(null, service.title));
    grid.append(card);
  }
}

function discussExpertise(title) {
  byId("contact-type").value = title;
  byId("contact").scrollIntoView();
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
    button.addEventListener("click", showProject.bind(null, project.id, button));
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
    button.addEventListener("click", filterProjects.bind(null, category.id));
    filters.append(button);
  }
}

async function filterProjects(category) {
  const buttons = byId("project-filters").querySelectorAll("button");
  setFilterButtonsDisabled(buttons, true);

  setStatus("project-status", "Loading projects…");
  try {
    // The API returns the filtered projects, not the browser.
    const result = await getProjects(category);
    renderProjects(result.items);

    for (const button of buttons) {
      const active = button.dataset.category === category;
      button.classList.toggle("active", active);
      button.setAttribute("aria-pressed", String(active));
    }
    setStatus("project-status", result.items.length ? "" : "No projects in this category.");
  } catch (error) {
    setStatus("project-status", error.message, true);
  } finally {
    setFilterButtonsDisabled(buttons, false);
  }
}

function setFilterButtonsDisabled(buttons, disabled) {
  for (const button of buttons) {
    button.disabled = disabled;
  }
}

async function showProject(id, button) {
  button.disabled = true;
  try {
    const project = await getProject(id);
    byId("case-image").src = "./" + project.image;
    setText("case-category", project.type);
    setText("case-metric", project.metric);
    setText("case-metric-label", project.metricLabel);
    setText("case-study-title", project.title);
    setText("case-description", project.description);
    setText("case-note", project.note);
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
  setText("contact-note", hasLiveAPI
    ? "Send your inquiry directly from this website."
    : "The contact API is not connected yet. Please email me directly.");

  byId("contact-jd").disabled = !hasLiveAPI;
  byId("contact-jd").addEventListener("change", updateAttachmentControl);
  byId("clear-contact-jd").addEventListener("click", clearContactAttachment);
  form.addEventListener("submit", submitContact);
}

function updateAttachmentControl() {
  byId("clear-contact-jd").hidden = !byId("contact-jd").files.length;
}

function clearContactAttachment() {
  byId("contact-jd").value = "";
  updateAttachmentControl();
}

async function submitContact(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const submit = byId("send-message");
  if (submit.disabled) return;

  submit.disabled = true;
  setStatus("contact-status", "Sending message…");
  try {
    const fields = new FormData(form);
    const attachment = fields.get("jd");
    fields.delete("jd");
    const data = Object.fromEntries(fields);
    const result = await sendContact(data, attachment?.name ? attachment : undefined);
    if (result.status !== "sent") throw new Error("Message delivery was not confirmed.");
    setStatus("contact-status", "Message sent successfully. Thank you!");
    form.reset();
    updateAttachmentControl();
  } catch (error) {
    setStatus("contact-status", error.message, true);
  } finally {
    submit.disabled = false;
  }
}

function setMenuOpen(open) {
  const nav = byId("navigation");
  const toggle = byId("menu-toggle");
  nav.classList.toggle("open", open);
  toggle.setAttribute("aria-expanded", String(open));
  toggle.textContent = open ? "×" : "☰";
}

function toggleMenu() {
  setMenuOpen(!byId("navigation").classList.contains("open"));
}

function closeMenu() {
  setMenuOpen(false);
}

function closeProjectDialog() {
  byId("project-dialog").close();
}

function closeDialogOnBackdrop(event) {
  if (event.target === event.currentTarget) closeProjectDialog();
}

function unlockPageScroll() {
  document.body.classList.remove("dialog-open");
}

function setupNavigation() {
  byId("menu-toggle").addEventListener("click", toggleMenu);
  for (const link of byId("navigation").querySelectorAll("a")) {
    link.addEventListener("click", closeMenu);
  }

  const dialog = byId("project-dialog");
  byId("close-dialog").addEventListener("click", closeProjectDialog);
  dialog.addEventListener("click", closeDialogOnBackdrop);
  dialog.addEventListener("close", unlockPageScroll);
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

setText("year", new Date().getFullYear());
setupNavigation();
loadPortfolio();
