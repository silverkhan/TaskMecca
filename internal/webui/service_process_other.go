//go:build !darwin

package webui

import (
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strconv"
    "strings"
)

func webProcessTestIsolation() bool { return false }

func legacyWebStartup() (bool,error) { return false,errWebProcessTestIsolation }
func CheckLegacyWebUninstall(string, string) error { return errWebProcessTestIsolation }
func startLegacyWebProcess(string, []string, string) (func(bool) error,error) { return nil,errWebProcessTestIsolation }

func startManagedWebProcess(exe string,args []string,project string) error {
    logFile,err:=os.OpenFile(WebLogPath(),os.O_CREATE|os.O_WRONLY|os.O_APPEND,0644)
    if err!=nil { return err }

    cmd:=exec.Command(exe,args...)
    cmd.Dir=project
    cmd.Stdout=logFile
    cmd.Stderr=logFile
    if err=cmd.Start(); err!=nil {
        _=logFile.Close()
        return err
    }
    _=logFile.Close()
    return cmd.Process.Release()
}

func managedWebProcessActive() (bool,error) { return false,nil }

func managedServiceStatus() (ServiceState,error) { return serviceStatusWithToken(),nil }
func inspectManagedServiceStatus() (ServiceState,error) { return InspectServiceStatus() }

// Non-macOS managed Web servers do not install a persistent launchd unit.
func ManagedWebRegistration() (string, bool, error) { return "", false, nil }
func RemoveManagedWebRegistration() error { return nil }
func RemoveInstalledWebOwnership(string) error { return nil }
func PrepareInstalledWebUpgrade() error { return nil }

func stopManagedWebProcess() error { return nil }

func prepareManagedWebRestart() (bool,error) { return false,nil }

func detachedWebRestart(exe string,args []string,project string) error {
    return detachedWebRestartWithRollback(exe,args,project,"",DefaultPort)
}

func launchdRollbackWatchdog(exe,previous,targetInstance string,port int) error { return nil }

func psQuote(value string) string { return "'" + strings.ReplaceAll(value,"'","''") + "'" }

func windowsRollbackScript(exe string,args []string,project,previous string,port int) string {
    return windowsRollbackScriptWithAttempts(exe,args,project,previous,port,30)
}

func windowsRollbackScriptWithAttempts(exe string,args []string,project,previous string,port,attempts int) string {
    quotedArgs:=make([]string,0,len(args))
    for _,arg:=range args { quotedArgs=append(quotedArgs,psQuote(arg)) }
    argList:="@("+strings.Join(quotedArgs,",")+")"
    startArgs:=""
    if len(args)>0 { startArgs=" -ArgumentList $args" }
    health:=psQuote("http://127.0.0.1:"+strconv.Itoa(port)+"/api/health")
    var b strings.Builder
    b.WriteString("$ErrorActionPreference='Stop'\r\n")
    b.WriteString("$exe="+psQuote(exe)+"\r\n$project="+psQuote(project)+"\r\n$args="+argList+"\r\n")
    if previous!="" {
        notice:=psQuote(upgradeRecoveryPath())
        noticeDir:=psQuote(filepath.Dir(upgradeRecoveryPath()))
        prev:=psQuote(previous)
        b.WriteString("function Restore-Previous([string]$reason){ New-Item -ItemType Directory -Force -Path "+noticeDir+" | Out-Null; Copy-Item -Force "+prev+" $exe; $n=@{id=[guid]::NewGuid().ToString();status='rolled_back';at=(Get-Date).ToUniversalTime().ToString('o');message=$reason}|ConvertTo-Json -Compress; [IO.File]::WriteAllText("+notice+",$n); Start-Process -FilePath $exe"+startArgs+" -WorkingDirectory $project }\r\n")
    }
    b.WriteString("Start-Sleep -Seconds 1\r\n")
    if previous!="" {
        marker:=psQuote(exe+".upgrade.state")
        b.WriteString("$handoff=''; for($i=0;$i -lt 35;$i++){ if(Test-Path "+marker+"){ $handoff=(Get-Content -Raw "+marker+").Trim(); Remove-Item -Force "+marker+" -ErrorAction SilentlyContinue; break }; Start-Sleep -Seconds 1 }\r\n")
        b.WriteString("if($handoff -eq 'rolled_back'){ Restore-Previous 'Upgrade replacement failed; previous binary restored.'; exit 0 }\r\n")
        b.WriteString("if($handoff -eq 'failed' -or $handoff -eq ''){ Restore-Previous 'Upgrade replacement handoff failed; previous binary restored.'; exit 0 }\r\n")
        b.WriteString("try { $p=Start-Process -FilePath $exe"+startArgs+" -WorkingDirectory $project -PassThru } catch { Restore-Previous 'Upgraded Web could not start; previous binary restored.'; exit 0 }\r\n")
        b.WriteString("$healthy=$false\r\nfor($i=0;$i -lt "+strconv.Itoa(attempts)+";$i++){ Start-Sleep -Seconds 1; try { $r=Invoke-WebRequest -UseBasicParsing -TimeoutSec 1 "+health+"; if($r.StatusCode -eq 200){$healthy=$true;break} } catch {} }\r\n")
        b.WriteString("if(-not $healthy){ try { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue } catch {}; try { $p.WaitForExit() } catch {}; Restore-Previous 'Upgraded Web failed health check; previous binary restored.' }\r\n")
    } else {
        b.WriteString("$p=Start-Process -FilePath $exe"+startArgs+" -WorkingDirectory $project -PassThru\r\n")
    }
    return b.String()
}

