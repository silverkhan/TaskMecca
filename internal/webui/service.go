package webui

import (
    "bytes"
    "crypto/rand"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "time"
)

const DefaultPort = 18765

type ServiceState struct {
    PID int `json:"pid"`
    InstanceID string `json:"instance_id"`
    ControlToken string `json:"control_token,omitempty"`
    Host string `json:"host"`
    Port int `json:"port"`
    URL string `json:"url"`
    LocalURL string `json:"local_url,omitempty"`
    TailscaleURL string `json:"tailscale_url,omitempty"`
    TLSEnabled bool `json:"tls_enabled"`
    TLSError string `json:"tls_error,omitempty"`
    TailscaleManaged bool `json:"tailscale_managed,omitempty"`
    TailscaleMode string `json:"tailscale_mode,omitempty"`
    Version string `json:"version"`
    Project string `json:"project"`
    StartedAt string `json:"started_at"`
    Running bool `json:"running"`
}

func webHomeDir() string {
    if v:=strings.TrimSpace(os.Getenv("TASK_MECCA_HOME")); v!="" { return v }
    home,err:=os.UserHomeDir()
    if err!=nil || home=="" { return "." }
    return filepath.Join(home,".task-mecca")
}

func webServiceDir() string { return filepath.Join(webHomeDir(),"web") }

// GlobalWebRoot is the durable working directory for the managed Web service.
// Running "task-mecca web" must not treat the invoker's CWD as a project.
func GlobalWebRoot() string { return webServiceDir() }

func isGlobalWebRoot(project string) bool {
    if strings.TrimSpace(project)=="" { return false }
    abs,err:=filepath.Abs(project)
    if err!=nil { return false }
    return filepath.Clean(abs)==filepath.Clean(GlobalWebRoot())
}
func webStatePath() string { return filepath.Join(webServiceDir(),"state.json") }
func WebLogPath() string { return filepath.Join(webServiceDir(),"web.log") }
func upgradeRecoveryPath() string { return filepath.Join(webServiceDir(),"upgrade-recovery.json") }

type UpgradeRecoveryNotice struct {
    ID string `json:"id"`
    Status string `json:"status"`
    AttemptedVersion string `json:"attempted_version,omitempty"`
    RecoveredVersion string `json:"recovered_version,omitempty"`
    At string `json:"at"`
    Message string `json:"message,omitempty"`
}

func UpgradeRecoveryStatus() *UpgradeRecoveryNotice {
    data,err:=os.ReadFile(upgradeRecoveryPath())
    if err!=nil { return nil }
    var notice UpgradeRecoveryNotice
    if json.Unmarshal(data,&notice)!=nil || notice.ID=="" { return nil }
    return &notice
}

func randomHex(n int) (string,error) {
    raw:=make([]byte,n)
    if _,err:=rand.Read(raw); err!=nil { return "",err }
    return hex.EncodeToString(raw),nil
}

func NewServiceIdentity() (string,string,error) {
    id,err:=randomHex(12)
    if err!=nil { return "","",err }
    token,err:=randomHex(24)
    if err!=nil { return "","",err }
    return id,token,nil
}

func writeServiceState(state ServiceState) error {
    return writeServiceStateAt(webStatePath(), state)
}

func writeServiceStateAt(path string, state ServiceState) error {
    if err:=os.MkdirAll(filepath.Dir(path),0755); err!=nil { return err }
    data,err:=json.MarshalIndent(state,"","  ")
    if err!=nil { return err }
    tmp:=path+".tmp"
    if err=os.WriteFile(tmp,append(data,'\n'),0600); err!=nil { return err }
    return os.Rename(tmp,path)
}

func removeServiceState(instanceID string,pid ...int) {
    removeServiceStateAt(webStatePath(), instanceID, pid...)
}

func removeServiceStateAt(path, instanceID string, pid ...int) {
    data,err:=os.ReadFile(path)
    if err!=nil { return }
    var current ServiceState
    if json.Unmarshal(data,&current)==nil {
        if instanceID!="" && current.InstanceID!=instanceID { return }
        if len(pid)>0 && pid[0]>0 && current.PID!=pid[0] { return }
    }
    _=os.Remove(path)
}

func readServiceState() (ServiceState,error) {
    data,err:=os.ReadFile(webStatePath())
    if err!=nil { return ServiceState{},err }
    return decodeServiceState(data)
}

func decodeServiceState(data []byte) (ServiceState,error) {
    var state ServiceState
    if err:=json.Unmarshal(data,&state); err!=nil { return ServiceState{},err }
    return state,nil
}

