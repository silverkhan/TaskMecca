//go:build darwin

package webui

import (
    "errors"
    "bytes"
    "debug/gosym"
    "debug/macho"
    "encoding/xml"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "strconv"
    "sync"
    "testing"
    "time"

    "github.com/ebitengine/purego"
    "golang.org/x/sys/unix"
)

const launchdWebLabel = "com.taskmecca.web"
const webServiceTestEnv = "TASK_MECCA_WEB_SERVICE_TEST"

func init() {
    if testing.Testing() {
        // Propagate isolation to ordinary executables built and run by a test.
        if err := os.Setenv(webServiceTestEnv, "1"); err != nil {
            panic(err)
        }
    }
}

func webProcessTestIsolation() bool {
    // testing.Testing also covers Go test binaries launched as helpers. The
    // environment setting carries isolation into separately built CLI binaries.
    return isolatedDarwinWebLaunch() || !darwinWebInstallation()
}

func isolatedDarwinWebLaunch() bool {
    return testing.Testing() || os.Getenv(webServiceTestEnv) == "1" || PreviewMode() || hasGoTestAncestor()
}

// A Go test that does not link webui cannot set the marker checked above.
// Walk the local parent chain so that a built CLI and shell wrappers are covered.
var darwinProcessPath = sync.OnceValue(func() func(int32, *byte, uint32) int32 {
    lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
    if err != nil { return nil }
    symbol, err := purego.Dlsym(lib, "proc_pidpath")
    if err != nil {
        _ = purego.Dlclose(lib)
        return nil
    }
    var processPath func(int32, *byte, uint32) int32
    purego.RegisterFunc(&processPath, symbol)
    return processPath
})

func darwinExecutableForPID(pid int) string {
    processPath := darwinProcessPath()
    if processPath == nil { return "" }
    path := make([]byte, 4096) // PROC_PIDPATHINFO_MAXSIZE on Darwin.
    n := processPath(int32(pid), &path[0], uint32(len(path)))
    if n <= 0 || n > int32(len(path)) { return "" }
    return strings.TrimRight(string(path[:n]), "\x00")
}

var hasGoTestAncestor = sync.OnceValue(func() bool {
    for pid := os.Getppid(); pid > 1; {
        if executable := darwinExecutableForPID(pid); executable != "" {
            name := filepath.Base(executable)
            if strings.HasSuffix(name, ".test") || (name == "go" && isGoTestDriver(pid)) || isCompiledGoTest(executable) {
                return true
            }
        }
        proc, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
        if err != nil || int(proc.Eproc.Ppid) == pid {
            return false
        }
        pid = int(proc.Eproc.Ppid)
    }
    return false
})

func managedServiceStatus() (ServiceState,error) {
    state, err := readServiceState()
    if errors.Is(err, os.ErrNotExist) { return ServiceState{}, nil }
    if err != nil { return ServiceState{}, err }
    if state.PID <= 1 || int(int32(state.PID)) != state.PID { return ServiceState{}, errors.New("invalid recorded Web service PID; preserving state") }
    live, err := unix.SysctlKinfoProc("kern.proc.pid", state.PID)
    if errors.Is(err, unix.ESRCH) || (err == nil && live.Proc.P_pid != int32(state.PID)) { return ServiceState{}, nil }
    if err != nil { return ServiceState{}, errors.New("cannot determine the recorded Web process; preserving state") }
    owner, err := currentDarwinWebExecutable()
    if err != nil { return ServiceState{}, err }
    if !sameExecutable(owner, darwinExecutableForPID(state.PID)) { return ServiceState{}, errors.New("recorded Web process does not identify this installation; preserving state") }
    state.Running = healthState(state)
    return state,nil
}

func inspectManagedServiceStatus() (ServiceState,error) { return managedServiceStatus() }

func isCompiledGoTest(executable string) bool {
    file, err := macho.Open(executable)
    if err != nil { return false }
    defer file.Close()
    text, pcln := file.Section("__text"), file.Section("__gopclntab")
    if text == nil || pcln == nil || pcln.Size > 32*1024*1024 { return false }
    data, err := pcln.Data()
    if err != nil { return false }
    table, err := gosym.NewTable(nil, gosym.NewLineTable(data, text.Addr))
    return err == nil && table.LookupFunc("testing.(*M).Run") != nil
}

func isGoTestDriver(pid int) bool {
    args, err := unix.SysctlRaw("kern.procargs2", pid)
    if err != nil || len(args) < 4 {
        return false
    }
    // Darwin puts an int argc and the executable path before padded argv.
    _, argv, ok := bytes.Cut(args[4:], []byte{0})
    if !ok {
        return false
    }
    _, afterArgv0, ok := bytes.Cut(bytes.TrimLeft(argv, "\x00"), []byte{0})
    subcommand, _, terminated := bytes.Cut(afterArgv0, []byte{0})
    return ok && terminated && string(subcommand) == "test"
}

