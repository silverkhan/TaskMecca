const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto'),net=require('node:net');
const fixture=require('./helpers/workflow_fixture.cjs'),runtime=process.env.WORKFLOW_PLAYWRIGHT_MODULE;
if(process.env.WORKFLOW_REQUIRE_BROWSER==='1'&&!runtime)throw Error('Required popover Chromium runtime missing');
const hash=file=>crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
test('actual Activity geometry and native hover, pinned popover, focus, tap and source reconciliation',{skip:!runtime,timeout:120000},async()=>{
 const server=await fixture.start(path.resolve('goassets/template/_task_mecca/framework/web')),out=path.resolve(process.env.WORKFLOW_EVIDENCE_DIR||'workflow-popover-evidence');fs.mkdirSync(out,{recursive:true});let browser;
 const report={synthetic:true,mechanism:'Chromium native mouse/keyboard/wheel/tap; source mounting only for fixtures',sources:Object.fromEntries(['goassets/template/_task_mecca/framework/web/app.js','goassets/template/_task_mecca/framework/web/style.css','internal/activity/workflow.go'].map(f=>[f,hash(f)])),cases:[],errors:[],screens:[],limits:['No physical phone, OS trackpad, Safari or full screen-reader validation','Synthetic fixture timings are not device energy or native-CSS speed claims']};
 try{
  const {chromium}=require(runtime);browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_EXECUTABLE});report.browser=browser.version();
  for(const mobile of [false,true]){
   const context=await browser.newContext({viewport:mobile?{width:390,height:844}:{width:1440,height:1000},locale:'ko-KR',timezoneId:'Asia/Seoul',hasTouch:true,isMobile:mobile});await context.route('**/*',r=>r.request().url().startsWith(server.origin+'/')?r.continue():r.abort());await context.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}};window.setInterval=()=>0;localStorage.setItem('task-mecca-sidebar-mode','expanded');});
   await context.grantPermissions(['clipboard-read','clipboard-write'],{origin:server.origin});const page=await context.newPage();page.on('pageerror',e=>report.errors.push(e.message));await page.goto(server.origin+'/?project='+encodeURIComponent(fixture.project));await page.waitForFunction(()=>typeof state!=='undefined');
   const mount=async(data,palette='mecca',theme='light')=>{server.state.data=data;server.state.activityStatus=200;await page.evaluate(({data,task,project,backlog,palette,theme})=>{Object.assign(state,{project,backlog,view:'backlog',detail:task.id,detailTask:task,raw:false,loadError:'',language:'ko',sidebarMode:'expanded',snapshot:{all_items:{[task.id]:task},counts:{all:1,done:1},access:{status:'full'},workload:{agents:[]},attention:[]},listData:{items:[task],counts:{all:1,done:1}},hub:{projects:[]}});activityDetailViews.clear();activityDetailCache.set(activityDetailKey(task.id,project),data);applyPalette(palette);applyTheme(theme);render();},{data,task:fixture.task(data),project:fixture.project,backlog:fixture.backlog,palette,theme});await page.locator('.workflow-section').evaluate(el=>scrollTo(0,el.getBoundingClientRect().top+scrollY-(document.querySelector('.topbar')?.getBoundingClientRect().height||0)-18));};
   const settle=()=>page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
   const data=fixture.payload(),row=data.workflow.rows[0];row.agent_id='01a1aab8-7aab-7b60-9e80-7a10f550e5ce';row.display_name='Pairi';row.display_name_source='bound_runtime_agent_path';row.intervals[0]={...row.intervals[0],type:'targeted_test',id:'eleven-second-test',duration_ms:11000,end:new Date(Date.parse(row.intervals[0].start)+11000).toISOString(),lane:37};const original=JSON.stringify(data.workflow);await mount(data);
   assert.equal(await page.locator('.workflow-coverage-row,.wf-kind-execution_report,#workflowZoomSelection,#activityTimelineSelection,.workflow-axis-caption').count(),0);assert.equal(await page.locator('[data-workflow-interval]').count(),19);assert.match(await page.locator('.workflow-row-label').textContent(),/Worker · Pairi/);assert.doesNotMatch(await page.locator('.workflow-row-label').textContent(),/01a1/);assert.equal(await page.locator('[data-workflow-row-expand]').count(),0,'report lane 99 and source activity lane 37 do not create false overlap');assert.match(await page.locator('#workflowVisibleRange').textContent(),/11\. 05\./);assert.equal(await page.getByRole('group',{name:'시간축 확대',exact:true}).count(),1);
   const bar=page.locator('[data-workflow-interval]').first(),popover=page.locator('.workflow-floating.is-pinned');const geo=await bar.evaluate(el=>({width:el.getBoundingClientRect().width,radius:getComputedStyle(el.closest('.workflow-run').querySelector('.workflow-run-surface')).borderRadius,height:el.style.height,plot:el.closest('.workflow-agent-plot').getBoundingClientRect().width,start:Number(el.dataset.workflowStart),end:Number(el.dataset.workflowEnd)}));
    // Positive short intervals have a 3px visual floor; their source times and
    // measured duration must remain exact rather than expanding with that floor.
    const axisSpan=Date.parse(data.workflow.axis.end)-Date.parse(data.workflow.axis.start),shortSource=row.intervals[0],proportionalWidth=geo.plot*shortSource.duration_ms/axisSpan;
    assert.ok(proportionalWidth<3,'11-second fixture exercises the visual floor');
    assert.equal(geo.width,3,'short interval retains the intended 3px display minimum');
    assert.equal(geo.start,Date.parse(shortSource.start));assert.equal(geo.end,Date.parse(shortSource.end));assert.equal(geo.end-geo.start,11000);assert.equal(shortSource.duration_ms,11000);
    // An interval above the floor still follows the exact time-axis ratio.
    const proportionalSource=row.intervals[1],proportionalGeo=await page.locator('[data-workflow-interval]').nth(1).evaluate(el=>({width:el.getBoundingClientRect().width,plot:el.closest('.workflow-agent-plot').getBoundingClientRect().width,start:Number(el.dataset.workflowStart),end:Number(el.dataset.workflowEnd)}));
    assert.ok(proportionalGeo.plot*proportionalSource.duration_ms/axisSpan>3,'comparison interval is above the visual floor');
    assert.ok(Math.abs(proportionalGeo.width/proportionalGeo.plot-proportionalSource.duration_ms/axisSpan)<.0001,'non-floor interval preserves the time-axis ratio');
    assert.equal(proportionalGeo.start,Date.parse(proportionalSource.start));assert.equal(proportionalGeo.end,Date.parse(proportionalSource.end));assert.equal(proportionalGeo.end-proportionalGeo.start,proportionalSource.duration_ms);
    assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow)),original,'visual minimum cannot mutate source time or measured duration');
    Object.assign(geo,{proportionalWidth,displayMinimum:3,proportionalInterval:proportionalGeo});
    assert.notEqual(geo.radius,'0px');assert.equal(geo.height,'18px');
   // Preserve the incumbent Activity-only contract above. A100 adds a separate
   // reported-only participation surface; it never becomes measured Activity.
   const executionData=structuredClone(data),executionSource={id:'duplicate-range',kind:'execution_report',type:'unclassified_execution',start:data.workflow.axis.start,end:data.workflow.axis.end,measured:false,lane:99,end_evidence:'reported_only'};
   executionData.workflow.rows[0].intervals.push(executionSource);const executionOriginal=JSON.stringify(executionData.workflow),metricOriginal=JSON.stringify([data.workflow.rows[0].observed_activity_ms,data.workflow.measurement]),activityLabel=await page.locator('.workflow-row-label').textContent();await mount(executionData);
   assert.equal(await page.locator('.workflow-coverage-row,#workflowZoomSelection,#activityTimelineSelection,.workflow-axis-caption').count(),0);
   assert.equal(await page.locator('[data-workflow-interval]').count(),19,'reported-only execution never becomes Activity');
   const executionButtons=page.locator('[data-workflow-execution].wf-kind-execution_report');assert.ok(await executionButtons.count()>0);
   assert.equal(await executionButtons.first().getAttribute('data-workflow-state'),'execution');
   assert.equal(await page.locator('.workflow-row-label').textContent(),activityLabel);
   assert.equal(await page.locator('[data-workflow-row-expand]').count(),0);
   const projected=await page.locator('.workflow-run').evaluateAll(nodes=>nodes.map(node=>[node.dataset.workflowFromNs,node.dataset.workflowToNs]));
   assert.ok(projected.every(([start,end],index)=>BigInt(start)<BigInt(end)&&(!index||BigInt(projected[index-1][1])<=BigInt(start))));
   await page.locator('.workflow-row-label').focus();await page.keyboard.press('Enter');
   const sourceDetail=page.locator('[data-workflow-evidence-interval="duplicate-range"]');
   await sourceDetail.locator('summary').click();
   assert.deepEqual(JSON.parse(await sourceDetail.locator('pre').textContent()),executionSource);
   assert.match(await popover.textContent(),/미측정/);await page.keyboard.press('Escape');
   assert.equal(await page.evaluate(()=>{const wf=activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow;return JSON.stringify([wf.rows[0].observed_activity_ms,wf.measurement]);}),metricOriginal);
   assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow)),executionOriginal);
   (report.executionSeparation??=[]).push({mobile,activity:19,reportedOnlyExecution:1,activityLanes:1,displayLanes:1,metricUnchanged:true,rawSourceUnchanged:true});await mount(data);

   const centerMobileTarget=async()=>{if(mobile){await bar.evaluate(el=>el.scrollIntoView({block:'center',inline:'nearest'}));await settle();}};
   if(mobile){
    await centerMobileTarget();
    const canvas=page.locator('.workflow-timeline-canvas');
    const readView=()=>canvas.evaluate(el=>[el.dataset.viewStart,el.dataset.viewEnd]);
    const fitView=await readView();
    assert.deepEqual(fitView,[String(Date.parse(data.workflow.axis.start)),String(Date.parse(data.workflow.axis.end))]);
    const box=await bar.boundingBox();
    const tapCenter=()=>page.touchscreen.tap(box.x+box.width/2,box.y+box.height/2);
    const choices=page.getByRole('dialog',{name:'구간 선택'});
    const exact=async source=>{
     await tapCenter();
     await choices.waitFor();
     assert.equal(await choices.locator('#workflowIntervalEvidence').count(),0,'no source is selected until a candidate is chosen');
     const choice=choices.getByRole('button').filter({hasText:source.start});
     assert.equal(await choice.count(),1);
     assert.ok((await choice.boundingBox()).height>=44);
     assert.ok((await choice.textContent()).includes(source.end));
     if(process.env.WORKFLOW_VISUAL_CAPTURE==='1'&&source.id===shortSource.id){
      const name='mobile-fit-interval-chooser.png';
      await page.screenshot({path:path.join(out,name),animations:'disabled'});report.screens.push(name);
     }
     await choice.tap();
     const evidence=popover.locator('#workflowIntervalEvidence');
     await evidence.locator('summary').tap();
     assert.deepEqual(JSON.parse(await evidence.locator('pre').textContent()).interval,source);
     assert.deepEqual(await readView(),fitView);
     return evidence;
    };
    const evidence=await exact(shortSource);
    await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));
    await page.waitForFunction(()=>!activityDetailPending.size);
    assert.equal(await evidence.evaluate(el=>el.open),true);
    assert.deepEqual(JSON.parse(await evidence.locator('pre').textContent()).interval,shortSource);
    await page.keyboard.press('Escape');
    assert.equal(await popover.count(),0);
    assert.equal(await bar.evaluate(el=>el===document.activeElement),true);
    await exact(proportionalSource);
    await page.keyboard.press('Escape');
    assert.equal(await popover.count(),0);
    (report.mobileSelection??=[]).push({fitView,tapCenter:box,viewport:390,sourceIds:[shortSource.id,proportionalSource.id],nativeTap:true,unchangedAfterRefresh:true});
   }
   // Ctrl-wheel zoom remains a separate supported interaction.
   const navigateDenseMobile=async()=>{
    if(!mobile)return;
    await centerMobileTarget();
    const before=await bar.evaluate(el=>{const r=el.getBoundingClientRect();return {key:el.dataset.workflowInterval,atCenter:document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('[data-workflow-interval]')?.dataset.workflowInterval||null,box:r.toJSON()};});
    await page.mouse.move(before.box.x+before.box.width/2,before.box.y+before.box.height/2);
    await page.keyboard.down('Control');try{await page.mouse.wheel(0,-600);}finally{await page.keyboard.up('Control');}
    await settle();await centerMobileTarget();
    const after=await bar.evaluate(el=>{const r=el.getBoundingClientRect();return {key:el.dataset.workflowInterval,atCenter:document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('[data-workflow-interval]')?.dataset.workflowInterval||null,box:r.toJSON(),viewStart:document.querySelector('.workflow-timeline-canvas').dataset.viewStart,viewEnd:document.querySelector('.workflow-timeline-canvas').dataset.viewEnd};});
    assert.equal(after.atCenter,after.key,'native zoom makes the intended interval the actual hit target');
    assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow)),original,'native viewport navigation preserves source workflow');
    (report.mobileNavigation??=[]).push({before,after,nativeControlWheelDelta:-600,ordinaryScrollToCenter:true,sourceUnchanged:true});
   };
   await navigateDenseMobile();
   const focusBefore=await page.evaluate(()=>document.activeElement?.id);await bar.hover();assert.equal(await page.locator('.workflow-floating[role="tooltip"]').isVisible(),true);assert.equal(await page.evaluate(()=>document.activeElement?.id),focusBefore);await bar.click();assert.match(await popover.textContent(),/테스트 · 11초/);assert.equal(await popover.getAttribute('aria-modal'),null);assert.equal(await page.locator('#workflowIntervalEvidence').evaluate(el=>el.open),false);await page.locator('#workflowIntervalEvidence>summary').click();assert.match(await page.locator('#workflowIntervalEvidence pre').textContent(),/targeted_test/);await page.locator('#workflowIntervalEvidence pre').evaluate(el=>{const r=document.createRange();r.selectNodeContents(el);getSelection().removeAllRanges();getSelection().addRange(r);});assert.match(await page.evaluate(()=>getSelection().toString()),/duplicate-range|eleven-second-test/);await page.keyboard.press(process.platform==='darwin'?'Meta+C':'Control+C');assert.match(await page.evaluate(()=>navigator.clipboard.readText()),/eleven-second-test/);assert.equal(await popover.isVisible(),true);
   await page.locator('#workflowIntervalEvidence>summary').click();await page.locator('.workflow-section').evaluate(el=>scrollTo(0,el.getBoundingClientRect().top+scrollY-(document.querySelector('.topbar')?.getBoundingClientRect().height||0)-18));await centerMobileTarget();await bar.click();assert.equal(await popover.count(),0,'same item toggles off');await bar.focus();await page.keyboard.press('Enter');assert.equal(await popover.isVisible(),true);assert.equal(await popover.evaluate(el=>el===document.activeElement),true);await page.keyboard.press('Escape');assert.equal(await popover.count(),0);assert.equal(await page.evaluate(()=>state.detail),'FLOW-1');assert.equal(await bar.evaluate(el=>el===document.activeElement),true);assert.equal(await page.locator('.workflow-floating:not([hidden])').count(),0);
   await page.keyboard.press('Space');assert.equal(await popover.isVisible(),true);await page.locator('[data-workflow-interval]').nth(1).click();assert.match(await popover.textContent(),/구현|테스트/);await page.locator('#workflowFit').click();assert.equal(await popover.count(),0);
   // Exact-source refresh retains the same key; changed/missing source cannot show stale data.
   await bar.focus();await page.keyboard.press('Enter');await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await popover.isVisible(),true);const changed=structuredClone(data);changed.workflow.rows[0].intervals[0].duration_ms=12000;server.state.data=changed;await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await popover.count(),0);assert.equal(await page.locator('.is-selected[data-workflow-interval]').count(),0);
   await mount(data);await bar.focus();await page.keyboard.press('Enter');await page.evaluate(()=>{const wf=activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow;wf.rows[0].round=1;document.querySelector('#activityDetailRound').value='0';document.querySelector('#activityDetailRound').dispatchEvent(new Event('change',{bubbles:true}));});assert.equal(await popover.count(),0);
   await mount(data);assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow)),original);
   await page.evaluate(()=>{const option=document.querySelector('#activityDetailRound option[value="all"]');option.textContent='All rounds · initial work, review and correction history with long translated text';TaskMeccaSelectUI.sync();});
   const combo=page.locator('.workflow-round-filter .tm-combo-trigger');await combo.click();const dropdown=await page.locator('.tm-combo-popup').boundingBox();assert.ok(dropdown.x>=0&&dropdown.x+dropdown.width<=(mobile?390:1440));const comboGeometry=await combo.evaluate(el=>({paddingRight:parseFloat(getComputedStyle(el).paddingRight),width:el.clientWidth,scrollWidth:el.scrollWidth,height:el.getBoundingClientRect().height,chevronRight:parseFloat(getComputedStyle(el,'::after').right)}));assert.ok(comboGeometry.paddingRight>=comboGeometry.chevronRight+15);assert.ok(comboGeometry.scrollWidth<=comboGeometry.width);await page.locator('.tm-combo-option').first().click();assert.equal(await combo.getAttribute('aria-expanded'),'false');
   const edge=structuredClone(data);edge.workflow.rows[0].intervals=[{...edge.workflow.rows[0].intervals[0],start:edge.workflow.axis.start,end:new Date(Date.parse(edge.workflow.axis.start)+11000).toISOString()},{...edge.workflow.rows[0].intervals[1],start:new Date(Date.parse(edge.workflow.axis.end)-11000).toISOString(),end:edge.workflow.axis.end,duration_ms:11000}];
   const placements=[];await mount(edge);for(const index of [0,1]){await page.locator('[data-workflow-interval]').nth(index).focus();await page.keyboard.press('Enter');await settle();const r=await popover.boundingBox();assert.ok(r.x>=7&&r.y>=7&&r.x+r.width<=(mobile?390:1440)-7);placements.push(r);await page.keyboard.press('Escape');}
   if(mobile){
    const longType='workflow-type-'+('long-label-'.repeat(22));
    const longTitle=structuredClone(edge);
    longTitle.workflow.rows[0].intervals[0].type=longType;
    await mount(longTitle);
    await centerMobileTarget();
    await bar.tap();
    assert.ok((await popover.locator('.workflow-floating-head strong').textContent()).includes(longType));
    assert.ok(await popover.evaluate(el=>el.scrollWidth<=el.clientWidth));
    await bar.tap();
    assert.equal(await popover.count(),0,'a second tap toggles an isolated target off');
    await mount(edge);
   }
   await page.setViewportSize(mobile?{width:430,height:800}:{width:1280,height:900});await page.locator('[data-workflow-interval]').last().focus();await page.keyboard.press('Enter');await settle();const resized=await popover.boundingBox();assert.ok(resized.x+resized.width<=(mobile?430:1280)-7);await page.mouse.wheel(0,40);await settle();if(await popover.count()){const scrolled=await popover.boundingBox();assert.ok(scrolled.y>=7);}
   await page.setViewportSize(mobile?{width:390,height:844}:{width:1440,height:1000});
   if(!mobile&&process.env.WORKFLOW_COST_SAMPLE!=='0'){
    const large=fixture.payload(),base=Date.parse(large.workflow.axis.start),end=base+3*86400000;large.workflow.axis.end=new Date(end).toISOString();large.workflow.axis.elapsed_ms=end-base;large.workflow.rows[0].intervals=Array.from({length:2000},(_,i)=>({id:'cost-activity-'+i,kind:'activity',type:i%2?'targeted_test':'implementation',start:new Date(base+i*120000).toISOString(),end:new Date(base+i*120000+60000).toISOString(),duration_ms:60000,measured:true,lane:0}));large.workflow.rows[0].intervals.push(...Array.from({length:2000},(_,i)=>({id:'cost-report-'+i,kind:'execution_report',type:'unclassified_execution',start:new Date(base+i*120000).toISOString(),end:new Date(base+(i+1)*120000).toISOString(),measured:false,lane:99})));await mount(large);assert.equal(await page.locator('[data-workflow-interval]').count(),2000);assert.equal(await page.locator('[data-workflow-execution]').count(),2000);assert.equal(await page.locator('[data-workflow-execution].wf-kind-execution_report').count(),2000);
    const requestStart=server.state.requests.length;
    await page.evaluate(()=>{const wf=activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow;window.__cost={sourceIndexReads:0,childMutations:0,canvasReplacements:0,body:document.body,metrics:document.querySelector('#activityMetricsBody'),sourceBefore:JSON.stringify(wf),wheel:[]};wf.rows[0].intervals=new Proxy(wf.rows[0].intervals,{get(target,key,receiver){if(typeof key==='string'&&/^\d+$/.test(key))window.__cost.sourceIndexReads++;return Reflect.get(target,key,receiver);}});window.__costObserver=new MutationObserver(records=>{window.__cost.childMutations+=records.length;window.__cost.canvasReplacements+=records.filter(r=>r.target.classList?.contains('workflow-timeline-canvas')).length;});window.__costObserver.observe(document.body,{childList:true,subtree:true});document.querySelector('#workflowTimelineViewport').addEventListener('wheel',e=>window.__cost.wheel.push({deltaX:e.deltaX,deltaY:e.deltaY,ctrl:e.ctrlKey}));});
    // Mount/resize can replace the node under a stationary native pointer.
    // Its deferred pointerover/tooltip and select/resize work are startup, not idle.
    // Keep counters monotonic and report startup separately; never retry/reset them.
    await page.mouse.move(0,0);
    await page.evaluate(async()=>{await document.fonts.ready;for(let frame=0;frame<4;frame++)await new Promise(resolve=>requestAnimationFrame(resolve));});
    const startup=await page.evaluate(()=>({sourceIndexReads:window.__cost.sourceIndexReads,childMutations:window.__cost.childMutations,canvasReplacements:window.__cost.canvasReplacements,pointerOutsidePlot:!document.elementFromPoint(0,0)?.closest('#workflowTimelineViewport')}));
    assert.equal(startup.pointerOutsidePlot,true,'native pointer is parked outside chart before no-input idle');
    await settle();await settle();const idle=await page.evaluate(before=>({sourceIndexReads:window.__cost.sourceIndexReads-before.sourceIndexReads,childMutations:window.__cost.childMutations-before.childMutations}),startup);
    const timings=[];for(const delta of [-.125,-.5,-1.25,-12,-36,-120,24,12,.75,.25]){const r=await page.locator('.workflow-axis-track').boundingBox(),track=await page.locator('.workflow-agent-track').first().boundingBox();await page.mouse.move(r.x+r.width*.4,track.y+track.height/2);const before=Date.now();await page.keyboard.down('Control');await page.mouse.wheel(0,delta);await page.keyboard.up('Control');await settle();timings.push({kind:'nativeCtrlWheel',delta,wallMilliseconds:Date.now()-before});}
    for(const delta of [24,-36,12.5,-6.25]){const r=await page.locator('.workflow-axis-track').boundingBox();await page.mouse.move(r.x+r.width*.5,r.y+8);const before=Date.now();await page.mouse.wheel(delta,0);await settle();timings.push({kind:'nativeHorizontalWheel',delta,wallMilliseconds:Date.now()-before});}
    await page.locator('#workflowFit').click();for(let i=0;i<8;i++){await page.locator('[data-workflow-interval]').first().focus();const before=Date.now();await page.keyboard.press('Enter');await page.keyboard.press('Escape');await settle();timings.push({kind:'nativePopoverOpenClose',wallMilliseconds:Date.now()-before});}
    const sample=await page.evaluate(()=>{window.__costObserver.disconnect();const c=window.__cost,wf=activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow;const after=JSON.stringify(wf);return {sourceIndexReads:c.sourceIndexReads,childMutations:c.childMutations,canvasReplacements:c.canvasReplacements,bodySame:c.body===document.body,metricsBodySame:c.metrics===document.querySelector('#activityMetricsBody'),domNodes:document.querySelectorAll('*').length,renderedActivityNodes:document.querySelectorAll('[data-workflow-interval]').length,sourceBefore:c.sourceBefore,sourceAfter:after,wheel:c.wheel,pinnedCount:document.querySelectorAll('.workflow-floating.is-pinned').length};});
    assert.equal(sample.sourceAfter,sample.sourceBefore);assert.equal(sample.bodySame,true);assert.equal(sample.metricsBodySame,true);assert.equal(sample.pinnedCount,0);assert.deepEqual(idle,{sourceIndexReads:0,childMutations:0});assert.equal(server.state.requests.slice(requestStart).filter(r=>r.startsWith('/api/activity')).length,0);const sourceHash=crypto.createHash('sha256').update(sample.sourceBefore).digest('hex');delete sample.sourceBefore;delete sample.sourceAfter;
    report.cost={scope:'One bounded instrumented 3-day synthetic history, 2000 actual activities + 2000 separately rendered unmeasured execution reports',sourceHash,sourceHashes:report.sources,startup,startupBoundary:{nativePointer:{x:0,y:0},fontReady:true,animationFrames:4,idleAnimationFrames:4,countersReset:false,pollingOrRetries:false,synchronousMountInstrumented:false},idle,activityAPICalls:0,backendSourceRescans:'No endpoint calls during sample; backend scan count not independently instrumented',frontendSourceRescans:'Numeric interval reads counted by Proxy; zoom rebuilds filter/layout from cached source arrays; same-span pan reuses translated tracks',...sample,timings,limits:'Wall times include browser protocol, rAF and Proxy overhead; no baseline comparison, device-energy or native-CSS speed claim. Dense history retains source array filtering and many Activity DOM nodes.'};
   }
   // A single explicitly requested capture pass supplies all incumbent palette/theme samples.
   if(process.env.WORKFLOW_VISUAL_CAPTURE==='1')for(const palette of ['mecca','slate'])for(const theme of ['light','dark']){await mount(data,palette,theme);await bar.focus();await page.keyboard.press('Enter');const name=[mobile?'mobile':'desktop',palette,theme,'popover'].join('-')+'.png';await page.screenshot({path:path.join(out,name),animations:'disabled'});report.screens.push(name);}
   report.cases.push({mobile,geometry:geo,placements,resized,dropdown:comboGeometry,actualInput:true,sameItemToggle:true,insideSelection:true,keyboardFocusAndEscape:true,refreshChangedDismisses:true,rawSourceUnchanged:true});await context.close();
  }
  assert.deepEqual(report.errors,[]);report.passed=true;
 }finally{if(browser)await browser.close();await server.close();const portRefused=await new Promise(resolve=>{const socket=net.connect(Number(new URL(server.origin).port),'127.0.0.1');socket.once('connect',()=>{socket.destroy();resolve(false)});socket.once('error',e=>resolve(e.code==='ECONNREFUSED'));});report.cleanup={browserClosed:!!browser&&!browser.isConnected(),fixtureClosed:true,portRefused};fs.writeFileSync(path.join(out,'popover-contract.json'),JSON.stringify(report,null,2)+'\n');}
});

