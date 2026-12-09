const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm'),fixture=require('./helpers/workflow_fixture.cjs');
const source=fs.readFileSync('goassets/template/_task_mecca/framework/web/app.js','utf8');
function page(overrides={}){const context=vm.createContext({URLSearchParams,AbortController,fetch:async()=>({ok:true,json:async()=>({})}),location:{search:'?project=/fixtures/workflow'},navigator:{language:'ko'},history:{pushState(){}},queueMicrotask,setTimeout:()=>1,clearTimeout,document:{querySelector:()=>null,getElementById:()=>null,addEventListener(){}},localStorage:{getItem:()=>null,setItem(){},removeItem(){}},...overrides});vm.runInContext(source.slice(0,source.indexOf('\ntranslateChrome();'))+'\nglobalThis.workflowTest={state,loadTaskActivity,activityMetricsBody,activityDetailPrefs,workflowRoleClass,activityDetailSection,taskLifecycleSection,detailView,workflowIntervalType,workflowViewWindow,workflowSetWindow,workflowZoomWindow,workflowVisibleRange,activityDisplayDuration,workflowActivityLayout,workflowTimeNS,workflowEdgeState,workflowRoundIntervals,workflowFloatingContent,workflowRowSummary,workflowPlotHTML,workflowReviewSummary};',context);const api=context.workflowTest;Object.assign(api.state,{project:fixture.project,detail:'FLOW-1',detailTask:fixture.task(),language:'ko'});return api;}
test('workflow keeps full lifecycle range when all activity is unmeasured',()=>{const a=page(),data=fixture.payload('history'),html=a.activityMetricsBody(data,'FLOW-1');assert.match(html,/2시간 19분/);assert.match(html,/활동 미측정/);assert.match(html,/data-axis-end="2026-11-05T02:19:00Z"/);assert.equal((html.match(/data-workflow-row=/g)||[]).length,0);assert.doesNotMatch(html,/workflow-coverage-row/);assert.match(html,/workflowExecutionEvidence/);assert.match(html,/보완4차/);assert.doesNotMatch(html,/>0초<\/strong>/);});
test('one Agent and round has nineteen intervals in one row and round filter leaves the full axis intact',()=>{const a=page(),data=fixture.payload(),initial=a.activityMetricsBody(data,'FLOW-1');assert.equal((initial.match(/data-workflow-row=/g)||[]).length,1);assert.equal((initial.match(/data-workflow-interval=/g)||[]).length,19);const p=a.activityDetailPrefs('FLOW-1');p.round='0';a.workflowZoomWindow(data.workflow,p,.25);const filtered=a.activityMetricsBody(data,'FLOW-1');assert.doesNotMatch(filtered,/min-width:400%/);assert.equal(p.window.end-p.window.start,900000);assert.match(filtered,/data-axis-start="2026-11-05T00:00:00Z"/);assert.match(filtered,/data-axis-end="2026-11-05T01:00:00Z"/);assert.match(filtered,/最初|최초 작업/);});
test('role colors are semantic and concurrency, unknown rounds, outcomes and escaped details remain present',()=>{const a=page(),html=a.activityMetricsBody(fixture.payload('overlap'),'FLOW-1');assert.match(html,/wf-role-controller/);assert.match(html,/wf-role-worker/);assert.doesNotMatch(html,/data-workflow-row-expand=/);assert.equal((html.match(/wf-role-worker wf-kind-activity/g)||[]).length,2);assert.match(html,/data-workflow-row-outcome="needs_changes"/);assert.match(a.activityMetricsBody(fixture.payload("unknown"),"FLOW-1"),/회차 미분류/);assert.doesNotMatch(html,/<img onerror/);assert.match(html,/&lt;img/);assert.equal(a.workflowRoleClass('worker'),'worker');assert.equal(a.workflowRoleClass('new-kind'),'unknown');});
test('measured zero differs from missing review and stale evidence is explicit',()=>{const a=page(),zero=a.activityMetricsBody(fixture.payload('zero'),'FLOW-1');assert.match(zero,/>0초<\/strong>/);assert.match(zero,/Controller 검토<\/span><strong>미측정/);const stale=a.activityMetricsBody(fixture.payload('stale'),'FLOW-1');assert.match(stale,/원천이 오래됐습니다/);assert.match(stale,/마지막 원천 확인/);});
test('Lifecycle is independently visible immediately after summary with separate Workflow controls',()=>{const a=page(),task=fixture.task(),html=a.detailView(task);assert.match(a.activityDetailSection(task),/id="workflow"/);assert.match(a.activityDetailSection(task),/id="activityMetricsBody"/);const life=a.taskLifecycleSection(task);assert.match(life,/id="lifecycle"/);assert.match(life,/synthetic-register/);assert.doesNotMatch(life,/<details[^>]*id="workflowLifecycleEvents"/);assert.equal((html.match(/id="lifecycle"/g)||[]).length,1);assert.equal((html.match(/id="workflow"/g)||[]).length,1);assert.match(html,/<\/section><section[^>]*id="lifecycle"/);assert.ok(html.indexOf('id="human-summary"')<html.indexOf('id="lifecycle"'));assert.ok(html.indexOf('id="lifecycle"')<html.indexOf('id="workflow"'));assert.match(html,/data-detail-target="lifecycle"/);assert.match(html,/data-detail-target="workflow"/);assert.match(life,/data-toc-label="Lifecycle"/);});

