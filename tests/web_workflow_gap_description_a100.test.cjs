// Actual shipped renderer; offline fixtures are not live measurement evidence.
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm'),path=require('node:path');
const source=fs.readFileSync(path.join(__dirname,'../goassets/template/_task_mecca/framework/web/app.js'),'utf8'),cut=source.slice(0,source.indexOf('\ntranslateChrome();'));
const fixture=require('./fixtures/workflow/gap-description-a100.json');
function load(language='ko'){
 const c=vm.createContext({URLSearchParams,AbortController,fetch(){throw Error('network forbidden')},location:{search:''},navigator:{language},history:{pushState(){}},queueMicrotask,setTimeout:()=>1,clearTimeout,document:{querySelector:()=>null,addEventListener(){}},localStorage:{getItem:()=>null,setItem(){},removeItem(){}}});
 vm.runInContext(cut+'\nglobalThis.a100={state,activityMetricsBody,workflowActivityLayout,workflowFloatingContent,workflowExplanationOrigin,workflowBrief,workflowRowSummary,workflowIntervalType,workflowFactLaneLayout:typeof workflowFactLaneLayout==="function"?workflowFactLaneLayout:null,workflowPackFactRail:typeof workflowPackFactRail==="function"?workflowPackFactRail:null};',c);c.a100.state.language=language;return c.a100;
}
test('A100 actual renderer includes open, execution-only, operation and unreported intervals in KO/EN',()=>{
 for(const language of ['ko','en']){const a=load(language),p=structuredClone(fixture),before=JSON.stringify(p),r=p.workflow.rows[0],layout=a.workflowActivityLayout(r,p.workflow.axis.end,true);assert.equal(layout.entries.length,5);assert.ok(layout.lanes>=2);
  const html=a.activityMetricsBody(p,'A100-FIXTURE');assert.ok((html.match(/data-workflow-interval=/g)||[]).length>=2);for(const interval of r.intervals)assert.ok(a.workflowRowSummary(r,language==='ko').includes('data-workflow-evidence-interval="'+interval.id+'"'));assert.match(html,language==='ko'?/상태 근거가 있는 시간/:/Time with state evidence/);assert.equal(JSON.stringify(p),before);
 }
});
test('A100 reported-only participation preserves incumbent Activity-only rendering and exact metrics',()=>{
 const classic=require('./helpers/workflow_fixture.cjs');
 for(const language of ['ko','en']){
  const a=load(language),p=classic.payload(),r=p.workflow.rows[0];r.intervals[0]={...r.intervals[0],type:'targeted_test',id:'eleven-second-test',duration_ms:11000,end:new Date(Date.parse(r.intervals[0].start)+11000).toISOString(),lane:37};
  const before=JSON.stringify(p.workflow),metric=JSON.stringify([r.observed_activity_ms,p.workflow.measurement]);
  const baseline=a.activityMetricsBody(p,'FLOW-1');assert.equal((baseline.match(/data-workflow-interval=/g)||[]).length,19);assert.equal((baseline.match(/data-workflow-execution=/g)||[]).length,0);assert.doesNotMatch(baseline,/wf-kind-execution_report|data-workflow-row-expand=/);assert.match(baseline,/height:18px/);assert.equal(a.workflowActivityLayout(r,p.workflow.axis.end).lanes,1);assert.equal(JSON.stringify(p.workflow),before);
  const execution={id:'duplicate-range',kind:'execution_report',type:'unclassified_execution',start:p.workflow.axis.start,end:p.workflow.axis.end,measured:false,lane:99,end_evidence:'reported_only'};r.intervals.push(execution);const reported=JSON.stringify(p.workflow);
  const html=a.activityMetricsBody(p,'FLOW-1');assert.equal((html.match(/data-workflow-interval=/g)||[]).length,19);assert.ok((html.match(/data-workflow-execution=/g)||[]).length>=1);assert.doesNotMatch(html,/data-workflow-row-expand=/);assert.match(html,/data-workflow-state="execution"/);assert.doesNotMatch(html,/data-workflow-row-expand=/);assert.match(a.workflowRowSummary(r,language==='ko'),/data-workflow-evidence-interval="duplicate-range"/);
  assert.equal(a.workflowActivityLayout(r,p.workflow.axis.end,true).lanes,2);assert.equal(a.workflowActivityLayout(r,p.workflow.axis.end).lanes,1);assert.equal(JSON.stringify([r.observed_activity_ms,p.workflow.measurement]),metric);assert.equal(JSON.stringify(p.workflow),reported);
  assert.match(html,/duplicate-range/);assert.match(html,/reported_only/);assert.match(html,language==='ko'?/미측정/:/unmeasured/i);assert.equal(r.intervals.at(-1),execution);
 }
});
test('A100 own interval explanation, exact marker reason, origins and session summary stay distinct',()=>{
 for(const language of ['ko','en']){const a=load(language),ko=language==='ko',r=fixture.workflow.rows[0];
  const interval=a.workflowFloatingContent(r,r.intervals[0],null,ko);assert.match(interval,/실제 구현 설명 &lt;원문&gt;/);assert.match(interval,ko?/작성된 설명/:/Written explanation/);
  assert.match(a.workflowFloatingContent(r,r.intervals[1],null,ko),ko?/유형 기본 설명/:/Type default explanation/);
  assert.match(a.workflowExplanationOrigin({explanation:'old'},ko),ko?/출처 미확인/:/origin unknown/);
  assert.match(a.workflowExplanationOrigin({explanation:'구현',explanation_origin:'written'},ko),ko?/작성된/:/Written/);
  const row=a.workflowFloatingContent(r,null,null,ko);assert.match(row,ko?/이 세션의 기록 현황/:/This session’s recorded scope/);assert.match(row,/등록 operation 확인/);
  const empty=a.workflowRowSummary({...r,intervals:[]},ko);assert.match(empty,ko?/관측 사건/:/Observed facts/);assert.doesNotMatch(empty,/Work description not recorded|모든 작업설명/);
  const marker=a.workflowFloatingContent(r,null,{kind:'gap',value:{status:'collection_failed',reason:'exact write denied',start:r.intervals[0].start,end:r.intervals[0].end,evidence:[]}},ko);assert.match(marker,/exact write denied/);assert.doesNotMatch(marker,/실제 구현 설명/);
 }
});
test('A100 immutable B653 and A96 source renders without rewriting historical evidence',()=>{
 const historical=require('./fixtures/workflow/b653-a96-regression-a100.json'),a=load();assert.equal(historical.a96_gaps.length,8);assert.equal(historical.historical_boundaries.stop_start_gap_ms,491.949);assert.equal(historical.historical_boundaries.after_task_activity_ms,67124);
 for(const sample of historical.samples){const before=JSON.stringify(sample),p={workflow:sample.workflow,events:sample.events,summary:sample.summary};assert.match(sample.sha256,/^[a-f0-9]{64}$/);assert.match(a.activityMetricsBody(p,sample.workflow.task_id),/workflow/);assert.equal(JSON.stringify(sample),before);}
});

