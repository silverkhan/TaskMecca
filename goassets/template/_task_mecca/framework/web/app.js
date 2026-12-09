function normalizedBacklogSort(value) {
  return ['recently_registered','id_desc','id_asc','updated_desc','updated_asc'].includes(value)?value:'recently_registered';
}
function normalizedRegistrationTimestamp(value) {
  const match=/^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d{1,9}))?(Z|[+-]\d{2}:\d{2})$/.exec(value||'');
  if(!match)return '';
  // Date.parse rolls impossible calendar dates forward. Reject them before
  // conversion so an invalid historical event cannot become registration proof.
  const [year,month,day,hour,minute,second]=match[1].split(/\D/).map(Number);
  const leap=year%4===0 && (year%100!==0 || year%400===0);
  const days=[31,leap?29:28,31,30,31,30,31,31,30,31,30,31];
  if(month<1 || month>12 || day<1 || day>days[month-1] || hour>23 || minute>59 || second>59)return '';
  if(match[3]!=='Z' && (Number(match[3].slice(1,3))>23 || Number(match[3].slice(4,6))>59))return '';
  // Convert whole seconds only; retain the original fractional nanoseconds.
  const seconds=Date.parse(match[1]+match[3]);
  if(!Number.isFinite(seconds))return '';
  const utc=new Date(seconds);
  if(utc.getUTCFullYear()<0 || utc.getUTCFullYear()>9999)return '';
  return utc.toISOString().slice(0,19)+'.'+(match[2]||'').padEnd(9,'0')+'Z';
}
function registrationSortKey(task) {
  const key=task.registration_sort_key;
  if(key && normalizedRegistrationTimestamp(key)===key)return key;
  // Older full snapshots already carry verified canonical event provenance.
  // Never use created_at, file/observation events, assigned or updated_at.
  return (task.lifecycle?.events||[]).filter(event=>event.kind==='registered' && event.source==='durable_lifecycle')
    .map(event=>normalizedRegistrationTimestamp(event.at)).filter(Boolean).sort()[0]||'';
}
function compareRegistration(a,b) {
  // Only the server's verified, fixed-width UTC key is registration evidence.
  // Compare strings to preserve nanoseconds; Date.parse would collapse them.
  const left=registrationSortKey(a),right=registrationSortKey(b);
  if(left!==right)return left?(right?(left>right?-1:1):-1):1;
  const leftID=String(a.id),rightID=String(b.id);
  return leftID===rightID?0:(leftID<rightID?-1:1);
}
const state = {
 userAttention:[],userAttentionContext:'',userAttentionObservedAt:0,
 attentionScopes:{},attentionScopeObserved:{},commonUserAttention:{},commonUserRevision:{},commonAttentionOpen:false,sessionWarnings:[],operationsRequest:0,operationPayload:{},
  notificationCenterTab:'history',notificationHistoryPage:1,notificationHistoryNew:0,notificationHistoryVersions:{},notificationHistoryLoaded:false,notificationHistory:[],notificationHistoryRequest:0,notificationHistoryLoading:false,notificationHistoryErrors:[],diagnosticSnapshots:{},diagnosticRequests:{},
  snapshot: null,
  listData: null,
  listRevalidating:false,listDataContext:'',
  detailTask: null,
  detailLifecycleError: '',
  eventSource: null,
  eventStreamKey: '',
  view: 'hub',
  hub: null,
  logStorage: null, logStorageBusy:false, logStorageProject:'', logStorageError:'', logStorageMessage:'',
  hubManagement: {projects:[],archives:[]},
  hubHistoryExpanded: localStorage.getItem('task-mecca-hub-history-expanded-v1') === '1',
  loadError: '',
  project: new URLSearchParams(location.search).get('project') || '',
  lastProject: localStorage.getItem('task-mecca-last-project') || new URLSearchParams(location.search).get('project') || '',
  statusFilters: ['all'],
  tagFilters: [],
  tagExplorerOpen: false,
  query: '',
  detail: null,
  raw: false,
  lastFetch: 0,
  lastHubFetch: 0,
  theme: (()=>{ const preference=localStorage.getItem('task-mecca-theme'); return ['dark','light','system'].includes(preference)?preference:'dark'; })(),
  palette: (()=>{ const saved=localStorage.getItem('task-mecca-palette'); const palette=['mecca','slate'].includes(saved)?saved:'mecca'; if(localStorage.getItem('task-mecca-palette-version')!=='2')localStorage.setItem('task-mecca-palette-version','2'); return palette; })(),
  manual: null,
  manualTab: 'quick',
  backlog: localStorage.getItem('task-mecca-backlog-folder') || '',
  listPage: 1,
  listPageMode: localStorage.getItem('task-mecca-list-page-mode-v1') || 'auto',
  listPageSize: Number(localStorage.getItem('task-mecca-list-page-size') || localStorage.getItem('task-mecca-done-page-size') || 20),
  autoListPageSize: 8,
  listSort: normalizedBacklogSort(localStorage.getItem('task-mecca-list-sort-v2')),
  selectedIndex: 0,
  sidebarMode: ['auto','expanded','compact'].includes(localStorage.getItem('task-mecca-sidebar-mode')) ? localStorage.getItem('task-mecca-sidebar-mode') : (localStorage.getItem('task-mecca-sidebar-collapsed') === '0' ? 'expanded' : 'auto'),
  sidebarCollapsed: true,
  sidebarPeek: false,
  mobileNavOpen: false,
  projectMenuOpen: false,
  openProjects: (()=>{ try { const raw=JSON.parse(localStorage.getItem('task-mecca-open-projects')||'[]'); return Array.isArray(raw)?raw:[]; } catch(_) { return []; } })(),
  language: localStorage.getItem('task-mecca-language') || (navigator.language?.toLowerCase().startsWith('ko') ? 'ko' : 'en'),
  manualByLanguage: {},
  notificationSettings: (()=>{ try { return {...{intervention:true,completed:true,stalled:true},...JSON.parse(localStorage.getItem('task-mecca-notifications')||'{}')}; } catch(_) { return {intervention:true,completed:true,stalled:true}; } })(),
  previousTasksByProject: (()=>{ try { const raw=JSON.parse(localStorage.getItem('task-mecca-previous-tasks')||'{}'); return raw&&typeof raw==='object'?raw:{}; } catch(_) { return {}; } })(),
  versionInfo: null,
  versionCheckError: '',
  contentRevision: '',
  signalRevision: '',
  pendingObservedRevision: '',
  contentStateSnapshot: [],
  pendingContentUpdate: false,
  pendingContentReason: '',
  pendingContentChanges: [],
  eventStreamInitialized: false,
  attentionRevision: '',
  attentionRevisionKey: '',
  releaseNotes: [],
  releaseNotesTotal: 0,
  releaseNotesHasMore: false,
  releaseNotesLoaded: false,
  releaseNotesLoading: false,
  releaseNoteDetails: {},
  releaseNoteExpanded: '',
  releaseNotePopup: null,
  releaseNotePopupMode: 'installed',
  releaseNotePopupCheckedVersion: '',
  runtimeHistoryOpen: false,
  runtimeHistoryLoading: false,
  runtimeHistoryError: '',
  runtimeHistory: {items:[],page:1,page_size:20,total:0,total_pages:0,retention:{}},
  runtimeAttemptDisclosure: {},
  runtimeTransitionDisclosure: {},
  runtimeStorageOpen: false,
  runtimeStorageLoading: false,
  runtimeStorageError: '',
  runtimeStorage: null,
  storageBusy: false,
  storageError: '',
  storageRuntime: null,
  storageProject: '__all__',
  storageGlobal: null,
  runtimeRootDisclosure: {},
  workloadSessionProject: localStorage.getItem('task-mecca-workload-session-project')||'',
  workloadSessions: null, workloadSessionsError: '', workloadSessionsLoading: false,
  workloadSessionProjectsLoading: false, workloadSessionProjectsError: '',
  workloadSessionEpoch: 0, workloadSessionRequest: 0, workloadSessionDetails: {},
  workloadSessionDisclosure: {}, workloadHistoricalDisclosure: {}, workloadSessionRawDisclosure: {}, workloadSessionDetailPages: {},
  runtimeRootListOpen: false,
  runtimeRootListLoading: false,
  runtimeRootListError: '',
  runtimeRootList: {items:[],page:1,page_size:10,total:0,total_pages:0,counts:{}},
  runtimeHookStatus: null,
  runtimeHookStatusLoading: false,
  projectNotificationSettings: [],
  projectNotificationSettingsLoading: false,
  projectNotificationSettingsLoaded: false,
  telegramSetupInstance:'',telegramSetupBootPending:false,telegramSetupBootShown:false,
  projectNotificationSettingsError: '',
  previewBuilds:[],previewInstances:[],previewLoading:false,previewLoaded:false,
  previewError:'',previewMessage:'',previewSearch:'',previewFilter:'all',previewActionBusy:0,
  executionTarget:null,executionSwitchSupported:true,executionSwitchOS:'',
  operationRevision: '',
};


function currentProjectData() {
  return state.view==='backlog' && state.listData ? state.listData : state.snapshot;
}

const LANGUAGES = {
  ko: { label: '한국어', locale: 'ko-KR' },
  en: { label: 'English', locale: 'en-US' },
};
const I18N = {
  ko: {
    backlog:'백로그', operations:'운영', help:'도움말', workload:'워크로드', attention:'확인 필요', issues:'이슈', manual:'사용자 매뉴얼', searchPlaceholder:'ID, 제목, 요구사항, 수용 기준 검색…', backlogFolder:'백로그', language:'언어', refresh:'새로고침', refreshWithUpdates:'새로고침 및 업데이트 확인', refreshChecking:'데이터와 신규 업데이트 확인 중…', refreshUpToDate:'최신 버전입니다', refreshUpdateFound:'새 업데이트: {version}', refreshCheckFailed:'업데이트 확인 실패', refreshDataFailed:'화면 데이터 새로고침 실패', themeSystem:'시스템', themeLight:'라이트', themeDark:'다크', accessUnchecked:'권한 미확인', loading:'Task Mecca 불러오는 중…', projectLoading:'{project} 불러오는 중…', disconnected:'연결 끊김', projectShortcut:'프로젝트 이동', projectCycle:'이전/다음 프로젝트 (순환)', projectCycleShort:'이전/다음', move:'이동', open:'열기', back:'뒤로', search:'검색', page:'페이지', status:'상태', all:'전체', ready:'등록됨', working:'작업 중', hold:'보류', blocked:'차단', done:'완료', todo:'할 일', active:'활성', quiet:'조용함', stale:'정체', workerMissing:'워커 없음', runtimeUnknown:'런타임 미확인', awaitingFinalize:'완료 처리 필요', needsUser:'사용자 개입 필요', stalled:'정체 확인 필요', notificationSettings:'알림 설정', telegramNotifications:'Telegram 알림', telegramBotToken:'Bot Token', telegramConnect:'봇 확인', telegramFindChat:'연결 확인', telegramTest:'테스트 알림', telegramDisconnect:'연결 해제', telegramGuide:'BotFather에서 봇을 만든 뒤 Token을 입력하세요. 봇 확인 후 Telegram에서 해당 봇에 /start를 보내고 연결 확인을 누르세요.', telegramConnected:'Telegram 연결됨', telegramConfigured:'봇 확인됨 · /start 후 연결 확인', telegramNotConfigured:'Telegram 미연결', notifyRegistered:'작업 등록', notifyStarted:'작업 착수', notifyApproval:'승인 필요', notifyInterrupted:'실행 중단/오류', notifyRuntimeUnknown:'실행 상태 확인 필요', notifyFinalize:'완료 처리 필요', notificationTestSent:'테스트 알림을 전송했습니다.', telegramAllOn:'전체 켜기', telegramAllOff:'전체 끄기', browserNotifications:'이 기기의 브라우저 알림', browserNotificationsGuide:'Task Mecca를 열어 둔 이 브라우저/기기의 시스템 알림으로 표시합니다. Telegram 알림과는 별도로 설정됩니다.', allowBrowserNotifications:'브라우저 알림 권한 허용', notifyIntervention:'사용자 개입 필요', notifyCompleted:'태스크 완료', notifyStalled:'작업 정체', notificationsBlocked:'브라우저에서 알림이 차단되어 있습니다.', notificationsOn:'알림 켜짐', notificationsOff:'알림 꺼짐', notificationsPermissionNeeded:'브라우저 알림을 켜야 실제 알림을 받을 수 있습니다.', notificationsDeniedGuide:'브라우저 주소창의 사이트 설정에서 알림을 허용한 뒤 페이지를 새로고침하세요.', notificationTypesDisabled:'알림 유형이 모두 꺼져 있습니다.', sort:'정렬', perPage:'페이지당', registeredNewest:'최근 등록순', updatedNewest:'최근 업데이트순', updatedOldest:'오래된 업데이트순', autoRows:'자동 ({n})', pageSummary:'{page} / {pages} 페이지 · {total}개', autoRowsSummary:' · 자동 {n}행', allStatuses:'전체 상태', items:'개', needsAttention:'확인 필요', updated:'업데이트', agent:'에이전트', activeTime:'활성 시간', task:'작업', id:'ID', repository:'저장소', noMatches:'선택한 필터에 맞는 백로그가 없습니다.', backlogUninitializedSummary:'백로그 생성 대기', backlogUninitializedTitle:'아직 등록된 작업이 없습니다.', backlogUninitializedBody:'첫 작업을 등록하면 백로그가 자동으로 생성됩니다.', manualIntro:'Task Mecca를 처음 사용하는 순서와 운영 규칙을 UI 안에서 확인합니다.', dashboardLaunch:'대시보드 실행', keyboard:'키보드', quickStart:'빠른 시작', detailedGuide:'상세 운영 가이드', manualLoading:'매뉴얼을 불러오는 중…', manualUnavailable:'매뉴얼을 불러올 수 없습니다.', operationsEyebrow:'운영', diagnostics:'진단', noAttention:'현재 확인이 필요한 작업이 없습니다.', advisory:'사용자 개입, 완료 처리 필요, 런타임 정체 등 대응이 필요한 작업을 표시합니다.', workers:'워커', doing:'진행', downstreamBlocked:'하위 차단', readyContinuity:'연속 작업 후보', noWorkload:'할당된 서브에이전트 워크로드가 없습니다.', noCurrentDoing:'현재 진행 중인 작업이 없습니다.', unassignedDoing:'미할당 진행 작업', releasedHold:'해제된 보류 소유권', continuity:'연속', blocks:'차단', scope:'변경범위', workloadIntro:'백로그/Git 기반의 할당 현황입니다. 관측 가능한 경우 runtime health를 함께 표시합니다.', issuesIntro:'현재 스냅샷의 doctor 및 hold-review 진단 결과입니다.', noIssues:'진단 이슈가 없습니다.', taskDefinition:'작업 정의', simpleNote:'Simple Task · 별도 요건정의 확인이 필요하지 않습니다.', goal:'목표', acceptance:'수용 기준', requirements:'요건 정의서', definedNote:'Defined Task · 등록 전 요건 정의를 확인한 작업입니다.', background:'배경 및 문제', scopeIn:'포함', scopeOut:'제외', constraints:'제약 및 보존 조건', legacyTask:'Legacy 작업', legacyNote:'Legacy 백로그 · 없는 요건 데이터를 만들지 않고 기존 필드를 표시합니다.', description:'설명', tocTitle:'이 작업의 목차', tocOpen:'목차 열기', tocClose:'목차 닫기', lifecycle:'Lifecycle', noLifecycle:'아직 사용할 수 있는 lifecycle 전환 기록이 없습니다.', stayed:'유지', provisional:'임시', overview:'개요', registrant:'등록자', changeScope:'변경범위', dependsOn:'선행', related:'연관', location:'위치', completed:'완료', activity:'활동', lastSignal:'마지막 신호', signalSource:'신호 근거', execution:'실행 정보', runtimeProvider:'RuntimeProvider', dispatchStatus:'Dispatch 상태', executionEvidence:'실행 근거', fallbackEvidence:'Fallback 근거', workNotes:'작업 노트', result:'결과', verification:'검증', rawMarkdown:'Raw Markdown', rendered:'렌더링', waitTime:'대기 시간', queueTime:'큐 시간', leadTime:'리드 시간', provisionalTiming:'임시 lifecycle 시간', incompleteHistory:'불완전한 lifecycle 이력', lastObservable:'마지막 관측 활동 {ago} ({source}).', workerMissingDetail:'작업은 진행 중이지만 할당된 워커가 runtime registry에 없습니다.', quietAdvisory:'참고용 경고입니다. 장시간 작업은 정상적으로 조용할 수 있습니다.', backToBacklog:'← 백로그', taskNotFound:'작업을 찾을 수 없습니다.', restrictedNow:'현재 제한됨', lastFullAccess:'마지막 Full Access', fullAccess:'Full Access', lastRestricted:'마지막 검증 제한', accessLastChecked:'마지막 권한 확인', accessNotChecked:'권한 미확인', networkOff:'네트워크 꺼짐', notChecked:'확인 안 됨', freshDispatch:'dispatch 직전에 항상 새 active preflight를 실행합니다.', dispatchDisabled:'서브에이전트 dispatch 중지', enableFullAccess:'현재 런타임 제한이 감지되었습니다. dispatch 전에 Full Access를 활성화하세요.', auto:'자동', manualMode:'수동', noBacklog:'선택된 백로그 없음', copyCode:'코드 복사', copied:'복사됨', copyFailed:'복사 실패', mermaid:'Mermaid', showSource:'소스 보기', hideSource:'소스 숨기기', renderingDiagram:'다이어그램 렌더링 중…', mermaidUnavailable:'Mermaid renderer를 사용할 수 없습니다.', mermaidUnavailableDetail:'로컬 및 CDN Mermaid 런타임을 불러오지 못했습니다. Source에서 원문을 확인하거나 복사할 수 있습니다.', mermaidFailed:'Mermaid 렌더링 실패', invalidMermaid:'유효하지 않은 Mermaid 문법', secondsAgo:'{n}초 전', minutesAgo:'{n}분 전', hoursAgo:'{n}시간 전', daysAgo:'{n}일 전', justNow:'방금', updatedColumn:'마지막 업데이트', activeColumn:'활성', agentColumn:'에이전트', statusColumn:'상태', taskColumn:'작업', expandSidebar:'사이드바 펼치기', collapseSidebar:'사이드바 접기', eventRegistered:'등록', eventAssigned:'배정', eventStarted:'착수', eventReviewStarted:'Controller 검토 시작', eventWaiting:'사용자 대기', eventResumed:'재개', eventHold:'보류', eventCompleted:'완료', observatory:'백로그 관제', theme:'테마', followSystemTheme:'시스템 테마 따르기', useLightTheme:'라이트 테마 사용', useDarkTheme:'다크 테마 사용', selectBacklog:'백로그 폴더 선택', provisionalTimingDetail:'전환을 직접 확인한 기록이 없어 파일·런타임 관측 시각을 사용합니다. 실제 전환 시각과 다를 수 있습니다.', incompleteHistoryDetail:'과거 lifecycle의 착수 근거가 없어 일부 시간은 정확히 복원할 수 없습니다.'
  },
  en: {
    backlog:'Backlog', operations:'Operations', help:'Help', workload:'Workload', attention:'Needs Attention', issues:'Issues', manual:'User Manual', searchPlaceholder:'Search ID, title, requirements, acceptance criteria…', backlogFolder:'Backlog', language:'Language', refresh:'Refresh', refreshWithUpdates:'Refresh and check for updates', refreshChecking:'Refreshing and checking for updates…', refreshUpToDate:'Already up to date', refreshUpdateFound:'Update available: {version}', refreshCheckFailed:'Could not check for updates', refreshDataFailed:'Could not refresh page data', themeSystem:'System', themeLight:'Light', themeDark:'Dark', accessUnchecked:'Access unchecked', loading:'Loading Task Mecca…', projectLoading:'Loading {project}…', disconnected:'Disconnected', projectShortcut:'switch project', projectCycle:'previous/next project (wrap)', projectCycleShort:'previous/next', move:'move', open:'open', back:'back', search:'search', page:'page', status:'Status', all:'All', ready:'Ready', working:'Working', hold:'Hold', blocked:'Blocked', done:'Done', todo:'Todo', active:'Active', quiet:'Quiet', stale:'Stale', workerMissing:'Worker missing', runtimeUnknown:'Runtime unknown', awaitingFinalize:'Needs finalization', needsUser:'User action required', stalled:'Stalled', notificationSettings:'Notification settings', telegramNotifications:'Telegram notifications', telegramBotToken:'Bot Token', telegramConnect:'Verify bot', telegramFindChat:'Confirm chat', telegramTest:'Test notification', telegramDisconnect:'Disconnect', telegramGuide:'Create a bot with BotFather, paste its token, then send /start to the bot in Telegram and confirm the chat here.', telegramConnected:'Telegram connected', telegramConfigured:'Bot verified · send /start then confirm chat', telegramNotConfigured:'Telegram not connected', notifyRegistered:'Task registered', notifyStarted:'Task started', notifyApproval:'Approval required', notifyInterrupted:'Execution interrupted/error', notifyRuntimeUnknown:'Runtime status unknown', notifyFinalize:'Finalize required', notificationTestSent:'Test notification sent.', telegramAllOn:'Enable all', telegramAllOff:'Disable all', browserNotifications:'Browser notifications on this device', browserNotificationsGuide:'Shows system notifications on this browser/device while using Task Mecca. Configure these separately from Telegram notifications.', allowBrowserNotifications:'Allow browser notification permission', notifyIntervention:'User action required', notifyCompleted:'Task completed', notifyStalled:'Task stalled', notificationsBlocked:'Notifications are blocked by the browser.', notificationsOn:'Notifications on', notificationsOff:'Notifications off', notificationsPermissionNeeded:'Enable browser notifications to receive actual alerts.', notificationsDeniedGuide:'Allow notifications in the browser site settings, then refresh this page.', notificationTypesDisabled:'All notification types are turned off.', sort:'Sort', perPage:'Per page', registeredNewest:'Recently registered', updatedNewest:'Updated newest', updatedOldest:'Updated oldest', autoRows:'Auto ({n})', pageSummary:'Page {page} / {pages} · {total} items', autoRowsSummary:' · Auto {n} rows', allStatuses:'All statuses', items:'items', needsAttention:'Needs attention', updated:'Updated', agent:'Agent', activeTime:'Active time', task:'Task', id:'ID', repository:'Repository', noMatches:'No backlog items match the selected filters.', backlogUninitializedSummary:'Waiting for backlog creation', backlogUninitializedTitle:'No tasks have been registered yet.', backlogUninitializedBody:'The backlog will be created automatically when the first task is registered.', manualIntro:'Review the first-use flow and Task Mecca operating rules inside the UI.', dashboardLaunch:'Dashboard launch', keyboard:'Keyboard', quickStart:'Quick Start', detailedGuide:'Detailed Operations Guide', manualLoading:'Manual is loading…', manualUnavailable:'Manual unavailable.', operationsEyebrow:'Operations', diagnostics:'Diagnostics', noAttention:'No tasks currently need attention.', advisory:'Shows tasks that need user action, finalization, or runtime investigation.', workers:'Workers', doing:'Doing', downstreamBlocked:'Downstream blocked', readyContinuity:'Ready continuity', noWorkload:'No assigned subagent workload.', noCurrentDoing:'No current doing task.', unassignedDoing:'Unassigned doing', releasedHold:'Released hold ownership', continuity:'Continuity', blocks:'Blocks', scope:'Change scope', workloadIntro:'Durable allocation view from backlog/Git. Runtime health is shown when observable.', issuesIntro:'Doctor and hold-review findings from the current snapshot.', noIssues:'No diagnostic issues.', taskDefinition:'Task Definition', simpleNote:'Simple Task · no separate requirement-definition confirmation required.', goal:'Goal', acceptance:'Acceptance criteria', requirements:'Requirements', definedNote:'Defined Task · requirement definition confirmed before registration.', background:'Background & problem', scopeIn:'IN', scopeOut:'OUT', constraints:'Constraints & preservation', legacyTask:'Legacy task', legacyNote:'Legacy backlog · rendered from available fields without inventing missing requirement data.', description:'Description', tocTitle:'On this task', tocOpen:'Open table of contents', tocClose:'Close table of contents', lifecycle:'Lifecycle', noLifecycle:'No lifecycle transitions are available yet.', stayed:'Stayed', provisional:'provisional', overview:'Overview', registrant:'Registrant', changeScope:'Change scope', dependsOn:'Depends on', related:'Related', location:'Location', completed:'Completed', activity:'Activity', lastSignal:'Last signal', signalSource:'Signal source', execution:'Execution', runtimeProvider:'RuntimeProvider', dispatchStatus:'Dispatch status', executionEvidence:'Execution evidence', fallbackEvidence:'Fallback evidence', workNotes:'Work notes', result:'Result', verification:'Verification', rawMarkdown:'Raw Markdown', rendered:'Rendered', waitTime:'Wait time', queueTime:'Queue time', leadTime:'Lead time', provisionalTiming:'Provisional lifecycle timing', incompleteHistory:'Incomplete lifecycle history', lastObservable:'Last observable activity {ago} ({source}).', workerMissingDetail:'Task is doing but the assigned worker is absent from the available runtime registry.', quietAdvisory:'This is advisory; long-running work can be legitimately quiet.', backToBacklog:'← Backlog', taskNotFound:'Task not found.', restrictedNow:'Restricted now', lastFullAccess:'Last Full Access', fullAccess:'Full Access', lastRestricted:'Last check restricted', accessLastChecked:'Access last checked', accessNotChecked:'Access not checked', networkOff:'Net off', notChecked:'Not checked', freshDispatch:'dispatch always runs a fresh active preflight.', dispatchDisabled:'Subagent dispatch disabled', enableFullAccess:'Current runtime restriction detected. Enable Full Access before dispatch.', auto:'Auto', manualMode:'Manual', noBacklog:'No backlog selected', copyCode:'Copy code', copied:'Copied', copyFailed:'Copy failed', mermaid:'Mermaid', showSource:'Show source', hideSource:'Hide source', renderingDiagram:'Rendering diagram…', mermaidUnavailable:'Mermaid renderer unavailable.', mermaidUnavailableDetail:'Task Mecca could not load the local or CDN Mermaid runtime. Use Source to view or copy the diagram text.', mermaidFailed:'Mermaid render failed.', invalidMermaid:'Invalid Mermaid syntax', secondsAgo:'{n}s ago', minutesAgo:'{n}m ago', hoursAgo:'{n}h ago', daysAgo:'{n}d ago', justNow:'just now', updatedColumn:'Updated', activeColumn:'Active', agentColumn:'Agent', statusColumn:'Status', taskColumn:'Task', expandSidebar:'Expand sidebar', collapseSidebar:'Collapse sidebar', eventRegistered:'Registered', eventAssigned:'Assigned', eventStarted:'Started', eventReviewStarted:'Controller review started', eventWaiting:'Waiting for user', eventResumed:'Resumed', eventHold:'Hold', eventCompleted:'Completed', observatory:'Backlog Observatory', theme:'Theme', followSystemTheme:'Follow system theme', useLightTheme:'Use light theme', useDarkTheme:'Use dark theme', selectBacklog:'Select backlog folder', provisionalTimingDetail:'No direct transition report is available; timing uses file or runtime observation and may differ from the actual transition time.', incompleteHistoryDetail:'Some timing cannot be reconstructed exactly because the historical lifecycle has no observed start evidence.'
  }
};
Object.assign(I18N.ko,{
  runtimeHookProjectScope:'현재 프로젝트',runtimeHookGlobalScope:'이 기기의 전체 프로젝트',
  runtimeHookProjectConfigure:'{provider} · 현재 프로젝트에 설정',runtimeHookGlobalConfigure:'{provider} · 전역 설정',
  runtimeHookGlobalEnableConfirm:'{provider} Hook을 이 기기의 사용자 전역 설정에 추가합니다. 다른 프로젝트의 {provider} 세션에도 로드될 수 있지만, Task Mecca가 설치된 프로젝트에서만 기록합니다. 계속할까요?',
  runtimeHookGlobalDisableConfirm:'사용자 전역 설정에서 Task Mecca의 {provider} Hook만 제거합니다. 다른 Hook과 현재 프로젝트 설정은 유지합니다. 계속할까요?',
  runtimeHookTrustAction:'{provider} 승인 진행',runtimeHookTrustGuideTitle:'{provider}에서 직접 확인하세요',
  runtimeHookCodexTrustStep1:'Codex CLI에서 프로젝트를 연 다음 /hooks를 입력하세요. 새로 추가된 Task Mecca Hook을 찾아 Review/Trust를 완료하세요.',
  runtimeHookCodexTrustStep2:'Codex가 신뢰한 Hook 정의만 실행합니다. 이 버튼은 Codex의 승인을 대신하지 않습니다.',
  runtimeHookClaudeTrustStep1:'Claude Code에서 프로젝트를 열고 workspace trust 대화상자에서 신뢰를 확인하세요.',
  runtimeHookClaudeTrustStep2:'/hooks에서 설정 출처를 확인하세요. /hooks 자체가 workspace trust 승인은 아닙니다.',
  runtimeHookTrustStepVerify:'새 세션에서 실제 Hook 이벤트가 도착해야 ‘관측 확인됨’으로 바뀝니다. 이전 세션의 Start/Stop은 소급하지 않습니다.',
  runtimeHookOfficialDocs:'공식 Hook 안내 열기',
  runtimeHookScopeAmbiguous:'두 범위에 모두 설정되어 있습니다. 관측 이벤트는 확인했지만 어느 설정에서 실행됐는지는 구분하지 않습니다.',runtimeHookSourceUnresolved:'실행 경로 미확인',
  notificationsInsecureTitle:'시스템 알림을 사용할 수 없는 접속입니다.',
  notificationsInsecureGuide:'현재 페이지가 HTTPS 보안 연결이 아닙니다. 원격 브라우저의 시스템 알림 권한은 HTTPS에서만 사용할 수 있습니다. Task Mecca의 Tailscale HTTPS 주소로 접속한 뒤 다시 시도하세요.',
  notificationsIOSHomeTitle:'iPhone/iPad 알림 설정이 필요합니다.',
  notificationsIOSHomeGuide:'iOS에서는 사이트를 홈 화면에 추가한 뒤 홈 화면의 Task Mecca 웹 앱으로 열어야 알림 권한을 요청할 수 있습니다.',
  notificationsUnsupportedTitle:'이 브라우저는 시스템 알림을 지원하지 않습니다.',
  notificationsUnsupportedGuide:'현재 브라우저에서는 시스템 알림 API를 사용할 수 없습니다. 지원되는 브라우저 또는 HTTPS 환경을 사용하세요.',
  notificationPermissionError:'알림 권한 요청에 실패했습니다.',
});
Object.assign(I18N.en,{
  runtimeHookProjectScope:'Current project',runtimeHookGlobalScope:'All projects on this device',
  runtimeHookProjectConfigure:'Configure {provider} for this project',runtimeHookGlobalConfigure:'Configure {provider} globally',
  runtimeHookGlobalEnableConfirm:'Add the {provider} Hook to this device’s user-level settings? It may load in other {provider} projects, but Task Mecca records events only where Task Mecca is installed.',
  runtimeHookGlobalDisableConfirm:'Remove only the Task Mecca {provider} Hook from user-level settings? Other Hooks and this project’s configuration remain.',
  runtimeHookTrustAction:'Continue {provider} trust review',runtimeHookTrustGuideTitle:'Complete the review in {provider}',
  runtimeHookCodexTrustStep1:'Open the project in Codex CLI and enter /hooks. Find the new Task Mecca Hook, then complete Review/Trust.',
  runtimeHookCodexTrustStep2:'Codex runs only trusted Hook definitions. This button does not approve a Hook in Codex.',
  runtimeHookClaudeTrustStep1:'Open the project in Claude Code and accept its workspace trust dialog.',
  runtimeHookClaudeTrustStep2:'Use /hooks to inspect the configuration source. The /hooks menu does not itself grant workspace trust.',
  runtimeHookTrustStepVerify:'Start a new session. Only a Hook event actually received afterward changes the status to Observed; earlier Start/Stop events are not inferred.',
  runtimeHookOfficialDocs:'Open official Hooks documentation',
  runtimeHookScopeAmbiguous:'Both scopes are configured. A Hook event was received, but Task Mecca cannot attribute it to one scope.',runtimeHookSourceUnresolved:'Source unverified',
  notificationsInsecureTitle:'System notifications are unavailable on this connection.',
  notificationsInsecureGuide:'This page is not using a secure HTTPS connection. Remote browsers require HTTPS before notification permission can be requested. Reopen Task Mecca through its Tailscale HTTPS URL and try again.',
  notificationsIOSHomeTitle:'iPhone/iPad notification setup is required.',
  notificationsIOSHomeGuide:'On iOS, add this site to the Home Screen and open the Task Mecca web app from the Home Screen before requesting notification permission.',
  notificationsUnsupportedTitle:'System notifications are not supported by this browser.',
  notificationsUnsupportedGuide:'The current browser cannot use the system Notification API. Use a supported browser or HTTPS environment.',
  notificationPermissionError:'Notification permission request failed.',
});

Object.assign(I18N.ko,{
  humanSummary:'핵심 요약', summaryPurpose:'목적', summaryChange:'핵심 변경', summaryStatusResult:'상태·결과', summaryFollowUp:'확인·후속',
  summaryFallback:'기존 기록에서 구성한 요약', detailLinks:'상세 바로가기', backgroundProblem:'배경 및 문제', workScope:'작업 범위',
  completionCriteria:'완료 기준', progressResult:'진행 상황·작업 결과', verificationDetail:'검증 상세', relatedWork:'관련 작업',
  operationsEvidence:'운영·실행 근거', summaryTodoFallback:'등록됨. 완료 기준 충족 전입니다.',
  summaryDoingFallback:'현재 구현 또는 검증이 진행 중입니다.', summaryHoldFallback:'현재 재개 조건을 기다리고 있습니다.',
  summaryDoneFallback:'완료 처리되었습니다.', noFollowUp:'현재 별도 확인·후속 사항이 없습니다.',
  detailExpand:'상세 펼치기', detailCollapse:'상세 접기', requirementsAndConstraints:'요구사항·제약', legacyDetails:'기존 작업 상세',
  source:'출처', openSource:'외부 원본 열기'
});
Object.assign(I18N.ko,{
  runtimeObservability:'Runtime 실행 관측',
  runtimeObservabilityIntro:'Codex·Claude의 실제 Subagent 실행 lifecycle을 관측합니다. 이 정보는 백로그 상태를 직접 변경하지 않습니다.',
  runtimeAttempts:'실행',
  runtimeRunning:'실행 중',
  runtimeTerminal:'종료',
  runtimeUnbound:'미연결',
  runtimeAmbiguous:'연결 모호',
  runtimeStale:'관측 정체',
  runtimeHookStatus:'Hook 상태',
  runtimeHookNote:'Hook은 별도 프로그램이 아니라 Codex/Claude 설정에 Task Mecca 관측 명령을 연결하는 규칙입니다. 설정됨과 실제 실행 가능 상태는 다를 수 있습니다.',
  runtimeHookUnconfigured:'미설정',
  runtimeHookVerificationRequired:'확인 필요',
  runtimeHookObserved:'관측 확인됨',
  runtimeHookConfigure:'설정',
  runtimeHookDisable:'관측 끄기',
  runtimeHookConfiguring:'설정 중…',
  runtimeHookDisabling:'끄는 중…',
  runtimeHookEnableConfirm:'{provider} 프로젝트 설정에 Task Mecca lifecycle Hook 규칙을 추가합니다. 기존 Hook은 유지됩니다. 계속할까요?',
  runtimeHookDisableConfirm:'{provider} 설정에서 Task Mecca가 추가한 lifecycle Hook만 제거합니다. 기존 관측 기록은 유지되고 다른 Hook은 건드리지 않습니다. 계속할까요?',
  runtimeHookActivity:'Activity',
  runtimeHookStart:'Start',
  runtimeHookStop:'Stop',
  runtimeHookReceived:'수신됨',
  runtimeHookNotObserved:'미관측',
  runtimeHookLastObserved:'마지막 수신',
  runtimeCodexUnconfigured:'설정 후 Codex에서 Hook 신뢰 검토가 필요합니다.',
  runtimeCodexVerify:'Codex에서 /hooks를 열어 Task Mecca Hook을 검토·승인하세요. 승인 전에 이미 생성된 Subagent의 Start/Stop 이벤트는 소급되지 않을 수 있습니다. 승인 후 새 Subagent를 실행해 확인하세요.',
  runtimeCodexActivityOnly:'Activity는 수신되었습니다. Start가 아직 미관측입니다. Hook 승인 전에 시작된 Agent일 수 있으므로 승인 후 새 Subagent를 생성해 Start/Stop을 확인하세요.',
  runtimeCodexObserved:'실제 Codex Hook 이벤트 수신이 확인되었습니다. Hook 정의가 변경되면 Codex에서 다시 신뢰 검토가 필요할 수 있습니다.',
  runtimeClaudeUnconfigured:'설정 후 interactive Claude Code에서는 이 프로젝트가 workspace trust된 상태여야 Hook이 실행됩니다.',
  runtimeClaudeVerify:'Interactive Claude Code에서 프로젝트 workspace trust 상태를 확인한 뒤 새 Subagent를 실행하세요. claude -p/SDK는 별도 trust dialog 없이 설정 Hook이 실행될 수 있습니다.',
  runtimeClaudeActivityOnly:'Activity는 수신되었습니다. Start가 아직 미관측입니다. 기존 Agent가 설정 이전에 시작됐을 수 있으므로 새 Subagent로 Start/Stop을 확인하세요.',
  runtimeClaudeObserved:'실제 Claude Code Hook 이벤트 수신이 확인되었습니다.',
  runtimeHookHistoryPreserved:'관측을 꺼도 기존 Execution Ledger 기록은 삭제되지 않습니다.',
  runtimeNoAttempts:'아직 관측된 Agent 실행이 없습니다. Provider 설정과 신뢰 상태를 확인한 뒤 새 Subagent를 실행하면 여기에 표시됩니다.',
  runtimeCurrentExecutions:'현재 실행',
  runtimeNoCurrentExecutions:'현재 실행 중인 Agent가 없습니다.',
  runtimeRecentCompleted:'최근 종료',
  runtimeHistoryTitle:'실행 이력',
  runtimeHistoryOpen:'실행 이력 보기',
  runtimeHistoryClose:'실행 이력 닫기',
  runtimeHistoryLoading:'실행 이력을 불러오는 중…',
  runtimeHistoryEmpty:'보관된 종료 실행 이력이 없습니다.',
  runtimeHistoryRetention:'Raw 이벤트 {raw}일 · 실행 요약 {days}일 · 최대 {max}건 보존',
  runtimeHistoryPage:'{page} / {pages} 페이지 · {total}건',
  runtimeAttempt:'Attempt',
  runtimeId:'Runtime ID',
  runtimeBinding:'Binding',
  runtimeStarted:'시작',
  runtimeLastActivity:'마지막 활동',
  runtimeEnded:'종료',
  runtimeElapsed:'경과',
  runtimeObservedActive:'관측 Active',
  runtimeWaiting:'명시적 대기',
  runtimeUnavailable:'관측 불가',
  runtimeRecentTransitions:'최근 상태 이력',
  runtimeEvidence:'근거',
  runtimeBound:'연결됨',
  runtimeStateStarting:'시작 중',
  runtimeStateRunning:'실행 중',
  runtimeStateWaitingUser:'사용자 입력 대기',
  runtimeStateWaitingApproval:'승인 대기',
  runtimeStateInterrupted:'중단',
  runtimeStateCompleted:'완료',
  runtimeStateErrored:'오류',
  runtimeStateShutdown:'종료됨',
  runtimeStateUnknown:'런타임 미확인',
  runtimeAssignedWorkload:'백로그 기반 워커 할당',
  runtimeAssignedWorkloadIntro:'아래 영역은 기존 백로그/Git 기반 할당 정보입니다. 위 runtime 관측 정보와 독립적으로 유지됩니다.'
});
Object.assign(I18N.en,{
  runtimeObservability:'Runtime execution observability',
  runtimeObservabilityIntro:'Observes actual Codex/Claude subagent execution lifecycle. This does not directly mutate backlog state.',
  runtimeAttempts:'Attempts',
  runtimeRunning:'Running',
  runtimeTerminal:'Terminal',
  runtimeUnbound:'Unbound',
  runtimeAmbiguous:'Ambiguous binding',
  runtimeStale:'Stale evidence',
  runtimeHookStatus:'Hook status',
  runtimeHookNote:'Hooks are configuration rules that connect Codex/Claude events to Task Mecca. Being configured is not the same as being trusted or actually observed.',
  runtimeHookUnconfigured:'Not configured',
  runtimeHookVerificationRequired:'Verification needed',
  runtimeHookObserved:'Observation confirmed',
  runtimeHookConfigure:'Configure',
  runtimeHookDisable:'Turn off observation',
  runtimeHookConfiguring:'Configuring…',
  runtimeHookDisabling:'Turning off…',
  runtimeHookEnableConfirm:'Add Task Mecca lifecycle Hook rules to this project’s {provider} settings while preserving existing Hooks?',
  runtimeHookDisableConfirm:'Remove only Task Mecca lifecycle Hooks from {provider}. Existing observation history and unrelated Hooks will be preserved.',
  runtimeHookActivity:'Activity',
  runtimeHookStart:'Start',
  runtimeHookStop:'Stop',
  runtimeHookReceived:'Received',
  runtimeHookNotObserved:'Not observed',
  runtimeHookLastObserved:'Last received',
  runtimeCodexUnconfigured:'After configuration, Codex requires Hook trust review.',
  runtimeCodexVerify:'Open /hooks in Codex and review/trust the Task Mecca Hooks. Start/Stop events from subagents created before trust may not be recoverable. Create a new subagent after approval to verify.',
  runtimeCodexActivityOnly:'Activity is arriving, but Start has not been observed. The agent may have started before Hook approval. Create a new subagent after approval to verify Start/Stop.',
  runtimeCodexObserved:'Actual Codex Hook events have been received. A changed Hook definition may require trust review again.',
  runtimeClaudeUnconfigured:'After configuration, interactive Claude Code requires this project to be workspace-trusted for settings Hooks to run.',
  runtimeClaudeVerify:'Confirm workspace trust in interactive Claude Code, then create a new subagent. claude -p/SDK may run settings Hooks without a separate trust dialog.',
  runtimeClaudeActivityOnly:'Activity is arriving, but Start has not been observed. Create a new subagent to verify Start/Stop after configuration/trust.',
  runtimeClaudeObserved:'Actual Claude Code Hook events have been received.',
  runtimeHookHistoryPreserved:'Turning observation off does not delete the existing Execution Ledger.',
  runtimeNoAttempts:'No Agent execution has been observed yet. Verify provider configuration/trust and create a new subagent.',
  runtimeCurrentExecutions:'Current executions',
  runtimeNoCurrentExecutions:'No Agent is currently running.',
  runtimeRecentCompleted:'Recent terminal executions',
  runtimeHistoryTitle:'Execution history',
  runtimeHistoryOpen:'View execution history',
  runtimeHistoryClose:'Close execution history',
  runtimeHistoryLoading:'Loading execution history…',
  runtimeHistoryEmpty:'No terminal execution history is retained.',
  runtimeHistoryRetention:'Raw events {raw} days · summaries {days} days · up to {max} attempts',
  runtimeHistoryPage:'Page {page} / {pages} · {total} items',
  runtimeAttempt:'Attempt',
  runtimeId:'Runtime ID',
  runtimeBinding:'Binding',
  runtimeStarted:'Started',
  runtimeLastActivity:'Last activity',
  runtimeEnded:'Ended',
  runtimeElapsed:'Elapsed',
  runtimeObservedActive:'Observed active',
  runtimeWaiting:'Explicit wait',
  runtimeUnavailable:'Unavailable',
  runtimeRecentTransitions:'Recent transitions',
  runtimeEvidence:'Evidence',
  runtimeBound:'Bound',
  runtimeStateStarting:'Starting',
  runtimeStateRunning:'Running',
  runtimeStateWaitingUser:'Waiting for user',
  runtimeStateWaitingApproval:'Waiting for approval',
  runtimeStateInterrupted:'Interrupted',
  runtimeStateCompleted:'Completed',
  runtimeStateErrored:'Errored',
  runtimeStateShutdown:'Shutdown',
  runtimeStateUnknown:'Runtime unknown',
  runtimeAssignedWorkload:'Backlog-based worker allocation',
  runtimeAssignedWorkloadIntro:'This area is the existing backlog/Git allocation view and remains independent from runtime observations above.'
});

Object.assign(I18N.en,{
  humanSummary:'Summary', summaryPurpose:'Purpose', summaryChange:'Key change', summaryStatusResult:'Status / result', summaryFollowUp:'Checks / follow-up',
  summaryFallback:'Summary derived from legacy record', detailLinks:'Open details', backgroundProblem:'Background & problem', workScope:'Work scope',
  completionCriteria:'Completion criteria', progressResult:'Progress / result', verificationDetail:'Verification details', relatedWork:'Related work',
  operationsEvidence:'Operations / evidence', summaryTodoFallback:'Registered; completion criteria are not yet satisfied.',
  summaryDoingFallback:'Implementation or verification is currently in progress.', summaryHoldFallback:'Waiting for the recorded resume condition.',
  summaryDoneFallback:'Task has been completed.', noFollowUp:'No separate check or follow-up is currently recorded.',
  detailExpand:'Expand details', detailCollapse:'Collapse details', requirementsAndConstraints:'Requirements / constraints', legacyDetails:'Legacy task details',
  source:'Source', openSource:'Open external source'
});
Object.assign(I18N.ko,{tags:'태그',tagExplore:'태그 탐색',tagFilter:'태그 필터',clearTags:'태그 필터 해제',noTags:'태그 없음',tagTotal:'전체',tagActive:'활성',tagHold:'보류',tagDone:'완료',unregisteredTag:'미등록 태그',tagDescription:'설명'});
Object.assign(I18N.en,{tags:'Tags',tagExplore:'Explore tags',tagFilter:'Tag filter',clearTags:'Clear tag filters',noTags:'No tags',tagTotal:'Total',tagActive:'Active',tagHold:'Hold',tagDone:'Done',unregisteredTag:'Unregistered tag',tagDescription:'Description'});
Object.assign(I18N.ko,{
  rootPromptTitle:'Root 세션 프롬프트', rootPromptIntro:'Root로 사용할 사용자-facing 세션에 아래 프롬프트를 그대로 붙여넣으세요.',
  rootPromptPath:'원본 파일', rootPromptUnavailable:'Root 세션 프롬프트를 불러올 수 없습니다.'
});
Object.assign(I18N.en,{
  rootPromptTitle:'Root session prompt', rootPromptIntro:'Paste the prompt below into the single user-facing session that will act as Root.',
  rootPromptPath:'Source file', rootPromptUnavailable:'The Root session prompt could not be loaded.'
});
Object.assign(I18N.ko,{
  updateAvailable:'업데이트 가능', currentVersion:'현재 버전', projectMigration:'프로젝트 마이그레이션 필요',
  newContentAvailable:'새 내용이 업데이트되었습니다.', refreshToSee:'현재 읽고 있는 내용은 유지됩니다. 새 내용을 보려면 새로고침하세요.',
  refreshNow:'새로고침', runtimeChanged:'작업 상태가 변경되었습니다.', contentChanged:'백로그 내용이 변경되었습니다.',
  statusChanges:'상태 변화', taskRegistered:'등록됨', taskRemoved:'목록에서 제거됨', moreStatusChanges:'외 {n}건',
  upgrading:'업그레이드 중…', migrating:'마이그레이션 중…', updateLabel:'UPDATE', updateAgentContinuity:'업데이트해도 실행 중인 에이전트와 작업은 중단되지 않습니다.'
});
Object.assign(I18N.en,{
  updateAvailable:'Update available', currentVersion:'Current version', projectMigration:'Project migration required',
  newContentAvailable:'New content is available.', refreshToSee:'Your current reading position is preserved. Refresh when you want to see the update.',
  refreshNow:'Refresh', runtimeChanged:'Task status changed.', contentChanged:'Backlog content changed.',
  statusChanges:'Status changes', taskRegistered:'Registered', taskRemoved:'Removed from backlog', moreStatusChanges:'{n} more',
  upgrading:'Upgrading…', migrating:'Migrating…', updateLabel:'UPDATE', updateAgentContinuity:'Updating does not stop running agents or their work.'
});
Object.assign(I18N.ko,{
  releaseNotes:'업데이트 기록', releaseNotesIntro:'Task Mecca의 사용자용 변경사항을 버전별로 확인합니다.',
  releaseNotesLoading:'업데이트 기록을 불러오는 중…', releaseNotesUnavailable:'업데이트 기록을 불러올 수 없습니다.',
  releaseNotesMore:'이전 업데이트 더 보기', releaseNotesLatest:'최신', releaseNotesNew:'NEW',
  whatsNew:'이번 업데이트', updatedToVersion:'Task Mecca {version}으로 업데이트되었습니다.',
  releaseClose:'닫기', releaseDetails:'자세히 보기', releaseConfirm:'확인', releaseMarkRead:'읽음 처리',
  releaseUnreadNotice:'이 버전의 업데이트 내용을 아직 확인하지 않았습니다.',
  releaseUnreadBanner:'{version} 업데이트 내용을 아직 확인하지 않았습니다.',
  releaseViewAgain:'보기', updateChanges:'변경사항 보기', updateNow:'업데이트',
  updateChangesTitle:'Task Mecca {version} 업데이트 내용',
  updateChangesUnavailable:'이 버전의 사용자용 변경사항은 제공되지 않습니다.',
  releaseNewFeature:'새 기능', releaseImproved:'개선', releaseFixed:'수정', releaseImportant:'중요 변경',
  releaseMigrationRequired:'프로젝트 업데이트 필요', releaseInstructionRefresh:'Root 운영 지침 재확인 필요',
  releaseNoEntries:'표시할 업데이트 기록이 없습니다.'
});
Object.assign(I18N.en,{
  releaseNotes:'Update history', releaseNotesIntro:'Review user-facing Task Mecca changes by version.',
  releaseNotesLoading:'Loading update history…', releaseNotesUnavailable:'Update history is unavailable.',
  releaseNotesMore:'Load older updates', releaseNotesLatest:'Latest', releaseNotesNew:'NEW',
  whatsNew:"What's new", updatedToVersion:'Task Mecca was updated to {version}.',
  releaseClose:'Close', releaseDetails:'View details', releaseConfirm:'Got it', releaseMarkRead:'Mark as read',
  releaseUnreadNotice:'You have not marked this update as read yet.',
  releaseUnreadBanner:'You have not reviewed the {version} update yet.',
  releaseViewAgain:'View', updateChanges:'View changes', updateNow:'Update',
  updateChangesTitle:'What changes in Task Mecca {version}',
  updateChangesUnavailable:'User-facing changes are not available for this version.',
  releaseNewFeature:'New', releaseImproved:'Improved', releaseFixed:'Fixed', releaseImportant:'Important',
  releaseMigrationRequired:'Project update required', releaseInstructionRefresh:'Root operating instructions need review',
  releaseNoEntries:'No update history is available.'
});
Object.assign(I18N.ko,{
  channelSwitchTitle:'릴리스 채널을 전환할까요?', channelCurrent:'현재', channelTarget:'전환 대상',
  channelStable:'Stable', channelDev:'Dev', channelSwitchCancel:'취소', channelSwitchAction:'{channel}로 전환',
  channelDevWarning:'Dev 채널에는 검증 중인 기능이 포함될 수 있습니다.',
  channelStableNotice:'정식 Stable 채널의 최신 버전으로 돌아갑니다.',
  channelSwitching:'채널 전환 중…', channelSwitchRestart:'Task Mecca Web을 재시작하고 있습니다.',
  channelSwitchUnavailable:'대상 채널 정보를 확인할 수 없습니다.',
  frameworkSyncPreview:'채널 전환 후 {n}개 프로젝트의 framework를 {channel} 버전에 맞춰야 합니다.',
  frameworkSyncTitle:'프로젝트 framework를 {channel}에 맞출까요?',
  frameworkSyncIntro:'실행 파일과 프로젝트 framework 버전을 맞추면 채널 전환을 안전하게 완료할 수 있습니다.',
  frameworkSyncStableIntro:'Dev framework가 남아 있습니다. Stable 실행 파일과 호환되는 framework로 되돌리는 것을 권장합니다.',
  frameworkSyncLater:'나중에', frameworkSyncAction:'{channel} framework로 동기화',
  frameworkSyncing:'framework 동기화 중…', frameworkSyncDone:'프로젝트 framework 동기화를 완료했습니다.',
  frameworkSyncFailed:'framework 동기화에 실패했습니다.'
});
Object.assign(I18N.en,{
  channelSwitchTitle:'Switch release channel?', channelCurrent:'Current', channelTarget:'Target',
  channelStable:'Stable', channelDev:'Dev', channelSwitchCancel:'Cancel', channelSwitchAction:'Switch to {channel}',
  channelDevWarning:'The Dev channel may include features still under validation.',
  channelStableNotice:'Return to the latest Stable release.',
  channelSwitching:'Switching channel…', channelSwitchRestart:'Restarting Task Mecca Web.',
  channelSwitchUnavailable:'The target channel is currently unavailable.',
  frameworkSyncPreview:'After switching, {n} project framework(s) should be aligned with {channel}.',
  frameworkSyncTitle:'Align project framework with {channel}?',
  frameworkSyncIntro:'Aligning the executable and project framework versions safely completes the channel switch.',
  frameworkSyncStableIntro:'Dev framework remains in the project. Align it with the Stable executable for compatibility.',
  frameworkSyncLater:'Later', frameworkSyncAction:'Sync to {channel} framework',
  frameworkSyncing:'Syncing framework…', frameworkSyncDone:'Project framework sync completed.',
  frameworkSyncFailed:'Framework sync failed.'
});

Object.assign(I18N.ko,{terminal:'터미널'});
Object.assign(I18N.en,{terminal:'Terminal'});
Object.assign(I18N.ko,{projectNotifications:'프로젝트별 알림',projectNotificationsIntro:'감시 중인 프로젝트마다 이후 발생하는 Telegram 알림을 따로 켜거나 끕니다. 꺼진 동안의 과거 이벤트는 다시 보내지 않습니다.',projectNotificationEnabled:'활성',projectNotificationDisabled:'비활성',projectNotificationEmpty:'감시 중인 프로젝트가 없습니다.',projectNotificationPath:'경로',projectRecipientMode:'수신처',projectRecipientShared:'통합 수신처',projectRecipientIndividual:'개별 수신처',projectIndividualIncomplete:'개별 수신처가 설정되지 않았습니다. 통합 수신처로 자동 전환하지 않습니다.',projectSharedRecipientGuide:'전체 프로젝트의 알림 메시지 발송에 사용할 Telegram 봇 토큰을 등록합니다. 새 토큰 등록 시 기존 채팅 연결은 초기화됩니다. 토큰 원문과 채팅 ID는 표시하지 않습니다.',projectSharedRecipientConfigure:'전체 프로젝트 알림용 봇 토큰 등록'});
Object.assign(I18N.ko,{projectNotificationKindsToggle:'알림 유형 설정',projectNotificationCompactGuide:'프로젝트별 채널과 연결 상태는 항상 표시됩니다. 알림 유형만 펼쳐 설정하세요.'});
Object.assign(I18N.en,{projectNotificationKindsToggle:'Event types',projectNotificationCompactGuide:'Project channels and recipient status are always visible. Expand only to customize event types.'});
Object.assign(I18N.ko,{telegramTestAction:'테스트 메시지 발송',telegramTestBusy:'테스트 메시지 발송 중…',telegramTestAccepted:'Telegram이 테스트 메시지를 접수했습니다. 실제 대화방에서 수신 여부를 확인하세요.',telegramDiscoverAction:'연결 확인',telegramDiscoverBusy:'연결 확인 중…',telegramDiscoverHelp:'봇 대화방에서 /start를 보낸 다음 연결 확인을 누르세요.',telegramDiscoverSuccess:'Telegram 수신처 연결을 확인했습니다.'});
Object.assign(I18N.ko,{telegramBotTokenStatus:'봇 토큰',telegramBotRegistered:'등록됨',telegramBotNotRegistered:'미등록',telegramBotRegisteredCount:'등록 프로젝트 {count}/{total}',telegramBotSharedCount:'공통 봇 토큰 등록 {count}/{total}개 프로젝트',telegramBotChatStatus:'채팅 수신처',telegramBotChatConnected:'연결됨',telegramBotChatPending:'연결 대기',telegramBotChatCount:'연결 프로젝트 {count}/{total}',telegramSharedTokenEdit:'전체 프로젝트 알림용 봇 토큰 변경',telegramSharedBotTitle:'전체 프로젝트 알림용 Telegram 봇',telegramSharedReplacementWarning:'새 봇 토큰을 등록하면 모든 프로젝트의 기존 봇 설정과 채팅 연결이 초기화됩니다. Telegram에서 /start 후 연결 확인을 다시 해야 합니다. 계속할까요?',telegramSharedTokenRequired:'등록할 Telegram 봇 토큰을 입력하세요.',telegramSharedTokenSuccess:'전체 프로젝트에 봇 토큰이 등록되었습니다. Telegram에서 /start 후 수신처를 연결해 주세요.',telegramTokenReplacementPlaceholder:'새 봇 토큰 입력 (기존 토큰 비공개)',telegramIndividualTokenEdit:'봇 토큰 변경',telegramIndividualTokenRegister:'봇 토큰 등록'});
Object.assign(I18N.en,{telegramBotTokenStatus:'Bot token',telegramBotRegistered:'Registered',telegramBotNotRegistered:'Not registered',telegramBotRegisteredCount:'Registered projects {count}/{total}',telegramBotSharedCount:'Shared token on {count}/{total} projects',telegramBotChatStatus:'Recipient chat',telegramBotChatConnected:'Connected',telegramBotChatPending:'Connection pending',telegramBotChatCount:'Connected projects {count}/{total}',telegramSharedTokenEdit:'Change bot token for all projects',telegramSharedBotTitle:'Telegram bot for all projects',telegramSharedReplacementWarning:'Registering a new token resets bot settings and chat links for all projects. You must send /start and confirm the connection again. Continue?',telegramSharedTokenRequired:'Enter the Telegram bot token.',telegramSharedTokenSuccess:'Bot token registered for all projects. Send /start and confirm the recipient connection.',telegramTokenReplacementPlaceholder:'New bot token (existing token hidden)',telegramIndividualTokenEdit:'Change bot token',telegramIndividualTokenRegister:'Register bot token'});
Object.assign(I18N.en,{telegramTestAction:'Send test message',telegramTestBusy:'Sending test…',telegramTestAccepted:'Telegram accepted the test message. Check your chat for delivery.',telegramDiscoverAction:'Check connection',telegramDiscoverBusy:'Checking connection…',telegramDiscoverHelp:'Send /start to your Telegram bot, then check the connection.',telegramDiscoverSuccess:'Telegram recipient connection confirmed.'});
Object.assign(I18N.en,{projectNotifications:'Project notifications',projectNotificationsIntro:'Enable or disable future Telegram notifications for each monitored project. Events from a disabled period are not replayed.',projectNotificationEnabled:'Enabled',projectNotificationDisabled:'Disabled',projectNotificationEmpty:'No monitored projects.',projectNotificationPath:'Path',projectRecipientMode:'Recipient',projectRecipientShared:'Shared recipient',projectRecipientIndividual:'Individual recipient',projectIndividualIncomplete:'Individual recipient is not configured; Task Mecca will not fall back to the shared recipient.',projectSharedRecipientGuide:'Register one Telegram bot token to send notifications for all projects. Registering a new token resets existing chat links. Tokens and chat IDs are never displayed.',projectSharedRecipientConfigure:'Register bot token for all projects'});

Object.assign(I18N.ko,{
 telegramSetupTitle:'Telegram 알림을 설정해 보세요',
 telegramSetupDescription:'작업 등록·착수·완료와 확인이 필요한 상황을 앱을 열어두지 않아도 Telegram에서 받아볼 수 있습니다. 브라우저 알림과 별개인 선택 기능입니다.',
 telegramSetupMissing:'봇 토큰 미등록',telegramSetupPending:'채팅 수신처 연결 대기',telegramSetupPartial:'일부 프로젝트 미연결',
 telegramSetupCount:'알림 수신 가능 {ready}/{total}개 프로젝트',telegramSetupNav:'Telegram 알림 설정 필요',
 telegramSetupStart:'전체 프로젝트 알림용 봇 토큰 등록',telegramSetupContinue:'연결 설정 계속하기',
 telegramSetupLater:'나중에',telegramSetupNever:'다시 알리지 않기',
 telegramSetupStepToken:'봇 토큰 등록',telegramSetupStepStart:'봇 대화방에서 /start 전송',
 telegramSetupStepChat:'수신처 연결 확인',telegramSetupStepTest:'테스트 메시지 발송',
 telegramSetupStepWaiting:'연결 전 확인 필요',telegramSetupStepOptional:'연결 후 직접 확인',
 telegramSetupOptional:'Telegram 알림은 선택 사항이며 나중에 설정할 수 있습니다.'
});
Object.assign(I18N.en,{
 telegramSetupTitle:'Set up Telegram notifications',
 telegramSetupDescription:'Get task registrations, starts, completions and requests for attention via Telegram without keeping Task Mecca open. This is optional and separate from browser notifications.',
 telegramSetupMissing:'Bot token missing',telegramSetupPending:'Recipient chat not connected',telegramSetupPartial:'Some projects not connected',
 telegramSetupCount:'Ready to notify: {ready}/{total} projects',telegramSetupNav:'Telegram setup needed',
 telegramSetupStart:'Register bot token for all projects',telegramSetupContinue:'Continue connecting Telegram',
 telegramSetupLater:'Later',telegramSetupNever:"Don't remind me again",
 telegramSetupStepToken:'Register bot token',telegramSetupStepStart:'Send /start to the bot',
 telegramSetupStepChat:'Confirm recipient chat',telegramSetupStepTest:'Send a test message',
 telegramSetupStepWaiting:'Check before confirming connection',telegramSetupStepOptional:'Check manually after connecting',
 telegramSetupOptional:'Telegram notifications are optional. You can configure them later.'
});
function t(key, vars = {}) {
  const dict = I18N[state.language] || I18N.en;
  let value = dict[key] ?? I18N.en[key] ?? key;
  Object.entries(vars).forEach(([k,v]) => { value = value.replaceAll(`{${k}}`, String(v)); });
  return value;
}
// Use the same project name as the Hub and the open-session rail.
 // A direct project URL can render before Hub discovery has finished; in that
 // case its directory name is a stable, network-free fallback.
function projectLoadingText() {
  if(state.view!=='backlog'||!state.project)return t('loading');
  const path=state.project;
  const projects=state.hub?.projects||[];
  const named=projects.find(item=>item.path===path)?.name;
  const fallback=path.replace(/[\\/]+$/,'').split(/[\\/]/).pop();
  const project=String(named||'').trim()||fallback||path;
  return t('projectLoading',{project});
}
const OPERATION_COPY = {
  ko: { heading:'세션 운영 확인 필요', monitoring:'Web 세션 감시 중', targets:'개 프로젝트 감시', lastScan:'최근 확인', scope:'감시 대상 보기', gap:'Web 감시 공백', no_signal:'세션 무신호', runtime_unknown:'실행 상태 미확인', interrupted:'확인된 실행 중단', errored:'확인된 실행 오류', shutdown:'확인된 세션 종료', error:'실패 확인', warning:'확인 필요', info:'정보', evidence:'근거', seen:'마지막 관측', detected:'최초 발견', ended:'확인된 종료', recovered:'감시 재개', history:'과거 실행 관측', resolved:'현재 경고 해소', completedUnknown:'작업 완료 확인, 당시 실행 관측은 미확인', completionEvidence:'완료 확인 근거', completionAt:'작업 완료 시각', reconciliationAt:'경고 해소 시각', maintenance:'Telegram 전송 차단 · 유지보수 모드', action:'필요한 조치', project:'프로젝트', count:'건의 운영 사건', detail:'근거와 조치 보기' },
  en: { heading:'Session operation needs review', monitoring:'Web session monitoring', targets:'projects monitored', lastScan:'Last scan', scope:'View monitored projects', gap:'Web monitoring gap', no_signal:'No session signal', runtime_unknown:'Runtime unverified', interrupted:'Confirmed interruption', errored:'Confirmed execution error', shutdown:'Confirmed session shutdown', error:'Confirmed failure', warning:'Review needed', info:'Information', evidence:'Evidence', seen:'Last observed', detected:'First detected', ended:'Confirmed end', recovered:'Monitoring resumed', history:'Past runtime observations', resolved:'Current warning resolved', completedUnknown:'Task completion verified; runtime observation at the time remains unverified', completionEvidence:'Completion evidence', completionAt:'Task completed at', reconciliationAt:'Warning resolved at', maintenance:'Telegram transport blocked · maintenance mode', action:'Next action', project:'Project', count:'operation incidents', detail:'View evidence and action' },
};
const OPERATION_EVIDENCE = {
  ko: {
    claimed_handoff:'인계 수신이 보고되었습니다. 검수 수용이나 테스트 통과의 근거는 아닙니다.',
    t3_structured:'구조화된 T3 관측 근거입니다. 테스트 통과나 독립 검수 수용을 뜻하지 않습니다.',
    'doing assignment has no linked runtime attempt':'진행 중인 배정은 있지만 연결된 runtime attempt가 없습니다.',
    'verified hook has no recent signal':'해당 실행에서 수신한 Hook 이후 장시간 새 신호가 없습니다.',
    'observed execution has no recent signal':'해당 실행의 검증된 관측 이후 장시간 새 신호가 없습니다.',
    'runtime identity or hook execution unverified':'runtime identity 또는 Hook 실행 여부를 확인하지 못했습니다.',
    'terminal state lacks observed hook evidence':'종료 상태에 실제 Hook 수신 근거가 없습니다.',
    'web server scan gap; exact session stop time is unknown':'Web 서버의 감시 공백이 있었습니다. 그 사이의 정확한 세션 중단 시각은 알 수 없습니다.',
    'hook terminal state':'Hook이 종료 상태를 실제로 전달했습니다.',
    'verified structured execution terminal state':'검증된 T3 실행 근거에서 종료 상태를 확인했습니다.',
    'verified structured execution completed state':'검증된 T3 실행 근거에서 정상 완료를 확인했습니다.',
    'hook completed state':'Hook이 정상 완료 상태를 실제로 전달했습니다.',
  },
  en: {
    claimed_handoff:'A handoff claim was reported; this does not establish review acceptance or passing tests.',
    t3_structured:'Structured T3 observation; this does not establish passing tests or independent review acceptance.',
    'doing assignment has no linked runtime attempt':'A doing assignment has no linked runtime attempt.',
    'verified hook has no recent signal':'This attempt has no recent signal after an observed Hook.',
    'observed execution has no recent signal':'This attempt has no recent signal after a verified observation.',
    'runtime identity or hook execution unverified':'Runtime identity or Hook execution is unverified.',
    'terminal state lacks observed hook evidence':'The terminal state lacks an observed Hook event.',
    'web server scan gap; exact session stop time is unknown':'Web monitoring stopped; the exact session stop time is unknown.',
    'hook terminal state':'A Hook reported the terminal state.',
    'hook completed state':'A Hook reported normal completion.',
  },
};
function operationText(key) { return (OPERATION_COPY[state.language]||OPERATION_COPY.en)[key]||(key.startsWith('handoff_')?operationStageLabel(key):key); }
function operationEvidence(value,language=state.language) { const copy=OPERATION_EVIDENCE[language]||OPERATION_EVIDENCE.en; return Object.hasOwn(copy,value)?copy[value]:value; }
function operationAction(item) {
  if(state.language==='ko')return item.action;
  if(item.kind==='no_signal')return 'Controller: check the session and Hook delivery. Silence alone does not confirm that the Worker stopped.';
  if(item.kind==='monitor_gap')return 'Controller: verify session status with separate evidence for the monitoring gap.';
  if(item.quality==='confirmed')return 'Controller: review the termination evidence and decide whether to resume or reassign the work.';
  return 'Controller: compare assignment and runtime identity evidence. Do not infer Worker death or change backlog state automatically.';
}
function operationTime(value) { return value ? new Date(value).toLocaleString(localeCode()) : '—'; }
function operationStageLabel(stage) {
  const labels=state.language==='ko'?{assignment_pending:'배정 후 실행 연결 대기',worker_running:'워커 실행 중',worker_report_pending:'워커 완료 · 보고 대기',handoff_pending:'워커 보고 완료 · 인계 대기',controller_review:'컨트롤러 완료검토 중',review_complete:'검토 완료 · 최종 처리 대기',handoff_applied:'인계 처리 완료',handoff_failed:'인계 실패',handoff_stalled:'인계·검토 유예 초과'}:{assignment_pending:'Awaiting execution binding',worker_running:'Worker running',worker_report_pending:'Worker completed · report pending',handoff_pending:'Worker reported · handoff pending',controller_review:'Controller completion review',review_complete:'Review complete · finalization pending',handoff_applied:'Handoff applied',handoff_failed:'Handoff failed',handoff_stalled:'Handoff / review grace expired'};
  return labels[stage]||stage;
}
function renderOperationStages(stages) {
  const pending=stages.filter(item=>item.stage!=='worker_running'&&item.stage!=='handoff_applied'&&item.stage!=='controller_verified_complete'&&item.stage!=='runtime_observation_pending');
  if(!pending.length)return '';
  const ko=state.language==='ko';
  return `<details class="operation-scope operation-stages"><summary>${ko?'현재 인계·검토 단계':'Current handoff / review stages'} · ${pending.length}</summary>${pending.map(item=>`<div class="operation-stage"><strong>${esc(item.task_id)} · ${esc(operationStageLabel(item.stage))}</strong><span>${ko?'단계 시작':'Stage since'}: ${esc(operationTime(item.since))}${item.grace_until?` · ${ko?'유예 종료':'Grace until'}: ${esc(operationTime(item.grace_until))}`:''}</span><span>${esc(item.evidence)} · ${esc(item.assignment_id)}${item.handoff_id?` · ${esc(item.handoff_id)}`:''}</span></div>`).join('')}<p>${ko?'워커 완료와 검토 완료는 백로그 완료가 아닙니다. 최종 완료는 컨트롤러가 별도로 확인합니다.':'Worker or review completion is not backlog completion. The Controller verifies final completion separately.'}</p></details>`;
}
function renderOperationHistory(items) {
  if(!items.length)return '';
  return `<details class="operation-scope operation-history"><summary>${esc(operationText('history'))} · ${items.length}</summary>${items.map(item=>{
    if(item.recovery_evidence)return `<details class="operation-incident history"><summary><span class="operation-incident-type">${esc(operationText('resolved'))}</span><span class="operation-incident-subject">${esc(item.task_id)}</span><span class="operation-incident-expand">${esc(operationText('detail'))}</span></summary><dl><div><dt>${esc(operationText('evidence'))}</dt><dd>${esc(operationEvidence(item.evidence))}</dd></div><div><dt>${esc(operationText('reconciliationAt'))}</dt><dd>${esc(operationTime(item.recovered_at))}</dd></div><div class="operation-action"><dt>${esc(operationText('resolved'))}</dt><dd>${esc(item.recovery_evidence)}</dd></div></dl></details>`;
    const proof=item.resolution||{};
    return `<details class="operation-incident history"><summary><span class="operation-incident-type">${esc(operationText('resolved'))}</span><span class="operation-incident-subject">${esc(item.task_id)}</span><span class="operation-incident-expand">${esc(operationText('detail'))}</span></summary><dl><div class="operation-action"><dt>${esc(operationText('resolved'))}</dt><dd>${esc(proof.reason==='task_completed_runtime_observed'?(state.language==='ko'?'컨트롤러가 작업 완료를 확인했습니다. 관측된 실행 종료 근거를 보존합니다.':'Controller verified task completion; observed runtime completion is preserved.'):operationText('completedUnknown'))}</dd></div><div><dt>${esc(operationText('project'))}</dt><dd>${esc(item.project)}</dd></div><div><dt>${esc(operationText('evidence'))}</dt><dd>${esc(operationEvidence(item.evidence))}</dd></div><div><dt>${esc(operationText('seen'))}</dt><dd>${esc(operationTime(item.last_observed_at))}</dd></div><div><dt>${esc(operationText('detected'))}</dt><dd>${esc(operationTime(item.detected_at))}</dd></div><div><dt>${esc(operationText('completionAt'))}</dt><dd>${esc(operationTime(proof.completed_at))}</dd></div><div><dt>${esc(operationText('reconciliationAt'))}</dt><dd>${esc(operationTime(item.recovered_at))}</dd></div><div class="operation-action"><dt>${esc(operationText('completionEvidence'))}</dt><dd>${esc(proof.event_id)} · ${esc(proof.assignment_id)} · ${esc(proof.attempt_id)}<br>${esc(proof.task_path)}</dd></div></dl></details>`;
  }).join('')}</details>`;
}
function renderOperationBanner(payload) {
 const observed=Date.parse(payload.snapshot_at||''),prior=state.operationObservedAt||0;
 if(prior&&(!Number.isFinite(observed)||observed<prior))return;
 if(Number.isFinite(observed))state.operationObservedAt=observed;
 state.operationTombstones||={};
 for(const item of [...(payload.recent||[]),...(payload.resolved_observations||[])])if(item.id&&(item.recovered_at||item.resolution||item.recovery_evidence||item.history||item.active===false))state.operationTombstones[item.id]=true;
 state.operationPayload={snapshot_at:payload.snapshot_at||'',projects:payload.projects||[],stages:payload.stages||[],resolved_observations:payload.resolved_observations||[],telegram_transport_disabled:Boolean(payload.telegram_transport_disabled),user_holds:payload.user_holds||[],observation_history:payload.observation_history||[],diagnostics:payload.diagnostics||[]};
  state.sessionWarnings=(payload.active||[]).filter(item=>!state.operationTombstones[item.id]&&!item.recovered_at&&!item.resolution&&!item.recovery_evidence&&!item.policy_resolution&&item.kind!=='normal_exit'&&!item.history&&item.active!==false&&(!item.category||item.category==='current_operation'));
  renderUserAttention();
 if(state.view==='workload')render();
}
async function refreshOperations() {
  const request=++state.operationsRequest;
  try {
    const response=await fetch('/api/operations',{cache:'no-store'});
    if(!response.ok)return;
    const payload=await response.json();
    if(request!==state.operationsRequest)return;
    renderOperationBanner(payload);
    const projects=[...new Set((payload.projects||[]).filter(item=>!item.error).map(item=>item.path).filter(Boolean))];
    for(const key of Object.keys(state.commonUserAttention)){if(!projects.includes(state.commonUserAttention[key].project))delete state.commonUserAttention[key];}
    renderUserAttention();
    await Promise.all(projects.map(async project=>{
      try{
        const params=new URLSearchParams({project});
        const userRevisions={...state.commonUserRevision};
        const response=await fetch('/api/attention?'+params,{cache:'no-store'});
        if(!response.ok)return;
        const snapshot=await response.json();
        const snapshotScope=project+'|'+(snapshot.backlog_selection?.selected||'');
        if(request!==state.operationsRequest||(userRevisions[snapshotScope]||0)!==(state.commonUserRevision[snapshotScope]||0))return;
        const scope=snapshot.backlog_selection;
        if(scope&&Array.isArray(scope.candidates)){
          const paths=new Set([scope.selected,...scope.candidates.map(candidate=>candidate.path)].filter(Boolean));
          for(const key of Object.keys(state.commonUserAttention)){const source=state.commonUserAttention[key];if(source.project===project&&!paths.has(source.backlog))delete state.commonUserAttention[key];}
        }
        storeCommonUserAttention(snapshot,project,'');
        processTaskNotifications(snapshot,{project,backlog:'',updateCurrent:false});
        const selected=snapshot.backlog_selection?.selected||'';
        await Promise.all((snapshot.backlog_selection?.candidates||[]).filter(candidate=>candidate.path&&candidate.path!==selected).map(async candidate=>{
          const scoped=new URLSearchParams({project,backlog:candidate.path});
          const sourceKey=project+'|'+candidate.path,revision=state.commonUserRevision[sourceKey]||0;
          const result=await fetch('/api/attention?'+scoped,{cache:'no-store'});if(!result.ok)return;
          const data=await result.json();
          if(request!==state.operationsRequest||revision!==(state.commonUserRevision[sourceKey]||0))return;
          storeCommonUserAttention(data,project,candidate.path);
          processTaskNotifications(data,{project,backlog:candidate.path,updateCurrent:false});
        }));
      }catch(_){/* Current projections retry with the next successful refresh. */}
    }));
  } catch (_) { /* Current projections retry with the next successful refresh. */ }
  if(state.view==='notifications')loadNotificationHistory();
}

function localeCode() { return LANGUAGES[state.language]?.locale || 'en-US'; }

const $ = s => document.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function releaseLocalized(value) {
  if(value==null)return '';
  if(typeof value==='string')return value;
  return String(value[state.language]||value.en||value.ko||'');
}
function releaseSectionLabel(type) {
  return t({new:'releaseNewFeature',improved:'releaseImproved',fixed:'releaseFixed',important:'releaseImportant'}[type]||type);
}
function releaseSectionMarkup(sections=[]) {
  return (Array.isArray(sections)?sections:[]).map(section=>{
    const items=(section.items||[]).map(item=>'<li>'+esc(releaseLocalized(item))+'</li>').join('');
    if(!items)return '';
    return '<section class="release-section release-'+esc(section.type||'improved')+'"><h3>'+esc(releaseSectionLabel(section.type))+'</h3><ul>'+items+'</ul></section>';
  }).join('');
}
function currentReleaseVersion() {
  return normalizedVersion(state.versionInfo?.cli?.current||state.hub?.cli?.current||'');
}
function releaseNoteKnown(version) {
  return Boolean(state.releaseNoteDetails[version] || state.releaseNotes.some(item=>item.version===version));
}
function releaseNoteUnread(version=currentReleaseVersion()) {
  const current=currentReleaseVersion();
  if(!version||version!==current||!releaseNoteKnown(version))return false;
  return localStorage.getItem('task-mecca-release-notes-seen-version')!==version;
}
function renderReleaseNotesBadge() {
  const badge=$('#releaseNotesBadge');
  if(!badge)return;
  const current=currentReleaseVersion();
  if(releaseNoteUnread(current)){
    badge.textContent=t('releaseNotesNew');
    badge.classList.add('new');
    badge.removeAttribute('aria-hidden');
  }else{
    badge.textContent='';
    badge.classList.remove('new');
    badge.setAttribute('aria-hidden','true');
  }
}
function markReleaseNoteSeen(version) {
  if(!version)return;
  localStorage.setItem('task-mecca-release-notes-seen-version',version);
  localStorage.setItem('task-mecca-release-notes-dismissed-version',version);
  if(state.releaseNotePopup?.version===version)state.releaseNotePopup=null;
  state.releaseNotePopupMode='installed';
  renderReleaseNoteModal();
  renderReleaseNotesBadge();
  renderReleaseUnreadPrompt();
  if(state.view==='release-notes')render();
}
function dismissReleaseNotePopup() {
  const version=state.releaseNotePopup?.version;
  if(version&&state.releaseNotePopupMode!=='available'){
    localStorage.setItem('task-mecca-release-notes-dismissed-version',version);
  }
  state.releaseNotePopup=null;
  state.releaseNotePopupMode='installed';
  renderReleaseNoteModal();
  renderReleaseNotesBadge();
  renderReleaseUnreadPrompt();
}
function renderReleaseUnreadPrompt() {
  const el=$('#releaseUnreadPrompt');
  if(!el)return;
  const version=currentReleaseVersion();
  const dismissed=localStorage.getItem('task-mecca-release-notes-dismissed-version')===version;
  const visible=Boolean(version)&&!version.includes('-dev.')&&dismissed&&releaseNoteUnread(version)&&!state.releaseNotePopup&&state.view!=='release-notes';
  if(!visible){
    el.innerHTML='';
    return;
  }
  el.innerHTML='<div class="release-unread-copy"><span class="global-update-dot"></span><strong>'+esc(t('releaseUnreadBanner',{version}))+'</strong></div>'+
    '<button type="button" class="release-unread-action" id="releaseUnreadViewBtn">'+esc(t('releaseViewAgain'))+'</button>';
  $('#releaseUnreadViewBtn')?.addEventListener('click',async()=>{
    const detail=await loadReleaseNoteDetail(version);
    if(!detail)return;
    state.releaseNotePopup=detail;
    state.releaseNotePopupMode='installed';
    renderReleaseUnreadPrompt();
    renderReleaseNoteModal();
  });
}
async function loadReleaseNoteDetail(version) {
  version=String(version||'').trim();
  if(!version)return null;
  if(state.releaseNoteDetails[version])return state.releaseNoteDetails[version];
  try{
    const r=await fetch('/api/release-notes/'+encodeURIComponent(version),{cache:'no-store'});
    if(!r.ok)return null;
    const detail=await r.json();
    state.releaseNoteDetails[version]=detail;
    renderReleaseNotesBadge();
    return detail;
  }catch(_){ return null; }
}
async function loadReleaseNotes(reset=false) {
  if(state.releaseNotesLoading)return;
  if(reset){
    state.releaseNotes=[];
    state.releaseNotesTotal=0;
    state.releaseNotesHasMore=false;
    state.releaseNotesLoaded=false;
  }else if(state.releaseNotesLoaded&&!state.releaseNotesHasMore){
    return;
  }
  state.releaseNotesLoading=true;
  if(state.view==='release-notes')render();
  try{
    const offset=reset?0:state.releaseNotes.length;
    const r=await fetch('/api/release-notes?offset='+offset+'&limit=20',{cache:'no-store'});
    if(!r.ok)throw new Error('HTTP '+r.status);
    const body=await r.json();
    const items=Array.isArray(body.items)?body.items:[];
    state.releaseNotes=reset?items:[...state.releaseNotes,...items.filter(item=>!state.releaseNotes.some(existing=>existing.version===item.version))];
    state.releaseNotesTotal=Number(body.total)||state.releaseNotes.length;
    state.releaseNotesHasMore=Boolean(body.has_more);
    state.releaseNotesLoaded=true;
  }catch(_){
    state.releaseNotesLoaded=true;
  }finally{
    state.releaseNotesLoading=false;
    renderReleaseNotesBadge();
    if(state.view==='release-notes')render();
  }
}
function releaseNoteDetailMarkup(detail,options={}) {
  if(!detail)return '';
  const compact=Boolean(options.compact);
  const migration=detail.migration||{};
  const flags=[
    migration.required?'<span class="release-flag important">'+esc(t('releaseMigrationRequired'))+'</span>':'',
    migration.instruction_refresh?'<span class="release-flag">'+esc(t('releaseInstructionRefresh'))+'</span>':''
  ].filter(Boolean).join('');
  const categories=Array.isArray(detail.categories)?detail.categories:[];
  const highlights=Array.isArray(detail.highlights)?detail.highlights:[];
  const afterUpdate=Array.isArray(detail.after_update)?detail.after_update:[];
  const ko=state.language==='ko';
  const list=items=>'<ul>'+items.map(item=>'<li>'+esc(releaseLocalized(item))+'</li>').join('')+'</ul>';
  // Structured major releases: short pre-install decision (five changes and
  // after-update actions), six topical categories in historical detail view.
  // Older releases without this schema retain the existing section renderer.
  const editorial=categories.length&&highlights.length;
  const actionItems=afterUpdate.length?
    '<section class="release-next-actions"><h3>'+esc(ko?'업데이트 후 확인 사항':'After updating')+'</h3>'+list(afterUpdate)+'</section>':'';
  const content=editorial?
    (compact?
      '<section class="release-highlights"><h3>'+esc(ko?'주요 변경 사항':'Key changes')+'</h3>'+list(highlights)+'</section>'+actionItems:
      '<div class="release-categories">'+categories.map(category=>
        '<section class="release-category"><h3>'+esc(releaseLocalized(category.title))+'</h3>'+list(category.items||[])+'</section>'
      ).join('')+'</div>'+actionItems
    ):'<div class="release-sections">'+releaseSectionMarkup(detail.sections||[])+'</div>';
  return '<div class="release-detail '+(compact?'compact':'')+'">'+
    '<div class="release-detail-head"><div><span class="release-version">v'+esc(detail.version||'')+'</span><span class="release-date">'+esc(detail.date||'')+'</span></div>'+(flags?'<div class="release-flags">'+flags+'</div>':'')+'</div>'+
    '<p class="release-summary">'+esc(releaseLocalized(detail.summary))+'</p>'+content+'</div>';
}
function renderReleaseNoteModal() {
  const modal=$('#releaseNoteModal');
  if(!modal)return;
  const detail=state.releaseNotePopup;
  if(!detail){
    modal.hidden=true;
    modal.innerHTML='';
    document.body.classList.remove('release-modal-open');
    renderReleaseUnreadPrompt();
    return;
  }
  const available=state.releaseNotePopupMode==='available';
  modal.hidden=false;
  document.body.classList.add('release-modal-open');
  const title=available?t('updateChangesTitle',{version:detail.version||''}):t('updatedToVersion',{version:detail.version||''});
  const actions=available
    ? '<button type="button" class="action-btn secondary" id="releaseModalClose">'+esc(t('releaseClose'))+'</button><button type="button" class="action-btn" id="releaseModalUpgrade">'+esc(t('updateNow'))+'</button>'
    : '<button type="button" class="action-btn secondary" id="releaseModalDetails">'+esc(t('releaseDetails'))+'</button><button type="button" class="action-btn" id="releaseModalConfirm">'+esc(t('releaseConfirm'))+'</button>';
  modal.innerHTML='<div class="release-modal-backdrop" data-release-dismiss></div>'+
    '<section class="release-modal-card" role="dialog" aria-modal="true" aria-labelledby="releaseModalTitle">'+
      '<button class="release-modal-close" type="button" data-release-dismiss aria-label="'+esc(t('releaseClose'))+'" title="'+esc(t('releaseClose'))+'">×</button>'+
      '<div class="eyebrow">'+esc(available?t('updateChanges'):t('whatsNew'))+'</div>'+
      '<h2 id="releaseModalTitle">'+esc(title)+'</h2>'+
      releaseNoteDetailMarkup(detail,{compact:true})+
      '<div class="release-modal-actions">'+actions+'</div>'+
    '</section>';
  modal.querySelectorAll('[data-release-dismiss]').forEach(el=>el.addEventListener('click',dismissReleaseNotePopup));
  if(available){
    $('#releaseModalClose')?.addEventListener('click',dismissReleaseNotePopup);
    $('#releaseModalUpgrade')?.addEventListener('click',()=>{
      performUpgrade();
    });
  }else{
    $('#releaseModalConfirm')?.addEventListener('click',()=>markReleaseNoteSeen(detail.version));
    $('#releaseModalDetails')?.addEventListener('click',()=>{
      localStorage.setItem('task-mecca-release-notes-dismissed-version',detail.version);
      state.releaseNotePopup=null;
      state.releaseNotePopupMode='installed';
      renderReleaseNoteModal();
      navigateView('release-notes');
    });
  }
}
async function showAvailableUpdateNotes() {
  const cli=state.versionInfo?.cli||state.hub?.cli||{};
  const version=normalizedVersion(cli.latest||'');
  if(version)await openUpgradeDetails(version);
}
async function maybeShowCurrentReleaseNote() {
  const version=currentReleaseVersion();
  if(!version||version.includes('-dev.')){ renderReleaseNotesBadge(); return; }
  if(state.releaseNotePopupCheckedVersion===version){ renderReleaseNotesBadge(); return; }
  state.releaseNotePopupCheckedVersion=version;
  const detail=await loadReleaseNoteDetail(version);
  if(!detail){ renderReleaseNotesBadge(); return; }
  renderReleaseNotesBadge();
  const seen=localStorage.getItem('task-mecca-release-notes-seen-version');
  const dismissed=localStorage.getItem('task-mecca-release-notes-dismissed-version');
  if(seen===version||dismissed===version){
    renderReleaseUnreadPrompt();
    return;
  }
  state.releaseNotePopup=detail;
  state.releaseNotePopupMode='installed';
  renderReleaseUnreadPrompt();
  renderReleaseNoteModal();
}


// The update flow has one continuous visual surface: checking notes, an
// explicit decision, server-confirmed install phases, restart and errors.
let upgradeFlowMode='idle';
let upgradeFlowSession=0;
let upgradeFlowStartedAt=0;
let upgradeFlowTarget='';
let upgradeFlowTimer=null;
let upgradeFlowPollTimer=null;
let upgradeFlowPollBusy=false;
let upgradeFlowOwnRequest=false;
let upgradeFlowRestartWatching=false;
let upgradeFlowError='';

function upgradeFlowCopy(){
 const ko=state.language==='ko';
 return ko?{
  eyebrow:'TASK MECCA · SOFTWARE UPDATE',title:'Task Mecca 업데이트',
  notes:'업데이트 내용을 확인하고 있습니다',checking:'최신 버전과 설치 환경을 확인하고 있습니다',
  downloading:'업데이트 파일을 다운로드하고 있습니다',verifying:'다운로드 파일을 검증하고 있습니다',
  installing:'검증된 업데이트를 설치하고 있습니다',restarting:'웹 서비스를 재시작하고 있습니다',
  completed:'업데이트를 완료했습니다',failed:'업데이트를 완료하지 못했습니다',
  noNotes:'업데이트 상세 내용을 확인할 수 없습니다',noNotesHelp:'릴리스 노트 조회가 지연되거나 제공되지 않았습니다. 최신 버전으로 계속 진행할지 선택해 주세요.',
  waiting:'진행 중입니다. 업데이트 버튼을 다시 누르지 않아도 됩니다.',
  restartHelp:'연결이 잠시 끊길 수 있습니다. 준비되면 자동으로 다시 연결합니다.',
  longWait:'네트워크 상태에 따라 시간이 걸릴 수 있습니다. 작업이 계속 진행 중입니다.',
  cancel:'취소',close:'닫기',continue:'업데이트 진행',retry:'다시 시도',
  elapsed:'경과',stages:['확인','다운로드','검증','설치','재시작'],
  restartError:'웹 서버의 재시작을 확인하지 못했습니다. 웹 상태를 확인한 뒤 다시 접속해 주세요.'
 }:{
  eyebrow:'TASK MECCA · SOFTWARE UPDATE',title:'Task Mecca update',
  notes:'Checking update details',checking:'Checking the latest version and installation environment',
  downloading:'Downloading the update',verifying:'Verifying the downloaded file',
  installing:'Installing the verified update',restarting:'Restarting the Web service',
  completed:'Update completed',failed:'The update could not be completed',
  noNotes:'Update details are unavailable',noNotesHelp:'Release notes are delayed or unavailable. You can still choose to update.',
  waiting:'In progress. You do not need to press Update again.',
  restartHelp:'The connection may briefly drop. This page will reconnect when ready.',
  longWait:'This can take longer on slower connections. The update is still running.',
  cancel:'Cancel',close:'Close',continue:'Continue update',retry:'Retry',
  elapsed:'Elapsed',stages:['Check','Download','Verify','Install','Restart'],
  restartError:'Could not confirm the Web service restart. Check its status, then reconnect.'
 };
}
const upgradeFlowPhases=['checking','downloading','verifying','installing','restarting'];
function upgradeFlowOverlay(){
 let overlay=$('#upgradeFlowOverlay');
 if(overlay)return overlay;
 overlay=document.createElement('div');
 overlay.id='upgradeFlowOverlay';
 overlay.className='upgrade-flow-overlay';
 overlay.innerHTML='<div class="upgrade-flow-backdrop"></div>'+
  '<section class="release-modal-card upgrade-flow-card" role="dialog" aria-modal="true" aria-labelledby="upgradeFlowTitle" aria-describedby="upgradeFlowDescription">'+
  '<div class="eyebrow upgrade-flow-eyebrow"></div>'+
  '<div class="upgrade-flow-heading"><span class="upgrade-flow-spinner" aria-hidden="true"></span><div><h2 id="upgradeFlowTitle"></h2><p class="upgrade-flow-version"></p></div></div>'+
  '<p id="upgradeFlowDescription" class="upgrade-flow-description" role="status" aria-live="polite" aria-atomic="true"></p>'+
  '<div class="upgrade-flow-meter" aria-hidden="true"><span></span></div>'+
  '<ol class="upgrade-flow-stages"></ol>'+
  '<p class="upgrade-flow-help"></p>'+
  '<p class="upgrade-flow-error" role="alert" hidden></p>'+
  '<div class="upgrade-flow-footer"><span class="upgrade-flow-elapsed" aria-hidden="true"></span><div class="upgrade-flow-actions"></div></div>'+
  '</section>';
 document.body.appendChild(overlay);
 document.body.classList.add('release-modal-open');
 const dialog=overlay.querySelector('[role="dialog"]');
 dialog.setAttribute('tabindex','-1');
 overlay.addEventListener('keydown',event=>{
  if(event.key==='Escape' && ['notes','no-notes','failed','completed'].includes(upgradeFlowMode)){
   event.preventDefault();closeUpgradeFlow();return;
  }
  if(event.key!=='Tab')return;
  const controls=[...dialog.querySelectorAll('button:not([disabled])')];
  if(!controls.length){event.preventDefault();dialog.focus();return;}
  const first=controls[0],last=controls[controls.length-1];
  if(event.shiftKey&&(document.activeElement===first||document.activeElement===dialog)){event.preventDefault();last.focus();}
  else if(!event.shiftKey&&(document.activeElement===last||document.activeElement===dialog)){event.preventDefault();first.focus();}
 });
 dialog.focus();
 return overlay;
}
function updateFlowElapsed(){
 const overlay=$('#upgradeFlowOverlay');if(!overlay)return;
 const seconds=Math.max(0,Math.floor((Date.now()-upgradeFlowStartedAt)/1000));
 const minutes=String(Math.floor(seconds/60)).padStart(2,'0');
 const secs=String(seconds%60).padStart(2,'0');
 const element=overlay.querySelector('.upgrade-flow-elapsed');
 if(element)element.textContent=upgradeFlowCopy().elapsed+' '+minutes+':'+secs;
 if(upgradeFlowMode!=='failed'&&upgradeFlowMode!=='completed'&&seconds>=20){
  const help=overlay.querySelector('.upgrade-flow-help');
  if(help && upgradeFlowMode!=='no-notes')help.textContent=upgradeFlowCopy().longWait;
 }
}
function setUpgradeFlowStage(phase,error=''){
 upgradeFlowMode=phase;
 upgradeFlowError=error;
 const overlay=upgradeFlowOverlay(),copy=upgradeFlowCopy();
 overlay.dataset.phase=phase;
 overlay.querySelector('.upgrade-flow-eyebrow').textContent=copy.eyebrow;
 overlay.querySelector('#upgradeFlowTitle').textContent=copy.title;
 overlay.querySelector('.upgrade-flow-version').textContent=upgradeFlowTarget;
 const message=copy[phase]||copy.checking;
 overlay.querySelector('#upgradeFlowDescription').textContent=message;
 const errorEl=overlay.querySelector('.upgrade-flow-error');
 errorEl.hidden=!error;
 errorEl.textContent=error;
 overlay.querySelector('.upgrade-flow-spinner').hidden=['no-notes','failed','completed'].includes(phase);
 overlay.querySelector('.upgrade-flow-meter').hidden=['no-notes','failed','completed'].includes(phase);
 overlay.querySelector('.upgrade-flow-help').textContent=phase==='no-notes'?copy.noNotesHelp:phase==='restarting'?copy.restartHelp:phase==='failed'||phase==='completed'?'':copy.waiting;
 const current=phase==='notes'?0:upgradeFlowPhases.indexOf(phase);
 overlay.querySelector('.upgrade-flow-stages').innerHTML=copy.stages.map((label,i)=>
  '<li class="'+(current<0?'':i<current?'done':i===current?'current':'pending')+'">'+
  '<span class="upgrade-step-dot">'+(i<current?'✓':String(i+1))+'</span><span>'+esc(label)+'</span></li>').join('');
 const actions=overlay.querySelector('.upgrade-flow-actions');
 if(phase==='notes'||phase==='no-notes'){
  actions.innerHTML='<button type="button" class="action-btn secondary" data-upgrade-flow-cancel>'+esc(copy.cancel)+'</button>'+
   (phase==='no-notes'?'<button type="button" class="action-btn" data-upgrade-flow-continue>'+esc(copy.continue)+'</button>':'');
  actions.querySelector('[data-upgrade-flow-cancel]').addEventListener('click',closeUpgradeFlow);
  actions.querySelector('[data-upgrade-flow-continue]')?.addEventListener('click',()=>performUpgrade());
 }else if(phase==='failed'||phase==='completed'){
  actions.innerHTML='<button type="button" class="action-btn secondary" data-upgrade-flow-close>'+esc(copy.close)+'</button>'+
   (phase==='failed'?'<button type="button" class="action-btn" data-upgrade-flow-retry>'+esc(copy.retry)+'</button>':'');
  actions.querySelector('[data-upgrade-flow-close]').addEventListener('click',closeUpgradeFlow);
  actions.querySelector('[data-upgrade-flow-retry]')?.addEventListener('click',()=>performUpgrade());
 }else actions.innerHTML='';
 updateFlowElapsed();
 renderGlobalUpdateIndicator();
 if(!upgradeFlowTimer && phase!=='completed' && phase!=='failed'){
  upgradeFlowTimer=setInterval(updateFlowElapsed,1000);
 }
}
function stopUpgradeFlowTimers(){
 if(upgradeFlowTimer){clearInterval(upgradeFlowTimer);upgradeFlowTimer=null;}
 if(upgradeFlowPollTimer){clearInterval(upgradeFlowPollTimer);upgradeFlowPollTimer=null;}
 upgradeFlowPollBusy=false;
}
function closeUpgradeFlow(){
 if(['checking','downloading','verifying','installing','restarting'].includes(upgradeFlowMode))return;
 upgradeFlowSession++;
 upgradeFlowOwnRequest=false;
 upgradeFlowRestartWatching=false;
 stopUpgradeFlowTimers();
 $('#upgradeFlowOverlay')?.remove();
 document.body.classList.toggle('release-modal-open',Boolean(state.releaseNotePopup));
 upgradeFlowMode='idle';
 upgradeFlowError='';
 renderGlobalUpdateIndicator();
}
async function openUpgradeDetails(version){
 if(upgradeFlowMode!=='idle')return;
 const session=++upgradeFlowSession;
 upgradeFlowStartedAt=Date.now();
 upgradeFlowTarget=String(version||'');
 setUpgradeFlowStage('notes');
 // Showing the update decision must not wait for a slow GitHub/CDN
 // release-note request. Late notes are cached for a future click.
 const detail=await Promise.race([
  loadReleaseNoteDetail(version),
  new Promise(resolve=>setTimeout(()=>resolve(null),1200))
 ]);
 if(session!==upgradeFlowSession||upgradeFlowMode!=='notes')return;
 if(detail){
  closeUpgradeFlow();
  state.releaseNotePopup=detail;state.releaseNotePopupMode='available';
  renderReleaseNoteModal();
 }else{
  setUpgradeFlowStage('no-notes');
 }
}
async function observeUpgradeRestart(session){
 if(upgradeFlowRestartWatching || upgradeFlowOwnRequest)return;
 upgradeFlowRestartWatching=true;
 const target=String(upgradeFlowTarget.split(' → ').pop()||'');
 const ready=await waitForRestartedWeb(target);
 if(ready===false && session===upgradeFlowSession){
  stopUpgradeFlowTimers();
  setUpgradeFlowStage('failed',state.upgradeRestartDiagnostic||upgradeFlowCopy().restartError);
 }
 upgradeFlowRestartWatching=false;
}
function startUpgradeFlowPolling(session){
 if(upgradeFlowPollTimer)clearInterval(upgradeFlowPollTimer);
 upgradeFlowPollTimer=setInterval(async()=>{
  if(session!==upgradeFlowSession || upgradeFlowPollBusy || !upgradeFlowPhases.includes(upgradeFlowMode))return;
  upgradeFlowPollBusy=true;
  try{
   const r=await fetch('/api/upgrade-status',{cache:'no-store'});
   if(!r.ok)return;
   const status=await r.json();
   if(session!==upgradeFlowSession || !upgradeFlowPhases.includes(upgradeFlowMode))return;
   if(status.active && upgradeFlowPhases.includes(status.phase)){
    if(upgradeFlowPhases.indexOf(status.phase)>upgradeFlowPhases.indexOf(upgradeFlowMode)){
     setUpgradeFlowStage(status.phase);
    }
    if(status.phase==='restarting')void observeUpgradeRestart(session);
   }else if(!status.active && !upgradeFlowOwnRequest){
    if(status.phase==='failed'){
     stopUpgradeFlowTimers();
     setUpgradeFlowStage('failed',String(status.error||'Update failed'));
    }else if(status.phase==='completed'){
     stopUpgradeFlowTimers();
     setUpgradeFlowStage('completed');
     void refreshVersionInfo(true);
    }
   }
  }catch(_){/* Server restart may temporarily interrupt status polling. */}
  finally{upgradeFlowPollBusy=false;}
 },900);
}
async function resumeActiveUpgrade(){
 if(upgradeFlowMode!=='idle')return;
 try{
  const r=await fetch('/api/upgrade-status',{cache:'no-store'});
  if(!r.ok)return;
  const status=await r.json();
  if(!status.active || !upgradeFlowPhases.includes(status.phase) || upgradeFlowMode!=='idle')return;
  const cli=state.versionInfo?.cli||state.hub?.cli||{};
  upgradeFlowTarget=cli.current&&cli.latest
   ? String(cli.current)+' → '+String(cli.latest)
   : (state.language==='ko'?'진행 중인 업데이트에 다시 연결합니다':'Reconnecting to an active update');
  upgradeFlowStartedAt=Date.parse(status.started_at)||Date.now();
  const session=++upgradeFlowSession;
  state.releaseNotePopup=null;
  renderReleaseNoteModal();
  setUpgradeFlowStage(status.phase);
  startUpgradeFlowPolling(session);
  if(status.phase==='restarting')void observeUpgradeRestart(session);
 }catch(_){/* Older server versions have no status endpoint. */}
}

function renderGlobalUpdateIndicator() {
  const el=$('#globalUpdateIndicator');
  if(!el)return;
  const payload=state.versionInfo||{};
  const cli=payload.cli||state.hub?.cli||{};
  const project=payload.project||{};
  const projectMatches=state.project && project.path===state.project;
  if(cli.update_available){
    const from=String(cli.current||'-'), to=String(cli.latest||'-');
    const fullLabel=`${from} → ${to}`;
    const updateIcon='<svg class="update-arrow-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><circle cx="12" cy="12" r="9"/><path d="M12 17V7m0 0-4 4m4-4 4 4"/></svg>';
    el.innerHTML='<button type="button" class="global-update-pill available version-update-label" id="globalVersionUpdateBtn" '+(upgradeFlowMode!=='idle'?'disabled aria-busy="true" ':'')+'title="'+esc(t('updateNow')+' · '+fullLabel)+'" aria-label="'+esc(t('updateNow')+' · '+fullLabel)+'">'+
      '<span class="update-title">'+updateIcon+(cli.channel==='dev'?'<span class="badge update-channel">DEV</span>':'')+'</span>'+
      '<span class="update-versions"><span class="update-from">'+esc(from)+'</span><span class="update-separator">→</span><span class="update-to">'+esc(to)+'</span></span></button>';
    $('#globalVersionUpdateBtn')?.addEventListener('click',()=>openUpgradeDetails(cli.latest||''));
    return;
  }
  if(projectMatches && project.migration_available){
    const from=String(project.framework_version||'?');
    const to=String(cli.current||'?');
    const description=`Project Migration · ${from} → ${to}`;
    // Distinct from software-update (arrow-up) and refresh (circular arrow):
    // layered project assets moving to the target framework.
    const migrationIcon='<svg class="migration-transfer-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">'+
      '<path d="m2.5 6 7-3.5 7 3.5-7 3.5zM2.5 10l7 3.5 4.5-2.25M2.5 14l7 3.5 4-2"/>'+
      '<path d="M14 17h7m-3-3 3 3-3 3"/></svg>';
    el.innerHTML='<button type="button" class="global-update-pill migration" id="globalMigrateBtn" title="'+esc(description)+'" aria-label="'+esc(description)+'">'+
      '<span class="migration-title">'+migrationIcon+'<span>Project Migration</span></span>'+
      '<span class="migration-versions"><span class="migration-from">'+esc(from)+'</span><span class="migration-separator">→</span><span class="migration-to">'+esc(to)+'</span></span></button>';
    $('#globalMigrateBtn')?.addEventListener('click',e=>performProjectMigration(state.project,e.currentTarget));
    return;
  }
  const channel=String(cli.channel||'stable').toUpperCase();
  const versionLabel=channel+' · v'+String(cli.current||'-');
  if(state.versionCheckError){
    const message=state.language==='ko'?'업데이트 확인 실패 · 재시도':'Update check failed · Retry';
    el.innerHTML='<button type="button" class="global-update-pill version-label" id="globalVersionRetryBtn" title="'+esc(versionLabel+' · '+state.versionCheckError)+'" aria-label="'+esc(message)+'">'+
      '<span>'+esc(versionLabel)+'</span><span class="update-check-error">'+esc(message)+'</span></button>';
    $('#globalVersionRetryBtn')?.addEventListener('click',()=>void refreshVersionInfo(true));
    return;
  }
  el.innerHTML='<span class="global-update-pill version-label" title="'+esc(versionLabel)+'"><span>'+esc(versionLabel)+'</span></span>';
}

function revisionStateMap(rows=[]) {
  const out=new Map();
  (Array.isArray(rows)?rows:[]).forEach(row=>{
    const id=String(row?.id||'').toUpperCase();
    if(id)out.set(id,{id,title:String(row?.title||id),file_state:String(row?.file_state||'')});
  });
  return out;
}

function diffRevisionStates(beforeRows=[],afterRows=[]) {
  const before=revisionStateMap(beforeRows), after=revisionStateMap(afterRows), changes=[];
  after.forEach((next,id)=>{
    const previous=before.get(id);
    if(!previous){
      changes.push({id,title:next.title,from:'',to:next.file_state,kind:'registered'});
      return;
    }
    if(previous.file_state!==next.file_state){
      changes.push({id,title:next.title||previous.title,from:previous.file_state,to:next.file_state,kind:'state'});
    }
  });
  before.forEach((previous,id)=>{
    if(!after.has(id))changes.push({id,title:previous.title,from:previous.file_state,to:'',kind:'removed'});
  });
  changes.sort((a,b)=>a.id.localeCompare(b.id));
  return changes;
}

function statusChangeMarkup(changes=[]) {
  if(!changes.length)return '';
  const visible=changes.slice(0,3);
  const rows=visible.map(change=>{
    let transition='';
    if(change.kind==='registered')transition=`${t('taskRegistered')} · ${stateLabel(change.to)}`;
    else if(change.kind==='removed')transition=t('taskRemoved');
    else transition=`${stateLabel(change.from)} → ${stateLabel(change.to)}`;
    return `<li class="${change.to==='done'?'completed':''}"><strong>${esc(change.id)}</strong><span>${esc(change.title)}</span><b>${esc(transition)}</b></li>`;
  }).join('');
  const more=changes.length>visible.length?`<div class="content-update-more">${esc(t('moreStatusChanges',{n:changes.length-visible.length}))}</div>`:'';
  return `<div class="content-update-changes"><span class="content-update-changes-title">${esc(t('statusChanges'))}</span><ul>${rows}</ul>${more}</div>`;
}

function renderContentUpdatePrompt() {
  const el=$('#contentUpdatePrompt');
  if(!el)return;
  if(!state.pendingContentUpdate || !state.project || state.view!=='backlog'){
    el.innerHTML='';
    return;
  }
  const reason=state.detail&&state.pendingContentReason==='content'
    ? (state.language==='ko'
        ? '현재 보고 있는 '+state.detail+' 백로그 본문이 실제 변경되었습니다.'
        : 'The open task '+state.detail+' Markdown content has changed.')
    : state.pendingContentReason==='runtime'?t('runtimeChanged'):t('contentChanged');
  el.innerHTML=`<div class="content-update-copy"><strong>${esc(t('newContentAvailable'))}</strong><span class="content-update-reason">${esc(reason)} ${esc(t('refreshToSee'))}</span>${statusChangeMarkup(state.pendingContentChanges)}</div><button type="button" class="content-update-action" id="contentUpdateRefreshBtn">${esc(t('refreshNow'))}</button>`;
  $('#contentUpdateRefreshBtn')?.addEventListener('click',refreshVisibleContent);
}

let liveListRefreshScheduled=false;
function isLiveBacklogPage() {
  return Boolean(state.project && state.view==='backlog' && !state.detail && state.listPage===1);
}
function updateLiveListRelativeTimes() {
  if(!isLiveBacklogPage())return;
  document.querySelectorAll('.live-updated').forEach(el=>{el.textContent=ago(el.dataset.updatedAt)});
}
function scheduleLiveListRefresh() {
  if(liveListRefreshScheduled)return;
  liveListRefreshScheduled=true;
  const query=listQueryString();
  queueMicrotask(()=>{
    liveListRefreshScheduled=false;
    if(!isLiveBacklogPage() || query!==listQueryString())return;
    preserveViewportAndFocus(()=>refreshList(true));
  });
}

function markContentUpdate(reason='content',changes=[]) {
  if(!state.project)return;
  invalidateListPages();
  invalidateTaskDetailCache();
  if(state.view!=='backlog'){
    queueMicrotask(()=>refresh());
    return;
  }
  if(isLiveBacklogPage()){ scheduleLiveListRefresh(); return; }
  const wasPending=state.pendingContentUpdate;
  const previousReason=state.pendingContentReason;
  state.pendingContentUpdate=true;
  if(reason==='runtime' || !state.pendingContentReason)state.pendingContentReason=reason;
  if(Array.isArray(changes) && changes.length)state.pendingContentChanges=changes;
  if(!wasPending || previousReason!==state.pendingContentReason || changes.length)renderContentUpdatePrompt();
  if(!state.detail)refreshListSummary();
}

function acceptContentRevision(revision='',states=null,signalRevision=null) {
  const changed=Boolean(revision&&state.contentRevision&&revision!==state.contentRevision);
  if(changed)invalidateTaskDetailCache();
  if(revision)state.contentRevision=revision;
  // The content-first view may already have scheduled (or started) lifecycle
  // enrichment under the old revision. Reconcile the CURRENT view again;
  // obsolete requests must not leave "Checking lifecycle..." indefinitely.
  if(changed&&state.view==='backlog'&&state.detail&&state.detailTask?.content_only)
    scheduleTaskLiveEnrichment(state.detail,state.project,state.backlog);
  if(signalRevision!==null)state.signalRevision=signalRevision;
  if(Array.isArray(states))state.contentStateSnapshot=states;
  state.pendingContentUpdate=false;
  state.pendingContentReason='';
  state.pendingObservedRevision='';
  state.pendingContentChanges=[];
  renderContentUpdatePrompt();
}

async function maybeShowUpgradeRecovery() {
  try{
    const r=await fetch('/api/upgrade-recovery',{cache:'no-store'});
    if(!r.ok)return;
    const body=await r.json(), recovery=body?.recovery;
    if(!recovery?.id||recovery.status!=='rolled_back')return;
    const seen=localStorage.getItem('task-mecca-upgrade-recovery-seen');
    if(seen===recovery.id)return;
    localStorage.setItem('task-mecca-upgrade-recovery-seen',recovery.id);
    const attempted=recovery.attempted_version?(' '+recovery.attempted_version):'';
    const message=state.language==='ko'
      ? `Task Mecca${attempted} 업데이트 후 Web 서버를 정상적으로 시작하지 못해 이전 버전으로 자동 복구했습니다. 현재 Web은 계속 사용할 수 있습니다. 자세한 원인은 task-mecca web logs에서 확인할 수 있습니다.`
      : `Task Mecca${attempted} could not start the Web server after the update, so the previous version was restored automatically. Web remains available. See task-mecca web logs for details.`;
    alert(message);
  }catch(_){}
}

function maybeApplyStableBrandIntro() {
  const cli=state.versionInfo?.cli||state.hub?.cli||{};
  if((cli.channel||'stable')!=='stable')return;
  const marker='task-mecca-stable-brand-intro-v1';
  if(localStorage.getItem(marker)==='1')return;
  // The one-time branding migration must not overwrite an explicit choice.
  // The initial default is already Mecca Dark; existing preferences win.
  localStorage.setItem('task-mecca-palette-version','2');
  localStorage.setItem(marker,'1');
  applyPalette(state.palette);
  applyTheme(state.theme);
}

// A background cached read and a forced release check must never race to
// overwrite a newer update indicator. A force request following a cached read
// always gets its own release lookup.
let versionInfoRequest=null;
async function refreshVersionInfo(force=false) {
  if(versionInfoRequest){
    const ongoing=versionInfoRequest;
    const result=await ongoing.promise;
    return force&&!ongoing.force?refreshVersionInfo(true):result;
  }
  const request={force,promise:null};
  versionInfoRequest=request;
  request.promise=(async()=>{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    if(force)params.set('refresh','1');
    try{
      // Web backend may retry GitHub/CDN. A suspended or disconnected request
      // cannot hold the browser's updater single-flight gate indefinitely.
      const r=await fetchWithDeadline('/api/version?'+params.toString(),{cache:'no-store'},45000);
      if(!r.ok)throw new Error(`HTTP ${r.status}`);
      const payload=await r.json();
      // A failed lookup is NOT "up to date". Keep an already known good
      // update target and expose a visible retry action instead.
      if(force && (payload?.cli?.error || !payload?.cli?.latest)){
        state.versionCheckError=String(payload?.cli?.error || 'Latest version unavailable');
        if(!state.versionInfo && payload?.cli?.current)state.versionInfo=payload;
        renderGlobalUpdateIndicator();
        return {ok:false,error:state.versionCheckError};
      }
      const priorPreviewAvailability=devPreviewAvailable();
      state.versionInfo=payload;
      if(force || payload?.cli?.latest)state.versionCheckError='';
      await refreshExecutionTarget();
      if(devPreviewAvailable()!==priorPreviewAvailability)nav();
      if(state.view==='preview')queueMicrotask(()=>void maybeConfirmPreviewStop());
      maybeApplyStableBrandIntro();
      renderGlobalUpdateIndicator();
      renderReleaseNotesBadge();
      queueMicrotask(()=>maybeShowCurrentReleaseNote());
      queueMicrotask(()=>maybeShowPendingFrameworkSync());
      queueMicrotask(()=>maybeShowUpgradeRecovery());
      return {ok:true,info:payload};
    }catch(error){
      if(force){
        state.versionCheckError=String(error?.message || error);
        renderGlobalUpdateIndicator();
      }
      return {ok:false,error:String(error?.message || error)};
    }finally{
      if(versionInfoRequest===request)versionInfoRequest=null;
    }
  })();
  return request.promise;
}

// The current task's raw Markdown and canonical lifecycle have separate
// refresh contracts. Heartbeats in unrelated sessions are not text edits.
async function viewedTaskMarkdownChanged(project,backlog,id,displayedMarkdown) {
  const params=new URLSearchParams({project,projection:'content'});
  if(backlog)params.set('backlog',backlog);
  const response=await fetch('/api/tasks/'+encodeURIComponent(id)+'?'+params.toString(),{cache:'no-store'});
  if(!response.ok)throw new Error('Cannot validate visible Markdown');
  const body=await response.json();
  return String(body.raw_markdown||'')!==String(displayedMarkdown||'');
}

function taskTimingNow(){return typeof performance!=='undefined'&&performance.now?performance.now():Date.now();}
function recordTaskTiming(phase,url,started,response) {
  const end=taskTimingNow(),serverTiming=response?.headers?.get?.('Server-Timing')||'';
  const resourceURL=typeof URL!=='undefined'&&typeof location!=='undefined'&&location.href?new URL(url,location.href).href:url;
  const entries=typeof performance!=='undefined'?performance.getEntriesByName?.(resourceURL)||[]:[];
  const resource=entries[entries.length-1];
  const timing={phase,request_url:url,route:typeof location!=='undefined'&&location.hostname?.endsWith('.ts.net')?'tailscale':typeof location!=='undefined'&&['localhost','127.0.0.1','::1'].includes(location.hostname)?'localhost':'other',
    at:new Date().toISOString(),browser_ms:end-started,ttfb_ms:resource&&resource.responseStart?resource.responseStart-resource.requestStart:null,transfer_ms:resource&&resource.responseEnd?resource.responseEnd-resource.responseStart:null,server_timing:serverTiming};
  state.taskLoadTimings=[...(state.taskLoadTimings||[]),timing].slice(-50);
  if(typeof performance!=='undefined')try{performance.measure('task-mecca:'+phase,{start:started,end});}catch(_){}
  return timing;
}
function lifecycleSnapshotNotice(task){
  const snapshot=task.snapshot||{},trust=snapshot.trust;
  const retry=`<button id="lifecycleRetryBtn" class="action-btn secondary">${esc(state.language==='ko'?'다시 확인':'Retry')}</button>`;
  if(state.detailLifecycleError||trust==='error')return `<div class="lifecycle-load-error" role="alert"><span>${esc(state.language==='ko'?'최신 라이프사이클을 확인하지 못했습니다. 이전 확인 결과를 유지합니다.':'Could not verify the latest lifecycle. Showing the previous snapshot.')}</span>${retry}</div>`;
  if(trust==='pending')return `<p class="summary" role="status">${esc(state.language==='ko'?'라이프사이클 근거를 확인하고 있습니다.':'Checking lifecycle evidence.')}</p>`;
  if(trust==='stale')return `<div class="timing-note warning" role="status"><span>${esc(state.language==='ko'?'이전 확인 결과입니다. 최신 상태 확인이 필요합니다.':'This is an earlier snapshot. Check again for the latest state.')}</span>${retry}</div>`;
  return '';
}
function lifecycleVisualFingerprint(value) {
  const lifecycle=value||{};
  const events=(lifecycle.events||[]).map(event=>{
    const copy={...event};
    delete copy.interval; // live duration ticks already update locally
    return copy;
  });
  return JSON.stringify({events,current_state:lifecycle.current_state||'',
    current_state_at:lifecycle.current_state_at||'',
    lifecycle_inferred:Boolean(lifecycle.lifecycle_inferred),
    timing_incomplete:Boolean(lifecycle.timing_incomplete)});
}

let viewedLifecycleLastFetchAt=0,lifecycleSnapshotRetrySequence=0,viewedLifecycleRequestSequence=0;
function scheduleLifecycleSnapshotCheck(project,backlog,id,budget=5){
  if(budget<=0||typeof setTimeout!=='function')return;
  const sequence=++lifecycleSnapshotRetrySequence;
  setTimeout(()=>{
    if(sequence!==lifecycleSnapshotRetrySequence||state.view!=='backlog'||state.project!==project||state.backlog!==backlog||state.detail!==id||state.detailTask?.content_only)return;
    refreshViewedTaskLifecycle(project,backlog,id,{force:true,retryBudget:budget-1}).catch(()=>{});
  },1200);
}
async function refreshViewedTaskLifecycle(project,backlog,id,options={}) {
  if(state.view!=='backlog'||state.detail!==id||state.project!==project||
    state.backlog!==backlog||!state.detailTask||state.detailTask.content_only)return false;
  if(typeof document!=='undefined'&&document.visibilityState==='hidden')return false;
  const now=Date.now();
  if(!options.force&&now-viewedLifecycleLastFetchAt<10000)return false;
  viewedLifecycleLastFetchAt=now;
  const old=state.detailTask;
  const params=new URLSearchParams({project,projection:'lifecycle'});
  if(backlog)params.set('backlog',backlog);
  const timingStarted=taskTimingNow(),timingURL='/api/tasks/'+encodeURIComponent(id)+'?'+params.toString();
  const requestSequence=++viewedLifecycleRequestSequence;
  let response,payload;
  try {response=await fetchWithDeadline(timingURL,{cache:'no-store'});if(!response.ok)throw new Error('Could not load lifecycle projection');payload=await response.json();}
  catch(error){if(requestSequence===viewedLifecycleRequestSequence&&state.detail===id&&state.project===project&&state.backlog===backlog){state.detailLifecycleError=String(error?.message||error);refreshVisibleLifecycleSection();}throw error;}
  if(requestSequence!==viewedLifecycleRequestSequence||state.view!=='backlog'||state.detail!==id||state.project!==project||
    state.backlog!==backlog||!state.detailTask||
    state.detailTask.raw_markdown!==old.raw_markdown)return false;
  const before=lifecycleVisualFingerprint(state.detailTask.lifecycle);
  const after=lifecycleVisualFingerprint(payload.lifecycle);
  const oldNotice=JSON.stringify({trust:state.detailTask.snapshot?.trust,error:state.detailLifecycleError});
  const newer={...state.detailTask,...payload,lifecycle:payload.lifecycle||{},activity:payload.activity||{}};
  if(payload.snapshot?.trust==='pending'||payload.not_found){state.detailTask={...state.detailTask,snapshot:{...payload.snapshot,trust:'stale'}};refreshVisibleLifecycleSection();recordTaskTiming('lifecycle:refresh',timingURL,timingStarted,response);scheduleLifecycleSnapshotCheck(project,backlog,id,options.retryBudget??5);return false;}
  state.detailLifecycleError='';state.detailTask=newer;
  recordTaskTiming('lifecycle:refresh',timingURL,timingStarted,response);
  if(payload.snapshot?.trust==='stale')scheduleLifecycleSnapshotCheck(project,backlog,id,options.retryBudget??5);else lifecycleSnapshotRetrySequence++;
  if(before===after&&oldNotice===JSON.stringify({trust:newer.snapshot?.trust,error:''}))return true;
  const section=typeof document!=='undefined'?document.getElementById?.('lifecycle'):null;
  if(section&&!state.raw){
    const rect=section.getBoundingClientRect?.();
    const previouslyAbove=rect&&rect.bottom<=0;
    const oldHeight=rect?.height||0;
    const previousScroll=typeof window!=='undefined'?window.scrollY:0;
    // Patch only lifecycle children. Keep section identity for TOC observer,
    // preserve Markdown, open disclosures, focus and reading position.
    patchLifecycleEvidence(section,newer);
    if(document.getElementById?.('activityMetricsBody'))void loadTaskActivity(id,project);
    if(previouslyAbove&&typeof window!=='undefined'){
      const delta=(section.getBoundingClientRect?.().height||0)-oldHeight;
      if(delta)window.scrollTo?.({left:window.scrollX,top:previousScroll+delta,behavior:'auto'});
    }
  }
  return true;
}

// Bound foreground and background network calls. A request left pending while
// a laptop sleeps must not permanently hold the single-flight refresh gates.
async function fetchWithDeadline(url,options={},timeoutMs=20000) {
  const controller=new AbortController();
  const upstream=options.signal;
  const onAbort=()=>controller.abort();
  if(upstream?.aborted)controller.abort();
  else upstream?.addEventListener?.('abort',onAbort,{once:true});
  let timer;
  try {
    return await Promise.race([
      fetch(url,{...options,signal:controller.signal}),
      new Promise((_,reject)=>{timer=setTimeout(()=>{
        controller.abort();
        reject(new Error('Request timed out; retrying on the next refresh'));
      },timeoutMs);})
    ]);
  } finally {
    clearTimeout(timer);
    upstream?.removeEventListener?.('abort',onAbort);
  }
}

let revisionCheckInFlight=null;
async function checkContentRevision(establishOnly=false) {
  if(!state.project)return;
  if(revisionCheckInFlight)return revisionCheckInFlight;
  const project=state.project, backlog=state.backlog;
  revisionCheckInFlight=(async()=>{
    try{
      const params=new URLSearchParams();
      params.set('project',project);
      if(backlog)params.set('backlog',backlog);
      const r=await fetchWithDeadline('/api/revision?'+params.toString(),{cache:'no-store'},20000);
      if(!r.ok)return;
      const body=await r.json();
      if(project!==state.project || backlog!==state.backlog)return;
      const revision=body.revision||'', signalRevision=body.signal_revision||'', states=Array.isArray(body.states)?body.states:[];
      if(!revision)return;
      // Never acknowledge a newer revision merely because the caller
      // established the initial view. A file created between list fetch and
      // this check would otherwise be invisible until another change.
      if(!state.contentRevision || (establishOnly && state.view==='backlog' && Boolean(state.detail))){
        // A refreshed task detail already fetched its Markdown; unlike a
        // paginated list, it may acknowledge that new revision immediately.
        acceptContentRevision(revision,states,signalRevision);
        return;
      }
      const fingerprint=revision+'|'+signalRevision;
      // When a catalog snapshot was acknowledged without being painted,
      // its fingerprint can match forever although rows are missing. In an
      // unfiltered list, the lightweight /api/revision ID inventory is
      // authoritative about how many distinct backlog tasks exist (including
      // archived ones). Heal this mismatch without waiting for another task.
      const completeList=state.listData && !state.listData.pending_reconciliation &&
        state.statusFilters.includes('all') && state.tagFilters.length===0 &&
        !state.query.trim() && Number.isFinite(Number(state.listData.total));
      if(isLiveBacklogPage() && completeList && !state.listRevalidating &&
         !listRefreshInFlight && Number(state.listData.total)!==states.length) {
        markContentUpdate('content',diffRevisionStates(state.contentStateSnapshot,states));
        return;
      }
      if(state.view==='backlog'&&state.detail&&state.detailTask){
        const id=state.detail, displayed=state.detailTask;
        const stillCurrent=()=>project===state.project&&backlog===state.backlog&&
          state.view==='backlog'&&state.detail===id&&
          state.detailTask?.raw_markdown===displayed.raw_markdown;
        if(revision!==state.contentRevision &&
          !(state.pendingContentUpdate&&state.pendingContentReason==='content'&&state.pendingObservedRevision===fingerprint)){
          try{
            const changed=await viewedTaskMarkdownChanged(project,backlog,id,displayed.raw_markdown);
            if(!stillCurrent())return;
            if(changed){
              state.pendingObservedRevision=fingerprint;
              if(!state.pendingContentUpdate)markContentUpdate('content',diffRevisionStates(state.contentStateSnapshot,states).filter(change=>change.id===id));
            }else{
              invalidateListPages();
              state.contentRevision=revision;
              state.contentStateSnapshot=states;
            }
          }catch(_){return}
        }
        if(signalRevision!==state.signalRevision||(!state.pendingContentUpdate&&Date.now()-viewedLifecycleLastFetchAt>=10000)){
          try{
            const updated=await refreshViewedTaskLifecycle(project,backlog,id);
            if(updated&&stillCurrent())state.signalRevision=signalRevision;
          }catch(_){}
        }
        return;
      }
      if(revision!==state.contentRevision || signalRevision!==state.signalRevision){
        // A later page must keep its snapshot until the user refreshes.
        // Repeated 5-second checks for the same revision do not re-query a
        // heavy summary or repeatedly rebuild the refresh prompt.
        if(state.pendingContentUpdate && state.pendingObservedRevision===fingerprint)return;
        state.pendingObservedRevision=fingerprint;
        const changes=diffRevisionStates(state.contentStateSnapshot,states);
        if(state.view==='backlog')markContentUpdate(revision!==state.contentRevision?'content':'runtime',changes);
        else {
          acceptContentRevision(revision,states,signalRevision);
          queueMicrotask(()=>refresh());
        }
      } else if(!state.pendingContentUpdate && states.length) {
        state.contentStateSnapshot=states;
      }
    }catch(_){}
    finally{revisionCheckInFlight=null;}
  })();
  return revisionCheckInFlight;
}

async function refreshVisibleContent() {
  const scrollY=window.scrollY;
  state.pendingContentUpdate=false;
  state.pendingContentReason='';
  state.pendingObservedRevision='';
  renderContentUpdatePrompt();
  if(state.view==='backlog'){
    if(state.detail)await loadTaskDetail(state.detail);
    else await refreshList();
    await checkContentRevision(true);
  } else {
    await refresh();
    await checkContentRevision(true);
  }
  requestAnimationFrame(()=>window.scrollTo({top:scrollY,left:0,behavior:'auto'}));
}

let manualRefreshInFlight=false;
let manualRefreshFeedbackTimer=null;
function showManualRefreshFeedback(message,kind='info',temporary=true){
  const element=$('#refreshFeedback');
  if(!element)return;
  clearTimeout(manualRefreshFeedbackTimer);
  element.textContent=message;
  element.className='refresh-feedback visible'+(kind==='error'?' error':kind==='pending'?' pending':'');
  if(temporary){
    manualRefreshFeedbackTimer=setTimeout(()=>{
      element.className='refresh-feedback';
      element.textContent='';
    },kind==='error'?4500:3200);
  }
}
async function refreshAndCheckUpdates(){
  if(manualRefreshInFlight)return;
  manualRefreshInFlight=true;
  const button=$('#refreshBtn');
  if(button){
    button.disabled=true;
    button.classList.add('checking');
    button.setAttribute('aria-busy','true');
  }
  showManualRefreshFeedback(t('refreshChecking'),'pending',false);
  // Independent operations: a failed data reload must not skip the update check.
  const [contentResult,versionResult]=await Promise.allSettled([
    refreshVisibleContent(),refreshVersionInfo(true)
  ]);
  const version=versionResult.status==='fulfilled'
    ? versionResult.value
    : {ok:false,error:String(versionResult.reason)};
  if(contentResult.status==='rejected'){
    showManualRefreshFeedback(t('refreshDataFailed'),'error');
  }else if(!version?.ok){
    showManualRefreshFeedback(t('refreshCheckFailed'),'error');
  }else if(version.info?.cli?.update_available){
    showManualRefreshFeedback(t('refreshUpdateFound',{version:version.info.cli.latest}));
  }else{
    showManualRefreshFeedback(t('refreshUpToDate'));
  }
  if(button){
    button.disabled=false;
    button.classList.remove('checking');
    button.removeAttribute('aria-busy');
  }
  manualRefreshInFlight=false;
}

async function performUpgrade() {
 // One click must create one transaction. Even if the DOM is re-rendered
 // during a long download, another click cannot start a second attempt.
 if(['notes','checking','downloading','verifying','installing','restarting'].includes(upgradeFlowMode))return;
 const session=++upgradeFlowSession;
 stopUpgradeFlowTimers();
 upgradeFlowStartedAt=Date.now();
 state.upgradeRestartDiagnostic='';
 upgradeFlowOwnRequest=true;
 const cli=state.versionInfo?.cli||state.hub?.cli||{};
 upgradeFlowTarget=String(cli.current||'-')+' → '+String(cli.latest||'-');
 state.releaseNotePopup=null;
 state.releaseNotePopupMode='installed';
 renderReleaseNoteModal();
 setUpgradeFlowStage('checking');
 startUpgradeFlowPolling(session);
 try{
  const r=await fetch('/api/upgrade',{method:'POST',
    headers:{'X-Task-Mecca-Action':'1','Content-Type':'application/json'},
    body:JSON.stringify({expected_version:String(cli.latest||'')})});
  const body=await r.json();
  if(r.status===409 && body.status?.active){
   upgradeFlowOwnRequest=false;
   if(upgradeFlowPhases.includes(body.status.phase))setUpgradeFlowStage(body.status.phase);
   if(body.status.phase==='restarting')void observeUpgradeRestart(session);
   return;
  }
  if(!r.ok)throw new Error(body.error||'Upgrade failed');
  if(session!==upgradeFlowSession)return;
  upgradeFlowOwnRequest=false;
  stopUpgradeFlowTimers();
  if(body.restart_required && body.to && body.to!==body.from){
   setUpgradeFlowStage('restarting');
   const recovered=await waitForRestartedWeb(body.to,state.webBootID||'');
   if(recovered===false && session===upgradeFlowSession){
    stopUpgradeFlowTimers();
    setUpgradeFlowStage('failed',state.upgradeRestartDiagnostic||upgradeFlowCopy().restartError);
   }
   return;
  }
  setUpgradeFlowStage('completed');
  await refreshVersionInfo(true);
 }catch(error){
  if(session!==upgradeFlowSession)return;
  upgradeFlowOwnRequest=false;
  stopUpgradeFlowTimers();
  setUpgradeFlowStage('failed',String(error?.message||error));
 }
}

async function loadRuntimeHistory(page=1) {
  state.runtimeHistoryLoading=true;
  state.runtimeHistoryError='';
  if(state.view==='workload')render();
  try{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    params.set('page',String(Math.max(1,Number(page)||1)));
    params.set('page_size','20');
    const r=await fetch('/api/runtime/history?'+params.toString(),{cache:'no-store'});
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||`HTTP ${r.status}`);
    state.runtimeHistory=body;
    state.runtimeHistoryLoading=false;
    state.runtimeHistoryError='';
  }catch(e){
    state.runtimeHistoryLoading=false;
    state.runtimeHistoryError=String(e?.message||e||'Runtime history failed');
  }
  if(state.view==='workload')render();
}
async function toggleRuntimeHistory() {
  state.runtimeHistoryOpen=!state.runtimeHistoryOpen;
  if(state.runtimeHistoryOpen && !(state.runtimeHistory?.items||[]).length && !state.runtimeHistoryLoading) {
    await loadRuntimeHistory(1);
    return;
  }
  render();
}

async function loadRuntimeStorage(force=false) {
  if(state.runtimeStorageLoading)return;
  if(state.runtimeStorage&&!force)return;
  state.runtimeStorageLoading=true;
  state.runtimeStorageError='';
  if(state.view==='workload')render();
  try{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    const qs=params.toString()?`?${params}`:'';
    const r=await fetch('/api/runtime/storage'+qs,{cache:'no-store'});
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||`HTTP ${r.status}`);
    state.runtimeStorage=body;
  }catch(e){
    state.runtimeStorageError=String(e?.message||e||'Runtime storage failed');
  }finally{
    state.runtimeStorageLoading=false;
  }
  if(state.view==='workload')render();
}
async function toggleRuntimeStorage() {
  state.runtimeStorageOpen=!state.runtimeStorageOpen;
  if(state.runtimeStorageOpen) {
    await loadRuntimeStorage(true);
    return;
  }
  render();
}
async function performRuntimeCleanup(button) {
  const reclaim=Number(state.runtimeStorage?.cleanup?.reclaimable_bytes||0);
  if(reclaim<=0)return;
  if(!window.confirm(t('runtimeCleanupConfirm',{bytes:fmtBytes(reclaim)})))return;
  const original=button?.textContent||'';
  if(button){button.disabled=true;button.textContent=t('runtimeCleanupRunning');}
  try{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    const qs=params.toString()?`?${params}`:'';
    const r=await fetch('/api/runtime/storage'+qs,{
      method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({action:'cleanup'})
    });
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||'Runtime cleanup failed');
    state.runtimeStorage=body.storage||null;
    alert(t('runtimeCleanupDone',{bytes:fmtBytes(body.result?.reclaimed_bytes||0)}));
    state.runtimeHistory={items:[],page:1,page_size:20,total:0,total_pages:0,retention:{}};
    if(state.runtimeHistoryOpen)await loadRuntimeHistory(1);
    await refresh();
  }catch(e){
    alert(String(e?.message||e));
    if(button){button.disabled=false;button.textContent=original;}
  }
}

async function loadRuntimeRootSessions(page=1) {
  state.runtimeRootListLoading=true;
  state.runtimeRootListError='';
  if(state.view==='workload')render();
  try{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    params.set('page',String(Math.max(1,Number(page)||1)));
    params.set('page_size','10');
    params.set('status','previous');
    params.set('include_storage','1');
    const r=await fetch('/api/runtime/root-sessions?'+params.toString(),{cache:'no-store'});
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||`HTTP ${r.status}`);
    state.runtimeRootList=body;
  }catch(e){
    state.runtimeRootListError=String(e?.message||e||'Session load failed');
  }finally{
    state.runtimeRootListLoading=false;
  }
  if(state.view==='workload')render();
}
async function toggleRuntimeRootList() {
  state.runtimeRootListOpen=!state.runtimeRootListOpen;
  if(state.runtimeRootListOpen) {
    await loadRuntimeRootSessions(1);
    return;
  }
  render();
}
async function performRootSessionCleanup(button) {
  const rootSessionID=button?.dataset?.runtimeRootCleanup||'';
  const cleanupProject=button?.dataset?.sessionProject||state.project;
  const name=button?.dataset?.runtimeRootName||'Session';
  const bytes=Number(button?.dataset?.runtimeRootBytes||0);
  if(!rootSessionID)return;
  if(!window.confirm(t('runtimeRootCleanupConfirm',{name,bytes:fmtBytes(bytes)})))return;
  const original=button?.textContent||'';
  if(button){button.disabled=true;button.textContent=t('runtimeCleanupRunning');}
  try{
    const params=new URLSearchParams();
    if(cleanupProject)params.set('project',cleanupProject);
    const qs=params.toString()?`?${params}`:'';
    const r=await fetch('/api/runtime/root-sessions'+qs,{
      method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({action:'cleanup',root_session_id:rootSessionID})
    });
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||'Session cleanup failed');
    alert(t('runtimeRootCleanupDone',{bytes:fmtBytes(body.result?.reclaimed_bytes||bytes)}));
    await refresh();
    if(button?.dataset?.sessionProject)await loadWorkloadSessions();
    if(state.runtimeRootListOpen)await loadRuntimeRootSessions(Number(state.runtimeRootList?.page||1));
    if(state.runtimeStorageOpen)await loadRuntimeStorage(true);
  }catch(e){
    alert(String(e?.message||e));
    if(button){button.disabled=false;button.textContent=original;}
  }
}

async function performRuntimeHookAction(button) {
  const provider=button?.dataset?.provider||'all';
  const action=button?.dataset?.runtimeHookAction||'enable';
  const scope=button?.dataset?.scope||'device';
  const providerLabel=String(provider).toUpperCase();
  const confirmKey=action==='disable'?'runtimeHookDisableConfirm':'runtimeHookEnableConfirm';
  const confirmation=scope==='device'
    ?t(action==='disable'?'runtimeHookDeviceDisableConfirm':'runtimeHookDeviceEnableConfirm',{provider:providerLabel})
    :scope==='global'
    ?t(action==='disable'?'runtimeHookGlobalDisableConfirm':'runtimeHookGlobalEnableConfirm',{provider:providerLabel})
    :t(confirmKey,{provider:providerLabel});
  if(!window.confirm(confirmation))return;
  const original=button?.textContent||'';
  if(button){
    button.disabled=true;
    button.textContent=action==='disable'?t('runtimeHookDisabling'):t('runtimeHookConfiguring');
  }
  try{
    const params=new URLSearchParams();
    if(state.project)params.set('project',state.project);
    const qs=params.toString()?`?${params}`:'';
    const r=await fetch('/api/runtime/hooks'+qs,{
      method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({provider,action,scope})
    });
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||'Runtime hook action failed');
    await loadRuntimeHookStatus(true);
    await refresh();
    if(action==='enable')openRuntimeHookGuide(provider);
  }catch(e){
    alert(String(e?.message||e));
    if(button){button.disabled=false;button.textContent=original;}
  }
}

function openRuntimeHookGuide(provider) {
  setRuntimeHookGuide(provider,true);
  document.querySelector(`[data-runtime-hook-guide="${provider}"]`)?.scrollIntoView({block:'nearest',behavior:'auto'});
}
function setRuntimeHookGuide(provider,open) {
  state.runtimeHookGuideProvider=open?provider:null;
  document.querySelectorAll('[data-runtime-hook-guide]').forEach(guide=>{
    guide.hidden=!open||guide.dataset.runtimeHookGuide!==provider;
  });
  document.querySelectorAll('[data-runtime-hook-trust]').forEach(button=>{
    button.setAttribute('aria-expanded',String(open&&button.dataset.runtimeHookTrust===provider));
  });
}
function toggleRuntimeHookGuide(provider) {
  setRuntimeHookGuide(provider,state.runtimeHookGuideProvider!==provider);
}


async function performProjectMigration(project,button) {
  if(!project)return;
  const previousLabel=button?.textContent;
  if(button){button.disabled=true;button.textContent=t('migrating');}
  try{
  const body=await migrateProjectWithChoice(project,button);
  if(body.status==='cancelled')return;
    await refreshVersionInfo(false);
    await refreshVisibleContent();
    if(body.instruction_refresh_required||body.legacy_bootstrap)showMigrationResyncModal(body);
  }catch(e){
    alert(String(e?.message||e));
    if(button){button.disabled=false;renderGlobalUpdateIndicator();}
  }finally{
    if(button?.isConnected){button.disabled=false;button.textContent=previousLabel;}
  }
}
async function migrateProjectWithChoice(project,trigger) {
  let choice='',expectedPlan='';
  for(;;){
    const response=await fetch('/api/migrate',{method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},body:JSON.stringify({project,choice,expected_plan:expectedPlan})});
    const result=await response.json();
    if(response.ok)return result;
    if(result.status!=='choice_required')throw Error(result.error||'Migration failed');
    expectedPlan=result.plan_digest||'';
    choice=await migrationChoiceDialog(project,result.modified_files||[],trigger);
    if(choice==='cancel')return {status:'cancelled'};
  }
}
function migrationChoiceDialog(project,files,trigger) {
  const ko=state.language==='ko';
  return new Promise(resolve=>{
    const overlay=document.createElement('div');overlay.className='channel-switch-overlay hub-confirm-overlay';
    const options=[['overwrite',ko?'새 버전으로 덮어쓰기':'Overwrite with the new version'],['backup',ko?'기존 수정사항을 백업하고 진행':'Back up modifications and migrate'],['cancel',ko?'취소':'Cancel']];
    overlay.innerHTML=`<section class="channel-switch-modal migration-choice-modal" role="dialog" aria-modal="true" aria-labelledby="migrationChoiceTitle"><h2 id="migrationChoiceTitle">${esc(ko?'수정한 프레임워크 파일을 어떻게 처리할까요?':'How should modified framework files be handled?')}</h2><p>${esc(ko?'아직 변경된 파일은 없습니다. 백로그·프로젝트 설정·인증정보는 어떤 선택에서도 보존됩니다.':'No files have changed. Backlog, project settings and credentials are preserved for every choice.')}</p><div class="project-path"><code>${esc(project)}</code></div><ul class="migration-choice-files">${files.map(file=>`<li><code>${esc(file)}</code></li>`).join('')}</ul><div class="project-actions">${options.map(([value,label])=>`<button type="button" class="action-btn secondary" data-migration-choice="${value}">${esc(label)}</button>`).join('')}</div></section>`;
    let finished=false;
    const finish=value=>{if(finished)return;finished=true;overlay.remove();trigger?.focus();resolve(value);};
    overlay.querySelectorAll('[data-migration-choice]').forEach(button=>button.addEventListener('click',()=>finish(button.dataset.migrationChoice)));
    overlay.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();finish('cancel');}if(event.key==='Tab'){const buttons=[...overlay.querySelectorAll('button')];event.preventDefault();buttons[(buttons.indexOf(document.activeElement)+(event.shiftKey?-1:1)+buttons.length)%buttons.length].focus();}});
    document.body.append(overlay);overlay.querySelector('[data-migration-choice="cancel"]').focus();
  });
}
const fmtSec = n => {
  if (n == null || Number.isNaN(+n)) return '-';
  n = Math.max(0, Math.floor(+n));
  const d = Math.floor(n / 86400); n %= 86400;
  const h = Math.floor(n / 3600); n %= 3600;
  const m = Math.floor(n / 60), s = n % 60;
  return d ? `${d}d ${String(h).padStart(2,'0')}h ${String(m).padStart(2,'0')}m`
    : h ? `${String(h).padStart(2,'0')}:${String(m).padStart(2,'0')}:${String(s).padStart(2,'0')}`
    : `${String(m).padStart(2,'0')}:${String(s).padStart(2,'0')}`;
};
const ago = iso => {
  if (!iso) return '-';
  const sec = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (sec < 5) return t('justNow');
  if (sec < 60) return t('secondsAgo',{n:Math.floor(sec)});
  if (sec < 3600) return t('minutesAgo',{n:Math.floor(sec/60)});
  if (sec < 86400) return t('hoursAgo',{n:Math.floor(sec/3600)});
  return t('daysAgo',{n:Math.floor(sec/86400)});
};
const dateLabel = iso => {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  return d.toLocaleDateString(localeCode(), {year:'numeric', month:'2-digit', day:'2-digit'});
};
const dateTimeLabel = (iso, compact=false) => {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  const opts = compact
    ? {month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit'}
    : {year:'numeric', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', second:'2-digit'};
  return d.toLocaleString(localeCode(), opts);
};
function inline(s) {
  return esc(s)
    .replace(/`([^`]+)`/g,'<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g,'<strong>$1</strong>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)]+)\)/g,'<a href="$2" target="_blank" rel="noreferrer">$1</a>');
}
function markdown(md, opts = {}) {
  const copyCode = Boolean(opts.copyCode);
  md = String(md || '').trim();
  if (!md) return '<p class="summary">-</p>';
  const lines = md.split(/\r?\n/);
  let out = '', list = null, code = false, codeLang = '', codeLines = [], i = 0;
  const close = () => { if (list) { out += `</${list}>`; list = null; } };
  const flushCode = () => {
    const raw = codeLines.join('\n');
    const body = esc(raw);
    out += codeLang === 'mermaid' ? mermaidBlock(body) : (copyCode ? copyableCodeBlock(body) : `<pre><code>${body}</code></pre>`);
    code = false; codeLang = ''; codeLines = [];
  };
  while (i < lines.length) {
    const l = lines[i];
    if (l.startsWith('```')) {
      close();
      if (code) flushCode();
      else { code = true; codeLang = l.slice(3).trim().toLowerCase().split(/\s+/)[0] || ''; }
      i++; continue;
    }
    if (code) { codeLines.push(l); i++; continue; }
    if (/^\|.*\|$/.test(l) && i+1 < lines.length && /^\|\s*:?-+/.test(lines[i+1])) {
      close();
      const head = l.slice(1,-1).split('|').map(x=>x.trim()); i += 2;
      const rows = [];
      while (i < lines.length && /^\|.*\|$/.test(lines[i])) { rows.push(lines[i].slice(1,-1).split('|').map(x=>x.trim())); i++; }
      out += '<table><thead><tr>' + head.map(x=>`<th>${inline(x)}</th>`).join('') + '</tr></thead><tbody>' +
        rows.map(r=>'<tr>'+head.map((_,j)=>`<td>${inline(r[j]||'')}</td>`).join('')+'</tr>').join('') + '</tbody></table>';
      continue;
    }
    const h = l.match(/^(#{1,4})\s+(.+)/);
    if (h) { close(); const n = h[1].length; out += `<h${n}>${inline(h[2])}</h${n}>`; i++; continue; }
    const chk = l.match(/^-\s+\[([ xX])\]\s+(.+)/);
    if (chk) { close(); out += `<div class="check ${chk[1].toLowerCase()==='x'?'done':''}"><span class="check-box">${chk[1].toLowerCase()==='x'?'✓':''}</span><span>${inline(chk[2])}</span></div>`; i++; continue; }
    const ul = l.match(/^\s*-\s+(.+)/), ol = l.match(/^\s*\d+\.\s+(.+)/);
    if (ul || ol) {
      const want = ul ? 'ul' : 'ol';
      if (list !== want) { close(); list = want; out += `<${want}>`; }
      out += `<li>${inline((ul || ol)[1])}</li>`; i++; continue;
    }
    if (!l.trim()) { close(); i++; continue; }
    close(); out += `<p>${inline(l)}</p>`; i++;
  }
  close();
  if (code) flushCode();
  return out;
}

const MERMAID_LOCAL_URL = '/vendor/mermaid.min.js';
const MERMAID_CDN_URLS = [
  'https://cdnjs.cloudflare.com/ajax/libs/mermaid/11.10.0/mermaid.min.js',
  'https://cdn.jsdelivr.net/npm/mermaid@11.10.0/dist/mermaid.min.js',
];
let mermaidModulePromise = null;
let mermaidRenderSeq = 0;
const SOURCE_ICON = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18-6-6 6-6"/><path d="m15 6 6 6-6 6"/></svg>`;
function mermaidBlock(body) {
  return `<div class="mermaid-wrap"><div class="mermaid-toolbar"><span class="mermaid-label">${esc(t('mermaid'))}</span><div class="mermaid-actions"><button class="mermaid-source-toggle" type="button" aria-label="${esc(t('showSource'))}" title="${esc(t('showSource'))}">${SOURCE_ICON}</button><button class="copy-code-btn mermaid-copy-btn" type="button" aria-label="${esc(t('copyCode'))}" title="${esc(t('copyCode'))}">${COPY_ICON}</button></div></div><div class="mermaid-canvas" aria-busy="true"><span class="mermaid-loading">${esc(t('renderingDiagram'))}</span></div><div class="mermaid-source" hidden><pre><code>${body}</code></pre></div></div>`;
}
function effectiveTheme() {
  if (state.theme === 'dark' || state.theme === 'light') return state.theme;
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}
function loadMermaidScript(url, label) {
  if (window.mermaid) return Promise.resolve(window.mermaid);
  return new Promise((resolve, reject) => {
    const existing = [...document.scripts].find(s => s.src === new URL(url, window.location.href).href);
    const finish = () => window.mermaid
      ? resolve(window.mermaid)
      : reject(new Error(`${label} loaded but did not expose window.mermaid`));
    if (existing) {
      if (existing.dataset.taskMeccaLoaded === '1') { finish(); return; }
      existing.addEventListener('load', finish, {once:true});
      existing.addEventListener('error', () => reject(new Error(`${label} failed to load`)), {once:true});
      return;
    }
    const script = document.createElement('script');
    script.src = url;
    script.async = true;
    script.dataset.taskMeccaMermaid = '1';
    script.onload = () => { script.dataset.taskMeccaLoaded = '1'; finish(); };
    script.onerror = () => reject(new Error(`${label} failed to load`));
    document.head.appendChild(script);
  });
}
function loadLocalMermaid() {
  return loadMermaidScript(MERMAID_LOCAL_URL, 'Local Mermaid runtime');
}
async function loadCdnMermaid() {
  let lastError = null;
  for (const [idx, url] of MERMAID_CDN_URLS.entries()) {
    try { return await loadMermaidScript(url, `Mermaid CDN runtime ${idx + 1}`); }
    catch (err) { lastError = err; }
  }
  throw lastError || new Error('All Mermaid CDN runtimes failed to load');
}
async function getMermaid() {
  if (!mermaidModulePromise) {
    mermaidModulePromise = loadLocalMermaid().catch(() => loadCdnMermaid());
  }
  return mermaidModulePromise;
}
async function renderMermaidDiagrams(force = false) {
  const blocks = [...document.querySelectorAll('.mermaid-wrap')];
  if (!blocks.length) return;
  let mermaid;
  try { mermaid = await getMermaid(); }
  catch (err) {
    blocks.forEach(block => {
      const canvas = block.querySelector('.mermaid-canvas');
      if (!canvas) return;
      canvas.setAttribute('aria-busy','false');
      canvas.innerHTML = `<div class="mermaid-error"><strong>${esc(t('mermaidUnavailable'))}</strong><span>${esc(t('mermaidUnavailableDetail'))}</span></div>`;
    });
    return;
  }
  const theme = effectiveTheme();
  mermaid.initialize({startOnLoad:false, securityLevel:'strict', theme, suppressErrorRendering:true});
  for (const block of blocks) {
    if (!force && block.dataset.renderedTheme === theme) continue;
    const code = block.querySelector('.mermaid-source code')?.textContent?.trim() || '';
    const canvas = block.querySelector('.mermaid-canvas');
    if (!canvas || !code) continue;
    canvas.setAttribute('aria-busy','true');
    try {
      const id = `task-mecca-mermaid-${++mermaidRenderSeq}`;
      const {svg, bindFunctions} = await mermaid.render(id, code);
      canvas.innerHTML = svg;
      bindFunctions?.(canvas);
      block.dataset.renderedTheme = theme;
      canvas.setAttribute('aria-busy','false');
    } catch (err) {
      canvas.setAttribute('aria-busy','false');
      canvas.innerHTML = `<div class="mermaid-error"><strong>${esc(t('mermaidFailed'))}</strong><span>${esc(String(err?.message || err || t('invalidMermaid')))}</span></div>`;
    }
  }
}
function bindMermaidControls() {
  document.querySelectorAll('.mermaid-source-toggle').forEach(btn => {
    if (btn.dataset.bound === '1') return; btn.dataset.bound = '1';
    btn.addEventListener('click', () => {
      const wrap = btn.closest('.mermaid-wrap'); const src = wrap?.querySelector('.mermaid-source'); if (!src) return;
      src.hidden = !src.hidden; btn.classList.toggle('active', !src.hidden); btn.title = src.hidden ? t('showSource') : t('hideSource');
    });
  });
}

const COPY_ICON = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 8h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2Z"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h2"/></svg>`;
const CHECK_ICON = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"/></svg>`;
function copyableCodeBlock(body) {
  return `<div class="copy-code-wrap"><button class="copy-code-btn" type="button" aria-label="${esc(t('copyCode'))}" title="${esc(t('copyCode'))}">${COPY_ICON}</button><pre><code>${body}</code></pre></div>`;
}
async function copyText(text) {
  if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return; }
  const ta=document.createElement('textarea'); ta.value=text; ta.setAttribute('readonly',''); ta.style.position='fixed'; ta.style.opacity='0'; document.body.appendChild(ta); ta.select();
  const ok=document.execCommand('copy'); ta.remove(); if(!ok) throw new Error('copy failed');
}
function bindCopyButtons() {
  document.querySelectorAll('.copy-code-btn').forEach(btn=>{
    if(btn.dataset.bound==='1') return; btn.dataset.bound='1';
    btn.addEventListener('click',async()=>{
      const code=btn.closest('.copy-code-wrap')?.querySelector('code') || btn.closest('.mermaid-wrap')?.querySelector('.mermaid-source code'); if(!code) return;
      try {
        await copyText(code.textContent || '');
        btn.classList.add('copied'); btn.innerHTML=CHECK_ICON; btn.setAttribute('aria-label',t('copied')); btn.title=t('copied');
        setTimeout(()=>{btn.classList.remove('copied');btn.innerHTML=COPY_ICON;btn.setAttribute('aria-label',t('copyCode'));btn.title=t('copyCode');},1500);
      } catch(e) { btn.classList.add('copy-error'); btn.title=t('copyFailed'); setTimeout(()=>btn.classList.remove('copy-error'),1500); }
    });
  });
}

function titleOf(t) { return String(t.title || '').replace(new RegExp('^'+t.id+'\\s+','i'),'') || t.id; }
function summaryText(value) {
  const raw=String(value||'').trim();
  if(!raw)return '';
  const line=raw.split(/\r?\n/).map(x=>x.trim()).find(Boolean)||'';
  return line
    .replace(/^#{1,4}\s+/,'')
    .replace(/^[-*]\s+/,'')
    .replace(/^\d+\.\s+/,'')
    .replace(/^\[[ xX]\]\s+/,'')
    .replace(/\*\*([^*]+)\*\*/g,'$1')
    .replace(/\[([^\]]+)\]\([^)]+\)/g,'$1')
    .replace(/`([^`]+)`/g,'$1')
    .trim();
}
function humanSummary(task) {
  const doc=task.document||{}, raw=doc.summary||{}, req=doc.requirements||{}, reason=effectiveAttentionReason(task);
  // Only author-verified concise fields may be shown as achievements. Technical
  // result logs are never passed off as human-readable conclusions.
  const purpose=summaryText(raw.purpose)||summaryText(req.goal)||summaryText(task.fields?.설명)||titleOf(task);
  const change=summaryText(raw.change);
  const statusDetail=reason?summaryText(reason.message||reason.title):summaryText(raw.status_result);
  const follow=summaryText(reason?.resume_condition)||summaryText(raw.follow_up)||(task.file_state==='hold'?summaryText(task.fields?.재개조건):'');
  const statusResult=stateLabel(task.state)+(statusDetail?' · '+statusDetail:'');
  return {purpose,change,status_result:statusResult,follow_up:follow,canonical:Boolean(doc.summary_present)};
}
function summaryPreview(value,max=150) {
  const text=summaryText(value);
  if(text.length<=max)return text;
  return text.slice(0,Math.max(0,max-1)).trimEnd()+'…';
}
function detailDisclosure(id,label,preview,body,open=false) {
  return `<details class="section detail-section detail-disclosure" id="${esc(id)}" data-toc-label="${esc(label)}" ${open?'open':''}><summary><div><h2>${esc(label)}</h2>${preview?`<p>${esc(preview)}</p>`:''}</div><span class="detail-disclosure-chevron">⌄</span></summary><div class="detail-disclosure-body">${body}</div></details>`;
}
function semanticSection(id,label,summary,body) {
  const value=summaryText(summary);
  if(value)return detailDisclosure(id,label,value,body);
  return `<section class="section detail-section detail-static" id="${esc(id)}" data-toc-label="${esc(label)}"><div class="detail-static-head"><h2>${esc(label)}</h2></div><div class="detail-static-body">${body}</div></section>`;
}
function relationBadges(ids,kind) {
  const rows=(ids||[]).filter(Boolean);
  if(!rows.length)return '<span class="summary">-</span>';
  return rows.map(id=>`<button type="button" class="relation-link badge" data-relation-id="${esc(id)}">${esc(id)} · ${esc(kind)}</button>`).join(' ');
}
function runtimeObservationHealthy(task) {
  if(task?.runtime_activity?.health==='active')return true;
  const id=String(task?.id||'').toUpperCase();
  const roots=state.workload?.root_sessions?.items||state.workload?.root_sessions||[];
  return Array.isArray(roots)&&roots.some(root=>(root.attempts||[]).some(a=>String(a.task_id||'').toUpperCase()===id && !a.terminal && ['starting','running'].includes(String(a.current_state||'').toLowerCase())));
}
function effectiveAttentionReason(task) {
  const reason=task?.attention_reason||null;
  if(!reason)return null;
  if(reason.type!=='runtime_unknown')return reason;
  const hooks=Array.isArray(state.runtimeHookStatus)?state.runtimeHookStatus:[];
  const metadata=task?.runtime_metadata||task?.document?.runtime||{};
  const provider=String(metadata?.runtime_provider||task?.fields?.RuntimeProvider||'').toLowerCase();
  const relevant=provider?hooks.filter(h=>String(h.provider||'').toLowerCase()===provider):hooks.filter(h=>Boolean(h.in_use));
  const hookReady=relevant.some(h=>Boolean(h.configured)&&!Boolean(h.needs_attention));
  // If hooks are healthy or Workload already observes this task running, the
  // generic "check runtime/hook" warning is misleading. Keep correlation
  // diagnostics internal; the user has no hook action to take.
  if(hookReady||runtimeObservationHealthy(task))return null;
  return reason;
}
function humanSummaryCard(task) {
  const s=humanSummary(task), reason=effectiveAttentionReason(task);
  const rows=[[t('summaryPurpose'),s.purpose],[t('summaryChange'),s.change],[t('summaryStatusResult'),s.status_result],[t('summaryFollowUp'),s.follow_up]].filter(([,value])=>Boolean(value));
  const links=[];
  const kind=task.document?.contract_kind||'legacy';
  links.push(['related-work',t('relatedWork')],['operations',t('operationsEvidence')],['lifecycle',t('lifecycle')],['workflow',state.language==='ko'?'작업 흐름':'Workflow']);
  if(kind==='defined')links.push(['background',t('backgroundProblem')],['requirements',t('requirements')],['scope',t('workScope')],['acceptance',t('completionCriteria')]);
  else if(kind==='simple')links.push(['task-definition',t('taskDefinition')],['acceptance',t('completionCriteria')]);
  else links.push(['legacy-task',t('legacyDetails')]);
  if(task.document?.result_summary && Object.values(task.document.result_summary).some(Boolean))links.push(['outcome-summary',state.language==='ko'?'핵심 결과':'Key outcome']);
  links.push(['progress-result',state.language==='ko'?'상세 결과 및 기술 근거':'Detailed results and evidence'],['verification',t('verificationDetail')]);
  const urgent=reason?`<div class="summary-alert ${reason.severity==='danger'?'danger':''}"><strong>${esc(reason.title||t('needsAttention'))}</strong><span>${esc(reason.message||'')}</span>${reason.resume_condition?`<span>${esc(reason.resume_condition)}</span>`:''}</div>`:'';
  return `<section class="human-summary-card detail-section" id="human-summary" data-toc-label="${esc(t('humanSummary'))}"><div class="human-summary-head"><div><div class="eyebrow">${esc(t('humanSummary'))}</div>${!s.canonical?`<span class="summary-source">${esc(t('summaryFallback'))}</span>`:''}</div></div><div class="human-summary-grid">${rows.map(([label,value])=>`<div class="human-summary-row"><span>${esc(label)}</span><strong>${esc(value)}</strong></div>`).join('')}</div>${urgent}<div class="detail-jump-list"><span>${esc(t('detailLinks'))}</span>${links.map(([id,label])=>`<a href="#${esc(id)}" data-detail-target="${esc(id)}">${esc(label)}</a>`).join('')}</div></section>`;
}
Object.assign(I18N.ko,{controllerReviewPending:'Controller 검토 대기',controllerReview:'Controller 검토 중',controllerFinalizing:'Controller 완료 처리 중',controllerRecovery:'Controller 복구 필요'});
Object.assign(I18N.en,{controllerReviewPending:'Controller review pending',controllerReview:'Controller review in progress',controllerFinalizing:'Controller finalization in progress',controllerRecovery:'Controller recovery needed'});
function healthLabel(h) { if(String(h).startsWith('controller_'))return ({controller_review_pending:t('controllerReviewPending'),controller_review:t('controllerReview'),controller_finalizing:t('controllerFinalizing'),controller_recovery:t('controllerRecovery')})[h]||h; return ({healthy:t('active'),quiet:t('quiet'),stale:t('stale'),worker_missing:t('workerMissing'),runtime_unknown:t('runtimeUnknown'),awaiting_finalize:t('controllerReviewPending'),needs_user:t('needsUser'),'n/a':'-'})[h] || h; }
function stateLabel(s) { if(String(s).startsWith('controller_'))return healthLabel(s); return ({doing:t('working'),ready:t('ready'),blocked:t('blocked'),hold:t('hold'),done:t('done'),todo:t('todo'),needs_user:t('needsUser'),awaiting_finalize:t('controllerReviewPending'),stalled:t('stalled')})[s] || s; }
function lifecycleEventLabel(label) { return ({Registered:t('eventRegistered'),Assigned:t('eventAssigned'),Started:t('eventStarted'),'Controller review started':t('eventReviewStarted'),Waiting:t('eventWaiting'),Resumed:t('eventResumed'),Hold:t('eventHold'),Completed:t('eventCompleted')})[label] || label; }
function lifecycleEvidenceLabel(event) {
  // Lifecycle Actor is the actor of an immutable report, NOT the current
  // Markdown Agent. The exact historical assignment is a separate source.
  const ko=state.language==='ko';
  let source='';
  if(event.source==='git')source=ko?'Git 이력':'Git history';
  else if(event.source==='runtime_observed'&&!event.provisional)source=ko?'파일 상태 관측':'File observation';
  else if(event.source!=='durable_lifecycle'&&event.source!=='execution_ledger'&&event.source!=='runtime_observed')source=event.source||'';
  const actor=String(event.actor||'');
  const assigned=String(event.assigned_worker||'');
  const kind=event.kind||'';
  const evidence=[];
  if(source)evidence.push(source);
  if(assigned)evidence.push((ko?'당시 배정: ':'Assigned then: ')+assigned);
  if(actor)evidence.push((ko?'기록 주체: ':'Recorded actor: ')+actor);
  if(kind==='started'&&actor==='/root/controller')evidence.push(ko?'착수 Worker 식별 미확인':'Started Worker identity unverified');
  if(event.event_id)evidence.push('ID '+event.event_id);
  return evidence.join(' · ');
}
function completionAt(t) { return t.completion_sort_at || t.completed_at || t.mtime || ''; }
function updatedAt(t) { return t.updated_at || t.mtime || t.completed_at || ''; }

function runningSeconds(t, key) {
  const raw = t[key+'_seconds'];
  let base = raw == null ? null : +raw;
  const lc = t.lifecycle || {};
  const currentState = lc.current_state || t.file_state;
  const enteredAt = lc.current_state_at;
  const snapSegment = +(lc.current_segment_seconds || 0);
  const segmentKey = currentState === 'doing' ? 'active' : currentState === 'hold' ? 'wait' : null;
  if (enteredAt && segmentKey === key) {
    if (base == null) base = 0;
    const elapsedNow = Math.max(0, (Date.now() - new Date(enteredAt).getTime()) / 1000);
    base += Math.max(0, elapsedNow - snapSegment);
  }
  if (key === 'queue' && !lc.started_at && !lc.completed_at && lc.created_at) {
    base = Math.max(0, (Date.now() - new Date(lc.created_at).getTime()) / 1000);
  }
  if (key === 'lead' && !lc.completed_at && lc.created_at) {
    base = Math.max(0, (Date.now() - new Date(lc.created_at).getTime()) / 1000);
  }
  return base;
}

function renderAccess() {
  const a = currentProjectData()?.access || {}, el = $('#accessPill');
  if (!el) return;
  const st = a.status || 'unknown';
  const currentRestriction = Boolean(a.restriction_current);
  const historical = Boolean(a.cache_stale) && !currentRestriction;
  el.className = `access-pill ${currentRestriction ? 'restricted' : historical ? 'historical' : st}`;
  let label;
  if (currentRestriction) label = t('restrictedNow');
  else if (st === 'full') label = a.checked_at ? `${historical ? t('lastFullAccess') : t('fullAccess')} · ${ago(a.checked_at)}` : t('fullAccess');
  else if (st === 'restricted') label = a.checked_at ? `${t('lastRestricted')} · ${ago(a.checked_at)}` : t('lastRestricted');
  else label = a.checked_at ? `${t('accessLastChecked')} · ${ago(a.checked_at)}` : t('accessNotChecked');
  if (a.network === 'disabled') label += ` · ${t('networkOff')}`;
  el.textContent = label;
  el.title = `${currentRestriction ? t('enableFullAccess') : label}
${a.checked_at ? `${t('accessLastChecked')} ${ago(a.checked_at)}` : t('notChecked')} · ${t('freshDispatch')}`;
}
function accessBanner() {
  const a = currentProjectData()?.access || {};
  if (!a.restriction_current) return '';
  return `<div class="global-access danger"><div><strong>${esc(t('dispatchDisabled'))}</strong><span>${esc(t('enableFullAccess'))}</span></div><code>task-mecca preflight --require-full-access --json</code></div>`;
}
function diagnosticBanner() {
  const rows=currentProjectData()?.diagnostics||[];
  if(!rows.length)return '';
  return `<div class="global-access"><div><strong>Partial diagnostics</strong><span>${esc(rows.map(x=>`${x.component}: ${x.error}`).join(' · '))}</span></div></div>`;
}
function runtimeHookProviderGuide(hook,location='workload') {
  const provider=String(hook?.provider||'').toLowerCase();
  const guideId=`runtime-hook-guide-${location}-${provider}`;
  if(provider==='codex') {
    return `<div id="${guideId}" class="runtime-hook-provider-guide" data-runtime-hook-guide="codex" ${state.runtimeHookGuideProvider==='codex'?'':'hidden'}>
      <strong>${esc(t('runtimeHookTrustGuideTitle',{provider:'Codex'}))}</strong>
      <ol><li>${esc(t('runtimeHookCodexTrustStep1'))}</li><li>${esc(t('runtimeHookCodexTrustStep2'))}</li><li>${esc(t('runtimeHookTrustStepVerify'))}</li></ol>
      <a href="https://learn.chatgpt.com/docs/hooks#review-and-trust-hooks" target="_blank" rel="noopener noreferrer">${esc(t('runtimeHookOfficialDocs'))}</a>
    </div>`;
  }
  if(provider==='claude') {
    return `<div id="${guideId}" class="runtime-hook-provider-guide" data-runtime-hook-guide="claude" ${state.runtimeHookGuideProvider==='claude'?'':'hidden'}>
      <strong>${esc(t('runtimeHookTrustGuideTitle',{provider:'Claude Code'}))}</strong>
      <ol><li>${esc(t('runtimeHookClaudeTrustStep1'))}</li><li>${esc(t('runtimeHookClaudeTrustStep2'))}</li><li>${esc(t('runtimeHookTrustStepVerify'))}</li></ol>
      <a href="https://code.claude.com/docs/en/hooks#workspace-trust" target="_blank" rel="noopener noreferrer">${esc(t('runtimeHookOfficialDocs'))}</a>
    </div>`;
  }
  return '';
}
function runtimeHookOnboardingBanner() {
  if(!state.project || state.runtimeHookStatusLoading || !Array.isArray(state.runtimeHookStatus))return '';
  const hooks=state.runtimeHookStatus;
  if(!hooks.length)return '';
  const attention=hooks.filter(h=>Boolean(h.in_use)&&Boolean(h.needs_attention));
  const noneConfigured=hooks.every(h=>!Boolean(h.configured));
  if(!attention.length && !noneConfigured)return '';
  const targets=attention.length?attention:hooks;
  const providers=targets.map(h=>String(h.provider||'').toUpperCase()).filter(Boolean).join(' · ');
  const title=attention.length
    ? t('runtimeHookInUseTitle',{provider:providers})
    : t('runtimeHookOnboardingTitle');
  const body=attention.length
    ? t('runtimeHookInUseBody',{provider:providers})
    : t('runtimeHookOnboardingBody');
  const actions=targets.map(h=>`<button class="runtime-hook-onboarding-action" data-runtime-hook-action="enable" data-scope="device" data-provider="${esc(h.provider||'')}">${esc(t('runtimeHookApproveSetup'))}</button><button class="runtime-hook-onboarding-action secondary" data-runtime-hook-action="disable" data-scope="device" data-provider="${esc(h.provider||'')}">${esc(t('runtimeHookDisable'))}</button><button class="runtime-hook-onboarding-action secondary" data-runtime-hook-trust="${esc(h.provider||'')}" aria-expanded="${state.runtimeHookGuideProvider===h.provider}" aria-controls="runtime-hook-guide-onboarding-${esc(h.provider||'')}">${esc(t('runtimeHookTrustAction',{provider:String(h.provider||'').toUpperCase()}))}</button>`).join('');
  const guides=targets.map(h=>runtimeHookProviderGuide(h,'onboarding')).join('');
  return `<div class="global-access runtime-hook-onboarding">
    <div class="runtime-hook-onboarding-copy">
      <strong>${esc(title)}</strong>
      <span>${esc(body)}</span>
      <span class="runtime-hook-new-root">${esc(t('runtimeHookNewRootRequired'))}</span>
      ${guides}
    </div>
    <div class="runtime-hook-onboarding-actions">${actions}</div>
  </div>`;
}

async function loadRuntimeHookStatus(force=false) {
  if(!state.project)return;
  if(state.runtimeHookStatusLoading&&!force)return;
  state.runtimeHookStatusLoading=true;
  try{
    const params=new URLSearchParams();
    params.set('project',state.project);
    if(state.backlog)params.set('backlog',state.backlog);
    const r=await fetch('/api/runtime/hooks?'+params.toString(),{cache:'no-store'});
    if(!r.ok)throw new Error(`HTTP ${r.status}`);
    const body=await r.json();
    state.runtimeHookStatus=Array.isArray(body.hooks)?body.hooks:[];
  }catch(_){
    state.runtimeHookStatus=null;
  }finally{
    state.runtimeHookStatusLoading=false;
    render();
  }
}

Object.assign(I18N.ko,{currentUserAttention:'사용자 판단이 필요한 작업',userAttentionAction:'필요한 판단·조치',userAttentionFallback:'백로그를 열어 필요한 판단을 확인해 주세요.'});
Object.assign(I18N.en,{currentUserAttention:'Tasks awaiting your decision',userAttentionAction:'Decision or action needed',userAttentionFallback:'Open the backlog to review the decision needed.'});
// Current lists use canonical file state; delivery/history keep their raw events.
function currentNotificationTaskStates(payload) {
  const states={};
  for(const task of [...Object.values(payload?.all_items||{}),...(payload?.done_items||[])])if(task?.id&&task.file_state)states[task.id]=task.file_state;
  return Object.assign(states,payload?.current_task_states||{});
}
function currentTaskIsDone(project,id,backlog='') {
  if(!project||!id)return false;
  const sources=Object.values(state.commonUserAttention).filter(source=>source.project===project&&(!backlog||source.backlog===backlog));
  const known=sources.map(source=>source.taskStates?.[id]).filter(Boolean);
  // Conflicting folder identities are not proof of canonical completion.
  return known.length>0&&known.every(fileState=>fileState==='done');
}
function currentSessionWarnings() {
  return state.sessionWarnings.filter(item=>!currentTaskIsDone(item.project,item.task_id,item.backlog||''));
}
function currentUserAttention(payload) {
  const items=payload?.all_items||{}, seen=new Set(), rows=[];
  const taskStates=currentNotificationTaskStates(payload);
  for(const reason of payload?.attention||[]){
    if(reason.type!=='user_intervention'||reason.audience==='controller'||reason.resolved||reason.resolved_at||reason.history||reason.active===false||['resolved','closed','dismissed'].includes(reason.status||reason.state))continue;
    const task=items[reason.id];
    if(taskStates[reason.id]==='done')continue;
    if(!task||!task.id||seen.has(task.id)||!['doing','hold'].includes(task.file_state)||(task.location&&task.location!=='active')||String(task.state||'').startsWith('controller_'))continue;
    seen.add(task.id);
    rows.push({id:task.id,title:titleOf(task),message:reason.message||'',action:reason.resume_condition||task.fields?.재개조건||task.document?.summary?.follow_up||t('userAttentionFallback')});
  }
  return rows.sort((a,b)=>a.id.localeCompare(b.id,undefined,{numeric:true}));
}
function updateCurrentUserAttention(payload) {
  if(!Array.isArray(payload?.attention))return;
  const key=state.project+'|'+state.backlog, observed=Date.parse(payload.snapshot_at||'');
  if(state.userAttentionContext===key&&state.userAttentionObservedAt>0&&(!Number.isFinite(observed)||observed<state.userAttentionObservedAt))return;
  if(state.userAttentionContext!==key)state.userAttentionObservedAt=0;
  state.userAttentionContext=key;
  if(Number.isFinite(observed))state.userAttentionObservedAt=observed;
  state.userAttention=currentUserAttention(payload);
  const sourceBacklog=payload.backlog_selection?.selected||state.backlog||state.attentionScopes[state.project+'|']||'';
  if(sourceBacklog)storeCommonUserAttention({...payload,backlog_selection:{...payload.backlog_selection,selected:sourceBacklog}},state.project,state.backlog);
  renderUserAttention();
}
function clearCurrentUserAttention() {
  state.userAttention=[];state.userAttentionContext='';state.userAttentionObservedAt=0;
  renderUserAttention();
}
function userAttentionMarkup(rows) {
  const params=new URLSearchParams({project:state.project});
  if(state.backlog)params.set('backlog',state.backlog);
  return `<h2 id="userAttentionHeading">${esc(t('currentUserAttention'))}<span>${rows.length}</span></h2><ul>${rows.map(row=>`<li><a data-user-attention-task="${esc(row.id)}" href="/tasks/${encodeURIComponent(row.id)}?${esc(params.toString())}"><span class="user-attention-id">${esc(row.id)}</span><strong>${esc(row.title)}</strong></a><div class="user-attention-decision">${row.message?`<p>${esc(row.message)}</p>`:''}<p><b>${esc(t('userAttentionAction'))}</b> ${esc(row.action)}</p></div></li>`).join('')}</ul>`;
}
Object.assign(I18N.ko,{commonAttention:'현재 알림',commonUserCount:'사용자 판단 {count}건',commonSessionCount:'세션 경고 {count}건',commonSessionHeading:'현재 세션 경고',commonSessionLink:'관련 세션 보기',commonTaskLink:'관련 작업 보기'});
Object.assign(I18N.en,{commonAttention:'Current notifications',commonUserCount:'User decisions: {count}',commonSessionCount:'Session warnings: {count}',commonSessionHeading:'Current session warnings',commonSessionLink:'View related session',commonTaskLink:'View related task'});
Object.assign(I18N.ko,{operationHoldExplanation:'사용자 판단 또는 외부 조치를 기다리는 보류입니다.',operationHoldAction:'작업의 재개조건을 확인하세요.',operationHoldHistory:'보류 관련 관측 이력',operationHistoryHeading:'과거 관측 이력',operationDiagnosticHeading:'판단 근거 부족 · 진단',operationObservationUnknown:'당시 실행 상태는 미확인입니다. 이 분류는 실행 종료를 뜻하지 않습니다.',operationHistoryCount:'과거 관측 {count}건',operationDiagnosticCount:'진단 {count}건',operationAttempt:'실행 · 배정'});
Object.assign(I18N.en,{operationHoldExplanation:'On hold for a user decision or external action.',operationHoldAction:'Check the task’s resume condition.',operationHoldHistory:'Hold observation history',operationHistoryHeading:'Past observation history',operationDiagnosticHeading:'Insufficient evidence · diagnostics',operationObservationUnknown:'Runtime state at the time remains unverified. This category does not confirm execution termination.',operationHistoryCount:'Past observations: {count}',operationDiagnosticCount:'Diagnostics: {count}',operationAttempt:'Attempt · assignment'});
function storeCommonUserAttention(payload,project,backlog) {
  if(!project||!Array.isArray(payload?.attention))return;
  const requestedBacklog=backlog||'';
  backlog=payload.backlog_selection?.selected||requestedBacklog;
  const key=project+'|'+backlog,observed=Date.parse(payload.snapshot_at||''),prior=state.commonUserAttention[key];
    if(prior?.observed>0&&(!Number.isFinite(observed)||observed<prior.observed))return;
  const nextRows=currentUserAttention(payload);
  if(prior&&observed===prior.observed&&!prior.rows.length&&nextRows.length)return;
  if(payload.backlog_selection?.selected){
    const context=project+'|'+requestedBacklog,changed=state.attentionScopes[context]!==backlog;
    const priorScopeTime=state.attentionScopeObserved[context]||0;
    if(!priorScopeTime||(Number.isFinite(observed)&&(observed>priorScopeTime||(!changed&&observed===priorScopeTime)))){
      if(changed&&priorScopeTime)invalidateProjectPages(project,payload._listSnapshot?listContextKey():null);
      state.attentionScopes[context]=backlog;
      if(Number.isFinite(observed))state.attentionScopeObserved[context]=observed;
      if(changed&&project===state.project&&requestedBacklog===state.backlog)ensureAttentionStream();
    }
  }
  const signature=String(payload.content_revision||'')+'|'+attentionPayloadRevision(payload);
  const previousSignature=listSourceSignatures.get(key);
  if(previousSignature!==undefined&&previousSignature!==signature&&!payload._listSnapshot)invalidateProjectPages(project);
  listSourceSignatures.set(key,signature);
  state.commonUserRevision[key]=(state.commonUserRevision[key]||0)+1;
  state.commonUserAttention[key]={project,backlog:backlog||payload.backlog_selection?.selected||'',observed:Number.isFinite(observed)?observed:0,rows:nextRows,taskStates:currentNotificationTaskStates(payload)};
  renderUserAttention();

  if(document.querySelector('[data-view="issues"]')&&project===state.project&&(requestedBacklog===state.backlog||backlog===state.backlog)){const selectedContext=state.backlog;queueMicrotask(()=>{if(project===state.project&&selectedContext===state.backlog)refreshDiagnostics(project,selectedContext,backlog+'|'+String(payload.content_revision||''));});}
}
function commonAttentionUsers() {
 const rows=[],seen=new Set();
 for(const source of Object.values(state.commonUserAttention)){
    for(const row of source.rows){const key=source.project+'|'+source.backlog+'|'+row.id;if(seen.has(key)||currentTaskIsDone(source.project,row.id,source.backlog))continue;seen.add(key);rows.push({...row,project:source.project,backlog:source.backlog});}
 }
 for(const item of state.operationPayload.user_holds||[]){
    if(currentTaskIsDone(item.project,item.task_id,item.backlog||''))continue;
  let row=rows.find(row=>row.project===item.project&&row.id===item.task_id);
  if(!row){row={id:item.task_id,project:item.project,title:item.task_id,message:item.hold_reason||t('operationHoldExplanation'),action:item.resume_condition||t('operationHoldAction'),histories:[]};rows.push(row);}
  row.histories||=[];row.histories.push(item);
 }
 return rows;
}
// Presentation only: keep the complete source array; bound the rendered groups
// and raw rows independently. Missing attempt IDs are never counted as executions.
const operationHistoryViews=new Map(),operationHistoryCache=new WeakMap();
const OPERATION_GROUP_PAGE=10,OPERATION_RAW_PAGE=20;
function operationHistoryProjection(items) {
 let cached=operationHistoryCache.get(items);if(cached)return cached;
 const byKey=new Map(),attempts=new Set(),projects=new Set();let unidentified=0,first=Infinity,last=-Infinity;
 for(let index=0;index<items.length;index++){
  const item=items[index],project=String(item.project||''),kind=String(item.kind||'runtime_unknown');
  const detected=Date.parse(item.detected_at),day=Number.isFinite(detected)?new Date(detected).toISOString().slice(0,10):'';
  const key=JSON.stringify([project,kind,day]);let group=byKey.get(key);
  if(!group){group={key,project,kind,day,indexes:[],attempts:new Set(),unidentified:0,first:Infinity,last:-Infinity};byKey.set(key,group);}
  group.indexes.push(index);projects.add(project);
  if(item.attempt_id){const attempt=JSON.stringify([project,item.attempt_id]);group.attempts.add(attempt);attempts.add(attempt);}else{group.unidentified++;unidentified++;}
  for(const value of [item.detected_at,item.last_observed_at,item.recovered_at,item.ended_at]){const at=Date.parse(value);if(Number.isFinite(at)){group.first=Math.min(group.first,at);group.last=Math.max(group.last,at);first=Math.min(first,at);last=Math.max(last,at);}}
 }
 cached={groups:[...byKey.values()].sort((a,b)=>(b.day.localeCompare(a.day)||a.project.localeCompare(b.project)||a.kind.localeCompare(b.kind))),projects:[...projects].sort(),rawCount:items.length,attemptCount:attempts.size,unidentified,first,last};
 operationHistoryCache.set(items,cached);return cached;
}
function operationHistoryView(key){if(!operationHistoryViews.has(key))operationHistoryViews.set(key,{open:false,project:'*',page:1,selected:'',rawPage:1});return operationHistoryViews.get(key);}
function operationHistoryWords(){return state.language==='ko'?{
 groups:'그룹',raw:'원시 사건',attempts:'식별 가능한 서로 다른 실행',unidentified:'실행 ID 없는 사건',all:'모든 프로젝트',project:'프로젝트 경로 검색',unknown:'시각 미확인',source:'출처: Web 감시 journal의 읽기 전용 관측',window:'관측 시각 범위 (현지 시간)',note:'누적 과거 관측이며 현재 조치 건수가 아닙니다. 감시 공백은 감시 지연을 뜻하며, 서버·워커 중단이나 활동 시간은 이 기록만으로 알 수 없습니다.',utc:'최초 발견 UTC 일자별 · 프로젝트·유형별 묶음',view:'원시 기록 보기',previous:'이전',next:'다음',page:'페이지',go:'이동',empty:'선택한 프로젝트의 관측 기록이 없습니다.',snapshot:'조회 시점',rawDetail:'원시 사건 전체 필드',range:'표시',apply:'조회'
 }:{groups:'groups',raw:'raw events',attempts:'distinct identified executions',unidentified:'events without execution ID',all:'All projects',project:'Search project paths',unknown:'Time unverified',source:'Source: read-only observations from the Web monitoring journal',window:'Observation time range (local time)',note:'Accumulated past observations, separate from current actions. A monitoring gap indicates delayed observation; these records alone cannot establish server or worker interruption or active time.',utc:'Grouped by first-detected UTC day, project and type',view:'View raw records',previous:'Previous',next:'Next',page:'Page',go:'Go',empty:'No observations for the selected project.',snapshot:'Snapshot',rawDetail:'All raw event fields',range:'Showing',apply:'Apply filter'};}
function operationHistoryKind(kind){return kind==='normal_exit'?(state.language==='ko'?'정상 종료 관측':'Normal exit observation'):operationText(kind==='monitor_gap'?'gap':kind);}
function operationHistoryTime(at){return Number.isFinite(at)?operationTime(new Date(at).toISOString()):operationHistoryWords().unknown;}
function operationObservationCount(count,label){if(state.language!=='ko'&&count===1)label=({groups:'group','raw events':'raw event','distinct identified executions':'distinct identified execution','events without execution ID':'event without execution ID'})[label]||label;return `${count} ${label}`;}
function operationHistoryCounts(groups,w){const attempts=new Set();let raw=0,unidentified=0;for(const group of groups){raw+=group.indexes.length;unidentified+=group.unidentified;for(const id of group.attempts)attempts.add(id);}return `${operationObservationCount(groups.length,w.groups)} · ${operationObservationCount(raw,w.raw)} · ${operationObservationCount(attempts.size,w.attempts)}${unidentified?` · ${operationObservationCount(unidentified,w.unidentified)}`:''}`;}
function operationHistoryPager(key,kind,page,total,w){
 if(total<=1)return '';
 const prefix=`operation-${encodeURIComponent(key)}-${kind}`;
 return `<nav class="operation-history-pager" aria-label="${esc(kind==='raw'?w.raw:w.groups)}"><button type="button" data-observation-key="${esc(key)}" data-observation-page="${kind}" data-page="${page-1}" data-observation-focus="${prefix}-previous"${page===1?' disabled':''}>${esc(w.previous)}</button><span role="status">${esc(w.page)} ${page} / ${total}</span><button type="button" data-observation-key="${esc(key)}" data-observation-page="${kind}" data-page="${page+1}" data-observation-focus="${prefix}-next"${page===total?' disabled':''}>${esc(w.next)}</button><form data-observation-jump="${kind}" data-observation-key="${esc(key)}"><label for="${prefix}-jump">${esc(w.page)}</label><input id="${prefix}-jump" name="page" type="number" min="1" max="${total}" value="${page}" required inputmode="numeric" data-observation-focus="${prefix}-jump"><button type="submit" data-observation-focus="${prefix}-go">${esc(w.go)}</button></form></nav>`;
}
function operationObservationDetails(items,label,key='history') {
 if(!items.length)return '';
 const projection=operationHistoryProjection(items),view=operationHistoryView(key),w=operationHistoryWords();
 const groups=projection.groups.filter(group=>view.project==='*'||group.project.toLocaleLowerCase().includes(view.project.toLocaleLowerCase()));
 const pages=Math.max(1,Math.ceil(groups.length/OPERATION_GROUP_PAGE));view.page=Math.max(1,Math.min(pages,view.page));
 const summary=`<summary data-observation-focus="operation-${esc(key)}-summary">${esc(label)} · ${esc(operationHistoryCounts(groups,w))}</summary>`;
 if(!view.open)return `<details class="operation-observation-details" data-observation-section="${esc(key)}">${summary}</details>`;
 const scopedFirst=groups.reduce((v,g)=>Math.min(v,g.first),Infinity),scopedLast=groups.reduce((v,g)=>Math.max(v,g.last),-Infinity);
 const selected=groups.find(group=>group.key===view.selected);let raw='';
 if(selected){const count=selected.indexes.length,total=Math.ceil(count/OPERATION_RAW_PAGE);view.rawPage=Math.max(1,Math.min(total,view.rawPage));const offset=(view.rawPage-1)*OPERATION_RAW_PAGE;
  raw=`<section class="operation-history-raw" aria-label="${esc(w.raw)}"><h3 tabindex="-1" data-observation-focus="operation-${esc(key)}-records">${esc(operationHistoryKind(selected.kind))} · ${esc(selected.project)} · ${esc(selected.day||w.unknown)}</h3><p role="status">${esc(w.range)} ${offset+1}–${Math.min(count,offset+OPERATION_RAW_PAGE)} / ${count} ${esc(w.raw)}</p>${operationHistoryPager(key,'raw',view.rawPage,total,w)}<ul>${selected.indexes.slice(offset,offset+OPERATION_RAW_PAGE).map(index=>operationObservationRow(items[index],w)).join('')}</ul></section>`;
 }
 const offset=(view.page-1)*OPERATION_GROUP_PAGE;
 return `<details class="operation-observation-details" data-observation-section="${esc(key)}" open>${summary}<p class="operation-history-note">${esc(key==='diagnostics'?(state.language==='ko'?'실행 상태를 판단할 근거가 부족한 기록입니다. 현재 진단을 누락하거나 종료로 해석하지 않습니다.':'Records with insufficient evidence to establish runtime state. These diagnostics remain visible and do not imply termination.'):key.startsWith('hold-')?(state.language==='ko'?'보류와 관련된 관측입니다. 작업의 보류 사유와 재개조건을 함께 확인하세요.':'Observations associated with this hold. Check the task’s hold reason and resume condition.'):w.note)}</p><p class="operation-history-source">${esc(w.source)} · ${esc(w.utc)}<br>${esc(w.window)}: ${esc(operationHistoryTime(scopedFirst))} – ${esc(operationHistoryTime(scopedLast))}${state.operationPayload.snapshot_at?`<br>${esc(w.snapshot)}: ${esc(operationTime(state.operationPayload.snapshot_at))}`:''}</p><label class="operation-history-scope">${esc(w.project)} <input type="search" list="operation-${encodeURIComponent(key)}-projects" value="${esc(view.project==='*'?'':view.project)}" placeholder="${esc(w.all)}" data-observation-project="${esc(key)}" data-observation-focus="operation-${esc(key)}-project"><datalist id="operation-${encodeURIComponent(key)}-projects">${projection.projects.filter(project=>view.project==='*'||project.toLocaleLowerCase().includes(view.project.toLocaleLowerCase())).slice(0,20).map(project=>`<option value="${esc(project)}"></option>`).join('')}</datalist></label><button type="button" data-observation-project-apply="${esc(key)}">${esc(w.apply)}</button>${operationHistoryPager(key,'groups',view.page,pages,w)}${groups.length?`<ul class="operation-history-groups">${groups.slice(offset,offset+OPERATION_GROUP_PAGE).map(group=>`<li><strong>${esc(operationHistoryKind(group.kind))} · ${esc(group.day||w.unknown)}</strong><p>${esc(group.project||'—')}</p><p>${esc(operationObservationCount(group.indexes.length,w.raw))} · ${esc(operationObservationCount(group.attempts.size,w.attempts))}${group.unidentified?` · ${esc(operationObservationCount(group.unidentified,w.unidentified))}`:''}</p><p>${esc(operationHistoryTime(group.first))} – ${esc(operationHistoryTime(group.last))}</p><button type="button" data-observation-key="${esc(key)}" data-observation-select="${esc(group.key)}" aria-pressed="${view.selected===group.key}">${esc(w.view)}</button></li>`).join('')}</ul>`:`<p role="status">${esc(w.empty)}</p>`}${raw}</details>`;
}
function bindOperationHistory(el){
 const refresh=(focus)=>{renderUserAttention();if(focus){let node=Array.from(el.querySelectorAll?.('[data-observation-focus]')||[]).find(node=>node.dataset.observationFocus===focus);if(node?.disabled)node=node.closest('nav')?.querySelector('button:not(:disabled)');node?.focus({preventScroll:true});}};
 for(const section of el.querySelectorAll?.('[data-observation-section]')||[])section.addEventListener('toggle',()=>{const view=operationHistoryView(section.dataset.observationSection);if(view.open===section.open)return;view.open=section.open;refresh(`operation-${section.dataset.observationSection}-summary`);});
 for(const input of el.querySelectorAll?.('[data-observation-project]')||[]){const apply=()=>{const view=operationHistoryView(input.dataset.observationProject);view.project=input.value||'*';view.page=1;view.selected='';view.rawPage=1;refresh(input.dataset.observationFocus);};input.addEventListener('keydown',event=>{if(event.key==='Enter'){event.preventDefault();apply();}});Array.from(el.querySelectorAll?.('[data-observation-project-apply]')||[]).find(button=>button.dataset.observationProjectApply===input.dataset.observationProject)?.addEventListener('click',apply);}
 for(const button of el.querySelectorAll?.('[data-observation-page]')||[])button.addEventListener('click',()=>{const view=operationHistoryView(button.dataset.observationKey);view[button.dataset.observationPage==='raw'?'rawPage':'page']=Number(button.dataset.page);refresh(button.dataset.observationFocus);});
 for(const form of el.querySelectorAll?.('[data-observation-jump]')||[])form.addEventListener('submit',event=>{event.preventDefault();if(!form.reportValidity())return;const view=operationHistoryView(form.dataset.observationKey);view[form.dataset.observationJump==='raw'?'rawPage':'page']=Number(form.elements.page.value);refresh(form.elements.page.dataset.observationFocus);});
 for(const button of el.querySelectorAll?.('[data-observation-select]')||[])button.addEventListener('click',()=>{const key=button.dataset.observationKey,view=operationHistoryView(key);view.selected=button.dataset.observationSelect;view.rawPage=1;refresh(`operation-${key}-records`);});
}

function operationObservationRow(item,w){return `<li><strong>${esc(item.task_id||item.agent_path||item.attempt_id||item.project)}</strong><p>${esc(operationEvidence(item.evidence||''))}</p><dl><div><dt>${esc(operationText('project'))}</dt><dd>${esc(item.project||'')}</dd></div><div><dt>${esc(operationText('seen'))}</dt><dd>${esc(operationTime(item.last_observed_at))}</dd></div><div><dt>${esc(operationText('detected'))}</dt><dd>${esc(operationTime(item.detected_at))}</dd></div><div><dt>${esc(t('operationAttempt'))}</dt><dd>${esc(item.attempt_id||'—')} · ${esc(item.assignment_id||'—')}</dd></div>${item.provider||item.session_id?`<div><dt>${esc(t('signalSource'))}</dt><dd>${esc(item.provider||'')} · ${esc(item.session_id||'')}</dd></div>`:''}${item.ended_at?`<div><dt>${esc(operationText('ended'))}</dt><dd>${esc(operationTime(item.ended_at))}</dd></div>`:''}${item.recovered_at?`<div><dt>${esc(operationText('reconciliationAt'))}</dt><dd>${esc(operationTime(item.recovered_at))}</dd></div>`:''}</dl>${item.policy_resolution||item.resolution?`<p>${esc((item.policy_resolution||item.resolution).event_id||'')} · ${esc((item.policy_resolution||item.resolution).boundary_at||(item.policy_resolution||item.resolution).completed_at||'')} · ${esc((item.policy_resolution||item.resolution).task_path||'')}</p>`:''}<p>${esc(item.recovery_evidence||item.policy_resolution?.reason||item.resolution?.reason||(item.kind==='normal_exit'&&item.quality==='confirmed'?operationEvidence(item.evidence||''):t('operationObservationUnknown')))}</p><details class="operation-raw-fields"><summary>${esc(w.rawDetail)}</summary><pre>${esc(JSON.stringify(item,null,2))}</pre></details></li>`;}

function commonAttentionMarkup(users,warnings,expanded=false) {
 const userRows=users.map(row=>{
  const params=new URLSearchParams({project:row.project});if(row.backlog)params.set('backlog',row.backlog);
  return `<li><a data-user-attention-task="${esc(row.id)}" href="/tasks/${encodeURIComponent(row.id)}?${esc(params.toString())}"><span class="user-attention-id">${esc(row.id)}</span><strong>${esc(row.title)}</strong></a><div class="user-attention-decision"><p class="common-attention-project">${esc(row.project)}</p>${row.message?`<p>${esc(row.message)}</p>`:''}<p><b>${esc(t('userAttentionAction'))}</b> ${esc(row.action)}</p>${operationObservationDetails(row.histories||[],t('operationHoldHistory'),'hold-'+row.project+'-'+row.id)}</div></li>`;
 }).join('');
 const sessionRows=warnings.map(item=>{
  const params=new URLSearchParams({project:item.project||''});
  const taskLink=item.task_id?`<a href="/tasks/${encodeURIComponent(item.task_id)}?${esc(params.toString())}">${esc(t('commonTaskLink'))} · ${esc(item.task_id)}</a>`:'';
  params.set('view','workload');
  return `<li><div><strong>${esc(operationText(item.kind==='monitor_gap'?'gap':item.kind))}</strong><span class="badge ${item.severity==='error'?'danger':'warn'}">${esc(operationText(item.severity||'warning'))}</span><p>${esc(item.task_id||item.agent_path||item.attempt_id||item.project)}</p></div><div class="user-attention-decision"><p class="common-attention-project">${esc(item.project||'')}</p><p>${esc(operationEvidence(item.evidence||''))}</p>${item.agent_path?`<p>${esc(item.agent_path)}</p>`:''}${item.attempt_id?`<p>${esc(item.attempt_id)}</p>`:''}<p><b>${esc(operationText('action'))}</b> ${esc(operationAction(item)||'')}</p><div class="common-attention-links">${taskLink}<a href="/?${esc(params.toString())}${item.attempt_id?'#runtime-attempt-'+encodeURIComponent(item.attempt_id):''}">${esc(t('commonSessionLink'))}</a></div></div></li>`;
 }).join('');
 return `<details class="common-attention"${state.commonAttentionOpen||expanded?' open':''}><summary><strong>${esc(t(!users.length&&!warnings.length&&!(state.operationPayload.diagnostics||[]).length?'operationHistoryHeading':'commonAttention'))}</strong><span>${esc(t('commonUserCount',{count:users.length}))}</span><span>${esc(t('commonSessionCount',{count:warnings.length}))}</span>${state.operationPayload.diagnostics?.length?`<span>${esc(t('operationDiagnosticCount',{count:state.operationPayload.diagnostics.length}))}</span>`:''}</summary><div class="common-attention-body"><a class="common-center-link" href="/?view=notifications" data-notification-center>${esc(t('notificationCenter'))} · ${esc(t('notificationCurrent'))}</a>${users.length?`<h2>${esc(t('currentUserAttention'))}</h2><ul>${userRows}</ul>`:''}${warnings.length?`<h2>${esc(t('commonSessionHeading'))}</h2><ul>${sessionRows}</ul>`:''}${operationObservationDetails(state.operationPayload.observation_history||[],t('operationHistoryHeading'))}${operationObservationDetails(state.operationPayload.diagnostics||[],t('operationDiagnosticHeading'),'diagnostics')}</div></details>`;
}
function renderUserAttention() {
  const users=commonAttentionUsers(),warnings=currentSessionWarnings();
 // SSE/attention summaries may change without a full nav render. Update the
 // existing tile in place to preserve hover, focus and compact sidebar state.
 syncSessionAttentionSeverity(users);
 const el=$('#userAttention');if(!el)return;
 el.hidden=!users.length&&!warnings.length&&!(state.operationPayload.observation_history||[]).length&&!(state.operationPayload.diagnostics||[]).length;
 if(el.hidden){el.innerHTML='';state.commonAttentionOpen=false;return;}
 const markup=commonAttentionMarkup(users,warnings);
 if(el.innerHTML===markup)return;
 el.innerHTML=markup;
 el.querySelector?.('details')?.addEventListener('toggle',event=>{state.commonAttentionOpen=event.target.open;});
 bindOperationHistory(el);
}

function isIOSDevice() {
  return /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform==='MacIntel' && navigator.maxTouchPoints>1);
}
function isStandaloneWebApp() {
  return window.matchMedia?.('(display-mode: standalone)').matches || navigator.standalone===true;
}
function notificationCapability() {
  if(!window.isSecureContext) return {mode:'insecure',canRequest:false};
  if(isIOSDevice()&&!isStandaloneWebApp()) return {mode:'ios-home',canRequest:false};
  if(typeof Notification==='undefined') return {mode:'unsupported',canRequest:false};
  return {mode:'supported',canRequest:true,permission:Notification.permission};
}
let notificationWorkerPromise=null;
async function notificationWorker() {
  if(!('serviceWorker' in navigator)||!window.isSecureContext)return null;
  // Registration and ready may involve disk/worker startup on mobile.
  // Share one promise instead of repeating it for every event and toggle.
  if(!notificationWorkerPromise){
    notificationWorkerPromise=(async()=>{
      await navigator.serviceWorker.register('/sw.js',{scope:'/'});
      return navigator.serviceWorker.ready;
    })().catch(()=>{notificationWorkerPromise=null;return null});
  }
  return notificationWorkerPromise;
}

// Background Push is opt-in and distinct from the open-page Notification API.
let webPushHeartbeatAt=0;
let webPushFeedback='';
function pushSupport(){
 const capability=notificationCapability();
 if(capability.mode!=='supported')return capability.mode;
 if(!('serviceWorker' in navigator)||!('PushManager' in window))return 'no-push';
 return 'supported';
}
function pushKeyBytes(key){
 const raw=atob(key.replace(/-/g,'+').replace(/_/g,'/').padEnd(Math.ceil(key.length/4)*4,'='));
 return Uint8Array.from(raw,character=>character.charCodeAt(0));
}
function pushSubscriptionJSON(subscription){
 const json=subscription.toJSON();
 return {endpoint:json.endpoint,p256dh:json.keys?.p256dh||'',auth:json.keys?.auth||'',client:notificationBrowserClient()};
}
function currentPushKinds(project){
 const kinds={};
 for(const kind of notificationKinds){
  kinds[kind]=webNotificationEnabled(project,kind,kind);
 }
 return kinds;
}
async function pushRequest(project,body){
 const response=await fetch('/api/notifications/push?project='+encodeURIComponent(project),{
  method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
  body:JSON.stringify(body),cache:'no-store'
 });
 const data=await response.json().catch(()=>({}));
 if(!response.ok)throw Error(data.error||'Push HTTP '+response.status);
 return data;
}
function pushProjects(){
 return [...new Set([state.project,...(state.projectNotificationSettings||[]).map(row=>row.path)].filter(Boolean))];
}
let cachedPushSubscriptionPromise=null;
async function activePushSubscription(){
 if(!cachedPushSubscriptionPromise){
  cachedPushSubscriptionPromise=(async()=>{
   const worker=await notificationWorker();
   return worker?.pushManager?.getSubscription()||null;
  })().catch(error=>{cachedPushSubscriptionPromise=null;throw error});
 }
 return cachedPushSubscriptionPromise;
}
async function enableBackgroundPush(){
 if(pushSupport()!=='supported')throw Error(state.language==='ko'?'이 브라우저에서는 백그라운드 알림을 사용할 수 없습니다. HTTPS 및 iOS 홈 화면 앱 조건을 확인하세요.':'Background Push is unavailable. Check HTTPS and iOS installed app requirements.');
 // Safari/iOS requires this request to originate from a direct user gesture.
 const permission=Notification.permission==='granted'?'granted':await Notification.requestPermission();
 if(permission!=='granted')throw Error(state.language==='ko'?'브라우저 알림 권한이 허용되지 않았습니다.':'Notification permission was not granted.');
 const worker=await notificationWorker();
 if(!worker?.pushManager)throw Error('PushManager unavailable');
 const project=state.project||pushProjects()[0];
 if(!project)throw Error('Select a project before enabling Push');
 const response=await fetch('/api/notifications/push?project='+encodeURIComponent(project),{cache:'no-store'});
 if(!response.ok)throw Error('Unable to obtain VAPID public key');
 const config=await response.json();
 let subscription=await worker.pushManager.getSubscription();
 const serverKey=pushKeyBytes(config.public_key);
 if(subscription?.options?.applicationServerKey){
  const current=new Uint8Array(subscription.options.applicationServerKey);
  if(current.length!==serverKey.length||current.some((v,i)=>v!==serverKey[i])){
   await subscription.unsubscribe();subscription=null;
  }
 }
 if(!subscription)subscription=await worker.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:serverKey});
 cachedPushSubscriptionPromise=Promise.resolve(subscription);
 const details=pushSubscriptionJSON(subscription);
 for(const path of pushProjects()){
  await pushRequest(path,{action:'subscribe',...details,enabled:webNotificationSettings().enabled!==false&&webNotificationSettings().projects?.[path]?.enabled!==false,kinds:currentPushKinds(path)});
 }
 localStorage.setItem('task-mecca-push-enabled-v1','1');
 webPushFeedback=state.language==='ko'?'백그라운드 Push 구독이 연결됐습니다. 테스트 전송으로 확인하세요.':'Background Push subscription is registered. Run a test to verify delivery.';
}
async function syncBackgroundPush(force=false,strict=false,projects=null){
 if(pushSupport()!=='supported'||Notification.permission!=='granted'||localStorage.getItem('task-mecca-push-enabled-v1')!=='1')return;
 if(!force&&Date.now()-webPushHeartbeatAt<30000)return;
 webPushHeartbeatAt=Date.now();
 const sub=await activePushSubscription();
 if(!sub)return;
 const details=pushSubscriptionJSON(sub),projectsToSync=projects||pushProjects();
 // Parallel independent project writes; never serialize round trips on a click.
 const results=await Promise.allSettled(projectsToSync.map(project=>pushRequest(project,{
  action:'subscribe',...details,
  enabled:webNotificationSettings().enabled!==false&&webNotificationSettings().projects?.[project]?.enabled!==false,
  kinds:currentPushKinds(project)
 })));
 const failures=results.flatMap((result,index)=>result.status==='rejected'?[projectsToSync[index]+': '+(result.reason?.message||result.reason)]:[]);
 if(strict&&failures.length)throw Error(failures.join('\n'));
}
async function disableBackgroundPush(){
 const worker=await notificationWorker(),sub=await worker?.pushManager?.getSubscription();
 if(sub){
  for(const project of pushProjects()){
   await pushRequest(project,{action:'unsubscribe',endpoint:sub.endpoint});
  }
  await sub.unsubscribe();
 }
 cachedPushSubscriptionPromise=null;
 localStorage.removeItem('task-mecca-push-enabled-v1');
 webPushFeedback=state.language==='ko'?'백그라운드 Push 구독을 해제했습니다.':'Background Push subscription removed.';
}
async function testBackgroundPush(){
 const worker=await notificationWorker(),sub=await worker?.pushManager?.getSubscription();
 if(!sub||!state.project)throw Error('Enable Push for a selected project first');
 const response=await pushRequest(state.project,{action:'test',endpoint:sub.endpoint});
 if(!response.accepted)throw Error('Push service did not accept the test');
 webPushFeedback=state.language==='ko'?'Push 서비스가 테스트 요청을 접수했습니다. OS 알림 표시를 확인하세요.':'Push service accepted the test. Verify OS notification display.';
}
function pushStatusMarkup(){
 const mode=pushSupport(),connected=localStorage.getItem('task-mecca-push-enabled-v1')==='1';
 const reason=mode==='supported'
  ?(connected?'브라우저에 백그라운드 Push가 연결되어 있습니다.':'현재 페이지 알림과 별개로 탭이 닫혀도 받을 Push를 설정할 수 있습니다.')
  :mode==='ios-home'?'iPhone/iPad에서는 홈 화면에 추가한 웹앱에서만 Push를 사용할 수 있습니다.'
  :mode==='insecure'?'Push는 HTTPS 보안 접속에서만 사용할 수 있습니다.'
  :'이 브라우저에서는 Push API가 지원되지 않습니다.';
 const buttons=mode==='supported'
  ?'<div class="telegram-actions"><button type="button" class="action-btn" id="pushEnable">'+(connected?'재연결':'백그라운드 알림 켜기')+'</button>'+
    (connected?'<button type="button" class="secondary-btn" id="pushTest">테스트</button><button type="button" class="secondary-btn" id="pushDisable">해제</button>':'')+'</div>'
  :'';
 return '<div class="mini-panel push-settings"><strong>Web Push · 백그라운드 알림</strong><p class="muted">'+esc(state.language==='ko'?reason:
   mode==='supported'?(connected?'Push subscription is enabled.':'Enable background notifications even when the tab is closed.'):'Push requires HTTPS and a supported browser; iOS needs a Home Screen web app.')+
   '</p>'+buttons+(webPushFeedback?'<p role="status">'+esc(webPushFeedback)+'</p>':'')+
   '<p class="muted">'+esc(state.language==='ko'?'알림 권한, 운영체제 설정과 인터넷 연결이 필요합니다. 서버의 전송 성공은 기기 표시·읽음 보장이 아닙니다.':'Requires permission, OS settings and connectivity. Server acceptance does not confirm device display.')+'</p></div>';
}

function saveNotificationSettings() {
  localStorage.setItem('task-mecca-notifications',JSON.stringify(state.notificationSettings));
}
function notificationSeenSet() {
  try { const raw=JSON.parse(localStorage.getItem('task-mecca-notification-seen')||'[]'); return new Set(Array.isArray(raw)?raw:[]); } catch(_) { return new Set(); }
}
function rememberNotification(key) {
  const seen=[...notificationSeenSet()];
  if(!seen.includes(key))seen.push(key);
  localStorage.setItem('task-mecca-notification-seen',JSON.stringify(seen.slice(-250)));
}
function notificationBrowserClient(){
 const agent=navigator.userAgent||'';
 if(/SamsungBrowser/i.test(agent))return 'samsung';
 if(/Edg\//i.test(agent))return 'edge';
 if(/Firefox|FxiOS/i.test(agent))return 'firefox';
 if(/Chrome|CriOS/i.test(agent))return 'chrome';
 if(/Safari/i.test(agent))return 'safari';
 return 'other';
}
async function webNotificationDelivery(project,action,eventID='',token=''){
 const response=await fetch('/api/notifications/web?project='+encodeURIComponent(project),{
  method:'POST',
  headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
  body:JSON.stringify({action,event_id:eventID,token,client:notificationBrowserClient()})
 });
 if(!response.ok)throw Error('Web notification coordination unavailable (HTTP '+response.status+')');
 return response.json();
}
async function sendBrowserNotification(kind,task,reason,key,eventKind=kind,eventID='',deliveryProject=state.project,sourceBacklog='',sourceValidity=null) {
  // Legacy snapshot-delta alerts have no canonical event ID and cannot be
  // deduplicated across devices. The server journal is the sole push source.
  if(notificationSeenSet().has(key)||browserNotificationsPending.has(key))return;
  if(!eventID)return; // do not push noncanonical, per-browser snapshot deltas
  if(!webNotificationEnabled(deliveryProject,eventKind,kind)){
    rememberNotification(key);
    return;
  }
  const capability=notificationCapability();
  if(capability.mode!=='supported'||Notification.permission!=='granted')return;
  const projectName=(deliveryProject||'').split(/[\\/]/).pop()||'Task Mecca';
  const title=kind==='completed'
    ? `${projectName} · ${task.id} 완료`
    : `${projectName} · ${task.id} · ${reason?.title||t(kind==='stalled'?'notifyStalled':'notifyIntervention')}`;
  const body=kind==='completed'
    ? (titleOf(task)||task.id)
    : [titleOf(task),reason?.message,reason?.resume_condition].filter(Boolean).join(' · ');
  const tag=`task-mecca:${deliveryProject}:${sourceBacklog}:${task.id}:${kind}`;
  const targetParams=new URLSearchParams({project:deliveryProject||''});if(sourceBacklog)targetParams.set('backlog',sourceBacklog);
  const target=`/tasks/${encodeURIComponent(task.id)}?${targetParams}`;
  browserNotificationsPending.add(key);
  let lease="",displayRequested=false;
  try {
    const registration=await notificationWorker();
    if(!webNotificationEnabled(deliveryProject,eventKind,kind)){rememberNotification(key);return;}
    if(notificationCapability().mode!=='supported'||Notification.permission!=='granted')return;
    const latest=sourceValidity&&state.notificationSnapshots?.[sourceValidity.sourceKey];
    if(latest){
      const current=latest.tasks?.[task.id];
      if((sourceValidity.reasonType&&current?.reason_type!==sourceValidity.reasonType)||(eventKind==='completed'&&current&&current.file_state!=='done')){rememberNotification(key);return;}
    }
    // Claim must be shared by every tab and device. It is obtained immediately
    // before display, after permissions and obsolete-reason checks.
    const claim=await webNotificationDelivery(deliveryProject,'claim',eventID);
    if(!claim.granted){
      if(claim.state!=='claimed'&&claim.state!=='failed')rememberNotification(key);
      return;
    }
    lease=claim.token;
    if(registration){
      await registration.showNotification(title,{body,tag,data:{url:target}});
    }else{
      const n=new Notification(title,{body,tag});
      n.onclick=()=>{ window.focus(); window.location.href=target; n.close(); };
    }
    displayRequested=true;
    recordBrowserDelivery(deliveryProject,task,eventKind,key,eventID);
    rememberNotification(key);
    // Ack loss is *not* a failed display. Server treats an expired claim as
    // uncertain rather than blindly replaying a possible OS notification.
    await webNotificationDelivery(deliveryProject,'ack',eventID,lease);
  } catch(_) {
    if(lease&&!displayRequested){
      try{await webNotificationDelivery(deliveryProject,'fail',eventID,lease)}catch(_){}
    }
  } finally { browserNotificationsPending.delete(key); }
}
function processTaskNotifications(snapshot,context={}) {
  const project=context.project??state.project,requestedBacklog=context.backlog??state.backlog;
  if(!project||!snapshot||(snapshot.project_path&&snapshot.project_path!==project))return;
  if(requestedBacklog&&snapshot.backlog_selection?.selected&&snapshot.backlog_selection.selected!==requestedBacklog)return;
  const sourceBacklog=snapshot.backlog_selection?.selected||requestedBacklog||state.attentionScopes[project+'|']||'';
  const sourceKey=project+'|'+sourceBacklog,observed=Date.parse(snapshot.snapshot_at||'');
  state.notificationSnapshots||={};
  const scopeAt=state.attentionScopeObserved[project+'|'+requestedBacklog]||0;
  if(scopeAt&&(!Number.isFinite(observed)||observed<scopeAt))return;
  const prior=state.notificationSnapshots[sourceKey],common=state.commonUserAttention[sourceKey],latest=Math.max(prior?.observed||0,common?.observed||0);
  if(latest&&(!Number.isFinite(observed)||observed<latest))return;
  const activeReasons=Object.values(snapshot.all_items||{}).filter(task=>task.attention_reason&&task.attention_reason.audience!=='controller').length;
  if(prior?.observed&&observed===prior.observed&&!prior.activeReasons&&activeReasons)return;
  state.notificationSnapshots[sourceKey]={observed:Number.isFinite(observed)?observed:0,activeReasons,tasks:Object.fromEntries(Object.values(snapshot.all_items||{}).map(task=>[task.id,{file_state:task.file_state,reason_type:task.attention_reason?.type}]))};
  if(context.updateCurrent!==false&&project===state.project)updateCurrentUserAttention(snapshot);
  const current=snapshot.all_items||{};
  const previous=state.previousTasksByProject[sourceKey]||null;
  const serverEvents=Array.isArray(snapshot.notification_events)?snapshot.notification_events:[];
  const completedByServer=new Set(),reasonsByServer=new Set();

  serverEvents.forEach(event=>{
    if(!event?.kind||!event.task_id||!event.id)return;
    if(['completion_pending','controller_completion_review'].includes(event.kind)||['completion_pending','controller_completion_review'].includes(event.reason_type))return;
    if(event.kind==='completed'&&current[event.task_id]?.file_state!=='done')return;
    if(event.kind==='completed')completedByServer.add(event.task_id);
    const task=current[event.task_id]||(snapshot.done_items||[]).find(x=>x.id===event.task_id);
    if(!task)return;
    const key=`server:${project}:${event.id}`;
    if(event.reason_type&&['intervention','approval','stalled','interrupted','runtime_unknown'].includes(event.kind)&&task.attention_reason?.type!==event.reason_type){rememberNotification(key);return;}
    const eventAt=Date.parse(event.at||'');
    if(Number.isFinite(eventAt) && Date.now()-eventAt>24*60*60*1000){
      rememberNotification(key);
      return;
    }
    if(event.reason_type)reasonsByServer.add(event.task_id+'|'+event.reason_type);
    const kind=event.kind==='stalled'?'stalled':event.kind==='completed'?'completed':'intervention';
    const reason=kind==='completed'?null:{title:event.reason_type||event.kind,message:event.message||'',resume_condition:event.resume_condition||''};
    sendBrowserNotification(kind,task,reason,key,event.kind,event.id,project,sourceBacklog,{sourceKey,reasonType:event.reason_type});
  });

  Object.values(current).forEach(task=>{
    const reason=task.attention_reason||null;
    if(reason&&!reasonsByServer.has(task.id+'|'+reason.type)&&reason.audience!=='controller'&&!['completion_pending','controller_completion_review'].includes(reason.type)&&!String(task.state||'').startsWith('controller_')){
      const kind=reason.type==='runtime_stalled'?'stalled':'intervention';
      const key=`${sourceKey}:${task.id}:${kind}:${reason.type||''}:${task.updated_at||task.mtime||''}`;
      if(notificationSeenSet().has(key.replace(sourceKey+':',project+':'))){rememberNotification(key);return;}
      sendBrowserNotification(kind,task,reason,key,kind,'',project,sourceBacklog,{sourceKey,reasonType:reason.type});
    }
    if(previous&&!completedByServer.has(task.id)){
      const before=previous[task.id];
      if(task.file_state==='done' && before && before.file_state!=='done'){
        const key=`${sourceKey}:${task.id}:completed:${task.completed_at||task.mtime||task.updated_at||''}`;
        if(notificationSeenSet().has(key.replace(sourceKey+':',project+':'))){rememberNotification(key);return;}
        sendBrowserNotification('completed',task,null,key,'completed','',project,sourceBacklog,{sourceKey});
      }
    }
  });
  const compact={...(previous||{})};
  Object.values(current).forEach(task=>compact[task.id]={file_state:task.file_state,state:task.state,updated_at:task.updated_at});
  state.previousTasksByProject[sourceKey]=compact;
  localStorage.setItem('task-mecca-previous-tasks',JSON.stringify(state.previousTasksByProject));
}
// Telegram onboarding reflects confirmed server-side status only; it does not
// read credentials or change delivery policy. Disabled projects are excluded.
const TELEGRAM_SETUP_PREF_KEY='task-mecca-telegram-onboarding-v1';
// This key is per browser tab and per running Web service instance.
// A browser reload must not replay the first-start guide.
const TELEGRAM_SETUP_SEEN_KEY='task-mecca-telegram-onboarding-seen-instance-v2';
function telegramSetupPreference(){
 try{const x=JSON.parse(localStorage.getItem(TELEGRAM_SETUP_PREF_KEY)||'{}');return x&&typeof x==='object'?x:{};}catch(_){return {};}
}
function telegramSetupMayPrompt(){
 return state.telegramSetupBootPending&&telegramSetupPreference().mode!=='never';
}
function telegramSetupAlreadySeen(instance){
 try{return typeof sessionStorage!=='undefined'&&sessionStorage.getItem(TELEGRAM_SETUP_SEEN_KEY)===instance;}catch(_){return false;}
}
function telegramSetupMarkSeen(){
 const instance=state.telegramSetupInstance;
 if(!instance||state.telegramSetupBootShown)return;
 try{if(typeof sessionStorage!=='undefined')sessionStorage.setItem(TELEGRAM_SETUP_SEEN_KEY,instance);}catch(_){}
 state.telegramSetupBootShown=true;
}
async function checkTelegramSetupInstance(){
 try{
  const response=await fetch('/api/health',{cache:'no-store'});
  if(!response.ok)return;
  const health=await response.json();
  const instance=String(health.boot_id||health.instance_id||'').trim();
  if(!instance||instance===state.telegramSetupInstance)return;
  state.telegramSetupInstance=instance;
  state.telegramSetupBootShown=false;
  state.telegramSetupBootPending=!telegramSetupAlreadySeen(instance);
  // Service restarts can invalidate all cached settings. Refresh inventory.
  await loadProjectNotificationSettings();
  updateTelegramSetupGuideDOM();
  if(state.view==='hub')render();
 }catch(_){/* Never show an unverified setup prompt on a health failure. */}
}
function closeTelegramSetupOnNavigation(nextView){
 if(state.telegramSetupBootShown&&state.view!==nextView)state.telegramSetupBootPending=false;
}

function telegramSetupSummary(){
 if(!state.projectNotificationSettingsLoaded)return null;
 const all=state.projectNotificationSettings||[];
 const enabled=all.filter(row=>row.status?.project_enabled!==false);
 if(!all.length||!enabled.length)return null;
 const ready=enabled.filter(row=>row.status?.connected).length;
 const target=enabled.find(row=>!row.status?.configured)||enabled.find(row=>!row.status?.connected)||null;
 const kind=target?(ready?'partial':target.status?.configured?'pending':'missing'):'ready';
 return {kind,ready,total:enabled.length,target};
}
function telegramSetupNeed(){
 if(!state.projectNotificationSettingsLoaded||!telegramSetupMayPrompt())return null;
 const rows=state.projectNotificationSettings||[];
 if(!rows.length||rows.some(row=>row.status?.configured))return null;
 // An explicit channel-off preference controls delivery, not whether an
 // absent token is discoverable at the next Web service startup.
 return {kind:'missing',ready:0,total:rows.length,target:rows[0]};
}
function telegramSetupGuideMarkup(hub=false){
 const s=telegramSetupNeed();if(!s)return '';
 const target=s.target,token=Boolean(target.status?.configured),connected=Boolean(target.status?.connected);
 const status=t(s.kind==='partial'?'telegramSetupPartial':token?'telegramSetupPending':'telegramSetupMissing');
 const cta=t(token?'telegramSetupContinue':'telegramSetupStart');
 const item=(label,done,note)=>'<li class="telegram-setup-step'+(done?' is-done':'')+'"><span aria-hidden="true">'+(done?'✓':'○')+'</span><div>'+esc(t(label))+(note?'<small>'+esc(t(note))+'</small>':'')+'</div></li>';
 return '<section class="telegram-onboarding-card'+(hub?' is-hub':'')+'" id="'+(hub?'telegramHubOnboarding':'telegramSetupGuide')+'">'+
 '<div class="telegram-onboarding-intro"><span class="telegram-onboarding-glyph" aria-hidden="true">↗</span><div><strong>'+esc(t('telegramSetupTitle'))+'</strong><p>'+esc(t('telegramSetupDescription'))+'</p></div></div>'+
 '<div class="telegram-onboarding-status"><strong>'+esc(status)+'</strong><span>'+esc(t('telegramSetupCount',{ready:s.ready,total:s.total}))+'</span></div>'+
 (hub?'':'<ol class="telegram-setup-steps" aria-label="'+esc(t('telegramSetupTitle'))+'">'+
 item('telegramSetupStepToken',token,'')+item('telegramSetupStepStart',connected,connected?'':'telegramSetupStepWaiting')+
 item('telegramSetupStepChat',connected,'')+item('telegramSetupStepTest',false,'telegramSetupStepOptional')+'</ol>')+
 '<div class="telegram-onboarding-actions"><button type="button" class="action-btn" data-telegram-onboard="setup">'+esc(cta)+'</button>'+
 '<button type="button" class="action-btn secondary" data-telegram-onboard="later">'+esc(t('telegramSetupLater'))+'</button>'+
 '<button type="button" class="telegram-onboarding-dismiss" data-telegram-onboard="never">'+esc(t('telegramSetupNever'))+'</button></div>'+
 '<p class="telegram-onboarding-foot">'+esc(t('telegramSetupOptional'))+'</p></section>';
}
function updateTelegramSetupNavIndicator(){
 const nav=$('#projectNotificationsNav');if(!nav)return;
 const badge=nav.querySelector('.count'),summary=telegramSetupNeed();
 if(badge){badge.textContent=summary?'·':'';badge.classList.toggle('telegram-setup-nav-indicator',Boolean(summary));badge.setAttribute('aria-hidden','true');}
 const description=summary?t('telegramSetupNav')+' · '+t('telegramSetupCount',{ready:summary.ready,total:summary.total}):t('notificationCenter');
 nav.title=description;nav.setAttribute('aria-label',description);
}
function setTelegramSetupPreference(action){
 // Later only dismisses this service-start prompt. A later Web service
 // restart gets one new opportunity; explicit "never" stays persistent.
 if(action==='never'){
  try{localStorage.setItem(TELEGRAM_SETUP_PREF_KEY,JSON.stringify({mode:'never'}));}catch(_){}
 }
 state.telegramSetupBootPending=false;
 updateTelegramSetupNavIndicator();
 if(state.view==='hub')render();else updateTelegramSetupGuideDOM();
}
function updateTelegramSetupGuideDOM(){
 updateTelegramSetupNavIndicator();
 const hub=state.view==='hub',notification=state.view==='notifications';
 const guide=$('#telegramSetupGuide')||$('#telegramHubOnboarding');
 const markup=telegramSetupGuideMarkup(!notification);
 if(guide){
  if(!markup)guide.remove();
  else if(guide.outerHTML!==markup)guide.outerHTML=markup;
 }else if(markup){
  if(notification)document.querySelector('.notification-center-tabs')?.insertAdjacentHTML('afterend',markup);
  else $('#content')?.insertAdjacentHTML('afterbegin',markup);
 }
 bindTelegramSetupActions();
}
function openTelegramSetupGuide(){
 const target=telegramSetupSummary()?.target;if(!target)return;
 state.notificationCenterTab='settings';
 if(state.view!=='notifications')navigateView('notifications');else render();
 const body=$('#notificationSettingsBody')||$('#notificationPanel');
 if(!body)return;
 if(target.status?.configured){
  const card=[...document.querySelectorAll('.notice-project')].find(el=>el.dataset.noticeProject===target.path);
  card?.querySelector('[data-telegram-discover-project]')?.focus({preventScroll:true});
 }else{
  const details=body.querySelector('.center-project-settings');if(details)details.open=true;
  const individual=target.status?.recipient_mode==='individual'&&(state.projectNotificationSettings||[]).some(row=>row.status?.configured);
  const input=individual?[...body.querySelectorAll('[data-individual-token]')].find(el=>el.dataset.individualToken===target.path):body.querySelector('#sharedTelegramToken');
  input?.focus({preventScroll:true});
 }
}
function bindTelegramSetupActions(){
 const buttons=document.querySelectorAll('[data-telegram-onboard]');
 if(buttons.length&&telegramSetupNeed())telegramSetupMarkSeen();
 buttons.forEach(el=>{el.onclick=()=>{const a=el.dataset.telegramOnboard;if(a==='setup')openTelegramSetupGuide();else setTelegramSetupPreference(a);};});
}
Object.assign(I18N.ko,{
 telegramClearAll:'전체 프로젝트 Telegram 봇 토큰 삭제',
 telegramClearProject:'이 프로젝트 봇 토큰 삭제',
 telegramClearAllConfirm:'전체 {count}개 프로젝트의 Telegram 봇 토큰과 채팅 연결 정보를 삭제합니다. Telegram 알림이 중단되며, 브라우저 알림과 작업 이력은 유지됩니다. 진행하시겠습니까?',
 telegramClearProjectConfirm:'{project} 프로젝트의 Telegram 봇 토큰과 채팅 연결 정보를 삭제합니다. 해당 프로젝트의 Telegram 알림이 중단됩니다. 진행하시겠습니까?',
 telegramClearAllSuccess:'{count}개 프로젝트의 Telegram 설정을 삭제했습니다. 다음 웹 서비스 시작 시 토큰이 없다면 온보딩을 한 번 표시합니다.',
 telegramClearProjectSuccess:'해당 프로젝트의 Telegram 봇 토큰과 수신처 정보를 삭제했습니다.',
 telegramClearWorking:'Telegram 설정 삭제 중…'
});
Object.assign(I18N.en,{
 telegramClearAll:'Delete Telegram bot tokens for all projects',
 telegramClearProject:'Delete this project bot token',
 telegramClearAllConfirm:'Delete bot tokens and recipient chats for {count} projects? Telegram delivery will stop, while browser alerts and task history are preserved.',
 telegramClearProjectConfirm:'Delete the Telegram bot token and recipient chat for {project}? Telegram delivery for that project will stop.',
 telegramClearAllSuccess:'Removed Telegram settings for {count} projects. On the next Web service start, onboarding appears once if no token is registered.',
 telegramClearProjectSuccess:'Telegram bot token and recipient information removed for the selected project.',
 telegramClearWorking:'Deleting Telegram settings…'
});
async function clearTelegramSettings(project='',all=false){
 const rows=state.projectNotificationSettings||[];
 const affected=all?rows.filter(r=>r.status?.configured):rows.filter(r=>r.path===project&&r.status?.configured);
 if(!affected.length)return false;
 if(!confirm(all?t('telegramClearAllConfirm',{count:affected.length}):t('telegramClearProjectConfirm',{project:affected[0].name||project})))return false;
 state.projectNotificationSettingsRevision=(state.projectNotificationSettingsRevision||0)+1;
 const active=all?(affected.find(r=>r.path===state.project)||affected[0]).path:project;
 const response=await fetch('/api/notifications/telegram?project='+encodeURIComponent(active),{
  method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
  body:JSON.stringify({action:all?'disable_all':'disable'})
 });
 const payload=await response.json().catch(()=>({}));
 if(!response.ok){
  await loadProjectNotificationSettings();
  throw new Error(payload.error||('HTTP '+response.status));
 }
 await loadProjectNotificationSettings();
 if(state.project)await loadTelegramStatus();
 if(all){
  // Reset explicit opt-out for intentional onboarding retests, but do not
  // replay this prompt until the Web service's next instance starts.
  try{localStorage.removeItem(TELEGRAM_SETUP_PREF_KEY);}catch(_){}
  state.telegramSetupBootPending=false;
 }
 telegramSettingsFeedback={projectLabel:all?t('telegramSharedBotTitle'):(affected[0].name||project),
  message:all?t('telegramClearAllSuccess',{count:payload.removed??affected.length}):t('telegramClearProjectSuccess'),error:false};
 renderNotificationPanel();
 return true;
}
function updateNotificationIndicator() {
  const btn=$('#notificationBtn'),badge=$('#notificationBadge');
  if(!btn||!badge)return;
  const capability=notificationCapability();
  const permission=capability.mode==='supported'?Notification.permission:capability.mode;
  const enabled=Object.values(state.notificationSettings).some(Boolean);
  btn.classList.remove('notification-ok','notification-warning','notification-off');
  badge.textContent='';
  if(permission==='granted'&&enabled){
    btn.classList.add('notification-ok');
    btn.title=t('notificationsOn');
    btn.setAttribute('aria-label',t('notificationsOn'));
  } else if(permission==='default'||permission==='denied'||permission==='unsupported'||permission==='insecure'||permission==='ios-home'){
    btn.classList.add('notification-warning');
    badge.textContent='!';
    btn.title=permission==='denied'?t('notificationsBlocked')
      :permission==='insecure'?t('notificationsInsecureTitle')
      :permission==='ios-home'?t('notificationsIOSHomeTitle')
      :permission==='unsupported'?t('notificationsUnsupportedTitle')
      :t('notificationsPermissionNeeded');
    btn.setAttribute('aria-label',btn.title);
  } else {
    btn.classList.add('notification-off');
    badge.textContent='×';
    btn.title=t('notificationTypesDisabled');
    btn.setAttribute('aria-label',btn.title);
  }
}
function applyTelegramStatus(project,status){
 if(!status||typeof status!=='object')return;
 if(project===state.project)state.telegramStatus=status;
 const projectRow=(state.projectNotificationSettings||[]).find(row=>row.path===project);
 if(projectRow)projectRow.status=status;
}
function scheduleNotificationConfigurationRefresh(){
 // Setup/connect actions need fresh recipients, but should not keep their
 // buttons waiting. Repaint only after the non-blocking refresh settles.
 void refreshNotificationConfiguration().then(()=>renderNotificationPanel()).catch(()=>{});
}
async function refreshNotificationConfiguration(){
 // Do not block a successful POST behind a stale GET that may still be
 // pending. The POST response already updated the visible local cache.
 if(state.projectNotificationSettingsLoading){
   const pending=state.projectNotificationSettingsPromise;
   void Promise.resolve(pending).then(()=>refreshNotificationConfiguration()).catch(()=>{});
   return;
 }
 await loadProjectNotificationSettings();
 if(state.project)await loadTelegramStatus();
}
async function loadTelegramStatus() {
 const project=state.project;if(!project||(state.telegramLoading&&state.telegramLoadingProject===project))return;
 const request=(state.telegramStatusRequest||0)+1;state.telegramStatusRequest=request;state.telegramLoadingProject=project;state.telegramLoading=true;const revision=state.projectNotificationSettingsRevision||0;
 try{const response=await fetch('/api/notifications/telegram?project='+encodeURIComponent(project),{cache:'no-store'});const status=response.ok?await response.json():null;if(request===state.telegramStatusRequest&&project===state.project&&revision===(state.projectNotificationSettingsRevision||0))state.telegramStatus=status;}
 catch(_){if(request===state.telegramStatusRequest&&project===state.project&&revision===(state.projectNotificationSettingsRevision||0))state.telegramStatus=null;}
 finally{if(request===state.telegramStatusRequest)state.telegramLoading=false;}
}
async function telegramAction(action,payload={}) {
  const project=state.project;if(!project)return;
  if(action!=='test')state.projectNotificationSettingsRevision=(state.projectNotificationSettingsRevision||0)+1;
  const r=await fetch('/api/notifications/telegram?project='+encodeURIComponent(project),{
    method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
    body:JSON.stringify({action,...payload})
  });
  const body=await r.json().catch(()=>({}));
  if(!r.ok)throw new Error(body.error||('HTTP '+r.status));
  if(action!=='test'){
    applyTelegramStatus(project,body);
    // The mutation response is authoritative. Avoid an extra two GET round trips
    // on every simple toggle; only connection/setup changes need a fresh inventory.
    if(!['kinds','project_enabled'].includes(action))scheduleNotificationConfigurationRefresh();
  }
  return body;
}
async function loadProjectNotificationSettings() {
  if(state.projectNotificationSettingsLoading){
    await state.projectNotificationSettingsPromise;
    if(state.projectNotificationSettingsLoadedRevision===(state.projectNotificationSettingsRevision||0))return;
  }
  const revision=state.projectNotificationSettingsRevision||0;
  state.projectNotificationSettingsLoading=true;
  state.projectNotificationSettingsError='';
  const promise=(async()=>{
    try{
      const response=await fetch('/api/notifications/projects',{cache:'no-store'});
      const body=await response.json();
      if(!response.ok)throw new Error(body.error||('HTTP '+response.status));
      if(revision!==(state.projectNotificationSettingsRevision||0))return;
      state.projectNotificationSettings=body.projects||[];
      state.projectNotificationSettingsLoaded=true;
      state.projectNotificationSettingsLoadedRevision=revision;
      updateTelegramSetupGuideDOM();
    }catch(error){
      if(revision===(state.projectNotificationSettingsRevision||0))state.projectNotificationSettingsError=String(error?.message||error);
    }
  })();
  state.projectNotificationSettingsPromise=promise;
  try{await promise;}finally{state.projectNotificationSettingsLoading=false;}
}

// Read-only status watch: never consume Telegram updates or auto-bind a chat.
let telegramConnectionWatchTimer=null;
let telegramConnectionWatchInFlight=false;
function telegramConnectionWatchActive(){
 return (state.view==='notifications'&&state.notificationCenterTab==='settings')||
  Boolean($('#notificationPanel')?.classList?.contains('open'));
}
function syncTelegramConnectionWatch(){
 if(telegramConnectionWatchActive()){
  if(!telegramConnectionWatchTimer)telegramConnectionWatchTimer=setInterval(()=>void pollTelegramConnectionStatus(),6000);
 }else if(telegramConnectionWatchTimer){
  clearInterval(telegramConnectionWatchTimer);
  telegramConnectionWatchTimer=null;
 }
}
async function pollTelegramConnectionStatus(){
 if(!telegramConnectionWatchActive()||document.visibilityState==='hidden'||telegramConnectionWatchInFlight||
    state.projectNotificationSettingsLoading||notificationSwitchPending.size||
    telegramSettingsActionInFlight.size)return;
 const revision=state.projectNotificationSettingsRevision||0;
 telegramConnectionWatchInFlight=true;
 try{
  const response=await fetch('/api/notifications/projects',{cache:'no-store'});
  if(!response.ok)return;
  const body=await response.json();
  if(revision!==(state.projectNotificationSettingsRevision||0)||!telegramConnectionWatchActive())return;
  const next=Array.isArray(body.projects)?body.projects:[];
  const current=state.projectNotificationSettings||[];
  const fingerprint=rows=>JSON.stringify(rows.map(row=>[row.path,row.name,row.status]));
  if(fingerprint(current)===fingerprint(next))return;
  state.projectNotificationSettings=next;
  state.projectNotificationSettingsLoaded=true;
  state.projectNotificationSettingsError='';
  updateTelegramSetupGuideDOM();
  const selected=next.find(row=>row.path===state.project);
  if(selected)state.telegramStatus=selected.status;
  renderNotificationPanel();
 }catch(_){/* Keep the prior confirmed state and retry next interval. */}
 finally{telegramConnectionWatchInFlight=false;}
}
let telegramSettingsFeedback=null;
const telegramSettingsActionInFlight=new Set();
function telegramSettingsFeedbackMarkup(){
 if(!telegramSettingsFeedback)return '';
 const f=telegramSettingsFeedback;
 return '<p class="telegram-settings-feedback '+(f.error?'is-error':'is-success')+'" role="status">'+esc(f.projectLabel)+' · '+esc(f.message)+'</p>';
}
async function handleTelegramSettingsAction(button,project,action){
 const row=(state.projectNotificationSettings||[]).find(item=>item.path===project);
 if(!row||telegramSettingsActionInFlight.has(project))return;
 if(action==='test'&&!row.status?.connected)return;
 if(action==='discover'&&!row.status?.configured)return;
 telegramSettingsActionInFlight.add(project);
 button.disabled=true;button.setAttribute('aria-busy','true');
 button.textContent=t(action==='test'?'telegramTestBusy':'telegramDiscoverBusy');
 const projectLabel=row.name||project;
 try{
  const command=action==='discover'&&row.status?.recipient_mode==='shared'?'discover_shared':action;
  await projectTelegramAction(project,command);
  if(action==='discover')await refreshNotificationConfiguration();
  telegramSettingsFeedback={projectLabel,message:t(action==='test'?'telegramTestAccepted':'telegramDiscoverSuccess'),error:false};
 }catch(error){
  telegramSettingsFeedback={projectLabel,message:String(error?.message||error),error:true};
 }finally{
  telegramSettingsActionInFlight.delete(project);
  renderNotificationPanel();
 }
}
function bindTelegramSettingsActions(panel){
 panel.querySelectorAll('[data-telegram-test-project],[data-telegram-discover-project]').forEach(button=>
  button.addEventListener('click',()=>void handleTelegramSettingsAction(button,
   button.dataset.telegramTestProject||button.dataset.telegramDiscoverProject,
   button.dataset.telegramTestProject?'test':'discover')));
}
async function setProjectNotificationEnabled(project,enabled) {
  state.projectNotificationSettingsRevision=(state.projectNotificationSettingsRevision||0)+1;
  const existing=(state.projectNotificationSettings||[]).find(row=>row.path===project)?.status;
  const prior=existing?{...existing,kinds:{...existing.kinds}}:null;
  if(existing)applyTelegramStatus(project,{...existing,project_enabled:enabled});
  try {
  const response=await fetch('/api/notifications/telegram?project='+encodeURIComponent(project),{
    method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
    body:JSON.stringify({action:'project_enabled',project_enabled:enabled})
  });
  const body=await response.json().catch(()=>({}));
  if(!response.ok)throw new Error(body.error||('HTTP '+response.status));
  applyTelegramStatus(project,body);
  } catch(error) {
    if(prior)applyTelegramStatus(project,prior);
    throw error;
  }
}
async function projectTelegramAction(project,action,payload={}) {
  if(action!=='test')state.projectNotificationSettingsRevision=(state.projectNotificationSettingsRevision||0)+1;
  const existing=(state.projectNotificationSettings||[]).find(row=>row.path===project)?.status;
  const prior=existing?{...existing,kinds:{...existing.kinds}}:null;
  if(action==='kinds'&&existing)applyTelegramStatus(project,{...existing,kinds:{...payload.kinds}});
  try {
  const response=await fetch('/api/notifications/telegram?project='+encodeURIComponent(project),{
    method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},body:JSON.stringify({action,...payload})
  });
  const body=await response.json().catch(()=>({}));
  if(!response.ok)throw new Error(body.error||('HTTP '+response.status));
  if(action!=='test'){
   applyTelegramStatus(project,body);
   if(!['kinds','project_enabled'].includes(action))scheduleNotificationConfigurationRefresh();
  }
  return body;
  } catch(error) {
    if(action!=='test'&&prior)applyTelegramStatus(project,prior);
    throw error;
  }
}
async function configureSharedTelegram(project,token) {
  state.projectNotificationSettingsRevision=(state.projectNotificationSettingsRevision||0)+1;
  const response=await fetch('/api/notifications/telegram?project='+encodeURIComponent(project),{
    method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},body:JSON.stringify({action:'configure_shared',token})
  });
  const body=await response.json().catch(()=>({}));
  if(!response.ok)throw new Error(body.error||('HTTP '+response.status));
  // One shared token applies to every monitored project. Update the local
  // inventory immediately, while preserving each project's enabled/kinds
  // preferences; then reconcile from the server in the background.
  for(const row of state.projectNotificationSettings||[]){
    applyTelegramStatus(row.path,{
      ...row.status,
      configured:true,connected:false,enabled:false,
      bot_username:body.bot_username,
      recipient_mode:'shared'
    });
  }
  applyTelegramStatus(project,body);
  scheduleNotificationConfigurationRefresh();
}
const browserNotificationsPending=new Set();
const notificationKinds=['registered','started','intervention','approval','stalled','interrupted','runtime_unknown','finalize','completed'];
Object.assign(I18N.ko,{projectNotifications:'알림센터',issues:'백로그 진단',notificationCenter:'알림센터',notificationCurrent:'현재 확인 사항',notificationHistory:'송신 이력',notificationHistoryEmpty:'이 단말과 프로젝트에서 확인 가능한 송신 기록이 없습니다.',notificationHistoryGuide:'Telegram은 서버 전송 기록, 웹은 이 브라우저의 표시 요청 결과입니다. 수신·읽음 확인을 뜻하지 않습니다.',notificationUnknown:'근거 없음',notificationAccepted:'표시 요청 성공',notificationSent:'전송 성공',notificationNotSent:'미전송',notificationChannel:'채널',notificationContent:'작업 내용',notificationTime:'일시',notificationLoading:'송신 기록을 불러오는 중…',notificationHistoryError:'송신 기록을 확인할 수 없습니다.',notificationWebProject:'이 단말의 웹 알림',backlogDiagnostics:'백로그 진단',diagnosticCopy:'Agent 복원 요청 복사',diagnosticCopyDone:'복원 요청을 복사했습니다. Agent에게 직접 전달해 주세요.',diagnosticUnavailable:'검사 불가',diagnosticNone:'현재 미해소 백로그 진단이 없습니다.'});
Object.assign(I18N.en,{projectNotifications:'Notification center',issues:'Backlog diagnostics',notificationCenter:'Notification center',notificationCurrent:'Current actions',notificationHistory:'Delivery history',notificationHistoryEmpty:'No delivery evidence is available for these projects or this browser.',notificationHistoryGuide:'Telegram shows server delivery evidence; Web shows this browser’s display-request result. Neither confirms receipt or reading.',notificationUnknown:'No evidence',notificationAccepted:'Display request accepted',notificationSent:'Sent',notificationNotSent:'Not sent',notificationChannel:'Channel',notificationContent:'Task content',notificationTime:'Time',notificationLoading:'Loading delivery evidence…',notificationHistoryError:'Delivery evidence is unavailable.',notificationWebProject:'Web on this browser',backlogDiagnostics:'Backlog diagnostics',diagnosticCopy:'Copy Agent recovery request',diagnosticCopyDone:'Recovery request copied. Send it to an Agent yourself.',diagnosticUnavailable:'Check unavailable',diagnosticNone:'No unresolved backlog diagnostics.'});
function notificationKindLabel(kind){return t(({registered:'notifyRegistered',started:'notifyStarted',intervention:'notifyIntervention',approval:'notifyApproval',stalled:'notifyStalled',interrupted:'notifyInterrupted',runtime_unknown:'notifyRuntimeUnknown',finalize:'notifyFinalize',completed:'notifyCompleted'})[kind]||kind);}
function webNotificationSettings(){try{const saved=JSON.parse(localStorage.getItem('task-mecca-web-notification-settings-v1')||'{}');return saved&&typeof saved==='object'?saved:{};}catch(_){return {};}}
function webNotificationEnabled(project,kind){const settings=webNotificationSettings(),specific=settings.projects?.[project];return settings.enabled!==false&&specific?.enabled!==false&&(specific?.kinds?.[kind]??state.notificationSettings[kind]??true)!==false;}
function changeWebNotificationSetting(project,kind,enabled){const settings=webNotificationSettings();settings.projects||={};settings.projects[project]||={};if(kind==='enabled')settings.projects[project].enabled=enabled;else{settings.projects[project].kinds||={};settings.projects[project].kinds[kind]=enabled;}localStorage.setItem('task-mecca-web-notification-settings-v1',JSON.stringify(settings));}
function browserDeliveryHistory(){try{const rows=JSON.parse(localStorage.getItem('task-mecca-browser-deliveries-v1')||'[]');return Array.isArray(rows)?rows:[];}catch(_){return [];}}
function recordBrowserDelivery(project,task,kind,key,eventID){const rows=browserDeliveryHistory();if(rows.some(row=>row.key===key))return;rows.push({key,event_id:eventID||key,project,task_id:task.id,kind,title:titleOf(task),sent_at:new Date().toISOString(),state:'display_requested'});try{localStorage.setItem('task-mecca-browser-deliveries-v1',JSON.stringify(rows));acceptHistoryUpdate();}catch(_){/* No durable evidence means unknown, never inferred success. */}}
function notificationDeliveryLabel(channel){if(channel?.state==='push_accepted')return state.language==='ko'?'Push 서비스 접수':'Push accepted by provider';if(!channel)return t('notificationUnknown');if(channel.state==='display_requested')return t('notificationAccepted');if(channel.state==='sent')return t('notificationSent');if(String(channel.state||'').startsWith('suppressed'))return state.language==='ko'?'미전송 · 설정/정책':'Not sent · settings/policy';if(channel.state==='consumed_legacy')return state.language==='ko'?'과거 기록 · 송신 근거 없음':'Legacy record · no delivery evidence';const labels=state.language==='ko'?{pending:'대기',retry:'재시도 대기',failed:'실패',suppressed:'억제됨',uncertain:'결과 불확실',unknown:'근거 없음'}:{pending:'Pending',retry:'Retry pending',failed:'Failed',suppressed:'Suppressed',uncertain:'Uncertain',unknown:'No evidence'};return labels[channel.state]||channel.state||t('notificationUnknown');}
function historyRowTime(row){return [row.telegram?.state==='sent'?row.telegram.sent_at:'',row.web?.sent_at].filter(value=>Number.isFinite(Date.parse(value))).sort((a,b)=>Date.parse(a)-Date.parse(b)).pop()||row.event_at||'';}
function historyRowMillis(row){const time=Date.parse(historyRowTime(row));return Number.isFinite(time)?time:0;}
function historyRowKey(row){return row.project+'|'+row.event_id;}
function mergedNotificationHistory(){const rows=new Map();for(const row of state.notificationHistory||[])rows.set(historyRowKey(row),{...row});for(const local of browserDeliveryHistory()){const key=historyRowKey(local),prior=rows.get(key);rows.set(key,{...local,...prior,web:prior?.web||local,event_at:prior?.event_at||local.sent_at});}return [...rows.values()].sort((a,b)=>historyRowMillis(b)-historyRowMillis(a)||historyRowKey(a).localeCompare(historyRowKey(b)));}
function notificationHistoryContext(){return state.project+'|'+state.backlog+'|'+(state.projectNotificationSettings||[]).map(row=>row.path).sort().join('|');}
function captureHistoryWindow(){state.notificationHistoryWindow=mergedNotificationHistory();state.notificationHistoryBaseline=new Map(state.notificationHistoryWindow.map(row=>[historyRowKey(row),historyRowMillis(row)]));state.notificationHistoryNew=0;}
function acceptHistoryUpdate(){const rows=mergedNotificationHistory();if(!state.notificationHistoryWindow)captureHistoryWindow();state.notificationHistoryNew=rows.filter(row=>!state.notificationHistoryBaseline.has(historyRowKey(row))||historyRowMillis(row)>state.notificationHistoryBaseline.get(historyRowKey(row))).length;if(state.notificationHistoryPage===1&&state.notificationCenterTab==='history')captureHistoryWindow();updateNotificationHistoryDOM();}
async function loadNotificationHistory(){
 const context=notificationHistoryContext();if(state.notificationHistoryLoading&&state.notificationHistoryContext===context)return state.notificationHistoryPromise;
 if(state.notificationHistoryContext&&state.notificationHistoryContext!==context){state.notificationHistoryPage=1;state.notificationHistoryWindow=null;state.notificationHistoryNew=0;state.notificationHistoryLoaded=false;}
 const request=++state.notificationHistoryRequest;state.notificationHistoryContext=context;state.notificationHistoryLoading=true;updateNotificationHistoryDOM();
 state.notificationHistoryPromise=(async()=>{try{
  const projects=[...new Set((state.projectNotificationSettings||[]).map(row=>row.path).concat(state.project?[state.project]:[]))];
  const results=await Promise.all(projects.map(async project=>{try{const params=new URLSearchParams({project});const revision=state.notificationHistoryVersions?.[project];if(revision)params.set('since',revision);const response=await fetch('/api/notifications/history?'+params,{cache:'no-store'});if(!response.ok)throw Error('HTTP '+response.status);return {project,data:await response.json()};}catch(_){return {project,error:true};}}));
  if(request!==state.notificationHistoryRequest||context!==notificationHistoryContext())return;
  state.notificationHistoryVersions||={};const byKey=new Map((state.notificationHistory||[]).filter(row=>projects.includes(row.project)).map(row=>[historyRowKey(row),row]));
  for(const result of results){if(result.error||result.data.unchanged)continue;const {project,data}=result;if(data.reset||!data.revision){for(const [key,row]of byKey)if(row.project===project)byKey.delete(key);}for(const id of data.removed||[])byKey.delete(project+'|'+id);for(const row of data.history||[])byKey.set(historyRowKey(row),row);if(data.revision)state.notificationHistoryVersions[project]=data.revision;}
  state.notificationHistory=[...byKey.values()];state.notificationHistoryErrors=results.filter(result=>result.error).map(result=>result.project);state.notificationHistoryLoaded=true;acceptHistoryUpdate();
 }finally{if(request===state.notificationHistoryRequest){state.notificationHistoryLoading=false;updateNotificationHistoryDOM();}}})();return state.notificationHistoryPromise;
}
function historyPagination(total){const pages=Math.max(1,Math.ceil(total/30)),page=state.notificationHistoryPage;return `<nav class="center-pagination" aria-label="${esc(state.language==='ko'?'송신 이력 페이지':'History pages')}"><button data-history-page="${page-1}" ${page<=1?'disabled':''}>${esc(state.language==='ko'?'이전':'Previous')}</button><span class="center-page-numbers">${Array.from({length:pages},(_,index)=>index+1).filter(number=>number===1||number===pages||Math.abs(number-page)<=2).map(number=>`<button data-history-page="${number}" ${number===page?'aria-current="page"':''}>${number}</button>`).join('')}</span><span class="center-page-position">${page} / ${pages}</span><button data-history-page="${page+1}" ${page>=pages?'disabled':''}>${esc(state.language==='ko'?'다음':'Next')}</button></nav>`;}
function notificationHistoryMarkup(){
 const rows=state.notificationHistoryWindow||[],page=state.notificationHistoryPage||1,visible=rows.slice((page-1)*30,page*30);
 const notice=state.notificationHistoryNew?`<button class="action-btn" data-history-latest>${esc(state.language==='ko'?`새 알림 ${state.notificationHistoryNew}건 · 최신 보기`:`${state.notificationHistoryNew} new · Latest`)}</button>`:'';
 const status=state.notificationHistoryLoading&&!state.notificationHistoryLoaded?`<p role="status">${esc(t('notificationLoading'))}</p>`:'';
 const error=state.notificationHistoryErrors.length?`<p class="load-error">${esc(t('notificationHistoryError'))} ${state.notificationHistoryErrors.map(esc).join(' · ')}</p>`:'';
 const table=visible.length?`${historyPagination(rows.length)}<div class="notification-history-scroll" role="region" aria-label="${esc(t('notificationHistory'))}" tabindex="0"><table class="notification-history-table"><thead><tr>${['notificationTime','operationProject','id','notificationType','telegramNotifications','browserNotifications','notificationContent'].map(key=>`<th scope="col">${esc(key==='operationProject'?(state.language==='ko'?'프로젝트':'Project'):key==='notificationType'?(state.language==='ko'?'유형':'Type'):t(key))}</th>`).join('')}</tr></thead><tbody>${visible.map(row=>{const params=new URLSearchParams({project:row.project});return `<tr data-history-row="${esc(historyRowKey(row))}"><td>${esc(operationTime(historyRowTime(row)))}</td><td title="${esc(row.project)}">${esc(String(row.project||'').split(/[\\/]/).pop())}</td><td>${row.task_id?`<a href="/tasks/${encodeURIComponent(row.task_id)}?${esc(params)}">${esc(row.task_id)}</a>`:'—'}</td><td>${esc(notificationKindLabel(row.kind))}</td><td>${esc(notificationDeliveryLabel(row.telegram))}</td><td>${esc(notificationDeliveryLabel(row.web))}</td><td>${esc(row.title||row.message||(state.language==='ko'?'내용 없음':'Content not recorded'))}${row.title&&row.message?`<details data-history-disclosure="${esc(historyRowKey(row))}"><summary>${esc(state.language==='ko'?'작업 내용':'Content')}</summary>${esc(row.message)}</details>`:''}</td></tr>`;}).join('')}</tbody></table></div>`:state.notificationHistoryLoaded&&!state.notificationHistoryErrors.length?`<div class="empty">${esc(t('notificationHistoryEmpty'))}</div>`:'';
 return notice+status+error+table;
}
function notificationCenterView(){return `<div class="notification-center-tabs" role="tablist"><button type="button" role="tab" data-center-tab="history" aria-selected="${state.notificationCenterTab==='history'}">${esc(t('notificationHistory'))}<span id="centerHistoryBadge">${state.notificationHistoryNew?` · ${state.notificationHistoryNew}`:''}</span></button><button type="button" role="tab" data-center-tab="settings" aria-selected="${state.notificationCenterTab==='settings'}">${esc(t('notificationSettings'))}</button></div>${telegramSetupGuideMarkup()}${state.notificationCenterTab==='settings'?'<section id="notificationSettingsBody" class="notification-settings-body"></section>':`<p class="summary">${esc(t('notificationHistoryGuide'))}</p><section id="centerHistory">${notificationHistoryMarkup()}</section>`}`;}
function bindNotificationHistoryActions(){document.querySelectorAll('[data-history-page]').forEach(button=>button.addEventListener('click',()=>{state.notificationHistoryPage=Number(button.dataset.historyPage);if(state.notificationHistoryPage===1)captureHistoryWindow();updateNotificationHistoryDOM();}));document.querySelectorAll('[data-history-latest]').forEach(button=>button.addEventListener('click',()=>{state.notificationHistoryPage=1;captureHistoryWindow();updateNotificationHistoryDOM();}));}
function updateNotificationHistoryDOM(){if(state.view!=='notifications')return;const badge=$('#centerHistoryBadge');if(badge)badge.textContent=state.notificationHistoryNew?' · '+state.notificationHistoryNew:'';const region=$('#centerHistory');if(!region)return;const scroll=region.querySelector('.notification-history-scroll'),left=scroll?.scrollLeft||0,top=window.scrollY,open=[...region.querySelectorAll('details[open]')].map(item=>item.dataset.historyDisclosure),active=document.activeElement,focusRow=active?.closest?.('[data-history-row]')?.dataset.historyRow,focusPage=active?.dataset?.historyPage;region.innerHTML=notificationHistoryMarkup();for(const details of region.querySelectorAll('details'))details.open=open.includes(details.dataset.historyDisclosure);const nextScroll=region.querySelector('.notification-history-scroll');if(nextScroll)nextScroll.scrollLeft=left;bindNotificationHistoryActions();const focus=focusRow?[...region.querySelectorAll('[data-history-row]')].find(row=>row.dataset.historyRow===focusRow)?.querySelector(active?.tagName==='SUMMARY'?'summary':'a'):focusPage?[...region.querySelectorAll('[data-history-page]')].find(button=>button.dataset.historyPage===focusPage):null;focus?.focus({preventScroll:true});window.scrollTo?.(0,top);}
const notificationSwitchPending=new Set();
function notificationPendingKey(input){
 if(input.id)return 'id="'+input.id+'"';
 const project=esc(input.dataset.centerProject||'');
 const which=input.dataset.centerChannel?'channel':input.dataset.centerWebKind?'web-kind':'telegram-kind';
 const value=input.dataset.centerChannel||input.dataset.centerWebKind||input.dataset.centerTelegramKind||'';
 return 'data-center-project="'+project+'" data-center-'+which+'="'+esc(value)+'"';
}
function notificationChannelPending(project,channel){
 const prefix='data-center-project="'+esc(project)+'" ';
 const channelKey='data-center-channel="'+channel+'"';
 const typeKey='data-center-'+channel+'-kind="';
 return notificationSwitchPending.has('id="centerGlobal'+(channel==='web'?'Web':'Telegram')+'Channel"')||
  [...notificationSwitchPending].some(key=>key.startsWith(prefix)&&(key.includes(channelKey)||key.includes(typeKey)));
}
function notificationSwitch(attrs,on,label,disabled=false){
 const pending=notificationSwitchPending.has(attrs);
 disabled=disabled||pending;
 // Keep the switch as a single semantic button. The previous visible
 // "sr-only" span lacked a hiding CSS utility and squeezed the track on mobile.
 // The track and thumb are painted by CSS pseudo-elements instead.
 return '<button type="button" role="switch" class="notice-switch'+(on?' is-on':'')+'" aria-checked="'+Boolean(on)+'" aria-label="'+esc(label)+'" aria-busy="'+pending+'" '+attrs+(disabled?' disabled':'')+'></button>';
}
function notificationOverviewMarkup(){
 const rows=state.projectNotificationSettings||[],ko=state.language==='ko',webOn=webNotificationSettings().enabled!==false;
 const telegramOn=rows.length>0&&rows.every(r=>r.status?.project_enabled!==false);
 const active=rows.filter(r=>r.status?.project_enabled!==false).length,connected=rows.filter(r=>r.status?.connected).length;
 const top=(name,detail,note,attributes,on,disabled=false)=>'<article class="notice-channel-card"><div class="notice-channel-heading"><div><strong>'+esc(name)+'</strong><small>'+esc(detail)+'</small></div>'+notificationSwitch(attributes,on,name,disabled)+'</div><p>'+esc(note)+'</p></article>';
 const tokenCount=rows.filter(row=>row.status?.configured).length;
 const connectedCount=rows.filter(row=>row.status?.connected).length;
 const tokenSummary='<div class="notice-telegram-credentials" role="status"><div><span>'+esc(t('telegramBotTokenStatus'))+'</span><strong class="'+(tokenCount?'is-registered':'is-missing')+'">'+esc(t('telegramBotRegisteredCount',{count:tokenCount,total:rows.length}))+'</strong></div>'+
  '<div><span>'+esc(t('telegramBotChatStatus'))+'</span><strong>'+esc(t('telegramBotChatCount',{count:connectedCount,total:rows.length}))+'</strong></div></div>';
 return '<section class="notice-overview">'+
  top(ko?'웹 알림':'Web notifications',ko?'현재 브라우저':'This browser',ko?'열린 탭과 백그라운드 Push의 전체 수신을 제어합니다.':'Control foreground and background Push.', 'id="centerGlobalWebChannel"',webOn)+
  top('Telegram',(ko?'연결된 프로젝트 ':'Connected projects ')+connected+'/'+rows.length,(ko?'채널 사용 프로젝트 ':'Enabled projects ')+active+'/'+rows.length,'id="centerGlobalTelegramChannel"',telegramOn,rows.length===0)+tokenSummary+'</section>'+telegramSettingsFeedbackMarkup();
}
// Keep project channels and recipient status visible; reveal only event kinds.
const notificationExpandedProjects=new Set();
function bindProjectNotificationDisclosures(panel){
 panel.querySelectorAll('[data-notice-project-toggle]').forEach(button=>button.addEventListener('click',()=>{
  const project=button.dataset.noticeProjectToggle;
  const card=button.closest('.notice-project'),body=card?.querySelector('[data-notice-project-content]');
  if(!body)return;
  const expanded=button.getAttribute('aria-expanded')!=='true';
  button.setAttribute('aria-expanded',String(expanded));
  body.hidden=!expanded;card.classList.toggle('is-expanded',expanded);
  if(expanded)notificationExpandedProjects.add(project);else notificationExpandedProjects.delete(project);
 }));
}
function projectChannelSettingsMarkup(){
 const rows=state.projectNotificationSettings||[],settings=webNotificationSettings(),ko=state.language==='ko',webGlobalOn=settings.enabled!==false;
 const groups=[{name:ko?'작업 진행':'Progress',kinds:['registered','started']},{name:ko?'확인 및 대응':'Needs attention',kinds:['intervention','approval','stalled','interrupted','runtime_unknown','finalize']},{name:ko?'작업 결과':'Results',kinds:['completed']}];
 const content=rows.map((row,index)=>{
  const project=row.path,web=settings.projects?.[project]||{},webOn=web.enabled!==false,tgOn=row.status?.project_enabled!==false;
  const tgReady=Boolean(row.status?.configured||row.status?.connected),name=row.name||project;
  const webLocked=!webGlobalOn||!webOn,tgLocked=!tgOn||!tgReady,expanded=notificationExpandedProjects.has(project),contentID='noticeProjectKinds'+index;
  const lockNotes=[];
  if(webLocked)lockNotes.push(ko?'Web 채널이 꺼져 있어 Web 유형을 변경할 수 없습니다.':'Web types are locked while the Web channel is off.');
  if(!tgOn)lockNotes.push(ko?'Telegram 채널이 꺼져 있어 Telegram 유형을 변경할 수 없습니다.':'Telegram types are locked while the channel is off.');
  const entry=(channel,kind,on,disabled=false)=>notificationSwitch('data-center-project="'+esc(project)+'" data-center-'+channel+'-kind="'+esc(kind)+'"',on,name+' · '+notificationKindLabel(kind)+' · '+channel,disabled||notificationChannelPending(project,channel));
  const kinds=groups.map(group=>'<div class="notice-type-group" role="group" aria-label="'+esc(group.name)+'"><div class="notice-type-caption">'+esc(group.name)+'</div>'+
   group.kinds.map(kind=>'<div class="notice-matrix-row"><span>'+esc(notificationKindLabel(kind))+'</span><span>'+entry('web',kind,web.kinds?.[kind]??state.notificationSettings[kind]??true,webLocked)+'</span><span>'+entry('telegram',kind,row.status?.kinds?.[kind]??true,tgLocked)+'</span></div>').join('')+'</div>').join('');
  const channel=(label,key,on,disabled)=>'<div class="notice-project-channel"><span>'+esc(label)+'</span>'+notificationSwitch('data-center-project="'+esc(project)+'" data-center-channel="'+key+'"',on,name+' · '+label,disabled||notificationChannelPending(project,key))+'</div>';
  const token=esc(t(row.status?.configured?'telegramBotRegistered':'telegramBotNotRegistered'))+(row.status?.configured&&row.status?.bot_username?' · @'+esc(row.status.bot_username):'');
  const chat=esc(t(row.status?.connected?'telegramBotChatConnected':'telegramBotChatPending'));
  const status='<div class="notice-project-status"><span><b>'+esc(t('telegramBotTokenStatus'))+':</b> '+token+'</span><span><b>'+esc(t('telegramBotChatStatus'))+':</b> '+chat+'</span></div>';
  const action=row.status?.configured?'<button type="button" class="action-btn telegram-message-action'+(row.status?.connected?'':' secondary')+'" '+(row.status?.connected?'data-telegram-test-project':'data-telegram-discover-project')+'="'+esc(project)+'"'+(telegramSettingsActionInFlight.has(project)?' disabled':'')+'>'+esc(t(row.status?.connected?'telegramTestAction':'telegramDiscoverAction'))+'</button>':'';
  const reveal='<button type="button" class="notice-project-toggle" data-notice-project-toggle="'+esc(project)+'" aria-expanded="'+String(expanded)+'" aria-controls="'+contentID+'">'+esc(t('projectNotificationKindsToggle'))+' <span aria-hidden="true" class="notice-project-chevron">⌄</span></button>';
  return '<article class="notice-project'+(expanded?' is-expanded':'')+'" data-notice-project="'+esc(project)+'">'+
   '<div class="notice-project-primary"><strong class="notice-project-name">'+esc(name)+'</strong><div class="notice-project-channels">'+channel('Web','web',webOn,!webGlobalOn)+channel('Telegram','telegram',tgOn,false)+'</div></div>'+
   '<div class="notice-project-secondary">'+status+'<div class="notice-project-actions notice-connection-row">'+action+reveal+'</div></div>'+
   '<div class="notice-project-content" id="'+contentID+'" data-notice-project-content'+(expanded?'':' hidden')+'>'+
   '<p class="notice-project-path">'+esc(project)+'</p>'+
   (row.status?.configured&&!row.status?.connected?'<p class="notice-telegram-help">'+esc(t('telegramDiscoverHelp'))+'</p>':'')+
   (lockNotes.length?'<p class="notice-disabled-hint" role="status">'+esc(lockNotes.join(' '))+'</p>':'')+
   '<div class="notice-matrix" role="group" aria-label="'+esc(name)+'" data-web-locked="'+String(webLocked)+'" data-telegram-locked="'+String(tgLocked)+'"><div class="notice-matrix-head"><span>'+esc(ko?'알림 유형':'Event type')+'</span><span>Web'+(webLocked?'<small>OFF</small>':'')+'</span><span>Telegram'+(tgLocked?'<small>'+(tgOn?(ko?'미연결':'SETUP'):'OFF')+'</small>':'')+'</span></div>'+kinds+'</div></div></article>';
 }).join('');
 return '<section class="center-channel-settings"><div class="notice-section-heading"><h2>'+esc(ko?'프로젝트별 채널·유형':'Channels and event types')+'</h2><p>'+esc(t('projectNotificationCompactGuide'))+'</p></div>'+(content||'<p class="muted">'+esc(ko?'등록된 프로젝트가 없습니다.':'No projects.')+'</p>')+'</section>';
}
async function setAllTelegramChannelsEnabled(enabled){
 const rows=(state.projectNotificationSettings||[]).filter(row=>(row.status?.project_enabled!==false)!==enabled);
 // Dispatch writes concurrently. Keep individual server-confirmed failures
 // visible and never roll back a successful project's settings.
 const result=await Promise.allSettled(rows.map(row=>setProjectNotificationEnabled(row.path,enabled)));
 const errors=result.flatMap((entry,i)=>entry.status==='rejected'
  ?[(rows[i].name||rows[i].path)+': '+entry.reason?.message]:[]);
 if(errors.length)throw Error(errors.join('\n'));
}
async function commitWebNotificationSetting(apply,project=null){
 const key='task-mecca-web-notification-settings-v1',previous=localStorage.getItem(key);
 apply();
 const targets=project?[project]:null;
 try{await syncBackgroundPush(true,true,targets);}
 catch(error){
  if(previous==null)localStorage.removeItem(key);
  else localStorage.setItem(key,previous);
  // Restore the provider state asynchronously; do not prolong the failed
  // interaction with a second blocking round trip.
  void syncBackgroundPush(true,false,targets).catch(()=>{});
  throw error;
 }
}
function repaintNotificationSwitch(input){
 const project=input.dataset.centerProject,channel=input.dataset.centerChannel;
 const opened=[...document.querySelectorAll('.notice-project[open]')].map(d=>d.querySelector('.notice-project-path')?.textContent);
 renderNotificationPanel();
 [...document.querySelectorAll('.notice-project')].forEach(d=>{
  if(opened.includes(d.querySelector('.notice-project-path')?.textContent))d.open=true;
 });
 const controls=[...document.querySelectorAll('.notice-switch')];
 const focus=controls.find(button=>input.id?button.id===input.id:
  button.dataset.centerProject===project&&
  (channel?button.dataset.centerChannel===channel:input.dataset.centerWebKind?button.dataset.centerWebKind===input.dataset.centerWebKind:button.dataset.centerTelegramKind===input.dataset.centerTelegramKind));
 focus?.focus?.({preventScroll:true});
}
async function setNotificationSwitch(input){
 if(input.disabled)return;
 const project=input.dataset.centerProject,channel=input.dataset.centerChannel,next=input.getAttribute('aria-checked')!=='true';
 // A stale click must never bypass a disabled parent channel.
 const projectRow=(state.projectNotificationSettings||[]).find(row=>row.path===project);
 const webSettings=webNotificationSettings();
 const webLocked=webSettings.enabled===false||webSettings.projects?.[project]?.enabled===false;
 const telegramLocked=projectRow?.status?.project_enabled===false;
 if((input.dataset.centerWebKind&&webLocked)||(channel==='web'&&webSettings.enabled===false))return;
 if(input.dataset.centerTelegramKind&&(telegramLocked||!projectRow?.status?.configured&&!projectRow?.status?.connected))return;

 const pendingKey=notificationPendingKey(input);
 const affected=input.id==='centerGlobalWebChannel'?'web':input.id==='centerGlobalTelegramChannel'?'telegram':channel|| (input.dataset.centerWebKind?'web':'telegram');
 if(notificationSwitchPending.has(pendingKey))return;
 // Disable adjacent switches in the affected channel while the write is
 // pending so an older response cannot overwrite a newer choice.
 if(project&&notificationChannelPending(project,affected))return;
 notificationSwitchPending.add(pendingKey);
 input.setAttribute('aria-checked',String(next));
 input.classList.toggle('is-on',next);
 input.setAttribute('aria-busy','true');
 input.disabled=true;

 // Create the promise BEFORE repainting: the mutation updates the local
 // cache synchronously, and the new DOM shows the requested state immediately.
 let task;
 try {
  if(input.id==='centerGlobalTelegramChannel')task=setAllTelegramChannelsEnabled(next);
  else if(input.id==='centerGlobalWebChannel')task=commitWebNotificationSetting(()=>{
   const settings=webNotificationSettings();settings.enabled=next;
   localStorage.setItem('task-mecca-web-notification-settings-v1',JSON.stringify(settings));
  });
  else if(channel==='telegram')task=setProjectNotificationEnabled(project,next);
  else if(channel==='web')task=commitWebNotificationSetting(()=>changeWebNotificationSetting(project,'enabled',next),project);
  else if(input.dataset.centerTelegramKind){
   const row=state.projectNotificationSettings.find(r=>r.path===project);
   task=projectTelegramAction(project,'kinds',{kinds:{...row?.status?.kinds,[input.dataset.centerTelegramKind]:next}});
  }else if(input.dataset.centerWebKind){
   task=commitWebNotificationSetting(()=>changeWebNotificationSetting(project,input.dataset.centerWebKind,next),project);
  }
  repaintNotificationSwitch(input);
  await task;
 }catch(error){
  alert(error.message);
 }finally{
  notificationSwitchPending.delete(pendingKey);
  repaintNotificationSwitch(input);
 }
}

function bindCenterChannelSettings(panel){
 panel.querySelectorAll('#centerGlobalWebChannel,#centerGlobalTelegramChannel,[data-center-channel],[data-center-telegram-kind],[data-center-web-kind]').forEach(button=>button.addEventListener('click',()=>void setNotificationSwitch(button)));
}

function bindTelegramDeletionActions(panel){
 panel.querySelectorAll('[data-telegram-clear-project],[data-telegram-clear-all]').forEach(button=>{
  button.addEventListener('click',async()=>{
   if(button.disabled)return;
   const project=button.dataset.telegramClearProject||'';
   const all=button.hasAttribute('data-telegram-clear-all');
   button.disabled=true;button.setAttribute('aria-busy','true');
   const prior=button.textContent;button.textContent=t('telegramClearWorking');
   try{await clearTelegramSettings(project,all);}
   catch(error){telegramSettingsFeedback={projectLabel:all?t('telegramSharedBotTitle'):project,message:String(error?.message||error),error:true};renderNotificationPanel();}
   finally{if(button.isConnected){button.disabled=false;button.removeAttribute('aria-busy');button.textContent=prior;}}
  });
 });
}
function bindProjectRecipientControls(){
    document.querySelectorAll('[data-project-notification]').forEach(input=>input.addEventListener('change',async()=>{
      input.disabled=true;
      try { await setProjectNotificationEnabled(input.dataset.projectNotification,input.checked); renderNotificationPanel(); }
      catch(error) { input.checked=!input.checked; alert(error.message); }
      finally { input.disabled=false; }
    }));
    document.querySelectorAll('[data-recipient-mode]').forEach(select=>select.addEventListener('change',async()=>{
      select.disabled=true;
      try { await projectTelegramAction(select.dataset.recipientMode,'recipient_mode',{recipient_mode:select.value}); await loadProjectNotificationSettings(); renderNotificationPanel(); }
      catch(error) { alert(error.message); await loadProjectNotificationSettings(); renderNotificationPanel(); }
      finally { select.disabled=false; }
    }));
    document.querySelectorAll('[data-configure-individual]').forEach(button=>button.addEventListener('click',async()=>{
      const project=button.dataset.configureIndividual, token=[...document.querySelectorAll('[data-individual-token]')].find(input=>input.dataset.individualToken===project)?.value?.trim();
      if(!token)return;
      button.disabled=true;
      try { await projectTelegramAction(project,'configure',{token}); await loadProjectNotificationSettings(); renderNotificationPanel(); }
      catch(error) { alert(error.message); }
      finally { button.disabled=false; }
    }));
    document.querySelectorAll('[data-configure-individual]').forEach(button=>{
      const project=button.dataset.configureIndividual;
      const row=(state.projectNotificationSettings||[]).find(item=>item.path===project);
      if(!row?.status?.configured || row.status?.connected)return;
      const discover=document.createElement('button');
      discover.type='button'; discover.className='secondary-btn'; discover.textContent=t('telegramFindChat');
      discover.setAttribute('aria-label',`${row.name||project} · ${t('telegramFindChat')}`);
      discover.addEventListener('click',async()=>{
        discover.disabled=true;
        try { await projectTelegramAction(project,'discover'); await loadProjectNotificationSettings(); renderNotificationPanel(); }
        catch(error) { alert(error.message); }
        finally { discover.disabled=false; }
      });
      button.insertAdjacentElement('afterend',discover);
    });
    $('#sharedTelegramConfigure')?.addEventListener('click',async()=>{
      const button=$('#sharedTelegramConfigure'),input=$('#sharedTelegramToken'),token=input?.value?.trim();
      if(!token){telegramSettingsFeedback={projectLabel:t('telegramSharedBotTitle'),message:t('telegramSharedTokenRequired'),error:true};renderNotificationPanel();return;}
      if((state.projectNotificationSettings||[]).some(row=>row.status?.configured)&&!confirm(t('telegramSharedReplacementWarning')))return;
      button.disabled=true;button.setAttribute('aria-busy','true');
      try{
        await configureSharedTelegram(button.dataset.sharedProject,token);
        if(input)input.value='';
        telegramSettingsFeedback={projectLabel:t('telegramSharedBotTitle'),message:t('telegramSharedTokenSuccess'),error:false};
      }catch(error){
        telegramSettingsFeedback={projectLabel:t('telegramSharedBotTitle'),message:String(error?.message||error),error:true};
      }finally{renderNotificationPanel();}
    });
    $('#sharedTelegramDiscover')?.addEventListener('click',async()=>{
      try { await projectTelegramAction($('#sharedTelegramDiscover').dataset.sharedProject,'discover_shared'); await loadProjectNotificationSettings(); renderNotificationPanel(); } catch(error) { alert(error.message); }
    });

}
function projectNotificationsView() {
  if(state.projectNotificationSettingsLoading)return `<div class="loading">${esc(t('loading'))}</div>`;
  if(state.projectNotificationSettingsError)return `<div class="load-error"><h2>${esc(t('projectNotifications'))}</h2><p>${esc(state.projectNotificationSettingsError)}</p></div>`;
  const rows=state.projectNotificationSettings||[];
  const shared=rows.some(row=>row.status?.recipient_mode==='shared');
  const sharedProject=rows.find(row=>row.status?.recipient_mode==='shared')?.path||rows[0]?.path||'';
  const sharedRegistered=rows.filter(row=>row.status?.recipient_mode==='shared'&&row.status?.configured).length;
  const sharedBotNames=[...new Set(rows.filter(row=>row.status?.recipient_mode==='shared'&&row.status?.configured&&row.status?.bot_username).map(row=>row.status.bot_username))];
  const sharedAccount=sharedBotNames.length===1?' · @'+esc(sharedBotNames[0]):'';
  const hasAnyExistingToken=rows.some(row=>row.status?.configured);
  const sharedSetup=`<section class="telegram-settings telegram-shared-setup"><strong>${esc(t('telegramSharedBotTitle'))}</strong><p class="muted">${esc(t('projectSharedRecipientGuide'))}</p>
   <div class="telegram-bot-registration" role="status"><span>${esc(t('telegramBotTokenStatus'))}</span><strong>${esc(t('telegramBotSharedCount',{count:sharedRegistered,total:rows.length}))}${sharedAccount}</strong></div>
   <label>${esc(t('telegramBotToken'))}<input id="sharedTelegramToken" type="password" autocomplete="off" placeholder="${esc(t('telegramTokenReplacementPlaceholder'))}"></label>
   <button type="button" class="action-btn telegram-token-submit" id="sharedTelegramConfigure" data-shared-project="${esc(sharedProject)}" ${rows.length?'':'disabled'}>${esc(t(hasAnyExistingToken?'telegramSharedTokenEdit':'projectSharedRecipientConfigure'))}</button>
    ${hasAnyExistingToken?'<button type="button" class="action-btn secondary telegram-delete-action" data-telegram-clear-all="1">'+esc(t('telegramClearAll'))+'</button>':''}
   ${shared&&rows.some(row=>!row.status?.connected)?`<button type="button" class="action-btn secondary" id="sharedTelegramDiscover" data-shared-project="${esc(sharedProject)}">${esc(t('telegramFindChat'))}</button>`:''}</section>`;
  const body=rows.length?rows.map(row=>{
    const enabled=row.status?.project_enabled!==false;
    const mode=row.status?.recipient_mode==='shared'?'shared':'individual';
    const stateLabel=mode==='individual'&&!row.status?.configured?t('projectIndividualIncomplete'):(row.status?.connected?t('telegramConnected'):(row.status?.configured?t('telegramConfigured'):t('telegramNotConfigured')));
    return `<article class="mini-panel project-notification-row"><div><strong>${esc(row.name||row.path)}</strong><p class="muted">${esc(t('projectNotificationPath'))}: <code>${esc(row.path)}</code></p><p class="muted">${esc(stateLabel)} · ${esc(t('telegramBotTokenStatus'))} ${esc(t(row.status?.configured?'telegramBotRegistered':'telegramBotNotRegistered'))}${row.status?.configured&&row.status?.bot_username?' · @'+esc(row.status.bot_username):''}</p></div><div class="project-notification-controls"><label>${esc(t('projectRecipientMode'))}<select data-recipient-mode="${esc(row.path)}"><option value="shared" ${mode==='shared'?'selected':''}>${esc(t('projectRecipientShared'))}</option><option value="individual" ${mode==='individual'?'selected':''}>${esc(t('projectRecipientIndividual'))}</option></select></label>${mode==='individual'?`<label class="sr-only">${esc(t('telegramBotToken'))}</label><input data-individual-token="${esc(row.path)}" type="password" autocomplete="off" placeholder="${esc(t('telegramBotToken'))}"><button type="button" class="action-btn secondary" data-configure-individual="${esc(row.path)}">${esc(t(row.status?.configured?'telegramIndividualTokenEdit':'telegramIndividualTokenRegister'))}</button>${row.status?.configured?'<button type="button" class="action-btn secondary telegram-delete-action" data-telegram-clear-project="'+esc(row.path)+'">'+esc(t('telegramClearProject'))+'</button>':''}`:''}<span class="muted">${esc(state.language==='ko'?'채널 전환은 위의 프로젝트별 알림에서 설정하세요.':'Use the project channel switches above.')}</span></div></article>`;
  }).join(''):`<div class="empty">${esc(t('projectNotificationEmpty'))}</div>`;
  return `<div class="page-head"><div><div class="eyebrow">${esc(t('operationsEyebrow'))}</div><h1>${esc(t('projectNotifications'))}</h1><p class="summary">${esc(t('projectNotificationsIntro'))}</p></div></div><section class="assigned-workload-section">${sharedSetup}<div class="project-notification-list">${body}</div></section>`;
}
function restoreNotificationPanelFocus(){const previous=state.notificationPanelReturnFocus;(previous?.id?document.getElementById(previous.id):previous)?.focus();}
function settingsInputKey(input,index){const data=Object.entries(input.dataset||{}).sort(([a],[b])=>a.localeCompare(b));return input.id||data.length?input.id||JSON.stringify(data):'input:'+index;}
function preserveNotificationSettings(panel){const inputs=[...panel.querySelectorAll('input,textarea')],active=document.activeElement;return {text:Object.fromEntries(inputs.filter(input=>['password','text'].includes(input.type)||input.tagName==='TEXTAREA').map(input=>[settingsInputKey(input,inputs.indexOf(input)),input.value])),focus:active&&inputs.includes(active)?settingsInputKey(active,inputs.indexOf(active)):null,selection:active?.selectionStart,open:[...panel.querySelectorAll('details')].map(item=>item.open)};}
function restoreNotificationSettings(panel,draft){const inputs=[...panel.querySelectorAll('input,textarea')];inputs.forEach((input,index)=>{const key=settingsInputKey(input,index);if(Object.hasOwn(draft.text,key))input.value=draft.text[key];});[...panel.querySelectorAll('details')].forEach((item,index)=>{if(draft.open[index]!==undefined)item.open=draft.open[index];});const focus=inputs.find((input,index)=>settingsInputKey(input,index)===draft.focus);focus?.focus({preventScroll:true});if(focus&&draft.selection!=null&&['password','text'].includes(focus.type))focus.setSelectionRange(draft.selection,draft.selection);}
function renderNotificationPanel() {
  const panel=$('#notificationSettingsBody')||$('#notificationPanel'); if(!panel)return;
  const draft=preserveNotificationSettings(panel);
  panel.setAttribute('role',panel.id==='notificationSettingsBody'?'region':'dialog');panel.setAttribute('aria-label',t('notificationSettings'));panel.setAttribute('aria-modal','false');
  const capability=notificationCapability();
  const permission=capability.mode==='supported'?Notification.permission:capability.mode;
  const enabled=Object.values(state.notificationSettings).some(Boolean);
  let guide='';
  if(permission==='granted') guide=enabled
    ? `<div class="notification-state ok"><strong>${esc(t('notificationsOn'))}</strong><span>${esc(t('notificationSettings'))}</span></div>`
    : `<div class="notification-state off"><strong>${esc(t('notificationsOff'))}</strong><span>${esc(t('notificationTypesDisabled'))}</span></div>`;
  else if(permission==='denied') guide=`<div class="notification-state warning"><strong>${esc(t('notificationsBlocked'))}</strong><span>${esc(t('notificationsDeniedGuide'))}</span></div>`;
  else if(permission==='insecure') guide=`<div class="notification-state warning"><strong>${esc(t('notificationsInsecureTitle'))}</strong><span>${esc(t('notificationsInsecureGuide'))}</span></div>`;
  else if(permission==='ios-home') guide=`<div class="notification-state warning"><strong>${esc(t('notificationsIOSHomeTitle'))}</strong><span>${esc(t('notificationsIOSHomeGuide'))}</span></div>`;
  else if(permission==='unsupported') guide=`<div class="notification-state warning"><strong>${esc(t('notificationsUnsupportedTitle'))}</strong><span>${esc(t('notificationsUnsupportedGuide'))}</span></div>`;
  else guide=`<div class="notification-state warning"><strong>${esc(t('notificationsPermissionNeeded'))}</strong><span>${esc(t('allowBrowserNotifications'))}</span></div>`;

  const tg=state.telegramStatus;
  const telegram=tg?.configured
   ? '<section class="telegram-settings"><strong>'+esc(t('telegramNotifications'))+'</strong><p>'+esc(tg.connected?t('telegramConnected'):t('telegramConfigured'))+(tg.bot_username?' · @'+esc(tg.bot_username):'')+'</p><div class="telegram-actions">'+
     (!tg.connected?'<button type="button" class="action-btn" id="telegramDiscover">'+esc(t('telegramFindChat'))+'</button>':'<button type="button" class="action-btn" id="telegramTest">'+esc(t('telegramTest'))+'</button>')+
     '<button type="button" class="secondary-btn" id="telegramDisable">'+esc(t('telegramDisconnect'))+'</button></div></section>'
   : '<section class="telegram-settings"><strong>'+esc(t('telegramNotifications'))+'</strong><p>'+esc(t('telegramGuide'))+'</p><input id="telegramToken" type="password" autocomplete="off" placeholder="'+esc(t('telegramBotToken'))+'"><button type="button" class="action-btn" id="telegramConfigure">'+esc(t('telegramConnect'))+'</button></section>';
  panel.innerHTML='<div class="notification-panel-head"><strong>'+esc(t('notificationSettings'))+'</strong><a href="/?view=notifications">'+esc(t('notificationCenter'))+'</a><button type="button" id="notificationClose" aria-label="'+esc(state.language==='ko'?'알림 설정 닫기':'Close notification settings')+'">×</button></div>'+
  '<div class="notification-panel-body">'+guide+notificationOverviewMarkup()+
  '<div class="notice-push-wrap">'+pushStatusMarkup()+'</div>'+
  ((state.projectNotificationSettings||[]).length?'':telegram)+projectChannelSettingsMarkup()+
  (permission==='default'&&capability.canRequest?'<button type="button" class="action-btn notification-permission" id="notificationPermission">'+esc(t('allowBrowserNotifications'))+'</button>':'')+'</div>';

  const recipientMarkup=projectNotificationsView();
  panel.querySelector('.notification-panel-body')?.insertAdjacentHTML('beforeend',`<details class="center-project-settings"><summary>${esc(state.language==='ko'?'Telegram 수신처 연결':'Telegram recipient setup')}</summary>${recipientMarkup.includes('<section class="assigned-workload-section">')?recipientMarkup.slice(recipientMarkup.indexOf('<section class="assigned-workload-section">')):recipientMarkup}</details>`);
  if(panel.id==='notificationSettingsBody')panel.querySelector('.notification-panel-head')?.remove();
  bindCenterChannelSettings(panel);
  bindProjectRecipientControls();
  bindTelegramSettingsActions(panel);
  bindProjectNotificationDisclosures(panel);
  bindTelegramDeletionActions(panel);
  syncTelegramConnectionWatch();

  panel.querySelectorAll('[data-notification-setting]').forEach(input=>input.addEventListener('change',()=>{state.notificationSettings[input.dataset.notificationSetting]=input.checked;saveNotificationSettings();updateNotificationIndicator();renderNotificationPanel()}));
  panel.querySelectorAll('[data-telegram-kind]').forEach(input=>input.addEventListener('change',async()=>{try{const kinds={...state.telegramStatus.kinds,[input.dataset.telegramKind]:input.checked};await telegramAction('kinds',{kinds});renderNotificationPanel()}catch(e){alert(e.message)}}));
  $('#notificationClose')?.addEventListener('click',()=>{panel.classList.remove('open');restoreNotificationPanelFocus();});
  $('#notificationPermission')?.addEventListener('click',async()=>{try{await Notification.requestPermission();if(Notification.permission==='granted')await notificationWorker()}catch(_){alert(t('notificationPermissionError'))}updateNotificationIndicator();renderNotificationPanel()});
  $('#pushEnable')?.addEventListener('click',async()=>{try{await enableBackgroundPush()}catch(error){webPushFeedback=error.message}renderNotificationPanel()});
  $('#pushDisable')?.addEventListener('click',async()=>{try{await disableBackgroundPush()}catch(error){webPushFeedback=error.message}renderNotificationPanel()});
  $('#pushTest')?.addEventListener('click',async()=>{try{await testBackgroundPush()}catch(error){webPushFeedback=error.message}renderNotificationPanel()});
  $('#telegramConfigure')?.addEventListener('click',async()=>{const token=$('#telegramToken')?.value?.trim();if(!token)return;try{await telegramAction('configure',{token});renderNotificationPanel()}catch(e){alert(e.message)}});
  $('#telegramDiscover')?.addEventListener('click',async()=>{try{await telegramAction('discover');renderNotificationPanel()}catch(e){alert(e.message)}});
  $('#telegramTest')?.addEventListener('click',async()=>{try{await telegramAction('test');alert(t('notificationTestSent'))}catch(e){alert(e.message)}});
  const setAllTelegramKinds=async enabled=>{try{const kinds={};Object.keys(state.telegramStatus?.kinds||{}).forEach(kind=>kinds[kind]=enabled);await telegramAction('kinds',{kinds});renderNotificationPanel()}catch(e){alert(e.message)}};
  $('#telegramAllOn')?.addEventListener('click',()=>setAllTelegramKinds(true));
  $('#telegramAllOff')?.addEventListener('click',()=>setAllTelegramKinds(false));
  restoreNotificationSettings(panel,draft);
  updateTelegramSetupGuideDOM();
  $('#telegramDisable')?.addEventListener('click',async()=>{try{await clearTelegramSettings(state.project,false)}catch(e){alert(e.message)}});
  updateNotificationIndicator();
}
function saveOpenProjects() {
  localStorage.setItem('task-mecca-open-projects',JSON.stringify(state.openProjects));
}
function ensureOpenProject(path) {
  if(!path)return;
  if(!state.openProjects.includes(path)){ state.openProjects.push(path); saveOpenProjects(); }
}
function switchProject(path) {
  invalidateTaskDetailCache();
  closeTelegramSetupOnNavigation('backlog');
 clearCurrentUserAttention();
  if(!path)return;
  ensureOpenProject(path);
  state.project=path;
  state.lastProject=path;
  localStorage.setItem('task-mecca-last-project',path);
  state.backlog='';
  state.snapshot=null;
  state.listData=null;
  state.detailTask=null;
  state.contentRevision='';
  state.signalRevision='';
  state.pendingObservedRevision='';
  state.pendingContentUpdate=false;
  state.pendingContentReason='';
  state.loadError='';
  state.view='backlog';
  state.detail=null;
  state.listPage=1;
  state.selectedIndex=0;
  closeAttentionStream();
  localStorage.removeItem('task-mecca-backlog-folder');
  history.pushState({},'',`/?project=${encodeURIComponent(path)}&view=backlog`);
  const remembered=listPageCaches.get(listContextKey());
  if(remembered)state.listPage=remembered.current;
  render();
  refreshList();
  ensureAttentionStream();
  refreshVersionInfo(false);
}
function closeProjectSession(path) {
  state.openProjects=state.openProjects.filter(p=>p!==path);
  saveOpenProjects();
  if(state.project===path){
    const next=state.openProjects[0]||'';
    if(next){ switchProject(next); return; }
    state.project=''; state.snapshot=null; state.listData=null; state.detailTask=null; closeAttentionStream(); state.view='hub'; state.detail=null;
    history.pushState({},'','/?view=hub'); render(); refresh();
  } else render();
}
function renderBacklogPicker() {
  const picker = $('#backlogPicker');
  const data=currentProjectData();
  if (!picker || !data) return;
  const selection = data.backlog_selection || {};
  const candidates = selection.candidates || [];
  const selected = selection.selected || '';
  const selectedCandidate = candidates.find(c => c.path === selected);
  const autoLabel = selectedCandidate ? `${t('auto')} · ${selectedCandidate.name}` : t('auto');
  picker.innerHTML = `<option value="" ${state.backlog?'':'selected'}>${esc(autoLabel)}</option>` + candidates.map(c => {
    const stamp = c.latest_modified ? dateLabel(c.latest_modified) : '-';
    return `<option value="${esc(c.path)}" ${state.backlog===c.path?'selected':''}>${esc(c.name)} · ${c.record_count||0} · ${esc(stamp)}</option>`;
  }).join('');
  picker.disabled = candidates.length <= 1;
  picker.title = state.backlog ? `${t('manualMode')}: ${state.backlog}` : `${t('auto')}: ${selected || t('noBacklog')}`;
}

function backlogUrl() {
  const p=new URLSearchParams();
  if(!state.statusFilters.includes('all'))p.set('filter',state.statusFilters.join(','));
  if(state.tagFilters.length)p.set('tags',state.tagFilters.join(','));
  if(state.project)p.set('project',state.project);
  const qs=p.toString();
  return '/'+(qs?'?'+qs:'');
}
function setTagFilter(tag) {
  if(!tag)return;
  const next=state.tagFilters.includes(tag)?state.tagFilters.filter(x=>x!==tag):[...state.tagFilters,tag];
  state.tagFilters=next;
  state.view='backlog'; state.detail=null; state.selectedIndex=0; state.listPage=1;
  history.pushState({},'',backlogUrl());
  refreshList();
}
function clearTagFilters() {
  state.tagFilters=[]; state.listPage=1; state.selectedIndex=0;
  history.pushState({},'',backlogUrl()); refreshList();
}
function tagChip(tag,clickable=true) {
  return `<button type="button" class="tag-chip ${state.tagFilters.includes(tag)?'active':''}" ${clickable?`data-tag-filter="${esc(tag)}"`:''} title="${esc(tag)}">${esc(tag)}</button>`;
}
function setStatusFilter(key) {
  const allowed = ['all','ready','doing','hold','blocked','done'];
  if (!allowed.includes(key)) return;
  if (key === 'all') {
    state.statusFilters = ['all'];
  } else {
    let next = state.statusFilters.filter(x => x !== 'all');
    if (next.includes(key)) next = next.filter(x => x !== key);
    else next.push(key);
    state.statusFilters = next.length ? next : ['all'];
  }
  state.view = 'backlog';
  state.detail = null;
  state.selectedIndex = 0;
  state.listPage = 1;
  history.pushState({},'',backlogUrl());
  refreshList();
}
function resolveProjectContext() {
  if(state.project)return state.project;
  if(state.lastProject)return state.lastProject;
  if(state.openProjects.length)return state.openProjects[0];
  const projects=state.hub?.projects||[];
  return projects[0]?.path||'';
}
function openWebTerminal() {
  const project=state.project||resolveProjectContext();
  const params=new URLSearchParams();
  if(project)params.set('project',project);
  params.set('lang',state.language);
  location.href='/terminal'+(params.toString()?'?'+params.toString():'');
}
function navigateView(view) {
  closeTelegramSetupOnNavigation(view==='attention'?'notifications':view);
 if(view==='hub'||view==='release-notes')clearCurrentUserAttention();
  if(view==='release-notes'){
    state.project='';
    state.snapshot=null;
    state.listData=null;
    state.detailTask=null;
    closeAttentionStream();
    state.loadError='';
    state.view='release-notes';
    state.detail=null;
    state.projectMenuOpen=false;
    history.pushState({},'','/?view=release-notes');
    render();
    loadReleaseNotes(!state.releaseNotesLoaded);
    return;
  }
  if(view==='hub'){
    state.project='';
    state.snapshot=null;
    state.listData=null;
    state.detailTask=null;
    state.contentRevision='';
    state.contentStateSnapshot=[];
    state.pendingContentUpdate=false;
    state.pendingContentReason='';
    state.pendingContentChanges=[];
    closeAttentionStream();
    state.loadError='';
    state.view='hub';
    state.detail=null;
    state.projectMenuOpen=false;
    history.pushState({},'','/?view=hub');
    render();
    refresh();
    return;
  }
  if(view==='attention')view='notifications';
  if(view==='preview'){
    if(!devPreviewAvailable())return;
    state.project='';state.detail=null;state.detailTask=null;state.projectMenuOpen=false;
    closeAttentionStream();state.view='preview';
    history.pushState({},'','/?view=preview');
    render();void refreshPreviewData();return;
  }
  if(view==='storage'){
    state.view='storage';state.detail=null;state.detailTask=null;state.projectMenuOpen=false;
    history.pushState({},'','/?view=storage');
    render();void loadStorageManagement(true);return;
  }
  const needsProject=['backlog','workload','issues','manual'].includes(view);
  if(needsProject && !state.project){
    const project=resolveProjectContext();
    if(project){
      state.project=project;
      state.lastProject=project;
      localStorage.setItem('task-mecca-last-project',project);
      ensureOpenProject(project);
    }
  }
  state.view=view;
  if(view==='notifications')loadNotificationHistory();
  if(view==='issues')refreshDiagnostics();
  state.detail=null;
  state.selectedIndex=0;
  state.listPage=1;
  const params=new URLSearchParams();
  params.set('view',view);
  if(state.project)params.set('project',state.project);
  history.pushState({},'',`/?${params.toString()}`);
  state.detailTask=null;
  if(state.project)refreshVersionInfo(false);
  if(view==='backlog'){
    render();
    refreshList();
    ensureAttentionStream();
  } else if(needsProject){
    render();
    refresh();
  } else {
    render();
  }
}
function devPreviewAvailable(){return !state.previewIdentity&&state.executionTarget?.kind!=='pr'&&(state.versionInfo?.cli?.channel||state.hub?.cli?.channel||'')==='dev';}
// Project-level severity uses the same canonical user-intervention decisions
// already shown in Current notifications. Hub QuickCounts is intentionally
// file-only: never run a control-tower reconciliation just to paint the rail.
function sessionProjectStatus(counts={},hasUserDecision=false) {
  const critical=(counts.blocked||0)+(counts.error||0)+(counts.needs_user||0)+(counts.user_intervention||0);
  const warnings=(counts.attention||0)+(counts.needs_attention||0)+(counts.hold||0);
  return critical||hasUserDecision?'error':warnings?'warning':
    counts.working?'working':counts.ready?'registered':
    counts.done&&!counts.total_pending?'done':'unknown';
}
const sessionStatusDescriptions={error:'Error / User action / Blocked',warning:'Needs attention',working:'Working',registered:'Registered',done:'Done',unknown:'Unknown / Idle'};
function syncSessionAttentionSeverity(users=commonAttentionUsers()) {
  const byPath=new Map((state.hub?.projects||[]).map(p=>[p.path,p]));
  const criticalProjects=new Set(users.map(row=>row.project).filter(Boolean));
  (document.querySelectorAll?.('[data-session-project]')||[]).forEach(row=>{
    const path=row.dataset.sessionProject;
    const p=byPath.get(path)||{name:path.split(/[\\/]/).pop()||path,counts:{}};
    const status=sessionProjectStatus(p.counts||{},criticalProjects.has(path));
    if(row.classList.contains('session-state-'+status))return;
    for(const name of Object.keys(sessionStatusDescriptions))row.classList.remove('session-state-'+name);
    row.classList.add('session-state-'+status);
    const button=row.querySelector('.session-open');
    if(button){
      const hint=`${p.name} · ${path} · ${sessionStatusDescriptions[status]}`;
      button.title=hint;
      button.setAttribute('aria-label',hint);
    }
  });
}
function nav() {
  const c = currentProjectData()?.counts || {};
  const projects=state.hub?.projects||[];
  const byPath=new Map(projects.map(p=>[p.path,p]));
  if(state.project)ensureOpenProject(state.project);
  // Discovery is asynchronous and may temporarily omit projects. Only an
  // explicit close should remove a saved session; missing metadata uses the
  // path-based fallback below until the hub discovers the project again.
  const sessions=state.openProjects;
  const closed=projects.filter(p=>!sessions.includes(p.path));
  const criticalProjects=new Set(commonAttentionUsers().map(row=>row.project).filter(Boolean));
  const sessionRows=sessions.map((path,index)=>{
    const p=byPath.get(path)||{name:path.split(/[\\/]/).pop()||path,counts:{}};
    const pc=p.counts||{};
    const active=state.project===path && state.view!=='hub';
    const badge=(pc.working||0)+(pc.ready||0);
    const status=sessionProjectStatus(pc,criticalProjects.has(path));
    const initial=(Array.from(String(p.name||'?').trim())[0]||'?').toLocaleUpperCase();
    const projectHint=`${p.name} · ${path} · ${sessionStatusDescriptions[status]}`;
    const shortcut=index<9?String(index+1):'';
    const number=shortcut?`<span class="session-number" aria-hidden="true">${shortcut}</span>`:'';
    return `<div class="session-row session-state-${status} ${active?'active':''}" data-session-project="${esc(path)}"><button class="session-open" type="button" title="${esc(projectHint)}" aria-label="${esc(projectHint)}"${shortcut?` aria-keyshortcuts="${shortcut}"`: ''}><span class="session-marker" aria-hidden="true"><span class="session-initial" aria-hidden="true">${esc(initial)}</span>${number}</span><span class="session-name">${esc(p.name)}</span><span class="session-count">${badge||''}</span></button><button class="session-close" type="button" data-close-project="${esc(path)}" aria-label="Close ${esc(p.name)}" title="Close">×</button></div>`;
  }).join('');
  const menu=state.projectMenuOpen?`<div class="project-open-menu">${closed.length?closed.map(p=>`<button type="button" data-add-project="${esc(p.path)}"><span>${esc(p.name)}</span><small>${esc(p.path)}</small></button>`).join(''):'<div class="project-open-empty">No closed projects</div>'}</div>`:'';
  $('#stateNav').innerHTML =
    `<div class="sidebar-label">SYSTEM</div><button class="nav-item ${state.view==='hub'?'active':''}" id="hubNavBtn" type="button"><span class="nav-main"><span class="nav-icon">⌂</span><span class="nav-text">Global Hub</span></span></button><button class="nav-item ${state.view==='storage'?'active':''}" id="storageNavBtn" type="button"><span class="nav-main"><span class="nav-icon">▤</span><span class="nav-text">${esc(state.language==='ko'?'저장소 관리':'Storage management')}</span></span></button>${devPreviewAvailable()?`<button class="nav-item ${state.view==='preview'?'active':''}" id="previewNavBtn" type="button"><span class="nav-main"><span class="nav-icon" aria-hidden="true">⑂</span><span class="nav-text">Preview Builds</span></span></button>`:''}<div class="sidebar-label">BACKLOGS</div><div class="session-list">${sessionRows||'<div class="session-empty">No open backlogs</div>'}</div><button class="nav-item session-add" id="openProjectBtn" type="button"><span class="nav-main"><span class="nav-icon">＋</span><span class="nav-text">Open Project</span></span></button>${menu}`;
  const sidebarModes=[
    ['auto',state.language==='ko'?'자동':'Auto',state.language==='ko'?'마우스를 올리거나 포커스를 옮기면 임시로 펼침':'Temporarily expand on hover or focus'],
    ['expanded',state.language==='ko'?'펼침':'Expanded',state.language==='ko'?'항상 펼친 상태로 고정':'Keep the sidebar expanded'],
    ['compact',state.language==='ko'?'최소화':'Compact',state.language==='ko'?'항상 최소화된 상태로 고정':'Keep the sidebar compact']
  ];
  const modeSelector=document.createElement('div');
  modeSelector.className='sidebar-mode-selector';
  modeSelector.dataset.mode=state.sidebarMode;
  modeSelector.setAttribute('role','group');
  modeSelector.setAttribute('aria-label',state.language==='ko'?'사이드바 표시 방식':'Sidebar display mode');
  modeSelector.innerHTML=sidebarModes.map(([mode,label,description])=>`<button type="button" class="sidebar-mode-option theme-btn ${state.sidebarMode===mode?'active':''}" data-sidebar-mode="${mode}" aria-pressed="${state.sidebarMode===mode}" aria-label="${esc(label)}: ${esc(description)}" title="${esc(description)}">${esc(label)}</button>`).join('');
  $('#stateNav').prepend(modeSelector);
  modeSelector.querySelectorAll('[data-sidebar-mode]').forEach(button=>button.addEventListener('click',()=>{setSidebarMode(button.dataset.sidebarMode);render()}));
  $('#workloadCount').textContent = (state.snapshot?.workload?.agents || []).length || '';
  updateDiagnosticNavigation();
  document.querySelectorAll('[data-session-project]').forEach(row=>row.querySelector('.session-open')?.addEventListener('click',()=>switchProject(row.dataset.sessionProject)));
  document.querySelectorAll('[data-close-project]').forEach(btn=>btn.addEventListener('click',e=>{e.stopPropagation();closeProjectSession(btn.dataset.closeProject)}));
  document.querySelectorAll('[data-add-project]').forEach(btn=>btn.addEventListener('click',()=>{state.projectMenuOpen=false;switchProject(btn.dataset.addProject)}));
  $('#openProjectBtn')?.addEventListener('click',()=>{state.projectMenuOpen=!state.projectMenuOpen;render()});
  $('#hubNavBtn')?.addEventListener('click',()=>navigateView('hub'));
  $('#storageNavBtn')?.addEventListener('click',()=>navigateView('storage'));
  $('#previewNavBtn')?.addEventListener('click',()=>navigateView('preview'));
  $('#terminalNavBtn')?.addEventListener('click',openWebTerminal);
  document.querySelectorAll('[data-view]').forEach(b => {
    b.classList.toggle('active', state.view === b.dataset.view);
    b.onclick = () => navigateView(b.dataset.view);
  });
  renderReleaseNotesBadge();
}



function previewIdentityFromHealth(payload){
  const number=Number(payload?.preview_pr),sha=String(payload?.preview_sha||'');
  const parent=String(payload?.preview_parent_url||'');
  const port=Number(parent.match(/^http:\/\/(?:127\.0\.0\.1|localhost):([1-9]\d{0,4})$/)?.[1]||0);
  if(payload?.preview_mode!==true||!Number.isSafeInteger(number)||number<1||
    !/^[a-f0-9]{40}$/.test(sha)||port<1||port>65535)return null;
  return {number,sha,parent};
}
async function loadPreviewIdentity(){
  try{
    const r=await fetch('/api/health',{cache:'no-store'});
    if(!r.ok)return;
    const health=await r.json();
    if(health.boot_id)state.webBootID=String(health.boot_id);
    const identity=previewIdentityFromHealth(health);
    if(!identity)return;
    state.previewIdentity=identity;
    const banner=$('#previewIdentityBanner');
    if(!banner)return;
    const ko=state.language==='ko';
    const base=identity.parent+'/?view=preview';
    banner.innerHTML='<div class="preview-identity-copy"><strong>PREVIEW · PR #'+identity.number+' · '+esc(identity.sha.slice(0,10))+'</strong>'+
      '<span>'+esc(ko?'별도 테스트 프로젝트를 사용하지만, 현재 사용자와 동일한 OS 권한으로 실행 중입니다.':'Separate test project; process still shares your OS account permissions.')+'</span></div>'+
      '<div class="preview-identity-actions">'+
      '<a class="action-btn secondary" href="'+esc(base)+'">'+(ko?'Dev로 돌아가기':'Back to Dev')+'</a>'+
      '<a class="action-btn secondary danger-action" href="'+esc(base+'&stop_preview='+identity.number)+'">'+(ko?'Preview 종료':'Stop Preview')+'</a></div>';
    banner.hidden=false;
    document.title='PREVIEW · PR #'+identity.number+' · Task Mecca';
    nav();
  }catch(_){}
}
async function maybeConfirmPreviewStop(){
  // Historical Preview tabs can still request cleanup after the new
  // environment-switch UI has replaced the child-process launcher.
  const params=new URLSearchParams(location.search),raw=params.get('stop_preview');
  if(!raw||!devPreviewAvailable())return;
  params.delete('stop_preview');
  history.replaceState({},'','/?'+params.toString());
  const number=Number(raw);
  if(!Number.isSafeInteger(number)||number<1)return;
  if(!window.confirm(state.language==='ko'?'이전 PR #'+number+' Preview 인스턴스를 종료하시겠습니까?':'Stop legacy Preview #'+number+'?'))return;
  try{
    const response=await fetch('/api/preview/stop',{method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({number})});
    const payload=await response.json();
    if(!response.ok)throw Error(payload.error||'Stop failed');
    state.previewMessage=state.language==='ko'?'이전 Preview 종료 완료':'Legacy Preview stopped';
    await refreshPreviewInstances();
  }catch(e){state.previewError=String(e?.message||e)}
  if(state.view==='preview')render();
}

function previewCaption(value){
  if(!value)return '-';
  const date=new Date(value);
  return Number.isNaN(date.getTime())?String(value):date.toLocaleString(state.language==='ko'?'ko-KR':'en-US');
}
function previewLookupError(body,status){
  const ko=state.language==='ko',code=String(body?.error_code||'');
  const messages={
    github_authentication:ko?'GitHub 인증을 확인해 주세요. 기존 gh 로그인이나 지정된 인증 정보를 확인한 뒤 다시 조회하세요.':'Check the existing gh login or configured credential, then refresh.',
    github_rate_limited:ko?'GitHub 요청 한도에 도달했습니다. 한도가 풀린 뒤 목록을 다시 조회하세요.':'GitHub request limit reached. Refresh after the limit resets.',
    github_access_denied:ko?'GitHub 조회 권한이 없습니다. 저장소와 Actions 읽기 권한을 확인해 주세요.':'Check repository and Actions read permissions.',
    github_not_accessible:ko?'GitHub 저장소 또는 workflow에 접근할 수 없습니다.':'The GitHub repository or workflow is not accessible.'
  };
  return messages[code]||(ko?'PR 빌드를 조회하지 못했습니다. 목록을 다시 조회해 주세요.':'PR build lookup failed. Refresh the list.');
}
function previewBuildsView(){
  const ko=state.language==='ko',dev=devPreviewAvailable();
  const current=state.executionTarget||{kind:'dev'};
  const header='<div class="pr-environment-heading"><div class="page-head pr-environment-head">'+
    '<div class="pr-environment-title"><div class="eyebrow">DEV WORKSPACE</div><h1>'+(ko?'PR 실행 환경':'PR Environments')+'</h1></div>'+
    '<button class="action-btn secondary pr-environment-refresh" id="previewReloadBtn" type="button" '+
    'aria-label="'+(ko?'PR 목록 새로고침':'Refresh PR list')+'" '+(state.previewLoading?'disabled':'')+'>'+
    '<span class="pr-refresh-long">'+(ko?'목록 새로고침':'Refresh list')+'</span>'+
    '<span class="pr-refresh-short">'+(ko?'새로고침':'Refresh')+'</span></button></div>'+
    '<p class="summary pr-environment-summary">'+
    (ko?'기존 Dev 설치를 선택한 PR의 정확한 커밋으로 전환합니다. 기존 프로젝트와 관제 기능이 그대로 실행됩니다.':'Switch the installed Dev app to a pinned PR commit. Existing projects and monitoring continue under that code.')+
    '</p></div>';
  if(!dev)return header+'<div class="empty">'+(ko?'PR 환경 전환은 Dev에서만 가능합니다.':'PR switching is available only from Dev.')+'</div>';
  const search=String(state.previewSearch||'').toLowerCase().trim();
  const visible=[...(state.previewBuilds||[])].filter(item=>{
    if(search&&![item.number,item.title,item.branch,item.head_sha].join(' ').toLowerCase().includes(search))return false;
    if(state.previewFilter==='success')return item.build_status==='success';
    if(state.previewFilter==='failed')return ['failure','expired','unavailable','blocked'].includes(item.build_status);
    return true;
  });
  const status={none:ko?'빌드 없음':'No build',queued:ko?'대기 중':'Queued',in_progress:ko?'빌드 중':'Building',
    success:ko?'빌드 성공':'Built',failure:ko?'빌드 실패':'Failed',expired:ko?'만료':'Expired',
    unavailable:ko?'조회 실패':'Unavailable',blocked:ko?'차단':'Blocked'};
  const rows=visible.map(item=>{
    const number=Number(item.number),sha=String(item.head_sha||'');
    const valid=/^[a-f0-9]{40}$/.test(sha);
    const available=item.build_status==='success'&&valid&&state.executionSwitchSupported&&!state.previewActionBusy&&!state.previewError&&!state.previewLoading;
    const rebuildable=['none','failure','expired','unavailable'].includes(item.build_status)&&valid&&!state.previewActionBusy&&!state.previewError&&!state.previewLoading;
    const prLink=/^https:\/\/github\.com\/silverkhan\/TaskMecca\/pull\/\d+$/.test(String(item.url||''))
      ?'<a href="'+esc(item.url)+'" target="_blank" rel="noopener noreferrer">PR #'+number+'</a>':'PR #'+number;
    return '<article class="preview-build-row" data-preview-pr="'+number+'">'+
      '<div class="preview-build-info"><div class="preview-build-title"><strong>'+prLink+' · '+esc(item.title||'-')+'</strong></div>'+
      '<div class="preview-build-meta"><span>'+esc(item.branch||'-')+'</span><code>'+esc(sha.slice(0,10))+'</code>'+
      '<span>'+esc(previewCaption(item.build_finished_at||item.updated_at))+'</span></div>'+
      '<div class="preview-build-status"><span class="badge '+(item.build_status==='success'?'ok':'')+'">'+esc(status[item.build_status]||item.build_status||'-')+'</span></div></div>'+
      '<div class="preview-build-actions"><button type="button" class="action-btn" data-pr-switch="'+number+'" '+(available?'':'disabled')+'>'+
      (state.previewActionBusy===number?(ko?'처리 중…':'Working…'):(ko?'이 PR로 전환':'Switch to PR'))+'</button>'+
      (['none','failure','expired','unavailable'].includes(item.build_status)?
      '<button type="button" class="action-btn secondary" data-pr-rebuild="'+number+'" '+(rebuildable?'':'disabled')+'>'+
      (state.previewActionBusy===number?(ko?'빌드 요청 중…':'Requesting…'):(ko?'빌드 생성':'Create build'))+'</button>':'')+
      '</div></article>';
  }).join('');
  return header+
    '<div class="timing-note"><strong>'+(ko?'전체 환경 전환':'Full environment switch')+'</strong><span>'+
    esc(ko?'동시에 실행되는 별도의 Preview 프로세스는 생성하지 않습니다. 설치된 실행 파일을 교체하고 웹을 재시작합니다. PR 코드는 현재 사용자 권한으로 실행됩니다. 신뢰된 PR만 선택하세요.':'No extra Preview process is started. The installed executable is replaced and Web restarts. Only run code you trust under your OS user permissions.')+
    '</span></div>'+
    '<p class="timing-note">'+esc(ko?'과거 PR은 복귀 프로토콜을 지원하지 않을 수 있습니다. 빌드 성공만으로 PR 전환 가능성이 보장되지는 않습니다.':'Legacy PR code may lack the Dev return protocol. A successful build alone does not authorize execution.')+
    ' <a href="https://github.com/silverkhan/TaskMecca/actions/workflows/go-artifacts.yml" target="_blank" rel="noopener noreferrer">'+
    esc(ko?'GitHub Actions에서 직접 빌드':'Build manually in GitHub Actions')+'</a></p>'+
    (!state.executionSwitchSupported?'<p class="load-error">'+esc(ko?'Windows PR 전환은 안전한 재시작 절차가 검증될 때까지 사용할 수 없습니다.':'PR switching on Windows is disabled until staged restart verification is completed.')+'</p>':'')+
    '<div class="preview-build-tools"><input id="previewSearch" type="search" autocomplete="off" placeholder="'+(ko?'PR 번호, 제목, 브랜치 검색':'Search PR')+'" value="'+esc(state.previewSearch)+'"/>'+
    '<div class="preview-build-filters">'+[['all',ko?'전체':'All'],['success',ko?'빌드 성공':'Built'],['failed',ko?'오류·만료':'Errors']].map(([value,label])=>
      '<button type="button" class="action-btn secondary '+(state.previewFilter===value?'active':'')+'" data-preview-filter="'+value+'">'+label+'</button>').join('')+
    '</div></div>'+
    (state.previewError?'<div class="load-error" role="alert">'+esc(state.previewError)+'</div>':'')+
    (state.previewError&&state.previewLoaded?'<p class="timing-note" role="status">'+esc(ko?'마지막으로 불러온 목록입니다. 다시 조회하기 전에는 PR로 전환할 수 없습니다.':'This is the last loaded list. Refresh successfully before switching.')+'</p>':'')+
    (state.previewMessage?'<p class="timing-note" role="status">'+esc(state.previewMessage)+'</p>':'')+
    (state.previewLoading&&!state.previewLoaded?'<div class="loading">'+(ko?'PR 빌드 조회 중…':'Loading builds…')+'</div>':
    '<div class="preview-build-list">'+(rows||(state.previewError?'<p role="status">'+(ko?'조회에 실패해 빌드 유무를 확인할 수 없습니다.':'The lookup failed; build availability is unknown.')+'</p>':'<div class="empty">'+(ko?'표시할 PR이 없습니다.':'No matching PR builds.')+'</div>'))+'</div>');
}
// Local process state is independent from GitHub build metadata.
function applyPreviewInstance(instance){
  if(!instance||!Number.isSafeInteger(Number(instance.pr_number))||Number(instance.pr_number)<1)return;
  const number=Number(instance.pr_number);
  state.previewInstanceEpoch=(state.previewInstanceEpoch||0)+1;
  state.previewInstances=(state.previewInstances||[]).filter(item=>Number(item.pr_number)!==number).concat([instance]);
  if(state.view==='preview')render();
}
async function refreshPreviewInstances(){
  if(state.previewInstancesRefreshing||state.previewActionBusy)return;
  state.previewInstancesRefreshing=true;
  const epoch=state.previewInstanceEpoch||0;
  try{
    const response=await fetch('/api/preview/instances',{cache:'no-store'});
    if(!response.ok)throw Error('Preview instances HTTP '+response.status);
    const payload=await response.json();
    if(epoch!==(state.previewInstanceEpoch||0))return;
    const next=Array.isArray(payload.instances)?payload.instances:[];
    const changed=JSON.stringify(next)!==JSON.stringify(state.previewInstances||[]);
    state.previewInstances=next;
    state.previewInstancesError='';
    // Polling must not steal focus from PR search or unnecessarily repaint.
    if(changed&&state.view==='preview')render();
  }catch(error){
    state.previewInstancesError=String(error?.message||error);
  }finally{state.previewInstancesRefreshing=false}
}
async function refreshPreviewData(){
  if(state.previewLoading)return;
  state.previewLoading=true;
  const epoch=state.previewInstanceEpoch||0;
  if(state.view==='preview')render();
  try{
    const [builds,instances]=await Promise.all([
      fetch('/api/preview/builds?limit=30',{cache:'no-store'}),
      fetch('/api/preview/instances',{cache:'no-store'})
    ]);
    const [buildBody,instanceBody]=await Promise.all([builds.json(),instances.json()]);
    if(!builds.ok||!instances.ok)throw Error(previewLookupError(!builds.ok?buildBody:instanceBody,!builds.ok?builds.status:instances.status));
    if(!Array.isArray(buildBody.builds))throw Error(previewLookupError({},builds.status));
    state.previewBuilds=Array.isArray(buildBody.builds)?buildBody.builds:[];
    // Ignore a stale instance GET that started before Stop/Start completed.
    if(epoch===(state.previewInstanceEpoch||0)){
      state.previewInstances=Array.isArray(instanceBody.instances)?instanceBody.instances:[];
    }
    state.previewLoaded=true;
    state.previewError='';
  }catch(error){
    state.previewError=String(error?.message||error);
  }finally{
    state.previewLoading=false;
    if(state.view==='preview')render();
  }
}
async function currentEnvironmentBoot(){
  try{
    const response=await fetch('/api/health',{cache:'no-store'});
    if(!response.ok)return '';
    const body=await response.json();
    return body.boot_id||'';
  }catch(_){return ''}
}
async function waitForEnvironmentRestart(previousBoot,kind,sha){
  const started=Date.now();
  while(Date.now()-started<45000){
    try{
      const response=await fetch('/api/health?env_wait='+Date.now(),{cache:'no-store'});
      if(response.ok){
        const body=await response.json(),target=body.execution_target;
        if(body.boot_id&&(!previousBoot||body.boot_id!==previousBoot)&&
          target?.kind===kind&&(kind!=='pr'||target.head_sha===sha)){
          location.reload();
          return true;
        }
      }
    }catch(_){}
    await new Promise(resolve=>setTimeout(resolve,600));
  }
  throw Error('Web restart/PR identity not confirmed. Check task-mecca web status and logs.');
}
async function refreshExecutionTarget(){
  try{
    const response=await fetch('/api/environment',{cache:'no-store'});
    if(!response.ok)return;
    const payload=await response.json();
    state.executionTarget=payload.target||null;
    state.executionSwitchSupported=payload.switch_supported!==false;
    state.executionSwitchOS=payload.os||'';
    const banner=$('#prExecutionBanner'),target=state.executionTarget;
    if(banner){
      banner.hidden=target?.kind!=='pr';
      if(target?.kind==='pr'){
        banner.innerHTML='<strong>PR #'+Number(target.pr_number)+' · '+esc(String(target.head_sha||'').slice(0,10))+'</strong> · '+
          esc(state.language==='ko'?'전체 실행 환경':'Full execution environment')+
          ' <button id="prReturnDev" type="button" class="action-btn secondary">'+esc(state.language==='ko'?'Dev 복귀':'Return to Dev')+'</button>';
        $('#prReturnDev')?.addEventListener('click',()=>{void returnToPinnedDev().catch(e=>alert(String(e?.message||e)))});
      }
    }
  }catch(_){}
}
async function rebuildPRArtifact(number){
  if(state.previewActionBusy||!devPreviewAvailable())return;
  const item=state.previewBuilds.find(row=>Number(row.number)===number);
  if(!item||!['none','failure','expired','unavailable'].includes(item.build_status)||
    !/^[a-f0-9]{40}$/.test(String(item.head_sha||'')))return;
  const ko=state.language==='ko';
  if(!window.confirm(ko
    ?'PR #'+number+'의 현재 SHA '+item.head_sha.slice(0,10)+'를 GitHub Actions에서 다시 빌드할까요?\n이 요청은 PR 코드를 실행하지 않고 CI 빌드만 시작합니다.'
    :'Request a GitHub Actions build for PR #'+number+' at '+item.head_sha.slice(0,10)+'? No PR code runs on this machine.'))return;
  state.previewActionBusy=number;
  state.previewMessage='';state.previewError='';render();
  try{
    const response=await fetch('/api/preview/rebuild',{method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({number,sha:item.head_sha})});
    const payload=await response.json();
    if(!response.ok)throw Error(payload.error||'PR build request failed');
    state.previewMessage=ko?'PR #'+number+' 빌드를 GitHub Actions에 요청했습니다. 잠시 후 목록을 새로고침하여 확인하세요.':
      'GitHub Actions build queued for PR #'+number+'. Refresh to check progress.';
    await refreshPreviewData();
  }catch(error){
    state.previewError=String(error?.message||error);
  }finally{state.previewActionBusy=0;render()}
}
async function executePRSwitch(number){
  if(state.previewActionBusy||!devPreviewAvailable())return;
  const item=state.previewBuilds.find(row=>Number(row.number)===number);
  if(!item||item.build_status!=='success'||!/^[a-f0-9]{40}$/.test(String(item.head_sha||'')))return;
  const ko=state.language==='ko';
  const warning=ko
    ?'PR #'+number+' ('+item.head_sha.slice(0,10)+')로 전체 실행 환경을 전환합니다.\n\n기존 프로젝트, Hook, 워크로드 감시, Telegram 알림이 이 PR 코드로 실행됩니다. Dev 바이너리는 복귀용으로 보관하지만 PR의 데이터 변경은 자동으로 되돌릴 수 없습니다.\n\n외부 또는 신뢰하지 않는 PR 코드는 실행하지 마세요. 로컬 컴퓨터에서 진행하시겠습니까?'
    :'Switch the entire installation to PR #'+number+' ('+item.head_sha.slice(0,10)+')?\n\nMonitoring, Hooks, projects and notifications run under that code. Restoring Dev does not undo PR data changes.\n\nOnly run trusted PR code on the local computer.';
  if(!window.confirm(warning))return;
  const oldBoot=await currentEnvironmentBoot();
  state.previewActionBusy=number;state.previewMessage='';state.previewError='';render();
  try{
    const response=await fetch('/api/environment/enter-pr',{method:'POST',
      headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
      body:JSON.stringify({number,sha:item.head_sha,approve:true})});
    const payload=await response.json();
    if(!response.ok)throw Error(payload.error||'PR switch failed');
    state.previewMessage=ko?'PR 실행 파일을 적용했습니다. 웹 재시작을 확인합니다.':'PR installed. Checking Web restart.';
    render();
    await waitForEnvironmentRestart(oldBoot,'pr',item.head_sha);
  }catch(error){
    state.previewError=String(error?.message||error);
  }finally{state.previewActionBusy=0;render()}
}
async function returnToPinnedDev(){
  const target=state.executionTarget;
  if(!target||target.kind!=='pr')return;
  const ko=state.language==='ko';
  if(!window.confirm(ko?'PR #'+target.pr_number+'에서 진입 직전 Dev 버전으로 복귀하시겠습니까? PR 실행 중 변경된 프로젝트 데이터는 자동 복원되지 않습니다.':'Restore the exact Dev version from before this PR? Project data changes are not reverted.'))return;
  const oldBoot=await currentEnvironmentBoot();
  const response=await fetch('/api/environment/return-dev',{method:'POST',
    headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
    body:JSON.stringify({approve:true})});
  const payload=await response.json();
  if(!response.ok)throw Error(payload.error||'Dev restore failed');
  await waitForEnvironmentRestart(oldBoot,'dev','');
}
function bindPreviewBuildsActions(){
  $('#previewReloadBtn')?.addEventListener('click',()=>refreshPreviewData());
  $('#previewSearch')?.addEventListener('input',event=>{
    const value=event.target.value,pos=event.target.selectionStart;
    state.previewSearch=value;render();
    const next=$('#previewSearch');next?.focus({preventScroll:true});
    if(pos!=null)next?.setSelectionRange(pos,pos);
  });
  document.querySelectorAll('[data-preview-filter]').forEach(button=>button.addEventListener('click',()=>{
    state.previewFilter=button.dataset.previewFilter;render();
  }));
  document.querySelectorAll('[data-pr-switch]').forEach(button=>button.addEventListener('click',()=>{
    void executePRSwitch(Number(button.dataset.prSwitch));
  }));
  document.querySelectorAll('[data-pr-rebuild]').forEach(button=>button.addEventListener('click',()=>{
    void rebuildPRArtifact(Number(button.dataset.prRebuild));
  }));
}

function releaseNotesView() {
  const head='<div class="page-head"><div><div class="eyebrow">TASK MECCA</div><h1>'+esc(t('releaseNotes'))+'</h1><p class="summary">'+esc(t('releaseNotesIntro'))+'</p></div></div>';
  if(state.releaseNotesLoading&&!state.releaseNotes.length)return head+'<div class="loading">'+esc(t('releaseNotesLoading'))+'</div>';
  if(state.releaseNotesLoaded&&!state.releaseNotes.length)return head+'<div class="empty">'+esc(t('releaseNoEntries'))+'</div>';

  let previousYear='';
  const rows=state.releaseNotes.map((item,index)=>{
    const year=String(item.date||'').slice(0,4)||'—';
    const yearHead=year!==previousYear?'<h2 class="release-year">'+esc(year)+'</h2>':'';
    previousYear=year;
    const expanded=state.releaseNoteExpanded===item.version;
    const detail=expanded?state.releaseNoteDetails[item.version]:null;
    const latest=index===0?'<span class="badge">'+esc(t('releaseNotesLatest'))+'</span>':'';
    const unread=releaseNoteUnread(item.version)?'<span class="badge warn">'+esc(t('releaseNotesNew'))+'</span>':'';
    const migration=item.migration?.required?'<span class="release-flag important">'+esc(t('releaseMigrationRequired'))+'</span>':'';
    const detailHTML=expanded?'<div class="release-history-detail">'+(detail?releaseNoteDetailMarkup(detail):'<div class="loading">'+esc(t('releaseNotesLoading'))+'</div>')+(releaseNoteUnread(item.version)&&detail?'<div class="release-read-row"><span>'+esc(t('releaseUnreadNotice'))+'</span><button type="button" class="action-btn secondary" data-release-confirm="'+esc(item.version)+'">'+esc(t('releaseMarkRead'))+'</button></div>':'')+'</div>':'';
    return yearHead+'<article class="release-history-item '+(expanded?'expanded':'')+'">'+
      '<button type="button" class="release-history-toggle" data-release-version="'+esc(item.version)+'" aria-expanded="'+(expanded?'true':'false')+'">'+
        '<span class="release-history-version"><strong>v'+esc(item.version)+'</strong><small>'+esc(item.date||'')+'</small></span>'+
        '<span class="release-history-summary">'+esc(releaseLocalized(item.summary))+'</span>'+
        '<span class="release-history-badges">'+latest+unread+migration+'</span>'+
        '<span class="release-history-chevron">'+(expanded?'−':'+')+'</span>'+
      '</button>'+detailHTML+'</article>';
  }).join('');
  const more=state.releaseNotesHasMore?'<div class="release-more"><button type="button" class="action-btn secondary" id="releaseNotesMore" '+(state.releaseNotesLoading?'disabled':'')+'>'+esc(t('releaseNotesMore'))+'</button></div>':'';
  return head+'<div class="release-history">'+rows+'</div>'+more;
}
function bindReleaseNotesActions() {
  document.querySelectorAll('[data-release-version]').forEach(btn=>btn.addEventListener('click',async()=>{
    const version=btn.dataset.releaseVersion;
    if(state.releaseNoteExpanded===version){
      state.releaseNoteExpanded='';
      render();
      return;
    }
    state.releaseNoteExpanded=version;
    render();
    await loadReleaseNoteDetail(version);
    if(state.view==='release-notes'&&state.releaseNoteExpanded===version)render();
  }));
  document.querySelectorAll('[data-release-confirm]').forEach(btn=>btn.addEventListener('click',e=>{
    e.stopPropagation();
    markReleaseNoteSeen(btn.dataset.releaseConfirm);
  }));
  $('#releaseNotesMore')?.addEventListener('click',()=>loadReleaseNotes(false));
}

const channelGesture={phase:'first',taps:[],firstBatchAt:0,secondStartedAt:0};
let frameworkSyncDismissedFor='';
function resetChannelGesture(seedTime=0) {
  channelGesture.phase='first';
  channelGesture.taps=seedTime?[seedTime]:[];
  channelGesture.firstBatchAt=0;
  channelGesture.secondStartedAt=0;
}
function recordChannelGestureTap() {
  const now=performance.now();
  if(channelGesture.phase==='quiet'){
    const waited=now-channelGesture.firstBatchAt;
    if(waited<3000)return;
    if(waited>5000){resetChannelGesture(now);return}
    channelGesture.phase='second';
    channelGesture.taps=[now];
    channelGesture.secondStartedAt=now;
    return;
  }
  if(channelGesture.phase==='second'){
    if(now-channelGesture.secondStartedAt>3000){resetChannelGesture(now);return}
    channelGesture.taps.push(now);
    if(channelGesture.taps.length>=5){
      resetChannelGesture();
      showChannelSwitchModal();
    }
    return;
  }
  channelGesture.taps=channelGesture.taps.filter(at=>now-at<=3000);
  channelGesture.taps.push(now);
  if(channelGesture.taps.length>=5){
    channelGesture.phase='quiet';
    channelGesture.taps=[];
    channelGesture.firstBatchAt=now;
  }
}
function channelLabel(channel) {
  return channel==='dev'?t('channelDev'):t('channelStable');
}
function savePendingFrameworkSync(body) {
  const rows=Array.isArray(body?.framework_sync)?body.framework_sync:[];
  if(!rows.length){
    localStorage.removeItem('task-mecca-pending-framework-sync-v1');
    return;
  }
  localStorage.setItem('task-mecca-pending-framework-sync-v1',JSON.stringify({
    target_channel:body.channel||'',
    target_version:body.to||'',
    projects:rows
  }));
}
function readPendingFrameworkSync() {
  try{
    const value=JSON.parse(localStorage.getItem('task-mecca-pending-framework-sync-v1')||'null');
    return value&&Array.isArray(value.projects)?value:null;
  }catch(_){ return null; }
}
async function showChannelSwitchModal() {
  document.querySelector('.channel-switch-overlay')?.remove();
  let options=null;
  try{
    const r=await fetch('/api/channel-options',{cache:'no-store'});
    const body=await r.json();
    if(!r.ok)throw new Error(body.error||'Channel lookup failed');
    options=body;
  }catch(e){
    alert(String(e?.message||e));
    return;
  }
  if(options.execution_target?.kind==='pr'){
    if(!window.confirm(state.language==='ko'
      ?'PR #'+options.execution_target.pr_number+'에서 Dev로 복귀하시겠습니까?':'Return to pinned Dev from the active PR?'))return;
    try{await returnToPinnedDev()}catch(e){alert(String(e?.message||e))}
    return;
  }
  const current=options.current_channel||'stable';
  const target=current==='dev'?'stable':'dev';
  const targetInfo=options[target]||{};
  const targetVersion=targetInfo.version||'';
  const syncRows=Array.isArray(targetInfo.framework_sync)?targetInfo.framework_sync:[];
  const unavailable=!targetVersion||targetInfo.error||options.environment_override;
  const overlay=document.createElement('div');
  overlay.className='channel-switch-overlay';
  const notice=target==='dev'?t('channelDevWarning'):t('channelStableNotice');
  const errorText=options.environment_override?'TASK_MECCA_CHANNEL environment override':(targetInfo.error||t('channelSwitchUnavailable'));
  const syncPreview=syncRows.length?'<div class="channel-sync-preview">'+esc(t('frameworkSyncPreview',{n:syncRows.length,channel:channelLabel(target)}))+
    '<div class="channel-sync-projects">'+syncRows.map(row=>'<span>'+esc(row.name||row.path||'-')+' · '+esc(row.from_version||'-')+' → '+esc(row.to_version||targetVersion)+'</span>').join('')+'</div></div>':'';
  overlay.innerHTML='<div class="channel-switch-modal" role="dialog" aria-modal="true" aria-labelledby="channelSwitchTitle">'+
    '<div class="eyebrow">TASK MECCA</div><h2 id="channelSwitchTitle">'+esc(t('channelSwitchTitle'))+'</h2>'+
    '<div class="channel-switch-grid"><div><span>'+esc(t('channelCurrent'))+'</span><strong>'+esc(channelLabel(current))+' · '+esc(options.current_version||'-')+'</strong></div>'+
    '<div class="channel-switch-arrow">→</div><div><span>'+esc(t('channelTarget'))+'</span><strong>'+esc(channelLabel(target))+' · '+esc(targetVersion||'-')+'</strong></div></div>'+
    '<p class="channel-switch-note">'+esc(unavailable?errorText:notice)+'</p>'+syncPreview+
    '<div class="channel-switch-actions"><button type="button" class="action-btn secondary" data-channel-cancel>'+esc(t('channelSwitchCancel'))+'</button>'+
    '<button type="button" class="action-btn" data-channel-confirm '+(unavailable?'disabled':'')+'>'+esc(t('channelSwitchAction',{channel:channelLabel(target)}))+'</button></div></div>';
  document.body.appendChild(overlay);
  const close=()=>overlay.remove();
  overlay.querySelector('[data-channel-cancel]')?.addEventListener('click',close);
  overlay.addEventListener('click',e=>{if(e.target===overlay)close();});
  overlay.querySelector('[data-channel-confirm]')?.addEventListener('click',async e=>{
    const button=e.currentTarget;
    button.disabled=true;
    button.textContent=t('channelSwitching');
    try{
      const r=await fetch('/api/channel-switch',{method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},body:JSON.stringify({channel:target})});
      const body=await r.json();
      if(!r.ok)throw new Error(body.error||'Channel switch failed');
      savePendingFrameworkSync(body);
      if(body.restart_required&&body.to){
        overlay.innerHTML='<div class="channel-switch-modal channel-switch-progress"><div class="upgrade-spinner"></div><h2>'+esc(channelLabel(target))+' · '+esc(body.to)+'</h2><p>'+esc(t('channelSwitchRestart'))+'</p></div>';
        await waitForRestartedWeb(body.to);
        return;
      }
      close();
      await refreshVersionInfo(true);
      await refreshHub(true);
      render();
      maybeShowPendingFrameworkSync();
    }catch(err){
      alert(String(err?.message||err));
      button.disabled=false;
      button.textContent=t('channelSwitchAction',{channel:channelLabel(target)});
    }
  });
}
function bindChannelGesture() {
  const mark=$('#channelSwitchMark');
  if(mark&&!mark.dataset.channelGestureBound){
    mark.dataset.channelGestureBound='1';
    mark.addEventListener('click',recordChannelGestureTap);
  }
}
async function maybeShowPendingFrameworkSync() {
  const pending=readPendingFrameworkSync();
  if(!pending||!pending.projects.length)return;
  if(document.querySelector('.framework-sync-overlay'))return;
  const cli=state.versionInfo?.cli||state.hub?.cli||{};
  if(normalizedVersion(cli.current)!==normalizedVersion(pending.target_version))return;
  if((cli.channel||'stable')!==(pending.target_channel||'stable'))return;
  if(frameworkSyncDismissedFor===pending.target_version)return;

  let projects=pending.projects;
  try{
    const hub=await refreshHub(true);
    const currentByPath=new Map((hub?.projects||[]).map(row=>[row.path,row.framework_version]));
    projects=projects.filter(row=>normalizedVersion(currentByPath.get(row.path))!==normalizedVersion(pending.target_version));
  }catch(_){}
  if(!projects.length){
    localStorage.removeItem('task-mecca-pending-framework-sync-v1');
    return;
  }

  const targetChannel=pending.target_channel||'stable';
  const overlay=document.createElement('div');
  overlay.className='framework-sync-overlay';
  const intro=targetChannel==='stable'?t('frameworkSyncStableIntro'):t('frameworkSyncIntro');
  overlay.innerHTML='<div class="framework-sync-modal" role="dialog" aria-modal="true" aria-labelledby="frameworkSyncTitle">'+
    '<div class="eyebrow">FRAMEWORK SYNC</div><h2 id="frameworkSyncTitle">'+esc(t('frameworkSyncTitle',{channel:channelLabel(targetChannel)}))+'</h2>'+
    '<p class="channel-switch-note">'+esc(intro)+'</p>'+
    '<div class="framework-sync-list">'+projects.map(row=>'<div><strong>'+esc(row.name||String(row.path||'').split(/[\\/]/).pop()||'-')+'</strong><span>'+esc(row.from_version||'-')+' → '+esc(pending.target_version||row.to_version||'-')+'</span></div>').join('')+'</div>'+
    '<div class="channel-switch-actions"><button type="button" class="action-btn secondary" data-framework-later>'+esc(t('frameworkSyncLater'))+'</button>'+
    '<button type="button" class="action-btn" data-framework-sync>'+esc(t('frameworkSyncAction',{channel:channelLabel(targetChannel)}))+'</button></div></div>';
  document.body.appendChild(overlay);
  overlay.querySelector('[data-framework-later]')?.addEventListener('click',()=>{
    frameworkSyncDismissedFor=pending.target_version;
    overlay.remove();
  });
  overlay.addEventListener('click',e=>{
    if(e.target===overlay){
      frameworkSyncDismissedFor=pending.target_version;
      overlay.remove();
    }
  });
  overlay.querySelector('[data-framework-sync]')?.addEventListener('click',async e=>{
    const button=e.currentTarget;
    button.disabled=true;
    button.textContent=t('frameworkSyncing');
    let instructionResult=null;
    for(const row of projects){
      try{
        const body=await migrateProjectWithChoice(row.path,button);
        if(body.status==='cancelled'){button.disabled=false;button.textContent=t('frameworkSyncAction',{channel:channelLabel(targetChannel)});return;}
        if(body.instruction_refresh_required||body.legacy_bootstrap)instructionResult=body;
      }catch(err){
        alert(t('frameworkSyncFailed')+'\n'+(row.name||row.path||'')+'\n'+String(err?.message||err));
        button.disabled=false;
        button.textContent=t('frameworkSyncAction',{channel:channelLabel(targetChannel)});
        return;
      }
    }
    localStorage.removeItem('task-mecca-pending-framework-sync-v1');
    frameworkSyncDismissedFor='';
    overlay.remove();
    await refreshHub(true);
    await refreshVersionInfo(false);
    if(state.view==='hub')render();
    if(instructionResult)showMigrationResyncModal(instructionResult);
  });
}

function hubText(key) {
 const messages={
 ko:{collapseHistory:'보관 목록 접기',expandHistory:'보관 목록 펼치기',unregister:'감시 해제',register:'감시 등록',archive:'보관하기',restore:'다시 편입',forget:'목록에서 제거',copyPath:'전체 경로 복사',history:'보관한 프로젝트',historyInfo:'보관 중에는 감시·알림·런타임 갱신이 중지됩니다. 파일과 폴더는 그대로 유지합니다.',emptyHistory:'보관한 프로젝트가 없습니다.',cancel:'취소',confirm:'확인',failed:'작업을 완료하지 못했습니다. 경로와 권한을 확인한 뒤 다시 시도하세요.',success:'작업을 완료했습니다.',archived:'보관 시각',emptyProjects:'등록된 Task Mecca 프로젝트가 없습니다.',intro:'프로젝트 감시와 보관을 관리합니다. 파일은 변경하거나 삭제하지 않습니다.',add:'프로젝트 추가',pathLabel:'프로젝트 전체 경로'},
 en:{collapseHistory:'Collapse archive',expandHistory:'Expand archive',unregister:'Unregister monitoring',register:'Register monitoring',archive:'Archive',restore:'Restore to active',forget:'Remove from list',copyPath:'Copy full path',history:'Archived projects',historyInfo:'Archived projects stop monitoring, notifications and runtime updates. Files and folders stay unchanged.',emptyHistory:'No archived projects.',cancel:'Cancel',confirm:'Confirm',failed:'Action could not be completed. Check the path and permissions, then retry.',success:'Action completed.',archived:'Archived at',emptyProjects:'No registered Task Mecca projects.',intro:'Manage project monitoring and archiving without changing or deleting files.',add:'Add project',pathLabel:'Full project path'}
 };
 return (messages[state.language]||messages.en)[key]||key;
}
function hubFeedback(message,error=false) {
  const box=document.querySelector('#hubFeedback');
  if(box){box.textContent=message;box.setAttribute('role',error?'alert':'status');box.hidden=false;}
}
function confirmHubAction(action,path,trigger) {
  return new Promise(resolve=>{
    const warnings=state.language==='ko'?{archive:'활성 목록에서 보관으로 옮기고 감시와 알림을 중지합니다. 파일과 폴더는 그대로 둡니다.',forget:'보관 목록에서만 제거합니다. 감시는 중지 상태로 유지되며 파일과 폴더는 변경하지 않습니다.'}:{archive:'Move to the archive and stop monitoring and notifications. Files and folders remain unchanged.',forget:'Remove only this archive entry. Monitoring stays stopped; files and folders remain unchanged.'};
    const overlay=document.createElement('div');overlay.className='channel-switch-overlay hub-confirm-overlay';
    overlay.innerHTML=`<section class="channel-switch-modal" role="dialog" aria-modal="true" aria-labelledby="hubConfirmTitle" aria-describedby="hubConfirmWarning"><h2 id="hubConfirmTitle">${esc(hubText(action))}</h2><p id="hubConfirmWarning">${esc(warnings[action])}</p><div class="project-path"><code>${esc(path)}</code></div><div class="project-actions"><button type="button" class="action-btn secondary" data-hub-cancel>${esc(hubText('cancel'))}</button><button type="button" class="action-btn secondary danger-action" data-hub-confirm>${esc(hubText('confirm'))}</button></div></section>`;
    const finish=value=>{overlay.remove();const current=[...document.querySelectorAll('[data-project-action]')].find(button=>button.dataset.projectAction===action&&button.dataset.projectPath===path&&button.dataset.historyId===trigger?.dataset.historyId);(trigger?.isConnected?trigger:current)?.focus();resolve(value);};
    overlay.querySelector('[data-hub-cancel]').addEventListener('click',()=>finish(false));
    overlay.querySelector('[data-hub-confirm]').addEventListener('click',()=>finish(true));
    overlay.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();finish(false);}if(event.key==='Tab'){const buttons=[...overlay.querySelectorAll('button')];event.preventDefault();buttons[(buttons.indexOf(document.activeElement)+(event.shiftKey?-1:1)+buttons.length)%buttons.length].focus();}});
    document.body.append(overlay);overlay.querySelector('[data-hub-cancel]').focus();
  });
}
// AID-118: log usage inspection. Only the explicit safe categories returned
// by the backend can be cleared. Event ledgers are always read-only.

function storageSelectedProject(){
 const projects=state.hub?.projects||[];
 const available=new Set(projects.map(row=>row.path));
 const selected=state.storageProject||state.logStorageProject||state.lastProject||projects[0]?.path||'';
 return available.has(selected)?selected:(projects[0]?.path||'');
}
let storageFetchEpoch=0;
async function loadStorageManagement(refreshHubFirst=false){
 const epoch=++storageFetchEpoch;
 state.storageBusy=true;state.storageError='';
 if(state.view==='storage')render();
 try{
  if(refreshHubFirst||!state.hub)await refreshHub(Boolean(refreshHubFirst));
  if(epoch!==storageFetchEpoch)return;
  if(state.storageProject==='__all__'){
   const projects=(state.hub?.projects||[]).filter(p=>p?.path),outcomes=new Array(projects.length);
   let cursor=0;
   async function worker(){
    while(cursor<projects.length){
     const i=cursor++,row=projects[i],query='?project='+encodeURIComponent(row.path);
     try{
      const [logs,runtime]=await Promise.all([fetch('/api/storage/logs'+query,{cache:'no-store'}),fetch('/api/runtime/storage'+query,{cache:'no-store'})]);
      const [l,v]=await Promise.all([logs.json(),runtime.json()]);
      if(!logs.ok||!runtime.ok)throw Error(l.error||v.error||'HTTP '+(!logs.ok?logs.status:runtime.status));
      outcomes[i]={project:row.path,name:row.name||row.path,logs:l,runtime:v};
     }catch(error){outcomes[i]={project:row.path,name:row.name||row.path,error:String(error?.message||error)};}
    }
   }
   await Promise.all(Array.from({length:Math.min(4,projects.length)},()=>worker()));
   if(epoch!==storageFetchEpoch||state.storageProject!=='__all__')return;
   state.storageGlobal=storageGlobalSummary(outcomes);state.logStorage=null;state.storageRuntime=null;return;
  }
  const project=storageSelectedProject();
  if(!project){state.storageError=state.language==='ko'?'등록된 프로젝트가 없습니다.':'No registered projects.';return;}
  state.storageProject=project;state.logStorageProject=project;
  const query='?project='+encodeURIComponent(project);
  const [logs,runtime]=await Promise.all([
   fetch('/api/storage/logs'+query,{cache:'no-store'}),
   fetch('/api/runtime/storage'+query,{cache:'no-store'})
  ]);
  const [logBody,runtimeBody]=await Promise.all([logs.json(),runtime.json()]);
  if(!logs.ok)throw Error(logBody.error||'Log usage HTTP '+logs.status);
  if(!runtime.ok)throw Error(runtimeBody.error||'Runtime usage HTTP '+runtime.status);
  if(epoch!==storageFetchEpoch||project!==storageSelectedProject())return;
  state.logStorage=logBody;state.storageRuntime=runtimeBody;
 }catch(error){
  if(epoch===storageFetchEpoch)state.storageError=String(error?.message||error);
 }finally{
  if(epoch===storageFetchEpoch){state.storageBusy=false;if(state.view==='storage')render();}
 }
}
function storageGlobalSummary(outcomes){
 const rows=(outcomes||[]).filter(Boolean),valid=rows.filter(r=>!r.error),failed=rows.filter(r=>r.error);
 let seenGlobal=false,logBytes=0,clearableBytes=0,runtimeBytes=0,eligibleRuntime=0,conditionalRuntime=0,unverifiableBytes=0;
 const logsByID={};
 for(const row of valid){
  for(const item of row.logs?.items||[]){
   if(item.scope==='global'){if(seenGlobal)continue;seenGlobal=true;}
   const bytes=Math.max(0,Number(item.size_bytes)||0);
   logBytes+=bytes;if(item.can_clear)clearableBytes+=bytes;
   const group=logsByID[item.id]||(logsByID[item.id]={id:item.id,bytes:0,canClear:!!item.can_clear});
   group.bytes+=bytes;
  }
  runtimeBytes+=Math.max(0,Number(row.runtime?.total_bytes)||0);
  eligibleRuntime+=Math.max(0,Number(row.runtime?.cleanup?.reclaimable_bytes)||0);
  conditionalRuntime+=Math.max(0,Number(row.runtime?.raw_protection?.conditional_bytes)||0);
  unverifiableBytes+=Math.max(0,Number(row.runtime?.raw_protection?.unverifiable_bytes)||0);
 }
 return {rows,valid,failed,logBytes,clearableBytes,runtimeBytes,eligibleRuntime,conditionalRuntime,unverifiableBytes,logsByID};
}
function storageGlobalView(){
 const ko=state.language==='ko',all=state.storageGlobal;
 if(!all)return '<p class="muted">'+esc(ko?'전체 프로젝트 조회 중…':'Loading all projects…')+'</p>';
 const cards=[
  [ko?'진단·보호 로그':'Diagnostic and protected logs',all.logBytes],
  [ko?'에이전트 실행 기록':'Agent execution records',all.runtimeBytes],
  [ko?'현재 정리 가능':'Eligible now',all.clearableBytes+all.eligibleRuntime],
  [ko?'조건 충족 시 추가 가능':'Potential additional reclaim',all.conditionalRuntime]
 ].map(([label,bytes])=>'<div class="storage-overview-card"><span>'+esc(label)+'</span><strong>'+esc(fmtBytes(bytes))+'</strong></div>').join('');
 const status=all.failed.length?'<p role="alert" class="log-storage-alert">'+esc(ko?'일부 프로젝트의 조회가 실패했습니다. 합계는 성공한 프로젝트의 측정치만 포함합니다.':'Some projects failed; totals include only successfully measured projects.')+'</p>':'';
 const entries=all.rows.map(row=>row.error?
  '<div class="storage-project-summary"><strong>'+esc(row.name)+'</strong><span role="alert">'+esc(row.error)+'</span><button type="button" data-storage-manage="'+esc(row.project)+'">'+esc(ko?'재조회':'Retry')+'</button></div>':
  '<div class="storage-project-summary"><strong>'+esc(row.name)+'</strong><span>'+esc(fmtBytes(Number(row.runtime?.total_bytes||0)))+' + '+esc(fmtBytes(Number(row.logs?.total_bytes||0)))+'</span>'+
  '<small>'+esc(ko?'현재 정리 가능 ':'Eligible now ')+esc(fmtBytes(Number(row.logs?.reclaimable_bytes||0)+Number(row.runtime?.cleanup?.reclaimable_bytes||0)))+
  ' · '+esc(ko?'조건부 추가 ':'Conditional ')+esc(fmtBytes(row.runtime?.raw_protection?.conditional_bytes||0))+'</small>'+
  '<button type="button" data-storage-manage="'+esc(row.project)+'">'+esc(ko?'프로젝트 관리':'Manage project')+'</button></div>').join('');
 const byType=Object.values(all.logsByID).map(item=>
  '<div class="storage-global-log"><strong>'+esc(logStorageLabels().names[item.id]||item.id)+'</strong><span>'+esc(fmtBytes(item.bytes))+'</span>'+
  '<small>'+esc(item.canClear?(ko?'수동 정리 가능':'Manually clearable'):(ko?'보호 중 · 삭제 정책 미승인':'Protected; no approved deletion policy'))+'</small></div>').join('');
 return status+'<div class="storage-overview-grid storage-global-overview">'+cards+'</div>'+
 '<p class="storage-scope-note">'+esc(ko?'전체 프로젝트의 관측 용량이며 공용 웹 서비스 로그는 한 번만 셉니다. 로그와 실행 기록이 일부 중복될 수 있어 전체 디스크 사용량으로 단순 합산할 수 없습니다. 조건부 확보량은 보장되지 않습니다.':'Observed usage across projects; the shared service log is counted once. Log and execution measurements may overlap and must not be added as a disk total. Conditional savings are not guaranteed.')+'</p>'+
 '<section class="storage-management-section"><h2>'+esc(ko?'진단 로그·보호 원장별 현황':'Diagnostics and protected ledgers')+'</h2><div class="storage-global-log-grid">'+byType+'</div></section>'+
 '<section class="storage-management-section"><h2>'+esc(ko?'프로젝트별 관리':'Manage by project')+'</h2><p class="muted">'+esc(ko?'전체 현황은 읽기 전용입니다. 안전 정리는 프로젝트를 선택해 기존 보호 검사를 통과한 기록에만 실행할 수 있습니다.':'All-project view is read-only. Select a project to run its guarded safe cleanup.')+'</p>'+
 '<div class="storage-global-projects">'+entries+'</div></section>';
}

function storageRetentionCountdown(file,ko,now=new Date()){
 if(!file||!file.retention_eligible_after)return ko?'산정 불가':'Unavailable';
 const at=Date.parse(file.retention_eligible_after),current=now.getTime();
 if(!Number.isFinite(at))return ko?'산정 불가':'Unavailable';
 const remaining=at-current;
 if(remaining<0)return ko?'보존 기간 경과':'Retention satisfied';
 if(remaining===0)return ko?'보존 기간 만료 시점':'At retention threshold';
 if(remaining<86400000)return ko?'1일 미만 남음':'Less than 1 day remaining';
 const days=Math.ceil(remaining/86400000);
 return ko?days+'일 남음':days+' days remaining';
}
function storageRawProtectionMarkup(report,ko){
 const analysis=report?.raw_protection;
 if(!analysis)return '<p class="muted">'+esc(ko?'보호 조건별 용량 분석은 서버가 제공하는 버전에서 표시됩니다.':'File-level protection estimates require server support.')+'</p>';
 const now=Math.max(0,Number(analysis.safe_now_bytes)||0);
 const conditional=Math.max(0,Number(analysis.conditional_bytes)||0);
 const unknown=Math.max(0,Number(analysis.unverifiable_bytes)||0);
 const cards=[
  [ko?'현재 정리 가능한 Raw':'Raw eligible now',now,ko?'현재 안전 정리 후보에 포함됨':'Already included in current cleanup'],
  [ko?'조건 충족 시 추가 가능':'Additional if conditions are met',conditional,ko?'현재 파일 크기 기준의 조건부 상한':'Conditional upper bound at current size'],
  [ko?'분석 불가':'Unverifiable',unknown,ko?'예상 확보량에서 제외':'Excluded from reclaim estimate']
 ].map(([name,bytes,note])=>'<div class="storage-protection-metric"><span>'+esc(name)+'</span><strong>'+esc(fmtBytes(bytes))+'</strong><small>'+esc(note)+'</small></div>').join('');
 const rawFiles=Array.isArray(analysis.files)?analysis.files:[],maxRows=60;
 const reasonText=(file)=>{
  const reasons=Array.isArray(file.reason_codes)?file.reason_codes:[];
  return reasons.map(reason=>{
   switch(reason){
    case 'retention':return ko?'보존 기간 미도래':'Within retention period';
    case 'unfinished':return (ko?'종료되지 않은 실행 ':'Unfinished executions ')+Number(file.unfinished_attempts||0);
    case 'missing_terminal':return (ko?'종료 증거 부족 ':'Missing terminal evidence ')+Number(file.missing_evidence_attempts||0);
    case 'unverifiable':return ko?'파일 안전성·내용 검증 불가':'File cannot be safely verified';
    default:return ko?'확인되지 않은 조건':'Unknown condition';
   }
  }).join(' · ')||(ko?'현재 안전 정리 조건 충족':'Currently satisfies cleanup conditions');
 };
 const rows=rawFiles.slice(0,maxRows).map(file=>{
  const status=file.safe_now?(ko?'현재 정리 가능':'Eligible now'):
   (Array.isArray(file.reason_codes)&&file.reason_codes.includes('unverifiable')?(ko?'분석 불가':'Unverifiable'):(ko?'조건 미충족':'Conditions pending'));
  const idList=(file.blocking_attempt_ids||[]).slice(0,3);
  const conditions=reasonText(file);
  const latest=file.last_observed_at?dateTimeLabel(file.last_observed_at,true):(ko?'확인 불가':'Unavailable');
  const after=file.retention_eligible_after?dateTimeLabel(file.retention_eligible_after,true):(ko?'확인 불가':'Unavailable');
  const waiting=storageRetentionCountdown(file,ko);
  return '<details class="storage-protection-file"><summary><span class="storage-protection-name">'+esc(file.file||'—')+'</span><strong>'+esc(fmtBytes(file.bytes||0))+'</strong><span class="storage-protection-status">'+esc(status)+'</span></summary>'+
   '<div class="storage-protection-details"><p>'+esc(ko?'보호·정리 판정: ':'Protection / release conditions: ')+esc(conditions)+'</p>'+
   '<p>'+esc(ko?'최근 관측: ':'Last observed: ')+esc(latest)+' · '+esc(ko?'보존 기간 통과 시점: ':'Retention expiry after: ')+esc(after)+' · '+esc(ko?'잔여 대기 기간: ':'Remaining wait: ')+esc(waiting)+'</p>'+
   '<p class="storage-retention-warning">'+esc(file.safe_now?(ko?'현재 조건 충족 · 정리 전 재검증 필요':'Currently eligible; recheck before cleanup'):
    (Array.isArray(file.reason_codes)&&file.reason_codes.includes('unfinished')||Array.isArray(file.reason_codes)&&file.reason_codes.includes('missing_terminal'))?
     (ko?'보존 기간이 지나더라도 모든 실행의 종료 증거가 확인되기 전에는 정리할 수 없습니다.':'Retention expiry alone does not permit cleanup until every execution has terminal evidence.'):
     (ko?'표시된 대기 기간은 보존 기준만 의미하며 실제 정리 가능 시점은 아닙니다.':'Countdown covers retention only, not guaranteed cleanup eligibility.'))+'</p>'+
   '<p>'+esc(ko?'이벤트 건수: ':'Events: ')+Number(file.event_count||0)+' · '+
   esc(ko?'조건 충족 후 추가 검토 가능: ':'Conditional additional estimate: ')+esc(fmtBytes(file.conditional_bytes||0))+'</p>'+
   (idList.length?'<p class="storage-protection-ids">'+esc(ko?'확인이 필요한 실행 ID(최대 3건): ':'Blocking execution IDs (up to 3): ')+esc(idList.join(', '))+'</p>':'')+
   '</div></details>';
 }).join('');
 return '<section class="storage-protection-analysis"><h3>'+esc(ko?'보호 해제 조건과 확보 가능 용량':'Release conditions and reclaim potential')+'</h3>'+
  '<p class="muted">'+esc(ko?'파일별 마지막 관측 시각과 실행 종료 증거를 비교한 읽기 전용 분석입니다.':'Read-only analysis of each file’s last observation and terminal evidence.')+'</p>'+
  '<div class="storage-protection-summary">'+cards+'</div>'+
  '<p class="storage-protection-caution">'+esc(ko?'※ 추가 확보 가능량은 현재 파일 크기 기준의 가정상 상한입니다. 보존 기간 경과, 모든 실행의 종료 확인, 필요한 요약 이력의 보존이 충족되어야 하며, 실제 확보량·시점은 보장되지 않습니다. 현재 정리 가능량과 추가 가능량은 서로 중복되지 않습니다.':'Additional reclaim is a hypothetical upper bound based on current file sizes, not a guaranteed saving or date. Retention, terminal evidence for every execution, and safe history preservation must all be satisfied. Current and conditional bytes do not overlap.')+'</p>'+
  '<details class="storage-protection-list"><summary>'+esc(ko?'날짜별 파일 및 보호 사유 보기':'Inspect dated files and protection reasons')+' ('+rawFiles.length+')</summary>'+
  '<div class="storage-protection-rows">'+(rows||'<p class="muted">'+esc(ko?'Raw 이벤트 파일이 없습니다.':'No raw event files.')+'</p>')+
  (rawFiles.length>maxRows?'<p class="muted">'+esc(ko?'최신 60개 파일만 표시합니다. 집계는 전체 파일 기준입니다.':'Showing 60 latest files; totals include all files.')+'</p>':'')+'</div></details>'+
  '<p class="storage-protection-caution">'+esc(ko?'실행 이벤트 원장, 알림 전송 원장, 라이프사이클 원장은 별도 삭제·복원 계약이 정해지지 않아 여기서 확보 가능 용량을 계산하거나 삭제 대상으로 제공하지 않습니다.':'Execution, notification delivery and lifecycle ledgers have no approved deletion/restoration contract. No reclaim estimate or deletion action is offered for them.')+'</p></section>';
}

function storageManagementView(){
 const ko=state.language==='ko';
 const projects=state.hub?.projects||[],selected=storageSelectedProject();
 const options='<option value="__all__" '+(state.storageProject==='__all__'?'selected':'')+'>'+esc(ko?'모든 프로젝트':'All projects')+'</option>'+
  projects.map(project=>'<option value="'+esc(project.path)+'" '+(state.storageProject===project.path?'selected':'')+'>'+esc(project.name||project.path)+'</option>').join('');
 const logs=state.logStorage||{},runtime=state.storageRuntime||{};
 const logTotal=Number(logs.total_bytes||0),runtimeTotal=Number(runtime.total_bytes||0);
 const reclaimLog=Number(logs.reclaimable_bytes||0),reclaimRuntime=Number(runtime.cleanup?.reclaimable_bytes||0);
 const cards=[
  {label:ko?'측정된 로그':'Measured logs',value:logTotal,extra:ko?'선택 프로젝트의 진단·보호 로그':'Project diagnostic and protected logs'},
  {label:ko?'에이전트 실행 기록':'Agent execution records',value:runtimeTotal,extra:ko?'상태·활동 관측 기록과 종료된 실행 요약':'State/activity events and completed summaries'},
  {label:ko?'안전 정리 가능':'Eligible for safe cleanup',value:reclaimLog+reclaimRuntime,extra:ko?'수동 정리 가능 로그 + 조건을 충족한 실행 기록':'Clearable logs + eligible execution records'}
 ].map(item=>'<div class="storage-overview-card"><span>'+esc(item.label)+'</span><strong>'+esc(fmtBytes(item.value))+'</strong><small>'+esc(item.extra)+'</small></div>').join('');
 const errors=state.storageError?'<p role="alert" class="log-storage-alert">'+esc(state.storageError)+'</p>':'';
 const policy=runtime.retention||{},cleanup=runtime.cleanup||{};
 const rawDays=Number.isFinite(Number(policy.raw_days))?Number(policy.raw_days):7;
 const historyDays=Number.isFinite(Number(policy.history_days))?Number(policy.history_days):90;
 const historyMax=Number.isFinite(Number(policy.history_max_attempts))?Number(policy.history_max_attempts):2000;
 const executionTerms=[
  {
   label:ko?'상세 실행 이벤트':'Detailed execution events',
   bytes:runtime.raw?.bytes||0,
   files:runtime.raw?.files||0,
   note:ko?'에이전트의 시작·진행·도구 활동·상태 전환을 기록한 날짜별 원본 파일입니다.':'Dated source files containing agent starts, tool activity and status transitions.'
  },
  {
   label:ko?'종료된 실행 요약':'Completed execution summaries',
   bytes:runtime.history?.bytes||0,
   files:runtime.history?.files||0,
   note:ko?'종료가 확인된 실행의 상태와 활동 이력을 요약해 저장합니다.':'Compact summaries of executions confirmed as terminated.'
  },
  {
   label:ko?'정리 보호 대상 Raw 파일':'Raw files protected from cleanup',
   bytes:runtime.protected_raw?.bytes||0,
   files:runtime.protected_raw?.files||0,
   note:ko?'상세 실행 이벤트 전체에 포함된 용량입니다. 종료가 확인되지 않은 실행이 하나라도 들어 있으면 파일 전체를 보호합니다. 별도 용량으로 더하지 마세요.':'Already included in detailed execution events. One unconfirmed running execution can protect an entire daily file. Do not add this twice.'
  },
  {
   label:ko?'이전 형식 실행 기록':'Legacy-format execution records',
   bytes:runtime.legacy?.bytes||0,
   files:runtime.legacy?.files||0,
   note:ko?'이전 버전의 단일 실행 이벤트 파일입니다.':'Older single-file execution event format.'
  }
 ];
 const runtimeContent=!state.storageRuntime?'<p class="muted">'+esc(ko?'에이전트 실행 기록을 조회하면 상세 기록과 안전 정리 조건이 표시됩니다.':'Load agent execution records to see details and safe cleanup conditions.')+'</p>':
  '<p class="storage-runtime-intro">'+esc(ko?'Codex·Claude 등 에이전트가 작업하는 동안 Task Mecca가 관측한 실행 상태·활동·종료 증거입니다. 대화 전문이나 코드 파일 자체를 저장한 용량은 아닙니다.':'Observed agent activity, execution states and terminal evidence from tools such as Codex and Claude. This usage does not represent full chat transcripts or source code files.')+'</p>'+
  '<div class="storage-runtime-grid">'+executionTerms.map(item=>'<div class="storage-runtime-metric"><span>'+esc(item.label)+'</span><strong>'+esc(fmtBytes(item.bytes))+'</strong><small>'+esc(item.note)+'</small><small>'+esc(ko?'파일 '+Number(item.files).toLocaleString()+'개':Number(item.files).toLocaleString()+' files')+'</small></div>').join('')+'</div>'+
  '<p class="storage-runtime-inclusion">'+esc(ko?'※ 보호 대상 Raw 파일은 상세 실행 이벤트에 이미 포함됩니다. 네 항목을 더하면 실제 사용량보다 크게 계산됩니다.':'Protected raw files are a subset of detailed execution events. Adding all four categories would double-count storage.')+'</p>'+
  '<div class="storage-runtime-summary">'+esc(ko?'에이전트 실행 기록 보존 기준':'Agent execution record retention')+' · '+
  esc(t('runtimeStoragePolicy',{raw:rawDays,days:historyDays,max:historyMax}))+'</div>'+
  '<div class="storage-runtime-actions"><strong>'+esc(ko?'안전하게 정리 가능한 실행 기록':'Execution records eligible for cleanup')+' · '+esc(fmtBytes(reclaimRuntime))+'</strong>'+
  '<button type="button" id="storageRuntimeCleanup" class="action-btn secondary" '+(reclaimRuntime>0&&!state.storageBusy?'':'disabled')+'>'+esc(ko?'안전 정리':'Safe cleanup')+'</button></div>'+
  '<p class="storage-runtime-note">'+esc(reclaimRuntime===0?
   (ko?'현재 기준에 맞는 정리 대상이 없습니다. 최근 '+rawDays+'일 이내의 기록이거나, 미종료 실행 또는 종료 증거가 부족한 기록이 같은 파일에 포함되어 있을 수 있습니다. 이 수치만으로 정확한 원인을 단정할 수는 없습니다.':'No records meet all cleanup conditions. Reasons may include files inside the '+rawDays+'-day retention period, active attempts, or missing terminal evidence. The exact cause cannot be determined from this total alone.'):
   (ko?'정리 대상은 보존 기간과 종료 증거를 모두 검증한 기록만 포함합니다. 상태가 불확실하거나 실행 중인 세션은 제외됩니다.':'Only records satisfying the retention and terminal-evidence checks are eligible. Running or uncertain sessions remain protected.'))+'</p>'+
  '<details class="storage-runtime-explain"><summary>'+esc(ko?'실행 기록을 보호하는 이유와 정리 조건':'Why records are protected and when cleanup is allowed')+'</summary>'+
  '<div>'+esc(ko?'상세 이벤트는 날짜별 파일로 저장됩니다. 파일의 마지막 활동이 보존 기간보다 오래되고, 파일에 포함된 실행이 모두 종료 확인을 거친 경우에만 안전 정리 대상으로 검토됩니다. 종료된 실행의 요약은 별도 보존 규칙을 적용합니다. 정리 보호 대상은 현재/미확정 실행이 섞인 원본 파일이므로 삭제하면 상태 재구성에 필요한 증거가 손실될 수 있습니다.':'Detailed events are stored as dated files. A raw file is considered for cleanup only after the retention period and after every execution within it has terminal evidence. Completed summaries have their own retention limits. Files with active or uncertain executions must stay intact for state reconstruction.')+'</div></details>'+storageRawProtectionMarkup(runtime,ko);
 return '<div class="storage-management"><div class="page-head"><div><h1>'+esc(ko?'저장소 관리':'Storage management')+'</h1><p class="summary">'+esc(ko?'진단 로그와 에이전트 실행 기록의 사용량, 보호 이유 및 안전 정리 범위를 확인합니다.':'Review diagnostic logs, agent execution records, protection reasons, and safe cleanup.')+'</p></div></div>'+
  '<div class="storage-toolbar"><label>'+esc(ko?'프로젝트':'Project')+' <select id="storageManagementProject" '+(state.storageBusy?'disabled':'')+'>'+options+'</select></label>'+
  '<button id="storageManagementRefresh" type="button" class="action-btn secondary" '+(state.storageBusy?'disabled':'')+'>'+esc(ko?'사용량 갱신':'Refresh usage')+'</button></div>'+
  errors+(state.storageBusy?'<p role="status" class="muted">'+esc(ko?'사용량 확인 중…':'Checking storage usage…')+'</p>':'')+
  (state.storageProject==='__all__'?storageGlobalView():'<div class="storage-overview-grid">'+cards+'</div><p class="storage-scope-note">'+esc(ko?'측정 범위: 선택한 프로젝트의 로그 및 에이전트 실행 기록과 공용 웹 서비스 로그. 범주별 측정치가 일부 중복될 수 있으므로 디스크 전체 사용량의 합계가 아닙니다. 브라우저/Push 데이터는 별도 후속 항목입니다.':'Scope: selected project logs and agent execution records, plus the shared Web service log. Categories may overlap; this is not total disk usage. Browser/Push data is a separate follow-up.')+'</p>'+
  '<section class="storage-management-section"><h2>'+esc(ko?'진단 로그와 보호 원장':'Diagnostic logs and protected ledgers')+'</h2><div id="logStoragePanel">'+logStorageSection()+'</div></section>'+
  '<section class="storage-management-section"><h2>'+esc(ko?'에이전트 실행 기록 관리':'Agent execution record management')+'</h2>'+runtimeContent+'</section>')+'</div>';
}
function bindStorageManagementActions(){
 const selector=$('#storageManagementProject');
 selector?.addEventListener('change',e=>{
  state.storageProject=e.currentTarget.value;state.logStorageProject=state.storageProject;
  state.logStorage=null;state.storageRuntime=null;state.storageGlobal=null;
  void loadStorageManagement(false);
 });
 $('#storageManagementRefresh')?.addEventListener('click',()=>loadStorageManagement(true));
 document.querySelectorAll('[data-storage-manage]').forEach(button=>button.addEventListener('click',()=>{
  state.storageProject=button.dataset.storageManage;state.logStorageProject=state.storageProject;
  state.storageRuntime=null;state.logStorage=null;state.storageGlobal=null;
  void loadStorageManagement(false);
 }));
 $('#storageRuntimeCleanup')?.addEventListener('click',async event=>{
  if(state.storageBusy)return;
  const project=storageSelectedProject(),reclaim=Number(state.storageRuntime?.cleanup?.reclaimable_bytes||0);
  if(!project||reclaim<=0)return;
  if(!window.confirm(t('runtimeCleanupConfirm',{bytes:fmtBytes(reclaim)})))return;
  const button=event.currentTarget;button.disabled=true;state.storageBusy=true;
  try{
   const response=await fetch('/api/runtime/storage?project='+encodeURIComponent(project),{
    method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
    body:JSON.stringify({action:'cleanup'})
   });
   const result=await response.json();
   if(!response.ok)throw Error(result.error||'Runtime cleanup failed');
   state.storageRuntime=result.storage||null;
   state.runtimeStorage=null;
   alert(t('runtimeCleanupDone',{bytes:fmtBytes(result.result?.reclaimed_bytes||0)}));
  }catch(error){state.storageError=String(error?.message||error);}
  finally{state.storageBusy=false;void loadStorageManagement(false);}
 });
 bindLogStorageActions();
}

function logStorageLabels() {
  const ko=state.language==='ko';
  return ko
    ? {title:'로그 데이터 관리',intro:'서비스와 프로젝트에서 생성된 진단 로그의 실제 파일 용량입니다. 실행 원장·알림 이력·라이프사이클 기록은 삭제할 수 없습니다.',project:'조회 프로젝트',reload:'용량 다시 확인',clear:'로그 비우기',protected:'보호됨',none:'기록 없음',total:'조회한 로그 총량',reclaim:'정리 가능한 용량',confirm:'로그 내용을 영구히 비웁니다. 다시 복구할 수 없습니다.',cancel:'취소',confirmAction:'비우기',success:'정리 완료',failed:'정리 실패',loading:'로그 용량 확인 중…',projectMissing:'등록된 프로젝트가 없습니다.',names:{'web-service':'웹 서비스 출력 로그','hook-diagnostics':'Hook 진단 이벤트','execution-ledger':'실행 이벤트 원장','notification-events':'알림 이력','lifecycle-observations':'라이프사이클 관측 이력'},notes:{'web-service':'웹 실행 로그입니다. 비운 뒤에도 새 로그는 계속 기록됩니다.','hook-diagnostics':'진단용 Hook 원본 관측 기록입니다. 비우면 이전 진단 자료를 복구할 수 없습니다.','execution-ledger':'실행 상태와 이력 복원에 필요한 원장으로 보호됩니다.','notification-events':'알림 중복 방지와 전송 이력을 위해 보호됩니다.','lifecycle-observations':'작업 라이프사이클 증거를 보존하기 위해 보호됩니다.'}}
    : {title:'Log storage',intro:'Actual disk usage of Web service and project diagnostic logs. Execution, notification and lifecycle ledgers are protected.',project:'Project',reload:'Refresh usage',clear:'Clear log',protected:'Protected',none:'No log file',total:'Measured total',reclaim:'Clearable logs',confirm:'The log contents will be permanently cleared and cannot be restored.',cancel:'Cancel',confirmAction:'Clear',success:'Log cleared',failed:'Could not clear log',loading:'Checking log sizes…',projectMissing:'No registered projects',names:{'web-service':'Web service output','hook-diagnostics':'Hook diagnostic events','execution-ledger':'Execution event ledger','notification-events':'Notification history','lifecycle-observations':'Lifecycle observations'}};
}
function logBytes(value){
  const n=Math.max(0,Number(value)||0);
  if(n<1024)return n+' B';
  const units=['KB','MB','GB','TB'];let size=n,index=-1;
  do{size/=1024;index++}while(size>=1024&&index<units.length-1);
  return size.toFixed(size>=10?1:2)+' '+units[index];
}
function logStorageSection(){
  const words=logStorageLabels(),data=state.logStorage;
  const projects=(state.hub?.projects||[]).filter(p=>p?.path);
  const selected=state.logStorageProject||projects[0]?.path||state.lastProject||'';
  const choices=projects.map(p=>`<option value="${esc(p.path)}" ${p.path===selected?'selected':''}>${esc(p.name||p.path.split(/[\\/]/).pop()||p.path)}</option>`).join('');
  const status=state.logStorageError?`<p class="log-storage-alert" role="alert">${esc(state.logStorageError)}</p>`:state.logStorageMessage?`<p class="log-storage-alert" role="status">${esc(state.logStorageMessage)}</p>`:'';
  const rows=(data?.items||[]).map(item=>`<div class="log-storage-row">
      <div class="log-storage-details"><strong>${esc(words.names[item.id]||item.label)}</strong><small>${esc(item.scope==='global'?(state.language==='ko'?'전체 서비스':'Global service'):(state.language==='ko'?'선택한 프로젝트':'Selected project'))} · ${esc(words.notes?.[item.id]||item.note||'')}</small>
      <small class="storage-log-condition">${esc(item.can_clear?
       (state.language==='ko'?'수동 비우기 가능 · 대기 조건 없음':'Manual clearing allowed; no waiting period'):
       (state.language==='ko'?'보호 원장 · 승인된 삭제 및 복원 조건 없음':'Protected ledger; no approved deletion/restoration policy'))}</small>
      <small>${esc(state.language==='ko'?'현재 확보 가능 ':'Reclaimable now ')}<strong>${logBytes(item.can_clear?item.reclaimable_now_bytes??item.size_bytes:0)}</strong>
       ${item.can_clear?'':esc(state.language==='ko'?' · 향후 확보 가능량은 정책 승인 전 산정 불가':' · Future reclaim cannot be estimated without an approved policy')}</small></div>
      <strong class="log-storage-size">${logBytes(item.size_bytes)}</strong>
      ${item.can_clear?`<button type="button" class="action-btn secondary log-clear-btn" data-clear-log="${esc(item.id)}" ${!item.size_bytes||state.logStorageBusy?'disabled':''}>${esc(words.clear)}</button>`:`<span class="log-storage-protected">${esc(words.protected)}</span>`}
    </div>`).join('');
  return `<section class="log-storage" aria-labelledby="logStorageHeading">
    <div class="log-storage-head"><div><h2 id="logStorageHeading">${esc(words.title)}</h2><p class="muted">${esc(words.intro)}</p></div></div>
    ${state.view==='storage'?'':`    <div class="log-storage-controls"><label>${esc(words.project)} <select id="logStorageProject" ${state.logStorageBusy?'disabled':''}>${choices||`<option value="">${esc(words.projectMissing)}</option>`}</select></label>
      <button id="logStorageRefresh" type="button" class="action-btn secondary" ${state.logStorageBusy?'disabled':''}>${esc(words.reload)}</button></div>`}
    <div id="logStorageFeedback" aria-live="polite">${status}</div>
    ${data?`<div class="log-storage-totals"><span>${esc(words.total)} <strong>${logBytes(data.total_bytes)}</strong></span><span>${esc(words.reclaim)} <strong>${logBytes(data.reclaimable_bytes)}</strong></span></div><div class="log-storage-items">${rows}</div>`:`<p class="muted">${esc(words.loading)}</p>`}
  </section>`;
}
function refreshLogStoragePanel(){
  const element=$('#logStoragePanel');
  if(!element||state.view!=='storage')return;
  element.innerHTML=logStorageSection();
  bindLogStorageActions();
}
async function loadLogStorage(){
  if(state.logStorageBusy)return;
  state.logStorageBusy=true;
  state.logStorageError='';
  refreshLogStoragePanel();
  try {
    const project=state.logStorageProject||(state.hub?.projects||[])[0]?.path||state.lastProject||'';
    const r=await fetch('/api/storage/logs?project='+encodeURIComponent(project),{cache:'no-store'});
    const payload=await r.json();
    if(!r.ok)throw Error(payload.error||'HTTP '+r.status);
    state.logStorage=payload;
  }catch(error){state.logStorageError=String(error?.message||error);}
  finally{state.logStorageBusy=false;refreshLogStoragePanel();}
}
function confirmLogCleanup(id,label,size){
  return new Promise(resolve=>{
    const words=logStorageLabels();
    const overlay=document.createElement('div');
    overlay.className='channel-switch-overlay log-confirm-overlay';
    overlay.innerHTML=`<section class="channel-switch-modal" role="dialog" aria-modal="true" aria-labelledby="logCleanupTitle">
      <h2 id="logCleanupTitle">${esc(label)} · ${logBytes(size)}</h2><p>${esc(words.confirm)}</p>
      <div class="project-actions"><button type="button" class="action-btn secondary" data-log-cancel>${esc(words.cancel)}</button><button type="button" class="action-btn danger-action" data-log-confirm>${esc(words.confirmAction)}</button></div></section>`;
    const done=value=>{overlay.remove();resolve(value);};
    overlay.querySelector('[data-log-cancel]').addEventListener('click',()=>done(false));
    overlay.querySelector('[data-log-confirm]').addEventListener('click',()=>done(true));
    overlay.addEventListener('keydown',e=>{
      if(e.key==='Escape'){e.preventDefault();done(false);}
      if(e.key==='Tab'){const buttons=[...overlay.querySelectorAll('button')];e.preventDefault();buttons[(buttons.indexOf(document.activeElement)+(e.shiftKey?-1:1)+buttons.length)%buttons.length].focus();}
    });
    document.body.append(overlay);
    overlay.querySelector('[data-log-cancel]').focus();
  });
}
function bindLogStorageActions(){
  $('#logStorageRefresh')?.addEventListener('click',()=>loadLogStorage());
  $('#logStorageProject')?.addEventListener('change',event=>{
    state.logStorageProject=event.currentTarget.value;
    state.logStorage=null;
    state.logStorageMessage='';
    loadLogStorage();
  });
  document.querySelectorAll('[data-clear-log]').forEach(button=>button.addEventListener('click',async()=>{
    const id=button.dataset.clearLog;
    const item=(state.logStorage?.items||[]).find(entry=>entry.id===id && entry.can_clear);
    if(!item||state.logStorageBusy)return;
    if(!await confirmLogCleanup(id,logStorageLabels().names[id]||item.label,item.size_bytes))return;
    state.logStorageBusy=true;refreshLogStoragePanel();
    try{
      const project=state.logStorageProject||(state.hub?.projects||[])[0]?.path||state.lastProject||'';
      const r=await fetch('/api/storage/logs?project='+encodeURIComponent(project),{
        method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},
        body:JSON.stringify({id})
      });
      const payload=await r.json();
      if(!r.ok)throw Error(payload.error||'HTTP '+r.status);
      state.logStorage=payload;
      state.logStorageError='';
      state.logStorageMessage=logStorageLabels().success+' · '+logBytes(payload.released_bytes);
    }catch(err){state.logStorageError=logStorageLabels().failed+': '+String(err?.message||err);}
    finally{state.logStorageBusy=false;refreshLogStoragePanel();if(state.view==='storage')void loadStorageManagement(false);}
  }));
}

function hubView() {
  const h=state.hub||{};
  const cli=h.cli||{};
  const projects=Array.isArray(h.projects)?h.projects:[];
  const channelBadge=cli.channel==='dev' ? '<span class="badge warn">DEV</span>' : '';
  const activePR=state.executionTarget?.kind==='pr'?state.executionTarget:null;
  const currentVersionMark='<span class="badge hub-version-mark">'+esc(activePR?('PR #'+activePR.pr_number+' · '+String(activePR.head_sha||'').slice(0,10)):cli.current||'-')+'</span>';
  const cliStatus=cli.update_available
    ? currentVersionMark+'<span class="badge warn">→ '+esc(cli.latest||'-')+'</span>'
    : currentVersionMark;
  const managed=new Map((state.hubManagement?.projects||[]).map(p=>[p.path,p]));
  const cards=projects.map(p=>{
    const c=p?.counts||{};
    const name=p?.name||String(p?.path||'Project').split(/[\\/]/).pop()||'Project';
    const framework=p?.framework_version||'unknown';
    const status=managed.get(p.path)||{};
    const path=String(p?.path||'');
    return `<article class="project-card">
      <div class="project-card-head"><div><h2>${esc(name)}</h2><div class="project-path"><code>${esc(path)}</code><button class="icon-copy" type="button" data-copy-path="${esc(path)}" aria-label="${esc(hubText('copyPath'))}">${COPY_ICON}</button></div></div><span class="badge">${esc(framework)}</span></div>
      <div class="project-stats"><span><strong>${c.working||0}</strong> ${esc(t('working'))}</span><span><strong>${c.ready||0}</strong> ${esc(t('ready'))}</span><span><strong>${c.hold||0}</strong> ${esc(t('hold'))}</span></div>
      <div class="project-actions">${p?.migration_available?`<button class="action-btn secondary" data-migrate="${esc(p.path)}">Migrate</button>`:''}<button class="action-btn secondary" data-project-action="${status.monitoring===false?'register':'unregister'}" data-project-path="${esc(path)}">${esc(hubText(status.monitoring===false?'register':'unregister'))}</button><button class="action-btn secondary danger-action" data-project-action="archive" data-project-path="${esc(path)}">${esc(hubText('archive'))}</button><button class="action-btn" data-open-project="${esc(path)}">${esc(t('open'))}</button></div>
    </article>`;
  }).join('');
  const history=(state.hubManagement?.archives||[]).map(item=>`<article class="history-row"><div><strong>${esc(item.name||'Project')}</strong><div class="project-path"><code>${esc(item.path)}</code><button class="icon-copy" type="button" data-copy-path="${esc(item.path)}" aria-label="${esc(hubText('copyPath'))}">${COPY_ICON}</button></div><p>${esc(hubText('archived'))}: ${esc(item.archived_at||'—')}</p></div><div class="project-actions"><button class="action-btn secondary" data-project-action="restore" data-history-id="${esc(item.id)}" data-project-path="${esc(item.path)}">${esc(hubText('restore'))}</button><button class="action-btn secondary" data-project-action="forget" data-history-id="${esc(item.id)}" data-project-path="${esc(item.path)}">${esc(hubText('forget'))}</button></div></article>`).join('');
  const updateActions='';
  return `<div class="page-head"><div><h1>Global Hub</h1><p class="summary">${esc(hubText('intro'))}</p></div><div class="hub-cli"><strong>CLI</strong> ${channelBadge} ${cliStatus} ${updateActions}</div></div>
    ${cli.update_available?'<div class="timing-note"><strong>Upgrade</strong><span>업그레이드가 완료되면 Task Mecca Web이 자동으로 재시작되며, 현재 브라우저 페이지도 자동으로 새로고침됩니다.</span></div>':''}
    ${cli.error?`<div class="timing-note"><strong>Version check</strong><span>${esc(cli.error)}</span></div>`:''}
    ${state.loadError?`<div class="timing-note" role="alert"><strong>${esc(state.language==='ko'?'프로젝트 목록 조회 실패':'Project inventory unavailable')}</strong><span>${esc(state.loadError)}</span></div>`:''}
    <p id="hubFeedback" role="status" class="timing-note" hidden></p><div class="project-grid">${cards||(state.loadError?'':`<div class="empty">${esc(hubText('emptyProjects'))}</div>`)}</div><section class="hub-history"><h2><button id="hubHistoryToggle" type="button" class="hub-history-toggle" aria-expanded="${state.hubHistoryExpanded}" aria-controls="hubHistoryItems"><span>${esc(hubText('history'))}</span><span class="badge">${(state.hubManagement?.archives||[]).length}</span><span class="hub-history-action">${esc(hubText(state.hubHistoryExpanded?'collapseHistory':'expandHistory'))}</span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button></h2><p class="muted">${esc(hubText('historyInfo'))}</p><div id="hubHistoryItems" ${state.hubHistoryExpanded?'':'hidden'}>${history||`<div class="empty">${esc(hubText('emptyHistory'))}</div>`}</div></section><div class="hub-storage-link"><strong>${esc(state.language==='ko'?'저장소 관리':'Storage management')}</strong><p>${esc(state.language==='ko'?'로그·Runtime 데이터 사용량과 안전 정리 기능이 시스템 메뉴로 이동했습니다.':'Log and Runtime usage and safe cleanup are now in the System menu.')}</p><button type="button" class="action-btn secondary" id="openStorageFromHub">${esc(state.language==='ko'?'저장소 관리 열기':'Open storage management')}</button></div>`;
}
function normalizedVersion(value) {
  return String(value??'').trim().replace(/(?:\\r|\\n)+$/g,'').trim();
}
async function waitForRestartedWeb(targetVersion,previousBoot='') {
  targetVersion=normalizedVersion(targetVersion);
  const started=Date.now();
  let changedBootMismatchSince=0,observedVersion='',observedBoot='';
  while(Date.now()-started<30000){
    try {
      const r=await fetch('/api/health?restart_wait='+Date.now(),{cache:'no-store'});
      if(r.ok){
        const body=await r.json();
        const runningVersion=normalizedVersion(body.version||'');
        const runningBoot=String(body.boot_id||'');
        const bootChanged=!previousBoot||!runningBoot||runningBoot!==previousBoot;
        observedVersion=runningVersion;observedBoot=runningBoot;
        if(bootChanged&&(!targetVersion||runningVersion===targetVersion)){
          state.webBootID=runningBoot||state.webBootID;
          location.reload();
          return true;
        }
        if(previousBoot&&runningBoot&&runningBoot!==previousBoot&&targetVersion&&runningVersion!==targetVersion){
          if(!changedBootMismatchSince)changedBootMismatchSince=Date.now();
          // A new process is running, but its embedded version does not
          // match the expected version. Don't show a fake 30-second restart.
          if(Date.now()-changedBootMismatchSince>2000){
            const reason='Web is running a different version ('+runningVersion+') than the requested update ('+targetVersion+'). Check upgrade logs and retained binary.';
            state.upgradeRestartDiagnostic=reason;
            return false;
          }
        }else{
          changedBootMismatchSince=0;
        }
      }
    }catch(_){}
    await new Promise(resolve=>setTimeout(resolve,500));
  }
  const detail=observedVersion?(' Observed version: '+observedVersion+'; expected: '+targetVersion+'; boot: '+observedBoot+'.'):' The new HTTP health endpoint did not respond.';
  state.upgradeRestartDiagnostic='Web restart check failed.'+detail+' Check task-mecca web status and logs.';
  return false;
}

function migrationResyncPrompt(result) {
  const changed=(result.changed_instructions||[]).join(', ') || '-';
  if(state.language==='ko'){
    return 'Task Mecca 프레임워크가 '+(result.from_version||'?')+' → '+(result.to_version||'?')+'로 마이그레이션되었습니다.\n\n'+
      '현재 Root 세션의 Task Mecca 운영 지침을 최신 상태로 재동기화해주세요.\n\n'+
      '새 작업이나 subagent dispatch를 시작하기 전에 다음 파일을 다시 읽고 현재 세션에 적용하세요:\n'+
      '- _task_mecca/ROOT_PROMPT.md\n'+
      '- _task_mecca/framework/SESSION_GUIDE.md\n'+
      '- _task_mecca/framework/collab.md\n'+
      '- _task_mecca/framework/roles/root.md\n\n'+
      '이번 마이그레이션에서 변경된 운영 지침:\n'+changed+'\n\n'+
      '현재 세션은 그대로 유지하되, 이전에 읽은 지침과 새 지침이 충돌하면 최신 파일의 지침을 우선하세요.\n'+
      '재동기화가 완료되면 현재 작업 방식에 영향을 주는 변경사항만 간단히 요약하고, 그 다음부터 최신 Task Mecca 규칙으로 계속 진행해주세요.';
  }
  return 'Task Mecca framework was migrated from '+(result.from_version||'?')+' to '+(result.to_version||'?')+'.\n\n'+
    'Resynchronize the current Root session with the latest Task Mecca operating instructions.\n\n'+
    'Before starting any new work or subagent dispatch, reread and apply:\n'+
    '- _task_mecca/ROOT_PROMPT.md\n'+
    '- _task_mecca/framework/SESSION_GUIDE.en.md\n'+
    '- _task_mecca/framework/collab.md\n'+
    '- _task_mecca/framework/roles/root.md\n\n'+
    'Operational instruction files changed by this migration:\n'+changed+'\n\n'+
    'Keep the current session. If previously-read instructions conflict with the updated files, follow the latest files.\n'+
    'After resynchronization, briefly summarize only the changes that affect the current workflow, then continue using the latest Task Mecca rules.';
}
function showMigrationResyncModal(result) {
  document.querySelector('.migration-resync-overlay')?.remove();
  const ko=state.language==='ko';
  const prompt=migrationResyncPrompt(result);
  const changed=(result.changed_instructions||[]).map(x=>'<code>'+esc(x)+'</code>').join('');
  const overlay=document.createElement('div');
  overlay.className='migration-resync-overlay';
  overlay.innerHTML='<div class="migration-resync-modal" role="dialog" aria-modal="true" aria-labelledby="migrationResyncTitle">'+
    '<div class="migration-resync-head"><div><div class="eyebrow">FRAMEWORK MIGRATION</div><h2 id="migrationResyncTitle">'+
    (ko?'Root 세션 재동기화 필요':'Root session resynchronization required')+'</h2></div>'+
    '<button type="button" class="migration-resync-close" aria-label="'+(ko?'닫기':'Close')+'">×</button></div>'+
    '<p class="migration-resync-summary">'+(result.legacy_bootstrap?
      (ko?'레거시 Task Mecca 프로젝트를 최신 framework 구조로 안전하게 전환했습니다. 기존 project data/backlog는 보존되며, 교체 전 framework는 백업했습니다.':'Legacy Task Mecca was safely bootstrapped to the current framework layout. Project data/backlogs were preserved and the previous framework was backed up.'):
      (ko?'운영 지침이 변경되었습니다. 현재 Root 세션은 이전 지침을 기억하고 있을 수 있으므로 아래 프롬프트를 복사해 현재 세션에 붙여넣어 주세요.':'Operational instructions changed. The active Root session may still carry the previous rules. Copy the prompt below and paste it into the current Root session.'))+'</p>'+
    (result.backup_path?'<div class="migration-resync-files"><strong>'+(ko?'레거시 framework 백업':'Legacy framework backup')+'</strong><div><code>'+esc(result.backup_path)+'</code></div></div>':'')+
    '<div class="migration-resync-files"><strong>'+(ko?'변경된 지침':'Changed instructions')+'</strong><div>'+(changed||'<span>-</span>')+'</div></div>'+
    '<div class="migration-resync-prompt"><div class="migration-resync-label">'+(ko?'Root 세션에 붙여넣을 프롬프트':'Prompt to paste into the Root session')+'</div>'+
    copyableCodeBlock(esc(prompt))+'</div>'+
    '<div class="migration-resync-actions"><button type="button" class="action-btn" id="migrationResyncDone">'+(ko?'확인':'Done')+'</button></div>'+
    '</div>';
  document.body.appendChild(overlay);
  bindCopyButtons();
  const close=()=>overlay.remove();
  overlay.querySelector('.migration-resync-close')?.addEventListener('click',close);
  overlay.querySelector('#migrationResyncDone')?.addEventListener('click',close);
  overlay.addEventListener('click',e=>{if(e.target===overlay)close();});
}
function bindHubActions() {
  $('#openStorageFromHub')?.addEventListener('click',()=>navigateView('storage'));
  document.querySelectorAll('[data-open-project]').forEach(btn=>btn.addEventListener('click',()=>{
    const path=btn.dataset.openProject||'';
    if(path)switchProject(path);
  }));
  document.querySelectorAll('[data-migrate]').forEach(btn=>btn.addEventListener('click',e=>performProjectMigration(btn.dataset.migrate,e.currentTarget)));
  document.querySelectorAll('[data-copy-path]').forEach(btn=>btn.addEventListener('click',async()=>{try{await copyText(btn.dataset.copyPath||'');btn.innerHTML=CHECK_ICON;btn.setAttribute('aria-label',t('copied'));hubFeedback(t('copied'));setTimeout(()=>{btn.innerHTML=COPY_ICON;btn.setAttribute('aria-label',hubText('copyPath'));},1500);}catch(_){hubFeedback(t('copyFailed'),true);}}));
  document.querySelectorAll('[data-project-action]').forEach(btn=>btn.addEventListener('click',()=>manageHubProject(btn)));
  document.querySelector('#hubHistoryToggle')?.addEventListener('click',event=>{state.hubHistoryExpanded=!state.hubHistoryExpanded;localStorage.setItem('task-mecca-hub-history-expanded-v1',state.hubHistoryExpanded?'1':'0');event.currentTarget.setAttribute('aria-expanded',String(state.hubHistoryExpanded));event.currentTarget.querySelector('.hub-history-action').textContent=hubText(state.hubHistoryExpanded?'collapseHistory':'expandHistory');document.querySelector('#hubHistoryItems').hidden=!state.hubHistoryExpanded;});
  const changes=$('#hubUpdateChangesBtn');
  if(changes)changes.addEventListener('click',showAvailableUpdateNotes);
  const up=$('#upgradeBtn');
  if(up)up.addEventListener('click',showAvailableUpdateNotes);
}

async function manageHubProject(button) {
  const action=button.dataset.projectAction, path=button.dataset.projectPath||'', historyID=button.dataset.historyId||'';
  if(['archive','forget'].includes(action) && !await confirmHubAction(action,path,button))return;
  button.disabled=true;
  try {
    const body={action,path,archive_id:historyID};
    if(['archive','forget'].includes(action))body.confirm_path=path;
    const r=await fetch('/api/hub/projects',{method:'POST',headers:{'Content-Type':'application/json','X-Task-Mecca-Action':'1'},body:JSON.stringify(body)});
    const payload=await r.json();
    if(!r.ok)throw Error(payload.error||'Request failed');
    await refreshHub(true);render();
    hubFeedback(hubText('success')+' · '+path);
    document.querySelector('#hubFeedback')?.setAttribute('tabindex','-1');document.querySelector('#hubFeedback')?.focus();
  } catch(error) { await refreshHub(true);render();hubFeedback(hubText('failed')+' '+String(error?.message||error),true); } finally { button.disabled=false; }
}

function backlogBusinessState(task) {
  const file=String(task.file_state||'');
  // A dependency state is valid only for todo; never trust warning/phase state.
  const workflow=task.business_state||task.state;
  if(file==='todo'&&['ready','blocked'].includes(workflow))return workflow;
  return ['todo','doing','hold','done'].includes(file)?file:'';
}
function backlogWarningInactive(reason) {
  return reason.resolved||reason.resolved_at||reason.recovered_at||reason.history||reason.active===false||['resolved','closed','dismissed'].includes(reason.status||reason.state);
}
function backlogWarning(task) {
  const reason=task.attention_reason;
  if(!reason||backlogWarningInactive(reason))return null;
  if(reason.audience==='controller'){
    const review=reason.completion_review;
    // The server wrapper is info even when its nested recovery is actionable.
    // Routine review/finalizing remains informational, never a business state.
    if(reason.type!=='controller_completion_review'||!review||backlogWarningInactive(review)||review.state!=='controller_recovery'||!(review.confirmed_failure||['error','danger'].includes(review.severity)||(review.severity==='warning'&&(review.action_required||review.action))))return null;
    return {...reason,severity:review.severity||reason.severity,message:review.diagnostic||reason.message,action:review.action||reason.action,resume_condition:review.resume_condition||reason.resume_condition,last_observed_at:review.last_observed_at||reason.last_observed_at};
  }
  return reason;
}
function backlogWarningDetails(task,reason) {
  const ko=state.language==='ko',unknown=ko?'미확인':'Unknown';
  // Review since/grace timestamps and the Worker's activity are not evidence
  // of the Controller's last observation. Absent evidence stays unknown.
  const observed=reason.last_observed_at||(reason.type==='controller_completion_review'?null:task.activity?.last_observed_at);
  const actions={investigate_controller_execution:['Controller의 실행 오류·중단 근거를 확인하세요.','Check the evidence of the Controller execution error or interruption.'],investigate_failed_handoff_step:['실패한 인계 단계의 근거를 확인하세요.','Check the evidence for the failed handoff step.'],verify_exact_controller_binding:['정확한 Controller 실행 연결을 확인하세요.','Verify the exact Controller runtime binding.'],verify_controller_runtime_activity:['Controller의 최신 런타임 활동 근거를 확인하세요.','Verify the latest evidence of Controller runtime activity.'],verify_controller_execution_state:['Controller의 실제 실행 상태를 확인하세요.','Verify the Controller execution state.']};
  return {message:reason.message||reason.evidence||unknown,time:observed&&Number.isFinite(Date.parse(observed))?dateTimeLabel(observed):unknown,next:reason.resume_condition||(reason.type==='controller_completion_review'?actions[reason.action]?.[ko?0:1]:null)||reason.action||(ko?'Controller에서 실행 연결과 최신 관측 근거를 확인하세요.':'Ask the Controller to verify the runtime binding and latest observation.')};
}
function backlogWarningLabel(reason) {
  const labels={runtime_unknown:['추적 확인 필요','Check tracking'],runtime_stalled:['활동 확인 필요','Check activity'],execution_interrupted:['실행 중단 확인','Check interruption'],awaiting_runtime:['실행 관측 대기','Awaiting observation'],awaiting_start:['착수 확인 필요','Check start'],binding_pending:['실행 연결 확인','Check binding'],binding_ambiguous:['실행 연결 확인','Check binding'],user_intervention:['사용자 확인 필요','User action needed'],approval_required:['승인 확인 필요','Check approval'],completion_pending:['완료 확인 필요','Check completion']};
  if(reason.type==='controller_completion_review')return state.language==='ko'?'복구 확인 필요':'Check recovery';
  return labels[reason.type]?.[state.language==='ko'?0:1]||(state.language==='ko'?'추적 경고':'Tracking warning');
}
function backlogStatusCell(task) {
  const business=backlogBusinessState(task),reason=backlogWarning(task);
  const warning=reason?`<button type="button" class="backlog-warning" data-backlog-warning="${esc(task.id)}" aria-haspopup="dialog" aria-expanded="false"><svg aria-hidden="true" viewBox="0 0 16 16" width="12" height="12"><path d="M8 1.5 15 14H1Z" fill="none" stroke="currentColor" stroke-linejoin="round"/><path d="M8 5v4m0 2v1" stroke="currentColor"/></svg><span>${esc(backlogWarningLabel(reason))}</span></button>`:'';
  return `${warning}<span class="status ${esc(business)}">${esc(business?stateLabel(business):(state.language==='ko'?'상태 미확인':'Unknown status'))}</span>`;
}
let backlogWarningSurface=null;
function closeBacklogWarning(restoreFocus=false) {
  const current=backlogWarningSurface;if(!current)return;
  backlogWarningSurface=null;current.panel.remove();current.abort.abort();
  current.button?.setAttribute('aria-expanded','false');current.button?.removeAttribute('aria-controls');
  if(restoreFocus){
    const target=current.button?.isConnected?current.button:[...document.querySelectorAll('.task-row[data-id]')].find(row=>row.dataset.id===current.id);
    target?.focus();
  }
}
function bindBacklogWarnings() {
  const buttons=[...document.querySelectorAll('[data-backlog-warning]')];
  const current=backlogWarningSurface;
  if(current){
    const button=buttons.find(b=>b.dataset.backlogWarning===current.id);
    const task=allRowsForView().find(t=>t.id===current.id);
    if(button)current.button=button;
    if(!button||JSON.stringify(backlogWarning(task||{}))!==current.signature||state.language!==current.language)closeBacklogWarning(current.panel.contains(document.activeElement));
    else{button.setAttribute('aria-expanded','true');button.setAttribute('aria-controls','backlogWarningDetails');current.place?.();}
  }
  buttons.forEach(button=>{
    button.addEventListener('keydown',e=>e.stopPropagation());
    button.addEventListener('click',e=>{
      e.preventDefault();e.stopPropagation();
      if(backlogWarningSurface?.id===button.dataset.backlogWarning){closeBacklogWarning(true);return;}
      closeBacklogWarning();
      const task=allRowsForView().find(t=>t.id===button.dataset.backlogWarning),reason=task&&backlogWarning(task);
      if(!reason)return;
      const ko=state.language==='ko',details=backlogWarningDetails(task,reason);
      const panel=document.createElement('section'),abort=new AbortController();
      panel.id='backlogWarningDetails';panel.className='backlog-warning-details';panel.setAttribute('role','dialog');panel.setAttribute('aria-modal','false');panel.setAttribute('aria-labelledby','backlogWarningTitle');panel.tabIndex=-1;
      panel.innerHTML=`<div class="backlog-warning-head"><strong id="backlogWarningTitle">${esc(backlogWarningLabel(reason))}</strong><button type="button" class="action-btn secondary" data-warning-close>${esc(ko?'닫기':'Close')}</button></div><dl><dt>${esc(ko?'사유':'Reason')}</dt><dd>${esc(details.message)}</dd><dt>${esc(ko?'마지막 관측':'Last observed')}</dt><dd>${esc(details.time)}</dd><dt>${esc(ko?'다음 조치':'Next action')}</dt><dd>${esc(details.next)}</dd></dl>`;
      document.body.appendChild(panel);button.setAttribute('aria-expanded','true');button.setAttribute('aria-controls',panel.id);
      backlogWarningSurface={id:task.id,signature:JSON.stringify(reason),language:state.language,button,panel,abort};
      const place=()=>{const anchor=backlogWarningSurface?.button?.getBoundingClientRect();if(!anchor)return;const pad=12;panel.style.left=Math.max(pad,Math.min(anchor.left,innerWidth-panel.offsetWidth-pad))+'px';panel.style.top=Math.max(pad,Math.min(anchor.bottom+6,innerHeight-panel.offsetHeight-pad))+'px';};
      backlogWarningSurface.place=place;place();panel.focus();
      panel.querySelector('[data-warning-close]').onclick=()=>closeBacklogWarning(true);
      panel.addEventListener('keydown',event=>{event.stopPropagation();if(event.key==='Escape'){event.preventDefault();closeBacklogWarning(true);}});
      document.addEventListener('pointerdown',event=>{if(!panel.contains(event.target)&&!backlogWarningSurface?.button?.contains(event.target))closeBacklogWarning();},{capture:true,signal:abort.signal});
      document.addEventListener('focusin',event=>{if(!panel.contains(event.target)&&!backlogWarningSurface?.button?.contains(event.target))closeBacklogWarning();},{signal:abort.signal});
      window.addEventListener('resize',place,{signal:abort.signal});window.addEventListener('scroll',place,{capture:true,signal:abort.signal});
    });
  });
}
function matchesStatusFilter(t, key) {
  if (['todo','ready','doing','hold','blocked','done'].includes(key)) return backlogBusinessState(t) === key;
  return true;
}
function allRowsForView() {
  if(state.listData)return Array.isArray(state.listData.items)?state.listData.items:[];
  let items = Object.values(state.snapshot?.all_items || {});
  if (!state.statusFilters.includes('all')) {
    items = items.filter(t => state.statusFilters.some(key => matchesStatusFilter(t,key)));
  }
  if(state.tagFilters.length){
    items=items.filter(task=>state.tagFilters.every(tag=>(task.tags||[]).includes(tag)));
  }
  const q = state.query.trim().toLowerCase();
  if (q) items = items.filter(t => JSON.stringify([t.id,t.title,t.fields,t.document,t.archive_month]).toLowerCase().includes(q));
  const cmpUpdated = (a,b) => String(updatedAt(a)).localeCompare(String(updatedAt(b))) || String(a.sort_key).localeCompare(String(b.sort_key)) || String(a.id).localeCompare(String(b.id));
  if (state.listSort === 'updated_asc') items.sort(cmpUpdated);
  else if (state.listSort === 'updated_desc') items.sort((a,b)=>-cmpUpdated(a,b));
  else if (state.listSort === 'id_asc') items.sort((a,b)=>String(a.sort_key).localeCompare(String(b.sort_key)) || String(a.id).localeCompare(String(b.id)));
  else if (state.listSort === 'id_desc') items.sort((a,b)=>String(b.sort_key).localeCompare(String(a.sort_key)) || String(b.id).localeCompare(String(a.id)));
  else items.sort(compareRegistration);
  return items;
}
function effectiveListPageSize() {
  return state.listPageMode === 'auto' ? Math.max(1, Number(state.autoListPageSize) || 1) : Math.max(1, Number(state.listPageSize) || 20);
}
function pageInfo() {
  const items = allRowsForView();
  if(state.listData){
    const page=Math.max(1,Number(state.listData.page)||1);
    const pages=Math.max(1,Number(state.listData.pages)||1);
    const pageSize=Math.max(1,Number(state.listData.page_size)||effectiveListPageSize());
    return {items,pageItems:items,page,pages,total:Number(state.listData.total)||0,pageSize};
  }
  const pageSize = effectiveListPageSize();
  const pages = Math.max(1, Math.ceil(items.length / pageSize));
  state.listPage = Math.min(Math.max(1,state.listPage),pages);
  const start = (state.listPage-1)*pageSize;
  return {items, pageItems:items.slice(start,start+pageSize), page:state.listPage, pages, total:items.length, pageSize};
}
function statusFilterBar() {
  const data=currentProjectData()||{};
  const c = data.counts || {};
  const defs = [
    ['all',t('all'),c.all??Object.keys(state.snapshot?.all_items || {}).length],
    ['ready',t('ready'),c.ready||0],
    ['doing',t('working'),c.working||0],
    ['hold',t('hold'),c.hold||0],
    ['blocked',t('blocked'),c.blocked||0],
    ['done',t('done'),c.done||0],
  ];
  return `<div class="status-filter-wrap"><div class="filter-label">${esc(t('status'))}</div><div class="status-filter-bar" role="group" aria-label="${esc(t('status'))}">${defs.map(([k,label,n])=>`<button class="status-filter-btn ${state.statusFilters.includes(k)?'active':''}" data-status-filter="${k}" aria-pressed="${state.statusFilters.includes(k)?'true':'false'}">${esc(label)}<span>${n}</span></button>`).join('')}</div></div>`;
}
function tagFilterBar() {
  const catalog=currentProjectData()?.tag_catalog||{}, stats=Array.isArray(catalog.stats)?catalog.stats:[];
  const used=stats.filter(x=>x.total>0);
  const selected=state.tagFilters.map(tag=>tagChip(tag,true)).join('');
  const explorer=state.tagExplorerOpen?tagExplorerPanel(used):'';
  return `<div class="tag-filter-wrap"><div class="filter-label">${esc(t('tags'))}</div><div class="tag-filter-actions"><div class="tag-filter-selected">${selected||`<span class="tag-empty">${esc(t('noTags'))}</span>`}</div><button type="button" class="tag-explore-btn" id="tagExploreBtn">${esc(t('tagExplore'))} · ${used.length}</button>${state.tagFilters.length?`<button type="button" class="tag-clear-btn" id="tagClearBtn">${esc(t('clearTags'))}</button>`:''}</div></div>${explorer}`;
}
function tagExplorerPanel(stats) {
  const groups={};
  stats.forEach(row=>{(groups[row.namespace]||(groups[row.namespace]=[])).push(row)});
  const registry=new Map((currentProjectData()?.tag_catalog?.registry||[]).map(x=>[x.canonical,x]));
  return `<div class="tag-explorer">${Object.keys(groups).sort().map(ns=>`<section><h3>${esc(ns.toUpperCase())}</h3><div class="tag-stat-list">${groups[ns].sort((a,b)=>b.total-a.total||a.tag.localeCompare(b.tag)).map(row=>{const def=registry.get(row.tag)||{};return `<button type="button" class="tag-stat-row ${state.tagFilters.includes(row.tag)?'active':''}" data-tag-filter="${esc(row.tag)}"><span><strong>${esc(row.tag.split(':')[1]||row.tag)}</strong><small>${esc(def.description||row.description||'')}</small></span><span class="tag-stat-counts"><b>${row.total||0}</b><small>A ${row.active||0} · H ${row.hold||0} · D ${row.done||0}</small></span></button>`}).join('')}</div></section>`).join('')}</div>`;
}
function backlogListTools() {
  return `<div class="backlog-list-tools"><div class="search-wrap"><span class="search-icon" aria-hidden="true">⌕</span><input id="search" value="${esc(state.query)}" placeholder="${esc(t('searchPlaceholder'))}" aria-label="${esc(t('search'))}" autocomplete="off"/><kbd>/</kbd></div></div>`;
}
function backlogListPicker() {
  return `<label class="backlog-picker" title="${esc(t('selectBacklog'))}"><span id="backlogLabel">${esc(t('backlogFolder'))}</span><select id="backlogPicker" aria-label="${esc(t('selectBacklog'))}"></select></label>`;
}
function listControls(info) {
  const autoSelected = state.listPageMode === 'auto';
  const pageValue = autoSelected ? 'auto' : String(state.listPageSize);
  const pageText=t('pageSummary',{page:info.page,pages:info.pages,total:info.total})+(autoSelected?t('autoRowsSummary',{n:info.pageSize}):'')+(state.listRevalidating?(state.language==='ko'?' · 최신 상태 확인 중':' · Checking latest state'):'');
  const data=currentProjectData()||{};
  const preliminary=Boolean(data.pending_reconciliation);
  const attention=preliminary?'—':String((data.counts||{}).attention||0);
  return `<div class="backlog-compact-header"><div class="backlog-compact-title"><strong>${esc(data.repo||t('repository'))}</strong><span class="backlog-crumb">›</span><strong>${esc(t('backlog'))}</strong></div>${backlogListPicker()}${statusFilterBar()}${tagFilterBar()}<span class="backlog-attention">${esc(t('needsAttention'))} ${esc(attention)}</span></div><div class="backlog-compact-toolbar backlog-list-controls">${backlogListTools()}<div class="list-controls"><div class="control-group"><label>${esc(t('sort'))}<select id="listSort"><option value="recently_registered" ${state.listSort==='recently_registered'?'selected':''}>${esc(t('registeredNewest'))}</option><option value="id_desc" ${state.listSort==='id_desc'?'selected':''}>ID ↓</option><option value="id_asc" ${state.listSort==='id_asc'?'selected':''}>ID ↑</option><option value="updated_desc" ${state.listSort==='updated_desc'?'selected':''}>${esc(t('updatedNewest'))}</option><option value="updated_asc" ${state.listSort==='updated_asc'?'selected':''}>${esc(t('updatedOldest'))}</option></select></label><label>${esc(state.language==='ko'?'표시 수':t('perPage'))}<select id="listPageSize"><option value="auto" ${pageValue==='auto'?'selected':''}>${esc(t('autoRows',{n:info.pageSize}))}</option><option value="10" ${pageValue==='10'?'selected':''}>10</option><option value="20" ${pageValue==='20'?'selected':''}>20</option><option value="50" ${pageValue==='50'?'selected':''}>50</option></select></label></div><div class="pager"><button id="prevPage" ${info.page<=1?'disabled':''}>←</button><span>${esc(pageText)}</span><button id="nextPage" ${info.page>=info.pages?'disabled':''}>→</button></div></div></div>`;
}

function listView() {
  const data=currentProjectData()||{};
  const info = pageInfo(), rows = info.pageItems, c = data.counts || {};
  state.selectedIndex = Math.min(Math.max(0,state.selectedIndex), Math.max(0,rows.length-1));
  const meta = data.backlog_selection || {};
  const presence = data.backlog_presence || {};
  const uninitialized = presence.status === 'uninitialized';
  const filterLabel = state.statusFilters.includes('all') ? t('allStatuses') : state.statusFilters.map(stateLabel).join(' + ');
  const head=`<div class="task-list-head"><div>${esc(t('id'))}</div><div>${esc(t('taskColumn'))}</div><div>${esc(t('statusColumn'))}</div><div>${esc(t('agentColumn'))}</div><div>${esc(t('activeColumn'))}</div><div>${esc(t('updatedColumn'))}</div><div></div></div>`;
  const summary = uninitialized ? t('backlogUninitializedSummary') : `${meta.selected ? String(meta.selected).split(/[\\/]/).pop() : ''} · ${info.total} ${t('items')} · ${filterLabel}`;
  const emptyState = `<div class="empty"><strong>${esc(t('backlogUninitializedTitle'))}</strong><div>${esc(t('backlogUninitializedBody'))}</div></div>`;
  const preliminary=Boolean(data.pending_reconciliation);
  const metricValue=key=>preliminary?'—':String(c[key]||0);
  const summaryText=summary+(preliminary?(state.language==='ko'?' · 실행 상태 확인 중':' · Verifying execution state'):'');
  return `${uninitialized?`${listControls(info)}${emptyState}`:`${listControls(info)}${rows.length?`${head}<div class="task-list">${rows.map((task,i)=>{
    const time=task.file_state==='doing'?fmtSec(runningSeconds(task,'active')):(task.file_state==='done'?fmtSec(task.active_seconds):'-');
    const hs=humanSummary(task);
    const sub=hs.purpose||task.scope||'';
    const summaryLine=[hs.change,hs.follow_up?`${t('summaryFollowUp')}: ${hs.follow_up}`:''].filter(Boolean).join(' · ');
    const previewLine=[sub,summaryLine].filter(Boolean).join(' · ');
    const tags=task.tags||[];
    const visibleTags=tags.slice(0,2);
    const hiddenTags=tags.slice(2);
    const taskMeta=[task.source?.label?sourceLink(task.source,true):'',...visibleTags.map(tag=>tagChip(tag,true)),hiddenTags.length?`<span class="tag-overflow" title="${esc(hiddenTags.join(' · '))}">+${hiddenTags.length}</span>`:''].filter(Boolean).join('');
    const updated=updatedAt(task);
    const alias=(task.agent||'').split('/').pop()||'-';
    return `<div class="task-row ${i===state.selectedIndex?'keyboard-selected':''}" data-id="${esc(task.id)}" data-row-index="${i}" tabindex="-1"><div class="task-id">${esc(task.id)}</div><div class="task-main"><div class="task-mobile-id">${esc(task.id)}</div><div class="task-title">${esc(titleOf(task))}</div>${taskMeta?`<div class="task-meta-row">${taskMeta}</div>`:''}${previewLine?`<div class="task-preview">${esc(previewLine)}</div>`:''}</div><div class="state-col">${backlogStatusCell(task)}</div><div class="task-agent"><div>${esc(alias)}</div>${task.archive_month?`<div class="task-sub">archive/${esc(task.archive_month)}</div>`:''}</div><div class="task-active timer live-timer" data-id="${esc(task.id)}">${time}</div><div class="task-updated" title="${esc(dateTimeLabel(updated))}"><strong class="live-updated" data-updated-at="${esc(updated)}">${esc(ago(updated))}</strong><span>${esc(dateTimeLabel(updated,true))}</span></div><div class="chev">›</div></div>`;
  }).join('')}</div>`:`<div class="empty">${esc(t('noMatches'))}</div>`}`}`;
}

function attentionView() {
  const snapshot=state.snapshot||{}, arr=snapshot.attention||[], all=snapshot.all_items||{};
  return `<div class="page-head"><div><div class="eyebrow">${esc(t('operationsEyebrow'))}</div><h1>${esc(t('attention'))}</h1><p class="summary">${esc(t('advisory'))}</p></div></div>${arr.length?arr.map(a=>{const task=all[a.id]||{},label=a.title||healthLabel(a.health),message=a.message||'',resume=a.resume_condition||'';return `<div class="attention-card" data-id="${esc(a.id)}"><div class="task-id">${esc(a.id)}</div><div><strong>${esc(titleOf(task))}</strong><p><b>${esc(label)}</b>${message?` · ${esc(message)}`:''}${resume?` · ${esc(resume)}`:''}</p></div><span class="badge ${a.severity==='danger'||a.health==='worker_missing'||a.health==='stale'?'danger':'warn'}">${esc(label)}</span></div>`}).join(''):`<div class="empty">${esc(t('noAttention'))}</div>`}`;
}
function rootPromptForLanguage(raw,language=state.language) {
  raw=String(raw||'');
  if(!raw.trim())return '';
  const heading=language==='ko'?'한국어':'English';
  const marker='## '+heading;
  const start=raw.indexOf(marker);
  if(start<0)return raw.trim();
  const section=raw.slice(start+marker.length);
  const match=section.match(/\`\`\`(?:text)?\s*\n([\s\S]*?)\n\`\`\`/);
  return (match?.[1]||section.split(/^##\s+/m)[0]||'').trim();
}
function manualRootPromptCard(m) {
  const prompt=rootPromptForLanguage(m?.root_prompt||'',state.language);
  const path=m?.root_prompt_path||'_task_mecca/ROOT_PROMPT.md';
  if(!prompt)return `<section class="root-prompt-card unavailable"><div class="root-prompt-head"><div><strong>${esc(t('rootPromptTitle'))}</strong><span>${esc(t('rootPromptUnavailable'))}</span></div></div></section>`;
  return `<section class="root-prompt-card"><div class="root-prompt-head"><div><strong>${esc(t('rootPromptTitle'))}</strong><span>${esc(t('rootPromptIntro'))}</span></div><div class="root-prompt-path"><span>${esc(t('rootPromptPath'))}</span><code>${esc(path)}</code></div></div><div class="copy-code-wrap root-prompt-code"><button class="copy-code-btn" type="button" aria-label="${esc(t('copyCode'))}" title="${esc(t('copyCode'))}">${COPY_ICON}</button><pre><code>${esc(prompt)}</code></pre></div></section>`;
}
function manualView() {
  const m=state.manualByLanguage[state.language]||{}, tab=state.manualTab||'quick', body=tab==='operations'?(m.session_guide||''):(m.readme||'');
  const rootPrompt=tab==='quick'?manualRootPromptCard(m):'';
  return `<div class="manual-shell"><div class="manual-hero"><div class="eyebrow">${esc(t('help'))}</div><h1>${esc(t('manual'))}</h1><p class="summary">${esc(t('manualIntro'))}</p></div><div class="manual-callout"><strong>${esc(t('dashboardLaunch'))}</strong><div class="copy-code-wrap compact"><button class="copy-code-btn" type="button" aria-label="${esc(t('copyCode'))}" title="${esc(t('copyCode'))}">${COPY_ICON}</button><pre><code>task-mecca web</code></pre></div></div><div class="shortcut-manual"><strong>${esc(t('keyboard'))}</strong><span><kbd>↑/↓</kbd> ${esc(t('move'))}</span><span><kbd>Enter/→</kbd> ${esc(t('open'))}</span><span><kbd>←/Esc</kbd> ${esc(t('back'))}</span><span><kbd>/</kbd> ${esc(t('search'))}</span><span><kbd>PgUp/PgDn</kbd> ${esc(t('page'))}</span><span><kbd>1–9</kbd> ${esc(t('projectShortcut'))}</span><span><kbd>[</kbd>/<kbd>]</kbd> ${esc(t('projectCycle'))}</span></div><div class="manual-tabs"><button class="manual-tab ${tab==='quick'?'active':''}" data-manual-tab="quick">${esc(t('quickStart'))}</button><button class="manual-tab ${tab==='operations'?'active':''}" data-manual-tab="operations">${esc(t('detailedGuide'))}</button></div>${rootPrompt}<div class="section markdown">${markdown(body||t('manualLoading'),{copyCode:true})}</div></div>`;
}
Object.assign(I18N.ko,{
  runtimeCurrentValid:'현재 유효',
  runtimeNeedsCheck:'상태 확인 필요',
  runtimeNoNeedsCheck:'현재 상태 확인이 필요한 Runtime 세션이 없습니다.',
  runtimeTerminalArchived:'종료·보관',
  runtimeStorage:'에이전트 실행 기록 저장소',
  runtimeStorageOpen:'저장소 관리',
  runtimeStorageClose:'저장소 닫기',
  runtimeStorageLoading:'저장소 사용량을 계산하는 중…',
  runtimeStorageTotal:'전체 사용량',
  runtimeStorageRaw:'상세 실행 이벤트',
  runtimeStorageHistory:'종료된 실행 요약',
  runtimeStorageLegacy:'이전 형식 실행 기록',
  runtimeStorageProtected:'정리 보호 대상 Raw 파일',
  runtimeStorageReclaimable:'안전 정리 가능',
  runtimeStorageOldest:'가장 오래된 정리 후보',
  runtimeStoragePolicy:'상세 실행 이벤트 {raw}일 · 종료 요약 {days}일 · 최대 {max}건',
  runtimeCleanup:'안전 정리',
  runtimeCleanupNone:'현재 정책 기준으로 안전하게 정리할 기록이 없습니다.',
  runtimeCleanupPreview:'정리 대상: 파일 {files}개 · 이력 {attempts}건 · 약 {bytes}',
  runtimeCleanupConfirm:'현재 실행 중이거나 상태가 불확실한 세션의 기록은 보호합니다. 정리 조건이 확인된 에이전트 실행 기록 약 {bytes}를 정리할까요?',
  runtimeCleanupRunning:'정리 중…',
  runtimeCleanupDone:'에이전트 실행 기록 {bytes}를 정리했습니다.',
  runtimeFiles:'파일 {n}개',
  runtimeRootSessions:'세션',
  runtimeRootActive:'현재 실행 세션',
  runtimeRootNeedsCheck:'확인 필요 세션',
  runtimeRootPrevious:'종료된 실행 세션',
  runtimeRootCleanupEligible:'정리 가능 세션',
  runtimeRootAgents:'Agent {n}',
  runtimeRootAttempts:'Attempt {n}',
  runtimeRootCreated:'개설',
  runtimeRootObservedStart:'관측 시작',
  runtimeRootLastActivity:'마지막 활동',
  runtimeRootID:'Session ID',
  runtimeRootProvider:'Provider',
  runtimeRootCurrentCount:'현재 {n}',
  runtimeRootNeedsCount:'확인 필요 {n}',
  runtimeRootTerminalCount:'종료 {n}',
  runtimeRootShowPrevious:'이전 Sessions 보기',
  runtimeRootHidePrevious:'이전 Sessions 닫기',
  runtimeRootLoading:'Session 이력을 불러오는 중…',
  runtimeRootEmpty:'이전 Session이 없습니다.',
  runtimeRootPage:'{page} / {pages} 페이지 · 세션 {total}개',
  runtimeRootCleanup:'Root 기록 정리',
  runtimeRootCleanupConfirm:'{name} Session과 그 하위 Runtime 기록 약 {bytes}를 정리할까요? canonical backlog/Git과 Hook 설정은 유지됩니다.',
  runtimeRootCleanupDone:'Session 기록 {bytes}를 정리했습니다.',
  runtimeRootInactiveTerminal:'7일 이상 미활동 · 정리 가능',
  runtimeRootTerminal:'종료됨',
  runtimeRootNeedsCheckStatus:'상태 확인 필요',
  runtimeRootActiveStatus:'현재 실행 관측',
  runtimeRootFallbackHint:'확인된 세션 이름이나 T3 제목이 없어 기본 이름을 표시합니다.',
  runtimeRootDefaultName:'기본 이름',
  runtimeRootT3Title:'T3 제목',
  runtimeRootNameUnavailable:'이름 확인 필요',
});
Object.assign(I18N.ko,{
  runtimeHookOnboardingTitle:'Runtime 관측 설정이 아직 완료되지 않았습니다.',
  runtimeHookOnboardingBody:'아직 실사용 Provider를 확정할 수 없습니다. 사용할 Provider의 Hook만 설정해도 되며, 사용하지 않는 Agent의 Hook은 켤 필요가 없습니다.',
  runtimeHookOnboardingEnable:'{provider} Hook 설정',
  runtimeHookReapply:'{provider} 설정 다시 적용',
  runtimeHookInUseTitle:'현재 사용 중인 {provider}의 Runtime Hook을 확인하세요.',
  runtimeHookInUseBody:'백로그/현재 Root 근거상 이 Provider가 실사용 중이지만 Hook이 꺼져 있거나 현재 세션에서 관측되지 않습니다. 다른 Agent의 Hook이 켜져 있어도 이 경고는 해제되지 않습니다.',
  runtimeHookInUseUnconfigured:'{provider}가 현재 실사용 중이지만 Task Mecca Hook 설정이 없습니다.',
  runtimeHookInUseNotObserved:'{provider}가 현재 실사용 중이고 설정 파일도 존재하지만 현재 Runtime Hook 신호가 확인되지 않습니다. Agent 앱에서 Hook 활성화·신뢰 상태를 확인하세요.',
  runtimeHookNewRootRequired:'설정 또는 활성화 후에는 새 Session을 시작하세요. 이미 열려 있는 Root에는 SessionStart/기존 Agent Start 이벤트가 소급 적용되지 않습니다.',
  runtimeHookAgentGuide:'{provider} 앱에서 켜는 방법',
  runtimeHookDesktop:'Desktop',
  runtimeHookCLI:'CLI',
  runtimeHookDesktopCLI:'Desktop / CLI / IDE',
  runtimeHookCodexDesktopGuide:'프롬프트 입력창 좌측 하단의 Hooks에서 Task Mecca Hook을 활성화하고, 새로 추가되거나 변경된 Hook이면 Review/Trust까지 완료하세요.',
  runtimeHookCodexCLIGuide:'/hooks를 열어 Project Hook을 확인하고 Review/Trust/Enable 하세요. 전역 설정에 [features] hooks = false가 있으면 true로 바꾸거나 해당 비활성화를 제거해야 합니다.',
  runtimeHookClaudeAppGuide:'Task Mecca의 설정 버튼은 프로젝트 .claude/settings.json에 Hook을 추가합니다. 프로젝트를 trusted 상태로 연 뒤 /hooks에서 설정 출처를 확인하세요(/hooks는 확인용 읽기 전용). Claude Code의 terminal, IDE, Desktop은 같은 Hook 이벤트를 사용합니다.'
});
Object.assign(I18N.en,{
  runtimeHookOnboardingTitle:'Runtime observation is not configured yet.',
  runtimeHookOnboardingBody:'Task Mecca cannot identify the active provider yet. Configure only the provider you actually use; unused agent Hooks do not need to be enabled.',
  runtimeHookOnboardingEnable:'Configure {provider} Hooks',
  runtimeHookReapply:'Reapply {provider} setup',
  runtimeHookInUseTitle:'Check Runtime Hooks for the active provider: {provider}.',
  runtimeHookInUseBody:'Backlog/current Root evidence shows this provider is in use, but its Hook is disabled or not being observed in the current session. Enabling a different agent does not clear this warning.',
  runtimeHookInUseUnconfigured:'{provider} is currently in use but Task Mecca Hooks are not configured.',
  runtimeHookInUseNotObserved:'{provider} is currently in use and the project Hook file exists, but no current Runtime Hook signal is observed. Check Hook enablement and trust in the agent app.',
  runtimeHookNewRootRequired:'After setup or enablement, start a new Session. SessionStart and existing Agent Start events from an already-open Root are not backfilled.',
  runtimeHookAgentGuide:'Enable in {provider}',
  runtimeHookDesktop:'Desktop',
  runtimeHookCLI:'CLI',
  runtimeHookDesktopCLI:'Desktop / CLI / IDE',
  runtimeHookCodexDesktopGuide:'Use Hooks at the lower-left of the prompt composer to enable the Task Mecca Hook. Review/Trust newly added or changed Hooks when prompted.',
  runtimeHookCodexCLIGuide:'Open /hooks to inspect the Project Hook and Review/Trust/Enable it. If global config contains [features] hooks = false, set it to true or remove that disablement.',
  runtimeHookClaudeAppGuide:'Task Mecca setup writes the project .claude/settings.json. Open the project as trusted, then use /hooks to verify the source (/hooks is read-only). Claude Code terminal, IDE, and Desktop use the same Hook events.'
});

Object.assign(I18N.en,{
  runtimeCurrentValid:'Current valid',
  runtimeNeedsCheck:'Needs verification',
  runtimeNoNeedsCheck:'No runtime session currently needs verification.',
  runtimeTerminalArchived:'Terminal / archived',
  runtimeStorage:'Agent execution record storage',
  runtimeStorageOpen:'Manage storage',
  runtimeStorageClose:'Close storage',
  runtimeStorageLoading:'Calculating runtime storage usage…',
  runtimeStorageTotal:'Total usage',
  runtimeStorageRaw:'Detailed execution events',
  runtimeStorageHistory:'Completed execution summaries',
  runtimeStorageLegacy:'Legacy-format execution records',
  runtimeStorageProtected:'Raw files protected from cleanup',
  runtimeStorageReclaimable:'Safely reclaimable',
  runtimeStorageOldest:'Oldest cleanup candidate',
  runtimeStoragePolicy:'Detailed events {raw} days · finished summaries {days} days · max {max} records',
  runtimeCleanup:'Safe cleanup',
  runtimeCleanupNone:'No runtime records are safely cleanable under the current policy.',
  runtimeCleanupPreview:'Cleanup: {files} files · {attempts} history records · about {bytes}',
  runtimeCleanupConfirm:'Active and uncertain session records stay protected. Clean about {bytes} of agent execution records that satisfy retention conditions?',
  runtimeCleanupRunning:'Cleaning…',
  runtimeCleanupDone:'Cleaned {bytes} of agent execution records.',
  runtimeFiles:'{n} files',
  runtimeRootSessions:'Sessions',
  runtimeRootProvider:'Provider',
  runtimeRootActive:'Current execution sessions',
  runtimeRootNeedsCheck:'Sessions needing verification',
  runtimeRootPrevious:'Previous execution sessions',
  runtimeRootCleanupEligible:'Cleanup eligible',
  runtimeRootAgents:'{n} agents',
  runtimeRootAttempts:'{n} attempts',
  runtimeRootCreated:'Created',
  runtimeRootObservedStart:'First observed',
  runtimeRootLastActivity:'Last activity',
  runtimeRootID:'Session ID',
  runtimeRootCurrentCount:'Current {n}',
  runtimeRootNeedsCount:'Needs check {n}',
  runtimeRootTerminalCount:'Terminal {n}',
  runtimeRootShowPrevious:'View previous Sessions',
  runtimeRootHidePrevious:'Close previous Sessions',
  runtimeRootLoading:'Loading Session history…',
  runtimeRootEmpty:'No previous Sessions.',
  runtimeRootPage:'Page {page} / {pages} · {total} sessions',
  runtimeRootCleanup:'Clean session records',
  runtimeRootCleanupConfirm:'Clean about {bytes} of runtime records for Session {name}? Canonical backlog/Git and Hook settings are preserved.',
  runtimeRootCleanupDone:'Cleaned {bytes} of Session runtime records.',
  runtimeRootInactiveTerminal:'Inactive for 7+ days · cleanup eligible',
  runtimeRootTerminal:'Terminal',
  runtimeRootNeedsCheckStatus:'Needs verification',
  runtimeRootActiveStatus:'Current execution observed',
  runtimeRootFallbackHint:'A default name is shown because no verified session name or T3 title is available.',
  runtimeRootDefaultName:'Default name',
  runtimeRootT3Title:'T3 title',
  runtimeRootNameUnavailable:'Name needs verification',
});

Object.assign(I18N.ko,{
  runtimeHookApproveSetup:'승인 설정',
  runtimeHookDisabled:'관측 꺼짐',
  runtimeHookDisabledGuide:'이 기기에서 해당 Provider의 새 관측 기록이 중단되었습니다. 기존 프로젝트 Hook이 남아 있어도 기록하지 않습니다.',
  runtimeHookDeviceEnableConfirm:'{provider}의 사용자 전역 Task Mecca Hook을 설정하고 이 기기의 관측을 다시 켭니다. 신뢰 승인은 앱에서 직접 해야 합니다. 계속할까요?',
  runtimeHookDeviceDisableConfirm:'이 기기에서 {provider} 관측을 끕니다. 기존 기록과 다른 Provider·다른 Hook은 유지됩니다. 계속할까요?'
});
Object.assign(I18N.en,{
  runtimeHookApproveSetup:'Set up approval',
  runtimeHookDisabled:'Observation off',
  runtimeHookDisabledGuide:'New observations for this provider are paused on this device, even if a project Hook remains installed.',
  runtimeHookDeviceEnableConfirm:'Install the user-level Task Mecca {provider} Hook and resume observation on this device? Trust approval still happens in the app.',
  runtimeHookDeviceDisableConfirm:'Pause {provider} observation on this device? Existing history, other providers and other Hooks remain unchanged.'
});

function fmtBytes(value) {
  let n=Math.max(0,Number(value)||0);
  const units=['B','KB','MB','GB'];
  let i=0;
  while(n>=1024&&i<units.length-1){n/=1024;i++;}
  const digits=i===0?0:n>=100?0:n>=10?1:2;
  return `${n.toFixed(digits)} ${units[i]}`;
}
function runtimeStoragePanel() {
  if(!state.runtimeStorageOpen)return '';
  if(state.runtimeStorageLoading)return `<section class="runtime-storage-panel"><div class="runtime-storage-loading">${esc(t('runtimeStorageLoading'))}</div></section>`;
  if(state.runtimeStorageError)return `<section class="runtime-storage-panel"><div class="runtime-history-error">${esc(state.runtimeStorageError)}</div></section>`;
  const r=state.runtimeStorage||{}, cleanup=r.cleanup||{}, policy=r.retention||{};
  const ko=state.language==='ko';
  const reclaim=Number(cleanup.reclaimable_bytes||0);
  return `<section class="runtime-storage-panel">
    <div class="runtime-storage-head"><div><h3>${esc(t('runtimeStorage'))}</h3><p>${esc(t('runtimeStoragePolicy',{raw:policy.raw_days||7,days:policy.history_days||90,max:policy.history_max_attempts||2000}))}</p></div><strong>${esc(fmtBytes(r.total_bytes||0))}</strong></div>
    <div class="runtime-storage-grid">
      <div><span>${esc(t('runtimeStorageRaw'))}</span><strong>${esc(fmtBytes(r.raw?.bytes||0))}</strong><small>${esc(t('runtimeFiles',{n:r.raw?.files||0}))}</small></div>
      <div><span>${esc(t('runtimeStorageHistory'))}</span><strong>${esc(fmtBytes(r.history?.bytes||0))}</strong><small>${Number(r.history_attempts||0)} attempts</small></div>
      <div><span>${esc(t('runtimeStorageLegacy'))}</span><strong>${esc(fmtBytes(r.legacy?.bytes||0))}</strong><small>${esc(t('runtimeFiles',{n:r.legacy?.files||0}))}</small></div>
      <div><span>${esc(t('runtimeStorageProtected'))}</span><strong>${esc(fmtBytes(r.protected_raw?.bytes||0))}</strong><small>${esc(t('runtimeFiles',{n:r.protected_raw?.files||0}))}</small></div>
    </div>
    <p class="runtime-storage-note">${esc(ko?'정리 보호 대상 Raw 파일은 상세 실행 이벤트에 이미 포함됩니다. 활성·미확정 실행이 하나라도 포함된 날짜별 파일 전체가 보호될 수 있습니다.':'Protected raw files are already included in detailed events. A dated file containing any active or uncertain execution may be protected in full.')}</p>
    <div class="runtime-cleanup-preview">
      <div><span>${esc(t('runtimeStorageReclaimable'))}</span><strong>${esc(fmtBytes(reclaim))}</strong></div>
      ${cleanup.oldest_candidate_at?`<div><span>${esc(t('runtimeStorageOldest'))}</span><strong>${esc(dateTimeLabel(cleanup.oldest_candidate_at,true))}</strong></div>`:''}
    </div>
    <p class="runtime-storage-note">${reclaim>0?esc(t('runtimeCleanupPreview',{files:cleanup.candidate_files||0,attempts:cleanup.candidate_attempts||0,bytes:fmtBytes(reclaim)})):esc(ko?'현재 정리 조건을 충족한 기록이 없습니다. 최신 기록이거나 미종료 실행이 섞인 날짜별 파일일 수 있습니다.':'No records currently qualify for cleanup. The files may be recent or contain unfinished executions.')}</p>
    <button class="runtime-cleanup-btn" id="runtimeCleanupBtn" ${reclaim<=0?'disabled':''}>${esc(t('runtimeCleanup'))}</button>
  </section>`;
}

function runtimeStateLabel(value) {
  return {
    starting:t('runtimeStateStarting'),
    running:t('runtimeStateRunning'),
    waiting_user:t('runtimeStateWaitingUser'),
    waiting_approval:t('runtimeStateWaitingApproval'),
    interrupted:t('runtimeStateInterrupted'),
    completed:t('runtimeStateCompleted'),
    errored:t('runtimeStateErrored'),
    shutdown:t('runtimeStateShutdown'),
    runtime_unknown:t('runtimeStateUnknown'),
  }[value]||value||t('runtimeStateUnknown');
}
function runtimeBindingLabel(value) {
  return value==='bound'?t('runtimeBound'):value==='ambiguous'?t('runtimeAmbiguous'):t('runtimeUnbound');
}
function runtimeElapsedSeconds(attempt) {
  if(attempt?.terminal || !attempt?.started_at)return Math.max(0,Number(attempt?.elapsed_ms||0)/1000);
  const started=new Date(attempt.started_at).getTime();
  if(Number.isNaN(started))return Math.max(0,Number(attempt?.elapsed_ms||0)/1000);
  return Math.max(0,(Date.now()-started)/1000);
}
function runtimeTransitionLabel(row) {
  if(row?.kind==='binding')return `${t('runtimeBinding')} · ${runtimeBindingLabel(row.reason)}`;
  return runtimeStateLabel(row?.state);
}
function runtimeAttemptCard(attempt,findings) {
  const name=attempt.agent_path||attempt.runtime_agent_id||attempt.attempt_id;
  const task=attempt.task_id||'-';
  const last=attempt.last_activity_at||attempt.last_observed_at||'';
  const active=attempt.active_time_available&&attempt.observed_active_ms!=null?fmtSec(Number(attempt.observed_active_ms)/1000):t('runtimeUnavailable');
  const waiting=fmtSec(Number(attempt.waiting_ms||0)/1000);
  const transitions=(attempt.recent_transitions||[]).slice(-8);
  const bindingClass=attempt.binding_state==='ambiguous'?'danger':attempt.binding_state==='unbound'?'warn':'ok';
  const terminalClass=['errored','interrupted','shutdown'].includes(attempt.current_state)?'danger':attempt.current_state==='completed'?'ok':'';
  const findingHTML=(findings||[]).map(x=>`<span class="badge ${x.severity==='warning'?'warn':x.severity==='error'?'danger':''}">${esc(x.code)}</span>`).join('');
  const attentionState=['waiting_user','waiting_approval','errored','interrupted','shutdown'].includes(attempt.current_state);
  const attentionFinding=(findings||[]).some(x=>x.severity==='warning'||x.severity==='error');
  const openByDefault=attentionState||attentionFinding;
  const disclosureKey=String(attempt.attempt_id||attempt.runtime_agent_id||name||'runtime-attempt');
  const hasRememberedOpen=Object.prototype.hasOwnProperty.call(state.runtimeAttemptDisclosure,disclosureKey);
  const isOpen=hasRememberedOpen?Boolean(state.runtimeAttemptDisclosure[disclosureKey]):openByDefault;
  const historyOpen=Boolean(state.runtimeTransitionDisclosure[disclosureKey]);
  const elapsedAttrs=`class="runtime-elapsed" data-started-at="${esc(attempt.started_at||'')}" data-ended-at="${esc(attempt.ended_at||'')}" data-elapsed-ms="${Number(attempt.elapsed_ms||0)}"`;
  return `<details id="runtime-attempt-${esc(encodeURIComponent(disclosureKey))}" class="runtime-attempt-card runtime-attempt-disclosure" data-runtime-attempt-key="${esc(disclosureKey)}" ${isOpen?'open':''}>
    <summary class="runtime-attempt-summary">
      <div class="runtime-attempt-identity">
        <div class="runtime-attempt-name">${esc(name)}</div>
        <div class="runtime-attempt-sub">${esc(attempt.provider||'-')} · ${esc(task)}</div>
      </div>
      <div class="runtime-attempt-badges">
        <span class="status ${esc(attempt.current_state||'runtime_unknown')} ${terminalClass}">${esc(runtimeStateLabel(attempt.current_state))}</span>
        <span class="badge ${bindingClass}">${esc(runtimeBindingLabel(attempt.binding_state))}</span>
      </div>
      <div class="runtime-attempt-glance">
        <div><span>${esc(t('runtimeElapsed'))}</span><strong ${elapsedAttrs}>${esc(fmtSec(runtimeElapsedSeconds(attempt)))}</strong></div>
        <div><span>${esc(t('runtimeLastActivity'))}</span><strong title="${esc(dateTimeLabel(last))}">${esc(last?ago(last):'-')}</strong></div>
      </div>
      <span class="runtime-attempt-chevron" aria-hidden="true">›</span>
    </summary>
    <div class="runtime-attempt-detail">
      <div class="runtime-meta-grid">
        <div><span>${esc(t('runtimeAttempt'))}</span><strong title="${esc(attempt.attempt_id||'')}">${esc(attempt.attempt_id||'-')}</strong></div>
        <div><span>${esc(t('runtimeId'))}</span><strong title="${esc(attempt.runtime_agent_id||'')}">${esc(attempt.runtime_agent_id||'-')}</strong></div>
        <div><span>${esc(t('runtimeStarted'))}</span><strong>${esc(dateTimeLabel(attempt.started_at,true))}</strong></div>
        <div><span>${esc(t('runtimeEnded'))}</span><strong>${esc(dateTimeLabel(attempt.ended_at,true))}</strong></div>
        <div><span>${esc(t('runtimeObservedActive'))}</span><strong>${esc(active)}</strong></div>
        <div><span>${esc(t('runtimeWaiting'))}</span><strong>${esc(waiting)}</strong></div>
      </div>
      ${findingHTML?`<div class="runtime-findings">${findingHTML}</div>`:''}
      <details class="runtime-history" data-runtime-history-key="${esc(disclosureKey)}" ${historyOpen?'open':''}>
        <summary>${esc(t('runtimeRecentTransitions'))} · ${transitions.length}</summary>
        <div class="runtime-transition-list">
          ${transitions.length?transitions.map(row=>`<div class="runtime-transition"><time>${esc(dateTimeLabel(row.at,true))}</time><strong>${esc(runtimeTransitionLabel(row))}</strong><span>${esc((row.evidence_source||'-')+'/'+(row.observation_quality||'-'))}</span></div>`).join(''):`<div class="worker-empty">-</div>`}
        </div>
      </details>
    </div>
  </details>`;
}
function runtimeHookStateLabel(stateValue) {
  return stateValue==='disabled'?t('runtimeHookDisabled'):stateValue==='observed'?t('runtimeHookObserved'):stateValue==='source_unresolved'?t('runtimeHookSourceUnresolved'):stateValue==='verification_required'?t('runtimeHookVerificationRequired'):t('runtimeHookUnconfigured');
}
function runtimeHookStateClass(stateValue) {
  return stateValue==='observed'?'ok':stateValue==='verification_required'||stateValue==='source_unresolved'?'warn':'';
}
function runtimeHookGuidance(hook) {
  if(hook?.observation_enabled===false)return t('runtimeHookDisabledGuide');
  const events=hook?.observed_events||{};
  const activityOnly=Boolean(events.activity)&&!events.start;
  if(hook?.in_use&&hook?.needs_attention) {
    if(!hook?.configured)return t('runtimeHookInUseUnconfigured',{provider:String(hook?.provider||'').toUpperCase()});
    return t('runtimeHookInUseNotObserved',{provider:String(hook?.provider||'').toUpperCase()});
  }
  if(hook?.provider==='codex') {
    if(!hook?.configured)return t('runtimeCodexUnconfigured');
    if(activityOnly)return t('runtimeCodexActivityOnly');
    if(hook?.state==='observed')return t('runtimeCodexObserved');
    return t('runtimeCodexVerify');
  }
  if(!hook?.configured)return t('runtimeClaudeUnconfigured');
  if(activityOnly)return t('runtimeClaudeActivityOnly');
  if(hook?.state==='observed')return t('runtimeClaudeObserved');
  return t('runtimeClaudeVerify');
}
function runtimeHookEventChip(label,received) {
  return `<span class="runtime-hook-event ${received?'received':''}"><b>${esc(label)}</b><span>${esc(received?t('runtimeHookReceived'):t('runtimeHookNotObserved'))}</span></span>`;
}
function runtimeHookCard(hook) {
  const events=hook?.observed_events||{}, provider=String(hook?.provider||'').toUpperCase();
  const last=hook?.last_observed_at||'';
  return `<article class="runtime-hook-card">
    <div class="runtime-hook-card-head">
      <div class="runtime-hook-identity"><strong>${esc(provider)}</strong></div>
      <span class="badge ${runtimeHookStateClass(hook?.state)}">${esc(runtimeHookStateLabel(hook?.state))}</span>
    </div>
    <p class="runtime-hook-guidance">${esc(runtimeHookGuidance(hook))}</p>
    <div class="runtime-hook-events">
      ${runtimeHookEventChip(t('runtimeHookActivity'),Boolean(events.activity))}
      ${runtimeHookEventChip(t('runtimeHookStart'),Boolean(events.start))}
      ${runtimeHookEventChip(t('runtimeHookStop'),Boolean(events.stop))}
    </div>
    ${last?`<div class="runtime-hook-last">${esc(t('runtimeHookLastObserved'))} · ${esc(ago(last))}</div>`:''}
    ${hook?.in_use&&hook?.state!=='observed'?`<div class="runtime-hook-apply-note">${esc(t('runtimeHookNewRootRequired'))}</div>`:''}
    <div class="runtime-hook-actions"><button class="runtime-hook-action" data-runtime-hook-action="enable" data-scope="device" data-provider="${esc(hook?.provider||'')}">${esc(t('runtimeHookApproveSetup'))}</button><button class="runtime-hook-action secondary" data-runtime-hook-action="disable" data-scope="device" data-provider="${esc(hook?.provider||'')}">${esc(t('runtimeHookDisable'))}</button><button class="runtime-hook-action secondary" data-runtime-hook-trust="${esc(hook?.provider||'')}" aria-expanded="${state.runtimeHookGuideProvider===hook?.provider}" aria-controls="runtime-hook-guide-workload-${esc(hook?.provider||'')}">${esc(t('runtimeHookTrustAction',{provider}))}</button></div>
    ${runtimeHookProviderGuide(hook)}
  </article>`;
}
function runtimeHistoryRow(attempt) {
  const label=attempt.agent_path||attempt.runtime_agent_id||attempt.attempt_id||'-';
  const ended=attempt.ended_at||attempt.last_observed_at||'';
  const elapsed=fmtSec(Number(attempt.elapsed_ms||0)/1000);
  return `<div class="runtime-history-row">
    <div class="runtime-history-main"><strong title="${esc(label)}">${esc(label)}</strong><span>${esc((attempt.provider||'-').toUpperCase())} · ${esc(attempt.attempt_id||'-')}</span></div>
    <span class="status ${esc(attempt.current_state||'runtime_unknown')}">${esc(runtimeStateLabel(attempt.current_state))}</span>
    <div class="runtime-history-meta"><span>${esc(dateTimeLabel(ended,true))}</span><span>${esc(elapsed)}</span><span>${esc(runtimeBindingLabel(attempt.binding_state))}</span></div>
  </div>`;
}
function runtimeHistoryPanel(meta={}) {
  const history=state.runtimeHistory||{}, items=history.items||[];
  if(!state.runtimeHistoryOpen)return '';
  const retention=history.retention||meta.retention||{};
  const page=Number(history.page||1), pages=Number(history.total_pages||0), total=Number(history.total||0);
  const policy=t('runtimeHistoryRetention',{
    raw:Number(retention.raw_days||7),
    days:Number(retention.history_days||90),
    max:Number(retention.history_max_attempts||2000)
  });
  const content=state.runtimeHistoryLoading
    ? `<div class="runtime-history-loading">${esc(t('runtimeHistoryLoading'))}</div>`
    : state.runtimeHistoryError
      ? `<div class="runtime-history-error">${esc(state.runtimeHistoryError)}</div>`
      : items.length
        ? `<div class="runtime-history-list">${items.map(runtimeHistoryRow).join('')}</div>`
        : `<div class="runtime-history-empty">${esc(t('runtimeHistoryEmpty'))}</div>`;
  const pager=(!state.runtimeHistoryLoading&&!state.runtimeHistoryError&&pages>1)
    ? `<div class="runtime-history-pager">
        <button data-runtime-history-page="${Math.max(1,page-1)}" ${page<=1?'disabled':''}>←</button>
        <span>${esc(t('runtimeHistoryPage',{page,pages,total}))}</span>
        <button data-runtime-history-page="${Math.min(pages,page+1)}" ${page>=pages?'disabled':''}>→</button>
      </div>`
    : (!state.runtimeHistoryLoading&&!state.runtimeHistoryError
        ? `<div class="runtime-history-page-label">${esc(t('runtimeHistoryPage',{page:pages?Math.min(page,pages):0,pages,total}))}</div>`
        : '');
  return `<section class="runtime-history-panel">
    <div class="runtime-history-head"><div><h3>${esc(t('runtimeHistoryTitle'))}</h3><p>${esc(policy)}</p></div></div>
    ${content}${pager}
  </section>`;
}
function runtimeRootStatusLabel(status) {
  return {
    active:t('runtimeRootActiveStatus'),
    needs_check:t('runtimeRootNeedsCheckStatus'),
    terminal:t('runtimeRootTerminal'),
    inactive_terminal:t('runtimeRootInactiveTerminal'),
  }[status]||status||'-';
}
function runtimeRootStatusClass(status) {
  return status==='active'?'ok':status==='needs_check'?'warn':status==='inactive_terminal'?'warn':'';
}
function runtimeRootNameHint(root) {
  if(root._scopedKey&&root.display_name_source==='task_mecca_fallback')return `<span class="runtime-root-fallback">${esc(state.language==='ko'?'표시 이름 미확인':'Name unverified')}</span>`;
  return root.display_name_source==='task_mecca_fallback'
    ? `<span class="runtime-root-fallback" title="${esc(t('runtimeRootFallbackHint'))}">${esc(t(root.display_name_status==='unavailable'?'runtimeRootNameUnavailable':'runtimeRootDefaultName'))}</span>`
    : root.display_name_source==='t3_title'
      ? `<span class="runtime-root-fallback">${esc(t('runtimeRootT3Title'))}</span>` : '';
}
function workloadSessionIdentity(root){
  const ko=state.language==='ko',known=root.relation_status==='verified';
  const role=known?({root:'Root',controller:'Controller',worker:'Worker',registrar:'Registrar',reviewer:'Reviewer'}[root.role]||(ko?'역할 미확인':'Role unknown')):(ko?'관계 미확인':'Relationship unverified');
  const nameSource=root.display_name_source==='t3_title'?'T3':root.display_name_source==='provider_name'?(ko?'네이티브 이름':'Native name'):(ko?'기본 표시':'Fallback');
  const freshness=root.display_name_checked_at?dateTimeLabel(root.display_name_checked_at,true):(ko?'조회 시각 미확인':'Check time unknown');
  const failure=root.name_failure?(ko?'호스트 이름 미확인; 후보 또는 기본 표시 사용':'Host name unverified; using candidate or fallback'):'';
  return `<div class="session-relation"><strong>${esc(role)}</strong>${root.group_id?` · ${esc(root.group_id)}`:''}</div><div class="session-name-provenance"><span>${esc(nameSource)} · ${esc(freshness)}</span>${failure?`<span>${esc(failure)}</span>`:''}</div>`;
}
// Official names remain in selected detail. Never derive a compact alias or G
// from a native/T3 title; nullable generation comes only from typed continuity.
function workloadSessionName(root,presentation=null){
  const ko=state.language==='ko',role=root.relation_status==='verified'?(root.role==='root'?'Root':activityDisplayRole(root.role,ko)):workflowText(ko,'역할 미확인','Role unverified');
  const actorName=presentation?.actor_name_source==='bound_runtime_agent_path'&&typeof presentation.actor_name==='string'&&presentation.actor_name.trim()?presentation.actor_name:null;
  const name=actorName||(presentation?.name_verified===true?workflowText(ko,'이름은 상세에서 확인','Name in details'):workflowText(ko,'이름 미확인','Name unverified'));
  return role+' · '+name+' · '+reviewGenerationLabel(presentation,ko);
}

function workloadSessionExecution(root){
 const ko=state.language==='ko',e=root.execution;
 if(!e)return `<p class="session-execution">${esc(ko?'현재 호스트 실행: 미확인':'Current host execution: unverified')}</p>`;
 const verified=e.official_current===true;
 const stateLabel=verified?runtimeStateLabel(e.state):(ko?'미확인':'Unverified');
 return `<p class="session-execution"><strong>${esc(ko?'현재 호스트 실행':'Current host execution')}: ${esc(stateLabel)}</strong> · ${esc(e.observed_at?dateTimeLabel(e.observed_at,true):(ko?'조회 시각 미확인':'Check time unknown'))}${!verified?` · ${esc(ko?'현재 실행을 확인하지 못했습니다. 저장된 기록은 아래에서 확인하세요.':'Current execution could not be verified. Stored records remain below.')}`:''}</p>`;
}
function runtimeRootCard(root,attempts,findingsByAttempt,attemptRootMap) {
  const key=root._scopedKey||String(root.root_session_id||root.provider_session_id||root.display_name||'root');
  const disclosure=root._scopedKey?state.workloadSessionDisclosure:state.runtimeRootDisclosure;
  const remembered=Object.prototype.hasOwnProperty.call(disclosure,key);
  const defaultOpen=root._scopedKey?root._defaultOpen:(root.status==='active'||root.status==='needs_check');
  const open=remembered?Boolean(disclosure[key]):defaultOpen;
  const sessionAttempts=attempts.filter(a=>attemptRootMap[a.attempt_id]===root.root_session_id);
  const createdLabel=root.created_at_source==='provider_metadata'?t('runtimeRootCreated'):t('runtimeRootObservedStart');
  const providerID=root.provider_session_id||'-';
  const cleanupBadge=root.cleanup_eligible?`<span class="badge warn">${esc(t('runtimeRootCleanupEligible'))}</span>`:'';
  return `<details class="runtime-root-card" data-runtime-root-key="${esc(key)}" ${open?'open':''}>
    <summary class="runtime-root-summary" ${root._scopedKey?`id="session-summary-${esc(encodeURIComponent(key))}"`: ''}>
      <div class="runtime-root-title-wrap">
        <div class="runtime-root-title">${esc(root._scopedKey?workloadSessionName(root,root._presentation):(root.display_name||'Session'))} ${runtimeRootNameHint(root)}</div>
        ${root._scopedKey?workloadSessionIdentity(root):''}${root._scopedKey&&(root.role==='reviewer'||root._presentation?.purpose_verified)?'<div class="session-review-summary">'+esc(reviewPresentationSummary(root._presentation,state.language==='ko'))+'</div>':''}
        <div class="runtime-root-id"><span>${esc(t('runtimeRootProvider'))} <strong>${esc(String(root.provider||'-').toUpperCase())}</strong></span>${root._scopedKey?'':`<span>${esc(t('runtimeRootID'))} <strong title="${esc(providerID)}">${esc(providerID)}</strong></span>`}</div>
      </div>
      <div class="runtime-root-badges">
        <span class="badge ${runtimeRootStatusClass(root.status)}">${root._scopedKey?esc(state.language==='ko'?'저장된 실행: ':'Stored execution: '):''}${esc(runtimeRootStatusLabel(root.status))}</span>
        ${cleanupBadge}
      </div>
      <div class="runtime-root-meta">
        <span>${esc(createdLabel)} <strong>${esc(dateTimeLabel(root.created_at,true))}</strong></span>
        <span>${esc(t('runtimeRootLastActivity'))} <strong>${esc(root.last_activity_at?ago(root.last_activity_at):'-')}</strong></span>
        ${root._scopedKey?`<span>${esc(workloadSessionWords().used)} <strong>${esc(root.last_used_at?dateTimeLabel(root.last_used_at,true):(state.language==='ko'?'미확인':'Unknown'))}</strong></span>`:''}
      </div>
      <div class="runtime-root-counts">
        <span>${esc(t('runtimeRootAgents',{n:Number(root.agent_count||0)}))}</span>
        <span>${esc(t('runtimeRootCurrentCount',{n:Number(root.current_count||0)}))}</span>
        <span>${esc(t('runtimeRootNeedsCount',{n:Number(root.needs_check_count||0)}))}</span>
        <span>${esc(t('runtimeRootTerminalCount',{n:Number(root.terminal_count||0)}))}</span>
      </div>
      <span class="runtime-root-chevron" aria-hidden="true">›</span>
    </summary>
    <div class="runtime-root-body">
      ${root._scopedKey?'<dl class="review-identity-detail"><div><dt>'+esc(state.language==='ko'?'공식 표시 이름':'Official display name')+'</dt><dd>'+esc(root.display_name||'—')+'</dd></div><div><dt>'+esc(t('runtimeRootID'))+'</dt><dd>'+esc(providerID)+'</dd></div><div><dt>'+esc(state.language==='ko'?'네이티브 이름':'Native name')+'</dt><dd>'+esc(root.native_name||'—')+'</dd></div><div><dt>'+esc(state.language==='ko'?'부모 세션':'Parent session')+'</dt><dd>'+esc(root.parent_session_id||'—')+'</dd></div></dl>':''}
      ${root._detailHTML!==undefined?root._detailHTML:sessionAttempts.length?`<div class="runtime-attempt-grid">${sessionAttempts.map(a=>runtimeAttemptCard(a,findingsByAttempt[a.attempt_id]||[])).join('')}</div>`:`<div class="runtime-empty compact">-</div>`}
    </div>
  </details>`;
}
function runtimeRootListRow(root) {
  const statusClass=runtimeRootStatusClass(root.status);
  const cleanup=root.cleanup_eligible
    ? `<button class="runtime-root-cleanup-btn" data-runtime-root-cleanup="${esc(root.root_session_id||'')}" data-runtime-root-name="${esc(root.display_name||'Session')}" data-runtime-root-bytes="${Number(root.cleanup_bytes||root.storage_bytes||0)}">${esc(t('runtimeRootCleanup'))}</button>`
    : '';
  return `<div class="runtime-root-list-row">
    <div class="runtime-root-list-main">
      <strong>${esc(root.display_name||'Session')}</strong> ${runtimeRootNameHint(root)}
      <span>${esc(t('runtimeRootProvider'))} ${esc(String(root.provider||'-').toUpperCase())}</span>
      <small>${esc(t('runtimeRootID'))} ${esc(root.provider_session_id||'-')}</small>
    </div>
    <span class="badge ${statusClass}">${esc(runtimeRootStatusLabel(root.status))}</span>
    <div class="runtime-root-list-meta">
      <span>${esc(root.last_activity_at?ago(root.last_activity_at):'-')}</span>
      <span>${esc(fmtBytes(root.storage_bytes||0))}</span>
    </div>
    ${cleanup}
  </div>`;
}
function runtimeRootListPanel() {
  if(!state.runtimeRootListOpen)return '';
  if(state.runtimeRootListLoading)return `<section class="runtime-root-list-panel"><div class="runtime-history-loading">${esc(t('runtimeRootLoading'))}</div></section>`;
  if(state.runtimeRootListError)return `<section class="runtime-root-list-panel"><div class="runtime-history-error">${esc(state.runtimeRootListError)}</div></section>`;
  const data=state.runtimeRootList||{}, items=data.items||[], page=Number(data.page||1), pages=Number(data.total_pages||0), total=Number(data.total||0);
  const rows=items.length?items.map(runtimeRootListRow).join(''):`<div class="runtime-history-empty">${esc(t('runtimeRootEmpty'))}</div>`;
  const pager=pages>1?`<div class="runtime-history-pager">
    <button data-runtime-root-page="${Math.max(1,page-1)}" ${page<=1?'disabled':''}>←</button>
    <span>${esc(t('runtimeRootPage',{page,pages,total}))}</span>
    <button data-runtime-root-page="${Math.min(pages,page+1)}" ${page>=pages?'disabled':''}>→</button>
  </div>`:`<div class="runtime-history-page-label">${esc(t('runtimeRootPage',{page:pages?1:0,pages,total}))}</div>`;
  return `<section class="runtime-root-list-panel"><div class="runtime-root-list">${rows}</div>${pager}</section>`;
}

const activityProjectCache=new Map();
const activityProjectLoading=new Set();
const activityProjectFiltered=new Map();
function filteredActivityHTML(item){
  const ko=state.language==='ko';
  if(!item)return '<p class="summary">'+esc(ko?'필터를 적용하면 해당 활동 구간만 집계합니다.':'Apply filters to measure only matching Activity intervals.')+'</p>';
  if(item.error)return '<p class="summary">'+esc(item.error)+'</p>';
  const parts=[
    [ko?'해당 백로그':'Matching backlogs',String(item.matched_tasks||0)],
    [ko?'활동 구간':'Activity intervals',String(item.matched_segments||0)],
    [ko?'누적 Agent 시간':'Agent time',activityDuration(item.agent_time_ms||0)],
    [ko?'중복 제거 구간시간':'De-duplicated task wall time',activityDuration(item.sum_task_observed_wall_ms||0)]
  ];
  const cards='<div class="activity-metric-grid">'+parts.map(([name,value])=>
    '<div class="activity-metric"><strong>'+esc(value)+'</strong><span>'+esc(name)+'</span></div>').join('')+'</div>';
  const list=(item.top_tasks||[]).map(task=>
    '<div class="activity-project-top-row"><button type="button" class="activity-project-task-link" data-activity-task="'+esc(task.task_id)+'">'+esc(task.task_id)+'</button><strong>'+esc(activityDuration(task.duration_ms||0))+'</strong></div>').join('');
  const leaders=list?'<div class="activity-project-top">'+list+'</div>':'';
  const note=ko?'선택한 활동 구간만 계산합니다. 등록~완료 경과시간과 대기시간은 이 필터 통계에 포함하지 않습니다.':'This filters observed activity only; lifecycle elapsed and waiting are not filtered.';
  return cards+leaders+'<p class="summary">'+esc(note)+'</p>';
}
// Use an explicit rolling UTC window; the existing filtered Activity API
// clips real segments exactly and never applies this range to lifecycle totals.
function activityRollingPeriod(days,now=new Date()){
  const count=Number(days);
  if(![7,30,90].includes(count))return null;
  return {from:new Date(now.getTime()-count*86400000).toISOString(),until:now.toISOString()};
}
function activityFilterControls(){
  const ko=state.language==='ko',prior=activityProjectFiltered.get(state.project)?.values||{};
  const choose=(name,choices)=>'<select id="activityFilter'+name+'" aria-label="'+esc(name)+'">'+choices.map(([key,label])=>'<option value="'+esc(key)+'"'+(prior[name]===key?' selected':'')+'>'+esc(label)+'</option>').join('')+'</select>';
  const roles=[['',ko?'모든 역할':'All roles'],['worker','Worker'],['reviewer','Reviewer'],['controller','Controller'],['sub_controller','Sub-Controller'],['registrar','Registrar']];
  const types=[['',ko?'모든 활동':'All activities'],['requirements','requirements'],['research','research'],['implementation','implementation'],['targeted_test','targeted_test'],['full_regression','full_regression'],['build_check','build_check'],['controller_review','controller_review'],['controller_rereview','controller_rereview'],['handoff','handoff'],['recovery','recovery'],['other','other']];
  const inp=(id,type,placeholder)=>'<input id="activityFilter'+id+'" type="'+type+'" placeholder="'+esc(placeholder)+'" value="'+esc(prior[id]||'')+'" aria-label="'+esc(placeholder)+'"/>';
  return '<div class="activity-filter-fields">'+choose('Role',roles)+choose('Type',types.map(([code,label])=>[code,code?activityDisplayType(code,ko):label]))+
    choose('Period',[['custom',ko?'직접 기간 지정':'Custom dates'],['7',ko?'최근 7일':'Last 7 days'],['30',ko?'최근 30일':'Last 30 days'],['90',ko?'최근 90일':'Last 90 days']])+
    inp('Agent','text',ko?'작업자 ID':'Agent ID')+inp('Round','number',ko?'회차':'Round')+
    inp('From','date',ko?'시작일':'From')+inp('Until','date',ko?'종료일':'Until')+
    '<button type="button" id="activityFilterApply">'+esc(ko?'조건 적용':'Apply filters')+'</button></div>';
}

const activityProjectFetchedAt=new Map();
const ACTIVITY_PROJECT_REFRESH_MS=30000;
function projectActivityPanel(){
  const ko=state.language==='ko';
  const report=activityProjectCache.get(state.project);
  const label=ko?'작업시간 병목 분석':'Activity Performance';
  if(!report)return '<section class="section" id="activityProjectPanel"><h2>'+esc(label)+'</h2><p class="summary">'+esc(ko?'활동 통계를 조회하는 중…':'Loading activity statistics…')+'</p></section>';
  if(report.error)return '<section class="section" id="activityProjectPanel"><h2>'+esc(label)+'</h2><p class="summary">'+esc(report.error)+'</p></section>';
  const stats=[
    [ko?'관측된 백로그':'Backlogs with records',report.tasks_observed],
    [ko?'시간 측정 백로그':'Backlogs with timed intervals',report.tasks_with_measured_time],
    [ko?'누적 Agent 시간':'Agent time',activityDuration(report.agent_time_ms)],
    [ko?'백로그 관측시간 합계':'Sum of task wall time',activityDuration(report.sum_task_observed_wall_ms)],
    [ko?'중앙값':'Median',activityDuration(report.median_agent_ms)],
    ['P90',activityDuration(report.p90_agent_ms)],
    [ko?'등록~완료 백로그':'Completed lifecycle tasks',report.lifecycle_completed_tasks||0],
    [ko?'등록~완료 경과 합계':'Sum of task elapsed time',activityDuration(report.lifecycle_total_elapsed_ms)],
    [ko?'보고된 대기시간 합계':'Reported waiting total',activityDuration(report.lifecycle_wait_ms)],
    [ko?'미귀속 경과시간 합계':'Unattributed elapsed total',activityDuration(report.lifecycle_unattributed_ms)]
  ];
  const cards=stats.map(function(entry){return '<div class="activity-metric"><strong>'+esc(String(entry[1]))+'</strong><span>'+esc(entry[0])+'</span></div>';}).join('');
  const reviewStats=[
    [ko?'최초 검토 통과율':'First-pass acceptance',report.first_pass_acceptance_pct==null?'—':Number(report.first_pass_acceptance_pct).toFixed(1)+'%'],
    [ko?'최초 검토 결과 확보':'Tasks with initial review outcome',String(report.first_review_decided_tasks||0)],
    [ko?'관측된 재작업 백로그':'Tasks with measured rework',String(report.reworked_tasks||0)],
    [ko?'재작업 Worker 시간':'Measured rework time',activityDuration(report.rework_worker_ms||0)],
    [ko?'Controller 총 검토시간':'Measured controller review',activityDuration(report.controller_review_ms||0)],
    [ko?'전체 회귀 실행 횟수':'Full regression runs',String(report.full_regression_runs||0)],
    [ko?'전체 회귀 실행시간':'Full regression time',activityDuration(report.full_regression_ms||0)],
    [ko?'동일 검증 반복 후보':'Repeated test candidates',String(report.test_repetition_candidates||0)]
  ];
  const reviewCards='<h3>'+esc(ko?'검토·재작업·검증 비용':'Review, rework and validation cost')+'</h3>'+
    '<div class="activity-metric-grid">'+reviewStats.map(([name,value])=>
    '<div class="activity-metric"><strong>'+esc(value)+'</strong><span>'+esc(name)+'</span></div>').join('')+'</div>'+
    '<p class="summary">'+esc(ko?'재작업·검토·테스트 시간은 누적 Agent 시간의 부분집합입니다. 최초 통과율은 명시적 최초 검토 결과가 있는 백로그만 대상으로 합니다.':'Rework, review and test time are subsets of agent time. First-pass acceptance uses only explicit initial review outcomes.')+'</p>';
  const types=Object.entries(report.by_type_ms||{}).filter(([,ms])=>ms>0).sort((a,b)=>b[1]-a[1]).slice(0,12);
  const allTypeMs=types.reduce((total,[,ms])=>total+ms,0);
  const typeBars=types.length?'<h3>'+esc(ko?'활동 유형별 투입시간':'Agent time by activity')+'</h3>'+
    '<div class="activity-type-bars">'+types.map(([name,ms])=>'<div class="activity-type-row"><span>'+esc(name)+'</span>'+
    '<div class="activity-type-track"><div style="width:'+Math.min(100,allTypeMs?ms/allTypeMs*100:0)+'%"></div></div><strong>'+esc(activityDuration(ms))+'</strong></div>').join('')+'</div>':'';
  const topTasks=Array.isArray(report.top_tasks)?report.top_tasks:[];
  const leaders=topTasks.length?'<h3>'+esc(ko?'경과시간 상위 백로그 (상세 열기)':'Backlogs with longest elapsed time')+'</h3>'+
    '<div class="activity-project-top">'+topTasks.map(item=>{
      const basis=item.duration_basis==='registered_completed'?(ko?'등록~완료':'Registered–completed'):(ko?'Activity 관측 구간':'Observed activity');
      return '<div class="activity-project-top-row"><button type="button" class="activity-project-task-link" data-activity-task="'+esc(item.task_id)+'">'+esc(item.task_id)+'</button>'+
        '<strong>'+esc(activityDuration(item.duration_ms))+'</strong><small>'+esc(basis)+'</small></div>';
    }).join('')+'</div>':'';
  const suggestions=Array.isArray(report.classification_suggestions)?report.classification_suggestions.slice(0,8):[];
  const proposals=suggestions.length?'<h3>'+esc(ko?'미분류 활동의 분류 개선 후보':'Unclassified activity suggestions')+'</h3>'+
    '<div class="activity-project-suggestions">'+suggestions.map(item=>'<div class="activity-project-suggestion"><strong>'+esc(item.proposed_type||'other')+'</strong>'+
       '<span>'+esc((item.event_count||0)+(ko?'건 · ':' events · ')+activityDuration(item.observed_ms||0))+'</span>'+
       (item.examples&&item.examples[0]?'<small>'+esc(item.examples[0])+'</small>':'')+'</div>').join('')+'</div>':'';

  const note=ko?'Agent 보고·Lifecycle 이벤트에 근거한 구간만 합산했습니다. 대기시간과 활동시간 중복은 제거하고, 나머지는 미귀속으로 표시합니다. 백로그별 경과시간을 합산한 값은 전체 프로젝트 경과시간과 다릅니다.':'Only agent-reported and lifecycle evidence is counted; overlap is removed and the remaining span is unattributed. The sum of per-task elapsed times is not overall project elapsed time.';
  const filters='<h3>'+esc(ko?'활동 구간 조건별 분석':'Filter measured activities')+'</h3>'+activityFilterControls()+
    '<div id="activityProjectFiltered">'+filteredActivityHTML(activityProjectFiltered.get(state.project)?.result)+'</div>';
  return '<section class="section" id="activityProjectPanel"><h2>'+esc(label)+'</h2><div class="activity-metric-grid">'+cards+'</div>'+reviewCards+typeBars+leaders+proposals+filters+'<p class="summary">'+esc(note)+'</p></section>';
}
function bindActivityProjectTasks(){
  const root=typeof document.getElementById==='function'?document.getElementById('activityProjectPanel'):null;
  if(!root)return;
  const period=root.querySelector('#activityFilterPeriod');
  if(period){
    const syncDateFields=()=>{
      for(const name of ['From','Until']){
        const input=root.querySelector('#activityFilter'+name);
        if(input)input.disabled=period.value!=='custom';
      }
    };
    if(!period.dataset.activityBound){
      period.dataset.activityBound='1';
      period.addEventListener('change',syncDateFields);
    }
    syncDateFields();
  }
  const apply=root.querySelector('#activityFilterApply');
  if(apply&&!apply.dataset.activityBound){
    apply.dataset.activityBound='1';
    apply.addEventListener('click',async()=>{
      const project=state.project;
      const value=id=>(root.querySelector('#activityFilter'+id)?.value||'').trim();
      const values={Role:value('Role'),Type:value('Type'),Agent:value('Agent'),Round:value('Round'),Period:value('Period')||'custom',From:value('From'),Until:value('Until')};
      const query=new URLSearchParams({project});
      for(const [ui,param]of [['Role','role'],['Type','type'],['Agent','agent'],['Round','round']]){
        if(values[ui])query.set(param,values[ui]);
      }
      const rolling=activityRollingPeriod(values.Period);
      if(rolling){
        query.set('from',rolling.from);query.set('until',rolling.until);
      }else{
        if(values.From)query.set('from',new Date(values.From+'T00:00:00').toISOString());
        if(values.Until){
          const local=new Date(values.Until+'T00:00:00');
          local.setDate(local.getDate()+1);
          query.set('until',local.toISOString());
        }
      }
      const pane=root.querySelector('#activityProjectFiltered');
      apply.disabled=true;
      if(pane)pane.textContent=state.language==='ko'?'분석 중…':'Analyzing…';
      let result;
      try{
        const response=await fetch('/api/activity/project/filter?'+query.toString(),{cache:'no-store'});
        result=await response.json();
        if(!response.ok)throw Error(result?.error||('HTTP '+response.status));
      }catch(e){result={error:String(e?.message||e)}}
      activityProjectFiltered.set(project,{values,result});
      if(state.project===project){
        const target=typeof document.getElementById==='function'?document.getElementById('activityProjectFiltered'):null;
        if(target){target.innerHTML=filteredActivityHTML(result);bindActivityProjectTasks();}
      }
      apply.disabled=false;
    });
  }
  root.querySelectorAll('[data-activity-task]').forEach(button=>{
    if(button.dataset.activityBound)return;
    button.dataset.activityBound='1';
    button.addEventListener('click',()=>openTask(button.dataset.activityTask));
  });
}
async function loadActivityProject(project){
  if(!project||activityProjectLoading.has(project))return;
  activityProjectLoading.add(project);
  try {
    const response=await fetch('/api/activity/project?'+new URLSearchParams({project:project}),{cache:'no-store'});
    if(!response.ok)throw Error('HTTP '+response.status);
    const data=await response.json();
    activityProjectCache.set(project,data);
    activityProjectFetchedAt.set(project,Date.now());
  }catch(e){activityProjectCache.set(project,{error:String(e&&e.message||e)});activityProjectFetchedAt.set(project,Date.now());}
  finally{activityProjectLoading.delete(project);}
  if(state.view==='workload'&&state.project===project&&!state.detail){
    const target=document.getElementById('activityProjectPanel');
    if(target){target.outerHTML=projectActivityPanel();bindActivityProjectTasks();}
  }
}

function renderWorkloadSessionUpdate(){
  if(state.view!=='workload')return;
  const id=document.activeElement?.id,x=window.scrollX,y=window.scrollY;
  render();
  const target=id?document.getElementById(id):null;
  if(target&&!target.disabled)target.focus({preventScroll:true});
  window.scrollTo({left:x,top:y,behavior:'auto'});
}
function workloadSessionWords() {
  return state.language==='ko'?{
    project:'세션 프로젝트',scope:'현재 세션 조회 범위',choose:'프로젝트를 선택하세요',none:'등록된 프로젝트가 없습니다.',
    active:'활성 세션',historical:'과거 세션',note:'활성은 최근 48시간 내 실제 사용 기준이며 실행 중 여부가 아닙니다. 프로젝트 선택은 백로그와 별도로 유지됩니다.',
    unknown:'실제 사용 시각 미확인: 메타데이터·관측 시각으로 사용을 추정하지 않습니다.',used:'마지막 실제 사용',
    empty:'이 프로젝트에 기록된 세션이 없습니다.',error:'세션을 불러오지 못했습니다. 새로고침으로 다시 시도하세요.',loading:'세션을 불러오는 중…',
    refresh:'세션 새로고침',previous:'이전 페이지',next:'다음 페이지',raw:'원본 관측 필드',details:'세션 실행 상세',detailError:'상세를 불러오지 못했습니다.',retry:'다시 시도',source:'사용 근거',hook:'관측된 Hook 활동',native:'네이티브 실행 경계',emptyGroup:'이 그룹에 세션이 없습니다.'
  }:{project:'Session project',scope:'Current session scope',choose:'Select a project',none:'No registered projects.',
    active:'Active sessions',historical:'Historical sessions',note:'Active means actual use within the last 48 hours, independent of runtime state. This project selection is separate from Backlog.',
    unknown:'Actual usage time is unknown; metadata and observation clocks do not establish usage.',used:'Last actual use',
    empty:'No recorded sessions in this project.',error:'Sessions could not be loaded. Refresh sessions to retry.',loading:'Loading sessions…',
    refresh:'Refresh sessions',previous:'Previous page',next:'Next page',raw:'Raw observation fields',details:'Session execution details',detailError:'Session details could not be loaded.',retry:'Retry',source:'Usage evidence',hook:'Observed Hook activity',native:'Native execution boundary',emptyGroup:'No sessions in this group.'};
}
function workloadSessionKey(id,project=state.workloadSessionProject){return JSON.stringify([project,id]);}
function workloadSessionOpen(root){
  const key=workloadSessionKey(root.root_session_id);
  return Object.hasOwn(state.workloadSessionDisclosure,key)?state.workloadSessionDisclosure[key]:root.root_session_id===state.workloadSessions?.latest_session_id;
}
function ensureWorkloadSessionProject(){
  // An explicit empty selection stays empty, including across refresh. A
  // remembered session selection is already loaded independently of Backlog.
  return state.workloadSessionProject;
}
async function selectWorkloadSessionProject(project){
  state.workloadSessionProject=project;
  localStorage.setItem('task-mecca-workload-session-project',project);
  state.workloadSessionEpoch++;
  state.workloadSessionDetails={};state.workloadSessions=null;state.workloadSessionsError='';
  renderWorkloadSessionUpdate();await loadWorkloadSessions(1,1);
}
async function loadWorkloadSessions(activePage,historicalPage){
  if(!state.hub){
    state.workloadSessionProjectsLoading=true;
    try{await refreshHub(false);state.workloadSessionProjectsError='';}
    catch(error){state.workloadSessionProjectsError=String(error.message||error);renderWorkloadSessionUpdate();return;}
    finally{state.workloadSessionProjectsLoading=false;}
  }
  const project=ensureWorkloadSessionProject();if(!project){renderWorkloadSessionUpdate();return;}
  const request=++state.workloadSessionRequest,epoch=state.workloadSessionEpoch;
  const current=()=>project===state.workloadSessionProject&&epoch===state.workloadSessionEpoch&&request===state.workloadSessionRequest;
  const prior=state.workloadSessions;
  const params=new URLSearchParams({project,page:String(activePage??prior?.active?.page??1),historical_page:String(historicalPage??prior?.historical?.page??1)});
  state.workloadSessionsLoading=true;state.workloadSessionsError='';
  try{
    const response=await fetch('/api/runtime/workload-sessions?'+params,{cache:'no-store'}),body=await response.json();
    if(!current())return;
    if(!response.ok)throw Error(body.error||String(response.status));
    if(body.project!==project)throw Error('Session scope mismatch');
    state.workloadSessions=body;
    // Detail requests carry the list generation. Late replies from a previous
    // refresh cannot overwrite the newly accepted scope or usage classification.
    state.workloadSessionEpoch++;
    state.workloadSessionDetails={};
    for(const root of [...body.active.items,...body.historical.items])if(workloadSessionOpen(root))void loadWorkloadSessionDetail(root.root_session_id,state.workloadSessionDetailPages[workloadSessionKey(root.root_session_id)]||1);
  }catch(error){if(current()){state.workloadSessions=null;state.workloadSessionDetails={};state.workloadSessionsError=String(error.message||error);}}
  finally{if(request===state.workloadSessionRequest&&project===state.workloadSessionProject){state.workloadSessionsLoading=false;renderWorkloadSessionUpdate();}}
}
async function loadWorkloadSessionDetail(id,page=1){
  const project=state.workloadSessionProject,epoch=state.workloadSessionEpoch,key=workloadSessionKey(id,project);
  state.workloadSessionDetailPages[key]=page;
  const token={loading:true};state.workloadSessionDetails[key]=token;
  try{
    const params=new URLSearchParams({project,root_session_id:id,page:String(page)});
    const response=await fetch('/api/runtime/workload-sessions?'+params,{cache:'no-store'}),body=await response.json();
    if(epoch!==state.workloadSessionEpoch||project!==state.workloadSessionProject||state.workloadSessionDetails[key]!==token)return;
    if(!response.ok)throw Error(body.error||String(response.status));
    if(body.project!==project||body.root_session?.root_session_id!==id)throw Error('Session detail scope mismatch');
    state.workloadSessionDetails[key]=body;
  }catch(error){if(epoch!==state.workloadSessionEpoch||project!==state.workloadSessionProject||state.workloadSessionDetails[key]!==token)return;state.workloadSessionDetails[key]={error:String(error.message||error)};}
  renderWorkloadSessionUpdate();
}
function workloadSessionPager(group,data){
  const w=workloadSessionWords(),page=Number(data.page||1),pages=Number(data.total_pages||0);
  if(pages<=1)return '';
  return `<div class="runtime-history-pager"><button type="button" id="session-${esc(group)}-previous" data-session-page="${esc(group)}" data-page="${page-1}" ${page<=1?'disabled':''}>${esc(w.previous)}</button><span>${esc(t('runtimeRootPage',{page,pages,total:data.total}))}</span><button type="button" id="session-${esc(group)}-next" data-session-page="${esc(group)}" data-page="${page+1}" ${page>=pages?'disabled':''}>${esc(w.next)}</button></div>`;
}
function workloadSessionCard(root){
  const w=workloadSessionWords(),id=root.root_session_id,key=workloadSessionKey(id),data=state.workloadSessionDetails[key];
  if(data?.root_session)root={...root,...data.root_session};
  const metadata=reviewPresentationMap(data)?data:state.workloadSessions;
  const nativeID=root.provider_session_id,lookup=reviewPresentationMap(metadata);
  const attemptIDs=Object.keys(lookup?.by_attempt||{}).filter(id=>lookup.by_attempt[id]?.native_id===nativeID);
  const presentation=reviewPresentationLookup(metadata,attemptIDs,nativeID);
  let detail=reviewPresentationDetail(presentation,state.language==='ko',root)||workflowSessionDisplayDetail({session_display:presentation},state.language==='ko');
  if(!data||data.loading)detail+=`<p role="status">${esc(w.loading)}</p>`;
  else if(data.error)detail+=`<p role="alert">${esc(w.detailError)} <button type="button" data-session-detail="${esc(id)}">${esc(w.retry)}</button></p>`;
  else{
    const findings={};for(const f of data.findings||[])(findings[f.attempt_id]??=[]).push(f);
    detail+=`<div class="runtime-attempt-grid">${(data.attempts||[]).map(a=>runtimeAttemptCard(a,findings[a.attempt_id]||[])).join('')}</div>`;
    detail+=`<details class="session-raw" data-session-raw="${esc(key)}" ${state.workloadSessionRawDisclosure[key]?'open':''}><summary id="session-raw-${esc(encodeURIComponent(key))}">${esc(w.raw)}</summary><pre><code>${esc(JSON.stringify(data,null,2))}</code></pre></details>`;
    if(data.total_pages>1)detail+=`<div class="runtime-history-pager"><button type="button" id="session-detail-${esc(id)}-previous" data-session-detail="${esc(id)}" data-page="${data.page-1}" ${data.page<=1?'disabled':''}>${esc(w.previous)}</button><span>${esc(t('runtimeRootPage',{page:data.page,pages:data.total_pages,total:data.total}))}</span><button type="button" id="session-detail-${esc(id)}-next" data-session-detail="${esc(id)}" data-page="${data.page+1}" ${data.page>=data.total_pages?'disabled':''}>${esc(w.next)}</button></div>`;
    // Keep the existing preservation/cleanup action and all eligibility checks.
    if(root.cleanup_eligible)detail+=`<button type="button" class="runtime-root-cleanup-btn" data-runtime-root-cleanup="${esc(id)}" data-session-project="${esc(state.workloadSessionProject)}" data-runtime-root-bytes="${Number(data.root_session?.cleanup_bytes||0)}" data-runtime-root-name="${esc(root.display_name)}">${esc(t('runtimeRootCleanup'))}</button>`;
  }
  const use=root.last_used_at?`${w.used}: ${dateTimeLabel(root.last_used_at,true)} · ${w.source}: ${root.usage_source==='observed_hook_activity'?w.hook:w.native}`:w.unknown;
  detail=`${workloadSessionExecution(root)}<p class="session-usage-note">${esc(use)}</p>${root.descendant_last_used_at?`<p class="session-usage-note">${esc(state.language==='ko'?'하위 세션 마지막 사용 (Root 직접 사용과 별도)':'Last descendant use (separate from direct Root use)')}: ${esc(dateTimeLabel(root.descendant_last_used_at,true))}</p>`:''}`+detail;
  return runtimeRootCard({...root,_scopedKey:key,_presentation:presentation,_defaultOpen:root.root_session_id===state.workloadSessions?.latest_session_id,_detailHTML:detail},[],{},{});
}
function workloadRootWork(data){
  if(!data?.root_work?.length&&!data?.root_work_unavailable)return '';
  const ko=state.language==='ko',sessions=[...(data.active?.items||[]),...(data.historical?.items||[])];
  return '<section class="session-current-evidence"><h3>'+esc(ko?'루트 작업 기록':'Root work records')+'</h3>'+
    (data.root_work_unavailable?'<p role="status">'+esc(ko?'일부 작업 기록을 읽지 못했습니다.':'Some work records could not be read.')+'</p>':'')+
    (data.root_work||[]).map(record=>{
      const session=record.session&&sessions.find(item=>item.provider_session_id===record.session);
      const status=record.kind==='wait'?(ko?'대기 보고':'Reported wait'):(ko?'진행 보고':'Reported in progress');
      return '<p><strong>'+esc(record.task_id)+'</strong> · '+esc(status)+(session?' · '+esc(session.display_name||session.native_name||record.session):record.session?' · '+esc(record.session):'')+' · '+esc(dateTimeLabel(record.recorded_at,true))+'</p>';
    }).join('')+'</section>';
}
function workloadSessionPanel(){
  const w=workloadSessionWords(),project=state.workloadSessionProject,projects=state.hub?.projects||[],data=state.workloadSessions;
  const options=projects.some(p=>p.path===project)?projects:project?[...projects,{path:project,name:project}]:projects;
  const selector=`<div class="session-scope"><label for="workloadSessionProject">${esc(w.project)}</label><select id="workloadSessionProject"><option value="">${esc(w.choose)}</option>${options.map(p=>`<option value="${esc(p.path)}" ${p.path===project?'selected':''}>${esc(p.name||p.path)}</option>`).join('')}</select><button type="button" id="workloadSessionsRefresh" class="runtime-history-toggle">${esc(w.refresh)}</button></div><p class="session-scope-path">${esc(w.scope)}: ${esc(project||'—')}</p><p class="session-usage-note">${esc(w.note)}</p>`;
  let content='';
  if(state.workloadSessionProjectsError)content=`<p role="alert">${esc(state.language==='ko'?'등록 프로젝트를 불러오지 못했습니다. 세션 새로고침으로 다시 시도하세요.':'Registered projects could not be loaded. Refresh sessions to retry.')}</p>`;
  else if(!state.hub||state.workloadSessionProjectsLoading)content=`<p role="status">${esc(w.loading)}</p>`;
  else if(!project)content=`<p role="status">${esc(projects.length?w.choose:w.none)}</p>`;
  else if(state.workloadSessionsError)content=`<p role="alert">${esc(w.error)}</p>`;
  else if(!data)content=`<p role="status">${esc(w.loading)}</p>`;
  else if(!data.active.total&&!data.historical.total)content=`<p role="status">${esc(w.empty)}</p>`;
  else{
    const active=data.active,historical=data.historical;
    const historicalOpen=Boolean(state.workloadHistoricalDisclosure[project]);
    content=`<section class="runtime-root-section"><h3>${esc(w.active)} · ${active.total}</h3><div class="runtime-root-stack">${active.items.map(workloadSessionCard).join('')||`<p>${esc(w.emptyGroup)}</p>`}</div>${workloadSessionPager('active',active)}</section><details class="runtime-root-section session-historical" id="workloadHistorical" ${historicalOpen?'open':''}><summary>${esc(w.historical)} · ${historical.total}${data.unknown_usage?` · ${esc(state.language==='ko'?'사용 시각 미확인':'Usage unknown')}: ${data.unknown_usage}`:''}</summary>${historicalOpen?`<div class="runtime-root-stack">${historical.items.map(workloadSessionCard).join('')}</div>${workloadSessionPager('historical',historical)}`:''}</details>`;
  }
  const representative=data?.representative;
  const representativeHTML=representative?`<div class="session-representative"><span>${esc(state.language==='ko'?'프로젝트 Root':'Project Root')}</span><button type="button" class="runtime-history-toggle" data-session-representative="${esc(representative.root_session_id)}">${esc(representative.display_name)}</button><span>${esc(representative.group_id||'')}</span>${workloadSessionExecution(representative)}</div>`:'';
  const current=Object.values(data?.current_execution||{});
  const currentHTML=current.length?`<details class="session-current-evidence"><summary>${esc(state.language==='ko'?'기존 협업 실행 관측':'Legacy collaboration observations')}</summary><p>${esc(state.language==='ko'?'Root 직접 실행·사용과 별도입니다. 실행 중이라는 사실만으로 업무 진행이나 차단 해소를 뜻하지 않습니다.':'Separate from direct Root execution and use. Running does not establish task progress or resolve a blocker.')}</p>${current.map(e=>`<p><strong>${esc(e.identity?.task_id||'—')}</strong> · ${esc(e.identity?.agent_path||'—')} · ${esc(e.official_current&&e.fresh?runtimeStateLabel(e.state):(state.language==='ko'?'현재 실행 미확인':'Current execution unverified'))} · ${esc(e.observed_at?dateTimeLabel(e.observed_at,true):'—')}${e.failed_stage?` · ${esc(state.language==='ko'?'관측 진단':'Observation diagnostic')}: ${esc(e.failed_stage)}`:''}${e.wait_reason?` · ${esc(e.wait_reason)}`:''}</p>`).join('')}</details>`:'';
  const counts=data?.runtime_counts;
  const runtimeCounts=counts?`<p class="session-runtime-counts">${esc(t('runtimeRootActive'))}: ${Number(counts.active||0)} · ${esc(t('runtimeRootNeedsCheck'))}: ${Number(counts.needs_check||0)} · ${esc(t('runtimeRootPrevious'))}: ${Number(counts.terminal||0)} · ${esc(t('runtimeRootCleanupEligible'))}: ${Number(counts.cleanup_eligible||0)}</p>`:'';
  return `<section class="workload-sessions" aria-busy="${state.workloadSessionsLoading?'true':'false'}">${selector}${representativeHTML}${workloadRootWork(data)}${currentHTML}${runtimeCounts}${content}</section>`;
}
function bindWorkloadSessions(){
  document.querySelector('[data-session-representative]')?.addEventListener('click',async event=>{
    const id=event.currentTarget.dataset.sessionRepresentative,data=state.workloadSessions;
    state.workloadSessionDisclosure[workloadSessionKey(id)]=true;
    if(data?.representative?.usage_group==='historical')state.workloadHistoricalDisclosure[state.workloadSessionProject]=true;
    const page=data?.representative_page||1;
    await loadWorkloadSessions(data?.representative?.usage_group==='active'?page:undefined,data?.representative?.usage_group==='historical'?page:undefined);
    document.querySelector(`#session-summary-${CSS.escape(encodeURIComponent(workloadSessionKey(id)))}`)?.focus({preventScroll:false});
  });
  document.querySelector('#workloadSessionProject')?.addEventListener('change',e=>selectWorkloadSessionProject(e.target.value));
  document.querySelector('#workloadSessionsRefresh')?.addEventListener('click',()=>loadWorkloadSessions());
  const historical=document.querySelector('#workloadHistorical');
  historical?.querySelector(':scope > summary')?.addEventListener('click',event=>{
    event.preventDefault();state.workloadHistoricalDisclosure[state.workloadSessionProject]=!historical.open;render();document.querySelector('#workloadHistorical > summary')?.focus({preventScroll:true});
  });
  document.querySelectorAll('.runtime-root-card[data-runtime-root-key]').forEach(details=>{
    const key=details.dataset.runtimeRootKey;if(!key.startsWith('['))return;
    details.querySelector(':scope > summary')?.addEventListener('click',()=>{
      state.workloadSessionDisclosure[key]=!details.open;
      const id=JSON.parse(key)[1];if(!details.open&&!state.workloadSessionDetails[key])void loadWorkloadSessionDetail(id);
    });
  });
  document.querySelectorAll('[data-session-page]').forEach(button=>button.addEventListener('click',()=>{
    const page=Number(button.dataset.page);void loadWorkloadSessions(button.dataset.sessionPage==='active'?page:undefined,button.dataset.sessionPage==='historical'?page:undefined);
  }));
  document.querySelectorAll('[data-session-raw]').forEach(details=>details.querySelector(':scope > summary')?.addEventListener('click',()=>{state.workloadSessionRawDisclosure[details.dataset.sessionRaw]=!details.open;}));
  document.querySelectorAll('[data-session-detail]').forEach(button=>button.addEventListener('click',()=>loadWorkloadSessionDetail(button.dataset.sessionDetail,Number(button.dataset.page||1))));
}

function workloadView() {
  const snapshot=state.snapshot||{}, w=snapshot.workload||{}, agents=w.agents||[], all=snapshot.all_items||{}, unassigned=w.unassigned_doing||[], released=w.released_holds||[];
  const runtime=snapshot.runtime_observability||{}, attempts=runtime.attempts||[], hooks=runtime.hooks||[];
  const latestByAgent={};
  attempts.forEach(attempt=>{if(attempt.agent_path&&!latestByAgent[attempt.agent_path])latestByAgent[attempt.agent_path]=attempt});
  const hookCards=hooks.map(runtimeHookCard).join('');
  const runtimePanel=`<section class="runtime-observability">
    <div class="runtime-section-head">
      <div><div class="eyebrow">Runtime</div><h2>${esc(t('runtimeObservability'))}</h2><p class="summary">${esc(t('runtimeObservabilityIntro'))}</p></div>
    </div>
    <div class="runtime-hook-panel">
      <div class="runtime-hook-explainer"><strong>${esc(t('runtimeHookStatus'))}</strong><p>${esc(t('runtimeHookNote'))}</p><p class="runtime-hook-history-note">${esc(t('runtimeHookHistoryPreserved'))}</p></div>
      <div class="runtime-hook-list">${hookCards||'-'}</div>
    </div>
    <div class="runtime-storage-toolbar"><button class="runtime-history-toggle" id="runtimeStorageToggle">${esc(state.runtimeStorageOpen?t('runtimeStorageClose'):t('runtimeStorageOpen'))}</button><span>${esc(state.project)}</span></div>
    ${runtimeStoragePanel()}
    ${workloadSessionPanel()}
  </section>`;

  const doingTotal=agents.reduce((n,a)=>n+(a.doing_count||0),0), blockingTotal=agents.reduce((n,a)=>n+(a.blocking_count||0),0), continuityTotal=agents.reduce((n,a)=>n+(a.ready_candidate_count||0),0);
  const cards=agents.map(a=>{
    const alias=String(a.agent||'').split('/').pop()||a.agent;
    const live=latestByAgent[a.agent];
    const liveLine=live?`<div class="worker-runtime-line"><span class="status ${esc(live.current_state||'runtime_unknown')}">${esc(runtimeStateLabel(live.current_state))}</span><span>${esc(live.provider||'-')} · ${esc(live.attempt_id||'-')}</span></div>`:'';
    const tasks=(a.doing||[]).map(id=>{const task=all[id]||{},act=task.activity||{},scope=a.change_scopes?.[id]||task.scope||'-';return `<div class="worker-task" data-id="${esc(id)}"><div class="task-id">${esc(id)}</div><div><div class="worker-task-title">${esc(titleOf(task)||id)}</div><div class="worker-health ${esc(act.health||'')}">${esc(healthLabel(act.health||'runtime_unknown'))}${act.last_activity_at?` · ${esc(ago(act.last_activity_at))}`:''}</div></div><div class="timer live-timer" data-id="${esc(id)}">${fmtSec(runningSeconds(task,'active'))}</div><div class="scope-text" title="${esc(scope)}">${esc(scope)}</div></div>`}).join('');
    const blocked=(a.blocking||[]).map(id=>`<span class="badge" data-id="${esc(id)}">${esc(t('blocks'))} ${esc(id)}</span>`).join('');
    const ready=(a.ready_candidates||[]).map(x=>`<span class="badge" data-id="${esc(x.id)}">${esc(t('continuity'))} ${esc(x.id)}</span>`).join('');
    return `<article class="worker-card"><div class="worker-head"><div><div class="worker-name">${esc(a.agent)}</div><div class="worker-alias">${esc(alias)}</div>${liveLine}</div><div class="worker-stats"><div><strong>${a.doing_count||0}</strong><span>${esc(t('doing'))}</span></div><div><strong>${a.blocking_count||0}</strong><span>${esc(t('downstreamBlocked'))}</span></div><div><strong>${a.ready_candidate_count||0}</strong><span>${esc(t('continuity'))}</span></div></div></div><div class="worker-body">${tasks||`<div class="worker-empty">${esc(t('noCurrentDoing'))}</div>`}${blocked?`<div class="mini-panel"><h3>${esc(t('downstreamBlocked'))}</h3><div class="mini-list">${blocked}</div></div>`:''}${ready?`<div class="mini-panel"><h3>${esc(t('readyContinuity'))}</h3><div class="mini-list">${ready}</div></div>`:''}</div></article>`;
  }).join('');
  const backlogPanel=`<section class="assigned-workload-section"><div class="runtime-section-head compact"><div><div class="eyebrow">Backlog / Git</div><h2>${esc(t('runtimeAssignedWorkload'))}</h2><p class="summary">${esc(t('runtimeAssignedWorkloadIntro'))}</p></div></div><div class="metrics"><div class="metric"><strong>${agents.length}</strong><span>${esc(t('workers'))}</span></div><div class="metric"><strong>${doingTotal}</strong><span>${esc(t('doing'))}</span></div><div class="metric"><strong>${blockingTotal}</strong><span>${esc(t('downstreamBlocked'))}</span></div><div class="metric"><strong>${continuityTotal}</strong><span>${esc(t('readyContinuity'))}</span></div></div>${unassigned.length?`<div class="unassigned-warning"><strong>${esc(t('unassignedDoing'))}:</strong> ${esc(unassigned.join(', '))}</div>`:''}${cards?`<div class="workload-grid">${cards}</div>`:`<div class="empty">${esc(t('noWorkload'))}</div>`}${released.length?`<div class="workload-secondary"><div class="mini-panel"><h3>${esc(t('releasedHold'))}</h3><div class="mini-list">${released.map(x=>`<span class="badge" data-id="${esc(x.id)}">${esc(x.id)}</span>`).join('')}</div></div></div>`:''}</section>`;
  return `<div class="page-head"><div><div class="eyebrow">${esc(t('operationsEyebrow'))}</div><h1>${esc(t('workload'))}</h1><p class="summary">${esc(t('workloadIntro'))}</p></div></div>${runtimePanel}${renderOperationStages(state.operationPayload.stages||[])}${backlogPanel}${projectActivityPanel()}`;
}
function diagnosticEntries(snapshot){const rows=[];for(const [type,value] of Object.entries(snapshot?.health||{})){if(Array.isArray(value))for(const item of value)rows.push({type,item});else if(value&&typeof value==='object'&&Object.keys(value).length)rows.push({type,item:value});}for(const item of snapshot?.diagnostics||[])rows.push({type:item.component||'doctor',item});return rows;}
function currentDiagnosticSource(){return state.diagnosticSnapshots[state.project+'|'+state.backlog];}
function updateDiagnosticNavigation(){const button=document.querySelector('[data-view="issues"]');if(!button)return;const source=currentDiagnosticSource(),rows=diagnosticEntries(source?.snapshot);button.hidden=!state.project||(!source?.error&&!rows.length);const count=$('#issueCount');if(count)count.textContent=source?.error?'!':rows.length||'';}
async function refreshDiagnostics(project=state.project,backlog=state.backlog,signature=''){if(!project)return;const key=project+'|'+backlog,prior=state.diagnosticSnapshots[key];if(signature&&prior?.signature===signature&&!prior.error&&Date.now()-(prior.checkedAt||0)<15000)return;const request=(state.diagnosticRequests[key]||0)+1;state.diagnosticRequests[key]=request;const sourceAtStart=state.attentionScopes[key]||backlog;const current=()=>state.diagnosticRequests[key]===request&&(!sourceAtStart||!state.attentionScopes[key]||state.attentionScopes[key]===sourceAtStart);try{const params=new URLSearchParams({project});if(backlog)params.set('backlog',backlog);const response=await fetch('/api/issues?'+params,{cache:'no-store'});if(!response.ok)throw Error('HTTP '+response.status);const snapshot=await response.json();if(!current())return;const previous=state.diagnosticSnapshots[key],at=Date.parse(snapshot.snapshot_at||'');if(previous?.observed&&(!Number.isFinite(at)||at<previous.observed))return;state.diagnosticSnapshots[key]={snapshot,signature,checkedAt:Date.now(),observed:Number.isFinite(at)?at:0};}catch(_){if(!current())return;state.diagnosticSnapshots[key]={snapshot:prior?.snapshot,error:true};}updateDiagnosticNavigation();if(state.project===project&&state.backlog===backlog&&state.view==='issues')render();}
function diagnosticRecoveryRequest(entry,project=state.project,backlog=state.backlog){return ['Task Mecca 백로그 복원 요청','프로젝트: '+project,'백로그: '+(backlog||'자동 선택'),'진단 유형: '+entry.type,'문제 파일·항목·근거: '+JSON.stringify(entry.item,null,2),'요청: 위 진단의 현재 근거를 먼저 확인하고 원본 계약과 사용자 변경을 보존하는 복원 방안을 제시해 주세요. 이 복사만으로 Agent 실행·자동 복원·작업 재개를 승인하거나 수행한 것은 아닙니다.'].join('\n');}
function backlogDiagnosticsView(){const source=currentDiagnosticSource(),rows=diagnosticEntries(source?.snapshot);return `<div class="page-head"><div><h1>${esc(t('backlogDiagnostics'))}</h1><p class="summary">${esc(state.project)}${state.backlog?' · '+esc(state.backlog):''}</p></div></div>${source?.error?`<p class="load-error">${esc(t('diagnosticUnavailable'))} · ${esc(state.language==='ko'?'검사를 다시 시도해 주세요.':'Retry the diagnostic check.')} <button type="button" class="action-btn secondary" id="retryDiagnostics">${esc(t('refresh'))}</button></p>`:''}${rows.length?rows.map((entry,index)=>`<section class="diagnostic-entry"><h2>${esc(entry.type)}</h2><pre><code>${esc(JSON.stringify(entry.item,null,2))}</code></pre><button type="button" class="action-btn secondary" data-copy-diagnostic="${index}">${esc(t('diagnosticCopy'))}</button></section>`).join(''):`<div class="empty">${esc(source?t('diagnosticNone'):t('loading'))}</div>`}<p class="diagnostic-copy-status" role="status"></p>`;}
function bindDiagnosticActions(){document.querySelectorAll('[data-copy-diagnostic]').forEach(button=>button.addEventListener('click',async()=>{const entry=diagnosticEntries(currentDiagnosticSource()?.snapshot)[Number(button.dataset.copyDiagnostic)];if(!entry)return;try{await navigator.clipboard.writeText(diagnosticRecoveryRequest(entry));$('.diagnostic-copy-status').textContent=t('diagnosticCopyDone');}catch(_){$('.diagnostic-copy-status').textContent=t('copyFailed');}}));$('#retryDiagnostics')?.addEventListener('click',()=>refreshDiagnostics());}

function issuesView() {
  const h=state.snapshot?.health||{}, rows=[];
  Object.entries(h).forEach(([k,v])=>{if(Array.isArray(v))v.forEach(x=>rows.push([k,x]));else if(v)rows.push([k,v])});
  return `<div class="page-head"><div><div class="eyebrow">${esc(t('diagnostics'))}</div><h1>${esc(t('issues'))}</h1><p class="summary">${esc(t('issuesIntro'))}</p></div></div>${rows.length?`<div class="markdown"><pre><code>${esc(rows.map(([k,v])=>`${k}: ${JSON.stringify(v,null,2)}`).join('\n\n'))}</code></pre></div>`:`<div class="empty">${esc(t('noIssues'))}</div>`}`;
}
function metaRow(k,v){return `<div class="meta-row"><span>${esc(k)}</span><span>${esc(v||'-')}</span></div>`}
function sourceLink(source,compact=false) {
  const label=source?.label||source?.raw||'';
  if(!label)return '';
  const cls=`source-link${compact?' compact':''}`;
  if(source?.url)return `<a class="${cls}" data-external-source href="${esc(source.url)}" target="_blank" rel="noopener noreferrer" title="${esc(t('openSource'))}"><span>${esc(label)}</span><span aria-hidden="true">↗</span></a>`;
  return `<span class="${cls} muted"><span>${esc(label)}</span></span>`;
}
function contractSections(task) {
  const doc=task.document||{}, req=doc.requirements||{}, kind=doc.contract_kind||'legacy', ss=doc.section_summaries||{};
  if(kind==='simple'){
    const definition=`<div class="contract-note">${esc(t('simpleNote'))}</div><h3>${esc(t('goal'))}</h3><div class="markdown">${markdown(req.goal)}</div>`;
    const acceptance=`<div class="markdown">${markdown(req.acceptance)}</div>`;
    return semanticSection('task-definition',t('taskDefinition'),ss.task_definition,definition)+semanticSection('acceptance',t('completionCriteria'),ss.acceptance,acceptance);
  }
  if(kind==='defined'){
    const background=semanticSection('background',t('backgroundProblem'),ss.background,`<div class="contract-note">${esc(t('definedNote'))}</div><div class="markdown">${markdown(req.background)}</div>`);
    const requirements=semanticSection('requirements',t('requirementsAndConstraints'),ss.requirements,`<h3>${esc(t('goal'))}</h3><div class="markdown">${markdown(req.goal)}</div><h3>${esc(t('requirements'))}</h3><div class="markdown">${markdown(req.requirements)}</div>`);
    const scope=semanticSection('scope',t('workScope'),ss.scope,`<h3>${esc(t('scopeIn'))}</h3><div class="markdown">${markdown(req.scope_in)}</div><h3>${esc(t('scopeOut'))}</h3><div class="markdown">${markdown(req.scope_out)}</div><h3>${esc(t('constraints'))}</h3><div class="markdown">${markdown(req.constraints)}</div>`);
    const acceptance=semanticSection('acceptance',t('completionCriteria'),ss.acceptance,`<div class="markdown">${markdown(req.acceptance)}</div>`);
    return background+requirements+scope+acceptance;
  }
  const legacy=doc.legacy_description||task.fields?.설명;
  return semanticSection('legacy-task',t('legacyDetails'),ss.legacy_task,`<div class="contract-note">${esc(t('legacyNote'))}</div><div class="markdown">${markdown(legacy)}</div>`);
}
function detailToc() {
  const icon=`<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/></svg>`;
  return `<button class="detail-toc-fab" type="button" aria-label="${esc(t('tocOpen'))}" title="${esc(t('tocTitle'))}">${icon}</button><div class="detail-toc-scrim" aria-hidden="true"></div><aside class="detail-toc" aria-label="${esc(t('tocTitle'))}"><div class="detail-toc-head"><div class="detail-toc-title">${esc(t('tocTitle'))}</div><button class="detail-toc-close" type="button" aria-label="${esc(t('tocClose'))}" title="${esc(t('tocClose'))}">×</button></div><nav class="detail-toc-nav"></nav></aside>`;
}
let disposeDetailIdentity=null;
function bindDetailIdentity() {
  const detail=document.querySelector('.detail-layout .detail');
  const head=detail.querySelector('.detail-head');
  const row=detail.querySelector('.detail-identity');
  const topbar=document.querySelector('.topbar');
  let frame=0;
  const update=()=>{
    frame=0;
    const bar=topbar?.getBoundingClientRect();
    const height=row.offsetHeight;
    const visible=window.scrollY>0 && head.getBoundingClientRect().bottom<=Math.max(0,bar?.bottom||0);
    detail.style.setProperty('--detail-top',`${bar?.height||0}px`);
    detail.style.setProperty('--detail-identity-height',`${height}px`);
    row.classList.toggle('visible',visible);
  };
  const schedule=()=>{
    if(!frame)frame=requestAnimationFrame(update);
  };
  const observer=typeof ResizeObserver==='undefined'?null:new ResizeObserver(schedule);
  if(topbar)observer?.observe(topbar);
  observer?.observe(head);
  observer?.observe(row);
  window.addEventListener('scroll',schedule,{passive:true});
  window.addEventListener('resize',schedule);
  disposeDetailIdentity=()=>{
    cancelAnimationFrame(frame);
    observer?.disconnect();
    window.removeEventListener('scroll',schedule);
    window.removeEventListener('resize',schedule);
  };
  update();
}
function openDetailSection(id,behavior='smooth') {
  const target=document.getElementById(id);
  if(!target)return;
  if(target.tagName?.toLowerCase()==='details')target.open=true;
  target.scrollIntoView({behavior,block:'start'});
  history.replaceState({},'',`${location.pathname}${location.search}#${encodeURIComponent(id)}`);
}
function bindDetailToc() {
  const layout=document.querySelector('.detail-layout');
  const toc=document.querySelector('.detail-toc-nav');
  const toggle=document.querySelector('.detail-toc-fab');
  const close=document.querySelector('.detail-toc-close');
  const scrim=document.querySelector('.detail-toc-scrim');
  const sections=[...document.querySelectorAll('.detail-section[id]')];
  if(!layout||!toc||!sections.length)return;
  const setOpen=open=>{
    layout.classList.toggle('toc-open',Boolean(open));
    toggle?.setAttribute('aria-expanded',open?'true':'false');
  };
  toggle?.setAttribute('aria-expanded','false');
  toggle?.addEventListener('click',()=>setOpen(!layout.classList.contains('toc-open')));
  close?.addEventListener('click',()=>setOpen(false));
  scrim?.addEventListener('click',()=>setOpen(false));
  toc.innerHTML=sections.map((section,i)=>`<a href="#${esc(section.id)}" data-toc-target="${esc(section.id)}" class="${i===0?'active':''}">${esc(section.dataset.tocLabel||section.querySelector('h2')?.textContent||section.id)}</a>`).join('');
  toc.querySelectorAll('[data-toc-target]').forEach(link=>link.addEventListener('click',e=>{
    e.preventDefault();
    openDetailSection(link.dataset.tocTarget);
    if(window.matchMedia('(max-width:1280px)').matches)setOpen(false);
  }));
  const setActive=id=>toc.querySelectorAll('[data-toc-target]').forEach(link=>link.classList.toggle('active',link.dataset.tocTarget===id));
  if('IntersectionObserver' in window){
    const observer=new IntersectionObserver(entries=>{
      const visible=entries.filter(x=>x.isIntersecting).sort((a,b)=>a.boundingClientRect.top-b.boundingClientRect.top);
      if(visible[0])setActive(visible[0].target.id);
    },{rootMargin:'-18% 0px -68% 0px',threshold:[0,0.01]});
    sections.forEach(section=>observer.observe(section));
  }
  const hash=decodeURIComponent(location.hash.replace(/^#/,''));
  if(hash&&document.getElementById(hash))requestAnimationFrame(()=>openDetailSection(hash,'auto'));
}
function bindDetailInteractions() {
  document.querySelectorAll('[data-detail-target]').forEach(link=>link.addEventListener('click',e=>{
    e.preventDefault();
    openDetailSection(link.dataset.detailTarget);
  }));
  document.querySelectorAll('[data-relation-id]').forEach(btn=>btn.addEventListener('click',e=>{
    e.preventDefault();
    e.stopPropagation();
    openTask(btn.dataset.relationId);
  }));
  document.querySelectorAll('[data-tag-filter]').forEach(btn=>btn.addEventListener('click',e=>{
    e.preventDefault(); e.stopPropagation();
    state.detail=null;
    if(!state.tagFilters.includes(btn.dataset.tagFilter))state.tagFilters=[...state.tagFilters,btn.dataset.tagFilter];
    state.view='backlog'; state.detailTask=null; state.listPage=1; state.selectedIndex=0;
    history.pushState({},'',backlogUrl()); refreshList();
  }));
}
// Canonical lifecycle markup is independently replaceable without rebuilding
// the task document, resetting disclosures or disturbing the reading position.
function detailLifecycleBody(task) {
  const lc=task.lifecycle||{}, events=lc.events||[];
  const currentAgent=task.file_state==='doing'?String(task.agent||task.fields?.Agent||'').trim():'';
  const ownerNote=currentAgent?`<p class="summary lifecycle-owner-note">${esc(state.language==='ko'?'현재 담당: ':'Current assignee: ')}<strong>${esc(currentAgent)}</strong> · ${esc(state.language==='ko'?'아래는 과거 담당자와 기록 주체를 포함한 전체 이력입니다.':'History below includes former assignees and event authors.')}</p>`:'';

  const timingInferred=Boolean(lc.lifecycle_inferred), timingIncomplete=Boolean(lc.timing_incomplete);
  const lifecycleBody=`${ownerNote}${lifecycleSnapshotNotice(task)}${task.content_only&&!task.snapshot?(state.detailLifecycleError
    ?`<div class="lifecycle-load-error" role="alert"><span>${esc(state.language==='ko'?'실행·라이프사이클 정보를 불러오지 못했습니다.':'Could not load lifecycle and runtime details.')}</span><button type="button" id="lifecycleRetryBtn" class="action-btn secondary">${esc(state.language==='ko'?'다시 시도':'Retry')}</button></div>`
    :`<p class="summary">${esc(state.language==='ko'?'실행·라이프사이클 정보 확인 중…':'Checking lifecycle and runtime details…')}</p>`):''}${timingInferred?`<div class="timing-note"><strong>${esc(t('provisionalTiming'))}</strong><span>${esc(t('provisionalTimingDetail'))}</span></div>`:''}${timingIncomplete?`<div class="timing-note warning"><strong>${esc(t('incompleteHistory'))}</strong><span>${esc(t('incompleteHistoryDetail'))}</span></div>`:''}${events.length?`<div class="timeline">${events.map((e,i)=>{
    const isCurrent=i===events.length-1 && e.state!=='done' && Boolean(e.at) && Number.isFinite(new Date(e.at).getTime());
    const duration=isCurrent?fmtSec(Math.max(0,(Date.now()-new Date(e.at).getTime())/1000)):(e.interval||'-');
    const durationHTML=duration&&duration!=='-'?`${esc(t('stayed'))} <span${isCurrent?` class="live-lifecycle-interval" data-state-at="${esc(e.at)}"`:''}>${esc(duration)}</span>`:'';
    return `<div class="timeline-event"><span class="timeline-dot"></span><span class="timeline-time">${esc(new Date(e.at).toLocaleString(localeCode()))}</span><div class="timeline-label"><strong>${esc(lifecycleEventLabel(e.label))}${e.provisional?` · ${esc(t('provisional'))}`:''}</strong><small>${durationHTML}${lifecycleEvidenceLabel(e)?` · ${esc(lifecycleEvidenceLabel(e))}`:''}</small></div></div>`;
  }).join('')}</div>`:task.content_only?'':`<p class="summary">${esc(t('noLifecycle'))}</p>`}`;
  return lifecycleBody;
}
// Read-only collaborative assignment presentation. The Markdown remains authoritative.
// No runtime state is inferred from this roster; execution is shown in Lifecycle.
function backlogWorkerRoster(raw) {
  const source=String(raw||'').replace(/\r\n?/g,'\n');
  const lines=source.split('\n');
  let start=-1, level=0;
  for(let i=0;i<lines.length;i++){
    const m=lines[i].match(/^(#{2,4})\s+(작업 참여자|협업 참여자|Worker Assignments)\s*$/i);
    if(m){start=i+1;level=m[1].length;break}
  }
  if(start<0)return [];
  const rows=[];
  for(let i=start;i<lines.length;i++){
    if(new RegExp('^#{1,'+level+'}\\s+').test(lines[i]))break;
    const line=lines[i].trim();
    if(!line.startsWith('|'))continue;
    const cells=line.replace(/^\||\|$/g,'').split('|').map(v=>v.trim().replace(/^`|`$/g,''));
    if(cells.length<3 || /^:?-{3,}:?$/.test(cells[0]))continue;
    if(/^(worker|에이전트|참여자)$/i.test(cells[0]))continue;
    const [agent,role,scope,sourceOfAssignment='']=cells;
    if(!agent||!role||!scope)continue;
    rows.push({agent,role,scope,source:sourceOfAssignment});
  }
  return rows;
}
function backlogWorkerRosterSection(task) {
  const workers=backlogWorkerRoster(task.raw_markdown);
  if(!workers.length)return '';
  const cells=workers.map(w=>`<tr><td><strong>${esc(w.agent)}</strong></td><td>${esc(w.role)}</td><td>${esc(w.scope)}</td><td>${esc(w.source||'-')}</td></tr>`).join('');
  const title=state.language==='ko'?'작업 참여자':'Worker assignments';
  const heads=state.language==='ko'?['Worker','역할','담당 범위','배정 경위']:['Worker','Role','Scope','Assignment origin'];
  return `<section class="section detail-section collaboration-section" id="collaboration" data-toc-label="${esc(title)}"><h2>${esc(title)}</h2><div class="collaboration-scroll"><table><thead><tr>${heads.map(h=>`<th>${esc(h)}</th>`).join('')}</tr></thead><tbody>${cells}</tbody></table></div><p class="collaboration-note">${esc(state.language==='ko'?'참여 역할은 백로그에 선언된 계획이며, 실제 착수·완료는 Lifecycle에서 확인합니다.':'Roster shows declared roles; consult Lifecycle for observed execution.')}</p></section>`;
}
// Activity is fetched independently so canonical task text and lifecycle remain fast.
const activityDetailCache=new Map();
const activityDetailPending=new Map();
function activityDetailKey(id,project=state.project){return JSON.stringify([project,String(id||'').toUpperCase()]);}
function activityDuration(ms){if(!Number.isFinite(ms)||ms<0)return '—';return fmtSec(Math.round(ms/1000));}

const activityDetailViews=new Map();
let workflowTimelineEntry=null;
function syncWorkflowTimelineEntry(){
  const entry=state.view==='backlog'&&state.detail?JSON.stringify([state.project,state.backlog,String(state.detail).toUpperCase()]):null;
  if(entry!==workflowTimelineEntry&&entry){const prefs=activityDetailPrefs(state.detail);prefs.window=null;prefs.windowMode='fit';prefs.selection=null;}
  workflowTimelineEntry=entry;
}
const ACTIVITY_DETAIL_MAX_ROWS=450;
const ACTIVITY_DETAIL_MAX_LEDGER=120;
function activityDetailPrefs(id,project=state.project){
  const key=activityDetailKey(id,project);
  if(!activityDetailViews.has(key)){
    if(activityDetailViews.size>=24)activityDetailViews.delete(activityDetailViews.keys().next().value);
    activityDetailViews.set(key,{round:'all',mode:'timeline',zoom:1,focus:'manual',groupAgents:false,ledger:false,windowMode:'fit'});
  }
  return activityDetailViews.get(key);
}
function activityEventTime(value,ko){
  const stamp=Date.parse(value||'');
  return Number.isFinite(stamp)?new Date(stamp).toLocaleString(ko?'ko-KR':'en-US'):'—';
}
function activityRoundBreakdown(segments){
  const rounds=new Map();
  for(const seg of segments){
    if(!Number.isFinite(seg.duration_ms)||seg.duration_ms<0)continue;
    const round=Number(seg.round)||0;
    if(!rounds.has(round))rounds.set(round,new Map());
    const group=rounds.get(round);
    group.set(seg.type,(group.get(seg.type)||0)+seg.duration_ms);
  }
  return rounds;
}
function activityDisplayType(type,ko){
  const names={activity:['활동','Activity'],requirements:['요구사항 분석','Requirements'],research:['자료 조사','Research'],implementation:['구현','Implementation'],targeted_test:['대상 테스트','Targeted test'],full_regression:['전체 회귀','Full regression'],build_check:['빌드 확인','Build check'],controller_review:['Controller 검토','Controller review'],controller_rereview:['Controller 재검토','Controller rereview'],handoff:['작업 인계','Handoff'],recovery:['복구 작업','Recovery'],other:['기타 활동','Other activity'],registration_authorization:['작업 실행 승인','Execution authorization']};
  return names[type]?(ko?names[type][0]:names[type][1]):String(type||'—');
}
function activityDisplayRole(role,ko){
  return ({registrar:'Registrar',controller:'Controller',sub_controller:'Sub-Controller',worker:'Worker',reviewer:'Reviewer'})[role]||workflowText(ko,'역할 미확인','Role unverified');
}
function activityDisplayWait(kind,ko){
  const names={registration_queue:['작업 배정 대기','Awaiting assignment'],dispatch_wait:['작업 착수 대기','Awaiting work start']};
  return names[kind]?(ko?names[kind][0]:names[kind][1]):String(kind||'—');
}
function activityDisplayDuration(ms,ko){
  if(!Number.isFinite(ms)||ms<0)return '—';
  if(ms>0&&ms<1000)return new Intl.NumberFormat(ko?'ko-KR':'en-US',{maximumFractionDigits:3}).format(ms)+(ko?'밀리초':'ms');
  const sec=Math.round(ms/1000),h=Math.floor(sec/3600),m=Math.floor(sec%3600/60),s=sec%60;
  return (ko?[h?h+'시간':null,m?m+'분':null,(!h&&!m||s)?s+'초':null]:[h?h+'h':null,m?m+'m':null,(!h&&!m||s)?s+'s':null]).filter(Boolean).join(' ');
}
function workflowText(ko,koText,enText){return ko?koText:enText;}
// Presentation only: the raw type, role, source intervals and nanosecond layout stay intact.
const WORKFLOW_ACTIVITY_TYPES=['activity','requirements','research','implementation','targeted_test','full_regression','build_check','controller_review','controller_rereview','handoff','recovery','other'];
function workflowTypeClass(type){return WORKFLOW_ACTIVITY_TYPES.includes(type)?type:'unknown';}
// Classify the schema's Activity kinds first. A familiar label on an execution
// fact is not evidence of measured work; absent types on gaps are not unknown Activity.
function workflowIntervalPresentation(interval){
  if(['activity','activity_open','activity_unreported'].includes(interval.kind)||interval.scope==='phase_participation')return {category:WORKFLOW_ACTIVITY_TYPES.includes(interval.type)?'known':'unknown',typeClass:workflowTypeClass(interval.type)};
  const legacyFacts={execution_report:['unclassified_execution','registration_authorization'],handoff_review:['unclassified_review'],native_observed:['unclassified_execution']};
  if(legacyFacts[interval.kind]?.includes(interval.type)&&interval.measured!==true)return {category:'legacy_fact',typeClass:null};
  if(['execution_report','handoff_review','native_observed','registered','assigned','started','resumed','completed','registration_authorization'].includes(interval.kind))return {category:'fact',typeClass:null};
  if(['activity_unmeasured','unmeasured','confirmed_wait','collection_failed'].includes(interval.kind))return {category:'gap',typeClass:null};
  if(interval.kind==='activity_unreported')return {category:'unreported',typeClass:null};
  return {category:'unclassified',typeClass:null};
}
function workflowTypeSwatch(type){return '<i class="workflow-type-swatch wf-type-'+workflowTypeClass(type)+'" aria-hidden="true"></i>';}
function workflowDisplayedType(type,ko,wf,row=null){
  if(['controller_review','controller_rereview'].includes(type)){
    const reviewRow=r=>r.role==='reviewer'||reviewRowPresentation(wf,r)?.purpose_verified===true&&reviewRowPresentation(wf,r)?.purpose==='review';
    if(row&&reviewRow(row))return workflowText(ko,type==='controller_review'?'검수 활동':'재검수 활동',type==='controller_review'?'Review activity':'Rereview activity');
    if(!row&&(wf.rows||[]).some(reviewRow))return workflowText(ko,type==='controller_review'?'검토·검수':'재검토·재검수',type==='controller_review'?'Review':'Rereview');
  }
  return activityDisplayType(type,ko);
}
function workflowStateLegend(ko){
  const states=[['measured','측정 활동 · 종료 보고됨','Measured Activity · end reported'],['open','진행 활동 · 종료 미확인','Open Activity · end unverified'],['execution','실행·인계 사실 · 활동 미측정','Execution / handoff fact · Activity unmeasured'],['unreported','단계 종료 보고 누락','Phase-end report missing'],['native_observed','실행 관측 경계 · 단계 미측정','Observed execution bounds · phase unmeasured'],['wait','보고된 대기 · 유휴시간 아님','Reported wait · not idle time'],['collection_failed','수집 실패 · 미측정','Collection failed · unmeasured'],['unmeasured','활동 미측정 · 무활동 뜻 아님','Unmeasured · does not mean no work']];
  return '<ul class="workflow-state-legend" aria-label="'+esc(workflowText(ko,'측정과 근거 구분','Measurement and evidence'))+'">'+states.map(([key,kr,en])=>'<li data-workflow-state="'+key+'"><i class="workflow-state-swatch workflow-state-'+key+'" aria-hidden="true"></i>'+esc(workflowText(ko,kr,en))+'</li>').join('')+'</ul>';
}
function workflowParticipationGapClass(gap){
  if(gap.status==='before_participation'||gap.status==='after_participation')return '';
  return gap.status==='confirmed_wait'?'confirmed_wait':'unmeasured';
}
function workflowParticipationGaps(wf,row,selected){
  const round=(wf.rounds||[]).find(value=>String(value.number)===selected);
  const next=round&&(wf.rounds||[]).find(value=>value.number===round.number+1);
  const lower=workflowTimeNS(round?.started_at||wf.axis?.start),upper=workflowTimeNS(next?.started_at||wf.axis?.end);
  if(lower===null||upper===null)return [];
  return (row.gaps||[]).flatMap((gap,index)=>{
    const status=workflowParticipationGapClass(gap);
    if(!status)return [];
    const start=workflowTimeNS(gap.start),end=workflowTimeNS(gap.end);
    if(start===null||end===null)return [];
    const from=start<lower?lower:start,to=end>upper?upper:end;
    return to>from?[{status,from,to,index}]:[];
  });
}
function workflowCurrentTypeLegend(wf,prefs,ko){
  const rows=(Array.isArray(wf.rows)?wf.rows:[]).filter(row=>prefs.round==='all'||workflowRowRounds(row).some(n=>String(n??'unknown')===String(prefs.round)));
  const present=new Set(rows.flatMap(row=>workflowRoundIntervals(row,prefs.round).map(interval=>workflowIntervalPresentation(interval).typeClass)).filter(Boolean));
  const types=[...WORKFLOW_ACTIVITY_TYPES,'unknown'].filter(type=>present.has(type));
  const gapStates=new Set(rows.flatMap(row=>workflowParticipationGaps(wf,row,String(prefs.round)).map(gap=>gap.status)));
  const displayedKinds=new Set(rows.flatMap(row=>workflowRoundIntervals(row,prefs.round).map(interval=>interval.kind)));
  const phaseStates=new Set(rows.flatMap(row=>workflowRoundIntervals(row,prefs.round).map(interval=>interval.phase_status)).filter(Boolean));
  if(rows.some(row=>workflowRoundIntervals(row,prefs.round).some(i=>i.kind==='activity_open'&&!i.phase_status)))gapStates.add('open');
  if([...displayedKinds].some(kind=>['execution_report','handoff_review','activity_unreported','operation_execution','operation_unreported'].includes(kind)))gapStates.add('execution');
  const phaseLegend=Object.entries(WORKFLOW_PHASE_STATUS).filter(([status])=>phaseStates.has(status))
    .map(([status,labels])=>'<li><i class="workflow-state-swatch workflow-state-'+(status==='current_open_phase'?'open':status==='missing_terminal_report'?'unreported':'execution')+'" aria-hidden="true"></i>'+esc(labels[ko?0:1])+'</li>').join('');
  const gapLegend=[['open','활동 종료 미확인','Activity end unverified'],['execution','실행 근거 · 활동 미측정','Execution evidence · Activity unmeasured'],['confirmed_wait','보고된 대기','Reported wait'],['unmeasured','기록 미측정 구간','Unmeasured gap']]
    .filter(([key])=>gapStates.has(key))
    .map(([key,kr,en])=>'<li><i class="workflow-state-swatch workflow-state-'+key+'" aria-hidden="true"></i>'+esc(workflowText(ko,kr,en))+'</li>').join('');
  const typeLegend=types.map(type=>'<li class="wf-type-'+type+'" data-workflow-legend-type="'+type+'">'+workflowTypeSwatch(type)+esc(type==='unknown'?workflowText(ko,'알 수 없는 유형','Unknown type'):workflowDisplayedType(type,ko,wf))+'</li>').join('');
  return (typeLegend?'<ul class="workflow-type-legend" data-workflow-type-legend aria-label="'+esc(workflowText(ko,'현재 회차의 활동 유형','Activity types in the selected rounds'))+'">'+typeLegend+'</ul>':'')+
    (gapLegend||phaseLegend?'<ul class="workflow-state-legend workflow-visible-states" aria-label="'+esc(workflowText(ko,'표시 중인 구간 상태','Visible interval states'))+'">'+phaseLegend+gapLegend+'</ul>':'');
}
function workflowTypeLegend(ko,wf,prefs){
  const reference='<ul class="workflow-type-reference">'+WORKFLOW_ACTIVITY_TYPES.map(type=>'<li class="wf-type-'+type+'" data-workflow-reference-type="'+type+'">'+workflowTypeSwatch(type)+esc(workflowDisplayedType(type,ko,wf))+'</li>').join('')+'</ul>';
  return '<div class="workflow-current-legend">'+workflowCurrentTypeLegend(wf,prefs,ko)+'</div><details class="workflow-legend-help"><summary>'+esc(workflowText(ko,'전체 활동 유형과 측정 상태','All activity types and measurement states'))+'</summary><p>'+esc(workflowText(ko,'범례는 선택한 회차에 보고된 활동 유형입니다. 막대와 선택 상세에서 활동 이름을 확인할 수 있습니다. 지원 목록 밖의 활동 유형은 중립색으로 표시하며 정확한 유형은 상세 근거에서 확인할 수 있습니다.','The legend shows Activity types reported in the selected rounds. Bars and selected details identify each activity. Types outside this list use a neutral color; exact types remain available in the evidence.'))+'</p>'+reference+workflowStateLegend(ko)+'</details>';
}
function workflowGapLabel(status,ko){return ({before_participation:['관측된 참여 전','Before observed participation'],after_participation:['관측된 참여 종료 후','After observed participation'],unmeasured:['활동 미측정 · 무활동 뜻 아님','Activity unmeasured · does not mean no work'],confirmed_wait:['명시적으로 보고된 대기','Explicitly reported wait'],native_observed:['실행 관측 · 단계 활동 미측정','Execution observed · phase Activity unmeasured'],collection_failed:['수집 실패 · 활동 미측정','Collection failed · Activity unmeasured']})[status]?.[ko?0:1]||workflowText(ko,'활동 미측정','Activity unmeasured');}
// Marker identities address the original payload, including entries without usable
// times. Geometry never supplies a missing source boundary.
const workflowAnchorSelector='[data-workflow-entry],[data-workflow-row-select],[data-workflow-marker],[data-workflow-cluster]';
// A source may paint several disjoint fragments. Absolute start distinguishes
// them without changing on pan, zoom, or an open fragment extending at its end.
function workflowFragmentKey(source,fromNS){
  return JSON.stringify(['fragment',source,String(fromNS)]);
}
function workflowAnchorKey(node){
  const data=node?.dataset;
  if(!data)return null;
  if(data.workflowCluster)return data.workflowCluster;
  if(data.workflowEventKey)return data.workflowEventKey;
  if(data.workflowFragment)return data.workflowFragment;
  if(data.workflowMarker)return JSON.stringify([node.classList.contains('workflow-marker-option')?'marker-option':'marker',data.workflowMarker]);
  if(data.workflowRowSelect)return JSON.stringify(['row',data.workflowRowSelect]);
  return null;
}
function workflowRestoreFocus(root,key,viewport){
  if(!key)return;
  const source=[...root.querySelectorAll(workflowAnchorSelector)].find(node=>workflowAnchorKey(node)===key);
  const anchor=source?.workflowCluster||source;
  (anchor&&anchor.tabIndex!==-1&&!anchor.closest('details:not([open])')&&anchor.getClientRects().length?anchor:viewport)?.focus({preventScroll:true});
}
function workflowMarkers(wf,row=null){
  return [...(row?.role_facts||[]).map((value,index)=>({key:JSON.stringify(['marker',row.id,'fact',value.id??null,index]),row,review_presentation:reviewRowPresentation(wf,row),kind:'fact',value})),...(row?row.gaps||[]:wf.unmeasured_intervals||[]).map((value,index)=>({key:JSON.stringify(['marker',row?.id??null,'gap',value.id??null,index]),row,review_presentation:reviewRowPresentation(wf,row),kind:'gap',value}))];
}
function workflowFactIdentity(value){
  return value.id||JSON.stringify([value.kind,value.type,value.at,value.source,value.source_at,value.evidence,value.reason,value.attempt_id,value.assignment_id,value.handoff_id]);
}
function workflowDistinctFacts(markers){
  const seen=new Set();
  return markers.filter(marker=>{
    if(marker.kind!=='fact')return false;
    const key=workflowFactIdentity(marker.value);
    if(seen.has(key))return false;
    seen.add(key);
    return true;
  });
}
function workflowMarkerLabel(marker,ko){
  const value=marker.value,unknown=workflowText(ko,'종류 미확인','Kind unverified');
  const kinds={same_native_resumed:['동일 native의 새 실행 재개','Same native resumed in new episode'],registered:['등록','Registered'],started:['시작 보고','Start reported'],resumed:['재개 보고','Resume reported'],assigned:['배정','Assigned'],execution_approved:['실행 승인','Execution authorized'],registration_authorization:['실행 승인','Execution authorized'],observed_execution:['실행 관측','Execution observed'],handoff_prepared:['인계 준비','Handoff prepared'],handoff_delivered:['인계 전달','Handoff delivered'],handoff_claimed:['인계 수신','Handoff claimed'],handoff_review:['검토 인계','Review handoff'],collection_failed:['수집 실패','Collection failed'],worker_completed:['Worker 완료 보고','Worker completion reported'],completed:['완료 기록','Completion recorded']};
  const kind=value.type||value.kind;
  return marker.kind==='fact'?workflowText(ko,'관측 사실','Observed fact')+' · '+(kinds[kind]?.[ko?0:1]||kind||unknown):workflowGapLabel(value.status||'unmeasured',ko)+(value.kind?' · '+value.kind:'');
}
function workflowMarkerTime(value,ko){return value&&!String(value).startsWith('0001-01-01T00:00:00')&&Number.isFinite(Date.parse(value))?activityEventTime(value,ko):workflowText(ko,'시각 미확인','Time unverified');}
function workflowMarkerNote(marker,ko){
  if(marker.kind==='fact'&&marker.value.kind==='assigned'&&!marker.value.author_attempt_id&&marker.value.reason?.startsWith('Controller assignment author'))return workflowText(ko,'배정 사건의 Controller 실행 연결 미확인','Controller execution link for the assignment is unverified');
  if(marker.kind==='fact'&&marker.value.kind==='same_native_resumed')return workflowText(ko,'현재 재개를 관측한 시점입니다. 이전 native 종료 시각은 원천 근거이며, 그 사이를 활동이나 대기로 채우지 않습니다.','Current resume observation. The previous native end is source evidence; the intervening time is not inferred Activity or wait.');
  if(marker.kind==='fact')return workflowText(ko,'한 시점에 관측된 사실입니다. 작업 시간이 아닙니다.','An observed instant, not time spent working.');
  const status=marker.value.status;
  if(status==='before_participation'||status==='after_participation')return workflowText(ko,'관측된 참여 범위 밖입니다. 실제 부재나 무활동을 확정하지 않습니다.','Outside observed participation bounds; absence or inactivity is not established.');
  if(status==='native_observed')return workflowText(ko,'실행이 관측된 경계입니다. 단계별 활동 시간을 측정한 것은 아닙니다.','Observed execution bounds, not measured phase Activity.');
  if(status==='confirmed_wait')return workflowText(ko,'명시적으로 보고된 대기입니다. 유휴시간을 뜻하지 않습니다.','Explicitly reported wait; this does not establish idle time.');
  if(status==='collection_failed')return workflowText(ko,'수집 실패로 활동을 확인할 수 없습니다. 무활동이나 정체를 뜻하지 않습니다.','Collection failed; this does not establish inactivity or a stall.');
  return workflowText(ko,'활동을 측정하지 못한 구간입니다. 무활동이나 정체를 뜻하지 않습니다.','Activity was not measured; this does not establish inactivity or a stall.');
}
function workflowMarkerAttrs(marker,ko){
  const v=marker.value,summary=[marker.row?workflowActorLabel(marker.row,ko):workflowText(ko,'전체 미측정 경계','Unmeasured bounds'),marker.kind==='fact'&&marker.row?workflowRoundLabel(Object.hasOwn(v,'round')?v.round:marker.row.round,ko):'',workflowMarkerLabel(marker,ko),marker.kind==='fact'?workflowMarkerTime(v.at,ko):workflowMarkerTime(v.start,ko)+' — '+workflowMarkerTime(v.end,ko),workflowMarkerNote(marker,ko)].join(' · ');
  return ' data-workflow-marker="'+esc(marker.key)+'" data-workflow-title="'+esc(summary)+'" data-workflow-fingerprint="'+esc(JSON.stringify([marker.row?.role,marker.row?.display_name,marker.row?.display_name_source,marker.row?.name_evidence,marker.review_presentation,v]))+'" aria-label="'+esc(summary)+'"';
}
function workflowMarkerOptions(wf,row,prefs,ko){
  const markers=workflowMarkers(wf,row).filter(m=>m.kind!=='fact'||workflowRoundMatches(m.value,row,prefs.round)),scope=row?.id??'global';if(!markers.length)return '';
  return '<details class="workflow-marker-options" data-workflow-marker-options="'+esc(scope)+'"'+(prefs.markerOptions?.[scope]?' open':'')+'><summary>'+esc(workflowText(ko,'표식 선택','Select marker'))+' ('+markers.length+')</summary><div>'+markers.map(marker=>'<button type="button" class="workflow-marker-option"'+workflowMarkerAttrs(marker,ko)+'>'+esc(workflowMarkerLabel(marker,ko))+'<small>'+esc(marker.kind==='fact'?workflowMarkerTime(marker.value.at,ko):workflowMarkerTime(marker.value.start,ko)+' — '+workflowMarkerTime(marker.value.end,ko))+'</small></button>').join('')+'</div></details>';
}
function workflowGapEvidence(wf,ko,prefs){
  const rows=Array.isArray(wf.rows)?wf.rows:[],facts=rows.flatMap(row=>(Array.isArray(row.role_facts)?row.role_facts:[]).map(fact=>({row, fact}))),gaps=rows.flatMap(row=>(Array.isArray(row.gaps)?row.gaps:[]).map(gap=>({row,gap})));
  if(!facts.length&&!gaps.length&&!(wf.unmeasured_intervals||[]).length&&!wf.reporting?.roles)return '';
  const items=facts.map(({row,fact})=>'<li><strong>'+esc(workflowActorLabel(row,ko)+' · '+workflowText(ko,'관측 사실 · 활동 미측정','Observed fact · Activity unmeasured'))+'</strong><span>'+esc(activityEventTime(fact.at,ko)+' · '+fact.kind+' · '+fact.source)+'</span><p>'+esc(fact.reason||'')+'</p><pre>'+esc(JSON.stringify(fact,null,2))+'</pre></li>').join('');
  const bounds=[...(wf.unmeasured_intervals||[]).map(gap=>({gap})),...gaps].map(({row,gap})=>'<li><strong>'+esc((row?workflowActorLabel(row,ko)+' · ':'')+workflowGapLabel(gap.status||'unmeasured',ko))+'</strong><span>'+esc(activityEventTime(gap.start,ko)+' — '+activityEventTime(gap.end,ko))+'</span><pre>'+esc(JSON.stringify(gap,null,2))+'</pre></li>').join('');
  const roleStatus=(wf.reporting?.roles||[]).map(item=>{const status=({not_recorded:['활동 보고 없음','No Activity reports'],recorded:['활동 보고 있음','Activity reported'],partial:['활동 보고 일부 누락','Some Activity reports missing']})[item.status]?.[ko?0:1]||workflowText(ko,'수집 상태 미확인','Collection status unverified');return '<li>'+esc(activityDisplayRole(item.role,ko)+' · '+status+' · '+workflowText(ko,'관측 사실 ','Observed facts ')+(Number.isFinite(item.fact_count)?item.fact_count:'—')+' · '+workflowText(ko,'활동 이벤트 ','Activity events ')+(Number.isFinite(item.activity_event_count)?item.activity_event_count:'—'))+'</li>';}).join('');
  return (roleStatus?'<ul class="workflow-role-coverage" aria-label="'+esc(workflowText(ko,'역할별 원천 수집 상태 · 화면 필터와 별도','Source collection by role · separate from display filters'))+'">'+roleStatus+'</ul>':'')+workflowExecutionCoverage(wf,ko)+'<details class="workflow-disclosure workflow-gap-evidence"><summary>'+esc(workflowText(ko,'관측 사실과 미측정 구간 근거','Observed facts and unmeasured interval evidence'))+'</summary><p>'+esc(workflowText(ko,'점은 원천의 한 시점이며 활동 시간이 아닙니다. 대기·실행 관측·수집 실패는 단계별 활동 측정과 다릅니다.','Points mark source instants, not Activity duration. Wait, execution observations and collection failures differ from measured phase Activity.'))+'</p><ul>'+items+bounds+'</ul>'+(wf.reporting?.roles?'<pre>'+esc(JSON.stringify({scope:wf.reporting.scope,roles:wf.reporting.roles},null,2))+'</pre>':'')+workflowMarkerOptions(wf,null,prefs,ko)+'</details>';
}
function workflowExecutionCoverage(wf,ko){
  const roles=(wf.reporting?.roles||[]).filter(r=>r.execution_coverage);
  if(!roles.length)return '';
  const labels={confirmed_closed_activity:['양쪽 경계가 확인된 활동','Activity with confirmed boundaries'],open_start:['START만 관측','START observed only'],open_phase:['종료 미확인 단계','Phase end unverified'],closed_phase:['종료가 확인된 단계','Phase with confirmed end'],closed_operation:['종료가 확인된 작업 실행','Operation with confirmed end'],evidenced_wait:['근거가 확인된 대기','Evidenced wait'],observation_handoff:['관측·인계 사건','Observation / handoff event'],unmeasured:['미측정','Unmeasured'],unknown:['미확인','Unknown'],collection_failure:['수집 실패','Collection failure']};
  const body=roles.map(role=>{const coverage=role.execution_coverage;
    if(coverage.version!==1)return '<p>'+esc(activityDisplayRole(role.role,ko)+' · '+workflowText(ko,'지원하지 않는 실행 상세 버전','Unsupported execution detail version'))+'</p>';
    const items=Array.isArray(coverage.items)?coverage.items:[];
    return '<h4>'+esc(activityDisplayRole(role.role,ko))+'</h4><ol class="execution-coverage-items">'+items.slice(0,ACTIVITY_DETAIL_MAX_ROWS).map(item=>'<li><strong>'+esc(labels[item.category]?.[ko?0:1]||workflowText(ko,'분류 미확인','Category unknown'))+'</strong><span>'+esc(workflowMarkerTime(item.start,ko)+' — '+(item.end?workflowMarkerTime(item.end,ko):workflowText(ko,'종료 미확인','End unverified')))+' · '+esc(workflowMetric(item,ko))+'</span><p>'+esc(item.reason||workflowText(ko,'사유 미확인','Reason unknown'))+'</p><details><summary>'+esc(workflowText(ko,'신원·작업 연결·원본 경계','Identity, task associations and original boundary'))+'</summary><pre>'+esc(JSON.stringify(item,null,2))+'</pre></details></li>').join('')+'</ol>'+(items.length>ACTIVITY_DETAIL_MAX_ROWS?'<p>'+esc(workflowText(ko,'표시 한도 초과 · 원본 근거에서 전체 확인','Display limit reached · see full source evidence'))+'</p>':'')+((coverage.collection_errors||[]).length?'<p>'+esc(workflowText(ko,'수집 오류 있음 · 활동 없음이라는 뜻이 아닙니다.','Collection errors · does not mean no activity.'))+'</p><pre>'+esc(JSON.stringify(coverage.collection_errors,null,2))+'</pre>':'');
  }).join('');
  return '<details class="workflow-disclosure execution-coverage-detail"><summary>'+esc(workflowText(ko,'실행 추적 상세 · 축·활동 합계와 별도','Execution details · separate from axis and Activity totals'))+'</summary><p>'+esc(workflowText(ko,'작업 연결은 연관 관계입니다. 실행 시간은 한 번만 기록되며 작업별 전용 시간으로 합산하지 않습니다. 종료나 시간이 없으면 미측정으로 유지합니다.','Task links are associations. Operation time is recorded once and is not summed as exclusive time per task. Missing ends or durations remain unmeasured.'))+'</p>'+body+'</details>';
}
// Row identity is a verified session; round membership is source metadata.
function workflowRowRounds(row){return Array.isArray(row?.rounds)&&row.rounds.length?row.rounds.map(s=>s.round):[row?.round??null];}
function workflowRoundMatches(value,row,selected){return selected==='all'||String((Object.hasOwn(value||{},'round')?value.round:row?.round)??'unknown')===String(selected);}
function workflowRowRoundLabel(row,ko){return workflowRowRounds(row).map(n=>workflowRoundLabel(n,ko)).join(' · ');}
function workflowRoundIntervals(row,selected){return (row.intervals||[]).flatMap(i=>selected!=='all'&&i.round_spans?.length?i.round_spans.filter(span=>workflowRoundMatches(span,row,selected)).map(span=>({...i,...span,round_status:span.round==null?'unclassified':span.round===0?'initial':'rework',source_bounds:{start:i.start,end:i.end,duration_ms:i.duration_ms,round:i.round,round_status:i.round_status}})):workflowRoundMatches(i,row,selected)?[i]:[]);}
function workflowRoundLabel(round,ko){return round==null?workflowText(ko,'회차 미분류','Unclassified round'):Number(round)===0?workflowText(ko,'최초 작업','Initial work'):workflowText(ko,'보완'+round+'차','Correction '+round);}
function workflowIntervalRoundLabel(interval,row,ko){
  if(interval.round_status==='multiple')return workflowText(ko,'여러 회차','Multiple rounds');
  return workflowRoundLabel(Object.hasOwn(interval,'round')?interval.round:row?.round,ko);
}
function workflowIntervalRoundEvidence(interval,ko){
  const source=interval.source_bounds||interval;
  if(source.round_status!=='multiple')return '';
  const evidence=[];
  if(interval.source_bounds){
    const full=[workflowIntervalRoundLabel(source,null,ko),activityDisplayDuration(source.duration_ms,ko)].join(' · ');
    evidence.push(workflowText(ko,'전체 구간 ','Full interval ')+full);
  }
  if(Object.hasOwn(source,'round'))evidence.push(workflowText(ko,'원시 회차 ','Source round ')+workflowRoundLabel(source.round,ko));
  return evidence.join(' · ');
}
function reviewPresentationMap(value){
  const map=value?.control_snapshot?.reviewer_presentation||value?.reviewer_presentation;
  return map?.version===1&&map.by_attempt&&typeof map.by_attempt==='object'?map:null;
}
function reviewPresentationLookup(value,attemptIDs,nativeID){
  const map=reviewPresentationMap(value);if(!map||!nativeID)return null;
  const ids=[...new Set((attemptIDs||[]).filter(Boolean))];
  const matches=ids.map(id=>({id,p:map.by_attempt[id]})).filter(({id,p})=>p&&p.attempt_id===id&&p.native_id===nativeID).map(({p})=>p);
  return matches.length===1?matches[0]:null;
}
function reviewRowPresentation(wf,row){return reviewPresentationLookup(wf,(row?.intervals||[]).map(i=>i.attempt_id),row?.agent_id);}
function reviewNecessityLabel(necessity,ko){
  const level=typeof necessity==='string'?necessity:necessity?.level;
  return ({required:['필수','Required'],recommended:['권장','Recommended'],optional:['생략 가능','Optional']})[level]?.[ko?0:1]||workflowText(ko,'필요도 미확인','Necessity unknown');
}
function reviewReasonLabel(reason,ko){
  return ({explicit_or_high_risk_effect:['명시적 검수 요구 또는 영향이 큰 변경','Explicit review requirement or high-impact change'],incomplete_or_complex_evidence:['검증 근거가 부족하거나 변경이 복잡함','Limited verification evidence or complex change'],local_reversible_verified_effect:['영향이 국소적이며 되돌리기 쉽고 기존 검증으로 확인됨','Local, reversible change covered by established verification']})[reason]?.[ko?0:1]||reason;
}
function reviewStateLabel(value,ko){
  return ({source_unverified:['검수 소스 연결 확인 필요','Review source linkage needs verification'],identity_unverified:['검수 신원 연결 확인 필요','Review identity linkage needs verification'],omitted:['정책상 생략','Omitted by policy'],unassigned:['검수 미배정','Review unassigned'],requested:['검수 요청됨','Review requested'],started:['검수 착수 확인','Review start confirmed'],in_progress:['검수 진행 중','Review in progress'],reviewing:['검수 진행 중','Review in progress'],result_recorded:['검수 결과 보고 · 수용 미확인','Review result recorded · acceptance unverified'],needs_changes:['검수 수정 요청','Review changes requested'],accepted:['검수 수용','Review accepted'],failed:['검수 실패','Review failed'],unknown:['검수 상태 미확인','Review state unknown']})[value]?.[ko?0:1]||workflowText(ko,'검수 상태 미확인','Review state unknown');
}
function reviewGenerationLabel(p,ko){if(p?.generation_evidence==='verified_continuity_only')return workflowText(ko,'G 미확인','G unknown');return Number.isInteger(p?.session_generation)&&p.session_generation>0?'G'+p.session_generation:workflowText(ko,'G 미확인','G unknown');}
function reviewRoundLabel(p,ko){return p?.chain_id&&Number.isInteger(p.review_round)&&p.review_round>=0?workflowText(ko,'검수 '+p.review_round+'차','Review round '+p.review_round):workflowText(ko,'검수 차수 미확인','Review round unknown');}
function reviewPresentationSummary(p,ko){
  const purpose=p?.purpose_verified===true&&p.purpose==='review'?workflowText(ko,'검수 목적 확인','Review purpose verified'):'';
  return [purpose,reviewRoundLabel(p,ko),reviewStateLabel(p?.actual_state,ko)].filter(Boolean).join(' · ');
}
function workflowReviewPresentationDetail(wf,row,interval,marker,ko){
  if(!row)return '';
  const value=interval||marker?.value,p=value?(value.attempt_id?reviewPresentationLookup(wf,[value.attempt_id],row.agent_id):null):reviewRowPresentation(wf,row);
  const actor=interval?{role:row.role,purpose:interval.purpose,purpose_verified:interval.purpose_verified===true}:row;
  return reviewPresentationDetail(p,ko,actor);
}
function reviewPresentationDetail(p,ko,actor=null){
  if(actor){
    const reviewPurpose=actor.purpose_verified===true&&actor.purpose==='review'||!Object.hasOwn(actor,'purpose_verified')&&p?.purpose_verified===true&&p.purpose==='review';
    if((actor.role||p?.stored_role)!=='reviewer'&&!reviewPurpose)return '';
  }
  if(!actor&&p&&p.purpose_verified!==true&&p.stored_role!=='reviewer'&&!p.chain_id)return workflowSessionDisplayDetail({session_display:p},ko);
  if(!p)return '<p class="review-presentation-note">'+esc(workflowText(ko,'검수 목적·연결·차수·컨텍스트 근거 미확인','Review purpose, linkage, round and context evidence unknown'))+'</p>';
  const context=p.context_status,contextText=typeof context==='string'?context:context?.status;
  const collectionText=p.context_support==='unsupported'?workflowText(ko,'이 역할에서는 지원하지 않음','Unsupported for this role'):p.context_support==='not_collected'?workflowText(ko,'미수집','Not collected'):null;
  return '<div class="review-presentation-detail"><p>'+esc(reviewPresentationSummary(p,ko))+'</p><dl><div><dt>'+esc(workflowText(ko,'검수 필요도','Review necessity'))+'</dt><dd>'+esc(reviewNecessityLabel(p.necessity,ko))+'</dd></div><div><dt>'+esc(workflowText(ko,'세션 세대','Session generation'))+'</dt><dd>'+esc(reviewGenerationLabel(p,ko))+'</dd></div><div><dt>'+esc(workflowText(ko,'컨텍스트 관측','Context observation'))+'</dt><dd>'+esc(collectionText||({unknown:workflowText(ko,'미확인','Unknown'),measured:workflowText(ko,'실측됨','Measured'),unmeasured:workflowText(ko,'미측정','Unmeasured')})[contextText]||contextText||workflowText(ko,'미확인','Unknown'))+'</dd></div><div><dt>'+esc(workflowText(ko,'공식 이름','Official name'))+'</dt><dd>'+esc(p.name_verified===true?p.official_name:workflowText(ko,'미확인','Unknown'))+'</dd></div></dl><details><summary>'+esc(workflowText(ko,'신원·연결·원본 근거','Identity, linkage and original evidence'))+'</summary><pre>'+esc(JSON.stringify(p,null,2))+'</pre></details></div>';
}
function workflowReviewProgress(wf,ko){
  const p=wf.review_progress;
  if(!p)return '';
  const count=Number.isInteger(p.completed_count)?p.completed_count:null;
  const actual=count===null?workflowText(ko,'검수 횟수 미확인','Review count unverified'):workflowText(ko,'확인된 완료 검수 '+count+'회',count+' verified completed review'+(count===1?'':'s'));
  const revision=p.implementation;
  const last=p.latest_reviewed;
  const currentReview=p.current_revision_review;
  const reviewState=currentReview?workflowText(ko,'최신 수정본 검수 실행 관측','Review execution observed for the latest revision')+' · '+workflowMarkerTime(currentReview.at,ko)+' · '+workflowText(ko,'연결된 실행 근거','Linked execution evidence'):workflowOutcome(p.current_revision_review_state,ko)||workflowText(ko,'최신 수정본 검수 미확인','Review of the latest revision unverified');
  const db=p.db_verification;
  const dbLabels={reported_started:['DB 검증 시작 보고됨','DB verification start reported'],reported_passed:['DB 검증 통과 보고됨','DB verification passed as reported'],reported_failed:['DB 검증 실패 보고됨','DB verification failed as reported'],reported_cancelled:['DB 검증 취소 보고됨','DB verification cancellation reported']};
  const dbState=dbLabels[db?.status]?.[ko?0:1]||workflowText(ko,'DB 검증 미확인','DB verification unverified');
  const revisionText=revision?revision.commit+' · '+workflowMarkerTime(revision.at,ko)+' · '+workflowText(ko,'연결된 구현 작업공간의 Git 커밋','Git commit in linked implementation worktree'):workflowText(ko,'미확인','Unverified');
  const lastReviewed=last?last.commit+' · '+workflowOutcome(last.verdict,ko):workflowText(ko,'미확인','Unverified');
  const reviews=(p.reviews||[]).map(r=>'<li><strong>'+esc(workflowOutcome(r.verdict,ko))+'</strong> <code>'+esc(r.commit)+'</code> · '+esc(Number.isFinite(r.duration_ms)?activityDisplayDuration(r.duration_ms,ko):workflowText(ko,'소요 시간 미측정','Duration unmeasured'))+
    '<div><small>'+esc(workflowText(ko,'연결 기록','Report link')+' '+workflowMarkerTime(r.linked_at,ko)+' · '+r.decision_id)+'</small></div>'+
    (r.result_observed_at?'<div><small>'+esc(workflowText(ko,'결과 근거 시각','Result evidence time')+' '+workflowMarkerTime(r.result_observed_at,ko)+' · '+(r.result_time_source==='native_terminal'?workflowText(ko,'검증된 실행 종료','Verified execution end'):workflowText(ko,'해시가 연결된 Controller 기록','Controller record with report hash')))+'</small></div>':'')+
    '<div><small>'+esc(workflowText(ko,'확인 시각','Evidence checked')+' '+workflowMarkerTime(r.verified_at,ko))+'</small></div>'+
    (r.attempt_id&&r.native_id?'<details><summary>'+esc(workflowText(ko,'검수 출처','Review source'))+'</summary><ul><li>'+esc(r.evidence_source==='native_review_declaration'?workflowText(ko,'공식 native 최종 선언','Official native final declaration'):workflowText(ko,'연결된 독립 검수 보고서','Linked independent review report'))+'</li><li>'+esc(workflowText(ko,'실행 ID ','Attempt ID ')+r.attempt_id)+'</li><li>'+esc(workflowText(ko,'Native 세션 ','Native session ')+r.native_id)+'</li><li>'+esc('SHA-256 '+(r.report_sha256||''))+'</li></ul></details>':'')+'</li>').join('');
  return '<section class="workflow-review-summary" aria-label="'+esc(workflowText(ko,'검수와 수정본 근거','Review and revision evidence'))+'"><p><strong>'+esc(actual)+'</strong></p>'+
    (p.unverified_count>0?'<p>'+esc(workflowText(ko,'연결된 검수 '+p.linked_count+'회 중 '+p.unverified_count+'회는 판정 근거 미확인',p.unverified_count+' of '+p.linked_count+' linked review attempts have unverified outcomes'))+'</p>':'')+
    (p.refresh_incomplete?'<p>'+esc(workflowText(ko,'일부 새 근거를 확인하지 못했습니다. 확인된 기록을 표시합니다.','Some evidence could not be refreshed. Verified records are shown.'))+'</p>':'')+
    '<p>'+esc(workflowText(ko,'최신 수정본','Latest revision')+' · '+revisionText)+'</p>'+
    '<p>'+esc(workflowText(ko,'마지막 검수 대상','Latest reviewed revision')+' · '+lastReviewed)+'</p>'+
    (reviews?'<p>'+esc(workflowText(ko,'독립 검수의 보고된 판정입니다. Controller 완료 및 인계 상태는 별도 기록에서 확인할 수 있습니다.','Independent review outcomes. Controller completion and handoff status are recorded separately.'))+'</p>':'')+
    '<p>'+esc(reviewState)+'</p><p>'+esc(dbState+(db?' · '+workflowMarkerTime(db.at,ko)+' · '+workflowText(ko,'Worker 활동 보고','Worker Activity report'):''))+'</p>'+
    (reviews?'<ol>'+reviews+'</ol>':'')+'</section>';
}
function workflowReviewSummary(wf,ko){
  const progress=workflowReviewProgress(wf,ko);
  const map=reviewPresentationMap(wf),task=map?.task;
  const participant=(wf.current?.independent_reviews||[]).map(v=>'<li>'+esc((v.role==='worker'?workflowText(ko,'Worker ','Worker '):workflowText(ko,'검수자 ','Reviewer '))+v.native_id+' '+reviewStateLabel(v.state,ko))+'</li>').join('');
  const knownRequirement=task?.necessity&&task.necessity!=='unknown';
  if(wf.review_progress?.status==='observed'){
    return progress+(knownRequirement?'<div class="workflow-review-summary"><p>'+esc(workflowText(ko,'과제 검수 필요도 ','Task review requirement ')+reviewNecessityLabel(task.necessity,ko))+'</p>'+(task?.reason?'<p>'+esc(reviewReasonLabel(task.reason,ko))+'</p>':'')+'</div>':'');
  }
  if(!knownRequirement&&!(wf.rows||[]).some(row=>row.role==='reviewer')&&!Object.values(map?.by_attempt||{}).some(p=>p.purpose_verified===true&&p.purpose==='review'))return progress;
  return progress+'<div class="workflow-review-summary">'+(participant?'<ul>'+participant+'</ul>':'')+'<p>'+esc(workflowText(ko,'과제 검수 필요도 ','Task review requirement ')+reviewNecessityLabel(task?.necessity,ko)+' · '+reviewStateLabel(task?.actual_state,ko))+'</p>'+(task?.reason?'<p>'+esc(reviewReasonLabel(task.reason,ko))+'</p>':'')+'<p class="review-presentation-note">'+esc(workflowText(ko,'구현·독립 검수·Controller 최종 수용은 별도 단계입니다. 검수 목적 표시는 저장된 역할이나 승인 권한을 바꾸지 않습니다.','Implementation, independent review, and final Controller acceptance are separate. Review purpose does not change stored role or acceptance authority.'))+'</p></div>';
}

function workflowAgentLabel(agent,ko){return workflowText(ko,'이름 미확인','Name unverified');}
function workflowActorLabel(row,ko,presentation=null,compact=false){
  const role=activityDisplayRole(row.role,ko),storedName=row.display_name_source==='bound_runtime_agent_path'?row.display_name:row.session_display?.actor_name_source==='bound_runtime_agent_path'?row.session_display.actor_name:null;
  const actorName=presentation?.actor_name_source==='bound_runtime_agent_path'&&typeof presentation.actor_name==='string'&&presentation.actor_name.trim()?presentation.actor_name:null;
  const name=storedName||actorName;
  const label=name&&name.toLowerCase().replace(/[-_ ]/g,'')!==role.toLowerCase().replace(/[-_ ]/g,'')?role+' · '+name:role;
  const isReview=row.role==='reviewer'||presentation?.purpose_verified===true&&presentation.purpose==='review';
  const session=presentation||row.session_display,knownGeneration=session?.name_verified===true&&session.generation_evidence!=='verified_continuity_only'&&Number.isInteger(session.session_generation)&&session.session_generation>0?'G'+session.session_generation:'';
  const roleLabel=isReview?label+' · '+(presentation?.linkage_verified===true?workflowText(ko,'독립 검수','Independent review')+' · ':'')+reviewGenerationLabel(presentation,ko):label+(knownGeneration?' · '+knownGeneration:'');
  const identity=row.session_identity;
  if(!identity)return roleLabel;
  if(identity.status!=='verified'||!identity.native_id||!identity.provider){
    if(compact)return roleLabel;
    return roleLabel+' · '+(workflowMissingActorAttribution(row)?workflowText(ko,'보고자 실행 미기록','Reporter execution unrecorded'):workflowText(ko,'세션 연결 미확인','Session link unverified'));
  }
  const native=identity.native_id,short=native.length>18?native.slice(0,8)+'…'+native.slice(-6):native;
  return roleLabel+' · '+short;
}
function workflowPhaseLabel(value,ko){
  if(['requirements','research','targeted_test','full_regression','build_check','handoff','recovery','other'].includes(value))return activityDisplayType(value,ko);
  const labels={reported_wait:['보고된 대기','Reported wait'],review_recovery:['검수 근거 확인 필요','Review evidence needs verification'],independent_review:['독립 검수','Independent review'],queued:['배정 대기','Queued'],dispatch_wait:['착수 확인 대기','Awaiting start'],implementation:['구현 중','Implementing'],execution_ended:['실행 종료 · 검토 대기','Execution ended · awaiting review'],rework:['수정 중','Correcting'],rework_requested:['수정 요청됨','Changes requested'],controller_review:['Controller 검토','Controller review'],finalizing:['완료 처리 중','Finalizing'],completed:['완료','Completed'],external_ci_wait:['외부 검증 대기','External verification'],user_decision_wait:['사용자 판단 대기','User decision'],wait_unclassified:['대기 사유 미확인','Wait reason unverified'],recovery:['실행 근거 확인 필요','Execution needs verification'],unknown:['처리 단계 미확인','Phase unverified']};
  return labels[value]?.[ko?0:1]||labels.unknown[ko?0:1];
}
function workflowActionLabel(value,ko){
  const labels={continue_actual_phase:['보고된 단계 진행','Continue reported phase'],resume_reported_operation:['대기 조건 확인 후 재개','Resume after wait condition'],verify_review_evidence:['검수 신원·소스 근거 확인','Verify review identity and source evidence'],await_independent_review:['독립 검수 보고 대기','Await independent review report'],assign_worker:['Worker 배정','Assign Worker'],confirm_worker_start:['실제 착수 확인','Confirm actual start'],implement_and_verify:['구현·검증 진행','Implement and verify'],review_report:['결과와 수용 기준 검토','Review result and criteria'],dispatch_correction:['수정 범위 인계','Hand off corrections'],finalize_backlog_and_external_result:['검증 결과·완료 기록 반영','Finalize verified result'],await_ci_result:['외부 검증 결과 확인','Check verification result'],user_decision:['사용자 판단 확인','Await user decision'],verify_wait_reason:['대기 근거 확인','Verify wait evidence'],verify_execution_evidence:['실행 근거 확인','Verify execution evidence'],none:['추가 실행 없음','No further execution']};
  return labels[value]?.[ko?0:1]||labels.verify_execution_evidence[ko?0:1];
}
function workflowReportedWaitSummary(current,ko){
  const v=current.reported_wait;if(!v||current.phase!=='reported_wait')return '';
  const wait=v.wait||{},owner=wait.next_owner==='/root/controller'?'Controller':wait.next_owner||workflowText(ko,'미확인','Unverified');
  return '<div class="workflow-reported-wait"><p class="workflow-brief">'+esc(v.explanation||wait.actual_reason||workflowText(ko,'대기 설명 미기록','Wait description not recorded'))+'</p><p class="workflow-next">'+esc(workflowText(ko,'다음 담당: ','Next owner: ')+owner)+' · '+esc(wait.resume_condition||'')+'</p><details class="workflow-disclosure"><summary>'+esc(workflowText(ko,'현재 대기 근거','Current wait evidence'))+'</summary><p>'+esc(workflowText(ko,'명시적으로 보고되고 ACK된 현재 대기입니다. 유휴시간이나 측정된 Activity를 뜻하지 않습니다.','A current reported wait with collection ACK; this does not establish idle time or measured Activity.'))+'</p><pre>'+esc(JSON.stringify(v,null,2))+'</pre></details></div>';
}
function workflowMeasurementLabel(status,ko){return ({not_recorded:['활동 미측정','Activity unmeasured'],partial:['부분 관측','Partially observed'],observed:['관측됨','Observed'],conflict:['근거 충돌','Conflicting evidence']})[status]?.[ko?0:1]||workflowText(ko,'측정 상태 미확인','Measurement unverified');}
function workflowRoleClass(role){return ['worker','reviewer','controller','registrar','sub_controller','wait'].includes(role)?role:'unknown';}
function workflowMetric(metric,ko){return metric&&Number.isFinite(metric.duration_ms)?activityDisplayDuration(metric.duration_ms,ko):workflowText(ko,'미측정','Unmeasured');}
function workflowTerminalLabel(interval,ko){
  const source=interval.runtime_terminal?.source||interval.end_evidence_source,at=interval.runtime_terminal?.source_at||interval.runtime_terminal?.observed_at||interval.end;
  const known=typeof source==='string'&&source.trim()&&source!=='unknown'&&Number.isFinite(Date.parse(at||''))&&(interval.end_evidence==='native_terminal'||typeof interval.runtime_terminal?.source==='string'&&Number.isFinite(Date.parse(interval.runtime_terminal?.observed_at||'')));
  return known?workflowText(ko,'실행 종료 관측','Execution end observed')+' ('+source+')':workflowText(ko,'실행 종료 근거 미확인','Execution end evidence unknown');
}
const WORKFLOW_PHASE_STATUS={
  current_open_phase:['단계 진행 중','Phase in progress'],
  observed_phase_switch:['단계 전환 보고됨','Phase switch reported'],
  reported_phase_end:['단계 종료 보고됨','Phase end reported'],
  missing_terminal_report:['실행 종료 · 단계 종료 보고 누락','Execution ended · phase-end report missing'],
  phase_end_unverified:['마지막 보고 단계 · 현재 상태 미확인','Last reported phase · current status unverified']
};
function workflowPhaseStatus(status,ko){return WORKFLOW_PHASE_STATUS[status]?.[ko?0:1]||'';}
function workflowRowMeasurementReasons(row,ko){
  const reasons={
    phase_participation_only:['단계 참여만 보고됨','Phase participation reported'],
    operation_unattributed:['과제별 작업 시간 귀속 미확인','Task-specific work time attribution unverified'],
    operation_ack_unverified:['작업 경계 확인 응답 누락','Operation-boundary ACK unverified'],
    execution_report_only:['실행 보고만 있음','Only execution reports available'],
    review_report_only:['검토 결과 미측정','Review duration unmeasured'],
    native_observation_only:['실행 경계만 관측됨','Only execution bounds observed'],
    execution_unlinked:['보고자 실행 연결 미확인','Reporter execution link unverified'],
    session_unlinked:['세션 연결 미확인','Session link unverified'],
    shared_batch_operation:['여러 과제에 걸친 등록 작업','Registration work shared across tasks'],
    collection_failed:['수집 실패','Collection failed'],
    partially_measured:['일부 구간 미측정','Some intervals unmeasured'],
    facts_only:['사건 시각만 관측됨','Only fact timestamps observed']
  };
  return (row.activity_measurement?.reasons||[]).map(reason=>workflowPhaseStatus(reason,ko)||reasons[reason]?.[ko?0:1]).filter(Boolean);
}
function workflowIntervalType(interval,ko,displayedType){
  const typeLabel=displayedType||(interval.purpose_verified===true&&interval.purpose==='review'?workflowText(ko,'독립 검수','Independent review'):activityDisplayType(interval.type,ko));
  const phase=workflowPhaseStatus(interval.phase_status,ko);
  if(phase)return [interval.kind.startsWith('operation_')?workflowText(ko,'작업 보고','Operation report'):typeLabel,phase].join(' · ');
  if(interval.kind==='operation_unreported')return workflowText(ko,'operation 종료 보고 누락 · native 종료 관측 · Activity 미측정','Operation END missing · native end observed · Activity unmeasured');
  if(interval.kind==='operation_execution')return workflowText(ko,'공유 operation · Activity 미측정','Shared operation · Activity unmeasured');
  if(interval.kind==='execution_report')return interval.end?(interval.end_evidence==='native_terminal'?workflowTerminalLabel(interval,ko)+' · '+workflowText(ko,'활동 미측정','activity unmeasured'):workflowText(ko,'실행 보고 · 활동 미측정','Execution reported · activity unmeasured')):workflowText(ko,'시작만 관측 · 종료 미확인','Start observed · end unverified');
  if(interval.kind==='activity_unreported')return typeLabel+' · '+workflowTerminalLabel(interval,ko)+' · '+workflowText(ko,'단계 종료 보고 누락 · 활동 미측정','phase-end report missing · activity unmeasured');
  if(interval.kind==='handoff_review')return workflowText(ko,'검토 인계 · 활동 미측정','Review claimed · activity unmeasured');
  if(workflowIntervalPresentation(interval).category==='unknown')return workflowText(ko,'알 수 없는 활동 유형','Unknown activity type')+' · '+(interval.type||workflowText(ko,'유형 값 없음','Type not provided'))+(interval.kind==='activity_open'?workflowText(ko,' · 종료 미관측',' · end unobserved'):'');
  return typeLabel+(interval.kind==='activity_open'?workflowText(ko,' · 종료 미관측',' · end unobserved'):'');
}
function workflowOutcome(value,ko){return ({passed:['성공','Passed'],ok:['수용','Accepted'],accepted:['수용','Accepted'],failed:['실패','Failed'],rejected:['반려','Rejected'],needs_changes:['수정 요청','Changes requested'],cancelled:['취소','Cancelled']})[value]?.[ko?0:1]||'';}
function workflowViewWindow(wf,prefs){
  const start=Date.parse(wf.axis?.start||''),end=Date.parse(wf.axis?.end||'');
  if(!Number.isFinite(start)||!Number.isFinite(end)||end<start)return null;
  const boundEnd=Math.max(start+1,end),full=boundEnd-start;
  let view=prefs.window;
  if(prefs.windowMode==='fit'||!view||!Number.isFinite(view.start)||!Number.isFinite(view.end)){view={start,end:boundEnd};prefs.windowMode='fit';}
  const span=Math.max(1,Math.min(full,view.end-view.start));
  const left=Math.max(start,Math.min(boundEnd-span,view.start));
  return prefs.window={start:left,end:left===boundEnd-span?boundEnd:left+span};
}
function workflowSetWindow(wf,prefs,start,end){prefs.windowMode='manual';prefs.window={start,end};const view=workflowViewWindow(wf,prefs);if(view&&view.start===Date.parse(wf.axis.start)&&view.end===Math.max(Date.parse(wf.axis.start)+1,Date.parse(wf.axis.end)))prefs.windowMode='fit';return view;}
function workflowZoomWindow(wf,prefs,factor,anchor,ratio=.5){
  const view=workflowViewWindow(wf,prefs);if(!view)return;
  const span=Math.min(Math.max(1,Date.parse(wf.axis.end)-Date.parse(wf.axis.start)),Math.max(1,(view.end-view.start)*factor));
  const time=Number.isFinite(anchor)?anchor:(view.start+view.end)/2;
  return workflowSetWindow(wf,prefs,time-span*ratio,time+span*(1-ratio));
}
function workflowTimeLabel(time,view,ko){
  const span=view.end-view.start,milliseconds=span<1000,seconds=span<300000||view.start%60000!==0||view.end%60000!==0;
  const options={hour:'2-digit',minute:'2-digit',...(seconds?{second:'2-digit'}:{}),...(milliseconds?{fractionalSecondDigits:3}:{})};
  return new Date(time).toLocaleTimeString(ko?'ko-KR':'en-GB',options);
}
function workflowVisibleRange(view,ko,axis=null){
  const first=new Date(view.start),last=new Date(view.end),crossesDay=first.toDateString()!==last.toDateString();
  const multipleDays=axis&&new Date(axis.start).toDateString()!==new Date(axis.end).toDateString();
  const yearsDiffer=first.getFullYear()!==last.getFullYear()||(axis&&new Date(axis.start).getFullYear()!==new Date(axis.end).getFullYear());
  const date=time=>new Date(time).toLocaleDateString(ko?'ko-KR':'en-GB',{month:'2-digit',day:'2-digit',...(yearsDiffer?{year:'numeric'}:{})});
  return (date(view.start)+' · ')+workflowTimeLabel(view.start,view,ko)+' — '+(crossesDay?date(view.end)+' · ':'')+workflowTimeLabel(view.end,view,ko);
}
function workflowIntervalKey(row,interval){
  const kind=['activity_open','activity_unreported'].includes(interval.kind)||interval.scope==='phase_participation'?'activity':interval.kind;
  return JSON.stringify(interval.source_bounds?[row.id,interval.id,kind,interval.start]:[row.id,interval.id,kind]);
}
// Exact timestamps decide continuity/overlap; CSS geometry uses relative offsets.
// This preserves positive sub-millisecond gaps instead of Date.parse rounding them into joins.
function workflowTimeNS(value){
  const match=String(value||'').match(/^(.*:\d{2})(?:\.(\d{1,9}))?(Z|[+-]\d{2}:\d{2})$/);
  const millis=Date.parse(match?match[1]+match[3]:value||'');
  if(!Number.isFinite(millis))return null;
  return BigInt(Math.trunc(millis))*1000000n+(match?BigInt((match[2]||'').padEnd(9,'0')):0n);
}
function workflowIntervalBounds(interval,axisEnd){
  const from=Date.parse(interval.start||''),point=!interval.end&&(['execution_report','handoff_review'].includes(interval.kind)||interval.phase_status==='phase_end_unverified'),open=!interval.end&&!point;
  return {from,to:interval.end?Date.parse(interval.end):point?from:Date.parse(axisEnd),point,open,fromNS:workflowTimeNS(interval.start),toNS:workflowTimeNS(interval.end|| (point?interval.start:axisEnd))};
}
function workflowSourceEntries(row,axisEnd,includeExecution=false){
  const entries=(Array.isArray(row.intervals)?row.intervals:[]).filter(i=>['activity','activity_open'].includes(i.kind)||includeExecution&&['activity_unreported','execution_report','handoff_review','operation_execution','operation_unreported'].includes(i.kind)).map((interval,index)=>({interval,index,...workflowIntervalBounds(interval,axisEnd)})).filter(e=>e.fromNS!==null&&e.toNS!==null&&e.toNS>=e.fromNS);
  entries.sort((a,b)=>a.fromNS<b.fromNS?-1:a.fromNS>b.fromNS?1:a.index-b.index);
  return entries;
}
function workflowActivityLayout(row,axisEnd,includeExecution=false){
  const entries=workflowSourceEntries(row,axisEnd,includeExecution);
  const ends=[],runs=[],lastByLane=[];
  for(const entry of entries){let lane=0;while(lane<ends.length&&ends[lane]>entry.fromNS)lane++;ends[lane]=entry.toNS;entry.lane=lane;
    const previous=lastByLane[lane];
    if(previous&&previous.entries.at(-1).interval.kind===entry.interval.kind&&previous.entries.at(-1).interval.end&&previous.toNS===entry.fromNS){previous.entries.push(entry);previous.toNS=entry.toNS;previous.to=entry.to;previous.open=entry.open;}
    else{const run={from:entry.from,to:entry.to,fromNS:entry.fromNS,toNS:entry.toNS,lane,open:entry.open,entries:[entry]};runs.push(run);lastByLane[lane]=run;}
  }
  return {entries,runs,lanes:Math.max(1,ends.length)};
}
// Select one visible source per time slice. Original times and measurements
// stay in the DTO, including sources fully covered by a higher-priority bar.
function workflowSinglePaint(entries,gaps,axis){
  const start=workflowTimeNS(axis.start),end=workflowTimeNS(axis.end),starts=[];
  const stride=entries.length+gaps.length;
  const add=(item,priority,order)=>{
    const from=item.fromNS<start?start:item.fromNS,to=item.toNS>end?end:item.toNS;
    if(from>=to)return;
    starts.push({from,to,rank:priority*stride+order,candidate:{...item,priority,order}});
  };
  entries.forEach((entry,index)=>{
    const {interval}=entry;
    // A closed measurement is the strongest evidence. A confirmed wait
    // beats the projected tail of an open phase, which has no reported end.
    const priority=interval.measured?0:interval.kind==='activity_open'?2:interval.kind==='activity_unreported'?3:4;
    add(entry,priority,index);
  });
  gaps.forEach((gap,index)=>add({...gap,fromNS:gap.from,toNS:gap.to},gap.status==='confirmed_wait'?1:5,entries.length+index));
  starts.sort((a,b)=>a.from<b.from?-1:a.from>b.from?1:0);
  const heap=[],slices=[];
  const push=item=>{
    let index=heap.length;
    while(index>0){
      const parent=(index-1)>>1;
      if(heap[parent].rank<=item.rank)break;
      heap[index]=heap[parent];
      index=parent;
    }
    heap[index]=item;
  };
  const pop=()=>{
    const last=heap.pop();
    if(!heap.length)return;
    let index=0,child=1;
    while(child<heap.length){
      if(child+1<heap.length&&heap[child+1].rank<heap[child].rank)child++;
      if(last.rank<=heap[child].rank)break;
      heap[index]=heap[child];
      index=child;
      child=index*2+1;
    }
    heap[index]=last;
  };
  let index=0,fromNS=start;
  while(index<starts.length||heap.length){
    if(!heap.length)fromNS=starts[index].from;
    while(index<starts.length&&starts[index].from===fromNS)push(starts[index++]);
    // A covered source's end cannot change the winner. Discard expired
    // entries only when they reach the top of the priority queue.
    while(heap.length&&heap[0].to<=fromNS)pop();
    if(heap.length){
      const winner=heap[0],nextStart=starts[index]?.from;
      const toNS=nextStart!==undefined&&nextStart<winner.to?nextStart:winner.to;
      const last=slices.at(-1);
      if(last?.candidate===winner.candidate&&last.toNS===fromNS)last.toNS=toNS;
      else slices.push({candidate:winner.candidate,fromNS,toNS});
      fromNS=toNS;
    }
  }
  return slices;
}
function workflowPointGroups(points,left,span,width,hitWidth,right=left+span){
  const groups=[];
  let previous=-Infinity;
  for(const point of points){
    const offset=point.time-left;
    if(point.time<left||point.time>right)continue;
    const x=Math.max(0,Math.min(span,offset))/span*width;
    if(x-previous<hitWidth)groups.at(-1).push(point);
    else groups.push([point]);
    previous=x;
  }
  return groups;
}
function workflowPackFactRail(rail,points,left,span,width,hitWidth,right,ko){
  const groups=workflowPointGroups(points,left,span,width,hitWidth,right);
  const visible=new Set(),clusters=new Map(),ordered=[];
  for(const group of groups){
    const representative=group[Math.floor((group.length-1)/2)],position=Math.max(0,Math.min(100,(representative.time-left)/span*100))+'%';
    if(group.length===1){
      representative.node.style.left=position;
      visible.add(representative.node);ordered.push(representative.node);
      continue;
    }
    const members=group.map(point=>point.node),key=JSON.stringify(['cluster',...members.map(workflowAnchorKey)]);
    const button=rail.workflowClusters?.get(key)||document.createElement('button');
    if(!button.isConnected){
      button.type='button';
      button.className='workflow-fact-point workflow-fact-cluster';
      button.dataset.workflowCluster=key;
      button.innerHTML=workflowPinShape+'<span class="workflow-pin-count" aria-hidden="true">'+members.length+'</span>';
      button.setAttribute('aria-label',workflowClusterLabel(members.length,ko));
      rail.append(button);
    }
    button.workflowPoints=members;
    button.style.left=position;
    clusters.set(key,button);ordered.push(button);
  }
  rail.workflowClusters?.forEach((button,key)=>{if(!clusters.has(key))button.remove();});
  points.forEach(({node})=>{node.hidden=!visible.has(node);node.workflowCluster=null;});
  clusters.forEach(button=>button.workflowPoints.forEach(node=>{node.workflowCluster=button;}));
  const visibleButtons=[...rail.children].filter(button=>!button.hidden);
  if(visibleButtons.some((button,index)=>button!==ordered[index]))ordered.forEach(button=>rail.append(button));
  rail.workflowClusters=clusters;
}
function workflowClusterLabel(count,ko){
  return ko?'사건 '+count+'건':count+' events';
}
const workflowPinShape='<span class="workflow-pin-shape" aria-hidden="true"></span>';
function workflowEdgeState(wf,view){return {left:Boolean(view&&view.start>Date.parse(wf.axis?.start)),right:Boolean(view&&view.end<Date.parse(wf.axis?.end))};}
function workflowPanButton(side,ko,hidden){return '<button type="button" class="workflow-pan-button" data-workflow-pan="'+side+'"'+(hidden?' hidden':'')+' aria-label="'+esc(side==='left'?workflowText(ko,'화면 밖 이전 시간으로 이동','Pan to earlier time outside view'):workflowText(ko,'화면 밖 이후 시간으로 이동','Pan to later time outside view'))+'"><svg width="14" height="14" viewBox="0 0 20 20" aria-hidden="true" focusable="false"><path d="'+(side==='left'?'M12 4 6 10l6 6':'m8 4 6 6-6 6')+'" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg></button>';}
function workflowPlotHTML(wf,prefs,ko,drawWindow=null){
  const view=workflowViewWindow(wf,prefs);if(!view)return '';
  const draw=drawWindow||view;
  const span=view.end-view.start,axis=wf.axis,rows=Array.isArray(wf.rows)?wf.rows:[];
  const selected=prefs.round==='all'?'all':String(prefs.round);
  const verifiedRoles=new Set(rows.filter(row=>row.session_identity?.status==='verified').map(row=>row.role));
  // Historical task lifecycle facts lack the reporting native. Keep them in
  // source details without assigning them a second agent's timeline.
  const visible=rows.filter(row=>workflowChartActor(row,verifiedRoles)&&(selected==='all'||workflowRowRounds(row).some(n=>String(n??'unknown')===selected)));
  const originNS=workflowTimeNS(axis.start),endNS=workflowTimeNS(axis.end),origin=Date.parse(axis.start),relative=ns=>Number(ns-originNS)/1000000,pctNS=ns=>(relative(ns)-(view.start-origin))/span*100;
  const ticks=[0,.25,.5,.75,1].map(p=>'<span data-workflow-tick="'+p+'" style="left:'+p*100+'%;transform:translateX('+(p===0?0:p===1?-100:-50)+'%)">'+esc(workflowTimeLabel(view.start+span*p,view,ko))+'</span>').join('');
  const intersectsDraw=(from,to)=>relative(to)+origin>=draw.start&&relative(from)+origin<=draw.end;
  const drawnPoint=at=>at!==null&&at>=originNS&&relative(at)+origin>=draw.start&&
    (draw.end>=Date.parse(axis.end)?at<=endNS:relative(at)+origin<=draw.end);
  const intervalHTML=(row,interval,fragment,run,point=false)=>{
    const {from,to}=workflowIntervalBounds(interval,axis.end);
    const {fromNS,toNS}=fragment;
    if(point?!drawnPoint(fromNS):!intersectsDraw(fromNS,toNS))return '';
    const typed=workflowIntervalPresentation(interval).typeClass;
    const label=typed&&typed!=='unknown'&&!interval.phase_status?workflowDisplayedType(interval.type,ko,wf,row):workflowIntervalType(interval,ko,typed&&typed!=='unknown'?workflowDisplayedType(interval.type,ko,wf,row):undefined),outcome=workflowOutcome(interval.outcome,ko),key=workflowIntervalKey(row,interval);
    const visibleLabel=interval.measured?workflowText(ko,'활동','Activity'):label;
    const detail=[workflowActorLabel(row,ko),workflowIntervalRoundLabel(interval,row,ko),label,activityEventTime(interval.start,ko)+(interval.end?' — '+activityEventTime(interval.end,ko):interval.phase_status?'':' — '+workflowText(ko,'종료 미관측','End unobserved')),interval.measured?activityDisplayDuration(interval.duration_ms,ko):workflowText(ko,'활동 시간 미측정','Activity unmeasured'),toNS>fromNS?workflowText(ko,'짧은 구간은 최소 3px로 표시 · 원천 시각 유지','Short intervals use a 3px display minimum · source times preserved'):'',outcome].filter(Boolean).join(' · ');
    const full=detail+'\n'+JSON.stringify({role:row.role,agent_id:row.agent_id,display_name:row.display_name,display_name_source:row.display_name_source,interval},null,2)+'\n'+workflowText(ko,'실행: ','Attempt: ')+(interval.attempt_id||'—')+'\n'+workflowText(ko,'배정: ','Assignment: ')+(interval.assignment_id||'—')+'\n'+workflowText(ko,'인계: ','Handoff: ')+(interval.handoff_id||'—')+(interval.evidence?'\n'+interval.evidence:'');
    const kind=['activity','activity_open','activity_unreported','execution_report','handoff_review','operation_execution','operation_unreported'].includes(interval.kind)?interval.kind:'execution_report';
    const height=18,total=run.toNS-run.fromNS,fragmentKey=workflowFragmentKey(key,fromNS);
    return '<button type="button" class="workflow-interval wf-role-'+workflowRoleClass(row.role)+' wf-kind-'+kind+' wf-type-'+workflowTypeClass(interval.type)+(point?' workflow-fact-point wf-execution-point':'')+(prefs.selection?.key===fragmentKey?' is-selected':'')+'" data-workflow-type="'+esc(interval.type||'')+'" data-workflow-state="'+(interval.phase_status|| (kind==='activity_open'?'open':kind==='activity'?'measured':kind==='activity_unreported'?'unreported':'execution'))+'" data-workflow-entry="'+esc(key)+'" data-workflow-fragment="'+esc(fragmentKey)+'"'+(['activity','activity_open'].includes(interval.kind)?' data-workflow-interval="'+esc(key)+'"':' data-workflow-execution="'+esc(key)+'"')+' data-workflow-start="'+from+'" data-workflow-end="'+to+'" data-workflow-source-start="'+esc(interval.start||'')+'" data-workflow-source-end="'+esc(interval.end||'')+'" data-workflow-relative-start="'+relative(fromNS)+'"'+(point?' data-workflow-point-time="'+relative(fromNS)+'"':'')+' data-workflow-relative-end="'+relative(toNS)+'" data-workflow-detail="'+esc(full)+'" data-workflow-summary="'+esc(detail)+'" data-workflow-title="'+esc(label+' · '+(interval.measured?activityDisplayDuration(interval.duration_ms,ko):workflowText(ko,'미측정','Unmeasured')))+'" data-workflow-fingerprint="'+esc(JSON.stringify([row.display_name,row.display_name_source,row.name_evidence,reviewRowPresentation(wf,row),interval]))+'" aria-label="'+esc(detail)+ '"'+(point?' style="left:'+pctNS(fromNS)+'%"':' style="left:'+(total?Number(fromNS-run.fromNS)/Number(total)*100:0)+'%;width:'+(total?Number(toNS-fromNS)/Number(total)*100:100)+'%;height:'+height+'px"')+'><span class="activity-timeline-duration-label">'+esc(visibleLabel)+(interval.measured?' '+esc(activityDisplayDuration(interval.duration_ms,ko)):'')+'</span>'+(point?workflowPinShape:'')+'</button>';
  };
  const hasCorrections=(wf.rounds||[]).some(round=>Number(round.number)>0)||rows.some(row=>workflowRowRounds(row).some(round=>Number(round)>0));
  const rowHTML=visible.slice(0,ACTIVITY_DETAIL_MAX_ROWS).map(row=>{
    const entries=workflowSourceEntries(selected==='all'?row:{...row,intervals:workflowRoundIntervals(row,selected)},axis.end,true),intervals=entries.map(e=>e.interval);
    const facts=Array.isArray(row.role_facts)?row.role_facts:[];
    const outcomes=[...new Set(intervals.map(i=>i.outcome).filter(o=>workflowOutcome(o,ko)))];
    const presentation=reviewRowPresentation(wf,row),reviewRow=row.role==='reviewer'||presentation?.purpose_verified===true&&presentation.purpose==='review';
    const round=reviewRow?[reviewRoundLabel(presentation,ko),reviewStateLabel(presentation?.actual_state,ko).replace(ko?/^검수 /:/^Review /,''),wf.task_id||''].filter(Boolean).join(' · '):
      workflowRowRounds(row).filter(round=>hasCorrections||round!==0).map(round=>workflowRoundLabel(round,ko)).join(' · ');
    const measured=Number.isFinite(row.observed_activity_ms)?workflowText(ko,'활동 누적 ','Activity total ')+activityDisplayDuration(row.observed_activity_ms,ko):'';
    const reasons=workflowRowMeasurementReasons(row,ko);
    const latestPhase=intervals.reduce((latest,i)=>i.phase_status&&(!latest||workflowTimeNS(i.start)>workflowTimeNS(latest.start))?i:latest,null);
    const lastReport=latestPhase?workflowIntervalType(latestPhase,ko)+' · '+workflowMarkerTime(latestPhase.start,ko):'';
    const rowLabel=workflowActorLabel(row,ko,presentation,true),secondary=[round,measured,lastReport,...reasons.filter(reason=>reason!==workflowPhaseStatus(latestPhase?.phase_status,ko))].filter(Boolean).join(' · ');
    const fullLabel=[rowLabel,secondary].filter(Boolean).join(' · '),detailTitle=fullLabel;
    const label='<button type="button" class="workflow-row-label"'+(presentation||row.role==='reviewer'?' data-review-presentation':'')+' data-workflow-row-select="'+esc(row.id)+'" data-workflow-title="'+esc(detailTitle)+'" data-workflow-fingerprint="'+esc(JSON.stringify([row,presentation]))+'" aria-label="'+esc(fullLabel)+'"><i class="workflow-role-swatch wf-role-'+workflowRoleClass(row.role)+'"></i><span>'+esc(rowLabel)+(secondary?'<small>'+esc(secondary)+'</small>':'')+'</span></button>';
    const results=outcomes.length>1?'<span class="workflow-result-badge" data-workflow-row-outcome="mixed" data-workflow-result-count="'+outcomes.length+'" title="'+esc(outcomes.map(o=>workflowOutcome(o,ko)).join(' · '))+'">'+outcomes.length+'</span>':outcomes.map(o=>'<span class="workflow-result-badge" data-workflow-row-outcome="'+esc(o)+'" title="'+esc(workflowOutcome(o,ko))+'">'+esc(workflowOutcome(o,ko))+'</span>').join('');
    const slices=workflowSinglePaint(entries,workflowParticipationGaps(wf,row,selected),axis);
    const groups=[];
    for(const slice of slices){
      const previous=groups.at(-1),item=slice.candidate;
      if(item.interval&&previous?.entries&&previous.toNS===slice.fromNS&&previous.entries.at(-1).candidate.interval.kind===item.interval.kind){
        previous.entries.push(slice);
        previous.toNS=slice.toNS;
      }else groups.push({fromNS:slice.fromNS,toNS:slice.toNS,entries:item.interval?[slice]:null,slice});
    }
    const gapMarkers=workflowMarkers(wf,row).filter(marker=>marker.kind==='gap');
    const runs=groups.map((run,index)=>{
      if(!intersectsDraw(run.fromNS,run.toNS))return '';
      const width=Number(run.toNS-run.fromNS)/1000000/span*100,left=pctNS(run.fromNS);
      if(!run.entries){
        const {status,index}=run.slice.candidate,marker=gapMarkers[index];
        return '<button type="button" class="workflow-gap-paint workflow-state-'+status+'" data-workflow-gap="'+esc(marker.value.status||'unmeasured')+'" data-workflow-fragment="'+esc(workflowFragmentKey(marker.key,run.fromNS))+'" data-workflow-source-start="'+esc(marker.value.start||'')+'" data-workflow-source-end="'+esc(marker.value.end||'')+'" data-workflow-choice-title="'+esc(workflowMarkerLabel(marker,ko))+'" data-workflow-visual-start="'+run.fromNS+'" data-workflow-visual-end="'+run.toNS+'"'+workflowMarkerAttrs(marker,ko)+' style="left:'+left+'%;width:'+width+'%;height:18px"></button>';
      }
      const members=run.entries.map(({candidate})=>workflowIntervalKey(row,candidate.interval));
      // A very short isolated interval can grow into available empty space,
      // but its paint never crosses the next surviving interval or gap.
      const limit=groups[index+1]?.fromNS??workflowTimeNS(axis.end);
      const space=Number(limit-run.fromNS)/1000000/span*100;
      const minWidth=run.entries.length===1?';min-width:min(3px,'+Math.max(0,space)+'%)':'';
      const total=Number(run.toNS-run.fromNS);
      const paints=run.entries.map(({candidate,fromNS,toNS})=>{
        const {interval,open}=candidate;
        const treatment=interval.measured?'':open&&interval.kind==='activity_open'?' workflow-open-paint':' workflow-execution-paint';
        return '<span class="workflow-type-paint wf-type-'+workflowTypeClass(interval.type)+treatment+'" style="left:'+Number(fromNS-run.fromNS)/total*100+'%;width:'+Number(toNS-fromNS)/total*100+'%"></span>';
      }).join('');
      const dividers=run.entries.slice(1).map(slice=>'<span class="workflow-divider" style="left:'+Number(slice.fromNS-run.fromNS)/total*100+'%"></span>').join('');
      return '<div class="workflow-run wf-role-'+workflowRoleClass(row.role)+'" data-workflow-run data-workflow-members="'+esc(JSON.stringify(members))+'" data-workflow-from-ns="'+run.fromNS+'" data-workflow-to-ns="'+run.toNS+'" style="left:'+left+'%;width:'+width+'%'+minWidth+';--workflow-run-height:18px"><div class="workflow-run-surface'+(run.entries.at(-1).candidate.open?' is-open':'')+'" aria-hidden="true">'+paints+dividers+'</div>'+run.entries.map(slice=>intervalHTML(row,slice.candidate.interval,slice,run)).join('')+'</div>';
    }).join('');
    const points=workflowDistinctFacts(workflowMarkers(wf,row).filter(m=>workflowRoundMatches(m.value,row,selected))).map(marker=>{
      const at=workflowTimeNS(marker.value.at);
      if(!drawnPoint(at))return '';
      return '<button type="button" class="workflow-fact-point" data-workflow-fact="'+esc(marker.value.id||'')+'"'+workflowMarkerAttrs(marker,ko)+' data-workflow-event-key="'+esc(JSON.stringify(['fact',row.id,workflowFactIdentity(marker.value)]))+'" data-workflow-point-time="'+relative(at)+'" data-workflow-source-start="'+esc(marker.value.at)+'" data-workflow-choice-title="'+esc(workflowMarkerLabel(marker,ko))+'" style="left:'+pctNS(at)+'%">'+workflowPinShape+'</button>';
    }).join('');
    const instants=entries.filter(entry=>entry.fromNS===entry.toNS).map(entry=>intervalHTML(row,entry.interval,entry,entry,true)).join('');
    const factRail=points||instants?'<div class="workflow-fact-rail">'+points+instants+'</div>':'';
    return '<div class="workflow-agent-row" '+(intervals.some(i=>['activity','activity_open'].includes(i.kind))||facts.length||(row.gaps||[]).length?'data-workflow-row':'data-workflow-execution-row')+'="'+esc(row.id)+'"><div class="workflow-agent-label">'+label+results+'</div><div class="workflow-agent-plot"><div class="workflow-agent-clip"><div class="workflow-agent-track">'+runs+'</div></div>'+factRail+'</div></div>';
  }).join('');
  return '<div class="workflow-ruler-row"><span>'+esc(workflowText(ko,'역할 · 회차','Role · round'))+'</span><div class="activity-time-ruler workflow-axis-track">'+ticks+'</div></div>'+rowHTML+(!rowHTML?'<p class="workflow-empty">'+esc(workflowText(ko,'실제 활동 구간 미측정 · 실행 보고는 근거에서 확인할 수 있습니다.','Actual activity unmeasured · execution reports are available in sources.'))+'</p>':'');
}
// Read only the selected DTO. Never recover a missing comment from adjacent
// events, actor labels, current state or unmeasured observations.
function workflowExplanationOrigin(value,ko){
  if(value?.explanation_origin==='written')return workflowText(ko,'작성된 설명','Written explanation');
  if(value?.explanation_origin==='type_default')return workflowText(ko,'유형 기본 설명','Type default explanation');
  return typeof value?.explanation==='string'&&value.explanation.trim()?workflowText(ko,'설명 출처 미확인','Explanation origin unknown'):workflowText(ko,'작업 설명 미기록','Work description not recorded');
}
function workflowChartActor(row,verifiedRoles){
  return !(row.session_identity?.status==='unverified'&&verifiedRoles.has(row.role)&&row.agent_id?.startsWith('/')&&!(row.intervals||[]).length&&
    (row.role_facts||[]).length>0&&(row.role_facts||[]).every(f=>['lifecycle_ledger','controller','controller_report','registrar_report'].includes(f.source)));
}
function workflowMissingActorAttribution(row){return row?.session_identity?.status==='unverified'&&!(row.intervals||[]).length&&(row.role_facts||[]).length>0&&(row.role_facts||[]).every(f=>!f.attempt_id);}
function workflowRecordTime(start,end,ko){
  const time=value=>value&&!String(value).startsWith('0001-01-01T00:00:00')&&workflowTimeNS(value)!==null?'<time datetime="'+esc(value)+'">'+esc(value)+'</time>':
    '<small>'+esc(workflowText(ko,'시각 미확인','Time unverified'))+'</small>';
  return time(start)+(end?time(end):'');
}
function workflowRowSummary(row,ko,selected='all',wf=null){
  const markers=workflowMarkers(wf,row),facts=workflowDistinctFacts(markers),gaps=markers.filter(marker=>marker.kind==='gap');
  const intervals=workflowRoundIntervals(row,selected);
  const records=[
    ...facts.map(marker=>({key:marker.key,value:marker.value,at:marker.value.at,label:workflowMarkerLabel(marker,ko),kind:'fact'})),
    ...intervals.map(interval=>({key:workflowIntervalKey(row,interval),value:interval,at:interval.start,end:interval.end,label:workflowIntervalType(interval,ko),kind:'interval'})),
    ...gaps.map(marker=>({key:marker.key,value:marker.value,at:marker.value.start,end:marker.value.end,label:workflowMarkerLabel(marker,ko),kind:'gap'}))
  ].map(record=>({...record,time:workflowTimeNS(record.at)})).sort((a,b)=>a.time===b.time?0:b.time===null||a.time!==null&&a.time<b.time?-1:1);
  const items=records.map(({key,value,at,end,label,kind})=>{
    const interval=kind==='interval';
    const duration=value.measured&&Number.isFinite(value.duration_ms)?activityDisplayDuration(value.duration_ms,ko):'';
    const marker=interval?null:{kind,value};
    const brief=interval?workflowBrief(value,value.kind,ko).text:value.reason||workflowMarkerNote(marker,ko);
    return '<li><details data-workflow-record="'+esc(key)+'" data-workflow-record-kind="'+kind+'"'+(interval?' data-workflow-evidence-interval="'+esc(value.id)+'"':'')+'><summary><strong>'+esc(label)+'</strong>'+
      (duration?'<small>'+esc(duration)+'</small>':'')+workflowRecordTime(at,end,ko)+'</summary>'+
      (interval?'<small>'+esc(workflowExplanationOrigin(value,ko)+' · '+workflowIntervalRoundLabel(value,row,ko))+'</small>':'')+(interval&&workflowIntervalRoundEvidence(value,ko)?'<p>'+esc(workflowIntervalRoundEvidence(value,ko))+'</p>':'')+'<p>'+esc(brief)+'</p><pre>'+esc(JSON.stringify(value,null,2))+'</pre></details></li>';
  }).join('');
  const totals=[facts.length+' '+workflowText(ko,'관측 사건','observed facts'),intervals.length+' '+workflowText(ko,'활동·실행 구간','activity and execution intervals'),
    gaps.length+' '+workflowText(ko,'참여 전후·미측정 구간','participation and unmeasured bounds')];
  const hasMeasurement=Number.isFinite(row.observed_activity_ms);
  const partial=hasMeasurement&&(row.activity_measurement?.status==='partial'||intervals.some(i=>['activity_open','activity_unreported','operation_unreported'].includes(i.kind))||gaps.some(m=>['unmeasured','native_observed','collection_failed'].includes(m.value.status)));
  const measurement=hasMeasurement?workflowText(ko,'측정 활동 ','Measured Activity ')+activityDisplayDuration(row.observed_activity_ms,ko)+(partial?' · '+workflowMeasurementLabel('partial',ko):''):
    workflowMeasurementLabel('not_recorded',ko);
  const attribution=workflowMissingActorAttribution(row)?'<p>'+esc(workflowText(ko,'보고자 attempt/native가 원천에 없어 검증된 세션과 분리된 사건입니다.','This fact is separate from verified sessions because its source has no reporter attempt/native.'))+'</p>':'';
  return '<p class="workflow-brief">'+esc(workflowText(ko,'이 세션의 기록 현황','This session’s recorded scope'))+'</p><p>'+esc(totals.join(' · '))+'</p><p>'+esc([measurement,...workflowRowMeasurementReasons(row,ko)].join(' · '))+'</p>'+attribution+
    (row.participation?'<div class="workflow-role-participation">'+esc(workflowText(ko,'관측 참여 범위','Observed participation bounds'))+workflowRecordTime(row.participation.start,row.participation.end,ko)+'</div>':'')+
    (items?'<ul class="workflow-role-records">'+items+'</ul>':'')+workflowSessionDisplayDetail(row,ko);
}
function workflowBrief(value,kind,ko){
  const activity=['activity','activity_open','activity_unreported','operation_execution','operation_unreported'].includes(kind);
  const explanation=activity&&typeof value?.explanation==='string'?value.explanation:'';
  const recorded=Boolean(explanation.trim()),language=ko?'ko':'en';
  const evidence=typeof value?.evidence==='string'?value.evidence:'';
  const reasons=[value?.reason,...(Array.isArray(value?.evidence)?value.evidence.map(e=>e?.reason):[])].filter(v=>typeof v==='string'&&v.trim());
  const sources=[value?.source,...(Array.isArray(value?.evidence)?value.evidence.map(e=>e?.source):[])].filter(v=>typeof v==='string'&&v.trim());
  // Exact structured codes only. Free prose and authored explanations remain verbatim.
  const knownSources=[...new Set(sources)].filter(v=>Object.hasOwn(OPERATION_EVIDENCE[language],v)).map(v=>operationEvidence(v,language));
  const phase=activity&&WORKFLOW_ACTIVITY_TYPES.includes(value?.type)?activityDisplayType(value.type,ko):'';
  const fallback=[workflowText(ko,'작업 설명 미기록','Work description not recorded'),phase,...knownSources].filter(Boolean).join(' · ');
  const ownReason=kind==='gap'||kind==='fact'||(activity&&value?.type==='other')?reasons.join(' · '):'';
  return {recorded,text:recorded?explanation:ownReason||fallback,evidence:[...new Set([evidence,...reasons].filter(v=>v.trim()))].map(v=>operationEvidence(v,language)).join(' · ')};
}
function workflowFloatingContent(row,interval,marker,ko,presentation=null,selected='all'){
  if(row&&!interval&&!marker)return workflowRowSummary(row,ko,selected);
  const value=interval||marker?.value,brief=workflowBrief(value,interval?.kind||marker?.kind,ko);
  // Visible evidence accepts individual exact dictionary keys only; free prose stays in raw details.
  const evidenceEntries=Array.isArray(value?.evidence)?value.evidence:[],language=ko?'ko':'en';
  const evidenceCodes=[value?.source,value?.reason,typeof value?.evidence==='string'?value.evidence:null,...evidenceEntries.flatMap(e=>[e?.source,e?.reason])];
  const visibleEvidence=[...new Set(evidenceCodes.filter(code=>typeof code==='string'&&Object.hasOwn(OPERATION_EVIDENCE[language],code)))].map(code=>operationEvidence(code,language)).join(' · ');
  const field=(label,value)=>'<div><dt>'+esc(label)+'</dt><dd>'+esc(value)+'</dd></div>';
  const badges=[row?workflowActorLabel(row,ko,presentation):workflowText(ko,'전체 미측정 경계','Unmeasured bounds'),row?(interval?workflowIntervalRoundLabel(interval,row,ko):marker?.kind==='fact'?workflowRoundLabel(Object.hasOwn(marker.value,'round')?marker.value.round:row.round,ko):workflowRowRoundLabel(row,ko)):'',workflowOutcome(interval?.outcome,ko)].filter(Boolean);
  let facts='';
  if(interval)facts=field(workflowText(ko,'시작','Start'),activityEventTime(interval.start,ko))+field(workflowText(ko,'종료','End'),interval.end?activityEventTime(interval.end,ko):workflowPhaseStatus(interval.phase_status,ko)||workflowText(ko,'종료 미관측','End unobserved'));
  if(interval?.measured)facts+=field(workflowText(ko,'측정 시간','Measured duration'),activityDisplayDuration(interval.duration_ms,ko));
  if(interval?.measured&&interval.end_evidence_source==='t3_native_tool'){
    facts+=field(workflowText(ko,'측정 근거','Measurement source'),workflowText(ko,'T3 도구 시작 및 종료','T3 tool start and completion'));
  }
  if(interval){
    if(interval.end_evidence_source&&(!interval.measured||interval.end_evidence_source!=='t3_native_tool')){
      facts+=field(workflowText(ko,'종료 경계 원천','End boundary source'),operationEvidence(interval.end_evidence_source,language));
    }
    const boundaryIDs=[interval.start_event_id,interval.end_event_id].filter(Boolean);
    if(boundaryIDs.length)facts+=field(workflowText(ko,'경계 ID','Boundary IDs'),boundaryIDs.join(' · '));
  }
  const roundEvidence=interval?workflowIntervalRoundEvidence(interval,ko):'';
  if(marker){
    const v=marker.value,unknown=workflowText(ko,'근거 없음','Not provided'),evidence=Array.isArray(v.evidence)?v.evidence:[],sources=[v.source,...evidence.map(e=>e?.source)].filter(Boolean);
    facts=(marker.kind==='fact'?field(workflowText(ko,'시각','Time'),workflowMarkerTime(v.at,ko)):field(workflowText(ko,'시작','Start'),workflowMarkerTime(v.start,ko))+field(workflowText(ko,'끝','End'),workflowMarkerTime(v.end,ko)))+field(workflowText(ko,'종류','Kind'),[v.kind,v.type,v.status].filter(Boolean).join(' ')||unknown)+field(workflowText(ko,'원천','Source'),[...new Set(sources)].map(v=>operationEvidence(v,ko?'ko':'en')).join(' ')||unknown);
  }
  if(interval?.runtime_terminal?.source_at)facts+=field(workflowText(ko,'native 종료 · 원천 시각','Native end · source time'),workflowMarkerTime(interval.runtime_terminal.source_at,ko))+field(workflowText(ko,'native 종료 · 관측 도착','Native end · observation arrival'),workflowMarkerTime(interval.runtime_terminal.observed_at,ko));
  if(marker?.kind==='fact'&&marker.value.kind==='same_native_resumed'){const v=marker.value;facts+=field(workflowText(ko,'이전 native 종료 · 원천 시각','Previous native end · source time'),workflowMarkerTime(v.source_at,ko))+field(workflowText(ko,'이전 실행','Previous attempt'),v.previous_attempt_id||workflowText(ko,'미확인','Unverified'))+field(workflowText(ko,'현재 실행','Current attempt'),v.attempt_id||workflowText(ko,'미확인','Unverified'));}
  let note=marker?workflowMarkerNote(marker,ko):interval&&!interval.end?(interval.phase_status==='current_open_phase'?workflowText(ko,'현재 단계가 보고되었으며 아직 실측 시간은 없습니다.','The current phase is reported and no measured duration is available.'):workflowText(ko,'종료가 확인되지 않았습니다. 현재 실행 중이라는 뜻은 아닙니다.','The end is unverified; this does not prove it is running now.')):'';
  if(workflowMissingActorAttribution(row))note+=(note?' ':'')+workflowText(ko,'이 사건의 보고자 attempt/native가 원천에 없습니다. 검증된 Controller 세션과 합치지 않았습니다.','This fact has no reporter attempt/native in its source. It was not merged with a verified Controller session.');
  if(interval?.scope==='phase_participation'&&interval.end&&interval.kind==='execution_report')note+=(note?' ':'')+workflowText(ko,'보고 사이의 경과는 참여 근거이며 실측 작업 시간에서 제외됩니다.','Elapsed time between reports provides participation evidence and is excluded from measured Activity.');
  else if(interval&&['operation_execution','execution_report','handoff_review'].includes(interval.kind))note+=(note?' ':'')+workflowText(ko,'보고된 실행 범위입니다. 업무에 배정된 활동 시간으로 측정하지 않습니다.','These are reported execution bounds. They do not measure Activity attributed to this task.');
  if(interval&&['operation_unreported','activity_unreported'].includes(interval.kind))note+=(note?' ':'')+workflowText(ko,'단계 종료 보고가 없습니다. 표시된 끝은 관측된 실행 경계이며 STOP 또는 END 보고가 아닙니다.','The phase end was not reported. The displayed end is an execution boundary, and no STOP or END report was received.');
  const previous=row?.session_identity?.attempts?.find(a=>a.attempt_id===interval?.attempt_id)?.previous_claim;
  if(previous)note+=(note?' ':'')+(previous.basis==='validated_append_only_claim_chain_same_verified_native'
    ?workflowText(ko,'같은 세션 표시는 전체 claim 이전 이력 '+previous.chain_transfers+'건과 검증된 native 종료에 근거합니다. 현재 권한이나 측정 시간을 추가하지 않습니다.','This session display uses the complete chain of '+previous.chain_transfers+' claim transfers and verified native ends. It adds no current authority or measured time.')
    :workflowText(ko,'같은 세션 표시는 검증된 직전 claim 이전 근거입니다. 과거 실행의 현재 권한을 복원하지 않으며 이전 이력까지 추정하지 않습니다.','This session display uses verified evidence of the last claim transfer. It restores no old execution authority and infers no earlier history.'));
  if(previous?.project_proof_basis)note+=(note?' ':'')+workflowText(ko,'프로젝트 범위는 현재 읽기 전용 host 검증으로 별도 확인했습니다. 과거 receipt 필드를 수정하지 않았습니다.','Project scope was separately checked through a current read-only host query. Historical receipt fields were not changed.');
  return '<div class="workflow-floating-content"><p class="workflow-brief'+(brief.recorded?'':' is-unrecorded')+'">'+esc(brief.text)+'</p>'+(interval?'<p class="workflow-explanation-origin">'+esc(workflowExplanationOrigin(interval,ko))+'</p>':'')+'<div class="workflow-floating-badges">'+badges.map(b=>'<span>'+esc(b)+'</span>').join('')+'</div>'+(facts?'<dl>'+facts+'</dl>':'')+(roundEvidence?'<p>'+esc(roundEvidence)+'</p>':'')+(note?'<p class="workflow-marker-note">'+esc(note)+'</p>':'')+(visibleEvidence?'<p class="workflow-brief-evidence"><span>'+esc(workflowText(ko,'근거','Evidence'))+'</span> '+esc(visibleEvidence)+'</p>':'')+'<details class="operation-raw-fields"><summary>'+esc(workflowText(ko,'원문 근거','Raw evidence'))+'</summary><pre>'+esc(JSON.stringify({runtime_terminal:interval?.runtime_terminal,previous_claim:previous,explanation:value?.explanation,explanation_origin:value?.explanation_origin,operation_id:value?.operation_id,scope:value?.scope,evidence:value?.evidence,reason:value?.reason,source:value?.source,source_at:value?.source_at,previous_attempt_id:value?.previous_attempt_id,attempt_id:value?.attempt_id,assignment_id:value?.assignment_id},null,2))+'</pre></details>'+workflowSessionDisplayDetail(row,ko)+'</div>';
}
const workflowFloatingViews=new WeakMap();
let workflowActiveFloating=null;
// One nonmodal floating surface per chart. No polling or additional source reads.
function workflowFloatingView(root,viewport,wf,pref,ko){
  const abort=new AbortController(),options={signal:abort.signal},surface=document.createElement('div');
  surface.className='workflow-floating';surface.hidden=true;document.body.append(surface);
  let anchor=null,logicalAnchor=null,pinned=false,keyboard=false,positionFrame=0,disposed=false,returningFocus=false;
  const hasPinnedPoint=()=>pinned&&logicalAnchor?.matches('[data-workflow-point-time],[data-workflow-cluster]');
  const closeButton=label=>'<button type="button" class="workflow-floating-close" aria-label="'+esc(label)+'">×</button>';
  const memberFingerprint=node=>node?.closest('.workflow-run')?.dataset.workflowMembers||null;
  const anchorVisible=node=>{if(node.matches('[data-workflow-point-time],[data-workflow-cluster]'))return !node.hidden||Boolean(node.workflowCluster);if(node.dataset.workflowMarker){if(node.classList.contains('workflow-marker-option'))return !node.closest('details:not([open])')&&Boolean(node.getClientRects().length);const marker=JSON.parse(node.dataset.workflowMarker),value=(marker[2]==='fact'?wf.rows.find(r=>r.id===marker[1])?.role_facts:marker[1]===null?wf.unmeasured_intervals:wf.rows.find(r=>r.id===marker[1])?.gaps)?.[marker[4]],view=workflowViewWindow(wf,pref),start=node.dataset.workflowVisualStart?Number(BigInt(node.dataset.workflowVisualStart)/1000000n):Date.parse(value?.at||value?.start||''),end=node.dataset.workflowVisualEnd?Number(BigInt(node.dataset.workflowVisualEnd)/1000000n):Date.parse(value?.at||value?.end||'');return Number.isFinite(start)&&Number.isFinite(end)&&end>=view.start&&start<=view.end;}if(!node.dataset.workflowEntry)return true;const view=workflowViewWindow(wf,pref),origin=Date.parse(wf.axis.start);return Number(node.dataset.workflowRelativeEnd)>=view.start-origin&&Number(node.dataset.workflowRelativeStart)<=view.end-origin;};
  const anchors=()=>[...root.querySelectorAll(workflowAnchorSelector)];
  const visibleMembers=node=>{
    const members=new Map();
    for(const candidate of (node.closest('.workflow-run')||root).querySelectorAll('[data-workflow-entry]')){
      if(candidate.tabIndex===-1||!anchorVisible(candidate))continue;
      const source=candidate.dataset.workflowEntry;
      members.set(source,members.has(source)?null:candidate);
    }
    return members;
  };
  const visiblePeers=(node,row)=>{
    const members=visibleMembers(node);
    return row?workflowRoundIntervals(row,pref.round).filter(i=>['activity','activity_open'].includes(i.kind)&&members.get(workflowIntervalKey(row,i))):[];
  };
  const readingState=()=>{const active=document.activeElement,details=surface.querySelector('#workflowIntervalEvidence'),included=surface.querySelector('.workflow-included-events'),text=surface.querySelector('#workflowIntervalEvidence pre')?.firstChild,selection=getSelection();return {open:details?.open||false,includedOpen:included?.open||false,scrollTop:surface.scrollTop,records:[...surface.querySelectorAll('[data-workflow-record][open]')].map(d=>d.dataset.workflowRecord),focus:active?.dataset?.workflowEventButton?'event:'+active.dataset.workflowEventButton:active?.parentElement?.dataset?.workflowRecord?'record:'+active.parentElement.dataset.workflowRecord:active===surface?'surface':active===surface.querySelector('#workflowIntervalEvidence>summary')?'summary':active===included?.querySelector('summary')?'included-summary':active?.dataset?.workflowMember?'member:'+active.dataset.workflowMember:active===surface.querySelector('button')?'close':null,selection:text&&selection?.anchorNode===text&&selection.focusNode===text?{anchor:selection.anchorOffset,focus:selection.focusOffset}:null};};

  const place=()=>{
    positionFrame=0;if(disposed||surface.hidden||!anchor)return;
    const r=anchor.getBoundingClientRect(),clip=viewport.getBoundingClientRect();
    if(!anchor.isConnected){close(false);return;}
    const offscreen=r.right<clip.left||r.left>clip.right||r.bottom<0||r.top>innerHeight;
    if(offscreen){
      if(hasPinnedPoint())surface.style.visibility='hidden';
      else close(false);
      return;
    }
    surface.style.visibility='';
    const margin=8,width=Math.min(pinned?360:300,innerWidth-margin*2);surface.style.width=width+'px';
    const topMargin=Math.max(margin,(document.querySelector('.topbar')?.getBoundingClientRect().bottom||0)+margin),belowSpace=innerHeight-margin-r.bottom-10,aboveSpace=r.top-topMargin-10;
    surface.style.maxHeight=Math.max(80,Math.max(belowSpace,aboveSpace))+'px';
    let h=surface.getBoundingClientRect().height;
    const useBelow=h<=belowSpace||belowSpace>=aboveSpace;
    surface.style.maxHeight=Math.max(80,useBelow?belowSpace:aboveSpace)+'px';h=surface.getBoundingClientRect().height;
    const left=Math.max(margin,Math.min(innerWidth-width-margin,(Math.max(r.left,clip.left)+Math.min(r.right,clip.right)-width)/2)),top=Math.max(topMargin,useBelow?r.bottom+10:r.top-h-10);
    surface.style.left=left+'px';surface.style.top=top+'px';
  };
  const queuePlace=()=>{if(!disposed&&!positionFrame)positionFrame=requestAnimationFrame(place);};
  const close=(restore=false,clear=true)=>{
    const previous=anchor;anchor?.classList.remove('is-selected');anchor?.removeAttribute('aria-describedby');anchor?.removeAttribute('aria-expanded');
    root.querySelectorAll('.is-selected:is('+workflowAnchorSelector+')').forEach(node=>{node.classList.remove('is-selected');node.removeAttribute('aria-expanded');});
    anchor=null;logicalAnchor=null;pinned=false;surface.classList.remove('is-pinned');surface.hidden=true;surface.replaceChildren();if(clear)pref.selection=null;
    if(restore&&keyboard&&previous?.isConnected){returningFocus=true;previous.focus({preventScroll:true});returningFocus=false;}
  };
  const showCluster=(node,points,pin,fromKeyboard,reading)=>{
    const title=workflowClusterLabel(points.length,ko);
    surface.id='workflowActivityFloating';
    surface.classList.toggle('is-pinned',pin);
    surface.setAttribute('role',pin?'dialog':'tooltip');
    surface.setAttribute('aria-label',title);
    surface.tabIndex=pin?-1:0;
    if(pin){
      surface.innerHTML='<div class="workflow-floating-head"><strong>'+esc(title)+'</strong>'+closeButton(workflowText(ko,'사건 목록 닫기','Close event list'))+'</div>'+
        '<ul class="workflow-event-list workflow-member-list">'+points.map(point=>{
          const {workflowChoiceTitle,workflowTitle,workflowSourceStart}=point.dataset;
          return '<li><button type="button" class="workflow-member" data-workflow-event-button="'+esc(workflowAnchorKey(point))+'">'+
            esc(workflowChoiceTitle||workflowTitle)+workflowRecordTime(workflowSourceStart,null,ko)+'</button></li>';
        }).join('')+'</ul>';
      surface.querySelectorAll('[data-workflow-event-button]').forEach((button,index)=>button.addEventListener('click',e=>show(points[index],true,e.detail===0),options));
      surface.querySelector('.workflow-floating-close').addEventListener('click',e=>{if(e.detail===0)keyboard=true;close(true);},options);
      anchor.classList.add('is-selected');anchor.setAttribute('aria-expanded','true');
      pref.selection={key:workflowAnchorKey(node),keyboard:fromKeyboard,cluster:points.map(point=>[workflowAnchorKey(point),point.dataset.workflowFingerprint])};
    }else{
      surface.textContent=title;
      node.setAttribute('aria-describedby',surface.id);
    }
    surface.hidden=false;place();
    if(pin&&reading){
      const focus=reading.focus?.startsWith('event:')?[...surface.querySelectorAll('[data-workflow-event-button]')].find(button=>button.dataset.workflowEventButton===reading.focus.slice(6)):
        reading.focus==='close'?surface.querySelector('button'):reading.focus==='surface'?surface:null;
      focus?.focus({preventScroll:true});
      surface.scrollTop=reading.scrollTop;
    }else if(pin&&fromKeyboard)surface.focus({preventScroll:true});
  };
  const show=(node,pin=false,fromKeyboard=false,reading=null,clusterPoints=node?.workflowPoints)=>{
    if(!node||disposed)return;
    if(pin&&pinned&&logicalAnchor===node&&Boolean(clusterPoints)===Boolean(pref.selection?.cluster)){close(fromKeyboard);return;}
    close(false,!pin);logicalAnchor=node;anchor=node.workflowCluster||node;pinned=pin;keyboard=fromKeyboard;
    if(clusterPoints){showCluster(node,clusterPoints,pin,fromKeyboard,reading);return;}
    const markerKey=node.dataset.workflowMarker,marker=markerKey&&[...workflowMarkers(wf),...wf.rows.flatMap(r=>workflowMarkers(wf,r))].find(m=>m.key===markerKey);
    const rowID=node.dataset.workflowRowSelect,entry=rowID||markerKey?null:JSON.parse(node.dataset.workflowEntry),row=marker?.row||wf.rows.find(r=>r.id===(rowID||entry?.[0]));
    const interval=entry&&row&&workflowRoundIntervals(row,pref.round).find(i=>workflowIntervalKey(row,i)===node.dataset.workflowEntry);
    const peers=marker||node.dataset.workflowPointTime!==undefined?[]:visiblePeers(node,row);
    if(!row&&!marker){close(false);return;}
    const title=node.dataset.workflowTitle||node.dataset.workflowSummary||workflowActorLabel(row,ko);
    surface.id='workflowActivityFloating';surface.classList.toggle('is-pinned',pin);surface.setAttribute('role',pin?'dialog':'tooltip');
    surface.setAttribute('aria-label',title);surface.tabIndex=pin?-1:0;
    if(pin){
      const content=rowID?workflowRowSummary(row,ko,pref.round,wf):workflowFloatingContent(row,interval,marker,ko,reviewRowPresentation(wf,row),pref.round);
      surface.innerHTML='<div class="workflow-floating-head"><strong'+(interval?' class="workflow-type-label wf-type-'+workflowTypeClass(interval.type)+'"':'')+'>'+(interval?workflowTypeSwatch(interval.type):'')+esc(title)+'</strong>'+closeButton(workflowText(ko,'구간 상세 닫기','Close interval details'))+'</div>'+content+'<details id="workflowIntervalEvidence"><summary>'+esc(workflowText(ko,'정확한 근거','Exact evidence'))+'</summary><pre>'+esc(JSON.stringify({role:row?.role,agent_id:row?.agent_id,display_name:row?.display_name||null,display_name_source:row?.display_name_source||'unverified',name_evidence:row?.name_evidence,session_display:row?.session_display,session_identity:row?.session_identity,role_facts:interval?undefined:row?.role_facts,round:row?.round,interval:interval||undefined,intervals:interval?undefined:row?.intervals,gaps:interval?undefined:row?.gaps,participation:interval?undefined:row?.participation,observed_activity_ms:interval?undefined:row?.observed_activity_ms},null,2))+'</pre></details>';
      if(row)surface.querySelector('#workflowIntervalEvidence').insertAdjacentHTML('beforebegin',workflowReviewPresentationDetail(wf,row,interval,marker,ko));
      if(marker)surface.querySelector('.workflow-floating-head strong').textContent=workflowMarkerLabel(marker,ko);
      if(marker)surface.querySelector('#workflowIntervalEvidence pre').textContent=JSON.stringify({role:row?.role||null,agent_id:row?.agent_id||null,display_name:row?.display_name||null,round:row?.round??null,[marker.kind]:marker.value},null,2);
      if(peers.length>1){
        const list=document.createElement('details');list.className='workflow-included-events';list.open=reading?.includedOpen??Boolean(interval&&node.getBoundingClientRect().width<7);
        const memberButtons=peers.map(i=>{
          const key=workflowIntervalKey(row,i),selected=key===node.dataset.workflowEntry;
          return '<button type="button" class="workflow-member" data-workflow-member="'+esc(key)+'" aria-pressed="'+selected+'">'+esc(workflowIntervalType(i,ko)+' · '+(i.measured?activityDisplayDuration(i.duration_ms,ko):workflowText(ko,'미측정','Unmeasured')))+'<small>'+esc(activityEventTime(i.start,ko))+'</small></button>';
        }).join('');
        list.innerHTML='<summary>'+esc(workflowText(ko,'포함 이벤트','Included events'))+' ('+peers.length+')</summary><div class="workflow-member-list">'+memberButtons+'</div>';
        surface.insertBefore(list,surface.querySelector('#workflowIntervalEvidence'));
        list.querySelectorAll('[data-workflow-member]').forEach(button=>button.addEventListener('click',e=>{const target=visibleMembers(node).get(button.dataset.workflowMember);if(target)show(target,true,e.detail===0,{open:false,includedOpen:true,scrollTop:surface.scrollTop,focus:'member:'+button.dataset.workflowMember,selection:null});},options));
        list.addEventListener('toggle',queuePlace,options);
      }
      surface.querySelector('.workflow-floating-close').addEventListener('click',e=>{if(e.detail===0)keyboard=true;close(true);},options);
      surface.querySelector('#workflowIntervalEvidence').addEventListener('toggle',queuePlace,options);
      anchor.classList.add('is-selected');anchor.setAttribute('aria-expanded','true');
      pref.selection={key:workflowAnchorKey(node),fingerprint:node.dataset.workflowFingerprint,keyboard:fromKeyboard,membersFingerprint:memberFingerprint(node),visibleMembersFingerprint:JSON.stringify(peers.map(i=>workflowIntervalKey(row,i)))};
    }else{surface.innerHTML='<strong>'+esc(marker?workflowMarkerLabel(marker,ko):title)+'</strong>'+(rowID?'':workflowFloatingContent(row,interval,marker,ko,reviewRowPresentation(wf,row),pref.round));anchor.setAttribute('aria-describedby',surface.id);}
    if(pin&&reading)surface.querySelector('#workflowIntervalEvidence').open=reading.open;
    surface.hidden=false;place();
    if(pin&&reading){
      const focus=reading.focus==='summary'?surface.querySelector('#workflowIntervalEvidence>summary'):reading.focus==='close'?surface.querySelector('button'):reading.focus==='surface'?surface:reading.focus==='included-summary'?surface.querySelector('.workflow-included-events>summary'):reading.focus?.startsWith('member:')?[...surface.querySelectorAll('[data-workflow-member]')].find(b=>b.dataset.workflowMember===reading.focus.slice(7)):null;
      const records=[...surface.querySelectorAll('[data-workflow-record]')];
      records.forEach(details=>{details.open=reading.records?.includes(details.dataset.workflowRecord)||false;});
      const recordFocus=reading.focus?.startsWith('record:')?records.find(details=>details.dataset.workflowRecord===reading.focus.slice(7))?.querySelector('summary'):null;
      (focus||recordFocus)?.focus({preventScroll:true});
      if(reading.selection){const text=surface.querySelector('#workflowIntervalEvidence pre')?.firstChild;if(text){const selection=getSelection(),limit=text.textContent.length;selection.setBaseAndExtent(text,Math.min(limit,reading.selection.anchor),text,Math.min(limit,reading.selection.focus));}}
      surface.scrollTop=reading.scrollTop;
    }else if(pin&&fromKeyboard)surface.focus({preventScroll:true});
  };
  const showTouch=(x,y)=>{
    const hit=document.elementFromPoint(x,y),direct=hit?.closest(workflowAnchorSelector);
    const track=hit?.closest('.workflow-agent-track');
    if(!track||direct?.classList.contains('workflow-fact-point')){show(direct,true);return;}
    // A touch can reach several painted sources even when the browser's
    // hit target is only one button. Use clipped paint bounds on this row.
    const clip=track.parentElement.getBoundingClientRect(),nearby=new Map();
    for(const node of track.querySelectorAll('.workflow-run [data-workflow-entry],.workflow-gap-paint')){
      if(node.tabIndex<0)continue;
      const rect=node.getBoundingClientRect(),left=Math.max(rect.left,clip.left),right=Math.min(rect.right,clip.right);
      if(left>right||y<rect.top-5||y>rect.bottom+5||x<left-12||x>right+12)continue;
      const key=node.dataset.workflowEntry||node.dataset.workflowMarker;
      const distance=Math.max(left-x,x-right,0);
      if(!nearby.has(key)||distance<nearby.get(key).distance||node===direct)nearby.set(key,{node,distance});
    }
    const choices=[...nearby.values()].map(({node})=>node);
    if(choices.length<2){show(choices[0]||direct,true);return;}
    close(false);
    anchor=choices.includes(direct)?direct:choices[0];
    pinned=true;keyboard=true;
    const title=workflowText(ko,'구간 선택','Choose an interval');
    surface.id='workflowActivityFloating';
    surface.classList.add('is-pinned');surface.setAttribute('role','dialog');
    surface.setAttribute('aria-label',title);surface.tabIndex=-1;
    surface.innerHTML='<div class="workflow-floating-head"><strong>'+esc(title)+'</strong>'+closeButton(workflowText(ko,'구간 선택 닫기','Close interval chooser'))+'</div><div class="workflow-member-list workflow-touch-choices"></div>';
    const list=surface.querySelector('.workflow-touch-choices');
    for(const node of choices){
      const {workflowTitle,workflowChoiceTitle,workflowSourceStart,workflowSourceEnd}=node.dataset;
      const button=document.createElement('button');
      button.type='button';button.className='workflow-member';
      button.innerHTML='<strong>'+esc(workflowChoiceTitle||workflowTitle)+'</strong><small>'+esc(workflowText(ko,'시작 ','Start ')+workflowSourceStart)+'</small><small>'+esc(workflowSourceEnd?workflowText(ko,'종료 ','End ')+workflowSourceEnd:workflowText(ko,'종료 미관측','End unobserved'))+'</small>';
      button.addEventListener('click',()=>{close(false);show(node,true,true);},options);
      list.append(button);
    }
    surface.querySelector('.workflow-floating-close').addEventListener('click',()=>close(true),options);
    surface.hidden=false;place();
    if(!surface.hidden)surface.focus({preventScroll:true});
  };
  const reconcile=()=>{
    if(pinned&&!pref.selection){close(true);return;}
    const selection=pref.selection;
    if(!selection){if(anchor&&!anchor.isConnected)close(false);return;}
    const candidates=anchors();
    const closeMissing=()=>{
      const restore=selection.focused||surface.contains(document.activeElement);
      close(false);if(restore)viewport.focus({preventScroll:true});
    };
    if(selection.cluster){
      const sources=new Map(candidates.filter(n=>n.dataset.workflowPointTime!==undefined).map(n=>[workflowAnchorKey(n),n]));
      const points=selection.cluster.map(([key,fingerprint])=>{
        const point=sources.get(key);
        return point?.dataset.workflowFingerprint===fingerprint?point:null;
      });
      const first=points.find(point=>point&&anchorVisible(point));
      if(!first||points.includes(null)){closeMissing();return;}
      const target=first.workflowCluster||first;
      if(!pinned||target!==anchor){
        const reading=pinned?readingState():selection.reading;
        pinned=false;show(target,true,selection.keyboard,reading,points);
      }else queuePlace();
      return;
    }
    const node=candidates.find(n=>workflowAnchorKey(n)===selection.key&&n.dataset.workflowFingerprint===selection.fingerprint&&memberFingerprint(n)===selection.membersFingerprint&&anchorVisible(n));
    if(!node){closeMissing();return;}
    if(!pinned){show(node,true,Boolean(selection.keyboard&&selection.focused),selection.reading);return;}
    const rowID=node.dataset.workflowRowSelect||(node.dataset.workflowMarker?JSON.parse(node.dataset.workflowMarker)[1]:JSON.parse(node.dataset.workflowEntry)[0]);
    const row=wf.rows.find(r=>r.id===rowID);
    const visible=JSON.stringify(node.dataset.workflowMarker||node.dataset.workflowPointTime!==undefined?[]:visiblePeers(node,row).map(i=>workflowIntervalKey(row,i)));
    if(visible!==selection.visibleMembersFingerprint){const reading=readingState();pinned=false;show(node,true,selection.keyboard,reading);}
    else{
      anchor?.classList.remove('is-selected');anchor?.removeAttribute('aria-expanded');
      logicalAnchor=node;anchor=node.workflowCluster||node;
      anchor.classList.add('is-selected');anchor.setAttribute('aria-expanded','true');queuePlace();
    }
  };
  viewport.addEventListener('pointerover',e=>{if(e.pointerType!=='touch'&&!pinned)show(e.target.closest(workflowAnchorSelector));},options);
  viewport.addEventListener('pointerout',e=>{if(!pinned&&anchor&&!anchor.contains(e.relatedTarget))close(false);},options);
  surface.addEventListener('keydown',e=>e.stopPropagation(),options);
  viewport.addEventListener('focusin',e=>{if(!returningFocus&&!pinned)show(e.target.closest(workflowAnchorSelector));},options);
  viewport.addEventListener('focusout',()=>{if(!pinned)close(false);},options);
  document.addEventListener('pointerdown',e=>{
    if(surface.hidden||surface.contains(e.target)||anchor?.contains(e.target))return;
    const viewControl=hasPinnedPoint()&&root.contains(e.target)&&e.target.closest('.workflow-controls,[data-workflow-pan],.workflow-axis-track,.workflow-agent-plot');
    if(!viewControl)close(false);
  },{...options,capture:true});
  document.addEventListener('keydown',e=>{if(e.key==='Escape'&&!surface.hidden){e.preventDefault();e.stopImmediatePropagation();if(pinned)keyboard=true;close(true);}}, {...options,capture:true});
  window.addEventListener('resize',queuePlace,options);document.addEventListener('scroll',queuePlace,{...options,capture:true,passive:true});
  const observer=new MutationObserver(()=>{if(!root.isConnected)dispose();});observer.observe(document.body,{childList:true,subtree:true});
  const dispose=()=>{
    if(disposed)return;disposed=true;
    if(pinned&&pref.selection){
      pref.selection.focused=surface.contains(document.activeElement);
      pref.selection.reading=readingState();
    }
    abort.abort();observer.disconnect();cancelAnimationFrame(positionFrame);surface.remove();
  };
  return {show,showTouch,reconcile,place:queuePlace,dispose};
}
function workflowFitIntervalHitAreas(canvas){
  // Read actual button boxes in paint order. An isolated 3px display minimum
  // can make a button wider than its source time would suggest.
  const tracks=[...canvas.querySelectorAll('.workflow-agent-track')].map(track=>
    [...track.querySelectorAll('.workflow-run [data-workflow-entry],.workflow-gap-paint')]
      .map(button=>({button,rect:button.getBoundingClientRect()})));
  for(const track of tracks){
    track.forEach(({button,rect},index)=>{
      if(!button.dataset.workflowEntry)return;
      const padding=Math.max(0,12-rect.width/2);
      const previous=track[index-1]?.rect,next=track[index+1]?.rect;
      // Leave a pixel between expansions to allow for browser hit-test rounding.
      const left=previous?Math.max(0,Math.min(padding,(rect.left-previous.right-1)/2)):padding;
      const right=next?Math.max(0,Math.min(padding,(next.left-rect.right-1)/2)):padding;
      button.style.setProperty('--workflow-hit-left',-left+'px');
      button.style.setProperty('--workflow-hit-width',rect.width+left+right+'px');
    });
  }
}
function bindWorkflowControls(taskID,project,root){
  const pref=activityDetailPrefs(taskID,project),ko=state.language==='ko',payload=activityDetailCache.get(activityDetailKey(taskID,project)),wf=payload?.workflow;
  if(!wf)return;
  activityDetailResizeObservers.get(root)?.disconnect();
  workflowActiveFloating?.dispose();
  workflowFloatingViews.get(root)?.dispose();
  const viewport=root.querySelector('#workflowTimelineViewport'),canvas=root.querySelector('.workflow-timeline-canvas');
  const floating=viewport?workflowFloatingView(root,viewport,wf,pref,ko):null;if(floating){workflowFloatingViews.set(root,floating);workflowActiveFloating=floating;}
  const textMeasure=document.createElement('canvas').getContext('2d'),textWidths=new Map();
  let labelFont='',tickFont='',plotted=null,intervalNodes=null,tracks=null,rails=null,intervalHitPlotWidth=null;
  const textWidth=(text,font)=>{const key=font+'|'+text;if(!textWidths.has(key)){textMeasure.font=font;textWidths.set(key,textMeasure.measureText(text).width);}return textWidths.get(key);};
  const fitLabels=()=>{
    if(!canvas)return;
    const plot=canvas.querySelector('.workflow-axis-track'),width=plot?.getBoundingClientRect().width||0;
    if(!intervalNodes)intervalNodes=[...canvas.querySelectorAll('.workflow-run [data-workflow-entry]')].map(button=>({button,label:button.querySelector('.activity-timeline-duration-label'),start:Number(button.dataset.workflowRelativeStart),end:Number(button.dataset.workflowRelativeEnd)}));
    const labels=intervalNodes.map(item=>item.label),ticks=[...root.querySelectorAll('.activity-time-ruler span')],view=workflowViewWindow(wf,pref),span=view.end-view.start;
    if(!labelFont&&labels[0])labelFont=getComputedStyle(labels[0]).font;
    if(!tickFont&&ticks[0])tickFont=getComputedStyle(ticks[0]).font;
    // Panning translates the whole track. Refit only after a new plot or width.
    if(width!==intervalHitPlotWidth){workflowFitIntervalHitAreas(canvas);intervalHitPlotWidth=width;}
    intervalNodes.forEach(({button,label,start,end})=>{const left=view.start-Date.parse(wf.axis.start),right=view.end-Date.parse(wf.axis.start),visible=end>=left&&start<=right,pixels=Math.max(0,Math.min(end,right)-Math.max(start,left))/span*width,visibility=parseFloat(button.style.height)>=14&&pixels>=textWidth(label.textContent,labelFont)+14?'visible':'hidden';if(label.style.visibility!==visibility)label.style.visibility=visibility;const tab=visible?0:-1;if(button.tabIndex!==tab)button.tabIndex=tab;if(visible)button.removeAttribute('aria-hidden');else button.setAttribute('aria-hidden','true');});
    canvas.querySelectorAll('.workflow-gap-paint').forEach(node=>{
      const start=Number(BigInt(node.dataset.workflowVisualStart)/1000000n),end=Number(BigInt(node.dataset.workflowVisualEnd)/1000000n);
      const visible=end>=view.start&&start<=view.end;
      node.tabIndex=visible?0:-1;
      if(visible)node.removeAttribute('aria-hidden');else node.setAttribute('aria-hidden','true');
    });
    if(!rails)rails=[...canvas.querySelectorAll('.workflow-fact-rail')].map(rail=>({rail,
      points:[...rail.querySelectorAll('[data-workflow-point-time]')].map(node=>({node,time:Number(node.dataset.workflowPointTime)})).sort((a,b)=>a.time-b.time)
    }));
    const left=view.start-Date.parse(wf.axis.start);
    const hitWidth=parseFloat(getComputedStyle(rails[0]?.rail||canvas).getPropertyValue('--workflow-pin-hit-width'));
    const right=view.end>=Date.parse(wf.axis.end)?Number(workflowTimeNS(wf.axis.end)-workflowTimeNS(wf.axis.start))/1000000:left+span;
    rails.forEach(({rail,points})=>workflowPackFactRail(rail,points,left,span,width,hitWidth,right,ko));
    let last=-Infinity;const ending=ticks.at(-1),endingLeft=width-(ending?textWidth(ending.textContent,tickFont):0);
    ticks.forEach((tick,i)=>{const p=Number(tick.dataset.workflowTick),w=textWidth(tick.textContent,tickFont),left=p*width-(p===0?0:p===1?w:w/2),right=left+w,visible=!i||i===ticks.length-1||(left>=last+8&&right<=endingLeft-8);tick.style.visibility=visible?'visible':'hidden';if(visible)last=right;});
  };
  const updateEdges=()=>{const edges=workflowEdgeState(wf,workflowViewWindow(wf,pref));for(const side of ['left','right']){const button=root.querySelector('[data-workflow-pan="'+side+'"]');if(button&&!edges[side]&&button===document.activeElement)viewport?.focus({preventScroll:true});if(button)button.hidden=!edges[side];const fade=root.querySelector('[data-workflow-fade="'+side+'"]');if(fade)fade.hidden=!edges[side];}};
  root.addEventListener('toggle',e=>{if(e.target.matches?.('[data-workflow-marker-options]')){pref.markerOptions??={};pref.markerOptions[e.target.dataset.workflowMarkerOptions]=e.target.open;}},true);
  const displaySelection=()=>floating?.reconcile();
  const focusKey=()=>canvas.contains(document.activeElement)?workflowAnchorKey(document.activeElement.workflowPoints?.[0]||document.activeElement):null;
  const paint=()=>{
    if(!canvas||!canvas.isConnected)return;
    const focused=focusKey();
    const view=workflowViewWindow(wf,pref),span=view.end-view.start;
    if(!plotted||plotted.span!==span||plotted.round!==pref.round||view.start<plotted.draw.start||view.end>plotted.draw.end){
      const draw={start:Math.max(Date.parse(wf.axis.start),view.start-span),end:Math.min(Date.parse(wf.axis.end),view.end+span)};
      canvas.innerHTML=workflowPlotHTML(wf,pref,ko,draw);plotted={start:view.start,span,draw,round:pref.round};intervalNodes=null;rails=null;intervalHitPlotWidth=null;tracks=[...canvas.querySelectorAll('.workflow-agent-track,.workflow-coverage-track')];
    }else{
      const transform='translateX('+((plotted.start-view.start)/span*100)+'%)';tracks.forEach(track=>track.style.transform=transform);
      canvas.querySelectorAll('[data-workflow-tick]').forEach(tick=>tick.textContent=workflowTimeLabel(view.start+span*Number(tick.dataset.workflowTick),view,ko));
    }
    canvas.dataset.viewStart=String(view.start);canvas.dataset.viewEnd=String(view.end);
    const output=root.querySelector('#workflowVisibleRange');if(output)output.textContent=workflowVisibleRange(view,ko,wf.axis);
    const full=Date.parse(wf.axis.end)-Date.parse(wf.axis.start),isFit=view.end-view.start>=full;
    root.querySelector('#workflowZoomOut').disabled=isFit;root.querySelector('#workflowZoomIn').disabled=view.end-view.start<=1;
    fitLabels();displaySelection();updateEdges();
    workflowRestoreFocus(canvas,focused,viewport);
  };
  const select=(target,keyboard=false)=>floating?.show(target.closest?.(workflowAnchorSelector),true,keyboard);
  let frame=0;const queuePaint=()=>{if(!frame)frame=requestAnimationFrame(()=>{frame=0;paint();});};
  const zoom=(factor,anchor,ratio)=>{workflowZoomWindow(wf,pref,factor,anchor,ratio??.5);paint();};
  const fit=()=>{pref.window=null;workflowViewWindow(wf,pref);paint();};
  root.querySelector('#workflowZoomIn')?.addEventListener('click',()=>zoom(.5));root.querySelector('#workflowZoomOut')?.addEventListener('click',()=>zoom(2));root.querySelector('#workflowFit')?.addEventListener('click',fit);
  root.querySelectorAll('[data-workflow-pan]').forEach(button=>button.addEventListener('click',()=>{const v=workflowViewWindow(wf,pref),delta=(v.end-v.start)*.65*(button.dataset.workflowPan==='left'?-1:1);workflowSetWindow(wf,pref,v.start+delta,v.end+delta);paint();}));
  root.querySelector('#activityDetailRound')?.addEventListener('change',e=>{pref.round=e.target.value;const legend=root.querySelector('.workflow-current-legend');if(legend)legend.innerHTML=workflowCurrentTypeLegend(wf,pref,ko);paint();});
  root.querySelector('#activityDetailRefresh')?.addEventListener('click',()=>void loadTaskActivity(taskID,project));
  root.querySelector('#activityLedgerDetail')?.addEventListener('toggle',e=>{pref.ledger=e.target.open;});
  if(!viewport||!canvas){root.querySelectorAll('#workflowZoomIn,#workflowZoomOut,#workflowFit').forEach(button=>button.disabled=true);return;}
  let drag=null,suppressClick=0,touchGesture=null,touchSuppressWheelUntil=0;
  const touchContacts=new Map();
  const plotRect=()=>canvas.querySelector('.workflow-axis-track').getBoundingClientRect();
  const inPlot=(x,rect)=>x>=rect.left&&x<=rect.right;
  viewport.addEventListener('click',e=>{
    if(e.detail>0&&performance.now()<suppressClick){e.preventDefault();return;}
    suppressClick=0;
    if(e.pointerType==='touch')floating?.showTouch(e.clientX,e.clientY);
    else select(e.target,e.detail===0);
  });
  root.addEventListener('keydown',e=>{
    if(e.target!==viewport&&!e.target.closest?.(workflowAnchorSelector+',[data-workflow-pan]'))return;if(e.ctrlKey||e.metaKey||e.altKey)return;
    if(!['+','=','-','Home','0','ArrowLeft','ArrowRight'].includes(e.key))return;
    e.preventDefault();e.stopPropagation();
    const v=workflowViewWindow(wf,pref),span=v.end-v.start;
    if(e.key==='+'||e.key==='='){e.preventDefault();zoom(.5);}
    else if(e.key==='-'){e.preventDefault();zoom(2);}
    else if(e.key==='Home'||e.key==='0'){e.preventDefault();fit();}
    else if(e.key==='ArrowLeft'||e.key==='ArrowRight'){e.preventDefault();const delta=span*(e.key==='ArrowLeft'?-.2:.2);workflowSetWindow(wf,pref,v.start+delta,v.end+delta);paint();}
  });
  viewport.addEventListener('dblclick',e=>{if(e.ctrlKey||e.metaKey||e.altKey)return;const r=plotRect();if(!inPlot(e.clientX,r))return;if(performance.now()<touchSuppressWheelUntil){e.preventDefault();return;}const v=workflowViewWindow(wf,pref),ratio=(e.clientX-r.left)/r.width;e.preventDefault();zoom(e.shiftKey?2:.5,v.start+(v.end-v.start)*ratio,ratio);});
  viewport.addEventListener('wheel',e=>{
    if(e.metaKey||e.altKey)return;
    const r=plotRect();if(!inPlot(e.clientX,r))return;
    if(e.ctrlKey){
      e.preventDefault();e.stopPropagation();
      if(touchContacts.size>1||performance.now()<touchSuppressWheelUntil)return;
      const v=workflowViewWindow(wf,pref),ratio=(e.clientX-r.left)/r.width,scale=e.deltaMode===1?16:e.deltaMode===2?r.width:1;
      workflowZoomWindow(wf,pref,Math.exp(Math.max(-4,Math.min(4,(e.deltaY||e.deltaX)*scale*.002))),v.start+(v.end-v.start)*ratio,ratio);queuePaint();return;
    }
    const delta=Math.abs(e.deltaX)>Math.abs(e.deltaY)?e.deltaX:e.shiftKey?e.deltaY:0;if(!delta)return;
    const v=workflowViewWindow(wf,pref),scale=e.deltaMode===1?16:e.deltaMode===2?r.width:1,offset=delta*scale/r.width*(v.end-v.start);
    const next=workflowSetWindow(wf,pref,v.start+offset,v.end+offset);if(next.start!==v.start){e.preventDefault();queuePaint();}
  },{passive:false});
  const releaseTouchCapture=id=>{if(viewport.hasPointerCapture(id))viewport.releasePointerCapture(id);};
  const rebaseTouch=()=>{
    const contacts=[...touchContacts.values()],view=workflowViewWindow(wf,pref),rect=plotRect();
    if(contacts.length>1){
      const pair=touchGesture?.mode==='pinch'&&touchGesture.ids.every(id=>touchContacts.has(id))?touchGesture.ids.map(id=>touchContacts.get(id)):contacts.slice(0,2);
      const midpoint=(pair[0].x+pair[1].x)/2,ratio=Math.max(0,Math.min(1,(midpoint-rect.left)/rect.width));
      touchGesture={mode:'pinch',ids:pair.map(c=>c.id),distance:Math.max(4,Math.hypot(pair[1].x-pair[0].x,pair[1].y-pair[0].y)),anchor:view.start+(view.end-view.start)*ratio,span:view.end-view.start,rect};
      touchSuppressWheelUntil=performance.now()+350;suppressClick=performance.now()+350;drag=null;
    }else if(contacts.length){const c=contacts[0];touchGesture={mode:'single',id:c.id,x:c.x,y:c.y,start:view.start,end:view.end,rect,active:false,vertical:false};}
    else touchGesture=null;
  };
  const cancelTouches=()=>{const ids=[...touchContacts.keys()],multi=touchContacts.size>1||touchGesture?.mode==='pinch';touchContacts.clear();touchGesture=null;if(multi)touchSuppressWheelUntil=performance.now()+350;suppressClick=performance.now()+350;ids.forEach(releaseTouchCapture);};
  // Pointer capture belongs to this stable viewport, not the interval node that
  // a zoom paint replaces. TouchEvent is used only to suppress native two-touch
  // scrolling/zoom; all coordinates are processed once by captured pointers.
  viewport.addEventListener('touchstart',e=>{if(touchContacts.size>1&&e.cancelable)e.preventDefault();},{passive:false});
  viewport.addEventListener('pointerdown',e=>{
    if(e.pointerType==='touch'){
      const rect=plotRect();if(!inPlot(e.clientX,rect))return;
      touchContacts.set(e.pointerId,{id:e.pointerId,x:e.clientX,y:e.clientY});viewport.setPointerCapture(e.pointerId);
      if(touchContacts.size<=2)rebaseTouch();return;
    }
    if(e.button!==0||e.ctrlKey||e.metaKey||e.altKey)return;const rect=plotRect();if(!inPlot(e.clientX,rect))return;
    const view=workflowViewWindow(wf,pref);drag={id:e.pointerId,x:e.clientX,y:e.clientY,rect,start:view.start,end:view.end,range:e.shiftKey,active:false};
  });
  viewport.addEventListener('pointermove',e=>{
    if(e.pointerType==='touch'){
      if(!touchContacts.has(e.pointerId))return;if(!viewport.isConnected){cancelTouches();return;}
      touchContacts.set(e.pointerId,{id:e.pointerId,x:e.clientX,y:e.clientY});
      const g=touchGesture;if(!g)return;
      if(g.mode==='pinch'){
        if(!g.ids.includes(e.pointerId))return;
        const pair=g.ids.map(id=>touchContacts.get(id));if(pair.some(c=>!c)){rebaseTouch();return;}
        const distance=Math.max(4,Math.hypot(pair[1].x-pair[0].x,pair[1].y-pair[0].y)),midpoint=(pair[0].x+pair[1].x)/2,ratio=Math.max(0,Math.min(1,(midpoint-g.rect.left)/g.rect.width)),span=g.span*g.distance/distance;
        e.preventDefault();workflowSetWindow(wf,pref,g.anchor-span*ratio,g.anchor+span*(1-ratio));touchSuppressWheelUntil=performance.now()+350;suppressClick=performance.now()+350;queuePaint();return;
      }
      if(g.id!==e.pointerId||g.vertical)return;
      const dx=e.clientX-g.x,dy=e.clientY-g.y;if(!g.active){if(Math.max(Math.abs(dx),Math.abs(dy))<6)return;if(Math.abs(dy)>Math.abs(dx)){g.vertical=true;return;}g.active=true;}
      e.preventDefault();const offset=-dx/g.rect.width*(g.end-g.start);workflowSetWindow(wf,pref,g.start+offset,g.end+offset);suppressClick=performance.now()+350;queuePaint();return;
    }
    if(!drag||drag.id!==e.pointerId)return;const dx=e.clientX-drag.x,dy=e.clientY-drag.y;
    if(!drag.active){if(Math.abs(dx)<6)return;if(e.pointerType==='touch'&&Math.abs(dy)>Math.abs(dx)){drag=null;return;}drag.active=true;viewport.setPointerCapture(e.pointerId);}
    e.preventDefault();const span=drag.end-drag.start;
    if(drag.range){const left=Math.max(0,Math.min(drag.rect.width,Math.min(drag.x,e.clientX)-drag.rect.left)),right=Math.max(0,Math.min(drag.rect.width,Math.max(drag.x,e.clientX)-drag.rect.left));viewport.style.setProperty('--workflow-range-left',left+'px');viewport.style.setProperty('--workflow-range-width',(right-left)+'px');viewport.classList.add('is-selecting');}
    else{const offset=-dx/drag.rect.width*span;workflowSetWindow(wf,pref,drag.start+offset,drag.end+offset);queuePaint();}
  },{passive:false});
  const endDrag=e=>{
    if(e.pointerType==='touch'){
      if(!touchContacts.has(e.pointerId))return;if(!viewport.isConnected){cancelTouches();return;}
      if(e.type==='pointercancel'){cancelTouches();return;}
      const wasPinch=touchGesture?.mode==='pinch',active=touchGesture?.active;touchContacts.delete(e.pointerId);releaseTouchCapture(e.pointerId);
      if(wasPinch||active){suppressClick=performance.now()+350;if(wasPinch)touchSuppressWheelUntil=performance.now()+350;}
      if(wasPinch&&touchContacts.size>1&&touchGesture.ids.every(id=>touchContacts.has(id)))return;
      rebaseTouch();return;
    }
    if(!drag||drag.id!==e.pointerId)return;const d=drag;drag=null;viewport.classList.remove('is-selecting');
    if(viewport.hasPointerCapture(e.pointerId))viewport.releasePointerCapture(e.pointerId);
    if(d.active){suppressClick=performance.now()+100;if(d.range&&e.type!=='pointercancel'){const a=Math.max(0,Math.min(1,(d.x-d.rect.left)/d.rect.width)),b=Math.max(0,Math.min(1,(e.clientX-d.rect.left)/d.rect.width));workflowSetWindow(wf,pref,d.start+Math.min(a,b)*(d.end-d.start),d.start+Math.max(a,b)*(d.end-d.start));paint();}}
  };
  viewport.addEventListener('pointerup',endDrag);viewport.addEventListener('pointercancel',endDrag);
  viewport.addEventListener('lostpointercapture',e=>{if(touchContacts.has(e.pointerId))cancelTouches();else if(drag?.id===e.pointerId){drag=null;viewport.classList.remove('is-selecting');}});
  if(typeof ResizeObserver!=='undefined'){const observer=new ResizeObserver(()=>{const focused=focusKey();fitLabels();displaySelection();if(focused&&!canvas.contains(document.activeElement))workflowRestoreFocus(canvas,focused,viewport);if(touchContacts.size)rebaseTouch();});observer.observe(viewport);activityDetailResizeObservers.set(root,observer);}
  fitLabels();displaySelection();updateEdges();
  root.querySelector('#workflowZoomOut').disabled=workflowViewWindow(wf,pref).end-workflowViewWindow(wf,pref).start>=Date.parse(wf.axis.end)-Date.parse(wf.axis.start);
}

function rootWorkTypeLabel(type,ko){
  const labels={requirements:['요건 정리','Requirements'],research:['조사','Research'],implementation:['구현','Implementation'],targeted_test:['대상 테스트','Targeted test'],full_regression:['회귀 테스트','Regression test'],build_check:['빌드 확인','Build check'],review:['검토','Review'],waiting:['대기','Waiting'],other:['기타 작업','Other work']};
  return labels[type]?.[ko?0:1]||labels.other[ko?0:1];
}
function rootWorkTimeline(payload,ko){
  const wf=payload.workflow,axis=wf.axis||{},start=Date.parse(axis.start),end=Date.parse(axis.end);
  if(!Number.isFinite(start)||!Number.isFinite(end)||end<start)return '<p>'+esc(workflowText(ko,'아직 간트에 표시할 시각이 없습니다.','No timeline timestamps yet.'))+'</p>';
  const tracks=new Map(),pending=new Map(),span=Math.max(1,end-start);
  const add=(type,entry)=>{
    if(!Number.isFinite(entry.from)||!Number.isFinite(entry.to)||entry.from>end||entry.to<start||entry.to<entry.from)return;
    const track=tracks.get(type)||[];
    track.push(entry);
    tracks.set(type,track);
  };
  for(const row of wf.rows||[]){
    for(const interval of row.intervals||[]){
      if(!interval.measured||!interval.end)continue;
      const type=['controller_review','controller_rereview'].includes(interval.type)?'review':
        ['requirements','research','implementation','targeted_test','full_regression','build_check','review'].includes(interval.type)?interval.type:'other';
      add(type,{from:Date.parse(interval.start),to:Date.parse(interval.end),kind:'measured'});
    }
  }
  for(const note of payload.work_notes||[]){
    const at=Date.parse(note.recorded_at),type=note.type||'other';
    const key=JSON.stringify([note.session||'',type,note.span||'']);
    if(note.kind==='phase-start'){
      const existing=pending.get(key);
      pending.set(key,{at,ambiguous:Boolean(existing)});
    }else if(note.kind==='phase-end'){
      const before=pending.get(key);
      if(before&&!before.ambiguous)add(type,{from:before.at,to:at,kind:'reported'});
      pending.delete(key);
    }else if(note.type&&['start','note','resume'].includes(note.kind)){
      add(type,{from:at,to:at,kind:'reported'});
    }
  }
  for(const wait of wf.lifecycle?.wait_intervals||[]){
    if(wait.kind==='explicit_wait')add('waiting',{from:Date.parse(wait.started_at),to:Date.parse(wait.ended_at),kind:'reported'});
  }
  const pct=at=>(Math.min(end,Math.max(start,at))-start)/span*100;
  const rows=[...tracks].map(([type,entries])=>{
    const label=rootWorkTypeLabel(type,ko);
    const paint=entries.map(({from,to,kind})=>{
      const basis=kind==='measured'?workflowText(ko,'실측','Measured'):workflowText(ko,'보고','Reported');
      const text=[label,basis,activityEventTime(new Date(from).toISOString(),ko),from===to?'':activityEventTime(new Date(to).toISOString(),ko)].filter(Boolean).join(' · ');
      return '<span class="root-work-span is-'+kind+'" title="'+esc(text)+'" style="left:'+pct(from)+'%;width:'+Math.max(0,pct(to)-pct(from))+'%"></span>';
    }).join('');
    const details=entries.map(({from,to,kind})=>'<li>'+esc((kind==='measured'?workflowText(ko,'실측','Measured'):workflowText(ko,'보고','Reported'))+' · '+activityEventTime(new Date(from).toISOString(),ko)+(from===to?'':' – '+activityEventTime(new Date(to).toISOString(),ko)))+'</li>').join('');
    return '<div class="root-work-lane" data-work-type="'+esc(type)+'"><details id="root-work-type-'+esc(type)+'"><summary>'+esc(label)+'</summary><ul>'+details+'</ul></details><div class="root-work-track" aria-hidden="true">'+paint+'</div></div>';
  }).join('');
  const unmeasured=wf.measurement?.unmeasured_ms;
  return '<div class="root-work-timeline"><h4>'+esc(workflowText(ko,'작업 유형','Work type'))+'</h4><div class="root-work-axis"><span>'+esc(workflowMarkerTime(axis.start,ko))+'</span><span>'+esc(workflowMarkerTime(axis.end,ko))+'</span></div>'+rows+
    (rows?'':'<p>'+esc(workflowText(ko,'기록된 작업 유형이 없습니다.','No work types recorded.'))+'</p>')+
    '<p class="workflow-source-note">'+esc(workflowText(ko,'실선은 실측, 점선은 보고입니다.','Solid marks are measured. Dashed marks are reported.'))+
    (Number.isFinite(unmeasured)?' · '+esc(workflowText(ko,'활동 미측정 ','Unmeasured activity ')+activityDisplayDuration(unmeasured,ko)):'')+'</p></div>';
}
function workflowWorkNotes(payload,ko){
  if(payload.work_notes_unavailable)return '<p class="workflow-source-warning" role="status">'+esc(workflowText(ko,'작업 노트를 불러오지 못했습니다.','Work notes could not be loaded.'))+'</p>';
  if(!Array.isArray(payload.work_notes)||!payload.work_notes.length)return '';
  const labels={start:['착수','Started'],note:['메모','Note'],wait:['대기','Waiting'],resume:['재개','Resumed'],finish:['작업 완료','Work finished'],'phase-start':['유형 시작','Work type started'],'phase-end':['유형 종료','Work type ended']};
  const notes=payload.work_notes.slice(-50).reverse().map(note=>{
    const label=labels[note.kind]?.[ko?0:1]||note.kind;
    return '<li><strong>'+esc(label+(note.type?' · '+rootWorkTypeLabel(note.type,ko):''))+'</strong> · <time datetime="'+esc(note.recorded_at)+'">'+esc(workflowMarkerTime(note.recorded_at,ko))+'</time>'+(note.text?' · '+esc(note.text):'')+'</li>';
  }).join('');
  return '<details id="workflowWorkNotes" open><summary>'+esc(payload.work_actor==='/root'?workflowText(ko,'루트 작업 노트','Root work notes'):workflowText(ko,'워커 작업 노트','Worker notes'))+' ('+payload.work_notes.length+')</summary><ul>'+notes+'</ul></details>';
}

function workflowMetricsBody(payload,taskID){
  const ko=state.language==='ko',wf=payload.workflow,current=wf.current||{},measurement=wf.measurement||{},axis=wf.axis||{},prefs=activityDetailPrefs(taskID),rows=Array.isArray(wf.rows)?wf.rows:[],rounds=Array.isArray(wf.rounds)?wf.rounds:[];
  const view=workflowViewWindow(wf,prefs),edges=workflowEdgeState(wf,view),validAxis=Boolean(view),completed=current.phase==='completed';
  const roundValues=[...new Set(rows.flatMap(r=>workflowRowRounds(r)).filter(n=>n!=null).map(n=>Number(n)))].sort((a,b)=>a-b),selected=String(prefs.round);
  const actorRow=rows.find(r=>r.agent_id===current.processing_agent&&r.role===current.processing_role);
  const actor=current.processing_agent?workflowActorLabel(actorRow||{role:current.processing_role},ko,actorRow?reviewRowPresentation(wf,actorRow):null):workflowText(ko,completed?'처리 없음 · 완료':'처리자 미확인',completed?'No active processor · completed':'Processing actor unverified');
  const runtime=wf.runtime_timing||{},lifecycle=wf.lifecycle||{};
  const timingEvidence='<p class="workflow-source-note" data-timing-evidence="separate">'+esc(workflowText(ko,'Lifecycle에 보고된 대기: ','Lifecycle-reported wait: ')+(Number.isFinite(lifecycle.wait_ms)&&(Number.isFinite(lifecycle.total_elapsed_ms)||(lifecycle.wait_intervals||[]).length)?activityDisplayDuration(lifecycle.wait_ms,ko):workflowText(ko,'미측정','Unmeasured')))+' · '+esc(workflowText(ko,'검증된 Runtime: ','Verified runtime: ')+(Number.isFinite(runtime.duration_ms)?activityDisplayDuration(runtime.duration_ms,ko):workflowText(ko,'미관측','Not observed')))+'</p>'+
    '<p class="workflow-source-note">'+esc(workflowText(ko,'대기는 등록·배정·착수 보고 사이의 간격이며 실제 유휴시간을 뜻하지 않습니다. Runtime은 별도 관측된 실행 구간이며 Worker 단계별 활동 시간이 아닙니다. 지연된 착수 보고 이전에도 실행이 시작되었을 수 있습니다.','Wait is the interval between registration, assignment and START reports, not measured idle time. Runtime is separately observed execution, not Worker phase time. Execution may precede a delayed START report.'))+'</p>'+
    ((runtime.reported_wait_overlap_ms||0)>0?'<p class="workflow-source-note">'+esc(workflowText(ko,'보고된 대기와 Runtime 겹침: ','Reported wait overlaps runtime: ')+activityDisplayDuration(runtime.reported_wait_overlap_ms,ko))+'</p>':'')+
    ((wf.reporting?.executions_without_activity||0)>0?'<p class="workflow-source-warning" role="status">'+esc(workflowText(ko,'Worker 실행에 단계별 Activity 보고가 누락되었습니다. 미측정 구간을 보존하며 과거 시간을 추정하지 않습니다.','Worker execution is missing phase Activity reports. Unmeasured intervals remain; historical phase times are not estimated.'))+'</p>':'');
  const completionHistory=Array.isArray(wf.lifecycle?.completion_history)?wf.lifecycle.completion_history:[],reopened=Boolean(axis.open&&completionHistory.length);
  const metricRows=[['전체 경과','Total elapsed',Number.isFinite(axis.elapsed_ms)?activityDisplayDuration(axis.elapsed_ms,ko):workflowText(ko,'경계 미확인','Bounds unverified')],['Worker 활동','Worker activity',workflowMetric(measurement.worker,ko)],[(rows.some(row=>row.role==='reviewer')?'검토·검수 활동':'Controller 검토'),(rows.some(row=>row.role==='reviewer')?'Review activity':'Controller review'),workflowMetric(measurement.review,ko)],['활동 미측정','Unmeasured activity',Number.isFinite(measurement.unmeasured_ms)?activityDisplayDuration(measurement.unmeasured_ms,ko):workflowText(ko,'범위 미확인','Range unverified')]];
  if(wf.coverage_diagnostic){metricRows.push(['상태 근거가 있는 시간','Time with state evidence',activityDisplayDuration(wf.coverage_diagnostic.state_covered_ms,ko)],['상태 근거 부족','State evidence missing',activityDisplayDuration(wf.coverage_diagnostic.unaccounted_state_ms,ko)],['완료 후·시간축 밖 Activity','Activity outside task axis',activityDisplayDuration(measurement.outside_task_activity_ms||0,ko)]);}
  const status=measurement.status||'not_recorded',coverage=Number.isFinite(measurement.coverage_percent)?Math.max(0,Math.min(100,measurement.coverage_percent)):null;
  const snapshot=wf.control_snapshot||{},trust=snapshot.trust||'pending',sourceIssue=payload._client_error||snapshot.execution_evidence_error||snapshot.handoff_error||snapshot.error||'',stale=['stale','error','pending'].includes(trust),checked=snapshot.validated_at||snapshot.handoff_checked_at||wf.computed_at;
  const observation=workflowMeasurementLabel(status,ko)+(coverage==null?'':' '+coverage.toFixed(1)+'%');
  const elapsed=metricRows[0][2],unknown=metricRows[3][2];
  const summary='<div class="workflow-context"><div class="workflow-context-line"><strong>'+esc(current.processing_role==='reviewer'&&current.phase==='controller_review'?workflowText(ko,'검수 단계','Review phase'):workflowPhaseLabel(current.phase_reported_type||current.phase,ko))+'</strong>'+(current.phase_status?'<span>'+esc(workflowPhaseStatus(current.phase_status,ko)+(current.phase_reported_at?' · '+workflowMarkerTime(current.phase_reported_at,ko):''))+'</span>':'')+(!completed?'<span>'+esc(actor)+'</span>':'')+'<span>'+esc(workflowRoundLabel(current.round,ko))+'</span><span>'+esc(workflowText(ko,'전체 ','Total ')+elapsed)+'</span></div>'+(!completed?'<p class="workflow-next">'+esc(workflowText(ko,'다음: ','Next: ')+workflowActionLabel(current.next_action,ko))+'</p>':'')+'<p class="workflow-quality" data-measurement-status="'+esc(status)+'"><span>'+esc(observation)+'</span><span>'+esc(workflowText(ko,'활동 미측정 ','Unmeasured activity ')+unknown)+'</span></p></div>'+workflowReportedWaitSummary(current,ko)+(reopened?'<p class="workflow-reopened">'+esc(workflowText(ko,'이전 완료 후 재개 · ','Resumed after completion · ')+activityEventTime(completionHistory.at(-1),ko))+'</p>':'')+(sourceIssue?'<p class="workflow-source-warning" role="status">'+esc(workflowText(ko,'갱신 실패 · 마지막 확인 결과를 표시합니다. 새로고침으로 재시도하세요.','Refresh failed · last verified result retained. Refresh to retry.'))+'</p>':stale?'<p class="workflow-source-note">'+esc(workflowText(ko,trust==='pending'?'원천 확인 전 · 확인 가능한 기록 기준':'원천이 오래됐습니다 · 마지막 확인 결과',trust==='pending'?'Source pending · available records':'Stale source · last verified result'))+'</p>':'');
  const controls='<div class="workflow-controls"><div class="workflow-zoom-buttons" role="group" aria-label="'+esc(workflowText(ko,'시간축 확대','Timeline zoom'))+'"><span class="workflow-zoom-label">'+esc(workflowText(ko,'시간축 확대','Timeline zoom'))+'</span><button id="workflowZoomOut" type="button" aria-label="'+esc(workflowText(ko,'시간축 축소','Zoom out'))+'" title="'+esc(workflowText(ko,'축소 (−)','Zoom out (−)'))+'">−</button><button id="workflowZoomIn" type="button" aria-label="'+esc(workflowText(ko,'시간축 확대','Zoom in'))+'" title="'+esc(workflowText(ko,'확대 (+)','Zoom in (+)'))+'">+</button><button id="workflowFit" type="button" title="'+esc(workflowText(ko,'전체 기간 보기 (Home)','Fit full period (Home)'))+'">'+esc(workflowText(ko,'전체 보기','Fit all'))+'</button></div><label class="workflow-round-filter"><span class="sr-only">'+esc(workflowText(ko,'업무 회차','Work round'))+'</span><select id="activityDetailRound"><option value="all"'+(selected==='all'?' selected':'')+'>'+esc(workflowText(ko,'모든 회차','All rounds'))+'</option>'+roundValues.map(n=>'<option value="'+n+'"'+(selected===String(n)?' selected':'')+'>'+esc(workflowRoundLabel(n,ko))+'</option>').join('')+(rows.some(r=>workflowRowRounds(r).some(n=>n==null))?'<option value="unknown"'+(selected==='unknown'?' selected':'')+'>'+esc(workflowRoundLabel(null,ko))+'</option>':'')+'</select></label><button type="button" id="activityDetailRefresh">'+esc(workflowText(ko,'새로고침','Refresh'))+'</button></div>';
  const timeline=validAxis?'<div id="workflowTimelineViewport" class="workflow-timeline-scroll" tabindex="0" aria-label="'+esc(workflowText(ko,'작업 시간축. 가로 드래그로 이동, Ctrl 휠이나 두 손가락으로 확대·축소, Shift 드래그로 구간 확대. 더블클릭 또는 +와 −로 확대 축소, 화살표로 이동, Home으로 전체 보기.','Workflow timeline. Drag to pan, Ctrl-wheel or pinch to zoom, Shift-drag to zoom a range. Double-click or +/− to zoom, arrows to pan, Home to fit.'))+'"><div class="workflow-timeline-canvas" data-axis-start="'+esc(axis.start)+'" data-axis-end="'+esc(axis.end)+'" data-view-start="'+view.start+'" data-view-end="'+view.end+'">'+workflowPlotHTML(wf,prefs,ko)+'</div><div class="workflow-edge-fade workflow-edge-left" data-workflow-fade="left" aria-hidden="true"'+(!edges.left?' hidden':'')+'></div><div class="workflow-edge-fade workflow-edge-right" data-workflow-fade="right" aria-hidden="true"'+(!edges.right?' hidden':'')+'></div></div><div class="workflow-chart-footer"><div class="workflow-pan-row">'+workflowPanButton('left',ko,!edges.left)+'<span class="workflow-navigation-help"><span class="workflow-pointer-help">'+esc(workflowText(ko,'드래그로 이동 · Ctrl+휠로 확대 · Shift+드래그로 구간 확대','Drag to pan · Shift-drag to zoom a range'))+'</span><span class="workflow-touch-help">'+esc(workflowText(ko,'탭하여 구간 선택 · 가로로 밀어 이동 · 두 손가락으로 확대·축소','Tap to select · swipe to pan · pinch to zoom'))+'</span></span>'+workflowPanButton('right',ko,!edges.right)+'</div><output id="workflowVisibleRange" class="workflow-visible-range" aria-label="'+esc(workflowText(ko,'보이는 시간 범위','Visible time range'))+'">'+esc(view?workflowVisibleRange(view,ko,axis):'—')+'</output></div>':'<p class="workflow-empty">'+esc(workflowText(ko,'시작·종료 경계를 확인할 수 없어 시간축을 그리지 않았습니다.','Time axis unavailable without verified bounds.'))+'</p>';
  const roundDetail='<p class="workflow-round-explanation">'+esc(workflowText(ko,'최초 작업과 보완차수는 같은 업무의 검토·수정 과정입니다. 재개나 새 업무를 뜻하지 않습니다.','Initial work and correction rounds describe review and corrections within this task, not resumed sessions or new scope.'))+'</p><details class="workflow-disclosure" id="workflowRoundDetails"><summary>'+esc(workflowText(ko,'회차와 검토·수정 관계','Rounds, reviews and corrections'))+' <span>'+rounds.length+'</span></summary><ol class="workflow-round-list">'+rounds.map(r=>'<li><strong>'+esc(workflowRoundLabel(r.number,ko))+'</strong><span>'+esc(activityEventTime(r.started_at,ko))+'</span>'+(r.reason?'<p>'+esc(r.reason)+'</p>':'<p>'+esc(workflowText(ko,'등록 또는 실제 활동 보고에 연결된 최초 작업입니다.','Initial work linked to registration or a real activity report.'))+'</p>')+(r.verification_results?.length?'<small>'+esc(workflowText(ko,'검증 결과: ','Verification: ')+r.verification_results.map(v=>workflowOutcome(v,ko)||v).join(' · '))+'</small>':'')+'<details><summary>'+esc(workflowText(ko,'연결 근거','Linked evidence'))+'</summary><pre>'+esc(JSON.stringify({basis:r.basis,previous_round:r.previous_round,handoff:r.handoff_id,assignment_ids:r.assignment_ids,attempt_ids:r.attempt_ids,handoff_ids:r.handoff_ids,commits:r.commits},null,2))+'</pre></details></li>').join('')+'</ol></details>';
  const totals=Object.entries(payload.summary?.by_type_ms||{}).filter(([,ms])=>Number.isFinite(ms)&&ms>=0).sort((a,b)=>b[1]-a[1]),max=Math.max(1,...totals.map(([,ms])=>ms));
  const events=Array.isArray(payload.events)?payload.events:[];
  const evidence='<details class="workflow-disclosure" id="workflowEvidenceDetails"><summary>'+esc(workflowText(ko,'측정 집계와 원천 근거','Measurement totals and sources'))+'</summary>'+'<details id="workflowExecutionEvidence"><summary>'+esc(workflowText(ko,'전체 시간축·실행 보고·미측정 경계','Full axis, execution reports and unmeasured bounds'))+'</summary><pre>'+esc(JSON.stringify({coverage_diagnostic:wf.coverage_diagnostic,axis:axis,lifecycle:wf.lifecycle,runtime_timing:wf.runtime_timing,reporting:wf.reporting,current:wf.current,unmeasured_intervals:wf.unmeasured_intervals,rows:rows},null,2))+'</pre></details>'+'<dl class="workflow-source-facts"><div><dt>'+esc(workflowText(ko,'현재 처리자','Processing actor'))+'</dt><dd>'+esc(actor)+'</dd></div><div><dt>'+esc(workflowText(ko,'담당 Worker','Assigned Worker'))+'</dt><dd>'+esc(workflowAgentLabel(current.assigned_worker,ko))+'</dd></div></dl><div class="workflow-measurements">'+metricRows.map(([kr,en,value])=>'<div><span>'+esc(workflowText(ko,kr,en))+'</span><strong>'+esc(value)+'</strong></div>').join('')+'</div><p>'+esc(workflowText(ko,'실행 보고와 활동 측정은 다릅니다. 미측정은 작업이 없었다는 뜻이 아닙니다.','Execution reports differ from activity measurement. Unmeasured does not mean no work.'))+'</p>'+'<dl class="workflow-source-facts"><div><dt>'+esc(workflowText(ko,'마지막 원천 확인','Source last checked'))+'</dt><dd>'+esc(activityEventTime(checked,ko))+'</dd></div><div><dt>'+esc(workflowText(ko,'API 조회','API read'))+'</dt><dd>'+esc(activityEventTime(payload._client_fetched_at,ko))+'</dd></div><div><dt>'+esc(workflowText(ko,'원천 상태','Source status'))+'</dt><dd>'+esc(({verified:workflowText(ko,'확인됨','Verified'),stale:workflowText(ko,'오래된 결과','Stale'),pending:workflowText(ko,'확인 전','Pending'),error:workflowText(ko,'갱신 오류','Refresh error')})[trust]||trust)+'</dd></div></dl>'+(sourceIssue?'<p class="workflow-source-warning">'+esc(sourceIssue)+'</p>':'')+'<h4>'+esc(workflowText(ko,'활동 유형별 누적 · 전체 회차','Cumulative activity · all rounds'))+'</h4><div class="activity-type-bars">'+totals.map(([type,ms])=>'<div class="activity-type-row wf-type-'+workflowTypeClass(type)+'"><span>'+workflowTypeSwatch(type)+esc(workflowDisplayedType(type,ko,wf))+'</span><div class="activity-type-track"><div style="width:'+ms/max*100+'%"></div></div><strong>'+esc(activityDisplayDuration(ms,ko))+'</strong></div>').join('')+'</div><p>'+esc(workflowText(ko,'누적 Agent 시간은 겹칠 수 있으며 전체 경과와 합산하지 않습니다.','Agent intervals can overlap and are not added to end-to-end elapsed time.'))+'</p><details id="activityLedgerDetail"'+(prefs.ledger?' open':'')+'><summary>'+esc(workflowText(ko,'Activity 원장 상세','Activity ledger detail'))+' ('+events.length+')</summary><div class="activity-ledger-scroll"><table class="activity-ledger-table"><thead><tr>'+['시각','역할 · 활동','회차','근거'].map((v,i)=>'<th scope="col">'+esc(ko?v:['Time','Role · activity','Round','Evidence'][i])+'</th>').join('')+'</tr></thead><tbody>'+events.slice(0,ACTIVITY_DETAIL_MAX_LEDGER).map(e=>'<tr><td>'+esc(activityEventTime(e.occurred_at,ko))+'</td><td>'+esc(activityDisplayRole(e.role,ko)+' · '+activityDisplayType(e.type,ko))+'</td><td>'+esc(workflowText(ko,'원장 값 ','Recorded ')+String(e.round??'—'))+'</td><td>'+esc(workflowBrief(e,'activity',ko).text)+'<small>'+esc(operationEvidence(e.evidence||'',ko?'ko':'en'))+'</small><small>'+esc([e.event_id,e.agent_id,e.runtime_attempt_id,e.assignment_id,e.handoff_id].filter(Boolean).join(' · '))+'</small></td></tr>').join('')+'</tbody></table></div></details></details>';
  const executionNotes=rows.flatMap(row=>(row.intervals||[]).filter(i=>i.kind==='execution_report'&&(i.runtime_terminal||i.end_evidence==='native_terminal')).map(i=>'<p class="workflow-source-note" data-runtime-terminal="'+esc(i.attempt_id)+'">'+esc(workflowActorLabel(row,ko)+' · '+workflowIntervalType({...i,end:i.runtime_terminal?.source_at||i.runtime_terminal?.observed_at||i.end,end_evidence:'native_terminal',end_evidence_source:i.runtime_terminal?.source||i.end_evidence_source},ko)+' · '+activityEventTime(i.runtime_terminal?.source_at||i.runtime_terminal?.observed_at||i.end,ko))+((row.intervals||[]).some(a=>a.kind==='activity_unreported'&&a.attempt_id===i.attempt_id)?' · '+esc(workflowText(ko,'단계 종료 보고 누락 · 활동 미측정','Phase-end report missing · activity unmeasured')):'')+'</p>')).join('');
  const settled=snapshot.measurement_confirmed_at?'<p class="workflow-source-note">'+esc(workflowText(ko,'완료 시 확인된 계측 근거 기준 · ','Measurement confirmed at completion · ')+activityEventTime(snapshot.measurement_confirmed_at,ko))+'</p>':'';
  const workStatus=payload.work_record?'<p class="workflow-source-note">'+esc(workflowText(ko,'워커 보고 기준 · 착수·대기·완료 보고와 실측 활동을 구분합니다.','Worker-reported status · Start, wait and completion reports are shown separately from measured Activity.'))+'</p>':'';
  return '<div class="workflow-view">'+(payload.work_record?workStatus:summary+workflowReviewSummary(wf,ko)+timingEvidence)+settled+executionNotes+controls+workflowTypeLegend(ko,wf,prefs)+timeline+workflowWorkNotes(payload,ko)+workflowGapEvidence(wf,ko,prefs)+roundDetail+evidence+'</div>';
}

function activityMetricsBody(payload,taskID=state.detail){
  if(payload?.workflow?.version===1&&payload.work_actor==='/root'){
    const ko=state.language==='ko';
    return rootWorkTimeline(payload,ko)+workflowWorkNotes(payload,ko)+(payload._client_error?'<p role="status">'+esc(workflowText(ko,'갱신 실패 · 마지막 확인 결과를 표시합니다.','Refresh failed · last result retained.'))+'</p>':'')+'<button type="button" id="activityDetailRefresh">'+esc(workflowText(ko,'기록 새로고침','Refresh records'))+'</button>';
  }
  if(payload?.workflow?.version===1)return workflowMetricsBody(payload,taskID);
  if(payload?.error){const ko=state.language==='ko';return '<div class="workflow-load-error"><p role="status">'+esc(workflowText(ko,'작업 흐름 기록을 불러오지 못했습니다. 본문은 계속 볼 수 있습니다.','Workflow records could not be loaded. The task document is still available.'))+'</p><button type="button" id="activityDetailRefresh">'+esc(workflowText(ko,'기록 다시 불러오기','Retry record'))+'</button><details><summary>'+esc(workflowText(ko,'오류 상세','Error details'))+'</summary><p>'+esc(payload.error)+'</p></details></div>';}
  if(!payload)return '<p class="summary">'+esc(state.language==='ko'?'활동 기록을 불러오는 중…':'Loading activity history…')+'</p>';
  if(payload.error)return '<p class="summary">'+esc(payload.error)+'</p>';
  const ko=state.language==='ko',s=payload.summary||{},segments=Array.isArray(s.segments)?s.segments:[],
    lc=payload.lifecycle_coverage||{},waitRows=Array.isArray(lc.wait_intervals)?lc.wait_intervals:[],
    events=Array.isArray(payload.events)?payload.events:[];
  const prefs=activityDetailPrefs(taskID);
  const lastRead=payload._client_fetched_at?
    '<small class="activity-last-read" title="'+esc(ko?'마지막 API 요청 시각입니다. 원천 데이터의 최종 변경 시각을 의미하지 않습니다.':'Time of latest API request, not last upstream modification.')+'">'+
      esc((ko?'마지막 조회: ':'Last fetched: ')+activityEventTime(payload._client_fetched_at,ko))+'</small>':'';
  const rounds=[...new Set(segments.map(x=>Number(x.round)||0))].sort((a,b)=>a-b);
  const selectedRound=prefs.round==='all'?'all':Number(prefs.round);
  const activeRound=selectedRound==='all'||rounds.includes(selectedRound)?selectedRound:'all';
  const filtered=activeRound==='all'?segments:segments.filter(x=>(Number(x.round)||0)===activeRound);
  const settings='<div class="activity-detail-controls" role="group" aria-label="'+esc(ko?'작업시간 차트 설정':'Activity chart controls')+'">'+
    '<label>'+esc(ko?'작업 회차':'Work round')+
      '<select id="activityDetailRound"><option value="all"'+(activeRound==='all'?' selected':'')+'>'+esc(ko?'전체':'All rounds')+'</option>'+
      rounds.map(n=>'<option value="'+n+'"'+(activeRound===n?' selected':'')+'>'+esc(n===0?(ko?'최초 작업':'Initial work'):(ko?'재작업 ':'Rework ')+n)+'</option>').join('')+'</select></label>'+
    '<label>'+esc(ko?'차트':'Chart')+
      '<select id="activityDetailMode"><option value="timeline"'+(prefs.mode==='timeline'?' selected':'')+'>'+esc(ko?'시간축 Gantt':'Timeline Gantt')+'</option>'+
      '<option value="rounds"'+(prefs.mode==='rounds'?' selected':'')+'>'+esc(ko?'회차별 스택':'Stacked by round')+'</option></select></label>'+
    '<label>'+esc(ko?'확대':'Zoom')+' <output id="activityDetailZoomValue">'+prefs.zoom+'×</output>'+
      '<input type="range" id="activityDetailZoom" min="1" max="8" step="1" value="'+prefs.zoom+'"'+
      (prefs.mode==='rounds'?' disabled':'')+' aria-label="'+esc(ko?'시간축 확대':'Timeline zoom')+'"/></label>'+
    '<label>'+esc(ko?'빠른 이동':'Quick focus')+
      '<select id="activityDetailFocus"'+(prefs.mode==='rounds'?' disabled':'')+'>'+
      [['manual',ko?'직접 탐색':'Manual'],['last50',ko?'최근 절반':'Recent half'],['last25',ko?'최근 ¼':'Recent quarter']].
      map(([v,label])=>'<option value="'+v+'"'+((prefs.focus||'manual')===v?' selected':'')+'>'+esc(label)+'</option>').join('')+
      '</select></label>'+
    '<label>'+esc(ko?'Agent 그룹':'Group by agent')+
      '<input type="checkbox" id="activityDetailGroupAgents"'+(prefs.groupAgents?' checked':'')+
      (prefs.mode==='rounds'?' disabled':'')+'/></label>'+
    '<button type="button" id="activityDetailRefresh">'+esc(ko?'기록 새로고침':'Refresh evidence')+'</button>'+lastRead+
    '<button type="button" id="activityRuntimeDiagnose">'+esc(ko?'실행 기록 대조':'Compare runtime evidence')+'</button></div>';
  if(!segments.length&&!s.open_activities&&!lc.registered_at&&!waitRows.length&&!events.length)
    return settings+'<p class="summary">'+esc(ko?'아직 관측된 Activity·Lifecycle 시간 근거가 없습니다.':'No observed Activity or lifecycle timing evidence yet.')+'</p>';
  const metrics=[
    [ko?'누적 Agent 시간':'Cumulative agent time',s.agent_time_ms],
    [ko?'관측 경과시간':'Observed wall time',s.observed_wall_ms],
    [ko?'최초 Worker 작업':'Initial worker work',s.initial_worker_ms],
    [ko?'재작업 합계':'Rework total',s.rework_worker_ms],
    [ko?'최초 Controller 검토':'Initial controller review',s.controller_first_review_ms],
    [ko?'재검토 합계':'Rereview total',s.controller_rereview_ms],
  ];
  const workerObserved=segments.some(x=>String(x.role).toLowerCase()==='worker');
  const boxes='<div class="activity-metric-grid">'+metrics.map(([label,ms],idx)=>{
    const missingWorker=(idx===2||idx===3)&&!workerObserved&&!s.open_activities;
    const display=missingWorker?(ko?'기록 없음':'Not observed'):(ms==null?'—':activityDisplayDuration(ms,ko));
    return '<div class="activity-metric"><strong>'+esc(display)+'</strong><span>'+esc(label)+'</span></div>';
  }).join('')+'</div>';
  const agentIdentities=new Set(events.filter(e=>e.agent_id&&e.role).map(e=>String(e.role)+'|'+String(e.agent_id)));
  const agentInferred=events.filter(e=>e.confidence==='inferred').length;
  const workerUnknown=!workerObserved;
  const observationQuality='<details class="activity-quality"'+(workerUnknown?' open':'')+'><summary>'+
    esc(ko?'활동 기록의 관측 품질':'Activity observation quality')+'</summary>'+
    '<p class="summary">'+esc(ko?
      '원장 이벤트 '+events.length+'건 · 시간 구간 '+segments.length+'개 · 기록된 역할·Agent 조합 '+agentIdentities.size+'개 · Agent 추정 근거 '+agentInferred+'건':
      'Ledger events '+events.length+' · timed intervals '+segments.length+' · recorded role/agent pairs '+agentIdentities.size+' · inferred events '+agentInferred)+
    '</p>'+(!workerObserved?'<p class="timing-note warning">'+esc(ko?
      'Worker의 종료까지 확인된 작업시간 구간이 없습니다. 실제 미착수인지, 기록·신원 연결이 누락된 것인지는 현재 원장만으로 판단할 수 없습니다.':
      'No closed Worker work interval was observed. This ledger alone cannot distinguish no execution from missing evidence or identity linkage.')+'</p>':'')+
    '<p class="summary">'+esc(ko?
      '이 수치는 Activity 원장에 기록된 범위만 나타냅니다. 전체 Runtime 실행 목록이나 Hook 지원 상태의 완전성을 증명하지 않습니다.':
      'These counts cover the Activity ledger only; they do not attest full runtime inventory or Hook availability.')+'</p></details>';
  const runtimeEvidence=payload.runtime_diagnostic;
  const runtimeStatus=(code)=>{
    const labels={activity_recorded:[ko?'Activity 기록 연결':'Activity matched'],
      no_matching_activity:[ko?'Activity 기록 없음':'No Activity record'],
      identity_unverified:[ko?'실행 신원 미확정':'Identity unverified'],
      identity_mismatch:[ko?'실행 신원 불일치':'Identity mismatch']};
    return labels[code]?labels[code][0]:String(code||'—');
  };
  const runtimeView=runtimeEvidence?'<details class="activity-runtime-comparison" open><summary>'+
    esc(ko?'Runtime·Activity 실행 근거 대조':'Runtime and Activity evidence comparison')+'</summary>'+
    '<p class="summary">'+esc(ko?
      'Task 연결 실행 '+(runtimeEvidence.total_attempts??runtimeEvidence.attempts.length)+'건 · Activity 연결 '+runtimeEvidence.matched_attempts+'건 · 기록 없음 '+runtimeEvidence.without_activity+'건 · 신원 미확정 '+runtimeEvidence.identity_unknown+'건 · 불일치 '+runtimeEvidence.identity_mismatch+'건':
      'Task-bound attempts '+(runtimeEvidence.total_attempts??runtimeEvidence.attempts.length)+' · matched '+runtimeEvidence.matched_attempts+' · without Activity '+runtimeEvidence.without_activity+' · unverified '+runtimeEvidence.identity_unknown+' · mismatched '+runtimeEvidence.identity_mismatch)+'</p>'+
    '<p class="summary">'+esc(ko?
      '진단을 요청한 시점의 해당 태스크에 연결된 실행만 비교했습니다. 태스크 연결이 없는 실행은 임의로 포함하지 않습니다. Activity 기록이 없다는 사실은 작업이 없었다는 증거가 아닙니다.':
      'Only task-bound attempts at the time of the explicit check are compared. Missing Activity records do not prove no execution.')+'</p>'+
    '<p class="summary">'+esc(ko?
      'Hook 설정은 수집 가능성을 뜻하며 실제 수신 성공을 보증하지 않습니다. 아래 Hook 시각은 최근 전이 기록에 한정됩니다.':
      'Hook setup indicates collection potential, not proof of delivery. Hook times cover recent transitions only.')+'</p>'+
    (Array.isArray(runtimeEvidence.hook_statuses)?
      '<p class="summary">'+runtimeEvidence.hook_statuses.map(h=>esc(h.provider+' · '+(h.status==='configured'?
        (ko?'설정 확인':'Configured'):h.status==='not_configured'?(ko?'설정 미확인':'Not configured'):(ko?'상태 확인 불가':'Unknown status')))).join(' / ')+'</p>':'')+
    '<div class="activity-ledger-scroll"><table class="activity-ledger-table"><thead><tr>'+
    [ko?'실행 ID':'Attempt',ko?'Agent / 역할':'Agent / role',ko?'상태':'Status',ko?'Activity 기록':'Activity records',ko?'최근 Hook 근거':'Recent Hook evidence'].map(x=>'<th scope="col">'+esc(x)+'</th>').join('')+
    '</tr></thead><tbody>'+runtimeEvidence.attempts.map(a=>'<tr><td>'+esc(a.attempt_id||'—')+'</td><td>'+esc((a.agent_id||'—')+' · '+(a.agent_type||'—'))+'</td>'+
    '<td>'+esc(runtimeStatus(a.diagnostic))+'</td><td>'+esc(String(a.matched_activity_events||0))+'</td>'+
    '<td>'+esc(a.recent_hook_transitions?
      ((ko?'최근 '+a.recent_hook_transitions+'건 · ':'Recent '+a.recent_hook_transitions+' · ')+activityEventTime(a.latest_recent_hook_at,ko)):
      (ko?'최근 근거 없음':'None in recent transitions'))+'</td></tr>').join('')+
    '</tbody></table></div>'+((runtimeEvidence.truncated)?'<p class="summary">'+esc(ko?'안전한 조회량 제한으로 일부 실행만 표시했습니다.':'Attempt list truncated for bounded diagnostic.')+'</p>':'')+'</details>':
    (payload.runtime_diagnostic_error?'<p class="timing-note warning">'+esc(ko?'실행 대조를 수행하지 못했습니다: ':'Runtime comparison unavailable: ')+esc(payload.runtime_diagnostic_error)+'</p>':'');
  const totals=Object.entries(s.by_type_ms||{}).filter(([,ms])=>ms>0).sort((a,b)=>b[1]-a[1]);
  const all=totals.reduce((sum,[,ms])=>sum+ms,0);
  const byType=totals.length?'<h3>'+esc(ko?'활동 유형별 누적 (전체 회차)':'Cumulative by activity (all rounds)')+'</h3><div class="activity-type-bars">'+
    totals.map(([name,ms])=>'<div class="activity-type-row"><span title="'+esc(name)+'">'+esc(activityDisplayType(name,ko))+'</span><div class="activity-type-track"><div style="width:'+Math.max(0,Math.min(100,all?ms/all*100:0))+'%"></div></div><strong>'+esc(activityDisplayDuration(ms,ko))+'</strong></div>').join('')+'</div>':'';
  const timelineData=filtered.map(x=>({label:activityDisplayType(x.type,ko)+' · '+x.role+' · '+(ko?'회차 ':'Round ')+x.round,
    role:String(x.role||''),agent:String(x.agent_id||''),attempt:String(x.attempt_id||''),from:x.started_at,to:x.ended_at,ms:x.duration_ms,wait:false}))
    .concat(activeRound==='all'?waitRows.map(x=>({label:(ko?'대기 · ':'Wait · ')+activityDisplayWait(x.kind,ko),
      role:'',agent:'',attempt:'',from:x.started_at,to:x.ended_at,ms:x.duration_ms,wait:true})):[]);
  // Retain the full time axis while filtering so round comparisons do not
  // silently rebase the data. Clip rendering, not the evidence itself.
  let begin=Infinity,end=-Infinity;
  for(const item of segments){
    for(const t of [Date.parse(item.started_at),Date.parse(item.ended_at)]){
      if(Number.isFinite(t)){if(t<begin)begin=t;if(t>end)end=t;}
    }
  }
  for(const item of waitRows){
    for(const t of [Date.parse(item.started_at),Date.parse(item.ended_at)]){
      if(Number.isFinite(t)){if(t<begin)begin=t;if(t>end)end=t;}
    }
  }
  if(!Number.isFinite(begin)||!Number.isFinite(end)){begin=0;end=0;}
  const span=Math.max(1,end-begin);
  const validTimeline=timelineData.filter(x=>Number.isFinite(Date.parse(x.from))&&Number.isFinite(Date.parse(x.to))&&Date.parse(x.to)>=Date.parse(x.from));
  const shownTimeline=validTimeline.slice(0,ACTIVITY_DETAIL_MAX_ROWS);
  const ruler='<div class="activity-time-ruler" aria-hidden="true">'+[0,.25,.5,.75,1].map(p=>'<span>'+
    esc(new Date(begin+(end-begin)*p).toLocaleString(ko?'ko-KR':'en-US',{month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit'}))+
    '</span>').join('')+'</div>';
  const timelineRow=x=>{
    const left=Math.max(0,Math.min(100,(Date.parse(x.from)-begin)/span*100));
    const width=Math.max(0,Math.min(100-left,(Date.parse(x.to)-Date.parse(x.from))/span*100));
    const tooltip=x.label+' · '+activityEventTime(x.from,ko)+' → '+activityEventTime(x.to,ko)+' · '+activityDisplayDuration(x.ms,ko)+
      (x.agent?' · '+x.agent:'');
    return '<div class="activity-timeline-row"><span title="'+esc(x.label)+'">'+esc(x.label)+'</span>'+
      '<div class="activity-timeline-track'+(x.wait?' activity-timeline-wait':'')+'"><div role="img" aria-label="'+esc(tooltip)+
      '" title="'+esc(tooltip)+'" tabindex="0" style="left:'+left+'%;width:'+width+
      '%;overflow:hidden;white-space:nowrap;display:flex;align-items:center;justify-content:center">'+
      '<small class="activity-timeline-duration-label" style="display:none;color:white;font-size:10px;pointer-events:none">'+
      esc(activityDisplayDuration(x.ms,ko))+'</small></div></div><strong>'+esc(activityDisplayDuration(x.ms,ko))+'</strong></div>';
  };
  const renderTimelineRows=()=>{
    if(!prefs.groupAgents)return shownTimeline.map(timelineRow).join('');
    const groups=new Map();
    for(const item of shownTimeline){
      // Use exact actor identity for grouping; do not mix different attempts.
      const key=item.wait?'wait':JSON.stringify([item.role,item.agent,item.attempt]);
      if(!groups.has(key))groups.set(key,{wait:item.wait,role:item.role,agent:item.agent,attempt:item.attempt,items:[]});
      groups.get(key).items.push(item);
    }
    return [...groups.values()].map(group=>{
      const label=group.wait?(ko?'대기 구간':'Waiting intervals'):
        activityDisplayRole(group.role,ko)+' · '+(group.agent|| (ko?'Agent 미확인':'Agent unknown'));
      const description=group.wait?'':(ko?'실행':'Attempt')+' '+(group.attempt||'—');
      return '<details class="activity-agent-group" open><summary title="'+esc(description)+'">'+esc(label)+
        ' <small>('+group.items.length+(ko?'건':' intervals')+')</small></summary>'+
        group.items.map(timelineRow).join('')+'</details>';
    }).join('');
  };
  const timeline=shownTimeline.length?'<h3>'+esc(ko?'실제 시간축 Gantt':'Actual-time Gantt')+'</h3>'+
    '<p class="summary">'+esc(activityEventTime(new Date(begin).toISOString(),ko))+' — '+esc(activityEventTime(new Date(end).toISOString(),ko))+'</p>'+
    '<div class="activity-timeline-scroll" tabindex="0" aria-label="'+esc(ko?'가로 스크롤 가능한 작업시간 차트':'Horizontally scrollable activity timeline')+'">'+
      '<div class="activity-timeline-canvas" style="min-width:'+(prefs.zoom*100)+'%">'+ruler+
      '<div class="activity-time-axis">'+renderTimelineRows()+'</div></div></div><p class="summary" id="activityTimelineSelection" role="status" hidden></p>':'<p class="summary">'+esc(ko?'선택한 회차에 측정된 작업 구간이 없습니다.':'No measured intervals for this round.')+'</p>';
  const group=activityRoundBreakdown(filtered);
  const groupKeys=[...group.keys()].sort((a,b)=>a-b);
  const maxRound=Math.max(1,...groupKeys.map(k=>[...group.get(k).values()].reduce((n,ms)=>n+ms,0)));
  const kinds=[...new Set(filtered.map(x=>x.type))].sort();
  const stacked=groupKeys.length?'<h3>'+esc(ko?'회차별 Agent 시간 구성':'Agent time composition by round')+'</h3>'+
    '<div class="activity-stacked-legend">'+kinds.map((name,i)=>'<span><i class="activity-stack-swatch activity-stack-color-'+(i%8)+'"></i>'+esc(activityDisplayType(name,ko))+'</span>').join('')+'</div>'+
    '<div class="activity-stacked-rounds">'+groupKeys.map(k=>{
      const entries=kinds.map((name,i)=>({name,ms:group.get(k).get(name)||0,color:i%8})).filter(x=>x.ms>0);
      const sum=entries.reduce((n,x)=>n+x.ms,0);
      return '<div class="activity-stacked-row"><span>'+esc(k===0?(ko?'최초':'Initial'):(ko?'재작업 ':'Rework ')+k)+'</span>'+
        '<div class="activity-stacked-track" role="img" aria-label="'+esc(entries.map(x=>x.name+' '+activityDisplayDuration(x.ms,ko)).join(', '))+'">'+
          '<div class="activity-stacked-bar" style="width:'+Math.max(0,Math.min(100,sum/maxRound*100))+'%">'+
          entries.map(x=>'<span class="activity-stack-color-'+x.color+'" style="width:'+(x.ms/sum*100)+'%" title="'+esc(x.name+' · '+activityDisplayDuration(x.ms,ko))+'"></span>').join('')+
          '</div></div><strong>'+esc(activityDisplayDuration(sum,ko))+'</strong></div>';
    }).join('')+'</div>':'<p class="summary">'+esc(ko?'선택한 회차에 측정된 Agent 시간이 없습니다.':'No measured agent time in the selected rounds.')+'</p>';
  const chart=(prefs.mode==='rounds'?stacked:timeline);
  const chartNote=(prefs.mode==='rounds'?ko?'스택은 에이전트별 투입시간입니다. 병렬 실행 시 실제 경과시간과 다를 수 있습니다.':'Stacks show summed agent time; concurrent agents can exceed wall time.':
     ko?'실제 시작·종료 시각을 사용했습니다. 회차 필터에서는 대기를 제외하며, 확대해도 시간 길이는 변경되지 않습니다.':'Actual start/end times. Round filters exclude unattributed waiting. Zoom changes scale, not elapsed time.');
  const trimNote=validTimeline.length>ACTIVITY_DETAIL_MAX_ROWS&&prefs.mode==='timeline'?
    '<p class="summary">'+esc(ko?'화면 성능을 위해 '+ACTIVITY_DETAIL_MAX_ROWS+'개 구간만 표시했습니다. 전체 기록은 아래 원장에서 확인하세요.':'Showing first '+ACTIVITY_DETAIL_MAX_ROWS+' intervals for performance; full evidence is available in the API.')+'</p>':'';
  const lifetimeMetrics=lc.registered_at?[
    [ko?'등록~완료 전체 경과':'Registered to completed',lc.total_elapsed_ms],
    [ko?'등록 후 배정 대기':'Registration queue',lc.registration_queue_ms],
    [ko?'배정 후 착수 대기':'Dispatch wait',lc.dispatch_wait_ms],
    [ko?'명시적 대기':'Explicit waiting',lc.explicit_wait_ms],
    [ko?'미귀속 경과시간':'Unattributed elapsed',lc.unattributed_elapsed_ms],
  ]:[];
  const lifetimeView=lifetimeMetrics.length?'<h3>'+esc(ko?'Lifecycle 기반 경과·대기 분석':'Lifecycle elapsed and waiting analysis')+'</h3>'+
    '<div class="activity-metric-grid">'+lifetimeMetrics.map(([label,ms])=>'<div class="activity-metric"><strong>'+esc(ms==null?'—':activityDisplayDuration(ms,ko))+'</strong><span>'+esc(label)+'</span></div>').join('')+'</div>'+
    '<p class="summary">'+esc(ko?'Lifecycle 등록~완료 범위를 기준으로 한 경과·대기입니다. 아래 Gantt는 관측 가능한 활동·대기 구간만 표시하므로 시작·종료 시각과 전체 길이가 다를 수 있습니다. 각 시간은 중첩될 수 있어 합산하지 않습니다. CPU 사용시간이나 Task Mecca 원인 지연을 의미하지 않습니다.':'Lifecycle measures registered-to-completed elapsed and waits. The Gantt covers only observed activity and wait intervals, so its endpoints may differ. Intervals can overlap and must not be summed. Not CPU time or evidence of Task Mecca-induced delay.')+'</p>'+
    ((lc.wait_activity_overlap_ms||0)>0?'<p class="timing-note warning">'+esc(ko?'활동·대기 근거 겹침: ':'Activity/wait overlap: ')+esc(activityDisplayDuration(lc.wait_activity_overlap_ms,ko))+'</p>':''):'';
  const unknown=(s.open_activities||s.invalid_transitions||s.invalid_corrections||lc.open_wait_count||payload.lifecycle_findings)?
    '<p class="timing-note warning">'+esc(ko?'미확정: 열린 활동 '+(s.open_activities||0)+'건 · 잘못된 전환 '+(s.invalid_transitions||0)+'건 · 정정 오류 '+(s.invalid_corrections||0)+'건 · 열린 대기 '+(lc.open_wait_count||0)+'건. 불명확한 구간은 임의 계산하지 않았습니다.':
     'Incomplete evidence: open activities '+(s.open_activities||0)+', invalid transitions '+(s.invalid_transitions||0)+', invalid corrections '+(s.invalid_corrections||0)+', open waits '+(lc.open_wait_count||0)+'. Unknown intervals are not estimated.')+'</p>':'';
  const unclassified=events.filter(e=>e.type==='other'&&e.action!=='correct').slice(-30);
  const unclassifiedGroups=new Map();
  for(const e of unclassified){
    const key=JSON.stringify([e.proposed_type||'other',e.agent_id||'-']);
    if(!unclassifiedGroups.has(key))unclassifiedGroups.set(key,[]);
    unclassifiedGroups.get(key).push(e);
  }
  const unclassifiedView=unclassified.length?'<h3>'+esc(ko?'미분류 활동 및 Agent 제안':'Unclassified activity suggestions')+'</h3><div class="activity-unclassified">'+
    [...unclassifiedGroups.values()].map(group=>{
      const first=group[0],label=activityDisplayType(first.proposed_type||'other',ko);
      return '<details class="activity-unclassified-item"><summary><strong title="'+esc(first.proposed_type||'other')+'">'+esc(label)+'</strong> · '+
        esc(group.length+(ko?'건':' records'))+'</summary>'+
        group.map(e=>'<div><small>'+esc(e.agent_id||'-')+' · '+esc(e.confidence==='inferred'?(ko?'Agent 추정':'Agent inferred'):(e.confidence||'unknown'))+
          '</small><p>'+esc(e.explanation||'-')+'</p><small>'+esc(e.evidence||'-')+'</small></div>').join('')+'</details>';
    }).join('')+'</div>':'';
  const tr=payload.test_report||{};
  const testOverview=tr.runs&&tr.runs.length?'<h3>'+esc(ko?'검증·빌드 실행 분석':'Test and build executions')+'</h3>'+
    '<div class="activity-metric-grid">'+
    '<div class="activity-metric"><strong>'+esc(activityDisplayDuration(tr.full_regression_ms,ko))+'</strong><span>'+esc(ko?'전체 회귀 누적':'Full regression total')+'</span></div>'+
    '<div class="activity-metric"><strong>'+esc(String(tr.full_regression_count||0))+'</strong><span>'+esc(ko?'전체 회귀 횟수':'Full regression count')+'</span></div>'+
    '<div class="activity-metric"><strong>'+esc(String(tr.repetition_candidates||0))+'</strong><span>'+esc(ko?'동일 SHA·명령·범위 재실행 후보':'Repeat candidates')+'</span></div></div>'+
    '<p class="summary">'+esc(ko?'반복 후보는 불필요한 테스트로 확정된 것이 아닙니다.':'Repeated test candidates are not necessarily wasteful.')+'</p>':(tr.runs?'<p class="summary">'+esc(ko?'이 분석 범위에 연결된 검증·빌드 실행 기록이 없습니다. 실제 실행 여부와 CI 연계 상태는 별도로 확인해야 합니다.':'No test or build execution evidence is linked to this scope. Actual execution and CI linkage require separate confirmation.')+'</p>':'');
  const lastRows=events.slice(-ACTIVITY_DETAIL_MAX_LEDGER).reverse();
  const ledger='<details id="activityLedgerDetail"'+(prefs.ledger?' open':'')+'><summary>'+esc(ko?'Activity 원장 상세':'Activity event ledger')+
      ' ('+events.length+')</summary>'+
      '<div class="activity-ledger-scroll"><table class="activity-ledger-table"><thead><tr>'+
      [ko?'시각':'Time',ko?'이벤트':'Event',ko?'주체 / 회차':'Actor / round',ko?'활동':'Activity',ko?'근거 / 출처':'Evidence / source'].map(x=>'<th scope="col">'+esc(x)+'</th>').join('')+'</tr></thead><tbody>'+
      lastRows.map(e=>'<tr><td>'+esc(activityEventTime(e.occurred_at,ko))+'</td><td>'+esc(e.action||'—')+
       '<small>'+esc(e.event_id||'—')+'</small></td><td>'+esc(e.role||'—')+' · '+esc(e.agent_id||'—')+
       '<small>'+esc((ko?'회차 ':'Round ')+(e.round??0))+'</small></td><td>'+esc(e.type||'—')+
       (e.supersedes_id?'<small>'+esc((ko?'정정 대상: ':'Supersedes: ')+e.supersedes_id)+'</small>':'')+
       '</td><td>'+esc(e.evidence||'—')+'<small>'+esc((e.source||'—')+' · '+(e.confidence||'—'))+'</small></td></tr>').join('')+
      '</tbody></table></div>'+((events.length>ACTIVITY_DETAIL_MAX_LEDGER)?'<p class="summary">'+esc(ko?'최신 '+ACTIVITY_DETAIL_MAX_LEDGER+'건을 표시합니다. 전체 원장은 Activity API에서 조회할 수 있습니다.':'Showing the latest '+ACTIVITY_DETAIL_MAX_LEDGER+' records; the API retains the full ledger.')+'</p>':'')+'</details>';
  const gap=s.unattributed_gap_ms>0?'<p class="summary">'+esc(ko?'활동 관측 구간 내 기록 공백: ':'Unattributed within observed activity span: ')+esc(activityDisplayDuration(s.unattributed_gap_ms,ko))+
    ' <span title="'+esc(ko?'첫 관측 활동부터 마지막 관측 활동까지의 범위에서 원장 활동이 차지하지 않는 시간입니다. 등록~완료 전체 경과의 미귀속 시간과 기준 범위가 다르며 합산할 수 없습니다.':'Unattributed time inside the observed activity window; differs from lifecycle elapsed unknown, and must not be added to it.')+'">ⓘ</span></p>':'';
  return settings+boxes+observationQuality+runtimeView+lifetimeView+byType+chart+'<p class="summary">'+esc(chartNote)+'</p>'+trimNote+
    testOverview+unclassifiedView+gap+unknown+ledger;
}
const activityDetailResizeObservers=new WeakMap();
function bindActivityDetailControls(taskID,project=state.project){
  const root=typeof document.getElementById==='function'?document.getElementById('activityMetricsBody'):null;
  if(!root||typeof root.querySelector!=='function')return;
  const pref=activityDetailPrefs(taskID,project);
  if(root.querySelector('.workflow-view')){bindWorkflowControls(taskID,project,root);return;}
  const previousObserver=activityDetailResizeObservers.get(root);
  const scrollToRecent=()=>{
    const scroller=root.querySelector('.activity-timeline-scroll');
    if(scroller && (pref.focus==='last50'||pref.focus==='last25')){
      scroller.scrollLeft=Math.max(0,scroller.scrollWidth-scroller.clientWidth);
    }
  };
  if(previousObserver)previousObserver.disconnect();
  const fitTimelineLabels=()=>{
    const labels=[...root.querySelectorAll('.activity-timeline-duration-label')];
    // Batch writes before reads to avoid a per-bar forced layout.
    for(const label of labels)label.style.display='inline-block';
    const fits=labels.map(label=>label.parentElement.getBoundingClientRect().width>=label.scrollWidth+12);
    labels.forEach((label,i)=>{label.style.display=fits[i]?'inline-block':'none';});
    const ticks=[...root.querySelectorAll('.activity-time-ruler span')];
    ticks.forEach(t=>{t.style.visibility='visible';});
    if(ticks.length>2){
      const rects=ticks.map(t=>t.getBoundingClientRect());
      let lastRight=rects[0].right;
      for(let i=1;i<ticks.length-1;i++){
        if(rects[i].left<lastRight+8 || rects[i].right>rects[ticks.length-1].left-8)ticks[i].style.visibility='hidden';
        else lastRight=rects[i].right;
      }
    }
  };
  if(typeof ResizeObserver!=='undefined'){
    const observer=new ResizeObserver(()=>{fitTimelineLabels();scrollToRecent();});
    const scroll=root.querySelector('.activity-timeline-scroll');
    const canvas=root.querySelector('.activity-timeline-canvas');
    if(scroll)observer.observe(scroll);
    if(canvas)observer.observe(canvas);
    activityDetailResizeObservers.set(root,observer);
  }
  if(typeof queueMicrotask==='function')queueMicrotask(()=>{fitTimelineLabels();scrollToRecent();});
  const canvasForSelection=root.querySelector('.activity-timeline-canvas');
  const selectedDetail=root.querySelector('#activityTimelineSelection');
  if(canvasForSelection&&selectedDetail){
    const showSelected=target=>{
      const interval=target&&typeof target.closest==='function'?target.closest('[data-workflow-entry],[role="img"]'):null;
      if(!interval||!canvasForSelection.contains(interval))return;
      selectedDetail.textContent=interval.getAttribute('data-workflow-detail')||interval.getAttribute('aria-label')||'';
      selectedDetail.hidden=false;
    };
    canvasForSelection.addEventListener('click',e=>showSelected(e.target));
    canvasForSelection.addEventListener('keydown',e=>{
      if(e.key==='Enter'||e.key===' '){
        const interval=e.target&&typeof e.target.closest==='function'?e.target.closest('[data-workflow-entry],[role="img"]'):null;
        if(interval){e.preventDefault();showSelected(interval);}
      }
    });
  }
  const modify=(id,fn)=>{
    const control=root.querySelector('#'+id);
    if(control)control.addEventListener('change',()=>{
      if(state.project!==project||state.detail!==taskID)return;
      fn(control.value);renderActivityDetailControls(taskID,project);
    });
  };
  modify('activityDetailRound',value=>{pref.round=value;});
  modify('activityDetailMode',value=>{pref.mode=value==='rounds'?'rounds':'timeline';});
  modify('activityDetailZoom',value=>{pref.zoom=Math.max(1,Math.min(8,Number(value)||1));pref.focus='manual';});
  modify('activityDetailFocus',value=>{
    pref.focus=value==='last50'||value==='last25'?value:'manual';
    if(pref.focus==='last50')pref.zoom=2;
    else if(pref.focus==='last25')pref.zoom=4;
    else pref.zoom=1;
  });
  const groupToggle=root.querySelector('#activityDetailGroupAgents');
  if(groupToggle)groupToggle.addEventListener('change',()=>{
    if(state.project!==project||state.detail!==taskID)return;
    pref.groupAgents=Boolean(groupToggle.checked);
    renderActivityDetailControls(taskID,project);
  });
  const zoom=root.querySelector('#activityDetailZoom');
  if(zoom)zoom.addEventListener('input',()=>{
    pref.zoom=Math.max(1,Math.min(8,Number(zoom.value)||1));
    pref.focus='manual';
    const focus=root.querySelector('#activityDetailFocus');
    if(focus)focus.value='manual';
    const label=root.querySelector('#activityDetailZoomValue');
    if(label)label.textContent=zoom.value+'×';
    const canvas=root.querySelector('.activity-timeline-canvas');
    if(canvas)canvas.style.minWidth=(Number(zoom.value)*100)+'%';
    fitTimelineLabels();
  });
  const diagnose=root.querySelector('#activityRuntimeDiagnose');
  if(diagnose)diagnose.addEventListener('click',()=>{
    activityDetailCache.delete(activityDetailKey(taskID,project));
    diagnose.disabled=true;
    void loadTaskActivity(taskID,project,true);
  });
  const ledger=root.querySelector('#activityLedgerDetail');
  if(ledger)ledger.addEventListener('toggle',()=>{pref.ledger=ledger.open;});
  const refresh=root.querySelector('#activityDetailRefresh');
  if(refresh)refresh.addEventListener('click',()=>{
    void loadTaskActivity(taskID,project);
  });
}
function renderActivityDetailControls(taskID,project=state.project){
  if(state.project!==project||state.detail!==taskID)return;
  const root=typeof document.getElementById==='function'?document.getElementById('activityMetricsBody'):null;
  if(!root)return;
  const disclosures=[...(root.querySelectorAll?.('details[id]')||[])].map(d=>[d.id,d.open]);
  const scroll=root.querySelector?.('.activity-timeline-scroll')?.scrollLeft||0;
  const active=typeof document!=='undefined'?document.activeElement:null;
  const activeId=root.contains?.(active)?active?.id:null;
  const activeWorkflowAnchor=root.contains?.(active)?workflowAnchorKey(active):null;
  const selected=root.querySelector?.('#activityTimelineSelection');
  const selection=selected&&!selected.hidden?selected.textContent:null;
  const y=typeof window!=='undefined'?window.scrollY:0,x=typeof window!=='undefined'?window.scrollX:0;
  workflowFloatingViews.get(root)?.dispose();workflowFloatingViews.delete(root);
  const payload=activityDetailCache.get(activityDetailKey(taskID,project));
  root.innerHTML=activityMetricsBody(payload,taskID);
  for(const [id,open] of disclosures){const el=root.querySelector?.('#'+id);if(el)el.open=open;}
  if(payload?.work_actor==='/root'){
    root.querySelector('#activityDetailRefresh')?.addEventListener('click',()=>void loadTaskActivity(taskID,project));
  }else{
    bindActivityDetailControls(taskID,project);
  }
  const scroller=root.querySelector?.('.activity-timeline-scroll');if(scroller&&activityDetailPrefs(taskID,project).focus==='manual')scroller.scrollLeft=scroll;
  const output=root.querySelector?.('#activityTimelineSelection');if(output&&selection&&!root.querySelector('.workflow-view')){output.textContent=selection;output.hidden=false;}
  if(activeId)root.querySelector?.('#'+activeId)?.focus?.({preventScroll:true});
  workflowRestoreFocus(root,activeWorkflowAnchor,root.querySelector?.('#workflowTimelineViewport'));
  if(typeof window!=='undefined'&&window.scrollY!==y)window.scrollTo?.({left:x,top:y,behavior:'auto'});
}

const ACTIVITY_DETAIL_TIMEOUT_MS=16000;
async function loadTaskActivity(id,project=state.project,runtimeDiagnostic=false){
  const key=activityDetailKey(id,project);
  if(activityDetailPending.has(key))return activityDetailPending.get(key);
  const job=(async()=>{
    let payload,requestID='',failure='Activity request failed';
    const controller=new AbortController();
    let timedOut=false;
    const deadline=setTimeout(()=>{timedOut=true;controller.abort()},ACTIVITY_DETAIL_TIMEOUT_MS);
    try{
      if(globalThis.crypto?.getRandomValues){
        const random=globalThis.crypto.getRandomValues(new Uint8Array(16));
        requestID=Array.from(random,value=>value.toString(16).padStart(2,'0')).join('');
      }
      const parameters=new URLSearchParams({project,task:id});
      if(runtimeDiagnostic)parameters.set('runtime_diagnostic','1');
      const headers=requestID?{'X-Activity-Request-ID':requestID}:{};
      const response=await fetch('/api/activity?'+parameters,{cache:'no-store',headers,signal:controller.signal});
      if(!response.ok){
        failure='Activity HTTP '+response.status;
        throw Error(failure);
      }
      failure='Activity response could not be read';
      payload=await response.json();
      if(payload&&typeof payload==='object'&&!payload.error)payload._client_fetched_at=new Date().toISOString();
    }catch{
      if(timedOut)failure='Activity request timed out';
      if(requestID)failure+=' · '+requestID;
      const previous=activityDetailCache.get(key);
      payload=previous?.workflow?{...previous,_client_error:failure,_client_failed_at:new Date().toISOString()}:{error:failure};
    }finally{
      clearTimeout(deadline);
    }
    activityDetailCache.set(key,payload);
    if(state.project===project&&state.detail===id){
      const el=typeof document.getElementById==='function'?document.getElementById('activityMetricsBody'):null;
      if(el)renderActivityDetailControls(id,project);
    }
    return payload;
  })();
  activityDetailPending.set(key,job);
  try{return await job}finally{activityDetailPending.delete(key)}
}
function taskLifecycleSection(task){
  if(task.work_record)return '';
  return '<section class="section detail-section lifecycle-section" id="lifecycle" data-toc-label="'+esc(t('lifecycle'))+'"><h2>'+esc(t('lifecycle'))+'</h2><div id="workflowLifecycleEvents"><div id="workflowLifecycleEvidenceBody">'+detailLifecycleBody(task)+'</div></div></section>';
}
function activityDetailSection(task){
  const ko=state.language==='ko';
  return '<section class="section detail-section workflow-section" id="workflow" data-toc-label="'+esc(ko?'작업 흐름':'Workflow')+'"><h2>'+esc(ko?'작업 흐름':'Workflow')+'</h2><div id="activity-metrics"><div id="activityMetricsBody">'+activityMetricsBody(activityDetailCache.get(activityDetailKey(task.id)),task.id)+'</div></div></section>';
}
function patchLifecycleEvidence(section,task){
  const target=section.querySelector?.('#workflowLifecycleEvidenceBody');
  if(target){target.innerHTML=detailLifecycleBody(task);target.querySelector?.('#lifecycleRetryBtn')?.addEventListener('click',retryTaskLifecycle);return;}
  section.innerHTML='<h2>'+esc(t('lifecycle'))+'</h2>'+detailLifecycleBody(task);
  section.querySelector?.('#lifecycleRetryBtn')?.addEventListener('click',retryTaskLifecycle);
}

function rolePolicyPanel(task) {
  const v=task.role_policy,ko=state.language==='ko';if(!v)return '';
  const projected=reviewPresentationMap(task)?.task;
  const p=v.policy||{},need=projected?.necessity||v.review_requirement;
  const omitted=!v.error&&v.review==='omitted'&&v.review_requirement?.status==='omitted'&&Boolean(v.review_reason);
  const accepted=!v.error&&v.review==='independent'&&v.review_reason==='supported_acceptance_receipt_current_source';
  const actual=v.error?'unknown':omitted?'omitted':projected?.actual_state|| (accepted?'accepted':'unknown');
  const implementation={worker_default:ko?'Worker 기본 경로 · 실제 구현 미확인':'Worker default · actual implementation unknown',worker:ko?'Worker 구현':'Worker implementation',controller_exception:v.exception_approved?(ko?'승인된 Controller 예외 구현':'Approved Controller exception implementation'):(ko?'Controller 예외 요청 · 보류':'Controller exception requested · hold')}[v.implementation]||(ko?'구현 방식 미확인':'Implementation method unknown');
  const review=omitted?reviewStateLabel('omitted',ko):({independent:ko?'독립 검수 확인':'Independent review verified',self:ko?'자기 검수 · 독립 검수 아님':'Self review · not independent',unknown:ko?'검수 미확인':'Review unknown'}[v.review]||reviewStateLabel('unknown',ko));
  const owner=o=>[o?.role,o?.agent_path,o?.native_id].filter(Boolean).join(' · ')||'—';
  const facts=[[ko?'제품 구현':'Product implementation',owner(p.implementation_owner)],[ko?'운영·최종 수용':'Operations / final acceptance',owner(p.operational_owner)],[ko?'구현 workspace':'Implementation workspace',p.workspace],[ko?'적용 범위':'Scope',(p.scope||[]).join(', ')]];
  if(!omitted||p.review_owner?.native_id)facts.splice(2,0,[ko?'별도 검수자':'Separate reviewer',owner(p.review_owner)]);
  const exception=p.exception?[[ko?'예외 승인':'Exception approval',v.exception_approved?(ko?'제한 정책 승인 확인':'Restricted policy approval verified'):(ko?'승인 미확인 · 보류':'Approval unknown · hold')],[ko?'예외 사유':'Exception reason',p.exception.reason],[ko?'예외 근거':'Exception evidence',p.exception.evidence],[ko?'예외 범위':'Exception scope',(p.exception.scope||[]).join(', ')],[ko?'재개 조건':'Resume condition',p.exception.resume_when]]:[];
  return '<section class="section detail-section role-policy-section" id="role-policy" data-toc-label="'+esc(ko?'구현·검수 책임':'Implementation review')+'"><h2>'+esc(ko?'구현·검수 책임':'Implementation review')+'</h2>'+(v.error?'<p role="status">'+esc(ko?'정책 확인 실패 · 보류. 현재 계약과 실제 실행 신원을 확인하세요.':'Policy verification failed · hold. Check current contract and execution identity.')+'</p>':'')+'<p><strong>'+esc(implementation)+'</strong> · '+esc(review)+'</p><p>'+esc((ko?'검수 필요도: ':'Review necessity: ')+reviewNecessityLabel(need,ko)+' · '+reviewStateLabel(actual,ko))+'</p>'+(omitted?'<p>'+esc(v.review_reason)+'</p>':'')+'<p class="review-presentation-note">'+esc(ko?'Worker 구현 · Reviewer 독립 검수 · Controller 최종 수용. 실행 중이나 배정 계획만으로 검수 진행·수용을 뜻하지 않습니다.':'Worker implementation · Reviewer independent review · Controller final acceptance. Running or planned assignment does not establish review progress or acceptance.')+'</p>'+(v.legacy?'<p>'+esc(ko?'과거 기록 · 실제 구현/검수는 미확인으로 유지합니다.':'Historical record · actual implementation/review remains unknown.')+'</p>':'')+'<details><summary>'+esc(ko?'책임 신원·정책 원본 근거':'Owner identities and policy evidence')+'</summary><dl class="role-policy-facts">'+facts.concat(exception).map(([label,value])=>'<div><dt>'+esc(label)+'</dt><dd>'+esc(value||'—')+'</dd></div>').join('')+'</dl>'+(!omitted&&v.review!=='independent'?'<p>'+esc(ko?'독립 검수는 계획이 아닌 실제 별도 native 신원·배정·현재 소스·보고서로 확인합니다.':'Independent review requires actual separate native identity, assignment, current source and report evidence.')+'</p>':'')+'<pre>'+esc(JSON.stringify(v,null,2))+'</pre></details></section>';
}

function detailView(task) {
  const act=task.activity||{}, lc=task.lifecycle||{}, reason=task.attention_reason||null, warn=Boolean(reason)||['quiet','stale','worker_missing'].includes(act.health), events=lc.events||[];
  const hs=humanSummary(task);
  const timingInferred=Boolean(lc.lifecycle_inferred), timingIncomplete=Boolean(lc.timing_incomplete);
  const lifecyclePreview=events.length?`${lifecycleEventLabel(events[events.length-1].label)} · ${dateTimeLabel(events[events.length-1].at,true)}`:t('noLifecycle');
  const lifecycleBody=detailLifecycleBody(task);
  const lifecycle=`${rolePolicyPanel(task)}<section class="section detail-section lifecycle-section" id="lifecycle" data-toc-label="${esc(t('lifecycle'))}"><h2>${esc(t('lifecycle'))}</h2>${lifecycleBody}</section>`;
  const passiveAlert=!reason&&warn?`<div class="attention-banner ${['stale','worker_missing'].includes(act.health)?'danger':''}"><strong>${esc(healthLabel(act.health))}</strong><span>${esc(t('lastObservable',{ago:ago(act.last_activity_at),source:act.last_activity_source}))} ${esc(act.health==='worker_missing'?t('workerMissingDetail'):t('quietAdvisory'))}</span></div>`:'';
  const sectionSummaries=task.document?.section_summaries||{};
  const progressBody=`<h3>${esc(t('workNotes'))}</h3><div class="markdown">${markdown(task.document?.notes||task.fields?.메모)}</div><h3>${esc(t('result'))}</h3><div class="markdown">${markdown(task.document?.result||task.fields?.결과)}</div>`;
  const resultSummary=task.document?.result_summary||{};
  const outcomeItems=[resultSummary.achievement_1,resultSummary.achievement_2,resultSummary.achievement_3].map(summaryText).filter(Boolean);
  const outcome=outcomeItems.length||summaryText(resultSummary.verdict)||summaryText(resultSummary.outstanding)||summaryText(resultSummary.user_action)
    ?`<section class="section detail-section outcome-summary" id="outcome-summary" data-toc-label="${esc(state.language==='ko'?'핵심 결과':'Key outcome')}"><h2>${esc(state.language==='ko'?'핵심 결과':'Key outcome')}</h2>${summaryText(resultSummary.verdict)?`<p class="outcome-verdict">${esc(summaryText(resultSummary.verdict))}</p>`:''}${outcomeItems.length?`<ul>${outcomeItems.map(v=>`<li>${esc(v)}</li>`).join('')}</ul>`:''}${summaryText(resultSummary.outstanding)?`<p><strong>${esc(state.language==='ko'?'남은 사항':'Outstanding')}:</strong> ${esc(summaryText(resultSummary.outstanding))}</p>`:''}${summaryText(resultSummary.user_action)?`<p><strong>${esc(state.language==='ko'?'사용자 조치':'User action')}:</strong> ${esc(summaryText(resultSummary.user_action))}</p>`:''}</section>`
    :'';
  const progress=detailDisclosure('progress-result',state.language==='ko'?'상세 결과 및 기술 근거':'Detailed results and evidence',sectionSummaries.progress_result||'',progressBody);
  const verificationValue=task.document?.verification||task.fields?.검증;
  const verificationBody=`<div class="markdown">${markdown(verificationValue)}</div>`;
  const verification=semanticSection('verification',t('verificationDetail'),sectionSummaries.verification,verificationBody);
  const relatedBody=`<div class="relation-groups"><div><h3>${esc(t('dependsOn'))}</h3><div class="relation-list">${relationBadges(task.depends_on,t('dependsOn'))}</div></div><div><h3>${esc(t('related'))}</h3><div class="relation-list">${relationBadges(task.related,t('related'))}</div></div></div>`;
  const related=detailDisclosure('related-work',t('relatedWork'),[...(task.depends_on||[]),...(task.related||[])].join(', '),relatedBody);
  const metricGrid=`<div class="detail-metrics embedded"><div><div class="value live-active">${fmtSec(runningSeconds(task,'active'))}</div><div class="label">${esc(t('activeTime'))}</div></div><div><div class="value live-wait">${fmtSec(runningSeconds(task,'wait'))}</div><div class="label">${esc(t('waitTime'))}</div></div><div><div class="value live-queue">${fmtSec(runningSeconds(task,'queue'))}</div><div class="label">${esc(t('queueTime'))}</div></div><div><div class="value live-lead">${fmtSec(runningSeconds(task,'lead'))}</div><div class="label">${esc(t('leadTime'))}</div></div></div>`;
  const operationsBody=`${metricGrid}<h3>${esc(t('overview'))}</h3><div class="meta-grid">${metaRow(t('registrant'),task.registrant)}${metaRow(t('agent'),task.agent)}${metaRow(t('changeScope'),task.scope)}${metaRow(t('location'),task.archive_month?`archive/${task.archive_month}`:task.location)}${metaRow(t('updated'),dateTimeLabel(updatedAt(task)))}${metaRow(t('completed'),dateTimeLabel(completionAt(task)))}${metaRow(t('activity'),healthLabel(act.health))}${metaRow(t('lastSignal'),act.last_activity_at?ago(act.last_activity_at):'-')}${metaRow(t('signalSource'),act.last_activity_source)}</div><h3>${esc(t('execution'))}</h3><div class="meta-grid">${metaRow(t('runtimeProvider'),task.fields?.RuntimeProvider||'unknown')}${metaRow(t('dispatchStatus'),task.fields?.Dispatch상태||task.fields?.실행상태||'unknown')}${metaRow(t('executionEvidence'),task.fields?.실행근거||'unknown')}${metaRow(t('fallbackEvidence'),task.fields?.Fallback근거||'-')}</div>`;
  const operations=detailDisclosure('operations',t('operationsEvidence'),`${task.agent||'-'} · ${healthLabel(act.health)}`,operationsBody);
  const rawToggle=`<button id="rawToggle" class="raw-toggle ${state.raw?'active':''}">${esc(state.raw?t('rendered'):t('rawMarkdown'))}</button>`;
  const title=esc(titleOf(task)), id=esc(task.id);
  const status=`<span class="status ${esc(task.state)}">${esc(stateLabel(task.state))}</span>`;
  const identity=`<div class="detail-identity-anchor"><div class="detail-identity" aria-hidden="true">${status}<span class="detail-identity-id">${id}</span><span class="detail-identity-title">${title}</span></div></div>`;
  const detailHead=`<div class="detail-head"><div class="detail-head-top"><div class="detail-id">${id}</div>${rawToggle}</div><h1>${title}</h1><div class="detail-status">${status}${task.agent?`<span class="badge">${esc(task.agent)}</span>`:''}<span class="badge">${esc(task.document?.schema||'legacy')}</span>${task.archive_month?`<span class="badge">archive/${esc(task.archive_month)}</span>`:''}</div>${task.source?.label?`<div class="detail-source-row"><span>${esc(t('source'))}</span>${sourceLink(task.source)}</div>`:''}${(task.tags||[]).length?`<div class="detail-tag-row">${(task.tags||[]).map(tag=>tagChip(tag,true)).join('')}</div>`:''}</div>`;
  const rawPanel=`<section class="section raw-markdown-view"><h2>${esc(t('rawMarkdown'))}</h2><pre class="raw">${esc(task.raw_markdown||'')}</pre></section>`;
  const rendered=`${humanSummaryCard(task)}${taskLifecycleSection(task)}${outcome}${backlogWorkerRosterSection(task)}${activityDetailSection(task)}${related}${operations}${passiveAlert}${contractSections(task)}${progress}${verification}`;
  const body=`<div class="detail">${identity}<button class="back" id="backBtn">${esc(t('backToBacklog'))}</button>${detailHead}${state.raw?rawPanel:rendered}</div>`;
  return `<div class="detail-layout ${state.raw?'raw-mode':''}">${body}${state.raw?'':detailToc()}</div>`;
}
// Adjacent page prefetch (prefetchListPages) caches only list summaries.
// Full body data is intentionally fetched for at most a few likely targets,
// never for an entire page of 20-50 tasks.
const taskDetailCache=new Map();
const taskDetailPending=new Map();
// The canonical runtime/lifecycle projection is deliberately separate from
// the fast, read-only Markdown document request.
const taskLiveCache=new Map();
const taskLivePending=new Map();
const TASK_DETAIL_CACHE_MS=12000;
const TASK_DETAIL_CACHE_MAX=8;
let taskDetailCacheGeneration=0;
function taskDetailKey(id,project=state.project,backlog=state.backlog) {
  return JSON.stringify([project,backlog,String(id||'').toUpperCase()]);
}
function invalidateTaskDetailCache() {
  taskDetailCacheGeneration++;
  taskDetailCache.clear();
  taskLiveCache.clear();
}
function cachedTaskDetail(id,project=state.project,backlog=state.backlog) {
  const key=taskDetailKey(id,project,backlog);
  const live=taskLiveCache.get(key);
  if(live && Date.now()-live.at<=TASK_DETAIL_CACHE_MS && live.revision===state.contentRevision)return live.task;
  if(live)taskLiveCache.delete(key);
  const entry=taskDetailCache.get(key);
  if(!entry)return null;
  if(Date.now()-entry.at>TASK_DETAIL_CACHE_MS || entry.revision!==state.contentRevision) {
    taskDetailCache.delete(key);return null;
  }
  // Touch for a bounded, recency-ordered cache.
  taskDetailCache.delete(key);taskDetailCache.set(key,entry);
  return entry.task;
}
function requestTaskDetail(id,project=state.project,backlog=state.backlog) {
  const fresh=cachedTaskDetail(id,project,backlog);
  if(fresh)return Promise.resolve(fresh);
  const key=taskDetailKey(id,project,backlog),pending=taskDetailPending.get(key);
  if(pending&&pending.generation===taskDetailCacheGeneration)return pending.promise;
  const generation=taskDetailCacheGeneration,revision=state.contentRevision;
  const params=new URLSearchParams({project});
  if(backlog)params.set('backlog',backlog);
  params.set('projection','content');
  const promise=(async()=>{
    const timingStarted=taskTimingNow(),timingURL=`/api/tasks/${encodeURIComponent(id)}?${params.toString()}`;
    const response=await fetch(timingURL,{cache:'no-store'});
    if(!response.ok){
      let detail='';try{detail=(await response.json()).error||'';}catch(_){}
      throw new Error(detail||`HTTP ${response.status}`);
    }
    const task=await response.json();
    task.content_timing=recordTaskTiming('content:load',timingURL,timingStarted,response);
    // Late or obsolete prefetches must never poison a newer revision's cache.
    if(generation===taskDetailCacheGeneration&&revision===state.contentRevision){
      taskDetailCache.delete(key);taskDetailCache.set(key,{task,at:Date.now(),revision});
      while(taskDetailCache.size>TASK_DETAIL_CACHE_MAX)taskDetailCache.delete(taskDetailCache.keys().next().value);
    }
    return task;
  })();
  taskDetailPending.set(key,{promise,generation});
  promise.finally(()=>{if(taskDetailPending.get(key)?.promise===promise)taskDetailPending.delete(key);}).catch(()=>{});
  return promise;
}
// Enrich the visible document only AFTER the Markdown has been painted.
// A slow control-tower reconciliation is never in the critical rendering path.
function restoreLiveDetailReadingState(task) {
  state.detailLifecycleError='';
  const opened=typeof document!=='undefined'&&document.querySelectorAll
    ? [...document.querySelectorAll('.detail-layout details[open][id]')].map(node=>node.id) : [];
  const scrollX=typeof window!=='undefined'?window.scrollX:0;
  const scrollY=typeof window!=='undefined'?window.scrollY:0;
  const activeId=typeof document!=='undefined'?document.activeElement?.id:'';
  state.detailTask=task;
  render();
  for(const id of opened){
    const section=document.getElementById?.(id);
    if(section?.tagName==='DETAILS')section.open=true;
  }
  if(typeof requestAnimationFrame==='function'&&typeof window!=='undefined'){
    requestAnimationFrame(()=>{
      window.scrollTo?.({left:scrollX,top:scrollY,behavior:'auto'});
      if(activeId)document.getElementById?.(activeId)?.focus?.({preventScroll:true});
    });
  }
}
// Repaint only the lifecycle section so retries never replace the Markdown,
// reset the reading position, or close unrelated disclosures.
function refreshVisibleLifecycleSection() {
  if(state.raw||!state.detailTask)return;
  const section=typeof document!=='undefined'?document.getElementById?.('lifecycle'):null;
  if(!section)return;
  const rect=section.getBoundingClientRect?.(),oldHeight=rect?.height||0;
  const previousScroll=typeof window!=='undefined'?window.scrollY:0;
  patchLifecycleEvidence(section,state.detailTask);
  if(rect?.bottom<=0&&typeof window!=='undefined'){
    const delta=(section.getBoundingClientRect?.().height||0)-oldHeight;
    if(delta)window.scrollTo?.({left:window.scrollX,top:previousScroll+delta,behavior:'auto'});
  }
}
function retryTaskLifecycle() {
  if(state.view!=='backlog'||!state.detail||!state.detailTask)return;
  state.detailLifecycleError='';
  refreshVisibleLifecycleSection();
  if(state.detailTask.content_only)scheduleTaskLiveEnrichment(state.detail,state.project,state.backlog,{delay:0});
  else {viewedLifecycleLastFetchAt=0;refreshViewedTaskLifecycle(state.project,state.backlog,state.detail).catch(()=>{});}
}
function scheduleTaskLiveEnrichment(id,project=state.project,backlog=state.backlog,options={}) {
  if(state.view!=='backlog'||state.detail!==id||state.project!==project||
    state.backlog!==backlog||!state.detailTask?.content_only||state.detailTask.work_record)return;
  const source=state.detailTask,key=taskDetailKey(id,project,backlog);
  const current=()=>state.view==='backlog'&&state.project===project&&
    state.backlog===backlog&&state.detail===id&&state.detailTask===source;
  const delay=options.delay??60,retries=options.retries??1,pendingRetries=options.pendingRetries??5;
  // Capture revision/generation WHEN the deferred task actually begins.
  // An intervening /api/revision result must not cancel the only scheduled
  // fetch before it has started.
  setTimeout(()=>{
    if(!current())return;
    const revision=state.contentRevision,generation=taskDetailCacheGeneration;
    const cached=taskLiveCache.get(key);
    if(cached&&cached.revision===revision&&Date.now()-cached.at<=TASK_DETAIL_CACHE_MS&&cached.task.raw_markdown===source.raw_markdown){
      state.detailLifecycleError='';
      state.detailTask=cached.task;refreshVisibleLifecycleSection();
      return;
    }
    // Only join a request for this exact visible document AND revision.
    // A slow old request cannot block the new one after a content refresh.
    const previous=taskLivePending.get(key);
    if(previous&&previous.source===source&&previous.revision===revision&&previous.generation===generation)return;
    const entry={source,revision,generation,promise:null};
    const latest=()=>current()&&taskLivePending.get(key)===entry&&
      state.contentRevision===revision&&taskDetailCacheGeneration===generation;
    const params=new URLSearchParams({project,projection:'lifecycle'});
    if(backlog)params.set('backlog',backlog);
    entry.promise=(async()=>{
      try {
        const timingStarted=taskTimingNow(),timingURL=`/api/tasks/${encodeURIComponent(id)}?${params.toString()}`;
        const response=await fetchWithDeadline(timingURL,{cache:'no-store'});
        if(!response.ok)throw new Error(`Lifecycle HTTP ${response.status}`);
        const payload=await response.json();
        const full={...source,...payload,content_only:false};
        if(!latest())return;
        if(payload.snapshot?.trust==='pending'||payload.not_found){
          source.snapshot=payload.snapshot;refreshVisibleLifecycleSection();
          if(pendingRetries>0)setTimeout(()=>{if(current())scheduleTaskLiveEnrichment(id,project,backlog,{delay:0,retries,pendingRetries:pendingRetries-1});},1200);
          else {state.detailLifecycleError='Lifecycle snapshot is not ready; retry to check again';refreshVisibleLifecycleSection();}
          return;
        }
        if(payload.raw_markdown!==undefined&&payload.raw_markdown!==source.raw_markdown) {
          // Never silently replace a document that changed during the scan.
          markContentUpdate('content');
          return;
        }
        taskLiveCache.set(key,{task:full,at:Date.now(),revision});
        while(taskLiveCache.size>TASK_DETAIL_CACHE_MAX)taskLiveCache.delete(taskLiveCache.keys().next().value);
        state.detailLifecycleError='';
        state.detailTask=full;refreshVisibleLifecycleSection();
        recordTaskTiming('lifecycle:first',timingURL,timingStarted,response);
        if(full.snapshot?.trust==='stale')scheduleLifecycleSnapshotCheck(project,backlog,id);
      } catch(error) {
        if(!latest())return;
        if(retries>0) {
          // Bounded automatic retries; do not loop or amplify a failing
          // control-tower endpoint. Keep the readable Markdown on screen.
          setTimeout(()=>{
            if(current())scheduleTaskLiveEnrichment(id,project,backlog,{delay:0,retries:retries-1});
          },1200);
        } else {
          state.detailLifecycleError=String(error?.message||error||'Lifecycle request failed');
          refreshVisibleLifecycleSection();
        }
      } finally {
        if(taskLivePending.get(key)===entry)taskLivePending.delete(key);
      }
    })();
    taskLivePending.set(key,entry);
  },delay);
}
function prefetchTaskDetail(id) {
  if(!id||state.view!=='backlog'||state.detail||!state.project)return;
  if(cachedTaskDetail(id)||taskDetailPending.has(taskDetailKey(id)))return;
  // Keep background detail requests bounded; clicks bypass this limit.
  if(taskDetailPending.size>=1)return;
  requestTaskDetail(id).catch(()=>{}); // Prefetch failures must not produce UI errors.
}
function scheduleTaskDetailPrefetch(query) {
  // One foreground-relevant row, after list paint/adjacent page scheduling.
  // Never prefetch all 20-50 bodies: that would amplify expensive server scans.
  const project=state.project,backlog=state.backlog,id=state.listData?.items?.[0]?.id;
  if(!id)return;
  const run=()=>{
    if(state.project!==project||state.backlog!==backlog||state.view!=='backlog'||state.detail||listQueryString()!==query)return;
    if(typeof document!=='undefined'&&document.visibilityState==='hidden')return;
    prefetchTaskDetail(id);
  };
  if(typeof requestIdleCallback==='function')requestIdleCallback(run,{timeout:1200});
  else if(typeof setTimeout==='function')setTimeout(run,800);
}
async function loadTaskDetail(id) {
  if(!id||!state.project)return;
  const loadStarted=taskTimingNow();
  const targetProject=state.project,targetBacklog=state.backlog,targetID=id;
  const current=()=>state.project===targetProject&&state.backlog===targetBacklog&&state.detail===targetID;
  try {
    const task=await requestTaskDetail(targetID,targetProject,targetBacklog);
    if(!current())return;
    // The fast document is the first visible result. A subsequent read of the
    // runtime ledger can take seconds without holding the document hostage.
    if(state.detailTask!==task||state.loadError){
      state.detailTask=task;
      state.detailLifecycleError='';
      state.loadError='';
      render();
      if(task.content_timing){const painted=()=>{if(current())state.taskLoadTimings=[...(state.taskLoadTimings||[]),{...task.content_timing,phase:'content:first',browser_ms:taskTimingNow()-loadStarted}].slice(-50);};if(typeof requestAnimationFrame==='function')requestAnimationFrame(painted);else painted();}
    }
    scheduleTaskLiveEnrichment(targetID,targetProject,targetBacklog);
    // Only fetch analytics when its independently rendered panel actually exists.
    // Headless detail/prefetch paths must not add network calls or async errors.
    if(typeof document.getElementById==='function' && document.getElementById('activityMetricsBody')) void loadTaskActivity(targetID,targetProject);
  } catch(e) {
    if(!current())return;
    state.detailTask=null;
    state.loadError=String(e?.message||e||'Unknown error');
    render();
  }
}
// A mobile tap can span a list revalidation or a viewport-height resize.
// Replacing #content between pointerdown and the synthesized click detaches
// the tapped row, so the first tap only appears to rearrange the list.
// Keep the visible rows stable until the click settles (or the gesture
// cancels); do not block native scrolling or prefetching.
let taskRowTouchActive=false;
let taskRowDeferredRender=false;
let taskRowDeferredMeasure=false;
let taskRowTouchReleaseTimer=0;
function releaseTaskRowTouch(flush=true) {
  clearTimeout(taskRowTouchReleaseTimer);
  taskRowTouchReleaseTimer=0;
  if(!taskRowTouchActive)return;
  taskRowTouchActive=false;
  const pendingRender=taskRowDeferredRender;
  const pendingMeasure=taskRowDeferredMeasure;
  taskRowDeferredRender=false;
  taskRowDeferredMeasure=false;
  if(!flush || state.view!=='backlog' || state.detail)return;
  if(pendingRender)render();
  if(pendingMeasure)scheduleAutoListPageSize(true);
}
document.addEventListener?.('pointerdown',e=>{
  if(e.pointerType!=='touch' || state.view!=='backlog' || state.detail)return;
  const row=e.target?.closest?.('.task-list .task-row[data-id]');
  if(!row || e.target.closest('a,button,[data-external-source]'))return;
  clearTimeout(taskRowTouchReleaseTimer);
  taskRowTouchActive=true;
},true);
if(typeof window!=='undefined')window.addEventListener?.('pointerup',e=>{
  if(e.pointerType!=='touch' || !taskRowTouchActive)return;
  // Synthetic click follows pointerup. Keep the target mounted until then.
  clearTimeout(taskRowTouchReleaseTimer);
  taskRowTouchReleaseTimer=setTimeout(()=>releaseTaskRowTouch(),400);
},true);
if(typeof window!=='undefined')window.addEventListener?.('pointercancel',e=>{
  if(e.pointerType==='touch')releaseTaskRowTouch();
},true);

function openTask(id) {
  if (!id) return;
  releaseTaskRowTouch(false);
  state.detail=id; state.detailTask=cachedTaskDetail(id); state.detailLifecycleError=''; state.loadError=''; state.raw=false; state.view='backlog';
  const p=new URLSearchParams(); if(state.project)p.set('project',state.project); if(state.backlog)p.set('backlog',state.backlog); if(state.tagFilters.length)p.set('tags',state.tagFilters.join(',')); history.pushState({},'',`/tasks/${encodeURIComponent(id)}${p.toString()?`?${p.toString()}`:''}`); render(); loadTaskDetail(id);
}
function closeTask() {
  state.detail=null; state.detailTask=null; state.loadError=''; history.pushState({},'',state.view==='backlog'?backlogUrl():`/?view=${state.view}`); render();
  // A direct-link detail page never needed the heavy list before its first paint.
  // Fetch the list only when the user actually returns to it.
  void refreshList();
}
function bindRows() {
  bindBacklogListTools();
  bindBacklogWarnings();
  document.querySelectorAll('[data-id]').forEach(el => el.onclick = e => {
    if(e.target?.closest?.('[data-external-source],[data-backlog-warning]'))return;
    if (el.dataset.rowIndex != null) state.selectedIndex = Number(el.dataset.rowIndex) || 0;
    openTask(el.dataset.id);
  });
  // Desktop hover/keyboard focus and mobile touch intent share one pending
  // request with the eventual click; only focused rows receive full bodies.
  document.querySelectorAll('.task-list .task-row[data-id]').forEach(el=>{
    el.addEventListener('pointerenter',e=>{if(e.pointerType!=='touch')prefetchTaskDetail(el.dataset.id);},{passive:true});
    el.addEventListener('focusin',()=>prefetchTaskDetail(el.dataset.id));
    el.addEventListener('touchstart',()=>prefetchTaskDetail(el.dataset.id),{passive:true});
  });
  document.querySelectorAll('[data-status-filter]').forEach(b=>b.addEventListener('click',()=>setStatusFilter(b.dataset.statusFilter)));
  document.querySelectorAll('[data-tag-filter]').forEach(b=>b.addEventListener('click',e=>{e.stopPropagation();setTagFilter(b.dataset.tagFilter)}));
  $('#tagExploreBtn')?.addEventListener('click',()=>{state.tagExplorerOpen=!state.tagExplorerOpen;render()});
  $('#tagClearBtn')?.addEventListener('click',clearTagFilters);
  $('#listSort')?.addEventListener('change', e => { state.listSort=e.target.value; state.listPage=1; state.selectedIndex=0; localStorage.setItem('task-mecca-list-sort-v2',state.listSort); refreshList(); });
  $('#listPageSize')?.addEventListener('change', e => {
    const value=e.target.value;
    state.listPage=1; state.selectedIndex=0;
    if(value==='auto'){
      state.listPageMode='auto';
      localStorage.setItem('task-mecca-list-page-mode-v1','auto');
    } else {
      state.listPageMode='manual';
      state.listPageSize=Number(value)||20;
      localStorage.setItem('task-mecca-list-page-mode-v1','manual');
      localStorage.setItem('task-mecca-list-page-size',String(state.listPageSize));
    }
    refreshList();
  });
  $('#prevPage')?.addEventListener('click', () => changeListPage(-1));
  $('#nextPage')?.addEventListener('click', () => changeListPage(1));
}
function changeListPage(delta) {
  if (state.view !== 'backlog') return;
  const info=pageInfo(), next=Math.min(info.pages,Math.max(1,state.listPage+delta));
  if (next===state.listPage) return;
  state.listPage=next; state.selectedIndex=0; refreshList(); window.scrollTo({top:0,behavior:'smooth'});
}
function highlightSelection(index) {
  const rows=[...document.querySelectorAll('.task-row[data-row-index]')];
  if (!rows.length) return;
  state.selectedIndex=Math.max(0,Math.min(index,rows.length-1));
  rows.forEach((el,i)=>el.classList.toggle('keyboard-selected',i===state.selectedIndex));
  rows[state.selectedIndex]?.scrollIntoView({block:'nearest'});
}
function selectedRowId() {
  const rows=[...document.querySelectorAll('.task-row[data-row-index]')];
  return rows[state.selectedIndex]?.dataset.id || rows[0]?.dataset.id || '';
}

let autoPageMeasureRaf = 0;
let autoPageMeasureContext = '';
let autoPageRowHeightBudget = 0;
function measuredTaskRowHeight() {
  const rows=[...document.querySelectorAll('.task-list .task-row')].slice(0,5);
  const heights=rows.map(r=>r.getBoundingClientRect().height).filter(h=>Number.isFinite(h)&&h>20).sort((a,b)=>a-b);
  if(!heights.length)return 66;
  return heights[Math.floor(heights.length/2)];
}
function updateAutoListPageSize(force=false) {
  if(state.listPageMode!=='auto'||state.view!=='backlog'||state.detail)return;
  if(taskRowTouchActive){taskRowDeferredMeasure=true;return;}
  // Never size from provisional file-only rows or an in-flight revalidation:
  // the following canonical render may add status summaries and taller rows.
  if(!state.listData||state.listData.pending_reconciliation||state.listRevalidating)return;
  const list=document.querySelector('.task-list');
  if(!list)return;
  const shortcut=document.querySelector('.shortcut-bar');
  const shortcutHeight=shortcut?.getBoundingClientRect().height||28;
  const listTopAtPageTop=list.getBoundingClientRect().top+window.scrollY;
  const available=Math.max(0,window.innerHeight-listTopAtPageTop-shortcutHeight-12);
  // Initial row heights can fluctuate as file-only and canonical projections
  // paint. Never increase the row-height estimate within the same project,
  // filter and viewport context: pagination itself must not make the measured
  // page capacity alternate between two values.
  const measureContext=JSON.stringify([state.project,state.backlog,state.statusFilters,
    state.tagFilters,state.query,state.listSort,window.innerWidth]);
  if(measureContext!==autoPageMeasureContext){
    autoPageMeasureContext=measureContext;
    autoPageRowHeightBudget=0;
  }
  autoPageRowHeightBudget=Math.max(autoPageRowHeightBudget,measuredTaskRowHeight());
  const next=Math.max(1,Math.min(50,Math.floor(available/Math.max(1,autoPageRowHeightBudget))));
  if(next===state.autoListPageSize)return;
  const oldSize=Math.max(1,state.autoListPageSize||1);
  const firstIndex=(Math.max(1,state.listPage)-1)*oldSize;
  state.autoListPageSize=next;
  state.listPage=Math.floor(firstIndex/next)+1;
  state.selectedIndex=0;
  if(state.listData && !state.pendingContentUpdate)refreshList();
}
function scheduleAutoListPageSize(force=false) {
  if(state.listPageMode!=='auto')return;
  cancelAnimationFrame(autoPageMeasureRaf);
  autoPageMeasureRaf=requestAnimationFrame(()=>requestAnimationFrame(()=>updateAutoListPageSize(force)));
}

// Observe ONLY the toolbar and notification region above the list. Watching
// .main or #content also watches the list itself: changing page_size changes
// its height and retriggers a ResizeObserver → refreshList feedback loop.
let autoPageLayoutObserver = null;
function observeAutoListLayout() {
  if(typeof ResizeObserver==='undefined'||autoPageLayoutObserver)return;
  autoPageLayoutObserver=new ResizeObserver(()=>scheduleAutoListPageSize(true));
  for(const selector of ['.topbar','#userAttention']){
    const node=document.querySelector(selector);
    if(node)autoPageLayoutObserver.observe(node);
  }
}
if(document.readyState==='loading'){
  document.addEventListener('DOMContentLoaded',observeAutoListLayout,{once:true});
}else{
  observeAutoListLayout();
}

function applySidebarState() {
  state.sidebarCollapsed=state.sidebarMode!=='expanded';
  const shell=document.querySelector('.app-shell');
  shell?.classList.toggle('sidebar-collapsed',state.sidebarCollapsed);
  shell?.classList.toggle('sidebar-peek',state.sidebarMode==='auto' && state.sidebarPeek);
  shell?.setAttribute('data-sidebar-mode',state.sidebarMode);
  const isMobile=window.matchMedia('(max-width:680px)').matches;
  const mobileOpen=isMobile && state.mobileNavOpen;
  shell?.classList.toggle('mobile-nav-open',mobileOpen);
  document.body.classList.toggle('mobile-nav-visible',mobileOpen);
  const scrim=$('#mobileSidebarScrim');
  if(scrim)scrim.hidden=!mobileOpen;
  const panel=$('#mobileSidebarPanel');
  if(panel){
    if(mobileOpen){
      panel.setAttribute('role','dialog');
      panel.setAttribute('aria-modal','true');
      panel.setAttribute('aria-label',state.language==='ko'?'모바일 메뉴':'Mobile navigation');
    }else{
      panel.removeAttribute('role');
      panel.removeAttribute('aria-modal');
      panel.removeAttribute('aria-label');
    }
  }
  const btn=$('#sidebarToggle');
  if(!btn)return;
  if(isMobile){
    btn.textContent=state.mobileNavOpen?'×':'☰';
    btn.title=state.mobileNavOpen?(state.language==='ko'?'메뉴 닫기':'Close menu'):(state.language==='ko'?'메뉴 열기':'Open menu');
    btn.setAttribute('aria-expanded',String(state.mobileNavOpen));
  }else{
    btn.textContent=state.sidebarMode==='expanded'?'‹':'›';
    btn.title=state.sidebarMode==='expanded'?(state.language==='ko'?'최소화 고정':'Pin compact'):(state.language==='ko'?'펼침 고정':'Pin expanded');
    btn.setAttribute('aria-expanded',String(state.sidebarMode==='expanded'||state.sidebarPeek));
  }
  btn.setAttribute('aria-label',btn.title);
}
function setSidebarMode(mode) {
  if(!['auto','expanded','compact'].includes(mode))return;
  state.sidebarMode=mode;
  // When Auto is selected while the pointer or focus is inside the sidebar,
  // keep the temporary overlay open until the user actually leaves.
  const sidebar=$('#sidebar');
  state.sidebarPeek=mode==='auto' && Boolean(sidebar?.matches(':hover')||sidebar?.contains(document.activeElement));
  localStorage.setItem('task-mecca-sidebar-mode',mode);
  applySidebarState();
  scheduleAutoListPageSize();
}
function closeMobileNav(restoreFocus=false){
  if(!state.mobileNavOpen)return;
  state.mobileNavOpen=false;
  state.projectMenuOpen=false;
  applySidebarState();
  if(restoreFocus)$('#sidebarToggle')?.focus({preventScroll:true});
}
function toggleSidebar() {
  if(window.matchMedia('(max-width:680px)').matches){
    if(state.mobileNavOpen){
      closeMobileNav();
    }else{
      state.mobileNavOpen=true;
      applySidebarState();
      const panel=$('#mobileSidebarPanel');
      const selected=panel?.querySelector('.nav-item.active');
      (selected||panel?.querySelector('#hubNavBtn')||panel?.querySelector('button'))?.focus({preventScroll:true});
    }
    return;
  }
  setSidebarMode(state.sidebarMode==='expanded'?'compact':'expanded');
}

let notificationSettingsDraft=null;
function render() {
  syncWorkflowTimelineEntry();
  if(taskRowTouchActive && state.view==='backlog' && !state.detail){taskRowDeferredRender=true;return;}
  syncTelegramConnectionWatch();
  const settingsElement=$('#notificationSettingsBody');
  const settingsDraft=settingsElement?.dataset.context===notificationHistoryContext()?preserveNotificationSettings(settingsElement):notificationSettingsDraft?.context===notificationHistoryContext()?notificationSettingsDraft.draft:null;
 renderUserAttention();
  if(document.querySelector('.hub-confirm-overlay'))return;
  if(document.activeElement?.closest?.('#userAttention'))return;
  const hubHistoryFocus=document.activeElement?.id==='hubHistoryToggle';
  const searchFocus=document.activeElement?.id==='search' ? {start:document.activeElement.selectionStart,end:document.activeElement.selectionEnd} : null;
  nav(); translateChrome(); renderAccess(); applySidebarState(); updateNotificationIndicator(); updateTelegramSetupNavIndicator(); renderGlobalUpdateIndicator(); renderContentUpdatePrompt(); renderReleaseUnreadPrompt();
  const c=$('#content'), data=currentProjectData();
  disposeDetailIdentity?.();
  disposeDetailIdentity=null;
  if(state.view==='preview'){
    c.innerHTML=previewBuildsView();bindPreviewBuildsActions();return;
  }
  if(state.view==='release-notes'){
    c.innerHTML=releaseNotesView();
    bindReleaseNotesActions();
    renderReleaseNoteModal();
    return;
  }
  const manualReady=state.view==='manual'||state.view==='notifications'||state.view==='issues'||state.view==='storage';
  const snapshotView=['workload','attention'].includes(state.view);
  const viewDataReady=manualReady || (snapshotView ? Boolean(state.snapshot) : Boolean(data));
  if (!viewDataReady && !state.detailTask) {
    if (state.view === 'hub' && state.hub) {
      c.innerHTML=telegramSetupGuideMarkup(true)+hubView(); bindHubActions();bindTelegramSetupActions(); if(hubHistoryFocus)document.querySelector('#hubHistoryToggle')?.focus({preventScroll:true}); return;
    }
    if (state.loadError) {
      c.innerHTML=`<div class="load-error"><h2>Project dashboard could not be loaded</h2><p><strong>Project</strong> ${esc(state.project||'-')}</p><p>${esc(state.loadError)}</p><div class="project-actions"><button class="action-btn secondary" id="retryProjectBtn">Retry</button><button class="action-btn" id="backToHubBtn">Back to Projects</button></div></div>`;
      $('#retryProjectBtn')?.addEventListener('click',()=>state.detail?loadTaskDetail(state.detail):refresh());
      $('#backToHubBtn')?.addEventListener('click',()=>{state.project='';state.backlog='';state.listData=null;state.snapshot=null;state.view='hub';history.pushState({},'','/?view=hub');render();refresh();});
      return;
    }
    c.innerHTML=`<div class="loading">${esc(projectLoadingText())}</div>`; return;
  }
  const gate=accessBanner()+runtimeHookOnboardingBanner()+diagnosticBanner();
  if (state.detail) {
    const task=state.detailTask;
    if(!task){
      if(state.loadError){
        c.innerHTML=gate+`<div class="load-error"><h2>${esc(t('taskNotFound'))}</h2><p>${esc(state.loadError)}</p><div class="project-actions"><button class="action-btn secondary" id="detailBackBtn">${esc(t('backToBacklog'))}</button><button class="action-btn" id="detailRetryBtn">Retry</button></div></div>`;
        $('#detailBackBtn')?.addEventListener('click',closeTask);
        $('#detailRetryBtn')?.addEventListener('click',()=>{state.loadError='';render();loadTaskDetail(state.detail)});
      } else c.innerHTML=gate+`<div class="loading">${esc(projectLoadingText())}</div>`;
      return;
    }
    c.innerHTML=gate+detailView(task);
    bindDetailIdentity();
    bindActivityDetailControls(task.id,state.project);
    $('#lifecycleRetryBtn')?.addEventListener('click',retryTaskLifecycle);
    $('#backBtn')?.addEventListener('click',closeTask);
    $('#rawToggle')?.addEventListener('click',()=>{
      const scrollY=window.scrollY;
      state.raw=!state.raw;
      render();
      requestAnimationFrame(()=>window.scrollTo({top:scrollY,left:0,behavior:'auto'}));
    });
    bindCopyButtons(); bindMermaidControls(); bindDetailToc(); bindDetailInteractions(); renderMermaidDiagrams();
    return;
  }
  c.innerHTML=(state.view==='hub'?telegramSetupGuideMarkup(true)+hubView():state.view==='storage'?storageManagementView():gate+(state.view==='manual'?manualView():state.view==='notifications'?notificationCenterView():state.view==='workload'?workloadView():state.view==='attention'?attentionView():state.view==='issues'?backlogDiagnosticsView():listView()));
  bindRows(); if(state.view==='hub'){bindHubActions();bindTelegramSetupActions();}else updateTelegramSetupGuideDOM();if(state.view==='storage')bindStorageManagementActions();
  if(searchFocus && state.view==='backlog' && !state.detail){const search=$('#search');search?.focus({preventScroll:true});search?.setSelectionRange(searchFocus.start,searchFocus.end);}
  if(state.view==='hub'&&hubHistoryFocus)document.querySelector('#hubHistoryToggle')?.focus({preventScroll:true});
  document.querySelectorAll('[data-runtime-hook-action]').forEach(button=>{
    button.addEventListener('click',e=>performRuntimeHookAction(e.currentTarget));
  });
  document.querySelectorAll('[data-runtime-hook-trust]').forEach(button=>{
    button.addEventListener('click',()=>toggleRuntimeHookGuide(button.dataset.runtimeHookTrust));
  });
  if(state.view==='workload'){
    if(Date.now()-(activityProjectFetchedAt.get(state.project)||0)>ACTIVITY_PROJECT_REFRESH_MS)void loadActivityProject(state.project);
    bindActivityProjectTasks();
    $('#runtimeHistoryToggle')?.addEventListener('click',()=>toggleRuntimeHistory());
    $('#runtimeStorageToggle')?.addEventListener('click',()=>toggleRuntimeStorage());
    $('#runtimeCleanupBtn')?.addEventListener('click',e=>performRuntimeCleanup(e.currentTarget));
    $('#runtimeRootListToggle')?.addEventListener('click',()=>toggleRuntimeRootList());
    document.querySelectorAll('[data-runtime-root-page]').forEach(button=>{
      button.addEventListener('click',()=>loadRuntimeRootSessions(Number(button.dataset.runtimeRootPage||1)));
    });
    bindWorkloadSessions();
    document.querySelectorAll('[data-runtime-root-cleanup]').forEach(button=>{
      button.addEventListener('click',e=>performRootSessionCleanup(e.currentTarget));
    });
    document.querySelectorAll('.runtime-root-card[data-runtime-root-key]').forEach(details=>{
      details.addEventListener('toggle',()=>{
        if(!details.dataset.runtimeRootKey.startsWith('['))state.runtimeRootDisclosure[details.dataset.runtimeRootKey]=details.open;
      });
    });
    document.querySelectorAll('[data-runtime-history-page]').forEach(button=>{
      button.addEventListener('click',()=>loadRuntimeHistory(Number(button.dataset.runtimeHistoryPage||1)));
    });
    document.querySelectorAll('.runtime-attempt-disclosure[data-runtime-attempt-key]').forEach(details=>{
      details.addEventListener('toggle',()=>{
        state.runtimeAttemptDisclosure[details.dataset.runtimeAttemptKey]=details.open;
      });
    });
    document.querySelectorAll('.runtime-history[data-runtime-history-key]').forEach(details=>{
      details.addEventListener('toggle',()=>{
        state.runtimeTransitionDisclosure[details.dataset.runtimeHistoryKey]=details.open;
      });
    });
  }
  if(state.view==='issues')bindDiagnosticActions();
  if(state.view==='notifications'){
    document.querySelectorAll('[data-center-tab]').forEach(button=>button.addEventListener('click',()=>{const body=$('#notificationSettingsBody');if(body)notificationSettingsDraft={context:notificationHistoryContext(),draft:preserveNotificationSettings(body)};state.notificationCenterTab=button.dataset.centerTab;if(state.notificationCenterTab==='history'&&state.notificationHistoryPage===1)captureHistoryWindow();render();document.querySelector(`[data-center-tab="${state.notificationCenterTab}"]`)?.focus({preventScroll:true});if(state.notificationCenterTab==='history')loadNotificationHistory();}));
    if(state.notificationCenterTab==='settings'){renderNotificationPanel();const body=$('#notificationSettingsBody');if(body){body.dataset.context=notificationHistoryContext();if(settingsDraft)restoreNotificationSettings(body,settingsDraft);}}
    bindNotificationHistoryActions();bindTelegramSetupActions();
  }
  if(state.view==='backlog')scheduleAutoListPageSize(true);
  document.querySelectorAll('[data-manual-tab]').forEach(b=>b.onclick=()=>{state.manualTab=b.dataset.manualTab;render()});
  bindCopyButtons(); bindMermaidControls(); renderMermaidDiagrams();
}

async function loadManual(language = state.language, force = false) {
  if (!force && state.manualByLanguage[language]) return;
  try {
    const r=await fetch(`/api/manual?lang=${encodeURIComponent(language)}`,{cache:'no-store'});
    if(!r.ok)throw new Error(r.status);
    state.manualByLanguage[language]=await r.json();
  } catch(e) {
    state.manualByLanguage[language]={readme:t('manualUnavailable'),session_guide:t('manualUnavailable'),root_prompt:''};
  }
}
let refreshInFlight=null;
let refreshQueued=false;
let hubFetchInFlight=null;
let listRefreshInFlight=null;
let listRefreshQueued=false;
let listRefreshContext='';
let listRefreshAbort=null;

function listNotificationPayload(data) {
  const current={...(data?.attention_items||{})};
  (data?.items||[]).forEach(task=>{current[task.id]=task});
  return {_listSnapshot:true,content_revision:data?.revision,snapshot_at:data?.snapshot_at,backlog_selection:data?.backlog_selection,project_path:data?.project_path,all_items:current,current_task_states:data?.current_task_states,notification_events:data?.notification_events||[],attention:data?.attention||[]};
}

async function refreshHub(force=false) {
  const fresh=state.hub && Date.now()-state.lastHubFetch<60000;
  if(!force && fresh)return state.hub;
  if(hubFetchInFlight)return hubFetchInFlight;
  hubFetchInFlight=(async()=>{
    try {
      const [r, management]=await Promise.all([fetch('/api/hub',{cache:'no-store'}),fetch('/api/hub/projects',{cache:'no-store'})]);
      // A registry read failure is not an empty collection; expose it to
      // the Hub instead of silently replacing a previously known inventory.
      if(!r.ok || !management.ok){
        const failed=!r.ok?r:management;
        let detail='';
        try { detail=String((await failed.json()).error||''); } catch(_){}
        throw new Error(detail||(`Project registry request failed (HTTP ${failed.status})`));
      }
      const hub=await r.json();
      const inventory=await management.json();
      state.hub=hub;
      state.hubManagement=inventory;
      state.lastHubFetch=Date.now();
      return state.hub;
    } finally {
      hubFetchInFlight=null;
    }
  })();
  return hubFetchInFlight;
}

function listQueryString() {
  const params=new URLSearchParams();
  if(state.backlog)params.set('backlog',state.backlog);
  if(state.project)params.set('project',state.project);
  params.set('page',String(Math.max(1,state.listPage||1)));
  params.set('page_size',String(effectiveListPageSize()));
  if(!state.statusFilters.includes('all'))params.set('status',state.statusFilters.join(','));
  if(state.tagFilters.length)params.set('tags',state.tagFilters.join(','));
  if(state.query.trim())params.set('q',state.query.trim());
  params.set('sort',normalizedBacklogSort(state.listSort));
  return params.toString();
}

// Cache rows only. Notification/current-attention snapshots always come from a
// fresh response; cached pages must never resurrect resolved user alerts.
const listPageCaches=new Map();
const listCacheEpochs=new Map();
const listSourceSignatures=new Map();
function invalidateProjectPages(project,keepKey=null){
 for(const [key,cache] of listPageCaches){if(cache.project!==project||key===keepKey)continue;const source=listSourceKey(cache.project,cache.backlog);listCacheEpochs.set(source,listCacheEpoch(source)+1);listPageCaches.delete(key);listSummaryLatest.delete(key);}
}
let listSummarySerial=0;
let listSummaryInFlight=null,listSummaryQueued=false;
const listSummaryObserved=new Map();
const listSummaryLatest=new Map();
function cachedListRows(data,key){const latest=listSummaryLatest.get(key);return latest?{...data,counts:latest.counts,tag_catalog:latest.tag_catalog,access:latest.access}:data;}
function listContextKey(query=listQueryString()) {
 const params=new URLSearchParams(query); params.delete('page');
 for(const field of ['status','tags'])if(params.has(field))params.set(field,params.get(field).split(',').sort().join(','));
 params.sort(); return params.toString();
}
function listSourceKey(project=state.project,backlog=state.backlog){return JSON.stringify([project,backlog]);}
function listCacheEpoch(source=listSourceKey()){return listCacheEpochs.get(source)||0;}
function invalidateListPages(){
 const source=listSourceKey();listCacheEpochs.set(source,listCacheEpoch(source)+1);
 for(const [key,cache] of listPageCaches)if(cache.project===state.project){listPageCaches.delete(key);listSummaryLatest.delete(key);}
}
function pageCache(key,project=state.project,backlog=state.backlog){
 let cache=listPageCaches.get(key);
 if(!cache){cache={project,backlog,pages:new Map(),pending:new Map(),current:1};listPageCaches.set(key,cache);}
 // Bound inactive contexts as well as pages within each context.
 if(listPageCaches.size>12){const oldest=listPageCaches.keys().next().value;if(oldest!==key)listPageCaches.delete(oldest);}
 return cache;
}
function pruneListPages(cache,current,pages){
 cache.current=current;
 for(const page of cache.pages.keys())if(page<1||page>pages||Math.abs(page-current)>1)cache.pages.delete(page);
}
function storeListPage(key,data,epoch,source){
 if(listCacheEpoch(source)!==epoch)return;
 const cache=pageCache(key);const page=Math.max(1,Number(data.page)||1);
 const prior=cache.pages.get(page);
 if(prior && Date.parse(prior.snapshot_at)>Date.parse(data.snapshot_at))return;
 if(data.revision&&cache.revision&&data.revision!==cache.revision)cache.pages.clear();
 if(data.revision)cache.revision=data.revision;
 if(Math.abs(page-cache.current)<=1)cache.pages.set(page,data);
 pruneListPages(cache,cache.current,Math.max(1,Number(data.pages)||1));
}
function prefetchListPages(query,data,epoch,source){
 // A slow foreground list must not trigger two more full control-tower
 // reconciliations. Keep the normal adjacent-page prefetch for fast projects.
 if(state.listLoadSlow)return;
 if(!Number(data.pages)||!Number(data.page_size))return;
 const key=listContextKey(query),cache=pageCache(key);
 const current=Number(data.page)||1,pages=Number(data.pages)||1;
 pruneListPages(cache,current,pages);
 for(const page of [current-1,current+1]){
  if(page<1||page>pages||cache.pages.has(page)||cache.pending.has(page))continue;
  const params=new URLSearchParams(query);params.set('page',String(page));params.set('prefetch','1');
  const promise=(async()=>{try{
   const r=await fetch('/api/backlog/tasks?'+params,{cache:'no-store'});if(!r.ok)return;
   const response=await r.json();
   if(listCacheEpoch(source)!==epoch||listPageCaches.get(key)!==cache)return;
   if(cache.revision&&response.revision!==cache.revision)return;
   storeListPage(key,response,epoch,source);
  }catch(_){}finally{cache.pending.delete(page);}})();cache.pending.set(page,promise);
 }
}
async function refreshListSummary(){
 if(!state.project||state.view!=='backlog'||state.detail)return;
 if(listRefreshInFlight||state.listRevalidating)return;
 if(listSummaryInFlight){listSummaryQueued=true;return listSummaryInFlight;}
 const query=listQueryString(),key=listContextKey(query),source=listSourceKey(),epoch=listCacheEpoch(source),serial=++listSummarySerial;
 listSummaryInFlight=(async()=>{try{
  const r=await fetch('/api/backlog/tasks?'+query+'&projection=summary',{cache:'no-store'});if(!r.ok)return;
  const data=await r.json();
  if(serial!==listSummarySerial||listContextKey()!==key||listCacheEpoch(source)!==epoch||state.view!=='backlog'||state.detail)return;
  const observed=Date.parse(data.snapshot_at)||0;if(observed<(listSummaryObserved.get(key)||0))return;listSummaryObserved.set(key,observed);listSummaryLatest.set(key,data);
  if(state.listData){state.listData={...state.listData,counts:data.counts,tag_catalog:data.tag_catalog,access:data.access};}
  processTaskNotifications(listNotificationPayload(data));
  render();
 }catch(_){}finally{listSummaryInFlight=null;if(listSummaryQueued){listSummaryQueued=false;queueMicrotask(()=>{if(!isLiveBacklogPage())refreshListSummary();});}}})();return listSummaryInFlight;
}
async function refreshList(preserveSelection=false) {
 if(!state.project)return;
 const currentContext=listContextKey();
 // A former project's in-flight fetch must never delay opening a new one.
 // Abort only when the query context changes; same-context refreshes keep
 // their existing coalescing semantics.
 if(listRefreshInFlight && listRefreshContext!==currentContext){
  listRefreshAbort?.abort();
  listRefreshInFlight=null;
  listRefreshAbort=null;
  listRefreshContext='';
  listRefreshQueued=false;
 }
 if(state.listData&&state.listDataContext&&state.listDataContext!==currentContext){state.listData=null;state.listRevalidating=true;if(state.view==='backlog')render();}
 if(listRefreshInFlight){
  const cache=listPageCaches.get(listContextKey()),cached=cache?.pages.get(state.listPage||1);
  if(cached&&!preserveSelection){state.listData=cachedListRows(cached,listContextKey());state.listDataContext=listContextKey();state.listRevalidating=true;if(state.view==='backlog')render();}
  listRefreshQueued=true;return listRefreshInFlight;
 }
 const targetProject=state.project,targetBacklog=state.backlog;
 const targetQuery=listQueryString(),targetView=state.view,targetDetail=state.detail;
 const key=listContextKey(targetQuery),source=listSourceKey(),epoch=listCacheEpoch(source);
 const cache=pageCache(key,targetProject,targetBacklog),requestedPage=Math.max(1,state.listPage||1);
 cache.current=requestedPage;pruneListPages(cache,requestedPage,Infinity);
 const selectedID=preserveSelection?state.listData?.items?.[state.selectedIndex]?.id:null;
 const isCurrent=()=>targetProject===state.project&&targetBacklog===state.backlog&&targetQuery===listQueryString()&&targetView===state.view&&targetDetail===state.detail&&listCacheEpoch(source)===epoch&&listPageCaches.get(key)===cache;
 const cached=cache.pages.get(requestedPage);
 if(cached && !preserveSelection){state.listData=cachedListRows(cached,listContextKey());state.listDataContext=listContextKey();state.listRevalidating=true;state.loadError='';if(state.view==='backlog')render();}
 const controller=new AbortController();
 const listRequestStartedAt=Date.now();
 let reconciled=false;
 // First paint is strictly a read-only FILE snapshot. Runtime health, ready/
 // blocked and notification counts are explicitly pending, not guessed.
 // Keep the authoritative request running; it replaces every provisional row.
 if(!cached&&!state.listData&&!state.detail&&state.statusFilters.includes('all')){
   const fastParams=new URLSearchParams(targetQuery);
   fastParams.set('projection','initial');
   void (async()=>{try{
     const response=await fetch('/api/backlog/tasks?'+fastParams.toString(),{cache:'no-store',signal:controller.signal});
     if(!response.ok)return;
     const first=await response.json();
     if(reconciled||!isCurrent()||state.listData||!first.pending_reconciliation)return;
     state.listData=first;state.listDataContext=key;state.listRevalidating=true;
     state.loadError='';state.lastFetch=Date.now();
     if(state.view==='backlog')render();
   }catch(_){/* Authoritative request still reports the real error. */}})();
 }
 listRefreshAbort=controller;listRefreshContext=key;
 const request=(async()=>{try{
  const r=await fetchWithDeadline('/api/backlog/tasks?'+targetQuery,{cache:'no-store',signal:controller.signal},60000);
  if(!r.ok){let detail='';try{detail=(await r.json()).error||'';}catch(_){}throw new Error(detail||`HTTP ${r.status}`);}
  const data=await r.json();reconciled=true;if(!isCurrent())return;
  state.listLoadSlow=Date.now()-listRequestStartedAt>2000;
  cache.current=Math.max(1,Number(data.page)||1);storeListPage(key,data,epoch,source);
  // A summary request has counts/attention but *no list rows*. Its newer
  // timestamp alone must never cause a full, valid row response to be
  // discarded. Retry only when it proves the rows really belong to a
  // different content/signal revision.
  const observed=Date.parse(data.snapshot_at)||0;
  const newerSummary=listSummaryLatest.get(key);
  const summaryIsAhead=Boolean(newerSummary && observed<(listSummaryObserved.get(key)||0));
  const differentRevision=summaryIsAhead &&
    (newerSummary.revision!==data.revision || newerSummary.signal_revision!==data.signal_revision);
  if(differentRevision){listRefreshQueued=true;return;}
  if(!summaryIsAhead) {
    listSummaryObserved.set(key,observed);
    listSummaryLatest.set(key,data);
  }
  state.listData=summaryIsAhead?cachedListRows(data,key):data;
  state.listDataContext=key;state.listRevalidating=false;
  const selectedIndex=(data.items||[]).findIndex(task=>task.id===selectedID);if(selectedIndex>=0)state.selectedIndex=selectedIndex;
  state.loadError='';state.lastFetch=Date.now();state.listPage=Math.max(1,Number(data.page)||1);
  acceptContentRevision(data.revision||state.contentRevision,null,data.signal_revision||'');
  processTaskNotifications(listNotificationPayload(data));
  // First direct backlog entry must connect after its actual backlog folder
  // is resolved. Otherwise no SSE callback can request a live list refresh.
  if(targetView==='backlog' && !targetDetail)ensureAttentionStream();
  const candidates=data.backlog_selection?.candidates||[];
  if(state.backlog&& !candidates.some(x=>x.path===state.backlog)){state.backlog='';localStorage.removeItem('task-mecca-backlog-folder');}
  $('#connectionDot').style.background='var(--ok)';if(state.view==='backlog')render();
  // Start adjacent requests only after the foreground rows have rendered.
  const acceptedQuery=listQueryString();
  requestAnimationFrame(()=>requestAnimationFrame(()=>{if(targetProject===state.project&&targetBacklog===state.backlog&&acceptedQuery===listQueryString()&&targetView===state.view&&targetDetail===state.detail&&listCacheEpoch(source)===epoch&&listPageCaches.get(key)===cache){if(!state.listLoadSlow){prefetchListPages(acceptedQuery,data,epoch,source);scheduleTaskDetailPrefetch(acceptedQuery);}}}));
 }catch(e){if(!isCurrent())return;state.listRevalidating=false;state.loadError=String(e?.message||e||'Unknown error');$('#connectionDot').style.background='var(--danger)';if(state.listData?.pending_reconciliation)state.listData=null;if(!state.listData)render();}
 finally{
  reconciled=true;
  // A canceled earlier request must not clear or queue over a newer one.
  if(listRefreshInFlight===request){
   listRefreshInFlight=null;listRefreshAbort=null;listRefreshContext='';
   if(listRefreshQueued){listRefreshQueued=false;queueMicrotask(()=>refreshList());}
  }
 }})();
 listRefreshInFlight=request;
 return request;
}

function closeAttentionStream() {
  if(state.eventSource){ try{state.eventSource.close()}catch(_){} }
  state.eventSource=null;
  state.eventStreamKey='';
}

function attentionPayloadRevision(payload) {
  const parts=[];
  (payload?.attention||[]).forEach(row=>parts.push(['a',row.id,row.type,row.health,row.runtime_state,row.last_activity_at,row.title,row.message,row.resume_condition].map(x=>String(x??'')).join('|')));
  // Durable delivery events do not change backlog content; only attention semantics do.
  parts.sort();
  return parts.join('\n');
}

function ensureAttentionStream() {
  if(!state.project||typeof EventSource==='undefined')return;
  const params=new URLSearchParams();
  params.set('project',state.project);
  const requestedKey=state.project+'|'+state.backlog;
  const sourceBacklog=state.backlog||state.attentionScopes[requestedKey];
  if(!sourceBacklog)return;
  params.set('backlog',sourceBacklog);
  const key=requestedKey+'|'+sourceBacklog;
  if(state.eventSource&&state.eventStreamKey===key&&state.eventSource.readyState!==EventSource.CLOSED)return;
  closeAttentionStream();
  if(state.attentionRevisionKey!==key){
    state.attentionRevisionKey=key;
    state.attentionRevision='';
  }
  const source=new EventSource('/api/events?'+params.toString());
  state.eventSource=source;
  state.eventStreamKey=key;
  source.addEventListener('attention',event=>{
    if(state.eventStreamKey!==key||state.project+'|'+state.backlog!==requestedKey||(state.backlog||state.attentionScopes[requestedKey])!==sourceBacklog)return;
    let payload=null;
    try{payload=JSON.parse(event.data)}catch(_){return}
    processTaskNotifications({...payload,backlog_selection:{...payload.backlog_selection,selected:sourceBacklog}});
    const nextRevision=attentionPayloadRevision(payload);
    const changed=Boolean(state.attentionRevision && nextRevision!==state.attentionRevision);
    state.attentionRevision=nextRevision;
    const count=(payload.attention||[]).length;
    const badge=$('#attentionCount');
    if(badge)badge.textContent=count||'';
    if(changed){
      if(state.view==='backlog')markContentUpdate('runtime');
      else queueMicrotask(()=>refresh());
    }
  });
}

async function refreshOnce() {
  const targetProject=state.project;
  const targetView=state.view;
 const targetBacklog=state.backlog;
  const params=new URLSearchParams();
  if(state.backlog)params.set('backlog',state.backlog);
  if(targetProject)params.set('project',targetProject);
  const qs=params.toString()?`?${params}`:'';

  if(targetView==='preview'){
    closeAttentionStream();await refreshPreviewData();return;
  }
  if(targetView==='release-notes'){
    closeAttentionStream();
    await loadReleaseNotes(!state.releaseNotesLoaded);
    if(state.view==='release-notes')render();
    return;
  }

  if(targetView==='storage'){
    closeAttentionStream();await loadStorageManagement(true);return;
  }
  if(targetView==='hub'){
    closeAttentionStream();
    try {
      await refreshHub(true);
      if(state.view!=='hub')return;
      state.snapshot=null;
      state.listData=null;
      state.loadError='';
      $('#connectionDot').style.background='var(--ok)';
      render();
    } catch(e) {
      if(state.view!=='hub')return;
      state.snapshot=null;
      state.listData=null;
      state.loadError=String(e?.message||e||'Unknown error');
      $('#connectionDot').style.background='var(--danger)';
      render();
    }
    return;
  }

  if(targetView==='workload')await loadWorkloadSessions();

  if(targetView==='backlog'){
    // Deep links and reloads must show the selected Markdown before any
    // unrelated list/control-tower reconciliation can run.
    if(state.detail){
      await loadTaskDetail(state.detail);
      if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
      void checkContentRevision(true);
      return;
    }
    refreshHub(false).catch(()=>{});
    await refreshList();
    if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
    await checkContentRevision(true);
    return;
  }

  refreshHub(false).catch(()=>{});

  if(targetView==='notifications'){
    closeAttentionStream();
    await loadProjectNotificationSettings();
    await loadTelegramStatus();
    await loadNotificationHistory();
    if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
    state.loadError=state.projectNotificationSettingsError;
    if(!state.loadError)$('#connectionDot').style.background='var(--ok)';
    render();
    return;
  }

  if(targetView==='manual'){
    await loadManual(state.language);
    if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
    state.loadError='';
    $('#connectionDot').style.background='var(--ok)';
    ensureAttentionStream();
    render();
    return;
  }

  if(targetView==='notifications'){loadNotificationHistory();render();return;}
  if(targetView==='issues'){await refreshDiagnostics(targetProject,targetBacklog);return;}

  const viewEndpoint={
    workload:'/api/workload',
    attention:'/api/attention',
    issues:'/api/issues',
  }[targetView];

  if(!viewEndpoint){
    render();
    return;
  }

  try {
    const r=await fetch(viewEndpoint+qs,{cache:'no-store'});
    if(!r.ok){
      let detail='';
      try { const body=await r.json(); detail=body.error||''; } catch(_) {}
      throw new Error(detail||`HTTP ${r.status}`);
    }
    const snapshot=await r.json();
    if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
    state.snapshot=snapshot;
    if(targetView==='attention')processTaskNotifications(snapshot);
    state.loadError='';
    state.lastFetch=Date.now();
    const candidates=snapshot?.backlog_selection?.candidates||[];
    if(state.backlog && candidates.length && !candidates.some(c=>c.path===state.backlog)){
      state.backlog='';
      localStorage.removeItem('task-mecca-backlog-folder');
    }
    $('#connectionDot').style.background='var(--ok)';
    ensureAttentionStream();
    render();
  } catch(e) {
    if(targetProject!==state.project || targetBacklog!==state.backlog || state.view!==targetView)return;
    state.snapshot=null;
    state.loadError=String(e?.message||e||'Unknown error');
    $('#connectionDot').style.background='var(--danger)';
    $('#snapshotAge').textContent=t('disconnected');
    render();
  }
}

async function refresh() {
  if(refreshInFlight){
    refreshQueued=true;
    return refreshInFlight;
  }
  refreshInFlight=refreshOnce();
  try {
    await refreshInFlight;
  } finally {
    refreshInFlight=null;
    if(refreshQueued){
      refreshQueued=false;
      queueMicrotask(()=>refresh());
    }
  }
}
function route(fromPop=false) {
  if(fromPop&&state.telegramSetupBootShown)state.telegramSetupBootPending=false;
 const previousAttentionContext=state.project+'|'+state.backlog;
  const previousDetail=state.detail;
  const previousProject=state.project;
  const m=location.pathname.match(/^\/tasks\/([^/]+)/);
  state.detail=m?decodeURIComponent(m[1]).toUpperCase():null;
  if(previousDetail!==state.detail)state.detailTask=null;
  state.loadError='';
  const p=new URLSearchParams(location.search);
  state.project=p.get('project')||'';
  if(previousProject!==state.project){
    state.contentRevision='';
    state.signalRevision='';
    state.pendingObservedRevision='';
    state.pendingContentUpdate=false;
    state.pendingContentReason='';
    state.runtimeHistoryOpen=false;
    state.runtimeHistoryLoading=false;
    state.runtimeHistoryError='';
    state.runtimeHistory={items:[],page:1,page_size:20,total:0,total_pages:0,retention:{}};
    state.runtimeAttemptDisclosure={};
    state.runtimeTransitionDisclosure={};
    state.runtimeStorageOpen=false;
    state.runtimeStorageLoading=false;
    state.runtimeStorageError='';
    state.runtimeStorage=null;
    state.runtimeRootDisclosure={};
    state.runtimeRootListOpen=false;
    state.runtimeRootListLoading=false;
    state.runtimeRootListError='';
    state.runtimeRootList={items:[],page:1,page_size:10,total:0,total_pages:0,counts:{}};
    state.runtimeHookStatus=null;
    state.runtimeHookStatusLoading=false;
    if(state.project){
      queueMicrotask(()=>refreshVersionInfo(false));
      queueMicrotask(()=>loadRuntimeHookStatus(false));
    }
  }
  if(state.project){
    state.lastProject=state.project;
    localStorage.setItem('task-mecca-last-project',state.project);
    ensureOpenProject(state.project);
  }
  if (!state.detail) {
    state.view=p.get('view')||(state.project?'backlog':'hub');
    if(state.view==='attention')state.view='notifications';
    if(state.view==='hub'||state.view==='storage'||state.view==='release-notes'||state.view==='preview') state.project='';
    if (state.view === 'backlog') {
      const legacy=p.get('state');
      const raw=p.get('filter');
      const allowed=['ready','doing','hold','blocked','done'];
      if (legacy && legacy !== 'all') state.statusFilters=allowed.includes(legacy)?[legacy]:['all'];
      else if (raw) {
        const picked=raw.split(',').map(x=>x.trim()).filter(x=>allowed.includes(x));
        state.statusFilters=picked.length?picked:['all'];
      } else state.statusFilters=['all'];
      const rawTags=p.get('tags')||'';
      state.tagFilters=rawTags.split(',').map(x=>x.trim()).filter(Boolean);
    }
  } else {
    state.view='backlog';
    const rawTags=p.get('tags')||'';
    state.tagFilters=rawTags.split(',').map(x=>x.trim()).filter(Boolean);
  }
  if(previousAttentionContext!==state.project+'|'+state.backlog)clearCurrentUserAttention();
 render();
  if(fromPop&&state.view==='storage')queueMicrotask(()=>loadStorageManagement(true));
  if(fromPop&&state.project&&state.view==='backlog'){
    queueMicrotask(()=>{
      if(state.detail)loadTaskDetail(state.detail);
      else {refreshList();ensureAttentionStream();}
    });
  }
}
function renderLanguagePicker() {
  const picker=$('#languagePicker');
  if (!picker) return;
  picker.innerHTML=Object.entries(LANGUAGES).map(([code,meta])=>`<option value="${esc(code)}" ${state.language===code?'selected':''}>${esc(meta.label)}</option>`).join('');
  const label=$('#languageLabel'); if(label) label.textContent=t('language');
}
function translateChrome() {
  document.documentElement.lang=state.language;
  const search=$('#search'); if(search) search.placeholder=t('searchPlaceholder');
  const backlogLabel=$('#backlogLabel'); if(backlogLabel) backlogLabel.textContent=t('backlogFolder');
  const backlogPicker=$('#backlogPicker'); if(backlogPicker){backlogPicker.setAttribute('aria-label',t('selectBacklog')); backlogPicker.closest('.backlog-picker')?.setAttribute('title',t('selectBacklog'));}
  const languagePicker=$('#languagePicker'); if(languagePicker) languagePicker.setAttribute('aria-label',t('language'));
  const brandSub=document.querySelector('.brand-copy small'); if(brandSub) brandSub.textContent=t('observatory');
  const ops=$('#operationsLabel'); if(ops) ops.textContent=t('operations').toUpperCase();
  const help=$('#helpLabel'); if(help) help.textContent=t('help').toUpperCase();
  const pairs=[['#workloadText','workload'],['#attentionText','attention'],['#issuesText','issues'],['#projectNotificationsText','projectNotifications'],['#terminalText','terminal'],['#manualText','manual'],['#releaseNotesText','releaseNotes']];
  pairs.forEach(([sel,key])=>{const el=$(sel);if(el)el.textContent=t(key)});
  [['[data-view="workload"]','workload'],['[data-view="attention"]','attention'],['[data-view="issues"]','issues'],['[data-view="notifications"]','projectNotifications'],['#terminalNavBtn','terminal'],['[data-view="manual"]','manual'],['[data-view="release-notes"]','releaseNotes']].forEach(([sel,key])=>{const el=document.querySelector(sel);if(el)el.title=t(key)});
  const centerNav=$('#projectNotificationsNav');if(centerNav)centerNav.setAttribute('aria-label',t('notificationCenter'));
  const sideBtn=$('#sidebarToggle');if(sideBtn){sideBtn.setAttribute('aria-label',state.sidebarCollapsed?t('expandSidebar'):t('collapseSidebar'));sideBtn.title=state.sidebarCollapsed?t('expandSidebar'):t('collapseSidebar')}
  const refresh=$('#refreshBtn'); if(refresh){refresh.title=t('refreshWithUpdates');refresh.setAttribute('aria-label',t('refreshWithUpdates'));}
  const themeGroup=document.querySelector('.theme-switcher'); if(themeGroup){themeGroup.setAttribute('aria-label',t('theme'));themeGroup.title=t('theme');}
  const palette=$('#palettePicker');if(palette){palette.value=state.palette;palette.setAttribute('aria-label',t('theme'));palette.closest('.palette-picker')?.setAttribute('title',t('theme'));}
  document.querySelectorAll('[data-theme-choice]').forEach(btn=>{const key={system:'themeSystem',light:'themeLight',dark:'themeDark'}[btn.dataset.themeChoice];const titleKey={system:'followSystemTheme',light:'useLightTheme',dark:'useDarkTheme'}[btn.dataset.themeChoice];if(key)btn.textContent=t(key);if(titleKey)btn.title=t(titleKey)});
  const sb=$('#shortcutBar'); if(sb) sb.innerHTML=`<span><kbd>↑</kbd><kbd>↓</kbd> ${esc(t('move'))}</span><span><kbd>Enter</kbd>/<kbd>→</kbd> ${esc(t('open'))}</span><span><kbd>←</kbd>/<kbd>Esc</kbd> ${esc(t('back'))}</span><span><kbd>/</kbd> ${esc(t('search'))}</span><span><kbd>PgUp</kbd>/<kbd>PgDn</kbd> ${esc(t('page'))}</span><span><kbd>1–9</kbd> ${esc(t('projectShortcut'))}</span><span><kbd>[</kbd>/<kbd>]</kbd> ${esc(t('projectCycleShort'))}</span>`;
  renderLanguagePicker();
  window.TaskMeccaSelectUI?.sync();
}
async function setLanguage(value) {
  const next=LANGUAGES[value]?value:'en';
  if(next===state.language){ translateChrome(); return; }
  state.language=next;
  localStorage.setItem('task-mecca-language',next);
  await loadManual(next);
  translateChrome();
  render();
  renderReleaseNoteModal();
  renderReleaseUnreadPrompt();
  await refreshOperations();
  if(document.querySelector('.mermaid-wrap')) renderMermaidDiagrams(true);
}

function syncThemeBrowserChrome() {
  const effective=effectiveTheme(),mecca=state.palette==='mecca';
  const background=mecca
    ?(effective==='dark'?'#0a0e1b':'#f7f3f8')
    :(effective==='dark'?'#111318':'#f7f8fa');
  document.documentElement.style.colorScheme=effective;
  // The inline background only protects the first paint. Once app.js is
  // loaded, stylesheet colors and the body gradient take over.
  document.documentElement.style.removeProperty('background-color');
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content',background);
}
function applyPalette(value) {
  state.palette=['mecca','slate'].includes(value)?value:'mecca';
  document.documentElement.dataset.palette=state.palette;
  localStorage.setItem('task-mecca-palette',state.palette);
  syncThemeBrowserChrome();
  const picker=$('#palettePicker');if(picker)picker.value=state.palette;
  window.TaskMeccaSelectUI?.sync();
  if (document.querySelector('.mermaid-wrap')) renderMermaidDiagrams(true);
}

function applyTheme(value) {
  state.theme=['system','light','dark'].includes(value)?value:'dark';
  document.documentElement.dataset.theme=effectiveTheme();
  document.documentElement.dataset.themePreference=state.theme;
  localStorage.setItem('task-mecca-theme',state.theme);
  syncThemeBrowserChrome();
  document.querySelectorAll('[data-theme-choice]').forEach(b=>{b.classList.toggle('active',b.dataset.themeChoice===state.theme);b.setAttribute('aria-pressed',b.dataset.themeChoice===state.theme?'true':'false')});
  if (document.querySelector('.mermaid-wrap')) renderMermaidDiagrams(true);
}
function workflowSessionDisplayDetail(row,ko){
 const p=row?.session_display;if(!p?.name_verified)return '';
 const support=({unsupported:['이 역할의 컨텍스트 수집은 지원하지 않습니다.','Context collection is unsupported for this role.'],not_collected:['컨텍스트를 수집하지 않았습니다.','Context was not collected.'],supported:['컨텍스트 수집 지원 · 실제 관측과 별도','Context collection supported; separate from actual observation']})[p.context_support]?.[ko?0:1]||workflowText(ko,'컨텍스트 수집 상태 미확인','Context collection status unknown');
 return '<details class="workflow-session-display"><summary>'+esc(workflowText(ko,'세션 표시 근거','Session display evidence'))+'</summary><p>'+esc(p.official_name+' · '+p.name_source+' · '+p.name_observed_at)+'</p><p>'+esc(support)+'</p><pre>'+esc(JSON.stringify({native_id:p.native_id,attempt_id:p.attempt_id,session_generation:p.session_generation,name_evidence:p.name_evidence},null,2))+'</pre></details>';
}


translateChrome();
applyPalette(state.palette);
applyTheme(state.theme);
document.querySelectorAll('[data-theme-choice]').forEach(b=>b.addEventListener('click',()=>applyTheme(b.dataset.themeChoice)));
$('#palettePicker')?.addEventListener('change',e=>applyPalette(e.target.value));
window.matchMedia?.('(prefers-color-scheme: dark)').addEventListener?.('change',()=>{if(state.theme==='system'){document.documentElement.dataset.theme=effectiveTheme();syncThemeBrowserChrome();renderMermaidDiagrams(true)}});
$('#languagePicker').addEventListener('change',e=>setLanguage(e.target.value));
let searchRefreshTimer=0;
function bindBacklogListTools() {
  if(state.view!=='backlog'||state.detail)return;
  renderBacklogPicker();
  $('#backlogPicker')?.addEventListener('change',e=>{
  const value=e.target.value;
  if(value===state.backlog)return;
  invalidateTaskDetailCache();
  state.backlog=value;
  state.contentRevision='';
  state.signalRevision='';
  state.pendingObservedRevision='';
  state.pendingContentUpdate=false;
  state.pendingContentReason='';
  if(value)localStorage.setItem('task-mecca-backlog-folder',value);else localStorage.removeItem('task-mecca-backlog-folder');
  state.detail=null;state.listPage=1;state.selectedIndex=0;refresh();
});
  $('#search')?.addEventListener('input',e=>{
  state.query=e.target.value; state.detail=null; state.detailTask=null; state.listPage=1; state.selectedIndex=0;
  clearTimeout(searchRefreshTimer);
  searchRefreshTimer=setTimeout(()=>{if(state.view==='backlog'&&!state.detail)refreshList();},180);
});
}
$('#refreshBtn').onclick=refreshAndCheckUpdates;
$('#notificationBtn')?.addEventListener('click',()=>{state.notificationCenterTab='settings';navigate(null,'notifications');});
document.addEventListener('click',e=>{const panel=$('#notificationPanel');if(panel?.classList.contains('open')&&!panel.contains(e.target)&&!$('#notificationBtn')?.contains(e.target))panel.classList.remove('open')});
$('#sidebarToggle').onclick=toggleSidebar;
$('#mobileSidebarScrim')?.addEventListener('click',()=>closeMobileNav(true));
$('#sidebar')?.addEventListener('click',event=>{
  if(!window.matchMedia('(max-width:680px)').matches)return;
  const item=event.target.closest('.nav-item,.session-open,[data-add-project]');
  // Opening the project picker does not navigate and must keep the panel visible.
  if(item && item.id!=='openProjectBtn')closeMobileNav();
});
window.addEventListener('resize',()=>{
  if(state.mobileNavOpen && !window.matchMedia('(max-width:680px)').matches)closeMobileNav();
});
bindChannelGesture();
$('#sidebar')?.addEventListener('mouseenter',()=>{if(state.sidebarMode==='auto'){state.sidebarPeek=true;applySidebarState();}});
$('#sidebar')?.addEventListener('mouseleave',()=>{if(state.sidebarMode==='auto'){state.sidebarPeek=false;state.projectMenuOpen=false;applySidebarState();}});
$('#sidebar')?.addEventListener('focusin',()=>{if(state.sidebarMode==='auto'){state.sidebarPeek=true;applySidebarState();}});
$('#sidebar')?.addEventListener('focusout',e=>{if(state.sidebarMode==='auto'&&!e.currentTarget.contains(e.relatedTarget)){state.sidebarPeek=false;applySidebarState();}});

let projectShortcutComposing=false;
document.addEventListener('compositionstart',()=>{projectShortcutComposing=true});
document.addEventListener('compositionend',()=>{projectShortcutComposing=false});
function projectShortcutEditingTarget(target) {
  return target?.isContentEditable || target?.closest?.('input,textarea,select,[contenteditable]:not([contenteditable="false"]),[role="textbox"],[role="combobox"],[role="spinbutton"],.xterm,.terminal');
}
document.addEventListener('keydown',e=>{
  // Browser shortcuts and IME keystrokes belong to their existing owners.
  if(e.defaultPrevented||e.ctrlKey||e.metaKey||e.altKey||e.getModifierState?.('AltGraph')||e.isComposing||e.keyCode===229||projectShortcutComposing)return;
  if(state.mobileNavOpen && window.matchMedia('(max-width:680px)').matches){
    if(e.key==='Escape'){
      e.preventDefault();
      closeMobileNav(true);
      return;
    }
    if(e.key==='Tab'){
      const panel=$('#mobileSidebarPanel');
      const focusables=Array.from(panel?.querySelectorAll('button:not([disabled]),a[href],input:not([disabled]),select:not([disabled])')||[])
        .filter(item=>item.getClientRects().length>0 && !item.closest('[hidden]'));
      if(focusables.length){
        const first=focusables[0],last=focusables[focusables.length-1],active=document.activeElement;
        if(e.shiftKey && (active===first || !panel.contains(active))){
          e.preventDefault();last.focus();
        }else if(!e.shiftKey && (active===last || !panel.contains(active))){
          e.preventDefault();first.focus();
        }
      }
    }
  }
  if(document.querySelector('.hub-confirm-overlay'))return;
  if(document.activeElement?.closest?.('#userAttention'))return;
  if(/^[1-9]$/.test(e.key)||e.key==='['||e.key===']'){
    if(e.defaultPrevented||e.ctrlKey||e.metaKey||e.altKey||e.shiftKey||e.getModifierState?.('AltGraph')||e.isComposing||e.keyCode===229||projectShortcutComposing||projectShortcutEditingTarget(e.target)||projectShortcutEditingTarget(document.activeElement))return;
    const sessions=state.openProjects;
    let project;
    if(e.key==='['||e.key===']'){
      if(!sessions.length)return;
      // Hub and unmatched active paths have no current sidebar position:
      // enter at the first item going forward, or the last going backward.
      const current=state.view==='hub'?-1:sessions.indexOf(state.project);
      const next=current<0?(e.key===']'?0:sessions.length-1):
        (current+(e.key===']'?1:-1)+sessions.length)%sessions.length;
      project=sessions[next];
      // A single active session must not reset detail, filters or focus.
      if(current===next)return;
    }else project=sessions[Number(e.key)-1];
    if(project){e.preventDefault();switchProject(project)}
    return;
  }

  if(e.key==='Escape'&&$('#notificationPanel')?.classList.contains('open')){e.preventDefault();$('#notificationPanel').classList.remove('open');restoreNotificationPanelFocus();return;}
  if(e.key==='Escape'&&state.releaseNotePopup){e.preventDefault();dismissReleaseNotePopup();return}
  const tag=document.activeElement?.tagName?.toLowerCase();
  const editing=['input','textarea','select','button'].includes(tag)||document.activeElement?.isContentEditable;
  if(e.key==='/'&&!editing&&state.view==='backlog'&&!state.detail){const search=$('#search');if(search){e.preventDefault();search.focus();return}}
  if(e.key==='?'&&!editing&&!state.detail){e.preventDefault();navigateView('manual');return}
  if(state.detail){
    const detailLayout=document.querySelector('.detail-layout');
    if(e.key==='Escape'&&detailLayout?.classList.contains('toc-open')){
      e.preventDefault();
      detailLayout.classList.remove('toc-open');
      document.querySelector('.detail-toc-fab')?.setAttribute('aria-expanded','false');
      return;
    }
    if(e.key==='Escape'||e.key==='ArrowLeft'){e.preventDefault();closeTask()}
    return;
  }
  if(editing){if(e.key==='Escape')document.activeElement?.blur();return}
  if(['manual','workload','attention','issues','release-notes'].includes(state.view))return;
  if(e.key==='ArrowDown'){e.preventDefault();highlightSelection(state.selectedIndex+1)}
  else if(e.key==='ArrowUp'){e.preventDefault();highlightSelection(state.selectedIndex-1)}
  else if(e.key==='Home'){e.preventDefault();highlightSelection(0)}
  else if(e.key==='End'){e.preventDefault();highlightSelection(999999)}
  else if(e.key==='Enter'||e.key==='ArrowRight'){const id=selectedRowId();if(id){e.preventDefault();openTask(id)}}
  else if(e.key==='PageDown'&&state.view==='backlog'){e.preventDefault();changeListPage(1)}
  else if(e.key==='PageUp'&&state.view==='backlog'){e.preventDefault();changeListPage(-1)}
});
let autoPageResizeTimer=0;
window.addEventListener('resize',()=>{
  if(state.listPageMode!=='auto')return;
  clearTimeout(autoPageResizeTimer);
  autoPageResizeTimer=setTimeout(()=>scheduleAutoListPageSize(true),100);
});
window.addEventListener('popstate',()=>route(true));

// Timer throttling, network transitions and computer sleep can leave an open
// first page behind even when the revision event was missed. Revalidate the
// authoritative list when that tab becomes usable again; never silently
// update later pages or interrupt the user's current task detail.
let lastWakeListRefreshAt=0;
function revalidateFirstPageOnWake() {
  if(!isLiveBacklogPage() || !state.listData || !state.lastFetch)return;
  const now=Date.now();
  if(now-state.lastFetch<30000 || now-lastWakeListRefreshAt<15000)return;
  lastWakeListRefreshAt=now;
  // Discard any pre-sleep in-flight list and its cached revision. A late
  // response is rejected by the context epoch before touching current rows.
  invalidateListPages();
  if(listRefreshInFlight){
    listRefreshAbort?.abort();
    listRefreshInFlight=null;
    listRefreshAbort=null;
    listRefreshContext='';
    listRefreshQueued=false;
  }
  void preserveViewportAndFocus(()=>refreshList(true));
}
// Independent anti-entropy fallback. A missing/acknowledged revision or
// throttled event callback must not leave a visibly open first page stale
// until someone creates another backlog. Full reconciliation stays bounded
// to one active first page, once per minute, without polling hidden tabs.
function revalidateVisibleFirstPageByAge() {
  if(document.visibilityState==='hidden'||!isLiveBacklogPage()||
     !state.listData || !state.lastFetch || listRefreshInFlight)return;
  if(Date.now()-state.lastFetch<60000)return;
  return preserveViewportAndFocus(()=>refreshList(true));
}
document.addEventListener('visibilitychange',()=>{
  if(document.visibilityState!=='hidden')revalidateFirstPageOnWake();
});
window.addEventListener('focus',revalidateFirstPageOnWake);
window.addEventListener('pageshow',revalidateFirstPageOnWake);
window.addEventListener('online',revalidateFirstPageOnWake);
setInterval(()=>{void revalidateVisibleFirstPageByAge();},30000);

setInterval(()=>{
  // Hidden tabs do not repaint; the server-side SSE and Telegram watchers
  // continue independently, while the visibility/focus handlers revalidate
  // stale data when the tab returns.
  if(document.visibilityState==='hidden')return;
  const data=currentProjectData();
  updateLiveListRelativeTimes();
  if(data){
    $('#snapshotAge').textContent=`${t('updated')} ${ago(new Date(state.lastFetch).toISOString())}`;
    // Building a map of every backlog item each second is wasted unless
    // the current view actually contains live timer cells.
    const liveTimers=document.querySelectorAll('.live-timer');
    if(liveTimers.length){
      const byID={};
      (state.listData?.items||[]).forEach(task=>{byID[task.id]=task});
      Object.assign(byID,state.snapshot?.all_items||{});
      liveTimers.forEach(el=>{const task=byID[el.dataset.id];if(task)el.textContent=fmtSec(runningSeconds(task,'active'))});
    }
    document.querySelectorAll('.live-lifecycle-interval').forEach(el=>{
      const started=new Date(el.dataset.stateAt||'').getTime();
      if(Number.isFinite(started))el.textContent=fmtSec(Math.max(0,(Date.now()-started)/1000));
    });
    document.querySelectorAll('.runtime-elapsed').forEach(el=>{
      const ended=el.dataset.endedAt||'', started=el.dataset.startedAt||'';
      if(ended||!started){el.textContent=fmtSec(Number(el.dataset.elapsedMs||0)/1000);return}
      const ms=Date.now()-new Date(started).getTime();
      el.textContent=fmtSec(Number.isFinite(ms)?Math.max(0,ms/1000):Number(el.dataset.elapsedMs||0)/1000);
    });
    if(state.detail&&state.detailTask){
      const task=state.detailTask,a=document.querySelector('.live-active'),w=document.querySelector('.live-wait'),q=document.querySelector('.live-queue'),l=document.querySelector('.live-lead');
      if(a)a.textContent=fmtSec(runningSeconds(task,'active'));if(w)w.textContent=fmtSec(runningSeconds(task,'wait'));if(q)q.textContent=fmtSec(runningSeconds(task,'queue'));if(l)l.textContent=fmtSec(runningSeconds(task,'lead'));
    }
  }
},1000);
setInterval(()=>{
  if(state.project)checkContentRevision(false);
  else if(state.view==='hub')refreshHub(true).then(()=>{if(state.view==='hub')render()}).catch(()=>{});
  // Stop from another tab or unexpected child exit must update the row.
  if(state.view==='preview'&&document.visibilityState!=='hidden'){
    void refreshPreviewInstances();
  }
},5000);
function preserveViewportAndFocus(work) {
  const x=window.scrollX, y=window.scrollY;
  const active=document.activeElement;
  const activeID=active?.id||'';
  const selection=active&&typeof active.selectionStart==='number'
    ? {start:active.selectionStart,end:active.selectionEnd}
    : null;
  return Promise.resolve().then(work).finally(()=>{
    requestAnimationFrame(()=>{
      window.scrollTo({left:x,top:y,behavior:'auto'});
      const target=activeID?document.getElementById(activeID):null;
      if(target&&document.contains(target)){
        try { target.focus({preventScroll:true}); } catch(_) {}
        if(selection&&typeof target.setSelectionRange==='function'){
          try { target.setSelectionRange(selection.start,selection.end); } catch(_) {}
        }
      }
    });
  });
}
setInterval(()=>{
  if(state.project&&state.view==='workload'&&document.visibilityState!=='hidden'&&!refreshInFlight){
    preserveViewportAndFocus(()=>refresh());
  }
},30000);
// Hidden tabs are throttled and skip periodic release checks. A visible
// tab must catch up immediately on focus/online/page return rather than wait
// for the next interval. One outstanding check is coalesced above.
let lastAutomaticVersionCheckAt=0;
function automaticallyCheckLatestVersion() {
  if(document.visibilityState==='hidden')return;
  const now=Date.now();
  if(now-lastAutomaticVersionCheckAt<45000)return;
  lastAutomaticVersionCheckAt=now;
  void refreshVersionInfo(true);
}
document.addEventListener('visibilitychange',()=>{
  if(document.visibilityState!=='hidden')automaticallyCheckLatestVersion();
});
for(const eventName of ['focus','pageshow','online']){
  window.addEventListener(eventName,automaticallyCheckLatestVersion);
}
setInterval(automaticallyCheckLatestVersion,30000);
if(window.isSecureContext&&'serviceWorker' in navigator)notificationWorker();
setInterval(()=>{if(document.visibilityState!=='hidden')void syncBackgroundPush()},60000);
route();
const initialForeground=refresh();
// One lightweight read-only inventory lookup supports initial Hub guidance
// and sidebar setup state without requiring a browser page refresh.
void checkTelegramSetupInstance();
setInterval(()=>{if(document.visibilityState!=='hidden')void checkTelegramSetupInstance();},60000);

Promise.resolve(initialForeground).finally(()=>refreshOperations());
setInterval(refreshOperations,15000);
refreshVersionInfo(false);
void loadPreviewIdentity();
void resumeActiveUpgrade();
setTimeout(automaticallyCheckLatestVersion,800);