test('unproved execution ends remain start-only and initial load errors have an explicit retry',()=>{const a=page(),html=a.activityMetricsBody(fixture.payload('history'),'FLOW-1');assert.doesNotMatch(html,/wf-start-only/);assert.match(html,/execution_report/);assert.match(html,/workflowExecutionEvidence/);assert.match(html,/처리 없음 · 완료/);const failure=a.activityMetricsBody({error:'HTTP 503'},'FLOW-1');assert.match(failure,/기록 다시 불러오기/);assert.match(failure,/본문은 계속 볼 수 있습니다/);assert.doesNotMatch(failure,/0초/);});

test('time window clamps both bounds, fits explicitly and does not follow new events automatically',()=>{const a=page(),wf=fixture.payload().workflow,p=a.activityDetailPrefs('FLOW-1'),v=a.workflowViewWindow(wf,p),start=v.start,end=v.end; a.workflowSetWindow(wf,p,start-1000,start+1000);assert.equal(p.window.start,start);assert.equal(p.window.end,start+2000);a.workflowSetWindow(wf,p,end-1000,end+1000);assert.equal(p.window.end,end);wf.axis.end=new Date(end+60000).toISOString();const kept=a.workflowViewWindow(wf,p);assert.equal(kept.end,end);p.window=null;assert.equal(a.workflowViewWindow(wf,p).end,end+60000);});
test('short nonzero milliseconds never read as measured zero or unmeasured',()=>{const a=page();assert.equal(a.activityDisplayDuration(250,true),'250밀리초');assert.equal(a.activityDisplayDuration(0,true),'0초');const html=a.activityMetricsBody(fixture.payload('short'),'FLOW-1');assert.match(html,/250밀리초/);assert.match(html,/0초/);assert.match(html,/execution_report/);assert.match(html,/Controller 검토<\/span><strong>미측정/);const start=Date.parse('2026-11-05T00:17:54Z');assert.match(a.workflowVisibleRange({start,end:start+72000},true),/17:54.*19:06/);});

test('missing boundaries stay unmeasured without a fabricated axis',()=>{const a=page(),html=a.activityMetricsBody(fixture.payload('none'),'FLOW-1');assert.match(html,/경계를 확인/);assert.doesNotMatch(html,/data-axis-start=/);assert.doesNotMatch(html,/0초/);});

test('visible range identifies dates for midnight and later days of a long lifecycle',()=>{const a=page(),start=new Date(2026,10,5,23,59).getTime(),end=start+120000,axis={start:new Date(2026,10,5,9).toISOString(),end:new Date(2026,10,8,9).toISOString()},label=a.workflowVisibleRange({start,end},true,axis);assert.match(label,/11\. 05\..*11\. 06\./);const later=new Date(2026,10,7,9).getTime();assert.match(a.workflowVisibleRange({start:later,end:later+45000},true,axis),/11\. 07\./);assert.match(a.workflowVisibleRange({start:later,end:later+45000},true,{start:new Date(later).toISOString(),end:new Date(later+60000).toISOString()}),/11\. 07\./);});


