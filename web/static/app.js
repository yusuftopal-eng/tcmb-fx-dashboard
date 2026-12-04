// Dashboard for the fxd API. No build step and no dependencies: plain modules and an SVG chart.

const $ = (id) => document.getElementById(id);
const state = { latest: null, code: 'USD', side: 'forexSelling', days: 90 };

const nf = (digits) => new Intl.NumberFormat('tr-TR', { minimumFractionDigits: digits, maximumFractionDigits: digits });
const fmtRate = (v) => (v == null ? '—' : nf(v < 1 ? 5 : 4).format(v));
const fmtMoney = (v) => nf(2).format(v);
const fmtDate = (iso, opts = { day: 'numeric', month: 'long', year: 'numeric' }) =>
  new Intl.DateTimeFormat('tr-TR', { ...opts, timeZone: 'UTC' }).format(new Date(iso + 'T00:00:00Z'));
const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
// "ABD DOLARI" → "ABD Doları": title case in Turkish, keeping short acronyms (ABD, SDR) as they are.
const title = (s) =>
  s.replace(/[\p{L}]+/gu, (w) =>
    w.length <= 3 && w !== 'VE' ? w : w[0] + w.slice(1).toLocaleLowerCase('tr-TR'),
  );

async function api(path) {
  const res = await fetch(path);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

function showError(msg) {
  const el = $('error');
  el.hidden = !msg;
  el.textContent = msg || '';
}

function change(pct) {
  if (pct == null) return '<span class="chg flat">—</span>';
  const cls = pct > 0 ? 'up' : pct < 0 ? 'down' : 'flat';
  const arrow = pct > 0 ? '▲' : pct < 0 ? '▼' : '•';
  return `<span class="chg ${cls}">${arrow} %${nf(2).format(Math.abs(pct))}</span>`;
}

function renderCards() {
  const featured = state.latest.rates.filter((r) => ['USD', 'EUR', 'GBP', 'CHF'].includes(r.code));
  $('cards').innerHTML = featured
    .map(
      (r) => `<button class="card ${r.code === state.code ? 'on' : ''}" data-code="${r.code}">
        <div class="code">${r.code} <span class="name">${esc(title(r.nameTr))}</span></div>
        <div class="price">₺${fmtRate(r.forexSelling)}</div>
        <div>${change(r.changePercent)} <span class="muted small">önceki güne göre</span></div>
      </button>`,
    )
    .join('');
}

function renderTable() {
  const q = $('filter').value.trim().toLocaleLowerCase('tr-TR');
  const rows = state.latest.rates.filter(
    (r) => !q || [r.code, r.nameTr, r.nameEn].some((s) => s.toLocaleLowerCase('tr-TR').includes(q)),
  );
  $('rows').innerHTML =
    rows
      .map(
        (r) => `<tr class="click" data-code="${r.code}">
          <td><b>${r.code}</b> <span class="muted small">${esc(title(r.nameTr))}</span></td>
          <td class="num">${r.unit}</td>
          <td class="num">${fmtRate(r.forexBuying)}</td><td class="num">${fmtRate(r.forexSelling)}</td>
          <td class="num">${fmtRate(r.banknoteBuying)}</td><td class="num">${fmtRate(r.banknoteSelling)}</td>
          <td class="num">${change(r.changePercent)}</td></tr>`,
      )
      .join('') || '<tr><td colspan="7" class="muted">Sonuç yok</td></tr>';
}

function fillSelects() {
  const codes = state.latest.rates.map((r) => r.code);
  $('chart-code').innerHTML = codes.map((c) => `<option ${c === state.code ? 'selected' : ''}>${c}</option>`).join('');
  const all = ['TRY', ...codes];
  $('from').innerHTML = all.map((c) => `<option ${c === 'USD' ? 'selected' : ''}>${c}</option>`).join('');
  $('to').innerHTML = all.map((c) => `<option ${c === 'TRY' ? 'selected' : ''}>${c}</option>`).join('');
}

// ---- chart -----------------------------------------------------------------------------------

function niceTicks(min, max, count = 5) {
  const span = max - min || Math.abs(max) || 1;
  const step0 = span / count;
  const mag = 10 ** Math.floor(Math.log10(step0));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= step0);
  const ticks = [];
  for (let v = Math.floor(min / step) * step; v <= max + step / 2; v += step) ticks.push(+v.toFixed(10));
  return ticks;
}