const browserModule=process.env.WORKFLOW_PLAYWRIGHT_MODULE;
test('A100 Chromium fragment interaction and occluded source details',{skip:!browserModule&&!process.env.A100_CHROME,timeout:90000},async()=>{
 assert.ok(browserModule,'Set WORKFLOW_PLAYWRIGHT_MODULE to run the Chrome fixture');
 const {chromium}=require(browserModule),helper=require('./helpers/workflow_fixture.cjs');
 const server=await helper.start(path.resolve('goassets/template/_task_mecca/framework/web'));
 let browser;
 const proof=[];
 try{
  browser=await chromium.launch({headless:true,executablePath:process.env.A100_CHROME||process.env.CHROME_EXECUTABLE});
  for(const language of ['ko','en']){
   const context=await browser.newContext({viewport:{width:390,height:844},hasTouch:true,isMobile:true,deviceScaleFactor:1});
   await context.route('**/*',route=>route.request().url().startsWith(server.origin+'/')?route.continue():route.abort());
   await context.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}};window.setInterval=()=>0;});
   const page=await context.newPage();
   await page.goto(server.origin+'/?project='+encodeURIComponent(helper.project));
   await page.waitForFunction(()=>typeof state!=='undefined');
   const mount=async data=>{
    server.state.data=data;
    await page.evaluate(({data,model,project,backlog,language})=>{
     Object.assign(state,{project,backlog,view:'backlog',detail:model.id,detailTask:model,raw:false,loadError:'',language,sidebarMode:'expanded',
      snapshot:{all_items:{[model.id]:model},counts:{all:1,done:1},access:{status:'full'},workload:{agents:[]}},
      listData:{items:[model],counts:{all:1,done:1}},hub:{projects:[]}});
     activityDetailViews.clear();
     activityDetailCache.set(activityDetailKey(model.id,project),data);
     render();
    },{data,model:helper.task(data),project:helper.project,backlog:helper.backlog,language});
    await page.locator('.workflow-controls').scrollIntoViewIfNeeded();
   };
   const refresh=()=>page.evaluate(()=>loadTaskActivity(state.detail,state.project));
   const rerender=()=>page.evaluate(()=>renderActivityDetailControls(state.detail,state.project));
   const dialog=page.locator('.workflow-floating.is-pinned');
   const selected=()=>page.locator('[data-workflow-fragment].is-selected').getAttribute('data-workflow-fragment');
   const active=()=>page.evaluate(()=>document.activeElement.dataset.workflowFragment||document.activeElement.id);
   const exact=async()=>JSON.parse(await dialog.locator('#workflowIntervalEvidence pre').textContent());
   await mount(structuredClone(fixture));
   const chart=page.locator('.workflow-timeline-scroll'),entries=chart.locator('[data-workflow-entry]');
   assert.equal(await entries.count(),3);
   assert.equal(await chart.locator('[data-workflow-execution]').count(),0);
   const paint=await chart.locator('.workflow-agent-row').evaluateAll(rows=>rows.map(row=>[...row.querySelectorAll('.workflow-run-surface,.workflow-gap-paint')].map(node=>node.getBoundingClientRect().toJSON()).sort((a,b)=>a.left-b.left)));
   assert.ok(paint.every(row=>row.every((band,i)=>!i||row[i-1].right<=band.left+.1)));
   const widths=await page.evaluate(()=>({page:document.documentElement.scrollWidth,viewport:innerWidth}));
   assert.ok(widths.page<=widths.viewport);
   for(const entry of await entries.all()){
    await entry.scrollIntoViewIfNeeded();
    assert.equal(await entry.evaluate(node=>{const box=node.getBoundingClientRect();return document.elementFromPoint(box.x+box.width/2,box.y+box.height/2)?.closest('[data-workflow-entry]')===node;}),true);
    const sourceId=JSON.parse(await entry.getAttribute('data-workflow-entry'))[1];
    const fragment=await entry.getAttribute('data-workflow-fragment');
    await entry.hover();
    assert.equal(await entry.getAttribute('aria-describedby'),'workflowActivityFloating');
    await entry.click();
    assert.equal(await selected(),fragment);
    assert.equal((await exact()).interval.id,sourceId);
    await page.keyboard.press('Escape');
    assert.equal(await active(),fragment);
   }
   const open=chart.locator('.wf-kind-activity_open');
   assert.equal(await open.count(),2);
   const right=open.last(),rightKey=await right.getAttribute('data-workflow-fragment');
   assert.notEqual(rightKey,await open.first().getAttribute('data-workflow-fragment'));
   await right.focus();
   await rerender();
   assert.equal(await active(),rightKey);
   await page.keyboard.press('Enter');
   assert.equal((await exact()).interval.id,'activity_open');
   for(const update of [refresh,rerender,refresh]){
    await update();
    assert.equal(await selected(),rightKey);
    assert.equal((await exact()).interval.id,'activity_open');
   }
   await page.keyboard.press('Escape');
   assert.equal(await active(),rightKey);
   await page.locator('.workflow-row-label').first().tap();
   for(const interval of fixture.workflow.rows[0].intervals.slice(2)){
    const evidence=dialog.locator('[data-workflow-evidence-interval="'+interval.id+'"]');
    await evidence.locator('summary').focus();
    await page.keyboard.press('Enter');
    assert.deepEqual(JSON.parse(await evidence.locator('pre').innerText()),interval);
   }
   await page.keyboard.press('Escape');
   const before=await chart.evaluate(node=>node.querySelector('.workflow-timeline-canvas').dataset.viewStart);
   await page.locator('#workflowZoomIn').click();
   assert.notEqual(await chart.evaluate(node=>node.querySelector('.workflow-timeline-canvas').dataset.viewStart),before);
   await page.locator('#workflowFit').click();
   assert.equal(await chart.evaluate(node=>node.querySelector('.workflow-timeline-canvas').dataset.viewStart),before);

   // A measured middle phase splits both a confirmed wait and the native
   // execution source around it. The right anchors must reconcile separately.
   const overlapping=structuredClone(fixture),row=overlapping.workflow.rows[0];
   row.intervals=[
    {...row.intervals[0],start:'2026-11-05T00:25:00.000Z',end:'2026-11-05T00:30:00.000Z'},
    {...row.intervals[3],end:'2026-11-05T01:00:00.000Z'}
   ];
   row.gaps=[{status:'confirmed_wait',start:'2026-11-05T00:20:00.000Z',end:'2026-11-05T00:35:00.000Z'}];
   await mount(overlapping);
   const execution=chart.locator('[data-workflow-execution]'),wait=chart.locator('[data-workflow-gap="confirmed_wait"]');
   for(const category of [execution,wait]){
    assert.equal(await category.count(),2);
    const last=category.last(),key=await last.getAttribute('data-workflow-fragment');
    await last.focus();await page.keyboard.press('Enter');
    await refresh();
    assert.equal(await selected(),key);
    await rerender();
    assert.equal(await selected(),key);
    await page.keyboard.press('Escape');
    assert.equal(await active(),key);
   }
   const lastExecution=execution.last(),lastExecutionKey=await lastExecution.getAttribute('data-workflow-fragment');
   await lastExecution.focus();await page.keyboard.press('Enter');
   await page.evaluate(()=>{
    const wf=activityDetailCache.get(activityDetailKey(state.detail,state.project)).workflow;
    const start=Date.parse(wf.axis.start);
    workflowSetWindow(wf,activityDetailPrefs(state.detail),start+25*60000,start+50*60000);
    renderActivityDetailControls(state.detail,state.project);
   });
   assert.equal(await selected(),lastExecutionKey);
   // Restrict the viewport to the left fragment with the same source still
   // present. The old right anchor must close, without selecting the left.
   await page.evaluate(()=>{
    const wf=activityDetailCache.get(activityDetailKey(state.detail,state.project)).workflow;
    const start=Date.parse(wf.axis.start);
    workflowSetWindow(wf,activityDetailPrefs(state.detail),start,start+19*60000);
    renderActivityDetailControls(state.detail,state.project);
   });
   assert.equal(await dialog.count(),0);
   assert.equal(await chart.locator('.is-selected').count(),0);
   assert.equal(await active(),'workflowTimelineViewport');
   proof.push({language,width:390,visibleFragments:3,hiddenSources:3,refreshes:5,pointer:true,keyboard:true,touch:true,offscreenDismissal:true});
   await context.close();
  }
 }finally{await browser?.close();await server.close();}
 if(process.env.A100_BROWSER_EVIDENCE){
  const out=path.resolve(process.env.A100_BROWSER_EVIDENCE);fs.mkdirSync(out,{recursive:true});
  fs.writeFileSync(path.join(out,'browser-report.json'),JSON.stringify(proof,null,2));
 }
});

