//go:build darwin

package webui

import (
    "errors"
    "bytes"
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
    return testing.Testing() || os.Getenv(webServiceTestEnv) == "1" || PreviewMode() || !darwinWebInstallation() || hasGoTestAncestor()
}

// A Go test that does not link webui cannot set the marker checked above.
// Walk the local parent chain so that a built CLI and shell wrappers are covered.
var hasGoTestAncestor = sync.OnceValue(func() bool {
    lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
    if err != nil {
        return false
    }
    defer purego.Dlclose(lib)
    symbol, err := purego.Dlsym(lib, "proc_pidpath")
    if err != nil {
        return false
    }
    var processPath func(int32, *byte, uint32) int32
    purego.RegisterFunc(&processPath, symbol)
    path := make([]byte, 4096) // PROC_PIDPATHINFO_MAXSIZE on Darwin.
    for pid := os.Getppid(); pid > 1; {
        n := processPath(int32(pid), &path[0], uint32(len(path)))
        if n > 0 && n <= int32(len(path)) {
            name := filepath.Base(strings.TrimRight(string(path[:n]), "\x00"))
            if strings.HasSuffix(name, ".test") || (name == "go" && isGoTestDriver(pid)) {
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
    cmd := exec.Command("/bin/launchctl", append([]string{action}, args...)...)
    if action == "print" {
        return nil, cmd.Run()
    }
    return cmd.CombinedOutput()
}

func launchdUserDomain() string {
    return fmt.Sprintf("gui/%d",os.Getuid())
}

func launchdWebTarget() string {
    return launchdUserDomain()+"/"+launchdWebLabel
}

func launchdWebPlistPath() string {
    home,err:=os.UserHomeDir()
    if err!=nil || home=="" {
        return filepath.Join(webServiceDir(),launchdWebLabel+".plist")
    }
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

func launchdWebLoaded() bool {
    _,err:=launchdWebCommand("print",launchdWebTarget())
    return err==nil
}

// ManagedWebRegistration is read-only. It refuses to treat arbitrary user
// LaunchAgents as Task Mecca owned, even if their filename matches.
func ManagedWebRegistration() (string, bool, error) {
    if webProcessTestIsolation() { return "",false,nil }
    path := launchdWebPlistPath()
    data, err := os.ReadFile(path)
    if errors.Is(err, os.ErrNotExist) { return path, false, nil }
    if err != nil { return path, false, err }
    if !strings.Contains(string(data), "<key>Label</key><string>"+launchdWebLabel+"</string>") ||
       !strings.Contains(string(data), "<key>ProgramArguments</key>") {
        return path, false, fmt.Errorf("unrecognized launchd service at %s; preserving it", path)
    }
    return path, true, nil
}

// RemoveManagedWebRegistration is called only after StopService succeeds.
// It removes the Task Mecca launchd plist, never the enclosing directory.
func RemoveManagedWebRegistration() error {
    path, owned, err := ManagedWebRegistration()
    if err != nil || !owned { return err }
    if launchdWebLoaded() { return fmt.Errorf("Task Mecca launchd service still loaded; refusing to remove %s", path) }
    return os.Remove(path)
}

func stopManagedWebProcess() error {
    if !launchdWebLoaded() { return nil }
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
    if err:=os.MkdirAll(webServiceDir(),0755); err!=nil { return err }
    plistPath:=launchdWebPlistPath()
    if err:=os.MkdirAll(filepath.Dir(plistPath),0755); err!=nil { return err }

    if launchdWebLoaded() {
        if err:=stopManagedWebProcess(); err!=nil { return err }
        time.Sleep(100*time.Millisecond)
    }

    tmp:=plistPath+".tmp"
    if err:=os.WriteFile(tmp,[]byte(renderLaunchdPlist(exe,args,project)),0644); err!=nil { return err }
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

func managedWebProcessActive() bool {
    return launchdWebLoaded()
}

func prepareManagedWebRestart() (bool,error) {
    if webProcessTestIsolation() { return false,errWebProcessTestIsolation }
    if !launchdWebLoaded() { return false,nil }
    // The LaunchAgent uses KeepAlive=true. Once the current web process
    // exits after a graceful shutdown, launchd starts the upgraded binary.
    return true,nil
}

func launchdRollbackScript(exe,previous,targetInstance string,port int) string {
    if webProcessTestIsolation() { return "exit 1" }
    return launchdRollbackScriptWithKickstart(exe,previous,targetInstance,port,30,launchdWebKickstartCommand())
}

func shQuote(value string) string { return "'" + strings.ReplaceAll(value,"'","'\\''") + "'" }

func launchdWebKickstartCommand() string {
    return "/bin/launchctl kickstart -k "+shQuote(launchdWebTarget())
}
// The production wrapper always supplies the fixed LaunchAgent restart command.
// Execution fixtures inject a non-destructive command explicitly; management-home
// isolation alone cannot isolate launchctl's fixed gui/UID/com.taskmecca.web job.
func launchdRollbackScriptWithKickstart(exe,previous,targetInstance string,port,attempts int,kickstartCommand string) string {
    health:="http://127.0.0.1:"+strconv.Itoa(port)+"/api/health"
    notice:=upgradeRecoveryPath()
    // The watchdog starts before the current server shuts down. A plain 200
    // can therefore be the OLD process. Accept health only when the response
    // carries the instance ID passed to the restarted Web process.
    probe:="/usr/bin/curl -fsS --max-time 1 "+shQuote(health)+" 2>/dev/null | /usr/bin/grep -F "+shQuote("\\\"instance_id\\\":\\\""+targetInstance+"\\\"")+" >/dev/null 2>&1"
    rollbackID:="rollback-$(/bin/date -u +%Y%m%dT%H%M%SZ)-$"
    return "i=0; while [ $i -lt "+strconv.Itoa(attempts)+" ]; do sleep 1; if "+probe+"; then exit 0; fi; i=$((i+1)); done; " +
        "/bin/cp "+shQuote(previous)+" "+shQuote(exe)+"; /bin/chmod +x "+shQuote(exe)+"; /bin/mkdir -p "+shQuote(filepath.Dir(notice))+"; " +
        "/usr/bin/printf '%s\\n' '{\"id\":\"'"+rollbackID+"'\",\"status\":\"rolled_back\",\"at\":\"'$(/bin/date -u +%Y-%m-%dT%H:%M:%SZ)'\",\"message\":\"Upgraded Web failed health check; previous binary restored.\"}' > "+shQuote(notice)+"; " +
      kickstartCommand
}

func launchdRollbackWatchdog(exe,previous,targetInstance string,port int) error {
    if previous=="" { return nil }
    if webProcessTestIsolation() { return errWebProcessTestIsolation }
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
