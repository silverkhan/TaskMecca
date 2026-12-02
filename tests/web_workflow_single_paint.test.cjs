const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const {execFileSync}=require('node:child_process');
const {performance}=require('node:perf_hooks');

const appPath='goassets/template/_task_mecca/framework/web/app.js';
function loadPaint(source){
 const time=source.slice(source.indexOf('function workflowTimeNS('),source.indexOf('function workflowIntervalBounds('));
 const start=source.indexOf('function workflowSinglePaint(');
 const end=source.indexOf('\nfunction ',start+1);
 const paint=source.slice(start,end);
 return vm.runInNewContext(time+paint+'\n({workflowTimeNS,workflowSinglePaint})');
}
const {workflowTimeNS,workflowSinglePaint}=loadPaint(fs.readFileSync(appPath,'utf8'));
const axis={start:'2026-11-05T00:00:00Z',end:'2026-11-05T00:00:01Z'};
const origin=workflowTimeNS(axis.start),at=offset=>origin+BigInt(offset);
const entry=(id,from,to,kind='activity',measured=kind==='activity')=>({
 interval:{id,kind,measured},fromNS:at(from),toNS:at(to)
});
const gap=(id,from,to,status)=>({id,from:at(from),to:at(to),status});
function ranges(slices){
 return Array.from(slices,({candidate,fromNS,toNS})=>[
  candidate.interval?.id??candidate.id,Number(fromNS-origin),Number(toNS-origin)
 ]);
}

test('single paint keeps clip boundaries, source order, status priorities and a one-nanosecond gap',()=>{
 const entries=[
  entry('closed-first',-1,4),
  entry('tied-covered',0,3),
  entry('open',1,13,'activity_open'),
  entry('closed-second',7,9),
  entry('unreported',12,15,'activity_unreported'),
  entry('execution',14,17,'execution_report'),
  entry('point',18,18),
  entry('end-clipped',999999999,1000000001)
 ];
 const gaps=[gap('wait',3,7,'confirmed_wait'),gap('unknown',4,16,'unmeasured')];
 assert.deepEqual(ranges(workflowSinglePaint(entries,gaps,axis)),[
  ['closed-first',0,4],['wait',4,7],['closed-second',7,9],['open',9,13],
  ['unreported',13,15],['execution',15,17],['end-clipped',999999999,1000000000]
 ]);
 assert.deepEqual(ranges(workflowSinglePaint([
  entry('before',0,100),entry('after',101,200)
 ],[],axis)),[['before',0,100],['after',101,200]]);
 assert.deepEqual(ranges(workflowSinglePaint([],[],axis)),[]);
});

// Opt-in: compare the deployed baseline and this worktree in the same Node VM
// configuration. Fixture construction and output comparison are outside timing.
const baseline=process.env.WORKFLOW_PAINT_BASELINE;
test('single paint baseline equality and median sparse/dense calculation cost',{skip:!baseline},()=>{
 const old=loadPaint(execFileSync('git',['show',baseline+':'+appPath],{encoding:'utf8'})).workflowSinglePaint;
 const medians=[];
 for(const n of [16,128,512,2048]){
  for(const density of ['sparse','nested']){
   const entries=Array.from({length:n},(_,i)=>density==='nested'?
    entry(i,i,2*n-i):entry(i,i*3,i*3+1));
   const ends=new Set(entries.flatMap(({fromNS,toNS})=>[fromNS,toNS]));
   assert.equal(ends.size,2*n);
   const actual=workflowSinglePaint(entries,[],axis),expected=old(entries,[],axis);
   assert.deepEqual(ranges(actual),ranges(expected));
   const repeats=31,samples=[[],[]],variants=[old,workflowSinglePaint];
   for(let i=0;i<12;i++)for(const calculate of variants)calculate(entries,[],axis);
   for(let i=0;i<repeats;i++){
    for(const index of [i%2,1-i%2]){
     const start=performance.now();
     variants[index](entries,[],axis);
     samples[index].push(performance.now()-start);
    }
   }
   const [baselineMs,candidateMs]=samples.map(values=>Number(values.sort((a,b)=>a-b)[repeats>>1].toFixed(4)));
   medians.push({density,n,uniqueEndpoints:ends.size,paintedRanges:actual.length,baselineMs,candidateMs});
  }
 }
 console.log(JSON.stringify({node:process.version,baseline,samples:31,medians}));
});