test('A100 missing terminal fields stay unknown in actual labels and accessible renderer text',()=>{
 for(const language of ['ko','en']){const a=load(language),ko=language==='ko',p=structuredClone(fixture),before=JSON.stringify(p),v=p.workflow.rows[0].intervals.find(i=>i.kind==='activity_unreported');
  const label=a.workflowIntervalType(v,ko);assert.match(label,ko?/실행 종료 근거 미확인/:/Execution end evidence unknown/);assert.doesNotMatch(label,/undefined|실행 종료 관측|Execution end observed/);
  const html=a.activityMetricsBody(p,'A100-TERMINAL');assert.doesNotMatch(html,/종료 관측 \(undefined\)|end observed \(undefined\)/);assert.match(a.workflowRowSummary(p.workflow.rows[0],ko),ko?/실행 종료 근거 미확인/:/Execution end evidence unknown/);
  assert.match(a.workflowIntervalType({...v,end_evidence:'native_terminal',end_evidence_source:'hook'},ko),/hook/);
  assert.match(a.workflowIntervalType({...v,end_evidence:'native_terminal',end_evidence_source:'unknown'},ko),ko?/근거 미확인/:/evidence unknown/);assert.match(a.workflowIntervalType({...v,runtime_terminal:{},end_evidence_source:'hook'},ko),ko?/근거 미확인/:/evidence unknown/);
  assert.equal(JSON.stringify(p),before,'no manufactured terminal state in source fixture');
 }
});

