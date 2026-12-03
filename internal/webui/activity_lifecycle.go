package webui

import (
    "sync"
    "time"

    "github.com/silverkhan/TaskMecca/internal/activity"
    "github.com/silverkhan/TaskMecca/internal/backlog"
)

type activityLifecycleEvidence struct {
    at time.Time
    byTask map[string][]activity.LifecycleFact
    findings int
}
const activityLifecycleTTL=3*time.Second
const activityLifecycleMaxProjects=4
var activityLifeCache=struct{
    sync.Mutex
    projects map[string]activityLifecycleEvidence
}{projects:map[string]activityLifecycleEvidence{}}

// Lifecycle facts are loaded only for the separately requested Activity panel,
// not on the critical backlog-detail HTML path. Repeated panel reads within the
// TTL avoid reopening every lifecycle event file.
func readActivityLifecycle(project,task string)([]activity.LifecycleFact,int,error){
    return readActivityLifecycleAt(project,task,time.Now().UTC())
}

func readActivityLifecycleAt(project,task string, now time.Time)([]activity.LifecycleFact,int,error){
    item,err:=loadActivityLifecycle(project,now)
    if err!=nil{return nil,0,err}
    var facts []activity.LifecycleFact
    for _,fact:=range item.byTask[task]{
        if !fact.OccurredAt.After(now)&&!fact.RecordedAt.After(now){
            facts=append(facts,fact)
        }
    }
    return facts,item.findings,nil
}

func loadActivityLifecycle(project string,now time.Time)(activityLifecycleEvidence,error){
    activityLifeCache.Lock()
    if item,ok:=activityLifeCache.projects[project];ok&&workflowCacheFresh(now,item.at,activityLifecycleTTL){
        activityLifeCache.Unlock()
        return item,nil
    }
    activityLifeCache.Unlock()
    scan,err:=backlog.ReadLifecycleTransitions(project)
    if err!=nil{return activityLifecycleEvidence{},err}
    byTask:=map[string][]activity.LifecycleFact{}
    for _,e:=range scan.Events{
        when,parseErr:=time.Parse(time.RFC3339Nano,e.OccurredAt)
        if parseErr!=nil{continue}
        recorded,err:=time.Parse(time.RFC3339Nano,e.RecordedAt)
        if e.RecordedAt!=""&&err!=nil{continue}
        byTask[e.TaskID]=append(byTask[e.TaskID],activity.LifecycleFact{
            EventID:e.EventID,TaskID:e.TaskID,Kind:e.Kind,OccurredAt:when,RecordedAt:recorded,EvidenceSource:e.EvidenceSource,Actor:e.Actor,AssignmentID:e.AssignmentID,AttemptID:e.AttemptID,
        })
    }
    snapshot:=activityLifecycleEvidence{at:now,byTask:byTask,findings:len(scan.Findings)}
    activityLifeCache.Lock()
    if latest,exists:=activityLifeCache.projects[project];!exists||!now.Before(latest.at){
        if !exists&&len(activityLifeCache.projects)>=activityLifecycleMaxProjects{
            victim:="";var oldest time.Time
            for id,item:=range activityLifeCache.projects{
                if victim==""||item.at.Before(oldest){victim,oldest=id,item.at}
            }
            delete(activityLifeCache.projects,victim)
        }
        activityLifeCache.projects[project]=snapshot
    }
    activityLifeCache.Unlock()
    return snapshot,nil
}
