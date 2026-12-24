// Create an explicitly labeled screenshot walkthrough, not a live app recording.
// Requires Playwright + Chrome, and ffmpeg or Python imageio-ffmpeg (see launch README).
import { readFile, writeFile, mkdir, copyFile, stat } from 'node:fs/promises';
import { createServer } from 'node:http';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const source = path.join(root,'docs/product-hunt');
const site = path.join(root,'.runtime/product-hunt-site');
const frames = path.join(root,'.runtime/product-hunt-frames');
await mkdir(frames,{recursive:true});
const playwright = await import(pathToFileURL(path.join(root,'.runtime/product-hunt-tools/node_modules/playwright/index.mjs')).href);
const scenes = JSON.parse(await readFile(path.join(source,'demo-scenes.json'),'utf8'));
const escape = value => String(value).replace(/[&<>"']/g,char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
const mime = {'.html':'text/html','.css':'text/css','.js':'text/javascript','.png':'image/png','.jpg':'image/jpeg','.webp':'image/webp','.woff2':'font/woff2','.mp4':'video/mp4','.vtt':'text/vtt'};
const server = createServer(async (request,response) => {
  try {
    const relative = decodeURIComponent(new URL(request.url,'http://localhost').pathname).replace(/^\/+/, '') || 'index.html';
    const target = path.resolve(site,relative);
    if (!target.startsWith(site + path.sep)) throw new Error('Outside site');
    response.writeHead(200,{'Content-Type':mime[path.extname(target)] || 'application/octet-stream'});
    response.end(await readFile(target));
  } catch {response.writeHead(404);response.end('Not found');}
});
await new Promise(resolve => server.listen(0,'127.0.0.1',resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
const browser = await playwright.chromium.launch({channel:'chrome',headless:true});
const context = await browser.newContext({viewport:{width:960,height:700},deviceScaleFactor:1});
try {
  const page = await context.newPage();
  await page.goto(`${origin}/sample-report.html`,{waitUntil:'networkidle'});
  await page.addStyleTag({content:'.site-header,.reading-sidebar,.site-footer,.skip-link{display:none!important}.reading-layout{display:block;width:calc(100% - 50px);padding:0 0 40px}.reading-main{max-width:none}.reading-main>h1,.reading-main>.eyebrow,.reading-main>.notice,.reading-main>.report-meta{display:none!important}html{scroll-behavior:auto!important}'});
  const screenshots = new Map();
  for (const [key,selector] of [['sample-overview','#thesis'],['sample-evidence','#evidence'],['sample-conditions','#conditions']]) {
    await page.evaluate(() => {document.querySelector('#source-s1').open = true;});
    await page.locator(selector).scrollIntoViewIfNeeded();
    await page.evaluate(selector => {
      const bounds = document.querySelector(selector).getBoundingClientRect();
      window.scrollTo(0,window.scrollY+bounds.top-18);
    },selector);
    screenshots.set(key,await page.screenshot());
  }

  const stage = await context.newPage();
  await stage.setViewportSize({width:1600,height:900});
  const fontData = await readFile(path.join(source,'assets/inter-latin-400.woff2'));
  const css = `@font-face{font-family:Inter;src:url(data:font/woff2;base64,${fontData.toString('base64')})}*{box-sizing:border-box}body{margin:0;background:#f6f5ef;color:#202822;font-family:Inter,-apple-system,sans-serif}.stage{width:1600px;height:900px;overflow:hidden;position:relative}.top{position:absolute;top:35px;left:58px;right:58px;display:flex;justify-content:space-between;align-items:center;border-bottom:1px solid #d4d9ce;padding-bottom:20px}.brand{display:flex;align-items:center;gap:12px;font-size:25px;letter-spacing:-1px}.brand img{width:34px;height:34px}.top-note{font:12px monospace;letter-spacing:1.2px;color:#626b63}.copy{position:absolute;left:60px;top:186px;width:412px}.chapter{font:12px monospace;color:#b65d3a;letter-spacing:1.5px;margin:0 0 26px}.copy h1{font:47px/1.12 Inter,sans-serif;letter-spacing:-2px;margin:0 0 29px;white-space:pre-line}.copy p{font-size:17px;line-height:1.8;color:#626b63;max-width:370px}.count{font:12px monospace;letter-spacing:1px;color:#2a6650;margin-top:42px}.screen{position:absolute;left:528px;right:60px;top:144px;height:560px;border:1px solid #cdd5c8;border-radius:7px;background:#fffefa;overflow:hidden;box-shadow:0 12px 24px #20302008;display:flex;align-items:center;justify-content:center}.screen img{max-width:100%;max-height:100%;object-fit:contain}.visual-note{position:absolute;top:716px;left:530px;right:60px;font:11px/1.5 Inter,sans-serif;color:#626b63}.caption{position:absolute;left:60px;right:60px;bottom:33px;min-height:86px;display:flex;align-items:center;justify-content:center;padding:20px 32px;background:#202822;border-radius:5px;color:#fffefa;text-align:center;font-size:22px;line-height:1.55}.bottom-note{position:absolute;left:60px;bottom:135px;font:10px monospace;letter-spacing:.7px;color:#626b63}`;
  const logo = (await readFile(path.join(source,'assets/logo.png'))).toString('base64');
  const concat = [];
  let number = 0;
  for (let index=0;index<scenes.length;index++) {
    const scene = scenes[index];
    const screenshot = screenshots.get(scene.image) || await readFile(path.join(root,scene.image));
    const imageType = scene.image.endsWith('.webp') ? 'image/webp' : scene.image.endsWith('.jpg') ? 'image/jpeg' : 'image/png';
    for (const caption of scene.captions) {
      const html = `<!doctype html><meta charset="utf-8"><style>${css}</style><div class="stage"><header class="top"><div class="brand"><img src="data:image/png;base64,${logo}" alt="">easy-stock<span style="color:#d65b34">.</span></div><div class="top-note">AI RESEARCH / CHINA A-SHARES</div></header><section class="copy"><div class="chapter">${escape(scene.chapter)}</div><h1>${escape(scene.title)}</h1><p>${escape(scene.description)}</p><div class="count">${String(index+1).padStart(2,'0')} / 06 · SCREENSHOT WALKTHROUGH</div></section><div class="screen"><img src="data:${imageType};base64,${screenshot.toString('base64')}" alt=""></div><p class="visual-note">${escape(scene.note)}</p><div class="bottom-note">FOLLOW THE THESIS · INSPECT THE EVIDENCE</div><div class="caption">${escape(caption.text)}</div></div>`;
      await stage.setContent(html,{waitUntil:'load'});
      await stage.evaluate(() => document.fonts.ready);
      const name = `frame-${String(number++).padStart(2,'0')}.png`;
      await stage.screenshot({path:path.join(frames,name)});
      concat.push(`file '${name}'\nduration ${caption.end-caption.start}`);
    }
  }
  concat.push(`file 'frame-${String(number-1).padStart(2,'0')}.png'`);
  await writeFile(path.join(frames,'concat.txt'),concat.join('\n')+'\n');
  await stage.setContent(`<!doctype html><meta charset="utf-8"><style>${css}</style><div class="stage"><header class="top"><div class="brand"><img src="data:image/png;base64,${logo}" alt="">easy-stock<span style="color:#d65b34">.</span></div><div class="top-note">75-SECOND WALKTHROUGH</div></header><section class="copy"><div class="chapter">AI RESEARCH / CHINA A-SHARES</div><h1>Understand the market.\nInspect the evidence.</h1><p>Follow a research thesis, its counterarguments, and the sources behind it.</p><div class="count">ENGLISH CAPTIONS · CHINESE APP UI</div></section><div class="screen"><img src="data:image/png;base64,${screenshots.get('sample-overview').toString('base64')}" alt=""></div><p class="visual-note">Fictional English reading preview · not an app interface</p><div class="caption">Explore easy-stock in 75 seconds <span style="margin-left:26px">▶</span></div></div>`);
  await stage.evaluate(() => document.fonts.ready);
  await stage.screenshot({path:path.join(source,'assets/demo-poster.jpg'),type:'jpeg',quality:90});
} finally {
  await context.close();await browser.close();await new Promise(resolve=>server.close(resolve));
}

let ffmpeg = process.env.EASY_STOCK_FFMPEG;
if (!ffmpeg) {
  const python = path.join(root,'.runtime/product-hunt-tools/venv/bin/python');
  const result = spawnSync(python,['-c','import imageio_ffmpeg;print(imageio_ffmpeg.get_ffmpeg_exe())'],{encoding:'utf8'});
  if (result.status !== 0) throw new Error('Install imageio-ffmpeg as documented, or set EASY_STOCK_FFMPEG.');
  ffmpeg = result.stdout.trim();
}
const video = path.join(source,'assets/easy-stock-demo.mp4');
const result = spawnSync(ffmpeg,['-hide_banner','-loglevel','warning','-y','-f','concat','-safe','0','-i',path.join(frames,'concat.txt'),'-vf','fps=24,format=yuv420p','-t','75','-c:v','libx264','-preset','medium','-crf','22','-movflags','+faststart',video],{stdio:'inherit'});
if (result.status !== 0) throw new Error('Video encoding failed.');
await copyFile(video,path.join(site,'assets/easy-stock-demo.mp4'));
await copyFile(path.join(source,'assets/demo-poster.jpg'),path.join(site,'assets/demo-poster.jpg'));
console.log(`Created 75-second MP4 (${((await stat(video)).size/1e6).toFixed(1)} MB): ${video}`);