test('four scoped A61 review corrections retain identical-source reading state and meaningful labels',{skip:!runtime,timeout:120000},async()=>{
 const server=await fixture.start(path.resolve('goassets/template/_task_mecca/framework/web')),out=path.resolve(process.env.WORKFLOW_EVIDENCE_DIR||'workflow-popover-evidence');fs.mkdirSync(out,{recursive:true});let browser;
 const report={synthetic:true,scope:'LUMEN-A61-01..04 only; ko/en desktop/mobile native interactions',cases:[],errors:[],sources:Object.fromEntries(['goassets/template/_task_mecca/framework/web/app.js','goassets/template/_task_mecca/framework/web/style.css','internal/activity/workflow.go','tests/fixtures/workflow/opaque-bound-name.json'].map(f=>[f,hash(f)]))};
 try{
  const {chromium}=require(runtime);browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_EXECUTABLE});report.browser=browser.version();
  for(const language of ['ko','en'])for(const mobile of [false,true]){
   const context=await browser.newContext({viewport:mobile?{width:390,height:844}:{width:1440,height:1000},locale:language==='ko'?'ko-KR':'en-US',timezoneId:'Asia/Seoul',hasTouch:true,isMobile:mobile});await context.route('**/*',r=>r.request().url().startsWith(server.origin+'/')?r.continue():r.abort());await context.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}};window.setInterval=()=>0;localStorage.setItem('task-mecca-sidebar-mode','expanded');});await context.grantPermissions(['clipboard-read','clipboard-write'],{origin:server.origin});const page=await context.newPage();page.on('pageerror',e=>report.errors.push(e.message));await page.goto(server.origin+'/?project='+encodeURIComponent(fixture.project));await page.waitForFunction(()=>typeof state!=='undefined');
   const mount=async data=>{server.state.data=data;server.state.activityStatus=200;await page.evaluate(({data,task,project,backlog,language,mobile})=>{Object.assign(state,{project,backlog,view:'backlog',detail:task.id,detailTask:task,raw:false,loadError:'',language,sidebarMode:'expanded',snapshot:{all_items:{[task.id]:task},counts:{all:1,done:1},access:{status:'full'},workload:{agents:[]},attention:[]},listData:{items:[task],counts:{all:1,done:1}},hub:{projects:[]}});activityDetailViews.clear();activityDetailCache.set(activityDetailKey(task.id,project),data);applyPalette(mobile?'slate':'mecca');applyTheme(mobile?'dark':'light');render();},{data,task:fixture.task(data),project:fixture.project,backlog:fixture.backlog,language,mobile});await page.locator('.workflow-section').evaluate(el=>scrollTo(0,el.getBoundingClientRect().top+scrollY-(document.querySelector('.topbar')?.getBoundingClientRect().height||0)-18));};
   const data=fixture.payload(),original=JSON.stringify(data.workflow);await mount(data);
   const group=page.locator('.workflow-zoom-buttons'),name=language==='ko'?'시간축 확대':'Timeline zoom';assert.equal(await group.getAttribute('aria-label'),name);assert.ok((await group.innerText()).includes(name));assert.equal(await group.locator('.workflow-zoom-label').isVisible(),true);
   const layout=await group.evaluate(el=>({group:el.getBoundingClientRect().toJSON(),children:[...el.children].map(c=>({text:c.textContent,...c.getBoundingClientRect().toJSON()})),pageWidth:document.documentElement.scrollWidth,viewport:innerWidth}));assert.ok(layout.pageWidth<=layout.viewport+1);assert.ok(layout.children.every(c=>c.left>=layout.group.left-1&&c.right<=layout.group.right+1));for(let i=1;i<layout.children.length;i++)assert.ok(layout.children[i].left>=layout.children[i-1].right-1||layout.children[i].top>=layout.children[i-1].bottom-1,'visible zoom name and native controls do not overlap');
   assert.match(await page.locator('.workflow-row-label small').textContent(),language==='ko'?/활동 누적 19분/:/Activity total 19m/);assert.match(await page.locator('.workflow-row-label').textContent(),/Worker/);const initial=await page.locator('.workflow-timeline-canvas').getAttribute('data-view-start');await page.locator('#workflowZoomIn').click();await page.locator('#workflowFit').click();assert.equal(await page.locator('.workflow-timeline-canvas').getAttribute('data-view-start'),initial);
   const bar=page.locator('[data-workflow-interval]').nth(8),popover=page.locator('.workflow-floating.is-pinned');await bar.focus();await page.keyboard.press('Enter');assert.equal(await page.locator('#workflowIntervalEvidence').evaluate(el=>el.open),false);await page.locator('#workflowIntervalEvidence>summary').click();await page.locator('#workflowIntervalEvidence pre').evaluate(el=>{const text=el.firstChild,start=text.textContent.indexOf('attempt_id');getSelection().setBaseAndExtent(text,start,text,start+10);});await page.keyboard.press(process.platform==='darwin'?'Meta+C':'Control+C');assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),'attempt_id');
   await popover.evaluate(el=>el.scrollTop=60);const readingBefore=await page.evaluate(()=>({open:document.querySelector('#workflowIntervalEvidence').open,scrollTop:document.querySelector('.workflow-floating').scrollTop,selection:getSelection().toString(),active:document.activeElement.tagName,text:document.querySelector('.workflow-floating').textContent}));
   await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);const readingAfter=await page.evaluate(()=>({open:document.querySelector('#workflowIntervalEvidence').open,scrollTop:document.querySelector('.workflow-floating').scrollTop,selection:getSelection().toString(),active:document.activeElement.tagName,text:document.querySelector('.workflow-floating').textContent}));assert.deepEqual(readingAfter,readingBefore,'unchanged incoming refresh preserves disclosure, reading scroll, focus, text and selection');assert.equal(await page.evaluate(()=>JSON.stringify(activityDetailCache.get(activityDetailKey('FLOW-1',state.project)).workflow)),original);
   // Same fingerprint preserves closed state too; new item is folded by default.
   await page.locator('#workflowIntervalEvidence>summary').click();await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await page.locator('#workflowIntervalEvidence').evaluate(el=>el.open),false);await page.keyboard.press('Escape');assert.equal(await page.evaluate(()=>state.detail),'FLOW-1');await page.locator('[data-workflow-interval]').nth(9).focus();await page.keyboard.press('Space');assert.equal(await page.locator('#workflowIntervalEvidence').evaluate(el=>el.open),false);
   const changed=structuredClone(data);changed.workflow.rows[0].intervals[9].evidence='changed correction proof';server.state.data=changed;await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await popover.count(),0);await mount(data);await page.locator('[data-workflow-interval]').nth(8).focus();await page.keyboard.press('Enter');const removed=structuredClone(data);removed.workflow.rows[0].intervals.splice(8,1);server.state.data=removed;await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project));await page.waitForFunction(()=>!activityDetailPending.size);assert.equal(await popover.count(),0);
   const producer=JSON.parse(fs.readFileSync('tests/fixtures/workflow/opaque-bound-name.json','utf8'));await mount(producer);assert.equal(await page.locator('.workflow-row-label').innerText().then(t=>t.includes('62f77abc')),false);await page.locator('[data-workflow-interval]').first().focus();await page.keyboard.press('Enter');await page.locator('#workflowIntervalEvidence>summary').click();const exact=await page.locator('#workflowIntervalEvidence pre').textContent();assert.match(exact,/62f77abc-1234-4567-89ab-123456789abc/);assert.match(exact,/\/root\/controller\/62f77abc/);assert.match(exact,/opaque_or_unreadable_runtime_path_leaf/);
   const names=fixture.payload();names.workflow.rows[0].display_name='Pairi';names.workflow.rows[0].display_name_source='bound_runtime_agent_path';await mount(names);assert.match(await page.locator('.workflow-row-label').innerText(),/Worker · Pairi/);names.workflow.rows[0].role='controller';names.workflow.rows[0].display_name='Controller';await mount(names);assert.doesNotMatch(await page.locator('.workflow-row-label').innerText(),/Controller · Controller/);
   for(const kind of ['zero','short','history']){await mount(fixture.payload(kind));const text=await page.locator('.workflow-view').innerText();if(kind==='zero'){assert.match(text,language==='ko'?/활동 누적 0초/:/Activity total 0s/);}if(kind==='short')assert.match(text,language==='ko'?/250밀리초/:/250ms/);if(kind==='history'){assert.equal(await page.locator('[data-workflow-row]').count(),0);assert.match(text,language==='ko'?/미측정/:/unmeasured/i);}}
   if(process.env.WORKFLOW_CORRECTION_CAPTURE==='1'){await mount(data);await page.locator('[data-workflow-interval]').nth(8).focus();await page.keyboard.press('Enter');await page.locator('#workflowIntervalEvidence>summary').click();await page.screenshot({path:path.join(out,'correction02-'+language+'-'+(mobile?'mobile':'desktop')+'.png'),animations:'disabled'});}
   report.cases.push({language,mobile,visibleZoomName:name,layout,readingBefore,readingAfter,actualProducerFixture:hash('tests/fixtures/workflow/opaque-bound-name.json'),sameSourceEquality:true,changedAndMissingDismissed:true,opaqueNameFallbackAndExactGrounds:true,knownNameAndRoleDedup:true,zeroMissingMillisecondsDistinct:true});await context.close();
  }
  assert.deepEqual(report.errors,[]);report.passed=true;
 }finally{if(browser)await browser.close();await server.close();const portRefused=await new Promise(resolve=>{const s=net.connect(Number(new URL(server.origin).port),'127.0.0.1');s.once('connect',()=>{s.destroy();resolve(false)});s.once('error',e=>resolve(e.code==='ECONNREFUSED'))});report.cleanup={browserClosed:!!browser&&!browser.isConnected(),fixtureClosed:true,portRefused};fs.writeFileSync(path.join(out,'correction02-contract.json'),JSON.stringify(report,null,2)+'\n');}
});

