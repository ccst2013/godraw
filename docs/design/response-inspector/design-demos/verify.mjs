// Run with PLAYWRIGHT_PACKAGE pointing to an existing Playwright package.
// All pages are offline. The clipboard substitute records the payload without
// touching the system clipboard, and tests both fulfilled and denied writes.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {fileURLToPath} from 'node:url';
import {examples} from './src/fixtures.mjs';
import {displayBody, codeView} from './src/preview.mjs';

const require = createRequire(import.meta.url);
const {chromium} = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
const testSizes = [{width:1440,height:900},{width:1024,height:680},{width:375,height:812}];
const url = name => new URL(name, import.meta.url).href;
const shots = name => fileURLToPath(new URL(`../refs/shots/${name}.png`, import.meta.url));
const checkText = async (locator, text) => assert.ok((await locator.textContent()).includes(text), text);
const exactNumber = '9007199254740993';
const lossless = '{"z":1e+02,"z":-0,"n":9007199254740993,"s":"\\u0020{}", "empty":[{},[]]}';
const preview = displayBody(lossless,'json');
assert.ok(preview.highlighted);
assert.match(preview.text,/"z": 1e\+02,[\s\S]*"z": -0,[\s\S]*"n": 9007199254740993/);
assert.ok(preview.text.includes('"\\u0020{}"'));
assert.deepEqual(JSON.parse(preview.text), JSON.parse(lossless));
assert.equal(displayBody(lossless,'text').text, lossless);
assert.equal(displayBody(examples.invalid.body,'json').text, examples.invalid.body);
assert.ok(displayBody('x'.repeat(250_001),'json').plain);
assert.ok(displayBody('['.repeat(65)+'0'+']'.repeat(65),'json').plain);
assert.ok(!codeView({text:'x\n'.repeat(1201)},'preview','test',true).includes('line-no'));

