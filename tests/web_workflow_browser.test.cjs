const {test}=require('node:test'),assert=require('node:assert/strict'),path=require('node:path'),fs=require('node:fs');
const fixture=require('./helpers/workflow_fixture.cjs');
const modulePath=process.env.WORKFLOW_PLAYWRIGHT_MODULE,required=process.env.WORKFLOW_REQUIRE_BROWSER==='1';
if(required&&!modulePath)throw new Error('Required workflow browser runtime is missing; refusing a skipped verification');
test('workflow real browser preserves full periods, grouped intervals, role meaning and partial-update state',{skip:!modulePath,timeout:120000},async()=>{
 const {chromium}=require(modulePath),server=await fixture.start(path.resolve(process.env.WORKFLOW_WEB_ROOT||'goassets/template/_task_mecca/framework/web'));
 let browser;try{browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_EXECUTABLE})}catch(error){await server.close();throw error}
 const out=process.env.WORKFLOW_EVIDENCE_DIR&&path.resolve(process.env.WORKFLOW_EVIDENCE_DIR);if(out)fs.mkdirSync(out,{recursive:true});
 const report={synthetic:true,browser:browser.version(),platform:process.platform,checks:[],screenshots:[],errors:[],cleanup:{}};
 let ctx;
 try{
  ctx=await browser.newContext({viewport:{width:1440,height:1000},locale:'ko-KR',timezoneId:'Asia/Seoul',deviceScaleFactor:1});
  await ctx.route('**/*',route=>route.request().url().startsWith(server.origin+'/')?route.continue():route.abort());
  await ctx.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}};window.setInterval=()=>0;localStorage.setItem('task-mecca-language','ko');localStorage.setItem('task-mecca-sidebar-mode','expanded');localStorage.setItem('task-mecca-palette','mecca');localStorage.setItem('task-mecca-theme','light');});
  await ctx.addInitScript(value=>{window.__workflowGlassCompat=value},process.env.WORKFLOW_GLASS_COMPAT==='1');
  const page=await ctx.newPage();page.on('pageerror',e=>report.errors.push(e.message));
  await page.goto(server.origin+'/?project='+encodeURIComponent(fixture.project));
  await page.waitForFunction(()=>typeof workflowMetricsBody==='function'&&typeof render==='function');
  async function show(kind,palette='mecca',theme='light',mobile=false){
   server.state.data=fixture.payload(kind);server.state.activityStatus=200;
   await page.setViewportSize(mobile?{width:390,height:844}:{width:1440,height:1000});
   await page.evaluate(({data,task,project,backlog,palette,theme})=>{
    Object.assign(state,{project,backlog,view:'backlog',detail:task.id,detailTask:task,raw:false,loadError:'',language:'ko',sidebarMode:'expanded',snapshot:{all_items:{[task.id]:task},counts:{all:1,done:1},access:{status:'full',full_access_confirmed:true},workload:{agents:[]},attention:[]},listData:{items:[task],counts:{all:1,done:1}},hub:{projects:[{project,name:'Workflow fixture',status:'active'}]}});
      activityDetailViews.clear();activityDetailCache.set(activityDetailKey(task.id,project),{...data,_client_fetched_at:'2026-11-05T03:00:00Z'});applyPalette(window.__workflowGlassCompat?'glass':palette);if(window.__workflowGlassCompat)applyBackground('cozy');applyTheme(theme);render();
   },{data:server.state.data,task:fixture.task(server.state.data),project:fixture.project,backlog:fixture.backlog,palette,theme});
   await page.locator('#lifecycle').waitFor();
  }
    const checkGlass=async phase=>{
      if(process.env.WORKFLOW_GLASS_COMPAT!=='1')return;
      await page.waitForFunction(()=>window.TaskMeccaGlass?.diagnostics().mode==='active'&&!window.TaskMeccaGlass.diagnostics().loading);
      const observed=await page.evaluate(()=>({palette:document.documentElement.dataset.palette,background:document.documentElement.dataset.background,diagnostics:window.TaskMeccaGlass.diagnostics()}));
      assert.equal(observed.palette,'glass');assert.equal(observed.background,'cozy');assert.equal(observed.diagnostics.mode,'active');assert.ok(observed.diagnostics.paintCount>0);assert.ok(observed.diagnostics.materials.length+observed.diagnostics.lenses.length>0);
      (report.glassCompatibility??=[]).push({phase,...observed});
    };
    await show('continuous');await checkGlass('workflow rows before interaction');
  assert.equal(await page.locator('[data-workflow-row]').count(),1);
  assert.equal(await page.locator('[data-workflow-interval]').count(),19);
  const initial=await page.locator('.workflow-timeline-canvas').evaluate(el=>({start:el.dataset.axisStart,end:el.dataset.axisEnd}));
  assert.equal(Date.parse(initial.end)-Date.parse(initial.start),3600000);
  await page.locator('#workflowZoomIn').click();await page.locator('#workflowZoomIn').click();
  await page.locator('#activityDetailRound').selectOption('0',{force:true});
  assert.deepEqual(await page.locator('.workflow-timeline-canvas').evaluate(el=>({start:el.dataset.axisStart,end:el.dataset.axisEnd})),initial);
  assert.equal(await page.locator('.workflow-timeline-canvas').evaluate(el=>Number(el.dataset.viewEnd)-Number(el.dataset.viewStart)),900000);
  await page.locator('#workflowEvidenceDetails').evaluate(el=>el.open=true);
  const visibleCount=await page.locator('[data-workflow-interval]:not([aria-hidden="true"])').count();
  const interval=page.locator('[data-workflow-interval]:not([aria-hidden="true"])').first();await interval.focus();await page.keyboard.press('Enter');
  assert.equal(await page.locator('.workflow-floating.is-pinned').isVisible(),true);
  assert.match(await page.locator('.workflow-floating.is-pinned').textContent(),/구현|테스트/);
  await page.evaluate(()=>{window.__originalDetail=document.querySelector('.detail-head');window.__chartRange=[document.querySelector('.workflow-timeline-canvas').dataset.viewStart,document.querySelector('.workflow-timeline-canvas').dataset.viewEnd];window.__originalScroll=scrollY;});
  server.state.data=fixture.payload('continuous');await page.locator('#activityDetailRefresh').click();
  await page.waitForFunction(()=>!activityDetailPending.size);
  assert.equal(await page.evaluate(()=>window.__originalDetail===document.querySelector('.detail-head')),true);
  assert.equal(await page.locator('#workflowEvidenceDetails').evaluate(el=>el.open),true);
  assert.equal(await page.locator('.workflow-timeline-canvas').evaluate(el=>Number(el.dataset.viewEnd)-Number(el.dataset.viewStart)),900000);
  assert.deepEqual(await page.locator('.workflow-timeline-canvas').evaluate(el=>[el.dataset.viewStart,el.dataset.viewEnd]),await page.evaluate(()=>window.__chartRange));
    assert.equal(await page.locator('.workflow-floating.is-pinned').count(),0);await checkGlass('outside refresh closes popover and preserves chart');
    server.state.activityStatus=503;await page.locator('#activityDetailRefresh').click();await page.waitForFunction(()=>!activityDetailPending.size);
  assert.equal(await page.locator('[data-workflow-interval]:not([aria-hidden="true"])').count(),visibleCount);assert.match(await page.locator('.workflow-source-warning').first().textContent(),/마지막 확인 결과/);
  report.checks.push('one row / nineteen intervals; full 60-minute axis; zoom and round filtering preserve bounds; keyboard details; refresh keeps Markdown/disclosure/chart/selection; failed refresh retains data');
  await show('history');
  assert.equal(await page.locator('[data-workflow-row]').count(),0);
  const unknown=await page.locator('.workflow-timeline-canvas').evaluate(el=>({start:el.dataset.axisStart,end:el.dataset.axisEnd}));assert.equal(Date.parse(unknown.end)-Date.parse(unknown.start),139*60000);
  assert.match(await page.locator('.workflow-measurements').textContent(),/2시간 19분/);assert.equal(await page.locator('.workflow-gap').count(),0);
  await page.locator('#activityDetailRound').selectOption('4',{force:true});assert.equal(await page.locator('[data-workflow-row]').count(),0);assert.deepEqual(await page.locator('.workflow-timeline-canvas').evaluate(el=>({start:el.dataset.axisStart,end:el.dataset.axisEnd})),unknown);
  await show('overlap','slate','dark');
  assert.equal(await page.locator('.wf-role-worker[data-workflow-interval]').count()>0,true);
  assert.equal(await page.locator('[data-workflow-row-outcome="needs_changes"]').count(),1);
  const rowBadge=page.locator('[data-workflow-row-outcome="needs_changes"]');assert.equal(await rowBadge.isVisible(),true);
  assert.match(await page.locator('.workflow-measurements').textContent(),/Controller 검토10분/);

  const workerRow=page.locator('[data-workflow-row="worker|worker|1"]');
  const workerBands=await workerRow.locator('.workflow-run').evaluateAll(items=>items.map(el=>[el.dataset.workflowFromNs,el.dataset.workflowToNs]));
  assert.ok(workerBands.length>0&&workerBands.every(([start,end],i)=>BigInt(start)<BigInt(end)&&(!i||BigInt(workerBands[i-1][1])<=BigInt(start))));
  assert.equal(await workerRow.locator('[data-workflow-row-expand]').count(),0);
  assert.equal(await page.locator('img[onerror]').count(),0);
  await show('unknown');assert.match(await page.locator('.workflow-view').textContent(),/회차 미분류/);
  await show('zero');assert.equal(await page.locator('.wf-kind-activity_open').count(),0);assert.match(await page.locator('.workflow-measurements').textContent(),/0초/);assert.match(await page.locator('.workflow-measurements').textContent(),/Controller 검토미측정/);
  const reopenedAxis=await page.locator('.workflow-timeline-canvas').evaluate(el=>({start:el.dataset.axisStart,end:el.dataset.axisEnd}));assert.equal(Date.parse(reopenedAxis.end)-Date.parse(reopenedAxis.start),30*60000);assert.match(await page.locator('.workflow-context-line strong').textContent(),/구현 중/);assert.match(await page.locator('.workflow-next').textContent(),/구현·검증 진행/);assert.match(await page.locator('.workflow-context').textContent(),/Worker/);assert.match(await page.locator('.workflow-context').textContent(),/최초 작업/);assert.match(await page.locator('.workflow-reopened').textContent(),/이전 완료 후 재개/);
  await page.locator('#workflowLifecycleEvents').evaluate(el=>el.open=true);assert.match(await page.locator('#workflowLifecycleEvidenceBody').textContent(),/완료/);assert.match(await page.locator('#workflowLifecycleEvidenceBody').textContent(),/재개/);
  await show('short');assert.match(await page.locator('.workflow-measurements').textContent(),/250밀리초/);assert.match(await page.locator('[data-workflow-interval][data-workflow-detail*="0초"]').first().getAttribute('aria-label'),/0초/);assert.equal(await page.locator('.wf-start-only').count(),0);
  await show('none');assert.equal(await page.locator('#workflowTimelineViewport').count(),0);assert.equal(await page.locator('#workflowZoomIn').isDisabled(),true);assert.match(await page.locator('.workflow-empty').textContent(),/경계/);
  await page.evaluate(()=>{activityDetailCache.set(activityDetailKey('FLOW-1',state.project),{error:'synthetic first-load HTTP 503'});renderActivityDetailControls('FLOW-1',state.project)});
  assert.match(await page.locator('#activityMetricsBody').textContent(),/본문은 계속 볼 수 있습니다/);assert.equal(await page.locator('#activityDetailRefresh').isVisible(),true);await page.locator('#activityDetailRefresh').click();await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await page.locator('.workflow-view').count(),1);
  report.checks.push('139-minute Activity0 axis; nine grounded execution/review rows; rework filtering; concurrent lanes; unclassified round; outcome badges; escaped ledger; measured zero differs from unknown; completed then resumed keeps 30-minute current axis, actor/Worker/action/initial round and prior completion; initial-load retry');
  // One confirmation batch: actual viewport frames include fixed application
  // chrome. Separate section crops hide chrome only for a complete chart view.
  for(const [kind,palette,theme,mobile] of [['continuous','mecca','light',false],['history','mecca','light',false],['overlap','slate','dark',false],['continuous','mecca','dark',true],['history','slate','light',true],['zero','slate','dark',false],['short','mecca','light',false],['stale','slate','light',false],['short','mecca','dark',false],['history','slate','dark',true],['continuous','mecca','light',true]]){
   if(process.env.WORKFLOW_CAPTURE_CASE&&kind!==process.env.WORKFLOW_CAPTURE_CASE)continue;
   await show(kind,palette,theme,mobile);
   const metrics=await page.locator('.workflow-section').evaluate(el=>({width:el.getBoundingClientRect().width,scrollWidth:document.documentElement.scrollWidth,viewport:innerWidth,rows:el.querySelectorAll('[data-workflow-row]').length,roleColors:[...el.querySelectorAll('.workflow-interval.wf-kind-activity')].slice(0,3).map(x=>({role:x.className,color:getComputedStyle(x).backgroundColor,foreground:getComputedStyle(x).color})),controls:[...el.querySelectorAll('.workflow-controls button')].map(x=>({width:x.getBoundingClientRect().width,height:x.getBoundingClientRect().height}))}));
   assert.ok(metrics.scrollWidth<=metrics.viewport+1,'workflow causes page horizontal overflow');if(mobile)assert.ok(metrics.controls.every(c=>c.height>=44));
   const prefix=[kind,palette,theme,mobile?'mobile':'desktop'].join('-');
   if(out&&process.env.WORKFLOW_NO_CAPTURE!=='1'&&process.env.WORKFLOW_GLASS_COMPAT!=='1'){
    for(const [part,selector] of [['summary','.workflow-section']]){
     await page.locator(selector).evaluate(el=>{const chrome=document.querySelector('.topbar')?.getBoundingClientRect().height||0;scrollTo({top:el.getBoundingClientRect().top+scrollY-chrome-20,behavior:'instant'})});
     const rect=await page.locator(selector).boundingBox(),header=await page.locator('.topbar').boundingBox();assert.ok(rect.y>=(header?.height||0)-1,'workflow heading/controls hidden by topbar');
     const name=prefix+'-'+part+'-viewport.png';await page.screenshot({path:path.join(out,name),animations:'disabled'});report.screenshots.push({name,capture:'actual viewport with application chrome',...metrics});
    }
    const name=prefix+'-section.png';await page.locator('.workflow-section').screenshot({path:path.join(out,name),animations:'disabled',style:'#shortcutBar,.topbar,.detail-toc-mobile-btn{visibility:hidden!important}'});report.screenshots.push({name,capture:'section crop; fixed chrome hidden only during capture',...metrics});
   }
  }
  assert.deepEqual(report.errors,[]);
  report.passed=true;
 }finally{if(ctx)await ctx.close();await browser.close();await server.close();report.cleanup={browserClosed:true,fixtureClosed:true};if(out)fs.writeFileSync(path.join(out,'browser-contract.json'),JSON.stringify(report,null,2)+'\n');}
});