test('A63 exact-touch runs share outer paint while original source objects stay unchanged',()=>{const a=page(),wf=fixture.payload().workflow,row=wf.rows[0],before=JSON.stringify(wf),layout=a.workflowActivityLayout(row,wf.axis.end);assert.equal(layout.runs.length,1);assert.equal(layout.runs[0].entries.length,19);assert.equal(JSON.stringify(wf),before);const html=a.activityMetricsBody({workflow:wf},'FLOW-1');assert.equal((html.match(/class="workflow-run wf-role/g)||[]).length,1);assert.equal((html.match(/class="workflow-divider"/g)||[]).length,18);assert.equal((html.match(/data-workflow-interval=/g)||[]).length,19);});
test('A63 positive nanosecond gaps never join and equivalent timezone endpoints do join',()=>{const a=page(),row={id:'exact',role:'worker',intervals:[{id:'a',kind:'activity',start:'2026-11-05T00:00:00Z',end:'2026-11-05T00:00:01.000000000Z'},{id:'b',kind:'activity',start:'2026-11-05T00:00:01.000000001Z',end:'2026-11-05T00:00:02Z'}]},before=JSON.stringify(row);let l=a.workflowActivityLayout(row,'2026-11-05T01:00:00Z');assert.equal(l.runs.length,2);assert.equal(l.runs[1].fromNS-l.runs[0].toNS,1n);assert.equal(JSON.stringify(row),before);row.intervals[1]={...row.intervals[1],start:'2026-11-05T09:00:01+09:00'};assert.equal(a.workflowActivityLayout(row,'2026-11-05T01:00:00Z').runs.length,1);});
test('A63 lane layout preserves real overlaps and never treats source lane numbers as new time',()=>{const a=page(),row={id:'lane',intervals:[{id:'a',kind:'activity',start:'2026-11-05T00:00:00Z',end:'2026-11-05T00:02:00Z',lane:17},{id:'b',kind:'activity',start:'2026-11-05T00:01:00Z',end:'2026-11-05T00:03:00Z',lane:17},{id:'c',kind:'activity',start:'2026-11-05T00:02:00Z',end:'2026-11-05T00:04:00Z',lane:999}]},before=JSON.stringify(row),l=a.workflowActivityLayout(row,'2026-11-05T01:00:00Z');assert.equal(l.lanes,2);assert.equal(l.runs.length,2);assert.deepEqual(Array.from(l.runs[0].entries,e=>e.interval.id),['a','c']);assert.equal(l.runs[1].entries[0].interval.id,'b');assert.equal(JSON.stringify(row),before);});
test('A63 unverified ends do not prove a join and zero duration does not become missing activity',()=>{const a=page(),end='2026-11-05T00:01:00Z',row={id:'open',intervals:[{id:'open',kind:'activity_open',start:'2026-11-05T00:00:00Z',end:null},{id:'zero',kind:'activity',start:end,end,duration_ms:0,measured:true}]},l=a.workflowActivityLayout(row,end);assert.equal(l.runs.length,2);assert.equal(l.runs[0].open,true);assert.equal(l.runs[1].fromNS,l.runs[1].toNS);assert.equal(a.workflowActivityLayout({intervals:[]},end).runs.length,0);});
test('A63 Fit follows refreshed full bounds while a manual window stays in place',()=>{const a=page(),wf=fixture.payload().workflow,p=a.activityDetailPrefs('FLOW-1'),initial=a.workflowViewWindow(wf,p);wf.axis.end=new Date(initial.end+60000).toISOString();assert.equal(a.workflowViewWindow(wf,p).end,initial.end+60000);a.workflowSetWindow(wf,p,initial.start+600000,initial.start+1200000);const manual={...p.window};wf.axis.end=new Date(initial.end+120000).toISOString();assert.deepEqual({...a.workflowViewWindow(wf,p)},manual);p.window=null;assert.equal(a.workflowViewWindow(wf,p).end,initial.end+120000);});
test('A63 direction indicators describe source time outside each side and no empty/point tails',()=>{const a=page(),wf=fixture.payload().workflow,p=a.activityDetailPrefs('FLOW-1'),full=a.workflowViewWindow(wf,p);assert.equal(a.workflowEdgeState(wf,full).left,false);assert.equal(a.workflowEdgeState(wf,full).right,false);a.workflowSetWindow(wf,p,full.start,full.start+1000);assert.equal(a.workflowEdgeState(wf,p.window).left,false);assert.equal(a.workflowEdgeState(wf,p.window).right,true);a.workflowSetWindow(wf,p,full.end-1000,full.end);assert.equal(a.workflowEdgeState(wf,p.window).left,true);assert.equal(a.workflowEdgeState(wf,p.window).right,false);assert.equal(a.workflowEdgeState({axis:{}},null).left,false);const point={axis:{start:wf.axis.start,end:wf.axis.start}};assert.equal(a.workflowEdgeState(point,a.workflowViewWindow(point,{})).right,false);});

test('terminal provenance and missing phase end remain visible without measured activity ribbon',()=>{const a=page(),data=fixture.payload('history');const end=data.workflow.axis.end;data.workflow.rows=[{id:'w',role:'worker',agent_id:'native',round:0,intervals:[{id:'s',kind:'execution_report',attempt_id:'exact',start:data.workflow.axis.start,end,end_evidence:'native_terminal',end_evidence_source:'t3_structured',measured:false},{id:'a',kind:'activity_unreported',attempt_id:'exact',type:'requirements',start:data.workflow.axis.start,end,measured:false}]}];const html=a.activityMetricsBody(data,'FLOW-1');assert.match(html,/data-runtime-terminal="exact"/);assert.match(html,/t3_structured/);assert.match(html,/단계 종료 보고 누락/);assert.doesNotMatch(html,/data-workflow-row=/);assert.equal(a.workflowActivityLayout(data.workflow.rows[0],end).runs.length,0);assert.match(a.workflowIntervalType({...data.workflow.rows[0].intervals[0],end_evidence_source:'hook'},false),/hook/);});

// A72 distinguishes a default zero on missing boundaries from a verified zero.
test('reported wait keeps a known zero when lifecycle boundaries are available',()=>{const a=page(),payload=fixture.payload();payload.workflow.lifecycle.total_elapsed_ms=60000;payload.workflow.lifecycle.wait_ms=0;const html=a.activityMetricsBody(payload,'FLOW-1');assert.match(html,/Lifecycle에 보고된 대기: 0초/);});

test('the chart, interval popup, and session detail agree on full and filtered round evidence',()=>{
  const a=page(),wf=fixture.payload().workflow,row=wf.rows[0],start=row.intervals[0].start;
  const at=ms=>new Date(Date.parse(start)+ms).toISOString();
  const interval={...row.intervals[0],id:'split-build',type:'build_check',round:0,round_status:'multiple',
    start,end:at(4000),duration_ms:4000,round_spans:[
      {start,end:at(3000),round:0,duration_ms:3000},
      {start:at(3000),end:at(4000),round:null,duration_ms:1000}
    ]};
  row.intervals=[interval];
  row.rounds=[{round:0},{round:null}];
  const unchanged=JSON.stringify(wf);
  for(const [ko,labels,source] of [
    [false,['Multiple rounds','Initial work','Unclassified round'],'Source round Initial work'],
    [true,['여러 회차','최초 작업','회차 미분류'],'원시 회차 최초 작업']
  ]){
    for(const [index,round] of ['all','0','unknown'].entries()){
      const [shown]=a.workflowRoundIntervals(row,round),label=labels[index],duration=a.activityDisplayDuration(shown.duration_ms,ko);
      const chart=a.workflowPlotHTML(wf,{round},ko);
      const popup=a.workflowFloatingContent(row,shown,null,ko);
      const details=a.workflowRowSummary(row,ko,round);
      const build=chart.match(/<button[^>]*data-workflow-entry="[^"]*split-build[^"]*"[^>]*>/)?.[0];
      for(const html of [build,popup,details]){
        assert.ok(html.includes(label), label);
        assert.ok(html.includes(duration),duration);
      }
      for(const html of [popup,details])assert.ok(html.includes(source));
      if(round!=='all'){
        assert.equal(shown.source_bounds.duration_ms,4000);
        assert.equal(shown.source_bounds.round,0);
        assert.ok(popup.includes(a.activityDisplayDuration(4000,ko)));
      }
    }
    for(const [round,label] of [[0,labels[1]],[null,labels[2]],[2,ko?'보완2차':'Correction 2']]){
      const legacy={...interval,round,round_status:undefined,round_spans:undefined};
      const legacyRow={...row,round,rounds:[{round}],intervals:[legacy]};
      const selected=round===null?'unknown':String(round);
      const legacyWorkflow={...wf,rows:[legacyRow]};
      const chart=a.workflowPlotHTML(legacyWorkflow,{round:selected},ko);
      assert.ok(chart.match(/<button[^>]*data-workflow-entry="[^"]*split-build[^"]*"[^>]*>/)?.[0].includes(label));
      assert.ok(a.workflowFloatingContent(legacyRow,legacy,null,ko).includes(label));
      assert.ok(a.workflowRowSummary(legacyRow,ko,selected).includes(label));
      assert.equal(a.workflowRoundIntervals(legacyRow,selected)[0],legacy);
    }
  }
  assert.equal(JSON.stringify(wf),unchanged);
});

test('reported phases carry the same status in the chart, detail and popup in both languages',()=>{
  const a=page(),wf=fixture.payload().workflow,row=wf.rows[0];
  const at=offset=>new Date(Date.parse(wf.axis.start)+offset).toISOString();
  const phase=(id,kind,status,start,end)=>({id,kind,type:'targeted_test',phase_status:status,scope:'phase_participation',start,end,measured:false});
  row.intervals=[
    phase('switch','execution_report','observed_phase_switch',at(1000),at(4000)),
    phase('open','activity_open','current_open_phase',at(7000)),
    phase('terminal','activity_unreported','missing_terminal_report',at(4000),at(5000)),
    phase('stale','activity_open','phase_end_unverified',at(6000))
  ];
  row.activity_measurement={status:'partial',reasons:row.intervals.map(i=>i.phase_status)};
  row.observed_activity_ms=125;
  for(const [ko,labels] of [
    [true,['단계 전환 보고됨','단계 진행 중','단계 종료 보고 누락','마지막 보고 단계']],
    [false,['Phase switch reported','Phase in progress','phase-end report missing','Last reported phase']]
  ]){
    const chart=a.workflowPlotHTML(wf,a.activityDetailPrefs('FLOW-1'),ko);
    const detail=a.workflowRowSummary(row,ko,'all',wf);
    for(const [i,interval] of row.intervals.entries()){
      const name=labels[i],status=interval.phase_status;
      assert.ok(chart.includes(name));
      assert.ok(detail.includes(name));
      assert.ok(a.workflowIntervalType(interval,ko).includes(name));
      assert.match(chart,new RegExp('<button[^>]+data-workflow-state="'+status+'"[^>]+aria-label="[^"]*'+name));
    }
    assert.match(chart,/data-workflow-state="phase_end_unverified"[^>]*data-workflow-point-time=/);
    assert.match(detail, ko?/125밀리초/:/125\s?ms/);
  }
});


test('a newer revision has its own review and DB state alongside verified historical outcomes',()=>{
  const a=page(),wf=fixture.payload().workflow;
  const old='a'.repeat(40),next='b'.repeat(40),time=wf.axis.start;
  const report={commit:old,verdict:'needs_changes',decision_id:'review-link',linked_at:time,verified_at:time,
    result_observed_at:time,result_time_source:'native_terminal'};
  wf.review_progress={status:'observed',completed_count:1,reviews:[report],latest_reviewed:report,
    implementation:{commit:next,at:time},current_revision_review_state:'unknown'};
  for(const [ko,verified,unknown,unmeasured] of [
    [true,'확인된 완료 검수 1회','최신 수정본 검수 미확인','소요 시간 미측정'],
    [false,'1 verified completed review','Review of the latest revision unverified','Duration unmeasured']
  ]){
    const html=a.workflowReviewSummary(wf,ko);
    assert.ok(html.includes(verified));
    assert.ok(html.includes(unknown));
    assert.ok(html.includes(unmeasured));
    assert.ok(html.includes(ko?'결과 근거 시각':'Result evidence time'));
    assert.ok(html.includes(ko?'검증된 실행 종료':'Verified execution end'));
    assert.ok(html.indexOf(next)<html.indexOf(old));
    assert.doesNotMatch(html,/검수 상태 미확인|Review state unverified/);
  }
});

test('provider tools render generic Activity and retain work and source evidence in accessible details',()=>{
  const a=page(),data=fixture.payload('short');
  a.state.language='en';
  const row=data.workflow.rows.find(row=>row.intervals.some(interval=>interval.measured));
  const interval=row.intervals.find(interval=>interval.measured);
  Object.assign(interval,{type:'activity',end_evidence_source:'t3_native_tool',explanation:'Inspect Git source',explanation_origin:'type_default',evidence:'provider-tool-id'});
  const html=a.activityMetricsBody(data,'FLOW-1');
  assert.match(html,/data-workflow-type="activity"/);
  assert.match(html,/class="activity-timeline-duration-label">Activity /);
  assert.match(html,/aria-label="[^"]*Activity/);
  assert.match(html,/data-workflow-detail="[^"]*provider-tool-id/);
  const floating=a.workflowFloatingContent(row,interval,null,false);
  assert.match(floating,/Inspect Git source/);
  assert.match(floating,/T3 tool start and completion/);
  assert.match(floating,/provider-tool-id/);
});

test('workflow detail exposes the other activity reason and does not imply an unverified pair is measured',()=>{
  const a=page(), data=fixture.payload('short');
  const row=data.workflow.rows.find(row=>row.intervals.some(interval=>interval.measured));
  const interval={...row.intervals.find(interval=>interval.measured),kind:'operation_execution',type:'other',
    explanation:'',reason:'Waiting for an approved result',measured:false,start_event_id:'start-ack',
    end_event_id:'pending-end',end_evidence_source:'t3_native_tool'};
  const floating=a.workflowFloatingContent(row,interval,null,false);
  assert.match(floating,/Waiting for an approved result/);
  assert.match(floating,/Boundary IDs/);
  assert.match(floating,/start-ack.*pending-end/);
  assert.doesNotMatch(floating,/Measurement source|Measured duration/);
});


test('Activity correlates a pre-header abort, preserves warm evidence and retries cold or warm',async()=>{
  let deadline, nextID=0, fail=true;
  const ids=[];
  const view=page({
    crypto:{getRandomValues:bytes=>bytes.fill(++nextID)},
    setTimeout:callback=>{deadline=callback;return 1},
    fetch:async (_url,{headers,signal})=>{
      ids.push(headers['X-Activity-Request-ID']);
      if(!fail)return {ok:true,json:async()=>fixture.payload()};
      return new Promise((_,reject)=>signal.addEventListener('abort',()=>reject(Error('private endpoint')),{once:true}));
    }
  });
  const load=()=>view.loadTaskActivity('FLOW-1',fixture.project);
  const cold=load();
  deadline();
  const coldResult=await cold;
  assert.match(coldResult.error,/timed out/);
  assert.ok(coldResult.error.includes(ids[0]));
  assert.doesNotMatch(view.activityMetricsBody(coldResult,'FLOW-1'),/private endpoint/);
  assert.match(view.activityMetricsBody(coldResult,'FLOW-1'),/activityDetailRefresh/);
  fail=false;
  const recovered=await load();
  assert.ok(recovered.workflow);
  fail=true;
  const warm=load();
  deadline();
  const warmResult=await warm;
  assert.strictEqual(warmResult.workflow,recovered.workflow);
  assert.ok(warmResult._client_error.includes(ids[2]));
  assert.match(view.activityMetricsBody(warmResult,'FLOW-1'),/activityDetailRefresh/);
  fail=false;
  assert.equal((await load())._client_error,undefined);
  assert.equal(new Set(ids).size,4);
  ids.forEach(id=>assert.match(id,/^[a-f0-9]{32}$/));
});

test('Worker notes are visible without the managed workflow prompts',()=>{
  const a=page(),data=fixture.payload('history');
  data.work_record=true;
  data.work_notes=[{kind:'finish',recorded_at:data.workflow.axis.end,text:'<completed>'}];
  const html=a.activityMetricsBody(data,'FLOW-1');
  assert.match(html,/워커 작업 노트/);
  assert.match(html,/작업 완료.*&lt;completed&gt;/);
  assert.match(html,/실측 활동을 구분/);
  assert.doesNotMatch(html,/<completed>/);
  assert.doesNotMatch(html,/data-measurement-status/);
});

test('Root work Gantt groups by work type and distinguishes reported spans from observation',()=>{
  const a=page(),data=fixture.payload('history');
  const start=data.workflow.axis.start,end=data.workflow.axis.end;
  data.work_actor='/root';
  data.work_notes=[
    {kind:'phase-start',type:'research',span:'one',session:'left',recorded_at:start},
    {kind:'phase-end',type:'research',span:'one',session:'right',recorded_at:end},
    {kind:'phase-end',type:'research',span:'one',session:'left',recorded_at:end},
  ];
  data.workflow.rows=[{intervals:[{type:'implementation',start,end,measured:true}]}];
  const html=a.activityMetricsBody(data,'FLOW-1');
  assert.match(html,/작업 유형/);
  assert.match(html,/data-work-type="research"/);
  assert.match(html,/data-work-type="implementation"/);
  assert.equal([...html.matchAll(/root-work-span is-reported/g)].length,1);
  assert.equal([...html.matchAll(/root-work-span is-measured/g)].length,1);
  assert.doesNotMatch(html,/data-workflow-row=|workflowRound/);
});
