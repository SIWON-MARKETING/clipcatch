// Progressive enhancement: keep the existing video download panel intact.
// Split six time fields, apply the GitHub dotbogi-a body layout in Basic mode,
// and connect only the Preview segment buttons to the real local job API.
(() => {
  'use strict';
  const $=id=>document.getElementById(id);
  if (!$('ccwWorkflow')||!$('ccwStart')||!$('ccwEnd')||!window.ClipCatchTrimUI) return;

  const start=$('ccwStart'),end=$('ccwEnd'),container=document.querySelector('.ccw-times');
  const clock=(prefix,label,value)=> {
    const group=document.createElement('div');
    group.className='ccw-clock';group.setAttribute('role','group');group.setAttribute('aria-label',label+' 시간');
    const caption=document.createElement('div');caption.className='ccw-clock-title';caption.textContent=label;group.append(caption);
    const cells=document.createElement('div');cells.className='ccw-clock-cells';
    const vals=value.split(':');
    for(const [i,part] of ['시','분','초'].entries()){
      const wrap=document.createElement('label');wrap.className='ccw-clock-part';
      const field=document.createElement('input');
      field.id='ccw'+prefix+['Hour','Minute','Second'][i];
      field.type='number';field.inputMode='numeric';field.min='0';field.max=i===0?'23':'59';
      field.step='1';field.value=String(Number(vals[i]));field.setAttribute('aria-label',label+' '+part);
      const unit=document.createElement('span');unit.textContent=part;
      wrap.append(field,unit);cells.append(wrap);
      if(i<2){const dot=document.createElement('span');dot.className='ccw-clock-colon';dot.textContent=':';cells.append(dot);}
      // If a field starts at 0, the first typed digit replaces it.
      // Also normalize pasted/typed leading zeroes (e.g. 0165 -> 165).
      field.addEventListener('input',()=>{
        if(/^0+\\d+$/.test(field.value))field.value=field.value.replace(/^0+(?=\\d)/,'');
        syncClock();
      });
      field.addEventListener('blur',()=>{
        const n=Number(field.value);
        if(field.value.trim()!==''&&Number.isFinite(n)&&n>=0&&n<=Number(field.max))
          field.value=String(Math.floor(n));
        syncClock();
      });
      field.addEventListener('keydown',ev=>{
        if(/^\\d$/.test(ev.key)&&!ev.ctrlKey&&!ev.metaKey&&!ev.altKey&&field.value==='0'){
          ev.preventDefault();field.value=ev.key;syncClock();return;
        }
        if(ev.key==='ArrowRight'&&i<2){ev.preventDefault();$('ccw'+prefix+['Minute','Second'][i]).focus();}
      });
    }
    group.append(cells);return group;
  };
  const sh=clock('Start','시작',start.value),eh=clock('End','종료',end.value);
  const tilde=document.createElement('span');tilde.className='ccw-between';tilde.textContent='→';tilde.setAttribute('aria-hidden','true');
  start.type='hidden';end.type='hidden';
  container.replaceChildren(start,end,sh,tilde,eh);
  const parts=prefix=>[...document.querySelectorAll('#ccw'+prefix+'Hour, #ccw'+prefix+'Minute, #ccw'+prefix+'Second')];
  function seconds(prefix){
    const fields=parts(prefix);const arr=fields.map(f=>f.value.trim());
    if(arr.some(x=>x===''||!/^\d{1,2}$/.test(x)))return null;
    const [h,m,s]=arr.map(Number);
    if(h>23||m>59||s>59)return null;
    return 3600*h+60*m+s;
  }
  function syncClock(){
    const a=seconds('Start'),b=seconds('End');
    start.value=a===null?'':window.ClipCatchTrimUI.formatTime(a);
    end.value=b===null?'':window.ClipCatchTrimUI.formatTime(b);
    start.dispatchEvent(new Event('input',{bubbles:true}));
    end.dispatchEvent(new Event('input',{bubbles:true}));
    const valid=a!==null&&b!==null&&a<b&&b-a<=3600;
    for(const f of [...parts('Start'),...parts('End')])f.setAttribute('aria-invalid',String(!valid));
    if(a!==null&&b!==null&&b-a>3600)$('ccwTimeHint').textContent='한 번에 최대 60분까지 지정할 수 있어.';
    return {start:a,end:b,valid};
  }
  syncClock();

  const css=document.createElement('link');css.rel='stylesheet';css.href='/segment-enhancement.css';document.head.append(css);
  // Preview-only layout cleanup: move existing controls, never replace their
  // inputs, data, click handlers, download requests or render settings.
  const edit=$('ccwEdit'),actions=$('ccwTrimActions');
  if(edit&&actions)edit.append(actions);
  const title=edit?.querySelector('.ccw-rowtitle');
  if(title){title.firstChild.textContent='영상 구간';title.querySelector('small')?.remove();}
  const preview=edit?.querySelector('.ccw-preview-area'),frame=$('ccwFrame');
  const previewOptions=preview?.querySelector('.ccw-preview-options');
  if(preview&&frame&&previewOptions)frame.after(previewOptions);
  const previewTitle=preview?.querySelector('.ccw-preview-header span:first-child');
  if(previewTitle)previewTitle.textContent='미리보기';
  const blurHint=previewOptions?.querySelector('small');
  if(blurHint)blurHint.textContent='원본 전체 표시';
  const hint=$('ccwModeHint');if(hint)hint.textContent='';
  const info=$('ccwPreviewEmpty');
  if(info)info.textContent='직접 MP4 링크만 영상 미리보기 지원\n다른 링크도 문구와 위치는 출력에 반영돼요';
  const editNotice=edit?.querySelector('.ccw-edit-notice');
  if(editNotice)editNotice.hidden=true;
  const previewNote=preview?.querySelector('.ccw-preview-note');
  if(previewNote)previewNote.hidden=true;
  const buttons={clip:$('ccwTrimOnly'),carousel:$('ccwCreateCarousel')};
  // Replace only prototype trim buttons; retain the original full-download button.
  for(const kind of Object.keys(buttons)){
    const copy=buttons[kind].cloneNode(true);
    buttons[kind].replaceWith(copy);buttons[kind]=copy;
  }
  let activeJob='',started=0,poller=null,working=false;
  const now=()=>typeof performance!=='undefined'&&performance.now?performance.now():Date.now();
  const secondsText=(elapsed)=>(Math.round(elapsed*10)/10).toFixed(1)+'초';
  function feedback(message,error=false){
    const box=$('ccwInlineStatus');if(!box)return;
    box.hidden=false;box.textContent=message;box.dataset.error=String(error);
  }
  function finish(){
    if(poller){clearInterval(poller);poller=null;}
    activeJob='';working=false;
    for(const el of Object.values(buttons))el.disabled=false;
  }
  async function submit(kind){
    if(working)return;
    const r=syncClock();
    if(!r.valid){feedback('시작·종료 시간을 확인해줘. 한 번에 최대 60분까지 지정할 수 있어.',true);return;}
    const links=$('urlInput').value.match(/https?:\/\/[^\s]+/g)||[];
    if(links.length!==1){feedback('영상 링크는 한 개만 입력해줘.',true);return;}
    const st=window.ClipCatchTrimUI.getDraft();
    if(kind==='carousel'&&!String(st.body||'').trim()){
      feedback('영상 캐러셀에는 본문 문구가 필요해.',true);$('ccwCopy').focus();return;
    }
    const payload={
      url:links[0],start_seconds:r.start,end_seconds:r.end,kind,
      caption:kind==='carousel'?st.body:'',
      advanced:!!st.advanced,size:st.size,color:st.color,
      x:st.x,y:st.y,position:st.position,fit:st.fit,
      gaussian_blur:!!st.gaussianBlur,view_x:st.viewX,view_y:st.viewY
    };
    working=true;started=now();for(const el of Object.values(buttons))el.disabled=true;
    feedback(kind==='carousel'?'구간 다운로드 및 영상 캐러셀 작업 등록 중...':'선택 구간 다운로드 등록 중...');
    try{
      const response=await fetch('/api/segment',{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});
      let data;try{data=await response.json();}catch{data={error:'서버 응답을 읽지 못했어.'};}
      if(!response.ok)throw Error(data.error||'구간 작업을 등록하지 못했어.');
      activeJob=data.job_id;
      feedback(kind==='carousel'?'영상 캐러셀을 만드는 중...':'선택 구간을 다운로드하는 중...');
      poller=setInterval(pollJob,1200);await pollJob();
    }catch(e){feedback(e.message||'다운로드 요청이 실패했어.',true);finish();}
  }
  async function pollJob(){
    if(!activeJob)return;
    try{
      const response=await fetch('/api/state',{credentials:'same-origin',cache:'no-store'});
      if(!response.ok)return;
      const data=await response.json(),job=(data.jobs||[]).find(j=>j.id===activeJob);
      if(!job)return;
      if(job.status==='done'){
        const elapsed=Number(job.duration_seconds)>0?Number(job.duration_seconds):(now()-started)/1000;
        feedback('저장 완료 ('+secondsText(elapsed)+') · '+(job.file||'파일을 저장했어.')+' · 아래 [저장 폴더]에서 확인해줘.');
        finish();
      }else if(job.status==='error'||job.status==='cancelled'){
        feedback(job.error_title||job.detail||'영상 작업에 실패했어.',true);finish();
      }else{
        feedback((job.detail||'영상 다운로드 중...')+
          (Number.isFinite(job.percent)?' '+Math.round(job.percent)+'%':''));
      }
    }catch(e){ /* preserve job state and retry on the next poll */ }
  }
  buttons.clip.addEventListener('click',()=>submit('clip'));
  buttons.carousel.addEventListener('click',()=>submit('carousel'));
  fetch('/api/segment/preset',{credentials:'same-origin'}).then(r=>r.json()).then(d=>{
    const note=document.querySelector('.ccw-preview-note');
    // Keep an actionable warning; remove repetitive default-layout descriptions.
    if(note){
      note.hidden=!!d.installed_font;
      note.textContent=d.installed_font?'':'ONE Mobile POP 글꼴을 설치해야 캐러셀 MP4로 출력할 수 있어.';
    }
  }).catch(()=>{});
  window.ClipCatchSegmentV2={
    clock:()=>({start:seconds('Start'),end:seconds('End')}),
    geometry:text=>window.ClipCatchTrimUI.geometry(text),submit
  };
  window.ClipCatchTrimUI.refresh();
})();
