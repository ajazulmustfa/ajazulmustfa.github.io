import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { applicationTarget, autofillApplication } from "../extension/id7m-autofill/fill.js";

const url = "https://jobs.ashbyhq.com/example/12345678-abcd-1234-9876-123456789abc/application";
const profile = {firstName:"Test",lastName:"Applicant",email:"test@example.invalid",phone:"+1 555 0100",years:"2.6"};

class Input {
  constructor(label, type="text", value="") {
    this.labels = [{textContent:label}];
    this.type = type;
    this._value = value;
    this.isConnected = true;
    this.validity = {valid:true};
    this.events = [];
  }
  get value() { return this._value; }
  set value(value) { this._value = value; }
  getAttribute() { return null; }
  closest() { return this.hidden ? {} : null; }
  getClientRects() { return [1]; }
  dispatchEvent(event) { this.events.push(event.type); }
}
function setPage(...forms) {
  globalThis.window = {};
  window.top = window;
  globalThis.location = {href:url};
  globalThis.HTMLInputElement = Input;
  globalThis.getComputedStyle = function style() {return {visibility:"visible"};};
  globalThis.document = {querySelectorAll:function query(){return forms.map(function form(inputs){return {querySelectorAll:function fields(){return inputs;}};});}};
}

test("least privilege manifest and strict official ATS application URLs", async function boundary() {
  const manifest = JSON.parse(await readFile(new URL("../extension/id7m-autofill/manifest.json",import.meta.url),"utf8"));
  assert.equal(manifest.manifest_version,3);
  assert.deepEqual(manifest.permissions,["activeTab","scripting","storage"]);
  for (const field of ["host_permissions","content_scripts","background","externally_connectable"]) assert.equal(manifest[field],undefined);
  assert.equal(applicationTarget(url),"Ashby");
  assert.equal(applicationTarget("https://jobs.eu.lever.co/example/12345678-abcd-1234-9876-123456789abc/apply"),"Lever");
  assert.equal(applicationTarget("https://job-boards.greenhouse.io/example/jobs/123"),"Greenhouse");
  for (const value of [url+"/other",url.replace("https:","http:"),url.replace("ashbyhq.com","ashbyhq.com.evil.test"),url.replace("https://","https://fake@"),"https://jobs.lever.co/example","https://job-boards.greenhouse.io/example/jobs/abc"]) assert.equal(applicationTarget(value),"");
});

test("preview is read-only; fill writes only empty exact fields after review", function fillTest() {
  const first = new Input("First name *"), last = new Input("Last name","text","Already entered");
  const email = new Input("Email address","email"), phone = new Input("Phone number","tel");
  const legal = new Input("Are you authorized to work?"), years = new Input("Years of experience with Kubernetes","number");
  const total = new Input("Total professional experience (years)","number");
  const resume = new Input("Resume","file"), hidden = new Input("LinkedIn profile"); hidden.hidden=true;
  setPage([first,last,email,phone,legal,years,total,resume,hidden]);
  const result = autofillApplication(url,profile);
  assert.deepEqual(result.fields,["firstName","email","phone","years"]);
  assert.equal(result.files,1);
  assert.equal(first.value,"");
  assert.equal(email.events.length,0);
  const filled = autofillApplication(url,profile,result.fields);
  assert.equal(filled.filled,4);
  assert.equal(first.value,"Test");
  assert.deepEqual(first.events,["input","change"]);
  assert.equal(last.value,"Already entered");
  assert.equal(legal.value,"");
  assert.equal(years.value,"");
  assert.equal(total.value,"2.6");
  assert.equal(resume.value,"");
  assert.equal(hidden.value,"");
});

test("navigation, duplicate fields and changed preview fail safely", function safetyTest() {
  const first = new Input("Full name"), email = new Input("Email","email"), second = new Input("Email","email");
  setPage([first,email,second,new Input("Resume","file")]);
  const draft = autofillApplication(url,profile);
  assert.deepEqual(draft.fields,["fullName"]);
  assert.equal(autofillApplication(url,profile,["fullName","email"]).status,"review-again");
  assert.equal(first.value,"");
  assert.equal(autofillApplication(url+"?different",profile,draft.fields).status,"page-changed");
  assert.equal(first.value,"");
  setPage([first,email,new Input("Resume","file")],[new Input("Name"),new Input("Email"),new Input("CV","file")]);
  assert.equal(autofillApplication(url,profile).status,"ambiguous-form");
  assert.equal(first.value,"");
});

test("no recognizable form or hidden/invalid input gets submitted or filled", function noFormTest() {
  const name = new Input("Name"), email = new Input("Email","email"); email.hidden=true;
  setPage([name,email,new Input("Resume","file")]);
  assert.equal(autofillApplication(url,profile).status,"no-supported-form");
  assert.equal(name.value,"");
  email.hidden=false;
  name.validity.valid=false;
  setPage([name,email,new Input("Resume","file")]);
  const draft = autofillApplication(url,profile);
  assert.equal(autofillApplication(url,profile,draft.fields).filled,1);
  assert.equal(name.value,"");
  assert.equal(name.events.length,0);
});

test("contact or newsletter form is not mistaken for an application", function unrelatedForm() {
  const name = new Input("Name"), email = new Input("Email","email");
  setPage([name,email]);
  assert.equal(autofillApplication(url,profile).status,"no-supported-form");
  assert.equal(name.value,"");
});