function renderChart(series) {
  const el = $('chart');
  const pts = series.points.map((p) => ({ date: p.date, v: Number(p.value) }));
  if (pts.length < 2) {
    el.innerHTML = '<p class="muted">Bu aralık için yeterli veri yok.</p>';
    return;
  }
  const W = el.clientWidth || 800, H = el.clientHeight || 300;
  const pad = { l: 56, r: 12, t: 10, b: 26 };
  const vs = pts.map((p) => p.v);
  const ticks = niceTicks(Math.min(...vs), Math.max(...vs));
  const lo = ticks[0], hi = ticks[ticks.length - 1];
  const x = (i) => pad.l + (i / (pts.length - 1)) * (W - pad.l - pad.r);
  const y = (v) => pad.t + (1 - (v - lo) / (hi - lo || 1)) * (H - pad.t - pad.b);
  const line = pts.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(p.v).toFixed(1)}`).join('');
  const area = `${line}L${x(pts.length - 1)},${H - pad.b}L${x(0)},${H - pad.b}Z`;
  const step = Math.max(1, Math.ceil(pts.length / 6));
  const xLabels = pts
    .map((p, i) => (i % step === 0 ? `<text class="axis" x="${x(i)}" y="${H - 6}" text-anchor="middle">${fmtDate(p.date, { day: 'numeric', month: 'short' })}</text>` : ''))
    .join('');
  const yLabels = ticks
    .map((t) => `<line class="grid" x1="${pad.l}" x2="${W - pad.r}" y1="${y(t)}" y2="${y(t)}"/><text class="axis" x="${pad.l - 8}" y="${y(t) + 4}" text-anchor="end">${nf(t < 1 ? 3 : 2).format(t)}</text>`)
    .join('');
  const up = pts[pts.length - 1].v >= pts[0].v;
  const color = getComputedStyle(document.documentElement).getPropertyValue(up ? '--up' : '--down').trim();

  el.innerHTML = `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
    <defs><linearGradient id="g" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stop-color="${color}" stop-opacity=".22"/><stop offset="1" stop-color="${color}" stop-opacity="0"/></linearGradient></defs>
    ${yLabels}${xLabels}
    <path d="${area}" fill="url(#g)"/><path d="${line}" fill="none" stroke="${color}" stroke-width="2" stroke-linejoin="round"/>
    <line id="cross" class="grid" y1="${pad.t}" y2="${H - pad.b}" visibility="hidden"/>
    <circle id="dot" r="4" fill="${color}" stroke="white" stroke-width="2" visibility="hidden"/>
  </svg><div class="tip" id="tip" hidden></div>`;

  const svg = el.querySelector('svg');
  const tip = $('tip'), cross = $('cross'), dot = $('dot');
  const move = (clientX) => {
    const rect = svg.getBoundingClientRect();
    const px = ((clientX - rect.left) / rect.width) * W;
    const i = Math.max(0, Math.min(pts.length - 1, Math.round(((px - pad.l) / (W - pad.l - pad.r)) * (pts.length - 1))));
    const p = pts[i];
    for (const n of [cross, dot]) n.setAttribute('visibility', 'visible');
    cross.setAttribute('x1', x(i)); cross.setAttribute('x2', x(i));
    dot.setAttribute('cx', x(i)); dot.setAttribute('cy', y(p.v));
    tip.hidden = false;
    tip.style.left = `${(x(i) / W) * 100}%`;
    tip.style.top = `${(y(p.v) / H) * 100}%`;
    tip.textContent = `${fmtDate(p.date)} · ₺${fmtRate(p.v)}`;
  };
  svg.addEventListener('pointermove', (e) => move(e.clientX));
  svg.addEventListener('pointerleave', () => {
    tip.hidden = true;
    for (const n of [cross, dot]) n.setAttribute('visibility', 'hidden');
  });
}

async function loadChart() {
  try {
    const s = await api(`/api/series/${state.code}?days=${state.days}&side=${state.side}`);
    const sum = s.summary;
    const unit = s.unit > 1 ? ` (${s.unit} birim)` : '';
    $('stats').innerHTML = sum
      ? `<div><span class="muted small">Son${unit}</span><b>₺${fmtRate(Number(sum.last))}</b></div>
         <div><span class="muted small">Dönem değişimi</span>${change(sum.changePercent)}</div>
         <div><span class="muted small">En düşük</span><b>₺${fmtRate(Number(sum.min))}</b></div>
         <div><span class="muted small">En yüksek</span><b>₺${fmtRate(Number(sum.max))}</b></div>`
      : '';
    renderChart(s);
  } catch (e) {
    $('chart').innerHTML = `<p class="muted">${esc(e.message)}</p>`;
    $('stats').innerHTML = '';
  }
}

// ---- converter -------------------------------------------------------------------------------

let convertTimer;
function scheduleConvert() {
  clearTimeout(convertTimer);
  convertTimer = setTimeout(convert, 200);
}

async function convert() {
  const amount = $('amount').value.trim().replace(/\./g, '').replace(',', '.');
  const from = $('from').value, to = $('to').value;
  if (!amount || Number.isNaN(Number(amount)) || Number(amount) <= 0) {
    $('result').textContent = 'Geçerli bir tutar girin';
    return;
  }
  try {
    const r = await api(`/api/convert?from=${from}&to=${to}&amount=${encodeURIComponent(amount)}`);
    $('result').textContent = `${fmtMoney(Number(r.amount))} ${from} = ${fmtMoney(Number(r.result))} ${to}`;
  } catch (e) {
    $('result').textContent = e.message;
  }
}

// ---- wiring ----------------------------------------------------------------------------------

function selectCode(code) {
  state.code = code;
  $('chart-code').value = code;
  renderCards();
  loadChart();
  $('chart-title').scrollIntoView({ behavior: 'smooth', block: 'nearest' });
}

document.addEventListener('click', (e) => {
  const card = e.target.closest('[data-code]');
  if (card) selectCode(card.dataset.code);
  const seg = e.target.closest('.seg button');
  if (seg) {
    document.querySelectorAll('.seg button').forEach((b) => b.classList.toggle('on', b === seg));
    state.days = Number(seg.dataset.days);
    loadChart();
  }
});
$('chart-code').addEventListener('change', (e) => selectCode(e.target.value));
$('chart-side').addEventListener('change', (e) => {
  state.side = e.target.value;
  loadChart();
});
$('filter').addEventListener('input', renderTable);
['amount', 'from', 'to'].forEach((id) => $(id).addEventListener('input', scheduleConvert));
$('swap').addEventListener('click', () => {
  [$('from').value, $('to').value] = [$('to').value, $('from').value];
  convert();
});
$('convert').addEventListener('submit', (e) => e.preventDefault());
let resizeTimer;
window.addEventListener('resize', () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(loadChart, 150);
});

async function init() {
  try {
    state.latest = await api('/api/latest');
    showError('');
  } catch (e) {
    showError(`Kurlar alınamadı: ${e.message}`);
    setTimeout(init, 5000); // the server may still be downloading the first bulletins
    return;
  }
  const l = state.latest;
  $('bulletin').textContent = `${fmtDate(l.date)} tarihli TCMB bülteni${l.number && l.number !== 'csv' ? ` (${l.number})` : ''}`;
  renderCards();
  renderTable();
  fillSelects();
  loadChart();
  convert();
  api('/healthz').then((h) => ($('health').textContent = `${h.bulletins} günlük veri · sürüm ${h.version}`)).catch(() => {});
}

init();