func updateServiceState(instanceID string, apply func(*ServiceState)) error {
    state,err:=readServiceState()
    if err!=nil { return err }
    if state.InstanceID!=instanceID {
        return fmt.Errorf("Task Mecca Web service instance changed while updating state")
    }
    apply(&state)
    return writeServiceState(state)
}

func healthState(state ServiceState) bool {
    healthURL:=state.LocalURL
    if healthURL=="" { healthURL=state.URL }
    if healthURL=="" || state.InstanceID=="" { return false }
    client:=http.Client{Timeout:700*time.Millisecond}
    resp,err:=client.Get(strings.TrimRight(healthURL,"/")+"/api/health")
    if err!=nil { return false }
    defer resp.Body.Close()
    if resp.StatusCode!=http.StatusOK { return false }
    var payload map[string]any
    if json.NewDecoder(resp.Body).Decode(&payload)!=nil { return false }
    return fmt.Sprint(payload["instance_id"])==state.InstanceID
}

func IsTailscaleHost(host string) bool {
    return isTailscaleIPv4(net.ParseIP(strings.TrimSpace(host)))
}

func NormalizeManagedHost(host string) string {
    host=strings.TrimSpace(host)
    if host=="" || strings.EqualFold(host,"auto") { return "auto" }
    if IsTailscaleHost(host) { return "auto" }
    return host
}

// InspectServiceStatus does not remove stale state or modify any file.
// Uninstall --dry-run must be strictly read-only, including a stale Web PID.
func InspectServiceStatus() (ServiceState, error) {
    if webProcessTestIsolation() { return ServiceState{}, nil }
    state, err := readServiceState()
    if errors.Is(err, os.ErrNotExist) { return ServiceState{},nil }
    if err != nil { return ServiceState{},err }
    state.Running=healthState(state)
    state.ControlToken=""
    return state,nil
}

// InspectInstalledService validates the registered job and recorded process
// without changing the shared state directory.
func InspectInstalledService() (ServiceState, error) {
    if webProcessTestIsolation() { return ServiceState{}, nil }
    if _,err := managedWebProcessActive(); err != nil { return ServiceState{}, err }
    state,err := inspectManagedServiceStatus()
    state.ControlToken = ""
    return state,err
}

func ServiceStatus() ServiceState {
    state,err:=readServiceState()
    if err!=nil { return ServiceState{} }
    state.Running=healthState(state)
    if !state.Running { removeServiceState(state.InstanceID) }
    state.ControlToken=""
    return state
}

func serviceStatusWithToken() ServiceState {
    state,err:=readServiceState()
    if err!=nil { return ServiceState{} }
    state.Running=healthState(state)
    if !state.Running { removeServiceState(state.InstanceID) }
    return state
}

var errWebProcessTestIsolation = errors.New("managed Web processes are disabled in test isolation")

// CheckInstalledWebMutation guards CLI operations that also modify the
// installation or user-global settings outside the Web service manager.
func CheckInstalledWebMutation() error {
    if webProcessTestIsolation() {
        return errWebProcessTestIsolation
    }
    return nil
}

func StartService(config Config) (ServiceState,error) {
    legacy := false
    if webProcessTestIsolation() {
        var err error
        legacy, err = legacyWebStartup()
        if err != nil { return ServiceState{}, err }
        if !legacy { return ServiceState{}, errWebProcessTestIsolation }
    }
    if _, err := managedWebProcessActive(); err != nil { return ServiceState{},err }
    current, err := managedServiceStatus()
    if err != nil { return ServiceState{}, err }
    if current.Running {
        if legacy { return ServiceState{}, errors.New("a recorded Web process is already running; preserving it") }
        current.ControlToken = ""
        if config.OpenBrowser { openBrowser(current.URL) }
        return current,nil
    }
    id,token,err:=NewServiceIdentity()
    if err!=nil { return ServiceState{},err }
    if strings.TrimSpace(config.Host)=="" { config.Host="auto" }
    if config.Port<=0 { config.Port=DefaultPort }

    if !legacy {
        if err=os.MkdirAll(webServiceDir(),0755); err!=nil { return ServiceState{},err }
    }

    exe,err:=os.Executable()
    if err!=nil { return ServiceState{},err }
    exe,_=filepath.EvalSymlinks(exe)
    args:=[]string{"web","--foreground","--project",config.Project,"--host",config.Host,"--port",fmt.Sprint(config.Port),"--no-open","--web-instance-id",id,"--web-control-token",token}
    if config.Root!="" { args=append(args,"--root",config.Root) }
    // Managed Web is global infrastructure; do not tie its process working
    // directory to an initialized project (including an explicit --project).
    var finishLegacy func(bool) error
    if legacy {
        finishLegacy,err=startLegacyWebProcess(exe,args,GlobalWebRoot())
    } else {
        err=startManagedWebProcess(exe,args,GlobalWebRoot())
    }
    if err!=nil {
        return ServiceState{},err
    }

    deadline:=time.Now().Add(15*time.Second)
    for time.Now().Before(deadline) {
        time.Sleep(150*time.Millisecond)
        state,readErr:=readServiceState()
        if readErr==nil && state.InstanceID==id && healthState(state) {
            if finishLegacy != nil {
                if err := finishLegacy(true); err != nil { return ServiceState{},err }
            }
            state.Running=true
            state.ControlToken=""
            if config.OpenBrowser { openBrowser(state.URL) }
            return state,nil
        }
    }
    tail,_:=os.ReadFile(WebLogPath())
    if len(tail)>2000 { tail=tail[len(tail)-2000:] }
    err = fmt.Errorf("Task Mecca Web failed to start on %s:%d\n%s",config.Host,config.Port,strings.TrimSpace(string(tail)))
    if finishLegacy != nil { err = errors.Join(err,finishLegacy(false)) }
    return ServiceState{},err
}

