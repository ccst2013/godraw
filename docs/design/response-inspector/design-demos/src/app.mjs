const direction = Number(document.body.dataset.direction);
const names = {1:'原版页签', 2:'左栏检视', 3:'报文分段'};
const labels = {body:'Body', headers:'响应头', request:'实际请求'};
const views = Object.keys(labels);
const canvas = document.getElementById('demo');
const compact = window.matchMedia('(max-width: 850px)');
const state = {sample:'json', active:'body', format:'json', wrap:true};
const icons = {
  brand:'<path d="M3 17l5-5 4 4 7-7M3 21h18"/>',
  board:'<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>',
  project:'<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/>',
  apis:'<path d="M5 6h.01M9 6h10M5 12h.01M9 12h10M5 18h.01M9 18h10"/>',
  env:'<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18"/>',
  play:'<path d="M7 4l12 8-12 8z"/>',
  server:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M14 15h3"/>',
  check:'<path d="M5 12l5 5 9-11"/>',
  clock:'<circle cx="12" cy="12" r="8"/><path d="M12 7v5l3 2"/>',
  copy:'<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/>',
  down:'<path d="M6 9l6 6 6-6"/>',
  right:'<path d="m9 6 6 6-6 6"/>',
  left:'<path d="m15 6-6 6 6 6"/>',
  plus:'<path d="M12 5v14M5 12h14"/>',
  search:'<circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 4 4"/>',
  waiting:'<path d="M4 16v-3m5 3V8m5 8v-5m5 5V5"/>',
  warning:'<path d="M12 7v5m0 4h.01M4 19h16L12 4z"/>',
  body:'<path d="M9 4H8a2 2 0 0 0-2 2v3a3 3 0 0 1-2 3 3 3 0 0 1 2 3v3a2 2 0 0 0 2 2h1m6-16h1a2 2 0 0 1 2 2v3a3 3 0 0 0 2 3 3 3 0 0 0-2 3v3a2 2 0 0 1-2 2h-1"/>',
  request:'<path d="M5 12h13m-5-5 5 5-5 5"/>',
};
const icon = name => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name]}</svg>`;
const methodChip = value => `<span class="method ${value === 'POST' ? 'post' : 'get'}">${escape(value)}</span>`;
const groupCount = value => Object.keys(value ?? {}).length;
const byteSize = text => {
  const count = new TextEncoder().encode(text).length;
  return count < 1024 ? `${count} B` : `${(count / 1024).toFixed(1)} KiB`;
};
const activeExample = () => examples[state.sample];
const action = (key, label, glyph='', extra='') => `<button class="action" type="button" data-action="${key}" data-focus="${key}" ${extra}>${glyph ? icon(glyph) : ''}<span>${label}</span></button>`;

function staticShell() {
  const directionLabel = ['','方向一','方向二','方向三'][direction];
  const requests = [['GET','获取订单详情'],['POST','查询订单'],['POST','创建订单'],['GET','查物流轨迹']];
  return `
    <header class="demo-bar" aria-label="原型控件">
      <div class="demo-name"><a class="back" href="index.html" aria-label="返回三方向总览">${icon('left')}<span>方案总览</span></a><h1>${directionLabel} <span>${names[direction]}</span></h1></div>
      <label class="example-select"><span>离线样例</span><select id="example" aria-label="选择离线样例">${Object.entries(examples).map(([key,value])=>`<option value="${key}">${escape(value.label)}</option>`).join('')}</select></label>
    </header>
    <div class="window">
      <header class="app-bar">
        <div class="brand">${icon('brand')}<strong>godraw</strong></div>
        <div class="mode-shell"><span>${icon('board')}白板</span><strong>${icon('brand')}API 工作台</strong></div>
        <div class="environment">本地演示${icon('down')}</div>
      </header>
      <div class="workbench">
        <aside class="rail" aria-label="工作台导航（示意）">${[['project','项目'],['apis','接口'],['env','环境'],['play','场景'],['server','Mock']].map(([id,label])=>`<span class="rail-item ${id === 'apis' ? 'current' : ''}">${icon(id)}${label}</span>`).join('')}</aside>
        <aside class="tree" aria-label="接口目录（示意）">
          <div class="tree-head"><b>接口管理</b>${icon('plus')}</div>
          <div class="tree-search">${icon('search')} 搜索接口、目录或 URL</div>
          <div class="tree-root">${icon('project')}根目录</div>
          <div class="tree-group">${icon('down')}${icon('project')}订单服务</div>
          ${requests.map(([verb,name])=>`<div class="tree-row ${name === '查询订单' ? 'current' : ''}">${methodChip(verb)}<span>${name}</span></div>`).join('')}
          <div class="tree-group last">${icon('right')}${icon('project')}库存服务</div>
          <div class="tree-count">4 个接口</div>
        </aside>
        <main class="workspace" aria-label="接口工作区">
          <div class="request-tab-strip" aria-label="打开的接口（示意）"><span class="selected">${methodChip(method)}查询订单</span><span>${methodChip('GET')}获取订单详情</span></div>
          <div class="crumb"><span>订单服务</span>${icon('right')}<b>查询订单</b><span class="context-label">请求编辑区 · 示意</span></div>
          <div class="request-line"><div class="request-address">${methodChip(method)}<code>${escape(draftURL)}</code></div><span class="offline-send" title="此原型不会发送请求">发送</span></div>
          <div class="edit-response">
            <section class="request-context" aria-label="请求编辑区示意">
              <div class="request-fields"><span>Params <small>2</small></span><span>Headers <small>4</small></span><b>Body</b><span>Cookies</span></div>
              <div class="draft-paper"><div class="draft-type">JSON <span>请求草稿</span></div><pre>${escape(displayBody(requestBody,'json').text)}</pre></div>
            </section>
            <div class="divider" aria-hidden="true"><span></span></div>
            <section class="response" id="response" aria-label="响应检视器"></section>
          </div>
        </main>
      </div>
      <footer class="status-bar"><span><i></i>仅展示离线数据，不发送请求</span><span>UTF-8</span></footer>
    </div>
    <div id="notice" class="notice" role="status" aria-live="polite"></div>`;
}

function metrics(result) {
  const status = result.state === 'idle' ? '尚未发送' : result.state === 'waiting' ? '等待响应'
    : result.state === 'cancelled' ? '已取消' : result.code ? `${result.code} ${result.reason}` : '请求失败';
  const kind = result.code >= 400 || result.error ? 'error' : result.code ? 'ok' : result.state === 'waiting' ? 'pending' : 'muted';
  const glyph = kind === 'ok' ? 'check' : kind === 'error' ? 'warning' : kind === 'pending' ? 'waiting' : '';
  return `<header class="response-heading"><h2>响应</h2><div class="metrics" role="status"><span class="http ${kind}" title="${escape(status)}">${glyph ? icon(glyph) : ''}<span>${escape(status)}</span></span>${result.duration == null ? '' : `<span title="耗时" class="metric-time">${icon('clock')}${result.duration} ms</span>`}${result.code ? `<span title="响应体大小">${byteSize(result.body ?? '')}</span>` : ''}</div></header>`;
}

function formatSwitch() {
  return `<div class="formats" role="group" aria-label="响应显示格式">${['json','text'].map(key=>`<button type="button" data-action="format" data-format="${key}" data-focus="format-${key}" aria-pressed="${state.format === key}">${key === 'json' ? 'JSON' : 'Text'}</button>`).join('')}</div>`;
}
function bodyView(result, inlineFormats) {
  if (!result.body) return `<div class="quiet-empty">${result.code ? '响应 Body 为空' : '未收到响应 Body'}</div>`;
  const view = displayBody(result.body, state.format);
  const wrap = action('wrap', '自动换行', '', `aria-pressed="${state.wrap}"`);
  return `<div class="body-box">
    <div class="body-tools">
      <div class="body-meta">${inlineFormats ? formatSwitch() : ''}<span data-mode-note>${escape(view.note)}</span></div>
      <div class="body-actions">${wrap}${action('copy-body','复制原文','copy')}</div>
    </div>${codeView(view,'响应 Body 只读内容','body-code',state.wrap)}
  </div>`;
}

function headerTable(headers, label) {
  const rows = Object.entries(headers ?? {}).sort(([a],[b])=>a.toLowerCase().localeCompare(b.toLowerCase(),'en'));
  if (!rows.length) return `<p class="quiet-empty">没有可显示的${label}</p>`;
  return `<table class="headers-table" aria-label="${label}"><colgroup><col class="header-names"><col></colgroup><thead><tr><th scope="col">名称</th><th scope="col">值</th></tr></thead><tbody>${rows.map(([key,value])=>`<tr><th scope="row">${escape(key)}</th><td>${escape(value)}</td></tr>`).join('')}</tbody></table>`;
}
function requestView(snapshot) {
  if (!snapshot) return '<div class="quiet-empty"><b>未生成请求快照</b><span>没有可显示的方法、地址、请求头或 Body。</span></div>';
  return `<section class="actual-request" aria-label="请求快照">
    <div class="snapshot-head"><div class="snapshot-url">${methodChip(snapshot.method)}<code data-resolved-url>${escape(snapshot.url)}</code></div>${action('copy-url','复制 URL','copy')}</div>
    <p class="snapshot-note">应用在发送前记录的请求快照，不含传输层补充或重定向后的报文。</p>
    <section class="snapshot-section" aria-label="请求头"><h3>请求头 <span class="count">${groupCount(snapshot.headers)}</span></h3>${headerTable(snapshot.headers,'实际请求头')}</section>
    <section class="snapshot-section" aria-label="请求 Body"><div class="snapshot-body-head"><h3>请求 Body</h3>${snapshot.body ? action('copy-request','复制原文','copy') : ''}</div>
      ${snapshot.body ? codeView({text:snapshot.body,note:'原始文本'},'实际请求 Body 只读内容','request-code',true) : '<div class="quiet-empty">没有请求 Body</div>'}</section>
  </section>`;
}
function payload(key, result, inlineFormats) {
  if (key === 'body') return bodyView(result, inlineFormats);
  if (key === 'headers') return headerTable(result.headers, '响应头');
  return requestView(result.outgoing);
}

function responseAlert(result) {
  if (result.state === 'cancelled') return '<div class="result-banner neutral" role="status">请求已取消。可查看已生成的请求快照。</div>';
  if (result.error) return `<div class="result-banner failure" role="status">${icon('warning')}<span>${escape(result.error)}</span></div>`;
  return '';
}
function emptyState(result) {
  const waiting = result.state === 'waiting';
  return `<div class="response-empty" role="status"><div class="empty-icon">${icon(waiting ? 'waiting' : 'request')}</div><strong>${waiting ? '正在等待响应' : '发送请求后查看响应'}</strong><p>${waiting ? '当前没有本次响应。' : 'Body、响应头与请求快照将在这里显示。'}</p>${waiting ? action('cancel-demo','模拟取消') : ''}</div>`;
}

function tabRail(result) {
  const inline = direction === 1 && state.active === 'body' && result.body;
  return `<div class="view-nav"><div role="tablist" aria-label="响应视图" aria-orientation="${direction === 2 && !compact.matches ? 'vertical' : 'horizontal'}">${views.map(key=>`<button type="button" id="tab-${key}" role="tab" tabindex="${state.active === key ? 0 : -1}" aria-selected="${state.active === key}" aria-controls="panel-${key}" data-view="${key}" data-focus="view-${key}">${direction === 2 ? icon(key === 'headers' ? 'apis' : key) : ''}<span>${labels[key]}</span>${key === 'headers' ? `<span class="count">${groupCount(result.headers)}</span>` : ''}</button>`).join('')}</div>${inline ? formatSwitch() : ''}</div>`;
}
function tabbed(result) {
  return `<div class="view-layout">${tabRail(result)}<div class="view-panes">${views.map(key=>{
    const current = key === state.active;
    const title = key === 'body' ? '响应 Body' : labels[key];
    return `<section class="view" id="panel-${key}" role="tabpanel" aria-labelledby="tab-${key}" ${current ? '' : 'hidden'}>${current ? `${direction === 2 ? `<h3 class="pane-title">${title}</h3>` : ''}<div class="view-scroll${key === 'body' ? ' body-scroll' : ''}" data-scroll="view-${key}">${payload(key,result,direction === 2)}</div>` : ''}</section>`;
  }).join('')}</div></div>`;
}
function accordions(result, expanded) {
  const sample = {body:result.body ? (result.headers?.['Content-Type']?.includes('json') ? 'JSON' : 'Text') : '空', headers:`${groupCount(result.headers)} 个名称`, request:result.outgoing ? `${result.outgoing.method} · 请求快照` : '无快照'};
  return `<div class="folds" data-scroll="folds">${views.map(key=>`<details class="fold" data-fold="${key}" ${expanded.has(key) ? 'open' : ''}>
    <summary data-focus="fold-${key}">${icon('right')}<strong>${labels[key]}</strong><span>${escape(sample[key])}</span></summary>
    <div class="fold-content">${payload(key,result,true)}</div>
  </details>`).join('')}</div>`;
}

canvas.innerHTML = staticShell();
const panel = document.getElementById('response');
const select = document.getElementById('example');
const notice = document.getElementById('notice');
let noticeTimer;
function showNotice(text) {
  clearTimeout(noticeTimer);
  notice.textContent = text;
  notice.classList.add('visible');
  noticeTimer = setTimeout(()=>notice.classList.remove('visible'),2500);
}
function paint(reset = false, focus) {
  const current = activeExample();
  const positions = new Map(reset ? [] : [...panel.querySelectorAll('[data-scroll]')].map(el=>[el.dataset.scroll,[el.scrollLeft,el.scrollTop]]));
  const previous = [...panel.querySelectorAll('details')];
  const expanded = new Set(reset || !previous.length ? ['body'] : previous.filter(d=>d.open).map(d=>d.dataset.fold));
  panel.innerHTML = metrics(current) + (current.state === 'idle' || current.state === 'waiting'
    ? emptyState(current) : responseAlert(current) + (direction === 3 ? accordions(current,expanded) : tabbed(current)));
  for (const element of panel.querySelectorAll('[data-scroll]')) {
    const position = positions.get(element.dataset.scroll);
    if (position) element.scrollTo(...position);
  }
  if (focus) [...panel.querySelectorAll('[data-focus]')].find(e=>e.dataset.focus === focus)?.focus({preventScroll:true});
}
function chooseExample(key) {
  if (!Object.hasOwn(examples,key)) return;
  state.sample = select.value = key;
  state.active = 'body';
  state.format = 'json';
  state.wrap = true;
  notice.classList.remove('visible');
  paint(true);
}
select.addEventListener('change',()=>chooseExample(select.value));
compact.addEventListener('change',()=>{
  const tablist = panel.querySelector('[role=tablist]');
  if (tablist) tablist.setAttribute('aria-orientation', direction === 2 && !compact.matches ? 'vertical' : 'horizontal');
});
panel.addEventListener('keydown',event=>{
  const tab = event.target.closest('[data-view]');
  if (!tab) return;
  const index = views.indexOf(tab.dataset.view);
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? 2
    : ['ArrowRight','ArrowDown'].includes(event.key) ? (index+1)%3 : ['ArrowLeft','ArrowUp'].includes(event.key) ? (index+2)%3 : -1;
  if (next < 0) return;
  event.preventDefault();
  state.active = views[next];
  paint(false,`view-${state.active}`);
});
panel.addEventListener('click',async event=>{
  const control = event.target.closest('button');
  if (!control) return;
  if (control.dataset.view) { state.active = control.dataset.view; paint(false,control.dataset.focus); return; }
  const key = control.dataset.action;
  if (key === 'format') { state.format = control.dataset.format; paint(false, control.dataset.focus); return; }
  if (key === 'wrap') { state.wrap = !state.wrap; paint(false,'wrap'); return; }
  if (key === 'cancel-demo') { chooseExample('cancelled'); select.focus(); return; }
  const result = activeExample();
  const value = key === 'copy-body' ? result.body : key === 'copy-url' ? result.outgoing?.url : key === 'copy-request' ? result.outgoing?.body : '';
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
    showNotice(key === 'copy-url' ? '已复制请求地址' : '已复制原始内容');
  } catch {
    showNotice(key === 'copy-body' && state.format === 'json'
      ? '无法访问剪贴板。切换到 Text 后，可手动复制原文。'
      : '无法访问剪贴板，请选择文本手动复制。');
  }
});
const param = new URLSearchParams(location.search);
chooseExample(Object.hasOwn(examples,param.get('sample')) ? param.get('sample') : 'json');
