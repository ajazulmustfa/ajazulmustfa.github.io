// Evidence is employer-published ATS material, not a feed of active jobs.
// Review date records research, not an API verification or posting date.
export const catalogReviewedOn = "2026-12-21";
export const catalogRegions = Object.freeze(["India", "Europe", "Middle East", "Global remote"]);

export const targetCatalog = Object.freeze([
  { company: "AiPrise", provider: "ashby", slug: "aiprise", region: "India",
    evidence: "https://jobs.ashbyhq.com/aiprise/02112df8-70fa-4133-a860-151b5f585ed9/",
    note: "Bangalore engineer II; 2–4 years, Go accepted among backend languages." },
  { company: "Extreme Networks", provider: "lever", slug: "extremenetworks", region: "India",
    evidence: "https://jobs.lever.co/extremenetworks/31c2e5ec-febe-4123-a96b-b2013f0f51ea",
    note: "Bangalore full-stack role; around 3 years and Go APIs, also requires Flutter." },
  { company: "Kong", provider: "ashby", slug: "kong", region: "India",
    evidence: "https://jobs.ashbyhq.com/kong/1ad3f9b8-9d2b-46e6-9891-7109b3bb4b0e",
    note: "Bangalore engineer II for managed gateways; Go platform employer. Check exact experience." },
  { company: "Parspec", provider: "ashby", slug: "parspec", region: "India",
    evidence: "https://jobs.ashbyhq.com/parspec/55ae4708-5bca-4b9f-b3d4-c9f75ca288d5/",
    note: "Bangalore backend engineer II; 3+ years, Go or other backend language." },
  { company: "Zadara", provider: "lever", slug: "Zadara", region: "India",
    evidence: "https://jobs.lever.co/Zadara/7a6cf1b7-4d81-48e0-a661-bf07543966fe",
    note: "Bangalore software engineer; 3+ years, Go or C/C++." },
  { company: "Coder", provider: "ashby", slug: "coder", region: "Europe",
    evidence: "https://jobs.ashbyhq.com/coder/8d76dce2-97f7-413e-a93e-9e3f0ba8d259/",
    note: "Backend engineer; 2+ years and production Go. Check eligible remote countries." },
  { company: "Sensor Tower", provider: "ashby", slug: "sensor-tower", region: "Europe",
    evidence: "https://jobs.ashbyhq.com/sensor-tower/6fad3f64-ffc7-4a2a-8f8c-8d01070ab69e/",
    note: "Warsaw Go backend engineering target; early-career focus, exact years vary." },
  { company: "Sezzle", provider: "greenhouse", slug: "sezzle", region: "Middle East",
    evidence: "https://job-boards.greenhouse.io/sezzle/jobs/6275706003",
    note: "Türkiye junior engineering; 0–3 years, Go backend stack. Check local work authorization." },
  { company: "DoiT", provider: "greenhouse", slug: "doitintl", region: "Middle East",
    evidence: "https://job-boards.greenhouse.io/doitintl/jobs/7832904003",
    note: "Tel Aviv Go engineering example; 3+ years, onsite and Hebrew/English required for that role." },
  { company: "Canonical", provider: "greenhouse", slug: "canonical", region: "Global remote",
    evidence: "https://job-boards.greenhouse.io/canonical/jobs/5146709",
    note: "Worldwide Go software engineering across seniority levels; individual role requirements vary." },
].map(Object.freeze));

const hosts = Object.freeze({
  ashby: "jobs.ashbyhq.com",
  greenhouse: "job-boards.greenhouse.io",
  lever: "jobs.lever.co",
  "lever-eu": "jobs.eu.lever.co",
});

export function catalogBoardURL(target) {
  const host = Object.hasOwn(hosts, target.provider) ? hosts[target.provider] : "";
  if (!host || !/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$/.test(target.slug)) return "";
  return "https://" + host + "/" + encodeURIComponent(target.slug);
}

export function catalogSourceKey(source) {
  return (source.provider + "/" + source.slug).toLowerCase();
}

export function catalogTargets(region = "", query = "", sources = []) {
  const active = new Set(sources.map(catalogSourceKey));
  const term = query.trim().toLowerCase();
  return targetCatalog.filter(function matchesTarget(target) {
    return (!region || target.region === region) &&
      (!term || (target.company + " " + target.note + " " + target.provider).toLowerCase().includes(term));
  }).map(function markConfigured(target) {
    return { ...target, configured: active.has(catalogSourceKey(target)) };
  });
}