test('included events retain one pressed member across projected intervals and refresh',{skip:!runtime,timeout:30000},async()=>{
 const data=fixture.payload(),wf=data.workflow,row=wf.rows[0];
 const at=ms=>new Date(Date.parse(wf.axis.start)+ms).toISOString();
 wf.axis.end=at(12000);
 row.rounds=[{round:0},{round:null}];
 const original=row.intervals[0];
 row.intervals=[
  {...original,id:'split-build',type:'build_check',round:0,round_status:'multiple',start:at(1000),end:at(5000),duration_ms:4000,round_spans:[
   {start:at(1000),end:at(4000),round:0,duration_ms:3000},
   {start:at(4000),end:at(5000),round:null,duration_ms:1000}
  ]},
  {...original,id:'targeted-test',type:'targeted_test',round:null,round_status:'unclassified',start:at(4000),end:at(8023),duration_ms:4023}
 ];
 const server=await fixture.start(path.resolve('goassets/template/_task_mecca/framework/web'));
 let browser;
 try{
  browser=await require(runtime).chromium.launch({headless:true,executablePath:process.env.CHROME_EXECUTABLE});
  server.state.data=data;
  const page=await browser.newPage({viewport:{width:1440,height:1000}});
  await page.route('**/*',r=>r.request().url().startsWith(server.origin+'/')?r.continue():r.abort());
  await page.goto(server.origin+'/?project='+encodeURIComponent(fixture.project));
  await page.evaluate(({data,task,project,backlog})=>{
   Object.assign(state,{project,backlog,view:'backlog',detail:task.id,detailTask:task,raw:false,loadError:'',language:'en',
    snapshot:{all_items:{[task.id]:task},counts:{all:1,done:1},access:{status:'full'},workload:{agents:[]},attention:[]},
    listData:{items:[task],counts:{all:1,done:1}},hub:{projects:[]}});
   activityDetailViews.clear();
   activityDetailPrefs(task.id,project).round='unknown';
   activityDetailCache.set(activityDetailKey(task.id,project),data);
   render();
  },{data,task:fixture.task(data),project:fixture.project,backlog:fixture.backlog});
  const build=page.locator('[data-workflow-entry*="split-build"]').first();
  const popup=page.locator('.workflow-floating.is-pinned');
  const member=id=>popup.locator('[data-workflow-member*="'+id+'"]');
  const verify=async(id,duration)=>{
   const selected=popup.locator('.workflow-member[aria-pressed="true"]');
   assert.equal(await selected.count(),1);
   const key=await member(id).getAttribute('data-workflow-member');
   assert.equal(await selected.getAttribute('data-workflow-member'),key);
   assert.equal(await page.locator('[data-workflow-entry].is-selected').getAttribute('data-workflow-entry'),key);
   assert.notEqual(await selected.evaluate(el=>getComputedStyle(el).backgroundColor),'rgba(0, 0, 0, 0)');
   const raw=JSON.parse(await popup.locator('#workflowIntervalEvidence pre').textContent()).interval;
   assert.equal(raw.id,id);
   assert.equal(raw.duration_ms,duration);
  };
  await build.click();
  await popup.locator('.workflow-included-events').evaluate(el=>{el.open=true;});
  await verify('split-build',1000);
  await member('targeted-test').press('Enter');
  await verify('targeted-test',4023);
  assert.equal(await member('targeted-test').evaluate(el=>el===document.activeElement),true);
  await member('split-build').press('Enter');
  await verify('split-build',1000);
  await page.evaluate(()=>loadTaskActivity('FLOW-1',state.project,{force:true}));
  await verify('split-build',1000);
  await page.keyboard.press('Escape');
  assert.equal(await build.evaluate(el=>el===document.activeElement),true);
 }finally{
  await browser?.close();
  await server.close();
 }
});