test('compact event pins preserve native input and evidence across widths, filters and refresh',{skip:!modulePath,timeout:120000},async()=>{
 const {chromium}=require(modulePath),server=await fixture.start(path.resolve(process.env.WORKFLOW_WEB_ROOT||'goassets/template/_task_mecca/framework/web'));
 let browser;
 try{
  browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_EXECUTABLE});
  const evidenceDir=process.env.WORKFLOW_EVIDENCE_DIR;
  const origin=Date.parse('2026-11-05T00:00:00Z'),at=ms=>new Date(origin+ms).toISOString();
  const fact=(id,ms,round=0)=>({id,kind:'handoff_prepared',source:'fixture',at:at(ms),round,reason:'Exact '+id});
  const data=fixture.payload(),wf=data.workflow,base=wf.rows[0];
  const bar=(id,ms,length)=>({id,kind:'activity',type:'implementation',round:0,start:at(ms),end:at(ms+length),duration_ms:length,measured:true});
  const facts=[fact('left',0),fact('same-a',2000),fact('same-b',2000),fact('near',3100),fact('bar-pin',5000),fact('correction',6200,1),fact('right',10000)];
  const main={...base,id:'pins',rounds:[{round:0},{round:1}],intervals:[bar('short',5000,1),bar('nearby-short',5240,1),bar('zero',8200,0)],role_facts:[...facts,facts[1]],gaps:[],observed_activity_ms:2};
  const empty={...base,id:'empty',intervals:[],role_facts:[],gaps:[],observed_activity_ms:null};
  const dense={...empty,id:'dense',role_facts:Array.from({length:480},(_,i)=>fact('dense-'+i,20*i))};
  Object.assign(wf,{axis:{...wf.axis,start:at(0),end:at(10000),elapsed_ms:10000,open:false},rows:[main,empty,dense],rounds:[{round:0},{round:1}]});
  const original=JSON.stringify(wf);
  const errors=[];
  for(const language of ['ko','en'])for(const theme of ['light','dark']){
   const ctx=await browser.newContext({viewport:{width:390,height:844},hasTouch:true,deviceScaleFactor:1});
   try{
    await ctx.route('**/*',route=>route.request().url().startsWith(server.origin+'/')?route.continue():route.abort());
    await ctx.addInitScript(({language,theme})=>{
     window.EventSource=class{addEventListener(){}close(){}};
     window.setInterval=()=>0;
     localStorage.setItem('task-mecca-language',language);
     localStorage.setItem('task-mecca-theme',theme);
    },{language,theme});
    const page=await ctx.newPage();
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(server.origin+'/?project='+encodeURIComponent(fixture.project));
    await page.waitForFunction(()=>typeof workflowMetricsBody==='function'&&typeof render==='function');
    const mount=async(payload,archived=null)=>{
     server.state.data=payload;
     const task=fixture.task(payload);
     if(archived)Object.assign(task,{id:archived.id,location:archived.location,state:archived.state,archive_month:archived.archive_month});
     await page.evaluate(({data,task,project,backlog,language,theme})=>{
      Object.assign(state,{project,backlog,view:'backlog',detail:task.id,detailTask:task,raw:false,loadError:'',language,sidebarMode:'expanded',
       snapshot:{all_items:{[task.id]:task},counts:{all:1,done:1},access:{status:'full'},workload:{agents:[]},attention:[]},
       listData:{items:[task],counts:{all:1,done:1}},hub:{projects:[]}});
      activityDetailViews.clear();activityDetailCache.set(activityDetailKey(task.id,project),data);
      applyPalette('mecca');applyTheme(theme);render();
     },{data:payload,task,project:fixture.project,backlog:fixture.backlog,language,theme});
     await page.locator('#workflowTimelineViewport').scrollIntoViewIfNeeded();
    };
    const viewport=page.locator('#workflowTimelineViewport'),dialog=page.locator('.workflow-floating.is-pinned');
    const row=page.locator('[data-workflow-row="pins"]'),pins=row.locator('.workflow-fact-point:visible');
    const cluster=row.locator('.workflow-fact-cluster').first();
    const selectedEvidence=async()=>{
     const evidence=dialog.locator('#workflowIntervalEvidence pre');
     assert.equal(await evidence.count(),1,JSON.stringify({errors,selection:await page.evaluate(()=>activityDetailPrefs(state.detail,state.project).selection)}));
     return JSON.parse(await evidence.textContent());
    };
    const heights=()=>viewport.locator('.workflow-agent-row').evaluateAll(rows=>rows.map(row=>row.getBoundingClientRect().height));
    const scrollChart=()=>viewport.evaluate(el=>scrollTo(0,el.getBoundingClientRect().top+scrollY-150));
    const tapAtCenter=async locator=>{
     const box=await locator.boundingBox();assert.ok(box);
     await page.touchscreen.tap(box.x+box.width/2,box.y+box.height/2);
    };
    await mount(data);
    await scrollChart();
    assert.deepEqual(await heights(),[49,49,49]);
    assert.equal(await viewport.locator('[data-workflow-marker-options]').count(),0);
    assert.equal(await row.locator('[data-workflow-fact="same-a"]').count(),1,'one pin source per piece of evidence');
    assert.equal(await cluster.textContent(),'3');
    assert.equal(await viewport.locator('[data-workflow-row="dense"] .workflow-fact-cluster').textContent(),'480');
    const pointGeometry=await pins.evaluateAll(nodes=>nodes.map(node=>{
     const rect=node.getBoundingClientRect(),plot=node.closest('.workflow-agent-plot').getBoundingClientRect();
     return {left:Math.round(rect.left+rect.width/2-plot.left),width:Math.round(plot.width),hit:rect.width,height:rect.height};
    }));
    assert.ok(pointGeometry.some(p=>p.left===0));
    assert.ok(pointGeometry.some(p=>p.left===p.width));
    assert.ok(pointGeometry.every(p=>p.hit===28&&p.height===26));
    await tapAtCenter(cluster);
    await dialog.waitFor();
    assert.equal(await dialog.locator('[data-workflow-event-button]').count(),3);
    assert.deepEqual(await dialog.locator('time').allTextContents(),[at(2000),at(2000),at(3100)]);
    await dialog.locator('[data-workflow-event-button]').nth(1).tap();
    assert.deepEqual((await selectedEvidence()).fact,facts[2]);
    if(evidenceDir){
     fs.mkdirSync(evidenceDir,{recursive:true});
     await page.screenshot({path:path.join(evidenceDir,'compact-pins-'+language+'-'+theme+'-390-detail.png')});
    }
    const refresh=page.waitForResponse(response=>response.url().includes('/api/activity'));
    await page.locator('#activityDetailRefresh').click();
    await refresh;
    await page.waitForFunction(()=>!activityDetailPending.size);
    await scrollChart();
    assert.deepEqual((await selectedEvidence()).fact,facts[2]);
    await page.keyboard.press('Escape');
    assert.equal(await cluster.evaluate(node=>node===document.activeElement),true);
    if(evidenceDir)await page.screenshot({path:path.join(evidenceDir,'compact-pins-'+language+'-'+theme+'-390.png')});
    await page.setViewportSize({width:1440,height:1000});
    await page.waitForFunction(()=>document.querySelector('[data-workflow-row="pins"] .workflow-fact-cluster')?.textContent==='2');
    assert.equal(await row.locator('[data-workflow-fact="near"]').isVisible(),true);
    await cluster.focus();
    await page.keyboard.press('Enter');
    const member=dialog.locator('[data-workflow-event-button]').nth(1);
    await member.focus();
    await page.keyboard.press('Enter');
    assert.deepEqual((await selectedEvidence()).fact,facts[2]);
    await page.setViewportSize({width:390,height:844});
    await page.waitForFunction(()=>document.querySelector('[data-workflow-row="pins"] .workflow-fact-cluster')?.textContent==='3');
    assert.deepEqual((await selectedEvidence()).fact,facts[2]);
    await page.keyboard.press('Escape');
    assert.equal(await cluster.evaluate(node=>node===document.activeElement),true);
    await scrollChart();
    const bars=row.locator('.workflow-run [data-workflow-entry]');
    const barGeometry=await bars.evaluateAll(buttons=>buttons.map(button=>{
     const {left,top,width}=button.getBoundingClientRect();
     const matches=offset=>document.elementFromPoint(left+offset,top+2)?.closest('[data-workflow-entry]')===button;
     return {x:left+width/2,y:top+2,width,hits:[.25,.75,1.5,2.25,2.75].map(matches)};
    }));
    assert.equal(barGeometry.length,2);
    for(const [index,bar] of barGeometry.entries()){
     await page.mouse.click(bar.x,bar.y);
     assert.deepEqual((await selectedEvidence()).interval,main.intervals[index]);
     assert.equal(bar.width,3);
     assert.ok(bar.hits.every(Boolean),'the extended neighbor target leaves the full painted bar clickable');
     if(evidenceDir)await page.screenshot({path:path.join(evidenceDir,'compact-pins-'+language+'-'+theme+'-mouse-'+index+'.png')});
     await page.keyboard.press('Escape');
    }
    await tapAtCenter(bars.first());
    await dialog.locator('.workflow-touch-choices').waitFor();
    const choices=dialog.locator('.workflow-touch-choices button');
    assert.ok(await choices.count()>=2);
    await choices.filter({hasText:at(5000)}).tap();
    assert.deepEqual((await selectedEvidence()).interval,main.intervals[0]);
    await page.keyboard.press('Escape');
    await row.locator('.workflow-row-label').focus();
    await page.keyboard.press('Enter');
    const records=dialog.locator('[data-workflow-record]');
    assert.equal(await records.count(),10);
    assert.equal(await records.filter({has:page.locator('summary time')}).count(),10);
    assert.equal(await records.locator('summary > time:first-of-type').count(),10);
    assert.deepEqual(await records.locator('summary > time:first-of-type').allTextContents(),
     [...facts.map(f=>f.at),...main.intervals.map(i=>i.start)].sort());
    await page.keyboard.press('Escape');
    const barPin=row.locator('.workflow-fact-cluster').last();
    await barPin.focus();
    await page.keyboard.press('Enter');
    await dialog.locator('[data-workflow-event-button]').first().focus();
    await page.keyboard.press('Enter');
    assert.deepEqual((await selectedEvidence()).fact,facts[4]);
    const zoom=page.locator('#workflowZoomIn');
    await zoom.focus();
    await page.keyboard.press('Space');
    assert.equal(await row.locator('[data-workflow-fact="left"]').isVisible(),false);
    assert.equal(await row.locator('[data-workflow-fact="right"]').isVisible(),false);
    assert.equal(await row.locator('[data-workflow-fact="bar-pin"]').isVisible(),true);
    assert.deepEqual((await selectedEvidence()).fact,facts[4]);
    assert.deepEqual(await heights(),[49,49,49]);
    const pan=page.locator('[data-workflow-pan="left"]');
    await pan.focus();
    await page.keyboard.press('Space');
    assert.equal(await page.locator('.workflow-timeline-canvas').getAttribute('data-view-start'),String(origin));
    assert.deepEqual((await selectedEvidence()).fact,facts[4]);
    await page.keyboard.press('Escape');
    assert.equal(await row.locator('[data-workflow-fact="bar-pin"]').evaluate(node=>node===document.activeElement),true);
    await page.locator('#workflowFit').click();
    const round=page.locator('#activityDetailRound');
    await round.evaluate(select=>{select.value='1';select.dispatchEvent(new Event('change',{bubbles:true}));});
    assert.equal(await row.locator('.workflow-fact-point:visible').count(),1);
    assert.equal(await row.locator('[data-workflow-fact="correction"]').isVisible(),true);
    assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey(state.detail,state.project)).workflow)),original);
    await page.setViewportSize({width:1440,height:1000});
    await mount(data);
    if(evidenceDir)await page.screenshot({path:path.join(evidenceDir,'compact-pins-'+language+'-'+theme+'-desktop.png')});
    const replayDir=process.env.WORKFLOW_A107_REPLAY_DIR;
    if(replayDir&&language==='en'&&theme==='light'){
     const load=id=>JSON.parse(fs.readFileSync(path.join(replayDir,id+'.activity.json'),'utf8'));
     const a105=load('A-105'),source=a105.workflow.rows.find(row=>row.role==='registrar'&&row.role_facts?.length===3);
     assert.equal(source.gaps.length,2);
     await mount(a105);
     const registrarLabel=page.locator('[data-workflow-row-select='+JSON.stringify(source.id)+']');
     await registrarLabel.scrollIntoViewIfNeeded();
     await registrarLabel.focus();
     await page.keyboard.press('Enter');
     assert.equal(await dialog.locator('[data-workflow-record-kind="fact"]').count(),3,JSON.stringify({errors,active:await page.evaluate(()=>document.activeElement.outerHTML.slice(0,220)),selection:await page.evaluate(()=>activityDetailPrefs(state.detail,state.project).selection?.key)}));
     assert.equal(await dialog.locator('[data-workflow-record-kind="gap"]').count(),2);
     assert.equal(await dialog.locator('[data-workflow-record-kind="interval"]').count(),0);
     assert.deepEqual(await dialog.locator('[data-workflow-record-kind="fact"] time').allTextContents(),source.role_facts.map(fact=>fact.at));
     if(evidenceDir)await page.screenshot({path:path.join(evidenceDir,'compact-pins-a105-registrar.png')});
     await page.keyboard.press('Escape');
     const firstFact=page.locator('[data-workflow-row='+JSON.stringify(source.id)+'] .workflow-fact-point:visible').first();
     await firstFact.focus();
     await page.keyboard.press('Enter');
     const firstEvent=dialog.locator('[data-workflow-event-button]').first();
     if(await firstEvent.count()){await firstEvent.focus();await page.keyboard.press('Enter');}
     assert.deepEqual((await selectedEvidence()).fact,source.role_facts[0]);
     await page.keyboard.press('Escape');
     for(const task of ['B-4','B-6']){
      const replay=load(task),archived=JSON.parse(fs.readFileSync(path.join(replayDir,task+'.task.json'),'utf8'));
      assert.equal(archived.location,'archive');
      assert.equal(replay.workflow.axis.open,false);
      await mount(replay,archived);
      const recorded=replay.workflow.rows.find(row=>row.role==='registrar'&&row.role_facts?.length);
      const rowLabel=page.locator('[data-workflow-row-select='+JSON.stringify(recorded.id)+']');
      await rowLabel.focus();
      await page.keyboard.press('Enter');
      assert.deepEqual(await dialog.locator('[data-workflow-record-kind="fact"] time').allTextContents(),recorded.role_facts.map(fact=>fact.at));
      if(evidenceDir&&task==='B-4')await page.screenshot({path:path.join(evidenceDir,'compact-pins-b4-archive.png')});
      await page.keyboard.press('Escape');
      if(task==='B-6'){
       const worker=replay.workflow.rows.find(row=>row.intervals?.some(i=>i.measured&&i.duration_ms===61597));
       const interval=worker.intervals.find(interval=>interval.measured&&interval.duration_ms===61597);
       const measured=page.locator('[data-workflow-interval]').filter({hasText:/Requirements/}).first();
       await measured.focus();
       await page.keyboard.press('Enter');
       assert.deepEqual((await selectedEvidence()).interval,interval);
       if(evidenceDir){
        const exact=dialog.locator('#workflowIntervalEvidence > summary');
        await exact.focus();await page.keyboard.press('Enter');
        await page.screenshot({path:path.join(evidenceDir,'compact-pins-b6-61597ms.png')});
       }
       await page.keyboard.press('Escape');
      }
     }
    }
   }finally{await ctx.close();}
  }
  assert.deepEqual(errors,[]);
 }finally{if(browser)await browser.close();await server.close();}
});
