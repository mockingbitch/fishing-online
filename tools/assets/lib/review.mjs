// Static review page: assets/_review/index.html. Relative image paths, no scripts.
import fs from 'node:fs';
import path from 'node:path';
import { REVIEW_DIR, budgetFor, readJson, reviewDir, workDir } from './manifest.mjs';

const esc = (s) =>
  String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const kb = (bytes) => `${(bytes / 1024).toFixed(0)} KB`;

const VIEW_LABELS = {
  front: 'Trước',
  left: '3/4 trái',
  right: '3/4 phải',
  back: 'Sau',
  top: 'Trên xuống',
  close: 'Cận',
  scale: 'Cạnh vật chuẩn 1,7 m',
  lods: 'LOD0, LOD1, LOD2 (trái sang phải)',
};

// Lower rank is shown first: problems and new assets on top.
function rank(card) {
  if (card.failed) return 0;
  return { draft: 1, generated: 1, rejected: 2, checked: 3, approved: 4 }[card.asset.status] ?? 5;
}

export function buildReview(data) {
  const cards = data.assets.map((asset) => {
    const report = readJson(path.join(workDir(asset.id), 'report.json'));
    const render = readJson(path.join(workDir(asset.id), 'render.json'));
    const failed = Boolean((report && !report.pass) || (render && !render.ok));
    return { asset, report, render, failed, budget: budgetFor(data, asset) };
  });
  cards.sort((a, b) => rank(a) - rank(b) || a.asset.id.localeCompare(b.asset.id));

  const cardHtml = cards.map(({ asset, report, render, failed, budget }) => {
    const images = (render?.images ?? []).filter((i) => fs.existsSync(path.join(reviewDir(asset.id), i.file)));
    const figs = images
      .map(
        (i) =>
          `<figure><a href="${esc(asset.id)}/${esc(i.file)}"><img loading="lazy" src="${esc(asset.id)}/${esc(i.file)}" alt="${esc(asset.id)} ${esc(VIEW_LABELS[i.view] ?? i.view)}"></a><figcaption>${esc(VIEW_LABELS[i.view] ?? i.view)}</figcaption></figure>`,
      )
      .join('');
    const lods = report?.lods ?? [];
    const lod0 = lods.find((l) => l.level === 0);
    const tris = lods.length ? lods.map((l) => l.triangles.toLocaleString('vi-VN')).join(' / ') : 'chưa có';
    const sizes = lods.length ? lods.map((l) => kb(l.bytes)).join(' / ') : 'chưa có';
    const tex = lod0?.textures.length
      ? `${Math.max(...lod0.textures.map((t) => Math.max(t.width, t.height)))} px, ${[...new Set(lod0.textures.map((t) => t.mimeType))].join(', ')}`
      : 'chưa có';
    const problems = [
      ...(report?.failures ?? []).map((f) => ['fail', f]),
      ...(render?.errors ?? []).map((f) => ['fail', `Render: ${f}`]),
      ...(render?.externalRequests ?? []).map((u) => ['fail', `Render gọi ra ngoài: ${u}`]),
      ...(report?.warnings ?? []).map((f) => ['warn', f]),
    ];
    const visual = asset.visualReview?.findings ?? null;
    return `<article class="card ${failed ? 'failed' : ''}">
  <header><h2>${esc(asset.id)}</h2><span class="status s-${esc(asset.status)}">${esc(asset.status)}</span>${failed ? '<span class="status s-fail">không đạt kiểm tra máy</span>' : ''}</header>
  <p class="desc">${esc(asset.description)}</p>
  <div class="shots">${figs || '<p class="none">Chưa có ảnh xem trước.</p>'}</div>
  <table>
    <tr><th>Loại</th><td>${esc(asset.type)} / ${esc(asset.class)}</td></tr>
    <tr><th>Tam giác LOD0 / LOD1 / LOD2</th><td>${esc(tris)} (ngân sách LOD0: ${budget.triangles.toLocaleString('vi-VN')})</td></tr>
    <tr><th>Dung lượng</th><td>${esc(sizes)} (ngân sách LOD0: ${budget.fileSizeKB} KB)</td></tr>
    <tr><th>Texture LOD0</th><td>${esc(tex)} (ngân sách: ${budget.textureSize} px)</td></tr>
    <tr><th>Kích thước bao</th><td>${report?.sizeM ? esc(report.sizeM.map((v) => v.toFixed(2)).join(' x ')) + ' m' : 'chưa có'} (khai báo: ${esc(JSON.stringify(asset.sizeM))} m)</td></tr>
    <tr><th>Nguồn</th><td>${esc(asset.source?.provider)}: <a href="${esc(asset.source?.url)}">${esc(asset.source?.ref)}</a>, lấy ngày ${esc(asset.source?.fetched ?? 'chưa lấy')}</td></tr>
    <tr><th>Giấy phép</th><td>${esc(asset.source?.licence ?? 'KHÔNG RÕ')}</td></tr>
    <tr><th>Số lần sinh</th><td>${esc(asset.attempts ?? 0)}</td></tr>
  </table>
  <h3>Kiểm tra máy</h3>
  ${problems.length ? `<ul class="problems">${problems.map(([k, t]) => `<li class="${k}">${esc(t)}</li>`).join('')}</ul>` : report ? '<p class="ok">Không có lỗi hay cảnh báo.</p>' : '<p class="none">Chưa chạy.</p>'}
  <h3>Soát qua ảnh</h3>
  ${visual ? `<ul class="problems">${visual.map((t) => `<li class="warn">${esc(t)}</li>`).join('')}</ul><p class="meta">${esc(asset.visualReview.by ?? '')} ${esc(asset.visualReview.date ?? '')}</p>` : '<p class="none">Chưa soát.</p>'}
  ${asset.notes ? `<p class="notes">${esc(asset.notes)}</p>` : ''}
</article>`;
  });

  const deviations = (data.deviations ?? [])
    .map((d) => `<li><b>${esc(d.rule)}</b> → ${esc(d.actual)}. ${esc(d.reason)}</li>`)
    .join('');
  const total = cards.reduce((n, c) => n + (c.report?.lods ?? []).reduce((m, l) => m + l.bytes, 0), 0);

  const html = `<!doctype html>
<html lang="vi">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Duyệt asset 3D</title>
<style>
  :root { color-scheme: light dark; --bg: #f3f2ee; --card: #fff; --fg: #1f2421; --muted: #667069; --line: #d9d7cf; --bad: #b3261e; --warn: #8a5a00; --ok: #1e6b3a; }
  @media (prefers-color-scheme: dark) { :root { --bg: #171a18; --card: #222623; --fg: #e8e9e4; --muted: #9aa39c; --line: #363b37; --bad: #ff8a80; --warn: #f0c060; --ok: #7fd39a; } }
  body { margin: 0; padding: 24px 16px 64px; background: var(--bg); color: var(--fg); font: 15px/1.5 system-ui, sans-serif; }
  main { max-width: 1280px; margin: 0 auto; }
  h1 { margin: 0 0 4px; font-size: 24px; }
  .lead, .meta, .none, figcaption { color: var(--muted); }
  .card { background: var(--card); border: 1px solid var(--line); border-radius: 10px; padding: 16px; margin-top: 20px; }
  .card.failed { border-color: var(--bad); }
  .card header { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  h2 { margin: 0; font-size: 19px; font-family: ui-monospace, monospace; }
  h3 { margin: 16px 0 4px; font-size: 14px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); }
  .status { border: 1px solid var(--line); border-radius: 99px; padding: 1px 10px; font-size: 13px; }
  .s-checked { color: var(--ok); border-color: var(--ok); }
  .s-fail, .s-rejected { color: var(--bad); border-color: var(--bad); }
  .desc { margin: 6px 0 12px; }
  .shots { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 10px; }
  figure { margin: 0; }
  img { width: 100%; height: auto; aspect-ratio: 16 / 9; object-fit: cover; border-radius: 6px; display: block; background: #888; }
  figcaption { font-size: 13px; margin-top: 2px; }
  table { border-collapse: collapse; margin-top: 14px; width: 100%; }
  th, td { text-align: left; vertical-align: top; padding: 4px 12px 4px 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  th { font-weight: 600; width: 230px; }
  ul { margin: 4px 0; padding-left: 20px; }
  .fail { color: var(--bad); } .warn { color: var(--warn); } .ok { color: var(--ok); }
  a { color: inherit; }
  code { font-family: ui-monospace, monospace; }
</style>
</head>
<body>
<main>
<h1>Duyệt asset 3D</h1>
<p class="lead">${cards.length} asset, ${cards.filter((c) => c.failed).length} không đạt kiểm tra máy. Tổng dung lượng mọi file đã xử lý: ${(total / 1048576).toFixed(2)} MB (mục tiêu tải lúc khởi động: ${esc(data.bootstrapBudgetMB)} MB). Dựng lúc ${new Date().toISOString()}.</p>
<p class="lead">Công cụ chỉ đưa asset tới <code>checked</code>. Để duyệt, người duyệt sửa <code>status</code> trong <code>assets/manifest.yaml</code> thành <code>approved</code> hoặc <code>rejected</code>.</p>
<details><summary>Sai lệch so với .claude/rules/assets.md</summary><ul>${deviations}</ul></details>
${cardHtml.join('\n')}
</main>
</body>
</html>
`;
  fs.mkdirSync(REVIEW_DIR, { recursive: true });
  const file = path.join(REVIEW_DIR, 'index.html');
  fs.writeFileSync(file, html);
  return { file, cards: cards.length, failed: cards.filter((c) => c.failed).length };
}