test('A100 overlap geometry wrappers pass hit testing to actual interval controls',()=>{
 const css=fs.readFileSync(path.join(__dirname,'../goassets/template/_task_mecca/framework/web/style.css'),'utf8');
 assert.match(css,/\.workflow-run\{[^}]*pointer-events:none/,'full-height geometry wrapper cannot intercept another lane');
 assert.match(css,/\.workflow-run \.workflow-interval\{[^}]*pointer-events:auto/,'actual buttons retain hover, click and bubbling viewport gestures');
 const a=load(),html=a.activityMetricsBody(structuredClone(fixture),'A100-HIT-STRUCTURE');
 assert.match(html,/data-workflow-entry=/);assert.ok((html.match(/data-workflow-interval=/g)||[]).length>=2);assert.match(a.workflowRowSummary(fixture.workflow.rows[0],true),/data-workflow-evidence-interval=/);
 // This checks the CSS contract and real renderer structure, not browser geometry.
});

test('A100 overlapping sources stay reachable from row evidence with one paint',()=>{
 const a=load('en'),p=structuredClone(fixture),row=p.workflow.rows[0],source=row.intervals[0];
 row.intervals=Array.from({length:12},(_,i)=>({...source,id:'dense-'+i,explanation:'Own source '+i}));
 const before=JSON.stringify(p),html=a.activityMetricsBody(p,'A100-GEOMETRY');
 assert.equal((html.match(/data-workflow-interval=/g)||[]).length,1);
 const details=a.workflowRowSummary(row,false);
 for(const interval of row.intervals){
   assert.ok(details.includes('data-workflow-evidence-interval="'+interval.id+'"'));
   assert.ok(details.includes(interval.explanation));
 }
 assert.match(html,/data-workflow-fact=/);
 assert.equal(JSON.stringify(p),before);
});
test('A100 coincident fact centers preserve exact time and select their own fact in separate vertical lanes',()=>{
 for(const language of ['ko','en']){
  const a=load(language),p=structuredClone(fixture),before=JSON.stringify(p),html=a.activityMetricsBody(p,'A100-FACT-PACK');let checked=0;
  for(const rail of html.matchAll(/class="workflow-fact-rail"[^>]*style="top:([0-9.]+)px;height:([0-9.]+)px"[^>]*>([\s\S]*?)<\/div>/g)){
   const boxes=[...rail[3].matchAll(/data-workflow-fact="([^"]+)"[^>]*style="left:([-0-9.]+)%;?([^"]*)"/g)].map(m=>({id:m[1],left:Number(m[2]),top:Number(m[3].match(/top:([-0-9.]+)px/)?.[1]??10)}));
   for(const b of boxes){const own=boxes.filter(v=>Math.abs(v.left-b.left)*1.6<13.5&&Math.abs(v.top-b.top)<13.5);assert.deepEqual(own.map(v=>v.id),[b.id],'actual renderer same-time fact centers must not share a hit area');checked++;}
   if(boxes.length===1)assert.equal(Number(rail[2]),28,'no collision keeps baseline rail');
   if(boxes.length===2){assert.equal(boxes[0].left,boxes[1].left,'horizontal timestamp is never offset');assert.equal(Number(rail[2]),56);}
  }
  assert.equal(checked,5);assert.equal(JSON.stringify(p),before);
  const points=[{x:100},{x:100},{x:112},{x:200}],raw=JSON.stringify(points),layout=a.workflowFactLaneLayout(points);assert.deepEqual(Array.from(layout.lanes),[0,1,2,0]);assert.equal(layout.count,3);assert.equal(JSON.stringify(points),raw);
  const nodes=points.map((p,i)=>({style:{left:i+'%'},dataset:{},getAttribute:()=>null,getBoundingClientRect:()=>({x:p.x-3.5,width:7})})),track={style:{}},rail={style:{top:'0px',height:'28px'},querySelectorAll:()=>nodes,closest:()=>track};
  a.workflowPackFactRail(rail);assert.deepEqual(nodes.map(n=>n.style.top),['10px','38px','66px','10px']);assert.equal(rail.style.height,'84px');assert.equal(track.style.height,'84px');assert.deepEqual(nodes.map(n=>n.style.left),['0%','1%','2%','3%']);
  points.forEach((p,i)=>p.x=i*40);a.workflowPackFactRail(rail);assert.equal(rail.style.height,'28px','resize/zoom can return to baseline');assert.equal(track.style.height,'28px');
 }
});