func StopService() (ServiceState,error) {
    if webProcessTestIsolation() { return ServiceState{}, nil }
    active, err := managedWebProcessActive()
    if err != nil { return ServiceState{}, err }
    state, err := managedServiceStatus()
    if err != nil { return ServiceState{}, err }
    if !state.Running {
        if active {
            if err:=stopManagedWebProcess(); err!=nil { return state,err }
        }
        return state,nil
    }

    if active {
        if state.TailscaleManaged {
            if err:=disableOwnedTailscaleServe(state.Port); err!=nil { return state,err }
        }
        if err:=stopManagedWebProcess(); err!=nil { return state,err }
        deadline:=time.Now().Add(5*time.Second)
        for time.Now().Before(deadline) {
            time.Sleep(100*time.Millisecond)
            if !healthState(state) {
                removeServiceState(state.InstanceID)
                state.Running=false
                state.ControlToken=""
                return state,nil
            }
        }
        return ServiceState{},errors.New("Task Mecca Web launchd service did not stop within timeout")
    }

    controlURL:=state.LocalURL
    if controlURL=="" { controlURL=state.URL }
    endpoint:=strings.TrimRight(controlURL,"/")+"/api/admin/stop"
    req,err:=http.NewRequest(http.MethodPost,endpoint,bytes.NewReader(nil))
    if err!=nil { return ServiceState{},err }
    req.Header.Set("X-Task-Mecca-Control",state.ControlToken)
    client:=http.Client{Timeout:2*time.Second}
    resp,err:=client.Do(req)
    if err!=nil { return ServiceState{},err }
    _,_=io.Copy(io.Discard,resp.Body)
    _=resp.Body.Close()
    if resp.StatusCode!=http.StatusOK { return ServiceState{},fmt.Errorf("Web stop failed: HTTP %d",resp.StatusCode) }
    deadline:=time.Now().Add(5*time.Second)
    for time.Now().Before(deadline) {
        time.Sleep(100*time.Millisecond)
        if !healthState(state) {
            var cleanupErr error
            if state.TailscaleManaged {
                cleanupErr=disableOwnedTailscaleServe(state.Port)
            }
            removeServiceState(state.InstanceID)
            state.Running=false
            state.ControlToken=""
            if cleanupErr!=nil { return state,cleanupErr }
            return state,nil
        }
    }
    return ServiceState{},errors.New("Task Mecca Web did not stop within timeout")
}

func RestartService(config Config) (ServiceState,error) {
    if webProcessTestIsolation() {
        // StartService only admits an isolated installation through the
        // legacy enrollment path, where a vacant slot is required.
        return StartService(config)
    }
    if _, err := managedWebProcessActive(); err != nil { return ServiceState{}, err }
    current, err := managedServiceStatus()
    if err != nil { return ServiceState{}, err }
    if current.Running {
        if config.Host=="" || config.Host=="auto" {
            config.Host=NormalizeManagedHost(current.Host)
        }
        if config.Port<=0 || config.Port==DefaultPort { config.Port=current.Port }
        if _,err:=StopService(); err!=nil { return ServiceState{},err }
    }
    return StartService(config)
}


func StreamLogs(w io.Writer, follow bool) error {
    if err:=os.MkdirAll(webServiceDir(),0755); err!=nil { return err }
    file,err:=os.OpenFile(WebLogPath(),os.O_CREATE|os.O_RDONLY,0644)
    if err!=nil { return err }
    defer file.Close()
    if !follow {
        _,err=io.Copy(w,file)
        return err
    }
    for {
        if _,err=io.Copy(w,file); err!=nil { return err }
        time.Sleep(300*time.Millisecond)
    }
}
