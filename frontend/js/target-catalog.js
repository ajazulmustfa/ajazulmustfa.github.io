// Employer-published ATS evidence, reviewed 2026-12-21. These are board
// candidates, not claims of active vacancies or API reachability.
export const targetCatalog = Object.freeze([
  { company: "AiPrise", provider: "ashby", slug: "aiprise", region: "India", evidence: "https://jobs.ashbyhq.com/aiprise/02112df8-70fa-4133-a860-151b5f585ed9/" },
  { company: "Kong", provider: "ashby", slug: "kong", region: "India", evidence: "https://jobs.ashbyhq.com/kong/1ad3f9b8-9d2b-46e6-9891-7109b3bb4b0e" },
  { company: "Parspec", provider: "ashby", slug: "parspec", region: "India", evidence: "https://jobs.ashbyhq.com/parspec/55ae4708-5bca-4b9f-b3d4-c9f75ca288d5/" },
  { company: "Coder", provider: "ashby", slug: "coder", region: "Europe", evidence: "https://jobs.ashbyhq.com/coder/8d76dce2-97f7-413e-a93e-9e3f0ba8d259/" },
  { company: "Sensor Tower", provider: "ashby", slug: "sensor-tower", region: "Europe", evidence: "https://jobs.ashbyhq.com/sensor-tower/6fad3f64-ffc7-4a2a-8f8c-8d01070ab69e/" },
  { company: "Sezzle", provider: "greenhouse", slug: "sezzle", region: "Middle East", evidence: "https://job-boards.greenhouse.io/sezzle" },
  { company: "DoiT", provider: "greenhouse", slug: "doitintl", region: "Middle East", evidence: "https://job-boards.greenhouse.io/doitintl" },
  { company: "Canonical", provider: "greenhouse", slug: "canonical", region: "Global remote", evidence: "https://job-boards.greenhouse.io/canonical/jobs/5146709" },
].map(Object.freeze));

export function sourceKey(source) {
  return (source.provider + "/" + source.slug).toLowerCase();
}

export function missingTargets(sources) {
  const active = new Set(sources.map(sourceKey));
  return targetCatalog.filter(function missing(target) { return !active.has(sourceKey(target)); });
}
