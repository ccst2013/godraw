// The raw fixture is never rewritten; the JSON parser is used only to validate.
const maxChars = 250_000;
const maxLines = 1_200;
const atoms = /"(?:[^"\\]|\\.)*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null|[{}\[\],:]/g;

export function escape(text) {
  return String(text).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

// Keep string escapes, numeric lexemes, key order and even duplicate keys.
export function displayBody(raw, format) {
  if (raw.length > maxChars) return {text:raw, note:'大文本 · 原始文本', plain:true};
  if (format !== 'json') return {text:raw, note:'原始文本'};
  try { JSON.parse(raw); } catch { return {text:raw, note:'非 JSON · 原始文本'}; }
  const tokens = raw.match(atoms) ?? [];
  if (tokens.length > 12_000) return {text:raw, note:'大文本 · 原始文本', plain:true};
  let depth = 0, size = 0, text = '';
  const newline = () => '\n' + '  '.repeat(depth);
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    let part = token;
    if (token === '{' || token === '[') {
      if (tokens[i+1] === (token === '{' ? '}' : ']')) part += tokens[++i];
      else {
        if (++depth > 64) return {text:raw, note:'嵌套较深 · 原始文本', plain:true};
        part += newline();
      }
    } else if (token === '}' || token === ']') {
      depth--;
      part = newline() + token;
    } else if (token === ',') part += newline();
    else if (token === ':') part += ' ';
    size += part.length;
    if (size > maxChars) return {text:raw, note:'大文本 · 原始文本', plain:true};
    text += part;
  }
  return {text, note:'已格式化', highlighted:true};
}

function colorLine(line) {
  let at = 0, out = '';
  for (const match of line.matchAll(atoms)) {
    const token = match[0];
    const end = match.index + token.length;
    out += escape(line.slice(at, match.index));
    const color = token.startsWith('"') ? (/^\s*:/.test(line.slice(end)) ? 'key' : 'string')
      : /^-?\d/.test(token) ? 'number' : /^[tfn]/.test(token) ? 'literal' : '';
    out += color ? `<span class="tok-${color}">${escape(token)}</span>` : escape(token);
    at = end;
  }
  return out + escape(line.slice(at));
}

export function codeView(view, label, scrollID, wrap) {
  const rows = view.plain ? null : view.text.split('\n');
  const plain = !rows || rows.length > maxLines;
  const lines = plain ? escape(view.text) : rows.map((line, i) =>
    `<span class="code-line"><span class="line-no" data-number="${i+1}" aria-hidden="true"></span><span class="line-data">${view.highlighted ? colorLine(line) : escape(line)}</span></span>`
  ).join('\n');
  return `<pre class="code-editor${wrap ? ' wrap' : ''}${plain ? ' plain' : ''}" tabindex="0" role="region" aria-label="${escape(label)}" data-scroll="${scrollID}"><code>${lines}</code></pre>`;
}
