(() => {
 'use strict';
 const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text)n.textContent=text;if(cls)n.className=cls;return n;};
 const css=el('style');css.textContent=`.update-wall{border:1px solid #576777;border-radius:18px;padding:28px;width:min(900px,94vw);max-height:90vh;overflow:auto;color:#ecf1f6;background:#161d28;box-shadow:0 28px 100px #000a}.update-wall::backdrop{background:#080b13d9;backdrop-filter:blur(5px)}.update-wall h1{font-size:25px;line-height:1.35;margin:12px 0 18px}.update-wall p{color:#b9c6d6;line-height:1.65;font-size:14px;white-space:pre-line}.update-wall .label{font-size:12px;letter-spacing:1px;color:#d9ff57}.update-wall .version{font-size:16px;color:#fff}.update-wall .primary{background:#d9ff57;color:#151d12;width:100%;border:0;border-radius:10px;font-size:16px;font-weight:700;padding:15px;margin-top:16px;cursor:pointer}.update-wall button:disabled{opacity:.5;cursor:default}.update-wall .minor{border:1px solid #56617a;color:#d2daea;background:transparent;border-radius:8px;padding:10px;margin:12px 6px 0 0;cursor:pointer}.update-wall progress{width:100%;height:10px;accent-color:#d9ff57}.update-wall .error{color:#ffb8b8}.update-wall .live-job{font-size:12px;border-bottom:1px solid #354052;padding:8px 0}.update-wall .live-job button{float:right;padding:3px 7px;margin:0}.update-columns{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:24px}.update-notes{background:#202b37;border:1px solid #3a4b5d;border-radius:12px;padding:18px;min-width:0}.update-notes h2{font-size:17px;margin:0 0 14px}.update-notes pre{white-space:pre-wrap;overflow-wrap:anywhere;font-size:13px;font-family:inherit;line-height:1.8;margin:0;max-height:47vh;overflow:auto;color:#ced8e2}.update-notes a{display:block;font-size:12px;color:#d9ff57;margin-top:16px}.update-wall [hidden]{display:none!important}@media(max-width:680px){.update-columns{grid-template-columns:1fr}.update-wall{padding:20px}.update-notes pre{max-height:27vh}}`;document.head.append(css);
 const d=el('dialog',null,'update-wall');d.id='requiredUpdateDialog';d.setAttribute('aria-labelledby','updateWallTitle');
 const tag=el('div','CLIPCATCH UPDATE','label'),title=el('h1','새 버전을 확인하고 있어요.');title.id='updateWallTitle';
 const version=el('div','','version'),detail=el('p'),bar=el('progress');bar.max=100;bar.hidden=true;
 const live=el('div'),error=el('p','','error'),install=el('button','업데이트 후 다시 시작','primary');install.id='requiredUpdateInstall';install.type='button';
 const retry=el('button','다시 확인','minor'),quit=el('button','종료','minor');retry.type=quit.type='button';
 const left=el('section'),right=el('section',null,'update-notes'),notes=el('pre'),link=el('a','전체 업데이트 안내');notes.id='updateReleaseNotes';link.target='_blank';link.rel='noopener noreferrer';link.hidden=true;
 right.append(el('h2','이번 업데이트 안내'),notes,link);left.append(version,detail,bar,live,error,install,retry,quit);
 const columns=el('div',null,'update-columns');columns.append(left,right);d.append(tag,title,columns);document.body.append(d);
 // The server owns reservations across all tabs.
 const smallCSS=el('style');smallCSS.textContent='#activeUpdateNotice{position:fixed;right:20px;bottom:20px;z-index:99990;width:min(390px,calc(100vw - 40px));box-sizing:border-box;background:#202b37;color:#edf3f7;border:1px solid #56677b;border-radius:12px;padding:14px;box-shadow:0 15px 45px #0007}#activeUpdateNotice[hidden]{display:none!important}#activeUpdateNotice p{font-size:12px;line-height:1.55;color:#c9d7e2;margin:8px 0;white-space:pre-line}#activeUpdateNotice .buttons{display:flex;gap:6px;flex-wrap:wrap}#activeUpdateNotice button{border:1px solid #526579;background:transparent;color:#e2ebef;border-radius:7px;padding:8px;font-size:11px;font-weight:700;cursor:pointer}#activeUpdateNotice button.primary{background:#d9ff57;color:#15210e;border-color:#d9ff57}#activeUpdateNotice button:disabled{opacity:.45;cursor:default}';document.head.append(smallCSS);
 const small=el('aside');small.id='activeUpdateNotice';small.hidden=true;small.setAttribute('role','status');
 const smallTitle=el('strong'),smallInfo=el('p'),smallError=el('p'),buttons=el('div',null,'buttons');
 const smallNow=el('button','지금 업데이트','primary'),smallLater=el('button','다음 실행 시 업데이트'),smallClose=el('button','×');
 smallClose.setAttribute('aria-label','닫기');
 smallNow.id='activeUpdateNow';smallLater.id='activeUpdateLater';smallClose.id='activeUpdateClose';
 for(const b of [smallNow,smallLater,smallClose])b.type='button';
 buttons.append(smallNow,smallLater,smallClose);small.append(smallTitle,smallInfo,smallError,buttons);document.body.append(small);
 const fullLater=el('button','다음 실행 시 업데이트','minor');fullLater.type='button';fullLater.hidden=true;fullLater.id='requiredUpdateLater';left.append(fullLater);
 const workspace=document.querySelector('.wrap');
 let request=false,previousFocus=null,dismissed='',localError='',resumeRequested=false,desiredDraft=null,reportQueue=Promise.resolve();
 let reservationDismissed=false,awaitingInstallState=false;
 d.addEventListener('cancel',e=>e.preventDefault());
 function hasDraft(){
  if(window.clipcatchHasOpenCutout?.())return true;
  if(($('urlInput')?.value||'').trim())return true;
  if(window.clipcatchHasUnsavedQuality?.())return true;
  if([...document.querySelectorAll('input[type=file]')].some(input=>input.files?.length))return true;
  try{
   const v=window.ClipCatchTrimUI?.getDraft?.();
   return !!(v&&(String(v.body||'').trim()||v.start!=='00:00:00'||v.end!=='00:00:30'||v.advanced||v.size!==76||String(v.color||'').toLowerCase()!=='#ffffff'||v.position!=='auto'||v.gaussianBlur));
  }catch{return true;}
 }
 function busy(st){return !!st?.update_bridge_grace||Number(st?.active_tasks||0)>0||(st?.jobs||[]).some(j=>['queued','downloading'].includes(j.status));}
 function syncDraft(force=false){
  if(lastState?.channel==='test'||!window.clipcatchWorkspaceID||!window.clipcatchWorkspaceReady)return Promise.resolve();
  const draft=hasDraft();
  if(!force&&desiredDraft===draft)return reportQueue;
  desiredDraft=draft;
  const run=reportQueue.catch(()=>{}).then(()=>post('/api/update-workspace',{id:window.clipcatchWorkspaceID,draft}));
  reportQueue=run.catch(()=>{desiredDraft=null;});
  return run;
 }
 function closeWall(){if(d.open){d.close();previousFocus?.focus?.();}}
 function otherDraft(st){return Number(st?.update_drafts||0)>(hasDraft()?1:0);}
 async function requestInstall(auto=false){
  if(request||busy(lastState))return;
  const dirty=lastState?.channel!=='test'&&hasDraft();
  if(auto&&dirty)return;
  if(dirty&&!window.confirm('입력 중인 문구·영상 구간·설정이 사라질 수 있어요. 지금 업데이트하고 다시 시작할까요?'))return;
  const lockWorkspace=lastState?.channel!=='test'&&workspace;
  request=true;localError='';error.textContent='';smallError.textContent='';install.disabled=smallNow.disabled=true;
  if(lockWorkspace)workspace.inert=true;
  try{
   if(lastState?.channel!=='test'){
    if(window.clipcatchWorkspaceID&&!window.clipcatchWorkspaceReady)throw Error('작업창 연결을 확인한 후 다시 시도해 줘.');
    await syncDraft(true);
   }
   await post('/api/install-app-update',{workspace_id:window.clipcatchWorkspaceID||'',confirm_drafts:!!dirty,auto_resume:!!auto});
   awaitingInstallState=!!lockWorkspace;
   await poll();
  }catch(e){
   if(auto&&e.status===409)resumeRequested=false;
   else{localError=e.message||'업데이트 설치에 실패했어.';if(auto)await poll();}
  }
  finally{request=false;if(lockWorkspace&&!awaitingInstallState)workspace.inert=false;if(lastState)draw(lastState);}
 }
 window.clipcatchRequestUpdateInstall=()=>requestInstall(false);
 async function defer(){
  if(request)return;
  request=true;localError='';
  try{await post('/api/defer-app-update',{});await poll();}catch(e){localError=e.message;}
  finally{request=false;if(lastState)draw(lastState);}
 }
 install.onclick=()=>requestInstall(false);
 smallNow.onclick=()=>requestInstall(false);
 smallLater.onclick=fullLater.onclick=defer;
 smallClose.onclick=()=>{
  small.hidden=true;
  if(lastState?.update_deferred){
   reservationDismissed=true;
   void post('/api/dismiss-update-notice',{}).catch(()=>{});
  }else dismissed=lastState?.app_update?.latest||'';
 };
 retry.onclick=async()=>{retry.disabled=true;localError='';try{await post('/api/check-app-update');await poll();}catch(e){localError=e.message;}finally{retry.disabled=false;if(lastState)draw(lastState);}};
 quit.onclick=()=>$('quitBtn')?.click();
 function draw(st,fresh=false){
  const u=st.app_update||{},status=u.status,checking=!!st.update_checking,required=!!st.update_required||['available','downloading','installing'].includes(status);
  const stable=st.channel!=='test',inProgress=['downloading','installing'].includes(status);
  const startupInstall=stable&&st.update_startup_install;
  const canDefer=stable&&!u.auto_failed;
  const isBusy=busy(st),dirty=stable&&hasDraft(),other=stable&&otherDraft(st),unknown=stable&&Number(st.update_unreported||0)>0;
  const available=required&&['available','error'].includes(status);
  const installReady=available&&!checking&&!isBusy&&!other&&!unknown&&(!st.phase||st.phase==='ready');
  const autoReady=startupInstall&&st.update_resume&&status==='available'&&installReady&&!dirty&&window.clipcatchWorkspaceReady;
  if(!autoReady)resumeRequested=false;
  if((!required&&!checking)||(stable&&!startupInstall&&!available&&!inProgress&&!st.update_deferred)){
   closeWall();small.hidden=true;dismissed='';localError='';return;
  }
  const canInstall=installReady&&!request;
  const workWait='진행 중인 작업이 끝나면 업데이트할 수 있어요.';
  const workspaceWait='다른 작업창의 편집 상태를 확인하고 있어요. 안전한 상태에서만 설치할 수 있어요.';
  // Set disabled even when the full dialog is hidden, including for old tests.
  install.disabled=!canInstall;smallNow.disabled=!canInstall;
  if(stable&&st.update_deferred&&!inProgress){
   closeWall();
   smallTitle.textContent='새 버전이 준비됐어요. 다음에 켤 때 자동으로 업데이트돼요.';
   smallInfo.textContent=isBusy?workWait:other||unknown?workspaceWait:st.phase&&st.phase!=='ready'?'도구 준비 후 다시 시도해 줘.':request?'업데이트 요청을 확인하고 있어요.':'새 버전을 확인하고 있어요.';
   smallInfo.hidden=canInstall;smallLater.hidden=true;smallClose.hidden=false;
   smallError.textContent=localError||(status==='error'?u.detail||'':'');
   smallError.hidden=!smallError.textContent;
   smallNow.textContent='지금 업데이트';
   small.hidden=(reservationDismissed||!!st.update_notice_dismissed)&&!localError;
   return;
  }
  if(stable&&!inProgress&&available&&(!startupInstall||isBusy||dirty)){
   closeWall();
   smallTitle.textContent='클립캐치 '+(u.latest||'')+' 업데이트';
   smallInfo.textContent=isBusy?workWait:other||unknown?workspaceWait:dirty?'입력 중인 내용은 그대로 편집할 수 있어요.':'지금 업데이트할 수 있어요.';
   smallError.textContent=localError||(status==='error'?u.detail||'':'');
   smallInfo.hidden=smallClose.hidden=false;smallError.hidden=!smallError.textContent;
   smallLater.hidden=!canDefer;
   smallNow.textContent=isBusy?'작업 완료 후 업데이트':'지금 업데이트';
   smallLater.disabled=request;small.hidden=dismissed===u.latest&&!localError;
   return;
  }
  small.hidden=true;
  const active=(st.jobs||[]).filter(j=>['queued','downloading'].includes(j.status));
  version.textContent=(st.channel==='test'?'TEST2 테스트판 ':'ClipCatch ')+(st.version||uiVersion)+(u.latest?' → '+u.latest:'');
  title.textContent=checking&&!required?'새 버전을 확인하고 있어요.':status==='installing'?'업데이트를 적용하고 있어요.':'업데이트 후 이용해 주세요.';
  detail.textContent=checking&&!required?'사용 전에 공식 최신 버전을 확인해요.':isBusy?'진행 중인 작업은 계속됩니다.\n작업이 끝나면 업데이트할 수 있어요.':other||unknown?'다른 작업창의 편집 상태를 확인하고 있어요. 안전한 상태에서만 설치할 수 있어요.':status==='installing'?'새 버전 실행을 확인한 뒤 자동으로 열립니다.':'새 다운로드·변환·AI 작업은 업데이트 완료 후 시작할 수 있어요.\n저장한 영상과 설정은 유지돼요.';
  notes.textContent=u.notes||(checking?'변경사항을 확인하고 있어요.':'이 버전에 등록된 안내사항이 없어요. 아래 공식 배포 페이지를 확인해 주세요.');
  const validURL=typeof u.release_url==='string'&&/^https:\/\/github\.com\/SIWON-MARKETING\/clipcatch\/releases\/tag\/(v[0-9]+\.[0-9]+\.[0-9]+|test2-v[0-9]+\.[0-9]+\.[0-9]+-test\.[0-9]+|preview-v[0-9]+\.[0-9]+\.[0-9]+-test\.[0-9]+)$/.test(u.release_url);
  link.hidden=!validURL;if(validURL)link.href=u.release_url;else link.removeAttribute('href');
  install.textContent=isBusy?'진행 중인 작업 완료 대기':status==='downloading'?'업데이트 다운로드 '+Math.round(u.percent||0)+'%':status==='installing'?'교체 및 재시작 중':'업데이트 후 다시 시작';
  bar.hidden=!inProgress;bar.value=u.percent||0;
  retry.hidden=checking||inProgress;quit.disabled=inProgress;
  fullLater.hidden=!(canDefer&&available&&(other||unknown));fullLater.disabled=request;
  error.textContent=localError||(status==='error'?u.detail||'업데이트를 다시 시도해 주세요.':'');
  live.replaceChildren();for(const j of active.slice(0,5)){const row=el('div',(j.title||'작업')+' · '+Math.round(j.percent||0)+'%','live-job');const cancel=el('button','취소','minor');cancel.onclick=async()=>{try{await post('/api/cancel-download',{id:j.id});await poll();}catch(e){error.textContent=e.message;}};row.append(cancel);live.append(row);}
  if(!d.open){previousFocus=document.activeElement;d.showModal();(install.disabled?quit:install).focus();}
  // Only the backend may report a reservation from a NEW app process. A
  // refresh or another tab in the same deferred process cannot auto-install.
  if(fresh&&autoReady&&!request&&!resumeRequested){
   resumeRequested=true;void requestInstall(true);
  }
 }
 const previous=render;render=function(st){
  const fresh=st!==lastState;
  previous(st);
  if(!st)return;
  if(awaitingInstallState&&['downloading','installing','error'].includes(st.app_update?.status)){
   awaitingInstallState=false;if(!request)workspace.inert=false;
  }
  void syncDraft().catch(()=>{});draw(st,fresh);
 };if(lastState)draw(lastState);
 window.addEventListener('clipcatch-workspace-ready',()=>{desiredDraft=null;void syncDraft(true).then(()=>poll()).catch(()=>{});});
 for(const type of ['input','change','click','keyup','pointerup']){
  document.addEventListener(type,()=>{queueMicrotask(()=>{void syncDraft().catch(()=>{});if(lastState)draw(lastState);});});
 }
 document.addEventListener('click',ev=>{
  const target=ev.target;
  if(!lastState||lastState.channel==='test'||lastState.update_deferred||!lastState.update_required)return;
  if(target?.closest?.('.workspace-tabs [role=tab],#ccwPart,#ccwAll,#downloadBtn,#ccwTrimOnly,#ccwCreateCarousel')){
   dismissed='';draw(lastState);
  }
 },true);

 // A new tab or a return to this page should discover releases without a manual click.
 // The app applies the shared freshness/concurrency guard across all open tabs.
 let automaticTimer=null,automaticRequest=false,lastAutomaticCheckAt=-Infinity;
 const canCheckAutomatically=()=>!lastState?.update_deferred&&document.visibilityState!=='hidden'&&Date.now()>=Number(lastState?.update_next_check_at||0)&&!['checking','downloading','installing'].includes(lastState?.app_update?.status);
 function scheduleAutomaticCheck(){
  if(!canCheckAutomatically()||automaticRequest||automaticTimer!==null)return;
  const delay=Math.max(120,1000-(performance.now()-lastAutomaticCheckAt));
  automaticTimer=setTimeout(async()=>{
   automaticTimer=null;if(!canCheckAutomatically()||automaticRequest)return;
   automaticRequest=true;lastAutomaticCheckAt=performance.now();
   const controller=new AbortController(),timeout=setTimeout(()=>controller.abort(),10000);
   // Show any release the app has already found while the fresh check runs.
   void poll();
   try{
    await fetch('/api/check-app-update',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({automatic:true}),cache:'no-store',signal:controller.signal});
   }catch(_){
    // A failed background request is not evidence of a required update.
   }finally{
    clearTimeout(timeout);automaticRequest=false;void poll();
   }
  },delay);
 }
 window.addEventListener('clipcatch-open',scheduleAutomaticCheck);
 window.addEventListener('focus',scheduleAutomaticCheck);
 document.addEventListener('click',e=>{if(e.isTrusted&&!e.target.closest('#quitBtn,#requiredUpdateDialog,#checkAppUpdate,#installAppUpdate'))scheduleAutomaticCheck();},true);
 document.addEventListener('keydown',e=>{if(e.isTrusted&&!e.repeat)scheduleAutomaticCheck();},true);
 window.addEventListener('pageshow',scheduleAutomaticCheck);
 window.addEventListener('online',scheduleAutomaticCheck);
 document.addEventListener('visibilitychange',scheduleAutomaticCheck);
 window.addEventListener('pagehide',()=>{if(automaticTimer!==null){clearTimeout(automaticTimer);automaticTimer=null;}});
 scheduleAutomaticCheck();
})();
