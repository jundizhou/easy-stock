// Generate reading pages and a self-contained static site. No network or app data.
// Usage: node scripts/build-product-hunt-site.mjs
import { cp, copyFile, mkdir, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createElement as h } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const source = path.join(root, 'docs/product-hunt');
const output = path.join(root, '.runtime/product-hunt-site');
const escape = value => String(value).replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
const report = JSON.parse(await readFile(path.join(source, 'sample-report.json'), 'utf8'));
const scenes = JSON.parse(await readFile(path.join(source, 'demo-scenes.json'), 'utf8'));
const release = JSON.parse(await readFile(path.join(source, 'release-baseline.json'), 'utf8'));
const slug = text => String(text).toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
const textContent = children => Array.isArray(children) ? children.map(textContent).join('') : typeof children === 'object' && children ? textContent(children.props?.children || '') : String(children ?? '');
const ref = id => `<a class="ref" href="#source-${escape(id)}" aria-label="Open fictional source ${escape(id.toUpperCase())}">${escape(id.toUpperCase())} ↗</a>`;

function shell(title, content, active = '') {
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="description" content="${escape(title)} — easy-stock, local desktop AI research workbench for China A-shares, Hong Kong stocks, and ETFs."><title>${escape(title)} · easy-stock</title><link rel="icon" href="assets/logo.png"><link rel="stylesheet" href="site.css"><script src="site.js" defer></script></head>
<body><a class="skip-link" href="#main">Skip to content</a><header class="site-header wrap"><a class="brand" href="index.html"><img src="assets/logo.png" width="32" height="32" alt=""><span>easy-stock<span class="brand-dot">.</span></span></a><nav aria-label="Main navigation"><a href="index.html#workflow">The workflow</a><a href="index.html#demo">Watch demo</a><a href="https://github.com/jundizhou/easy-stock">GitHub ↗</a></nav></header>
<div class="reading-layout wrap"><aside class="reading-sidebar" aria-label="Reading navigation"><p class="mono">EXPLORE EASY-STOCK</p><a href="index.html">← Product overview</a><a ${active === 'sample' ? 'class="active" aria-current="page"' : ''} href="sample-report.html">Sample research report</a><a ${active === 'guide' ? 'class="active" aria-current="page"' : ''} href="quick-start.html">English quick start</a><a ${active === 'transcript' ? 'class="active" aria-current="page"' : ''} href="transcript.html">Video transcript</a><a href="index.html#download">Download the app ↗</a></aside><main id="main" class="reading-main">${content}</main></div>
<footer class="site-footer wrap"><div><a class="brand" href="index.html">easy-stock<span class="brand-dot">.</span></a><p>Research with a thesis. Revisit it with evidence.</p></div><div class="footer-links"><a href="https://github.com/jundizhou/easy-stock/blob/main/LICENSE">License ↗</a><a href="https://github.com/jundizhou/easy-stock/issues/new/choose">Feedback ↗</a></div><p class="disclaimer">For research and information organization. AI output and third-party data can be incomplete, delayed, or wrong. Not investment advice or a promise of returns.</p></footer></body></html>\n`;
}

const reportContent = `<p class="eyebrow">AN ENGLISH READING EXAMPLE</p><h1>${escape(report.company)}<br><span style="color:var(--green)">A thesis you can inspect.</span></h1>
<div class="notice"><strong>Fictional company. Synthetic evidence.</strong> All names, numbers, and source excerpts below were created for this demonstration. This is an editorial illustration of a research workflow, not a live report, model benchmark, or released English app interface.</div>
<div class="report-meta"><span>${escape(report.symbol)} · not a listed ticker</span><span>${escape(report.purpose)} / ${escape(report.horizon)}</span><span>Example snapshot: ${escape(report.snapshot)}</span></div>
<section class="report-thesis" id="thesis"><p class="eyebrow">CORE JUDGMENT · RESEARCH INFERENCE</p><h2>${escape(report.headline)}</h2><p>${escape(report.thesis)} ${ref('s1')} ${ref('s2')} ${ref('s3')}</p></section>
<div class="report-columns"><section><h3 class="positive">What supports the thesis</h3>${report.support.map(item => `<p><span class="evidence-kind positive">${escape(item.kind)}</span><br>${escape(item.text)} ${ref(item.source)}</p>`).join('')}</section><section><h3 class="caution">What weakens the thesis</h3>${report.counter.map(item => `<p><span class="evidence-kind caution">${escape(item.kind)}</span><br>${escape(item.text)} ${ref(item.source)}</p>`).join('')}</section></div>
<section id="reasoning"><h2>Separate fact, inference, and unknown.</h2><div class="table-scroll"><table><thead><tr><th>Type</th><th>What the report says</th><th>Basis</th></tr></thead><tbody>${report.interpretations.map(item => `<tr><td>${escape(item.label)}</td><td>${escape(item.text)}</td><td>${item.sources.map(ref).join(' ')}</td></tr>`).join('')}</tbody></table></div></section>
<section id="conditions"><h2>What would change the view?</h2>${report.conditions.map(item => `<h3>${escape(item.type)}</h3><p><strong>${escape(item.question)}</strong><br>${escape(item.check)}</p>`).join('')}</section>
<section id="evidence"><h2>Open the underlying evidence.</h2><p>Each source below is synthetic. Open an entry to see its excerpt, publication time, capture time, and limits. A source date and a capture date describe different things.</p>${report.sources.map(item => `<details class="source-card" id="source-${escape(item.id)}"><summary>${escape(item.id.toUpperCase())} / ${escape(item.title)}</summary><div><p class="source-meta">TYPE: ${escape(item.type)}<br>PUBLISHED: ${escape(item.published)}<br>CAPTURED: ${escape(item.captured)}</p><blockquote>${escape(item.excerpt)}</blockquote><p><strong>Limits:</strong> ${escape(item.limit)}</p><p class="source-meta">No external document exists for this synthetic excerpt.</p></div></details>`).join('')}</section>
<h2>What this example cannot establish</h2><p>There is no real company behind DEMO.A. The example cannot establish investment merit, expected returns, current market conditions, or model accuracy. It shows how a research conclusion can be read alongside opposing evidence and explicit unknowns.</p><div class="report-next"><a class="button primary" href="quick-start.html">Run your first research task →</a><a class="button secondary" href="sample-report.md" download>Download the sample as Markdown ↓</a></div>`;
await writeFile(path.join(source, 'sample-report.html'), shell('A fictional research report', reportContent, 'sample'));

const markdownReport = `# ${report.company}: a fictional research report\n\n> All companies, numbers, and source excerpts in this report are synthetic. This is an editorial reading example, not a live report, model benchmark, or released English interface.\n\n- Symbol: ${report.symbol} (not a listed ticker)\n- Purpose: ${report.purpose}\n- Horizon: ${report.horizon}\n- Example snapshot: ${report.snapshot}\n\n## ${report.headline}\n\n${report.thesis} [S1, S2, S3]\n\n## Supporting evidence\n\n${report.support.map(x => `- **${x.kind}:** ${x.text} [${x.source.toUpperCase()}]`).join('\n')}\n\n## Opposing evidence\n\n${report.counter.map(x => `- **${x.kind}:** ${x.text} [${x.source.toUpperCase()}]`).join('\n')}\n\n## Fact, inference, and unknown\n\n${report.interpretations.map(x => `- **${x.label}:** ${x.text} [${x.sources.map(s => s.toUpperCase()).join(', ')}]`).join('\n')}\n\n## What would change the view?\n\n${report.conditions.map(x => `### ${x.type}\n\n**${x.question}** ${x.check}`).join('\n\n')}\n\n## Synthetic source excerpts\n\n${report.sources.map(x => `### ${x.id.toUpperCase()}: ${x.title}\n\n- Type: ${x.type}\n- Published: ${x.published}\n- Captured: ${x.captured}\n\n> ${x.excerpt}\n\n**Limits:** ${x.limit}\n\nNo external document exists for this synthetic excerpt.`).join('\n\n')}\n\n## Limits of the example\n\nThere is no real company behind DEMO.A. This example cannot establish investment merit, expected returns, current market conditions, or model accuracy. It shows how to inspect a research thesis, its counterevidence, and its unknowns.\n`;
await writeFile(path.join(source, 'sample-report.md'), markdownReport);

const guide = await readFile(path.join(root, 'docs/quick-start.en.md'), 'utf8');
if (!guide.includes(`**${release.tag}**`)) throw new Error('Quick start and release-baseline.json must use the same verified version.');
const landing = await readFile(path.join(source, 'index.html'), 'utf8');
for (const asset of release.assets) {
  if (!landing.includes(asset)) throw new Error(`Landing page is missing verified download ${asset}`);
}
const guideHTML = renderToStaticMarkup(h(ReactMarkdown, {
  remarkPlugins: [remarkGfm],
  components: {
    h2: ({children}) => h('h2', {id: slug(textContent(children))}, children),
    h3: ({children}) => h('h3', {id: slug(textContent(children))}, children),
    table: ({children}) => h('div', {className: 'table-scroll'}, h('table', null, children)),
    a: ({href,children}) => h('a', {href: href === 'product-hunt/sample-report.md' ? 'sample-report.html' : href}, children),
  },
}, guide));
await writeFile(path.join(source, 'quick-start.html'), shell('Your first research task', `<p class="eyebrow">ENGLISH QUICK START · VERIFIED AGAINST ${escape(release.tag)}</p>` + guideHTML, 'guide'));

const timestamp = (seconds, separator = '.') => `00:${String(Math.floor(seconds / 60)).padStart(2,'0')}:${String(seconds % 60).padStart(2,'0')}${separator}000`;
const captions = scenes.flatMap(scene => scene.captions);
const vtt = 'WEBVTT\n\n' + captions.map(c => `${timestamp(c.start)} --> ${timestamp(c.end)}\n${c.text}\n`).join('\n');
const srt = captions.map((c,i) => `${i+1}\n${timestamp(c.start, ',')} --> ${timestamp(c.end, ',')}\n${c.text}\n`).join('\n');
await mkdir(path.join(source, 'assets'), {recursive:true});
await writeFile(path.join(source,'assets/demo.en.vtt'),vtt);
await writeFile(path.join(source,'assets/demo.en.srt'),srt);
await copyFile(path.join(root,'frontend/public/easy-stock-mark-180.png'),path.join(source,'assets/logo.png'));
// Use an existing bundled font; no request to a font CDN.
const fontDirectory = path.join(root,'node_modules/@fontsource/inter/files');
const fontFiles = await readdir(fontDirectory);
for (const weight of [400,500,600]) {
  const font = fontFiles.find(name => name === `inter-latin-${weight}-normal.woff2`);
  if (!font) throw new Error(`Missing Inter font weight ${weight}; run npm ci first.`);
  await copyFile(path.join(fontDirectory,font),path.join(source,`assets/inter-latin-${weight}.woff2`));
}
await copyFile(path.join(root,'node_modules/@fontsource/inter/LICENSE'),path.join(source,'assets/inter-OFL.txt'));

const transcript = `<p class="eyebrow">75-SECOND SCREENSHOT WALKTHROUGH</p><h1>Follow the research.</h1><div class="notice">This video uses existing product screenshots from different dates and a separate fictional English report. It is not a continuous recording of one stock analysis. The desktop app remains primarily Chinese. Captions are burned into the MP4 and are also available as <a href="assets/demo.en.vtt">WebVTT</a> and <a href="assets/demo.en.srt">SRT</a>.</div>${scenes.map(scene => `<h2><span class="transcript-time">${String(Math.floor(scene.start/60)).padStart(2,'0')}:${String(scene.start%60).padStart(2,'0')}</span> ${escape(scene.chapter)}</h2>${scene.captions.map(c => `<p>${escape(c.text)}</p>`).join('')}<p class="source-meta">Visual: ${escape(scene.note)}.</p>`).join('')}<div class="report-next"><a class="button primary" href="index.html#demo">Watch the walkthrough →</a><a class="button secondary" href="sample-report.html">Explore the sample →</a></div>`;
await writeFile(path.join(source,'transcript.html'),shell('Walkthrough transcript',transcript,'transcript'));

const excludedFromSite = new Set(['README.md', 'launch-copy.md', 'demo-scenes.json', 'release-baseline.json', 'sample-report.json']);
await rm(output, {recursive: true, force: true});
await mkdir(output,{recursive:true});
await cp(source,output,{recursive:true,filter: src => !excludedFromSite.has(path.basename(src))});
await writeFile(path.join(output,'.nojekyll'),'');
// Source HTML works when served from the repository. Rewrite its shared image
// references for a deployable directory containing only the launch website.
for (const entry of await readdir(source)) {
  if (!entry.endsWith('.html')) continue;
  const contents = await readFile(path.join(source,entry),'utf8');
  for (const match of contents.matchAll(/(?:src|href)="\.\.\/assets\/([^"?#]+)"/g)) {
    await copyFile(path.join(root,'docs/assets',match[1]),path.join(output,'assets',match[1]));
  }
  await writeFile(path.join(output,entry),contents.replaceAll('../assets/','assets/'));
}
for (const scene of scenes) {
  if (!scene.image.startsWith('docs/assets/')) continue;
  await copyFile(path.join(root,scene.image),path.join(output,'assets',path.basename(scene.image)));
}
console.log(`Static site: ${output}`);
console.log('Preview: python3 -m http.server 20121 --bind 127.0.0.1 --directory .runtime/product-hunt-site');
