const {chromium} = require("playwright");
const assert = require("node:assert/strict");

async function run() {
  const {autofillApplication} = await import("../extension/id7m-autofill/fill.js");
  const browser = await chromium.launch(process.env.CHROMIUM_EXECUTABLE ? {executablePath:process.env.CHROMIUM_EXECUTABLE} : {});
  try {
    const page = await browser.newPage();
    const url = "https://jobs.lever.co/example/12345678-abcd-1234-9876-123456789abc/apply";
    await page.route("**/*",async function fixture(route) {
      if (route.request().url() !== url) return route.abort();
      return route.fulfill({contentType:"text/html",body:`<!doctype html><form>
        <label>First name <input id="first"></label><label>Last name <input id="last"></label>
        <label>Email address <input id="email" type="email"></label>
        <label>Phone number <input id="phone" type="tel" value="existing"></label>
        <label>Work authorization <input id="legal"></label>
        <label>Total professional experience (years) <input id="years" type="number" step="0.1"></label>
        <label>Resume <input id="resume" type="file"></label>
        <button type="submit">Submit</button></form>`});
    });
    await page.goto(url);
    await page.addScriptTag({content:"window.fixtureFill = "+autofillApplication.toString()+";"});
    await page.evaluate(function monitorSubmit(){
      window.submitted = 0;
      document.querySelector("form").addEventListener("submit",function stop(event){event.preventDefault();window.submitted++;});
    });
    const profile = {firstName:"Test",lastName:"Applicant",email:"test@example.invalid",phone:"+1 555 0100",years:"2.6"};
    const preview = await page.evaluate(function previewFields(args){return window.fixtureFill(args.url,args.profile);},{url,profile});
    assert.deepEqual(preview.fields,["firstName","lastName","email","years"]);
    assert.equal(await page.locator("#first").inputValue(),"");
    const result = await page.evaluate(function applyFields(args){return window.fixtureFill(args.url,args.profile,args.keys);},{url,profile,keys:preview.fields});
    assert.equal(result.filled,4);
    assert.equal(await page.locator("#first").inputValue(),"Test");
    assert.equal(await page.locator("#email").inputValue(),"test@example.invalid");
    assert.equal(await page.locator("#phone").inputValue(),"existing");
    assert.equal(await page.locator("#legal").inputValue(),"");
    assert.equal(await page.locator("#resume").inputValue(),"");
    assert.equal(await page.evaluate(function submitted(){return window.submitted;}),0);
    console.log("Autofill browser fixture passed (no employer network or submission).");
  } finally { await browser.close(); }
}
run().catch(function fail(error){console.error(error);process.exitCode=1;});
