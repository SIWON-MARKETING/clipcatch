// Preview V2: no startup checks, no periodic timer and no automatic install.
// The user's one click explicitly starts discovery + verified update transaction.
(() => {
  'use strict';
  const old=document.getElementById('checkAppUpdate');
  if(!old)return;
  // The shared stable UI already bound a "check only" listener. Replace it
  // for Preview exclusively so one click performs the entire requested flow.
  const button=old.cloneNode(true);
  old.replaceWith(button);
  button.textContent='시험판 업데이트';
  button.setAttribute('aria-label','시험판 새 버전 확인 후 업데이트하기');
  const footer=document.getElementById('installAppUpdateFooter');
  const header=document.getElementById('installAppUpdate');
  for(const el of [footer,header]){
    if(el)el.style.setProperty('display','none','important');
  }
  const note=document.createElement('span');
  note.id='previewManualUpdateStatus';
  note.setAttribute('role','status');
  note.setAttribute('aria-live','polite');
  note.style.cssText='font-size:12px;color:#c4d6df;display:block;margin:7px 0 4px';
  button.parentElement?.append(note);
  let updating=false;
  const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  function status(text,error=false){
    note.textContent=text;
    note.style.color=error?'#ffbfc6':'#d9ff57';
  }
  async function json(url,options={}){
    const res=await fetch(url,{credentials:'same-origin',cache:'no-store',...options});
    let payload={};
    try{payload=await res.json();}catch{}
    if(!res.ok)throw Error(payload.error||'업데이트 요청이 실패했어. ('+res.status+')');
    return payload;
  }
  async function run(){
    if(updating)return;
    updating=true;button.disabled=true;
    status('조직 GitHub에서 최신 시험판을 확인하는 중...');
    try{
      const started=await json('/api/check-app-update',{
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({automatic:false})
      });
      if(started.skipped && !started.already_running){
        throw Error('업데이트 확인이 제한됐어. 잠시 후 다시 눌러줘.');
      }
      let state=null;
      const until=Date.now()+45000;
      while(Date.now()<until){
        await sleep(650);
        state=await json('/api/state');
        const stage=state.app_update?.status;
        if(stage==='checking'||!stage)continue;
        if(stage==='available'||stage==='current'||stage==='error'||stage==='unavailable')break;
      }
      if(!state)throw Error('업데이트 상태를 확인하지 못했어.');
      const u=state.app_update||{};
      if(u.status==='checking')throw Error('업데이트 확인이 끝나지 않았어. 다시 눌러줘.');
      if(u.status==='current'){
        status('최신 시험판이야. 설치할 업데이트가 없어.');
        return;
      }
      if(u.status!=='available')throw Error(u.detail||'새 시험판을 확인하지 못했어.');
      if(Number(state.active_tasks)>0||(state.jobs||[]).some(j=>j.status==='queued'||j.status==='downloading')){
        throw Error('다운로드가 진행 중이야. 완료 후 업데이트를 눌러줘.');
      }
      status('시험판 '+u.latest+' 업데이트를 검증하고 설치하는 중...');
      await json('/api/install-app-update',{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'});
      status('설치 요청 완료. 실행파일 검증 뒤 프로그램이 다시 열려.');
    }catch(error){
      status('업데이트 실패: '+(error.message||'알 수 없는 오류'),true);
    }finally{
      updating=false;button.disabled=false;
    }
  }
  button.addEventListener('click',run);
  window.ClipCatchPreviewManualUpdate={run};
})();