var launchdWebCommand = runLaunchdWebCommand

func runLaunchdWebCommand(action string, args ...string) ([]byte, error) {
    if webProcessTestIsolation() {
        return nil, errWebProcessTestIsolation
    }
    return launchdCommand(action, args...)
}

func launchdCommand(action string, args ...string) ([]byte, error) {
    cmd := exec.Command("/bin/launchctl", append([]string{action}, args...)...)
    return cmd.CombinedOutput()
}

func launchdUserDomain() string {
    return fmt.Sprintf("gui/%d",os.Getuid())
}

func launchdWebTarget() string {
    return launchdUserDomain()+"/"+launchdWebLabel
}

func launchdWebPlistPath() string {
    home,err:=darwinAccountHome()
    if err!=nil { return "" }
    return filepath.Join(home,"Library","LaunchAgents",launchdWebLabel+".plist")
}

func xmlText(value string) string {
    var b bytes.Buffer
    _=xml.EscapeText(&b,[]byte(value))
    return b.String()
}

func renderLaunchdPlist(exe string,args []string,project string) string {
    var b strings.Builder
    b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
    b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
    b.WriteString("<plist version=\"1.0\">\n<dict>\n")
    b.WriteString("  <key>Label</key><string>"+launchdWebLabel+"</string>\n")
    b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
    b.WriteString("    <string>"+xmlText(exe)+"</string>\n")
    for _,arg:=range args {
        b.WriteString("    <string>"+xmlText(arg)+"</string>\n")
    }
    b.WriteString("  </array>\n")
    b.WriteString("  <key>WorkingDirectory</key><string>"+xmlText(project)+"</string>\n")
    b.WriteString("  <key>RunAtLoad</key><true/>\n")
    b.WriteString("  <key>KeepAlive</key><true/>\n")
    b.WriteString("  <key>ProcessType</key><string>Background</string>\n")
    b.WriteString("  <key>ThrottleInterval</key><integer>2</integer>\n")
    b.WriteString("  <key>StandardOutPath</key><string>"+xmlText(WebLogPath())+"</string>\n")
    b.WriteString("  <key>StandardErrorPath</key><string>"+xmlText(WebLogPath())+"</string>\n")
    home:=strings.TrimSpace(os.Getenv("TASK_MECCA_HOME"))
    transport:=os.Getenv("TASK_MECCA_TELEGRAM_TRANSPORT")
    if home!="" || transport=="disabled" {
        b.WriteString("  <key>EnvironmentVariables</key>\n  <dict>\n")
        if home!="" { b.WriteString("    <key>TASK_MECCA_HOME</key><string>"+xmlText(home)+"</string>\n") }
        if transport=="disabled" { b.WriteString("    <key>TASK_MECCA_TELEGRAM_TRANSPORT</key><string>disabled</string>\n") }
        b.WriteString("  </dict>\n")
    }
    b.WriteString("</dict>\n</plist>\n")
    return b.String()
}

func launchdRegistration(exe, path string) (bool, error) {
    if path == "" { return false, errors.New("cannot determine the macOS account LaunchAgent path") }
    if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) { return false, nil } else if err != nil { return false, err }
    if !ownsLegacyDarwinRegistration(exe, readOwnedServiceFile(path, 64*1024)) {
        return false, fmt.Errorf("launchd registration at %s does not identify this installation; preserving it", path)
    }
    return true, nil
}

func checkLaunchdWebJob(exe, plist string, registered bool) (bool, error) {
    return checkLaunchdWebJobWith(launchdWebCommand, exe, plist, registered)
}

func checkLaunchdWebJobWith(command func(string, ...string) ([]byte, error), exe, plist string, registered bool) (bool, error) {
    output, err := command("print", launchdWebTarget())
    if err != nil {
        // Only launchctl's explicit service-not-found response permits start.
        var status interface{ ExitCode() int }
        const launchctlServiceNotFound = 113
        if errors.As(err, &status) && (status.ExitCode() == int(unix.ESRCH) || status.ExitCode() == launchctlServiceNotFound) &&
            strings.Contains(string(output), "Could not find service \""+launchdWebLabel+"\"") { return false, nil }
        return false, errors.New("cannot determine the loaded Task Mecca launchd job; preserving it")
    }
    path, program := "", ""
    seenPath, seenProgram := false, false
    for _, line := range strings.Split(string(output), "\n") {
        if strings.HasPrefix(line, "\tpath = ") {
            if seenPath { return false, errors.New("ambiguous loaded launchd path; preserving it") }
            seenPath = true
            path = strings.TrimPrefix(line,"\tpath = ")
        }
        if strings.HasPrefix(line, "\tprogram = ") {
            if seenProgram { return false, errors.New("ambiguous loaded launchd program; preserving it") }
            seenProgram = true
            program = strings.TrimPrefix(line,"\tprogram = ")
        }
    }
    canonicalPlist, err := filepath.EvalSymlinks(plist)
    if !registered || err != nil || !sameExecutable(canonicalPlist, path) || !sameExecutable(exe, program) {
        return false, errors.New("loaded Task Mecca launchd job does not identify this installation; preserving it")
    }
    return true, nil
}

