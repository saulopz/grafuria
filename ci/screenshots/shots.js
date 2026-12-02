// Takes the six screenshots of the tutorial in one language, from a
// Grafuria already running. Usually called by run.sh:
//
//     node shots.js LANG PORT OUTDIR
//
// LANG is en or pt. Chrome is $CHROME (run.sh finds it).
const puppeteer = require("puppeteer-core");

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const [lang, port, out] = process.argv.slice(2);
const names = lang === "pt" ? { roof: "telhado", house: "casa" } : { roof: "roof", house: "house" };

(async () => {
  const browser = await puppeteer.launch({
    executablePath: process.env.CHROME,
    args: ["--no-sandbox"],
    defaultViewport: { width: 1200, height: 760 },
  });
  const page = await browser.newPage();
  page.on("pageerror", (e) => console.log("page error:", e.message));

  const open = async (query) => {
    await page.goto(`http://127.0.0.1:${port}/?lang=${lang}&${query}`);
    await sleep(900);
  };
  const speed = (value) => page.$eval("#speed", (e, v) => {
    e.value = v;
    e.dispatchEvent(new Event("input"));
    e.dispatchEvent(new Event("change"));
  }, value);
  const finished = async () => {
    for (let i = 0; i < 120; i++) {
      await sleep(250);
      if (!(await page.$eval("#summary", (e) => e.hidden))) return;
    }
  };
  const solved = async () => (await page.$eval("#status", (e) => e.textContent)).startsWith("✓");
  const shot = (name) => page.screenshot({ path: `${out}/${name}.png` });
  const send = (cmd) => page.evaluate((c) => ws.send(JSON.stringify(c)), cmd);

  // 1. The screen, with the dodecahedron.
  await open("graph=dodecahedron.json&algorithm=nemertea");
  await speed(10);
  await sleep(200);
  await shot("screen");

  // 2. Nemertea running slowly on Hoffman-Singleton.
  await open("graph=hoffman-singleton.json&algorithm=nemertea");
  await speed(3);
  await page.click("#play");
  await sleep(2600);
  await shot("running");
  await page.click("#stop");
  await sleep(400);

  // 3. The conquered area, hatched, in the middle of a run: the shot is
  // taken when the closed cycle has 12 to 15 vertices. The first steps
  // (the initial search) go faster, at speed 4.
  await open("graph=dodecahedron.json&algorithm=nemertea");
  if (!(await page.$eval("#fill-cycle", (e) => e.checked))) await page.click("#fill-cycle");
  await page.$eval("#help", (e) => e.scrollIntoView(false));
  let area = false;
  for (let attempt = 0; attempt < 6 && !area; attempt++) {
    await speed(4);
    await page.click("#play");
    for (let i = 0; i < 1500; i++) {
      await sleep(40);
      const corners = await page.$eval("#area .area", (p) =>
        (p.getAttribute("points") || "").trim().split(/\s+/).filter(Boolean).length);
      if (corners >= 12 && corners <= 15) {
        await speed(2); // as in a slow run
        await sleep(30);
        await shot("area");
        area = true;
        break;
      }
      if (!(await page.$eval("#summary", (e) => e.hidden))) break;
    }
    await page.click("#stop").catch(() => {});
    await sleep(400);
    await page.click("#clear");
    await sleep(300);
  }
  await page.click("#fill-cycle"); // back to the default
  if (!area) console.log(lang, "area: no shot (try again)");

  // 4. The dodecahedron solved.
  for (let attempt = 0; attempt < 10; attempt++) {
    await open("graph=dodecahedron.json&algorithm=nemertea");
    await speed(10);
    await page.click("#play");
    await finished();
    if (await solved()) break;
  }
  await shot("solved");

  // 5. A house drawn by hand, with the roof selected.
  await open("algorithm=nemertea");
  await page.click("#new-graph");
  await sleep(500);
  for (const [x, y] of [[350, 500], [550, 500], [550, 300], [350, 300], [450, 170]]) {
    await send({ cmd: "add_vertex", x, y });
    await sleep(120);
  }
  const ids = await page.evaluate(() => cy.nodes().map((n) => Number(n.id().slice(1))));
  for (const [a, b] of [[0, 1], [1, 2], [2, 3], [3, 0], [3, 4], [4, 2]]) {
    await send({ cmd: "add_edge", a: ids[a], b: ids[b] });
    await sleep(100);
  }
  await send({ cmd: "rename_vertex", id: ids[4], name: names.roof });
  await sleep(300);
  const roof = await page.evaluate((id) => cy.getElementById("v" + id).renderedPosition(), ids[4]);
  const box = await page.$eval("#cy", (e) => { const r = e.getBoundingClientRect(); return { x: r.x, y: r.y }; });
  await page.mouse.click(box.x + roof.x, box.y + roof.y);
  await sleep(300);
  await page.$eval("#save-name", (e, v) => { e.value = v; }, names.house);
  await page.focus("#save-name");
  await shot("drawing");

  // 6. The walk of the tutorial visits the 8 vertices of the cube.
  await open("graph=cube.json&algorithm=walk");
  await speed(10);
  for (let attempt = 0; attempt < 20; attempt++) {
    await page.click("#play");
    await finished();
    if (await solved()) break;
    await page.click("#clear");
    await sleep(200);
  }
  await shot("walk");

  await browser.close();
  console.log(lang, "done");
})();
