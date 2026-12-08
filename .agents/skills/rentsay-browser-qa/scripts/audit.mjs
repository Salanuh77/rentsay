#!/usr/bin/env node
// Public, read-only Chrome DevTools audit. No browser profiles or saved account sessions are reused.
import {createRequire} from 'node:module';
import {mkdir,writeFile} from 'node:fs/promises';
import {resolve,join} from 'node:path';
import {parseArgs} from 'node:util';

const {values} = parseArgs({options:{url:{type:'string',default:'http://localhost:3000'},out:{type:'string',default:'.local/browser-audit'},screenshots:{type:'boolean',default:false},channel:{type:'string',default:'chrome'}}});
const root=process.cwd(), destination=resolve(root,values.out);
const origin=new URL(values.url);
if(!['http:','https:'].includes(origin.protocol)||origin.username||origin.password) throw Error('Supply a public HTTP origin without credentials.');
const {chromium}=createRequire(resolve(root,'web/package.json'))('@playwright/test');
await mkdir(destination,{recursive:true});
const browser=await chromium.launch({channel:values.channel,headless:true});
const summary={browser:browser.version(),origin:origin.origin,checked:new Date().toISOString(),pages:[],findings:[]};
function publicPath(raw){try{const u=new URL(raw);return u.origin===origin.origin?u.pathname:u.hostname}catch{return '(browser)'}}
try {
 const publicAPI=await browser.newContext();
 const index=await publicAPI.request.get(new URL('/api/landlords?limit=1',origin).href);
 if(index.status()!==200) throw Error('Directory lookup failed before navigation');
 const first=(await index.json()).items[0];await publicAPI.close();
 const routes=[['home','/'],['directory','/discover'],['atlas','/atlas'],['advertise','/advertise'],['photo-directory','/properties?has_photo=1'],['coverage','/coverage'],['state-sources','/coverage/MD'],['contribute','/contribute'],['empty','/discover?q=rent-say-unmatched-9z61'],['account','/account'],['request','/requests?kind=profile']];
 routes.push(['california','/discover?state=CA'],['companies','/discover?group=companies']);
 const photographed=await fetch(new URL('/api/properties?has_photo=1&limit=1',origin));
 if(photographed.ok){
   const photo=(await photographed.json()).items?.[0];
   if(photo)routes.push(['photographed-property','/properties/'+photo.id]);
   if(photo?.album_landlord_id)routes.push(['landlord-photo-album','/landlords/'+photo.album_landlord_id+'/photos']);
 }
 if(first) routes.push(['profile','/landlords/'+first.id],['review','/landlords/'+first.id+'/review']);
 if(first){
   const response=await fetch(new URL('/api/landlords/'+first.id,origin));
   if(response.ok){const [property]=((await response.json()).properties||[]);if(property)routes.push(['property','/properties/'+property.id])}
 }
 for(const width of [320,768,1365]){
  const ctx=await browser.newContext({viewport:{width,height:850},reducedMotion:'reduce'});
  for(const [label,path] of routes){
   const page=await ctx.newPage();const cdp=await ctx.newCDPSession(page);
   const exceptions=[],failed=[],httpErrors=[],issues=[];
   await Promise.all(['Runtime.enable','Network.enable','Performance.enable','Accessibility.enable','Log.enable','Audits.enable'].map(m=>cdp.send(m)));
   const requests=new Map();
   cdp.on('Network.requestWillBeSent',e=>requests.set(e.requestId,publicPath(e.request.url)));
   cdp.on('Network.loadingFailed',e=>{if(!e.canceled)failed.push({path:requests.get(e.requestId),reason:e.errorText})});
   cdp.on('Network.responseReceived',e=>{if(e.response.status>=400)httpErrors.push({path:publicPath(e.response.url),status:e.response.status})});
   cdp.on('Runtime.exceptionThrown',e=>exceptions.push(e.exceptionDetails.exception?.description?.split('\n')[0]||e.exceptionDetails.text));
   cdp.on('Audits.issueAdded',e=>issues.push(e.issue.code));
   try{
    const res=await page.goto(new URL(path,origin).href,{waitUntil:'domcontentloaded',timeout:20000});
    await page.locator('main h1').waitFor({timeout:8000});
    await page.evaluate(()=>document.fonts.ready);
    const layout=await cdp.send('Page.getLayoutMetrics');
    const tree=await cdp.send('Accessibility.getFullAXTree');
    const perf=await cdp.send('Performance.getMetrics');
    const dom=await page.evaluate(()=>({width:innerWidth,content:document.documentElement.scrollWidth,heading:document.querySelectorAll('main h1').length,lang:document.documentElement.lang,unnamedButtons:[...document.querySelectorAll('button')].filter(b=>b.getClientRects().length&&!b.textContent.trim()&&!b.getAttribute('aria-label')&&!b.getAttribute('aria-labelledby')&&!b.title).length}));
    const record={label,width,status:res.status(),...dom,layoutWidth:layout.cssContentSize.width,mainLandmarks:tree.nodes.filter(n=>!n.ignored&&n.role?.value==='main').length,metrics:Object.fromEntries(perf.metrics.filter(m=>['Nodes','LayoutCount','TaskDuration','JSHeapUsedSize'].includes(m.name)).map(m=>[m.name,m.value])),exceptions,failed,httpErrors,issues:[...new Set(issues)]};
    summary.pages.push(record);
    const problems=[];
    if(res.status()!==200)problems.push('unexpected HTTP '+res.status());
    if(dom.content>width+1)problems.push('horizontal overflow '+dom.content);
    if(dom.heading!==1||record.mainLandmarks!==1||!dom.lang)problems.push('missing page structure');
    if(dom.unnamedButtons)problems.push('unnamed visible button');
    if(exceptions.length)problems.push('uncaught JavaScript');
    if(httpErrors.some(x=>x.path.startsWith('/')&&!(x.path==='/api/auth/me'&&x.status===401)))problems.push('first-party HTTP error');
    if(failed.some(x=>x.path?.startsWith('/')))problems.push('failed first-party request');
    if(problems.length)summary.findings.push({label,width,problems});
    if(values.screenshots){
      await page.evaluate(async () => {
        const visiblePhotos = [...document.querySelectorAll('.photoFrame img')].filter(img => {
          const box = img.getBoundingClientRect();
          return box.width > 0 && box.bottom > 0 && box.top < innerHeight;
        });
        await Promise.race([
          Promise.allSettled(visiblePhotos.map(img => img.decode())),
          new Promise(resolve => setTimeout(resolve, 5000)),
        ]);
      });
      await page.screenshot({path:join(destination,label+'-'+width+'.png')});
    }
   }catch(error){summary.findings.push({label,width,problems:[String(error.message).split('\n')[0]]})}
   finally{await cdp.detach();await page.close()}
  }
  await ctx.close();
 }
}finally{
 await browser.close();
 await writeFile(join(destination,'report.json'),JSON.stringify(summary,null,2)+'\n');
}
console.log(JSON.stringify({browser:summary.browser,pages:summary.pages.length,findings:summary.findings},null,2));
if(summary.findings.length)process.exitCode=1;
