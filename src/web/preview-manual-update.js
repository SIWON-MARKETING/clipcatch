// Preview-only: the original blocking update-before-work experience is kept.
// An already edited/active workspace gets an unobtrusive notice instead.
(() => {
'use strict';
const $=id=>document.getElementById(id);
const original=$('checkAppUpdate'); if(!original)return;
const manual=original.cloneNode(true);original.replaceWith(manual);
manual.textContent='시험판 업데이트 확인';
const css=document.createElement('style');
css.textContent=[
'#appUpdate,#installAppUpdateFooter{display:none!important}',
'.cc-preview-wall{border:1px solid #576777;border-radius:18px;width:min(840px,94vw);max-height:90vh;overflow:auto;padding:28px;background:#161d28;color:#ecf1f6;box-shadow:0 28px 100px #000a;font:14px/1.6 sans-serif}',
'.cc-preview-wall::backdrop{background:#080b13dc;backdrop-filter:blur(5px)}',
'.cc-preview-wall .label{color:#d9ff57;font-size:12px;letter-spacing:1px;font-weight:800}',
'.cc-preview-wall h1{font-size:24px;line-height:1.35;margin:14px 0 12px}',
'.cc-preview-wall p{color:#b9c6d6;white-space:pre-line;line-height:1.65}',
'.cc-preview-wall .version{font-size:15px;color:white;font-weight:750}',
'.cc-preview-wall .notes{white-space:pre-wrap;overflow-wrap:anywhere;max-height:23vh;overflow:auto;margin:17px 0 0;padding:14px;border:1px solid #38485b;border-radius:10px;background:#202b37;color:#cad7e3;font-size:12px}',
'.cc-preview-wall .primary{display:block;width:100%;margin-top:18px;padding:14px;border:0;border-radius:10px;background:#d9ff57;color:#16210c;font-size:16px;font-weight:800;cursor:pointer}',
'.cc-preview-wall .minor{margin-top:13px;padding:9px 11px;background:transparent;color:#d2dae8;border:1px solid #536275;border-radius:8px;cursor:pointer}',
'.cc-preview-wall .error{color:#ffbfc6}',
'.cc-preview-wall button:disabled,.cc-preview-notice button:disabled{opacity:.5;cursor:default}',
'.cc-preview-notice{position:fixed;right:18px;bottom:18px;z-index:9000;max-width:min(385px,calc(100vw - 36px));box-sizing:border-box;padding:17px;border:1px solid #879a72;border-radius:14px;background:#1b2734;color:#eff5fb;box-shadow:0 16px 50px #0009;font:13px/1.6 sans-serif}',
'.cc-preview-notice[hidden]{display:none!important}.cc-preview-notice strong{display:block;font-size:15px;margin-bottom:8px}',
'.cc-preview-notice p{white-space:pre-line;color:#cddce8;margin:0 0 13px}',
'.cc-preview-notice button{padding:9px 11px;margin:0 7px 6px 0;border-radius:8px;border:1px solid #627181;background:#293744;color:#eff5fb;cursor:pointer}',
'.cc-preview-notice button.primary{background:#d9ff57;color:#17220c;border-color:#d9ff57;font-weight:800}',
'@media(max-width:570px){.cc-preview-wall{padding:18px}.cc-preview-wall h1{font-size:20px}}'
].join('');
document.head.append(css);

const full=document.createElement('dialog');full.id='previewUpdateFullDialog';full.className='cc-preview-wall';
full.setAttribute('aria-labelledby','previewUpdateFullTitle');
const fullTag=document.createElement('div');fullTag.className='label';fullTag.textContent='CLIPCATCH UPDATE';
const fullTitle=document.createElement('h1');fullTitle.id='previewUpdateFullTitle';
const fullVersion=document.createElement('div');fullVersion.className='version';
const fullInfo=document.createElement('p');
const fullNotes=document.createElement('div');fullNotes.className='notes';
const fullError=document.createElement('p');fullError.className='error';fullError.setAttribute('role','alert');
const fullInstall=document.createElement('button');fullInstall.id='previewUpdateInstall';fullInstall.className='primary';fullInstall.type='button';fullInstall.textContent='지금 업데이트하고 다시 시작';
const fullQuit=document.createElement('button');fullQuit.type='button';fullQuit.className='minor';fullQuit.textContent='프로그램 종료';
full.append(fullTag,fullTitle,fullVersion,fullInfo,fullNotes,fullError,fullInstall,fullQuit);
document.body.append(full);
full.addEventListener('cancel',event=>event.preventDefault());

const small=document.createElement('aside');small.id='previewUpdateNotice';small.className='cc-preview-notice';small.hidden=true;small.setAttribute('role','status');
const smallTitle=document.createElement('strong'),smallInfo=document.createElement('p');
const smallNow=document.createElement('button'),smallLater=document.createElement('button'),smallClose=document.createElement('button');
for(const b of [smallNow,smallLater,smallClose])b.type='button';
smallNow.className='primary';smallNow.textContent='지금 업데이트';
smallLater.textContent='다음 실행 시 업데이트';smallClose.textContent='닫기';
small.append(smallTitle,smallInfo,smallNow,smallLater,smallClose);document.body.append(small);
const feedback=document.createElement('span');feedback.id='previewUpdateFeedback';feedback.setAttribute('role','status');feedback.setAttribute('aria-live','polite');feedback.style.cssText='font-size:12px;color:#d9ff57;display:block;margin:7px 0 4px';manual.parentElement?.append(feedback);
const deferKey='clipcatch-preview-deferred-update';
const storage={
 get(){try{return localStorage.getItem(deferKey)||'';}catch{return '';}},
 set(value){try{localStorage.setItem(deferKey,value);}catch{}},
 clear(){try{localStorage.removeItem(deferKey);}catch{}}
};

let state=null,paused=false,dismissed='',installing=false,checking=false,editingStarted=false;
let pendingCheck=null,autoDeferredVersion='',installFailure='';
function hasDraft(){
 if(($('urlInput')?.value||'').trim())return true;
 if(window.clipcatchHasUnsavedQuality?.())return true;
 if([...document.querySelectorAll('input[type=file]')].some(input=>input.files?.length))return true;
 try{
  const d=window.ClipCatchTrimUI?.getDraft?.();
  // Entering "구간 지정" is not editing. Only actual changes protect the draft.
  if(d&&(String(d.body||'').trim()||
   d.start!=='00:00:00'||d.end!=='00:00:30'||d.advanced||
   d.size!==76||String(d.color||'').toLowerCase()!=='#ffffff'||
   d.position!=='auto'||d.gaussianBlur||d.viewX!==50||d.viewY!==50))return true;
 }catch{return true;}
 return false;
}
function hasActiveJobs(st=state){
 return Number(st?.active_tasks)>0||(st?.jobs||[]).some(j=>j.status==='queued'||j.status==='downloading');
}
function isWorkProtected(st=state){
 return hasActiveJobs(st)||hasDraft()||editingStarted;
}
function canInstall(st=state){
 return !!st&&st.phase==='ready'&&!hasActiveJobs(st);
}
function isAvailable(st){
 return st?.channel==='preview'&&st?.app_update?.status==='available'&&typeof st.app_update.latest==='string'&&!!st.app_update.latest;
}
function closeFull(){
 if(full.open)full.close();
}
function hideUpdate(){
 closeFull();small.hidden=true;
}
async function api(path,body){
 const options={cache:'no-store',credentials:'same-origin'};
 if(body!==undefined){options.method='POST';options.headers={'Content-Type':'application/json'};options.body=JSON.stringify(body);}
 const response=await fetch(path,options);
 let json={};try{json=await response.json();}catch{}
 if(!response.ok)throw Error(json.error||'업데이트 요청에 실패했어요.');
 return json;
}
function renderUpdate(st){
 state=st;
 if(st?.channel!=='preview')return;
 if(st.app_update?.status==='error'&&installing){
  installing=false;
  installFailure=st.app_update.detail||'설치에 실패했어요. 업데이트 확인을 다시 실행해 주세요.';
  feedback.textContent=installFailure;
 }
 if(st.app_update?.status==='current'){
  if(!installing&&storage.get()===st.version)storage.clear(); // Do not erase deferral while a fresh release check is pending.
  hideUpdate();return;
 }
 if(paused){hideUpdate();return;}
 const status=st.app_update?.status;
 if(installing||status==='downloading'||status==='installing'){
  const p=Number(st.app_update?.percent||0);
  if(full.open){
   fullTitle.textContent=status==='installing'?'업데이트를 적용하고 있어요.':'업데이트 진행 중';
   fullInfo.textContent=status==='downloading'?'공식 실행파일을 확인하고 있어요. '+Math.round(p)+'%':'설치 후 프로그램을 다시 실행해요.';
   fullInstall.disabled=true;
  }else if(!small.hidden){
   smallTitle.textContent='클립캐치 업데이트 진행 중';
   smallInfo.textContent='파일 검증과 설치를 진행하고 있어요. 현재 작업은 더 시작하지 말아 주세요.';
   smallNow.disabled=smallLater.disabled=true;
  }
  return;
 }
 if(!isAvailable(st)){
  hideUpdate();return;
 }
 const version=st.app_update.latest;
 if(isWorkProtected(st)){
  closeFull();
  if(dismissed===version){small.hidden=true;return;}
  smallTitle.textContent='클립캐치 '+version+' 업데이트';
  smallInfo.textContent=hasActiveJobs(st)?
   '작업이 진행 중이에요. 작업을 완료한 후 지금 업데이트하거나 다음 실행으로 미뤄 주세요.':
   '현재 작업과 설정을 유지할 수 있어요. 지금 업데이트하면 미저장 내용이 사라질 수 있어요.';
  smallNow.disabled=!canInstall(st);
  smallNow.textContent=hasActiveJobs(st)?'작업 완료 후 업데이트':'지금 업데이트';
  smallLater.disabled=false;
  small.hidden=false;
  return;
 }
 small.hidden=true;
 fullTitle.textContent='새 버전이 있어요. 업데이트 후 이용해 주세요.';
 fullVersion.textContent='Preview V2 '+(st.version||uiVersion)+' → '+version;
 fullInfo.textContent='새 작업을 시작하기 전 업데이트를 진행해 주세요.\n기존에 저장한 파일은 유지돼요.';
 fullNotes.textContent=st.app_update.notes||'공식 GitHub 시험판 업데이트입니다.';
 fullError.textContent=installFailure;
 fullInstall.disabled=!canInstall(st)||installing;
 if(!full.open){full.showModal();fullInstall.focus();}
 // Previously deferred updates run on the next clean program launch.
 if(storage.get()&&autoDeferredVersion!==version&&canInstall(st)){
  autoDeferredVersion=version;
  setTimeout(()=>{
   if(!paused&&full.open&&isAvailable(state)&&!isWorkProtected(state)&&canInstall(state))void install(false);
  },350);
 }
}
async function install(confirmDraft){
 if(installing||!isAvailable(state)||!canInstall(state))return;
 if(isWorkProtected(state)){
  if(hasActiveJobs(state))return;
  if(!confirmDraft)return;
  const ok=window.confirm('입력 중인 문구·영상 구간·설정이 사라질 수 있어요. 지금 업데이트하고 다시 시작할까요?');
  if(!ok)return;
 }
 installing=true;installFailure='';
 fullInstall.disabled=true;smallNow.disabled=true;smallLater.disabled=true;
 const requestedVersion=state.app_update.latest;
 let accepted=false;
 try{
  const fresh=await api('/api/state');
  if(!isAvailable(fresh)||fresh.app_update.latest!==requestedVersion||!canInstall(fresh))throw Error('진행 중인 작업이 있거나 업데이트 정보가 변경됐어요.');
  await api('/api/install-app-update',{});
  accepted=true;
  storage.clear();feedback.textContent='업데이트 설치를 시작했어요.';
 }catch(error){
  installFailure=error.message||'업데이트 설치에 실패했어요.';
  feedback.textContent=installFailure;
  fullError.textContent=installFailure;
  smallInfo.textContent=installFailure;
 }finally{
  // Keep the update screen disabled after the installer accepts the command.
  // The process will restart or report its own error/rollback state.
  if(!accepted)installing=false;
  if(state)renderUpdate(state);
 }
}
fullInstall.onclick=()=>{void install(false);};
fullQuit.onclick=()=>{$('quitBtn')?.click();};
smallNow.onclick=()=>{void install(true);};
smallLater.onclick=()=>{
 if(!isAvailable(state))return;
 storage.set(state.app_update.latest);
 paused=true;hideUpdate();
 feedback.textContent='현재 작업은 그대로 유지하고 다음 실행에서 업데이트할게요.';
};
smallClose.onclick=()=>{dismissed=state?.app_update?.latest||'';small.hidden=true;};

async function check(automatic){
 if(checking||installing||paused||state?.channel!=='preview')return;
 if(automatic&&(isAvailable(state)||Date.now()<Number(state.update_next_check_at||0)))return;
 checking=true;
 if(!automatic)feedback.textContent='최신 시험판을 확인하고 있어요.';
 try{
  await api('/api/check-app-update',{automatic});
  if(typeof poll==='function')await poll();
 }catch(error){if(!automatic)feedback.textContent=error.message||'업데이트 확인 실패';}
 finally{checking=false;}
}
function activity(event){
 const target=event?.target;
 if(event?.isTrusted&&!target?.closest?.('#previewUpdateNotice,#previewUpdateFullDialog,#checkAppUpdate')){
  if((event.type==='input'||event.type==='change'||event.type==='pointerdown')&&
    target?.closest?.('#ccwEdit,#qualityPanel,#premierePanel,#browserLinkPanel')){
   editingStarted=true;
  }
  if(event.type==='click'&&target?.closest?.('#ccwEdit,#qualityPanel button,#premierePanel button,#browserLinkPanel button')){
   editingStarted=true;
  }
 }
 if(document.visibilityState==='hidden'||pendingCheck||paused||full.open)return;
 pendingCheck=setTimeout(()=>{pendingCheck=null;void check(true);},350);
}
function beforeWorkClick(event){
 const target=event.target;
 // Navigating to start new work ends a finished/idle editing session.
 if(event.isTrusted&&target?.closest?.('.workspace-tabs [role=tab]')&&!hasDraft()&&!hasActiveJobs(state))editingStarted=false;
 if(!event.isTrusted||!isAvailable(state)||paused||isWorkProtected(state))return;
 if(target?.closest?.('.workspace-tabs [role=tab],#ccwPart,#ccwAll,#downloadBtn,#ccwTrimOnly,#ccwCreateCarousel')){
  event.preventDefault();event.stopImmediatePropagation();
  renderUpdate(state);
 }
}
document.addEventListener('click',beforeWorkClick,true);
for(const type of ['click','keydown','input','change','pointerdown'])document.addEventListener(type,activity,true);
for(const type of ['focus','pageshow','clipcatch-open','online'])window.addEventListener(type,activity);
document.addEventListener('visibilitychange',activity);
window.addEventListener('pagehide',()=>{if(pendingCheck)clearTimeout(pendingCheck);});
manual.onclick=()=>{paused=false;dismissed='';installFailure='';void check(false);};
const oldRender=render;
render=function(st){oldRender(st);renderUpdate(st);};
if(lastState)renderUpdate(lastState);
window.ClipCatchPreviewUpdate={hasDraft,hasActiveJobs,isWorkProtected,check};
})();