func unixRollbackScript(exe,previous string,port,attempts int) string {
    health:="http://127.0.0.1:"+strconv.Itoa(port)+"/api/health"
    notice:=upgradeRecoveryPath()
    q:=func(v string) string { return "'" + strings.ReplaceAll(v,"'","'\\''") + "'" }
    return "sleep 1; \"$@\" & child=$!; i=0; while [ $i -lt "+strconv.Itoa(attempts)+" ]; do sleep 1; if curl -fsS --max-time 1 "+q(health)+" >/dev/null 2>&1; then exit 0; fi; i=$((i+1)); done; kill $child >/dev/null 2>&1 || true; cp "+q(previous)+" "+q(exe)+"; chmod +x "+q(exe)+"; mkdir -p "+q(filepath.Dir(notice))+"; printf '%s\\n' '{\"id\":\"rollback-'$(date -u +%Y%m%dT%H%M%SZ)'-$\",\"status\":\"rolled_back\",\"at\":\"'$(date -u +%Y-%m-%dT%H:%M:%SZ)'\",\"message\":\"Upgraded Web failed health check; previous binary restored.\"}' > "+q(notice)+"; exec \"$@\"" 
}

func detachedWebRestartWithRollback(exe string,args []string,project,previous string,port int) error {
    if runtime.GOOS=="windows" {
        helper,err:=os.CreateTemp("","task-mecca-web-restart-*.ps1")
        if err!=nil { return err }
        helperPath:=helper.Name()
        if _,err=helper.WriteString(windowsRollbackScript(exe,args,project,previous,port)); err!=nil { _=helper.Close(); return err }
        if err=helper.Close(); err!=nil { return err }
        cmd:=exec.Command("powershell.exe","-NoProfile","-ExecutionPolicy","Bypass","-File",helperPath)
        cmd.Dir=project
        if err=cmd.Start(); err!=nil { return err }
        return cmd.Process.Release()
    }

    script:=unixRollbackScript(exe,previous,port,30)
    if previous=="" { script="sleep 1; \"$@\" & child=$!; wait $child" }
    shellArgs:=append([]string{"-c",script,"task-mecca-web-restart",exe},args...)
    cmd:=exec.Command("sh",shellArgs...)
    cmd.Dir=project
    cmd.Stdout=os.Stdout
    cmd.Stderr=os.Stderr
    return cmd.Start()
}