const browser = await chromium.launch({executablePath:process.env.CHROME_PATH || undefined, headless:true});
const context = await browser.newContext({reducedMotion:'reduce'});
const network = [];
const errors = [];
await context.route(/^https?:\/\//, route => { network.push(route.request().url()); return route.abort(); });
await context.addInitScript(() => {
  window.clipboardProbe = {writes:[], blocked:false};
  Object.defineProperty(navigator, 'clipboard', {value:{writeText:async text => {
    if (window.clipboardProbe.blocked) throw new DOMException('Test rejection','NotAllowedError');
    window.clipboardProbe.writes.push(text);
  }}});
});
const page = await context.newPage();
page.setDefaultTimeout(4000);
page.on('pageerror', e=>errors.push(e.message));
page.on('console', m=>{ if (m.type()==='error') errors.push(m.text()); });
const example = key => page.selectOption('#example',key);
const body = () => page.locator('[data-scroll=body-code]');
const status = () => page.locator('.response-heading .http');
const lastCopy = () => page.evaluate(() => window.clipboardProbe.writes.at(-1));
const screenshot = (name, options={}) => page.screenshot({path:shots(name),animations:'disabled',...options});

async function openView(direction, key, isolated = false) {
  if (direction < 3) {
    await page.locator(`[data-view=${key}]`).click();
    assert.equal(await page.locator(`[data-view=${key}]`).getAttribute('aria-selected'),'true');
    return;
  }
  if (isolated) for (const other of ['body','headers','request']) {
    if (other !== key && await page.locator(`[data-fold=${other}]`).evaluate(el=>el.open)) {
      await page.locator(`[data-fold=${other}] summary`).click();
    }
  }
  const details = page.locator(`[data-fold=${key}]`);
  if (!await details.evaluate(el=>el.open)) await details.locator('summary').click();
  assert.ok(await details.evaluate(el=>el.open));
  // Keep the selected section's beginning visible in a capture.
  if (isolated) await page.locator('.folds').evaluate(el=>{el.scrollTop=0;});
}

async function geometry(key, width) {
  const box = await page.evaluate(key => {
    const pane = document.querySelector('.response');
    const value = key === 'headers' ? document.querySelector('table[aria-label="响应头"] tbody tr:nth-child(4) td')
      : key === 'request' ? document.querySelector('[data-resolved-url]')
      : document.querySelector('[data-scroll=body-code]');
    const nav = document.querySelector('.view-nav');
    const meta = document.querySelector('.response-heading');
    const size = el => el ? Math.round(el.getBoundingClientRect().height*10)/10 : null;
    return {page:document.documentElement.scrollWidth, paneOverflow:pane.scrollWidth-pane.clientWidth,
      valueOverflow:value ? value.scrollWidth-value.clientWidth : null, valueHeight:size(value),
      response:size(pane), heading:size(meta), nav:size(nav), valueFont:value ? getComputedStyle(value).fontSize : '',
      orientation:document.querySelector('[role=tablist]')?.getAttribute('aria-orientation') ?? null};
  }, key);
  assert.ok(box.page <= width+1, `page overflow: ${JSON.stringify(box)}`);
  assert.ok(box.paneOverflow <= 1, `reply overflow: ${JSON.stringify(box)}`);
  assert.ok(box.valueOverflow != null && box.valueOverflow <= 1, `value overflow: ${JSON.stringify(box)}`);
  assert.ok(box.valueHeight > 0, `value is not laid out: ${JSON.stringify(box)}`);
  assert.equal(box.heading,38);
  assert.ok(Number.parseFloat(box.valueFont) >= (width === 375 ? 16 : 14), JSON.stringify(box));
  return box;
}

try {
  for (const direction of [1,2,3]) {
    const path = url(`dir-${direction}.html`);
    await page.setViewportSize(testSizes[0]);
    await page.goto(path);
    await checkText(status(),'200 OK');
    await checkText(body(), exactNumber);
    await checkText(body(), '269.90');
    assert.equal(await page.locator('.line-no').first().getAttribute('aria-hidden'),'true');
    assert.ok(await body().locator('.tok-key').count() > 5);
    await screenshot(`dir-${direction}-body`);
    await page.locator('.response').screenshot({path:shots(`dir-${direction}-crop`),animations:'disabled'});
    await page.locator('[data-action=copy-body]').click();
    assert.equal(await lastCopy(),examples.json.body);
    await page.locator('#notice.visible').waitFor();
    await checkText(page.locator('#notice'),'已复制原始内容');
    await page.evaluate(()=>{window.clipboardProbe.blocked=true;});
    await page.locator('[data-action=copy-body]').click();
    await page.waitForFunction(()=>document.getElementById('notice').textContent.includes('无法访问剪贴板'));
    await page.evaluate(()=>{window.clipboardProbe.blocked=false;});
    await page.locator('[data-format=text]').click();
    assert.equal(await body().locator('code').textContent(),examples.json.body);
    await page.locator('[data-action=wrap]').click();
    assert.ok(await body().evaluate(el => !el.classList.contains('wrap')));
    await page.locator('[data-format=json]').click();
    assert.equal(await page.locator('[data-format=json]').evaluate(el=>el===document.activeElement),true);
    await example('json');

    if (direction<3) {
      await page.locator('[data-view=body]').focus();
      await page.keyboard.press(direction===2 ? 'ArrowDown' : 'ArrowRight');
      assert.equal(await page.locator('[data-view=headers]').getAttribute('aria-selected'),'true');
    }
    await openView(direction,'headers',true);
    const headers = page.getByRole('table',{name:'响应头',exact:true});
    assert.equal(await headers.locator('tbody tr').count(),6);
    const link = headers.getByRole('row').filter({hasText:'rel="next"'}).locator('td');
    assert.equal(await link.textContent(),examples.json.headers.Link);
    await screenshot(`dir-${direction}-headers`);
    await openView(direction,'request',true);
    assert.equal(await page.locator('[data-resolved-url]').textContent(),examples.json.outgoing.url);
    assert.equal(await page.getByRole('table',{name:'实际请求头'}).locator('tbody tr').count(),4);
    assert.equal(await page.locator('[data-scroll=request-code] code').textContent(),examples.json.outgoing.body);
    await screenshot(`dir-${direction}-request`);
    await page.locator('[data-action=copy-url]').click();
    assert.equal(await lastCopy(),examples.json.outgoing.url);
    await page.locator('[data-action=copy-request]').click();
    assert.equal(await lastCopy(),examples.json.outgoing.body);

    if (direction === 3) {
      await openView(direction,'headers');
      assert.equal(await page.locator('details[open]').count(),2);
      await openView(direction,'body');
      await page.locator('[data-format=text]').click();
      assert.equal(await page.locator('details[open]').count(),3);
    }
    for (const sample of ['text','invalid']) {
      await example(sample);
      await checkText(page.locator('[data-mode-note]'),'非 JSON');
      assert.equal(await body().locator('code').textContent(),examples[sample].body);
      assert.equal(await body().locator('note').count(),0);
    }
    await example('empty');
    await checkText(status(),'204 No Content');
    assert.equal(await body().count(),0);
    await checkText(page.locator('.quiet-empty').first(),'响应 Body 为空');
    await example('http');
    await checkText(status(),'422');
    assert.equal((await body().textContent()).match(/"field"/g).length,2);
    assert.equal(await page.locator('.result-banner').count(),0);
    await example('transport');
    await checkText(page.locator('.result-banner'),'未收到 HTTP 响应');
    await openView(direction,'request');
    await checkText(page.locator('[data-resolved-url]'),'https://api.example.test/');
    await example('build');
    await openView(direction,'request',true);
    await checkText(page.locator('.quiet-empty').filter({hasText:'未生成请求快照'}),'未生成请求快照');
    assert.equal(await page.locator('[data-resolved-url]').count(),0);
    assert.equal(await page.locator('[data-action=copy-url]').count(),0);
    await example('waiting');
    assert.equal(await body().count(),0);
    await page.locator('[data-action=cancel-demo]').click();
    await checkText(status(),'已取消');
    assert.equal(await page.locator('#example').inputValue(),'cancelled');
    await example('idle');
    await checkText(status(),'尚未发送');
    assert.equal(await page.locator('.view-nav,.folds').count(),0);

    const measurements=[];
    for (const size of testSizes) {
      await page.setViewportSize(size);
      await example('json');
      const bodyBox = await geometry('body',size.width);
      if (direction === 1 && size.width > 600) assert.equal(bodyBox.nav,38);
      if (direction === 2) assert.equal(bodyBox.orientation,size.width<=850?'horizontal':'vertical');
      if (size.width !== 1440) await screenshot(`dir-${direction}-${size.width}-body`);
      await openView(direction,'headers',true);
      const headerBox = await geometry('headers',size.width);
      assert.ok(headerBox.valueHeight >= (size.width === 375 ? 50 : 28));
      await openView(direction,'request',true);
      const requestBox = await geometry('request',size.width);
      if (size.width !== 1440) await screenshot(`dir-${direction}-${size.width}-request`);
      measurements.push({width:size.width, pane:bodyBox.response, body:bodyBox.valueHeight, longHeader:headerBox.valueHeight, url:requestBox.valueHeight});
    }
    console.log(`方向 ${direction}: 三视图、九种状态、格式与换行、复制成功/拒绝、键盘、三尺寸通过`,JSON.stringify(measurements));
  }
  await page.setViewportSize(testSizes[0]);
  await page.goto(url('thumbs.html'));
  assert.equal(await page.locator('.card').count(),6);
  await screenshot('thumbs',{fullPage:true});
  await page.goto(url('index.html'));
  assert.equal(await page.locator('.open').count(),3);
  assert.ok(await page.locator('img').evaluateAll(images=>images.every(i=>i.complete && i.naturalWidth>0)));
  await screenshot('index',{fullPage:true});
  assert.deepEqual(errors,[],'browser errors');
  assert.deepEqual(network,[],'outbound attempts');
  console.log('3 套独立原型 · 9 个宽度组合 · 6 格 · 无控制台错误 · 无 HTTP 请求');
} finally { await browser.close(); }