var currentDarwinWebExecutable = func() (string, error) {
    exe, err := os.Executable()
    if err != nil { return "", err }
    return filepath.EvalSymlinks(exe)
}

// ManagedWebRegistration reports only the installed CLI's registration.
func ManagedWebRegistration() (string, bool, error) {
    if webProcessTestIsolation() { return "",false,nil }
    exe, err := currentDarwinWebExecutable()
    if err != nil { return "", false, err }
    path := launchdWebPlistPath()
    owned, err := launchdRegistration(exe, path)
    if err != nil { return "", false, err }
    if _, err := checkLaunchdWebJob(exe, path, owned); err != nil { return "", false, err }
    return path, owned, nil
}

// RemoveManagedWebRegistration is called only after StopService succeeds.
// It removes the Task Mecca launchd plist, never the enclosing directory.
func RemoveManagedWebRegistration() error {
    path, owned, err := ManagedWebRegistration()
    if err != nil || !owned { return err }
    active, err := managedWebProcessActive()
    if err != nil { return err }
    if active { return fmt.Errorf("Task Mecca launchd service still loaded; refusing to remove %s", path) }
    return os.Remove(path)
}

func stopManagedWebProcess() error {
    if webProcessTestIsolation() { return nil }
    exe, err := currentDarwinWebExecutable()
    if err != nil { return err }
    return stopLaunchdWebJob(exe, launchdWebPlistPath())
}

func stopLaunchdWebJob(exe, path string) error {
    active, err := inspectLaunchdWebTarget(exe, path)
    if err != nil || !active { return err }
    output,err:=launchdWebCommand("bootout",launchdWebTarget())
    if err!=nil {
        msg:=strings.TrimSpace(string(output))
        if msg!="" {
            return fmt.Errorf("launchd bootout failed: %s",msg)
        }
        return fmt.Errorf("launchd bootout failed: %w",err)
    }
    return nil
}

func startManagedWebProcess(exe string,args []string,project string) error {
    if webProcessTestIsolation() { return errWebProcessTestIsolation }
    active, err := managedWebProcessActive()
    if err != nil { return err }
    if err:=os.MkdirAll(webServiceDir(),0755); err!=nil { return err }
    plistPath:=launchdWebPlistPath()
    if err:=os.MkdirAll(filepath.Dir(plistPath),0755); err!=nil { return err }

    if active {
        if err:=stopManagedWebProcess(); err!=nil { return err }
        time.Sleep(100*time.Millisecond)
    }

    file, err := os.CreateTemp(filepath.Dir(plistPath), ".task-mecca-launch-agent-*")
    if err != nil { return err }
    tmp := file.Name()
    defer os.Remove(tmp)
    _, writeErr := file.WriteString(renderLaunchdPlist(exe,args,project))
    if err := errors.Join(writeErr, file.Close()); err != nil { return err }
    if err:=os.Rename(tmp,plistPath); err!=nil { return err }

    output,err:=launchdWebCommand("bootstrap",launchdUserDomain(),plistPath)
    if err!=nil {
        msg:=strings.TrimSpace(string(output))
        if msg!="" {
            return fmt.Errorf("launchd bootstrap failed: %s",msg)
        }
        return fmt.Errorf("launchd bootstrap failed: %w",err)
    }
    return nil
}

func managedWebProcessActive() (bool,error) {
    if webProcessTestIsolation() { return false,nil }
    exe, err := currentDarwinWebExecutable()
    if err != nil { return false, err }
    return inspectLaunchdWebTarget(exe, launchdWebPlistPath())
}

func inspectLaunchdWebTarget(exe,path string) (bool,error) {
    owned, err := launchdRegistration(exe, path)
    if err != nil { return false, err }
    return checkLaunchdWebJob(exe, path, owned)
}

func prepareManagedWebRestart() (bool,error) {
    if webProcessTestIsolation() { return false,errWebProcessTestIsolation }
    // The LaunchAgent uses KeepAlive=true. Once the current web process
    // exits after a graceful shutdown, launchd starts the upgraded binary.
    return managedWebProcessActive()
}

