// Preview-only: user-activity update discovery, no periodic checking or remote server.
(() => {
'use strict';
const $ = id => document.getElementById(id);
const old = $('checkAppUpdate'); if (!old) return;
const manual = old.cloneNode(true); old.replaceWith(manual);
manual.textContent = '시험판 업데이트 확인';
const style = document.createElement('style');
style.textContent = '#appUpdate,#installAppUpdateFooter{display:none!important}.cc-preview-notice{position:fixed;right:18px;bottom:18px;z-index:9000;max-width:min(385px,calc(100vw - 36px));box-sizing:border-box;padding:18px;border:1px solid #879a72;border-radius:14px;background:#1b2734;color:#eff5fb;box-shadow:0 16px 50px #0009;font:14px/1.6 sans-serif}.cc-preview-notice[hidden]{display:none!important}.cc-preview-notice strong{display:block;font-size:16px;margin-bottom:8px}.cc-preview-notice p{white-space:pre-line;color:#cddce8;margin:0 0 14px}.cc-preview-notice button{padding:9px 12px;margin:0 7px 6px 0;border-radius:8px;border:1px solid #627181;background:#293744;color:#eff5fb;cursor:pointer}.cc-preview-notice button.primary{background:#d9ff57;color:#17220c;border-color:#d9ff57;font-weight:700}.cc-preview-notice button:disabled{opacity:.48;cursor:default}';
document.head.append(style);
const panel = document.createElement('aside');
panel.id = 'previewUpdateNotice'; panel.className='cc-preview-notice'; panel.hidden=true; panel.setAttribute('role','status');
const heading=document.createElement('strong'), info=document.createElement('p');
const now=document.createElement('button'), later=document.createElement('button'), close=document.createElement('button');
now.type=later.type=close.type='button'; now.textContent='지금 설치'; later.textContent='다음 실행 시 업데이트'; later.className='primary'; close.textContent='닫기';
panel.append(heading,info,now,later,close); document.body.append(panel);
const feedback=document.createElement('span'); feedback.setAttribute('role','status'); feedback.setAttribute('aria-live','polite'); feedback.style.cssText='font-size:12px;color:#d9ff57;display:block;margin:7px 0 4px'; manual.parentElement?.append(feedback);
const key='clipcatch-preview-deferred-update';
const storage={
 get(){try{return localStorage.getItem(key)||'';}catch{return '';}},
 set(v){try{localStorage.setItem(key,v);}catch{}},
 clear(){try{localStorage.removeItem(key);}catch{}}
};
let state=null, touched=false, paused=false, dismissed='', busy=false, checking=false, announced='', startupJob=null, queuedCheck=null, automaticFailed=false;
// Never inspect any external window or camera. Check this application's unsaved form fields.
function hasDraft(){
 if (($('urlInput')?.value||'').trim()) return true;
 if (window.clipcatchHasUnsavedQuality?.()) return true;
 if ([...document.querySelectorAll('input[type=file]')].some(i=>i.files?.length)) return true;
 try {
  const d=window.ClipCatchTrimUI?.getDraft?.();
  if (d && (d.mode!=='full'||String(d.body||'').trim()||
    d.start!=='00:00:00'||d.end!=='00:00:30'||d.advanced||
    d.size!==76||String(d.color||'').toLowerCase()!=='#ffffff'||
    d.position!=='auto'||d.gaussianBlur||d.viewX!==50||d.viewY!==50)) return true;
 } catch { return true; }
 return false;
}
function workBusy(st=state){
 return !st||st.phase!=='ready'||Number(st.active_tasks)>0||
   (st.jobs||[]).some(j=>j.status==='queued'||j.status==='downloading')||hasDraft();
}
function isAvailable(st){return st?.channel==='preview'&&st.app_update?.status==='available'&&
  typeof st.app_update.latest==='string'&&st.app_update.latest.length>0;}
async function api(path,body){
 const o={cache:'no-store',credentials:'same-origin'};
 if(body!==undefined){o.method='POST';o.headers={'Content-Type':'application/json'};o.body=JSON.stringify(body);}
 const resp=await fetch(path,o);let data={};try{data=await resp.json();}catch{}
 if(!resp.ok)throw Error(data.error||'업데이트 요청에 실패했어요.');
 return data;
}
function notice(st){
 if(!isAvailable(st)||paused||dismissed===st.app_update.latest||busy)return;
 const version=st.app_update.latest;
 if (announced!==version) announced=version;
 heading.textContent='클립캐치 시험판 '+version+' 업데이트';
 info.textContent=workBusy(st)||touched?
 '편집 중인 설정이 있을 수 있어요. 현재 작업을 유지하거나 다음 실행으로 업데이트를 미룰 수 있어요.':
 '최신 시험판이 준비됐어요. 지금 설치하거나 다음 실행에 적용할 수 있어요.';
 now.disabled=workBusy(st);
 panel.hidden=false;
}
async function install(st,auto=false){
 if(busy||!isAvailable(st)||workBusy(st)||(auto&&(touched||paused||automaticFailed)))return false;
 busy=true;now.disabled=later.disabled=true;
 heading.textContent='업데이트 준비 중';info.textContent='공식 시험판과 체크섬을 검증하고 설치해요.';panel.hidden=false;
 try {
  const fresh=await api('/api/state');
  if(!isAvailable(fresh)||fresh.app_update.latest!==st.app_update.latest||workBusy(fresh)||
     (auto&&touched))throw Error('작업 중이거나 설정이 남아 있어 업데이트를 보류했어요.');
  await api('/api/install-app-update',{});
  storage.clear();feedback.textContent='업데이트를 적용하고 있어요.';
  return true;
 } catch(e) {
  if(auto)automaticFailed=true;
  heading.textContent='업데이트 보류';info.textContent=e.message||'설치를 시작하지 못했어요.';
  feedback.textContent=info.textContent;panel.hidden=false;return false;
 } finally {busy=false;now.disabled=later.disabled=false;}
}
function renderUpdate(st){
 state=st;
 if(st?.channel!=='preview')return;
 if(st.app_update?.status==='current'){storage.clear();panel.hidden=true;return;}
 if(!isAvailable(st)||paused)return;
 if(!touched&&!automaticFailed&&!workBusy(st)&&!startupJob){
  // Brief one-shot grace period after program launch, not a periodic timer.
  startupJob=setTimeout(()=>{startupJob=null;if(!touched&&!paused&&!workBusy(state))void install(state,true);else notice(state);},1000);
  return;
 }
 if(!startupJob)notice(st);
}
const oldRender=render;
render=function(st){oldRender(st);renderUpdate(st);};
if(lastState)renderUpdate(lastState);
later.onclick=()=>{
 if(!isAvailable(state))return;
 storage.set(state.app_update.latest);paused=true;
 if(startupJob){clearTimeout(startupJob);startupJob=null;}
 panel.hidden=true;feedback.textContent='다음 실행 때 업데이트할게요. 현재 작업은 유지돼요.';
};
close.onclick=()=>{dismissed=state?.app_update?.latest||'';panel.hidden=true;};
now.onclick=()=>{if(workBusy(state))return notice(state);void install(state,false);};
async function check(automatic){
 if(checking||busy||paused||state?.channel!=='preview')return;
 if(automatic&&(isAvailable(state)||Date.now()<Number(state.update_next_check_at||0)))return;
 checking=true;
 if(!automatic)feedback.textContent='최신 시험판을 확인하고 있어요.';
 try{
  await api('/api/check-app-update',{automatic});
  if(typeof poll==='function')await poll();
  if(!automatic)feedback.textContent='새 버전 확인을 시작했어요.';
 }catch(e){if(!automatic)feedback.textContent=e.message||'업데이트 확인 실패';}
 finally{checking=false;}
}
function activity(e){
 if(e?.isTrusted&&['click','keydown','input'].includes(e.type)&&!e.target?.closest?.('#previewUpdateNotice,#checkAppUpdate')){
  touched=true;
  if(startupJob){clearTimeout(startupJob);startupJob=null;}
 }
 if(document.visibilityState==='hidden'||queuedCheck||paused)return;
 queuedCheck=setTimeout(()=>{queuedCheck=null;void check(true);if(isAvailable(state))notice(state);},500);
}
manual.onclick=()=>{
 touched=true;paused=false;dismissed='';
 if(startupJob){clearTimeout(startupJob);startupJob=null;}
 void check(false);
};
for(const e of ['click','keydown','input'])document.addEventListener(e,activity,true);
for(const e of ['focus','pageshow','clipcatch-open','online'])window.addEventListener(e,activity);
document.addEventListener('visibilitychange',activity);
window.addEventListener('pagehide',()=>{
 if(queuedCheck)clearTimeout(queuedCheck);
 if(startupJob)clearTimeout(startupJob);
});
// The release cache persists across launches. Deferring only skips the current session;
// the following launch performs a clean-start verified install if no editor is active.
if(storage.get())feedback.textContent='지난번에 다음 실행 시 업데이트를 선택했어요.';
window.ClipCatchPreviewUpdate={hasDraft,workBusy,check};
})();