func launchdRollbackScript(exe,previous,targetInstance string,port int) string {
    if webProcessTestIsolation() { return "exit 1" }
    return renderLaunchdRollbackScript(exe,previous,targetInstance,port,30,launchdRollbackOwnershipGuard(exe),launchdWebKickstartCommand())
}

func shQuote(value string) string { return "'" + strings.ReplaceAll(value,"'","'\\''") + "'" }

func launchdWebKickstartCommand() string {
    return "/bin/launchctl kickstart -k "+shQuote(launchdWebTarget())
}

func launchdRollbackOwnershipGuard(exe string) string {
    // Recheck just before the delayed watchdog mutates the executable or job.
    // Only the two top-level identity fields leave the launchctl pipeline.
    query := "/bin/launchctl print " + shQuote(launchdWebTarget()) + " 2>/dev/null | /usr/bin/awk "
    return "job_program=$(" + query + shQuote(`/^\tprogram = / { print substr($0,12) }`) +"); " +
        "job_path=$(" + query + shQuote(`/^\tpath = / { print substr($0,9) }`) + "); " +
        "[ \"$job_program\" -ef " + shQuote(exe) + " ] && [ \"$job_path\" -ef " + shQuote(launchdWebPlistPath()) + " ] || exit 1; "
}
// The production wrapper always supplies the fixed LaunchAgent restart command.
// Execution fixtures inject a non-destructive command explicitly; management-home
// isolation alone cannot isolate launchctl's fixed gui/UID/com.taskmecca.web job.
func launchdRollbackScriptWithKickstart(exe,previous,targetInstance string,port,attempts int,kickstartCommand string) string {
    return renderLaunchdRollbackScript(exe,previous,targetInstance,port,attempts,"",kickstartCommand)
}

func renderLaunchdRollbackScript(exe,previous,targetInstance string,port,attempts int,ownershipGuard,kickstartCommand string) string {
    health:="http://127.0.0.1:"+strconv.Itoa(port)+"/api/health"
    notice:=upgradeRecoveryPath()
    // The watchdog starts before the current server shuts down. A plain 200
    // can therefore be the OLD process. Accept health only when the response
    // carries the instance ID passed to the restarted Web process.
    probe:="/usr/bin/curl -fsS --max-time 1 "+shQuote(health)+" 2>/dev/null | /usr/bin/grep -F "+shQuote("\\\"instance_id\\\":\\\""+targetInstance+"\\\"")+" >/dev/null 2>&1"
    rollbackID:="rollback-$(/bin/date -u +%Y%m%dT%H%M%SZ)-$"
    return "i=0; while [ $i -lt "+strconv.Itoa(attempts)+" ]; do sleep 1; if "+probe+"; then exit 0; fi; i=$((i+1)); done; " +
        ownershipGuard +
        "/bin/cp "+shQuote(previous)+" "+shQuote(exe)+"; /bin/chmod +x "+shQuote(exe)+"; /bin/mkdir -p "+shQuote(filepath.Dir(notice))+"; " +
        "/usr/bin/printf '%s\\n' '{\"id\":\"'"+rollbackID+"'\",\"status\":\"rolled_back\",\"at\":\"'$(/bin/date -u +%Y-%m-%dT%H:%M:%SZ)'\",\"message\":\"Upgraded Web failed health check; previous binary restored.\"}' > "+shQuote(notice)+"; " +
      kickstartCommand
}

func launchdRollbackWatchdog(exe,previous,targetInstance string,port int) error {
    if previous=="" { return nil }
    if webProcessTestIsolation() { return errWebProcessTestIsolation }
    active, err := managedWebProcessActive()
    if err != nil { return err }
    if !active { return errors.New("Task Mecca launchd job disappeared before rollback watchdog start") }
    cmd:=exec.Command("/bin/sh","-c",launchdRollbackScript(exe,previous,targetInstance,port))
    cmd.Stdout=os.Stdout
    cmd.Stderr=os.Stderr
    if err:=cmd.Start(); err!=nil { return err }
    return cmd.Process.Release()
}

func detachedWebRestartWithRollback(exe string,args []string,project,previous string,port int) error {
    return detachedWebRestart(exe,args,project)
}

func detachedWebRestart(exe string,args []string,project string) error {
    if webProcessTestIsolation() { return errWebProcessTestIsolation }
    shellArgs:=append([]string{"-c","sleep 1; exec \"$@\"" ,"task-mecca-web-restart",exe},args...)
    cmd:=exec.Command("/bin/sh",shellArgs...)
    cmd.Dir=project
    cmd.Stdout=os.Stdout
    cmd.Stderr=os.Stderr
    return cmd.Start()
}
