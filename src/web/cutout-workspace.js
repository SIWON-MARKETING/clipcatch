(()=>{'use strict';
window.createCutoutWorkspace=function(panel){
 const css=document.createElement('style');css.textContent=
 '#cutoutPreviewPanel{color:#e7edf3;background:#17212a;border:1px solid #354252;border-radius:13px;padding:20px;margin-top:14px}'+
 '#cutoutPreviewPanel h2,#cutoutPreviewPanel h3{margin:0 0 8px}#cutoutPreviewPanel h2{font-size:21px}#cutoutPreviewPanel h3{font-size:14px}'+
 '.ccbg-note{color:#aab8c4;font-size:13px;line-height:1.65;margin:7px 0}.ccbg-row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.ccbg-space{flex:1}'+
 '.ccbg-btn{color:#e7edf3;background:#263540;border:1px solid #475865;border-radius:7px;padding:9px 13px;font:inherit;cursor:pointer}.ccbg-btn:hover:not(:disabled){background:#354652}'+
 '.ccbg-btn:disabled{opacity:.42;cursor:not-allowed}.ccbg-btn.primary{background:#d9ff69;color:#182212;border-color:#d9ff69;font-weight:700}.ccbg-btn[aria-pressed=true]{color:#d9ff69;border-color:#d9ff69}'+
 '.ccbg-drop{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:8px;min-height:110px;padding:16px;border:1px dashed #657784;border-radius:10px;background:#1c2933;text-align:center;cursor:pointer;margin:14px 0}.ccbg-drop.drag{border-color:#d9ff69;background:#26392c}'+
 '.ccbg-grid{display:grid;grid-template-columns:1fr 1fr;gap:12px;margin-top:14px}.ccbg-card{min-width:0;border:1px solid #354252;border-radius:10px;background:#131d26;overflow:hidden}.ccbg-head{display:flex;align-items:center;justify-content:space-between;padding:10px 12px;gap:8px}'+
 '.ccbg-stage{height:390px;min-height:220px;display:flex;justify-content:center;align-items:center;overflow:hidden;background:#0c141c;color:#9aabb8;font-size:13px;text-align:center;position:relative}.ccbg-stage img{display:block;max-width:100%;max-height:100%;width:auto;height:auto;user-select:none;touch-action:none}'+
 '.ccbg-stage.check{background-color:#c8cdd0;background-image:conic-gradient(#e6e8ea 25%,#c4c9cd 0 50%,#e6e8ea 0 75%,#c4c9cd 0);background-size:20px 20px;color:#40505b}.ccbg-stage.white{background:#fff;color:#596774}.ccbg-stage.dark{background:#111;color:#bbb}.ccbg-stage.pink{background:#e8a9bd;color:#4f3943}'+
 '.ccbg-tools{padding:10px 12px}.ccbg-status{background:#111b23;border:1px solid #354252;padding:11px 13px;border-radius:8px;white-space:pre-wrap;overflow-wrap:anywhere;font-size:13px;line-height:1.5;margin:12px 0}.ccbg-status.err{border-color:#a65353;color:#ffb4b4}.ccbg-status.working{border-color:#9aaa60;color:#d9ff69}.ccbg-shrunk{color:#ffd98a;font-size:13px;line-height:1.5;margin:12px 0}'+
 '.ccbg-setup{padding:12px;border:1px solid #475865;border-radius:8px;margin:12px 0}.ccbg-setup input[type=text]{width:100%;box-sizing:border-box;padding:9px;border:1px solid #485966;background:#0e1820;color:#edf3f7;border-radius:6px;margin:6px 0}'+
 '.ccbg-select{background:#263540;color:#edf3f7;border:1px solid #475865;border-radius:6px;padding:7px;max-width:100%}.ccbg-candidates{display:flex;gap:8px;flex-wrap:wrap;margin:10px 0}.ccbg-candidate{width:115px;display:flex;flex-direction:column;gap:5px;align-items:center;padding:5px;font-size:11px}.ccbg-candidate img{width:100%;height:76px;object-fit:contain;background:#ced3d6;border-radius:4px}'+
 '.ccbg-details{border-top:1px solid #354252;padding-top:10px;margin-top:12px}.ccbg-details summary{cursor:pointer;color:#bdc8d1;font-size:13px}.ccbg-info{white-space:pre-wrap;overflow-wrap:anywhere;font-size:12px;color:#bac6d0}.ccbg-stage[hidden],#cutoutPreviewPanel [hidden]{display:none!important}'+
 '.ccbg-noengine>:not(.ccbg-row:first-child):not(.ccbg-engine),.ccbg-noengine [data-id=close]{display:none!important}.ccbg-engine{padding:16px;border:1px solid #475865;border-radius:10px;background:#1c2933;margin:14px 0}.ccbg-engine p{white-space:pre-line}'+
 '.ccbg-bar{height:8px;border-radius:4px;background:#0e1820;overflow:hidden;margin:12px 0}.ccbg-bar i{display:block;height:100%;width:0;background:#d9ff69;transition:width .4s}'+
 '@media(max-width:760px){.ccbg-grid{grid-template-columns:1fr}.ccbg-stage{height:280px}#cutoutPreviewPanel{padding:12px}}';
 document.head.append(css);
 panel.innerHTML=
 '<div class="ccbg-row"><h2>배경 제거</h2><span class="ccbg-space"></span><button type="button" class="ccbg-btn" data-id="close" disabled>작업 종료</button></div>'+
 '<p class="ccbg-note">사진을 넣으면 자동으로 배경을 제거합니다. 결과는 투명 PNG로 복사하거나 저장하세요.</p>'+
 '<div class="ccbg-engine" data-id="engine" hidden><h3>배경 제거 엔진 설치</h3><p class="ccbg-note" data-id="engineText"></p><div class="ccbg-bar" data-id="engineBar" hidden><i></i></div><p class="ccbg-status" data-id="engineStatus" role="status" aria-live="polite" hidden></p>'+
 '<div class="ccbg-row"><button class="ccbg-btn primary" type="button" data-id="engineStart">설치 시작</button><button class="ccbg-btn" type="button" data-id="engineStop" hidden>설치 멈추기</button></div></div>'+
 '<div class="ccbg-setup" data-id="setup" hidden><h3>배경 제거 엔진 연결</h3><p class="ccbg-note" data-id="setupNote">기존 모델과 Python 환경을 사용합니다.</p>'+
 '<label class="ccbg-note">기존 테스트 폴더 (.venv가 있는 폴더)<input type="text" data-id="root" placeholder="기존 ClipCatch_cutout_test 폴더 경로"></label>'+
 '<div class="ccbg-row"><button class="ccbg-btn primary" type="button" data-id="connect">연결</button><button class="ccbg-btn" type="button" data-id="install">V5 ZIP 선택</button><input type="file" data-id="zip" accept=".zip,application/zip" hidden></div><p class="ccbg-note" data-id="models"></p></div>'+
 '<div class="ccbg-drop" data-id="drop" role="button" tabindex="0" aria-label="이미지 선택 또는 드래그"><strong>사진을 끌어다 놓거나 클릭해서 선택</strong><span class="ccbg-note">Ctrl+V 붙여넣기 · JPG, PNG, WEBP</span><input type="file" data-id="file" accept="image/*" multiple hidden></div>'+
 '<div class="ccbg-row" data-id="queue" hidden><button type="button" class="ccbg-btn" data-id="prev">이전</button><select class="ccbg-select" data-id="files" aria-label="사진 선택"></select><button type="button" class="ccbg-btn" data-id="next">다음</button></div>'+
 '<div class="ccbg-status" data-id="status" role="status" aria-live="polite">기존 배경 제거 엔진 확인 중</div>'+
 '<p class="ccbg-shrunk" data-id="shrunk" role="note" hidden></p>'+
 '<div class="ccbg-grid"><div class="ccbg-card"><div class="ccbg-head"><h3>원본</h3><span class="ccbg-note" data-id="name"></span></div><div class="ccbg-stage"><span data-id="origEmpty">사진을 추가하세요.</span><img data-id="orig" alt="원본 사진" hidden draggable="false"></div></div>'+
 '<div class="ccbg-card"><div class="ccbg-head"><h3>배경 제거 결과</h3><select class="ccbg-select" data-id="bg" aria-label="미리보기 배경"><option value="check">체크무늬</option><option value="white">흰색</option><option value="dark">검정</option><option value="pink">분홍</option></select></div>'+
 '<div class="ccbg-stage check" data-id="resultStage"><span data-id="resultEmpty">자동 제거 결과가 여기에 표시됩니다.</span><img data-id="result" alt="배경을 제거한 사진" hidden draggable="false"></div>'+
 '<div class="ccbg-tools"><div class="ccbg-row"><button type="button" class="ccbg-btn primary" data-id="copy" disabled>PNG 복사</button><button type="button" class="ccbg-btn" data-id="save" disabled>PNG 저장</button><button type="button" class="ccbg-btn" data-id="auto" disabled>다시 처리</button></div></div></div></div>'+
 '<div class="ccbg-details"><h3>선택 보정</h3><div class="ccbg-row"><button class="ccbg-btn" data-id="remove" type="button" aria-pressed="false" disabled>클릭 제거</button><button class="ccbg-btn" data-id="restore" type="button" aria-pressed="false" disabled>클릭 복원</button><button class="ccbg-btn" data-id="other" type="button" disabled>다른 범위</button><button class="ccbg-btn" data-id="undo" type="button" disabled>되돌리기</button></div><p class="ccbg-note" data-id="hint">자동 결과가 아쉬운 경우에만 사용하세요.</p>'+
 '<details><summary>세부 보정 및 다른 결과</summary><div class="ccbg-row" style="margin:10px 0"><button class="ccbg-btn" data-id="erase" type="button" aria-pressed="false" disabled>지우개</button><button class="ccbg-btn" data-id="keep" type="button" aria-pressed="false" disabled>복원 브러시</button><label class="ccbg-note">크기 <input data-id="radius" type="range" min="2" max="60" value="12"></label><button class="ccbg-btn" data-id="refine" type="button" disabled>외곽선 보정</button></div><div class="ccbg-candidates" data-id="candidates"></div><pre class="ccbg-info" data-id="diag"></pre></details></div>';
 const $=id=>panel.querySelector('[data-id="'+id+'"]');
 const fresh=()=>Array.from(crypto.getRandomValues(new Uint8Array(16)),x=>x.toString(16).padStart(2,'0')).join('');
 let owner=fresh();try{const s=sessionStorage.getItem('clipcatch-cutout-session');if(s&&/^[a-f0-9]{32}$/.test(s))owner=s;else sessionStorage.setItem('clipcatch-cutout-session',owner)}catch(_){}
 const prefix='/api/cutout-preview/';
 let ready=false,gpu=false,busy=false,hasOriginal=false,hasResult=false,dirty=false,mode='',smartCount=0,items=[],index=-1,fileName='image.png',stroke=null,candidates=[];
 let progressTimer=null,warming=null;
 // An engine that only got ready in advance holds no work of the user.
 window.clipcatchHasOpenCutout=()=>busy||hasOriginal;
 function message(text,kind=''){const n=$('status');n.textContent=text;n.className='ccbg-status'+(kind?' '+kind:'')}
 async function request(op,data,raw=false,query=''){
  const headers={'X-ClipCatch-Cutout-Session':owner};
  const opts={cache:'no-store',headers};
  if(data!==undefined){opts.method='POST';opts.body=raw?data:JSON.stringify(data);if(!raw)headers['Content-Type']='application/json'}
  const res=await fetch(prefix+op+query,opts);
  if(!res.ok){let d={};try{d=await res.json()}catch(_){}const e=new Error(d.error||'요청 실패 (HTTP '+res.status+')');e.status=res.status;throw e}
  return op==='png'?res.blob():res.json();
 }
 function controls(){
  for(const id of ['connect','install','prev','next','files','file','close','auto','copy','save','remove','restore','other','undo','erase','keep','refine'])$(id).disabled=busy;
  $('close').disabled=busy||!ready;
  $('auto').disabled=busy||!hasOriginal;
  for(const id of ['copy','save','remove','restore','undo','erase','keep','refine'])$(id).disabled=busy||!hasResult;
  $('other').disabled=busy||!hasResult||smartCount<2;
  $('prev').disabled=busy||index<=0;$('next').disabled=busy||index<0||index>=items.length-1;
  $('drop').setAttribute('aria-disabled',String(busy));
  for(const n of $('candidates').querySelectorAll('button'))n.disabled=busy||!hasResult;
 }
 function setupState(d,show=false){
  if(d.root&&!$('root').value)$('root').value=d.root;
  $('setup').hidden=!show&&d.configured&&d.primary;
  $('setupNote').textContent=d.python?(d.configured?'기존 V5 엔진을 찾았습니다. 연결하면 바로 사용할 수 있습니다.':'Python 환경은 있지만 V5 엔진 파일이 없습니다. 기존 V5 ZIP을 선택해 주세요.'):'기존 누끼 테스트 폴더(.venv 및 cache)를 연결해 주세요.';
  $('models').textContent='확인된 모델: '+(d.models?.join(', ')||'없음')+(d.missing?.length?' / 누락: '+d.missing.join(', '):'');
 }
 // A PC without the engine shows only its installation. broken: it is installed, but does not start.
 let engineTimer=null,rate=[],offer=null;
 const gb=n=>(n/1e9).toFixed(1)+'GB';
 function engineText(broken){
  const o=offer||{},c=o.card||{};
  return (broken?'설치된 배경 제거 엔진이 실행되지 않습니다. 다시 설치하면 고칠 수 있습니다.':'이 PC에서 배경 제거를 쓰려면 엔진을 한 번만 설치하면 됩니다.')+
   (o.download?'\n내려받기 '+gb(o.download)+' · 필요한 디스크 공간 '+gb(o.disk)+' · 인터넷 속도에 따라 2~20분':'')+
   (!offer?'':c.usable?'\n'+c.name+' 그래픽카드로 처리합니다. 사진 한 장에 보통 1~10초 걸립니다.'+(c.old?'\n먼저 NVIDIA 드라이버를 최신으로 업데이트해 주세요 (현재 '+c.driver+', 580 이상 필요). 업데이트 전에는 느리게 처리합니다.':''):'\n배경 제거에 쓸 수 있는 NVIDIA 그래픽카드가 없어 느리게 처리합니다. 사진 한 장에 20초~1분 정도 걸립니다.'+(o.memory&&o.memory<12e9?'\n이 PC는 메모리가 '+Math.round(o.memory/2**30)+'GB라서 더 오래 걸리거나 실패할 수 있습니다.':''))+
   '\n설치하는 동안 다른 탭을 써도 됩니다. 사진은 이 PC 안에서만 처리합니다.';
 }
 function engineState(d,broken=false){
  const s=d.setup||{},need=!ready&&(broken||!d.ready&&!d.active&&(!!d.offer||s.running));
  offer=d.offer||offer;
  panel.classList.toggle('ccbg-noengine',need);$('engine').hidden=!need;
  if(!need)return false;
  $('engineText').textContent=engineText(broken);
  $('engineStart').hidden=!!s.running;$('engineStop').hidden=!s.running;$('engineBar').hidden=!s.running;
  $('engineStart').textContent=broken?'다시 설치':s.error?'다시 시도':'설치 시작';
  const n=$('engineStatus');n.hidden=!s.running&&!s.error;n.className='ccbg-status '+(s.running?'working':'err');n.textContent=s.error||'';
  if(s.running){
   const now=performance.now();rate=rate.filter(x=>now-x[0]<20000);rate.push([now,s.done]);
   const speed=rate.length>3?(s.done-rate[0][1])/(now-rate[0][0])*1000:0,left=speed>1e5?(s.total-s.done)/speed:0,loading=s.done<s.total;
   $('engineBar').firstChild.style.width=(s.total?100*s.done/s.total:0)+'%';
   n.textContent=(loading||s.step!=='내려받는 중'?s.step||'설치 준비':'내려받은 파일을 푸는 중')+(s.total&&loading&&s.done?' · '+gb(s.done)+' / '+gb(s.total)+(left?' · 약 '+(left<90?Math.ceil(left/10)*10+'초':Math.round(left/60)+'분')+' 남음':''):'');
   if(!engineTimer)engineTimer=setInterval(watchEngine,1000);
  }
  return true;
 }
 async function watchEngine(){
  let d;try{d=await request('status')}catch(_){return}
  if(!d.setup?.running){clearInterval(engineTimer);engineTimer=null;rate=[]}
  if(!engineState(d)&&d.ready){message('설치했습니다. 엔진을 처음 시작하는 중입니다.','working');warmUp('설치가 끝났습니다. 사진을 넣으면 자동으로 처리합니다.')}
 }
 $('engineStart').onclick=async()=>{
  $('engineStart').disabled=true;
  try{await request('setup',{});rate=[];await watchEngine()}
  catch(e){const n=$('engineStatus');n.hidden=false;n.className='ccbg-status err';n.textContent=e.message}
  finally{$('engineStart').disabled=false}
 };
 $('engineStop').onclick=async()=>{try{await request('setup-stop',{});await watchEngine()}catch(_){}};
 async function inspect(announce=false){
  try{const d=await request('status');if(engineState(d))return d;setupState(d);if(announce&&!ready&&!busy)message(d.configured&&d.primary?'준비 완료 · 이미지를 넣으면 자동으로 처리합니다.':'기존 엔진 연결이 필요합니다. 위의 연결 설정을 확인하세요.');return d}catch(e){if(announce)message(e.message,'err');return null}
 }
 async function connect(warm=false){
  const d=await request('start',{root:$('setup').hidden?'':$('root').value.trim(),warm});
  if(!d.ready)throw Error('배경 제거 엔진을 시작하지 못했습니다.');
  ready=true;gpu=d.gpu===true;$('setup').hidden=true;
 }
 // Loading the models takes several seconds, so it starts while the user is still choosing a photo.
 function warmUp(installed=''){
  if(warming||busy||ready)return;
  warming=(async()=>{const d=await inspect(!installed);if(d?.ready&&!d.active&&!ready)await connect(true);if(installed)message(installed)})().catch(failed).finally(()=>{warming=null;controls()});
 }
 // The engine is there but does not start, e.g. because an antivirus program removed a file: offer to install it again.
 async function failed(e){if(e?.status===503)try{engineState(await request('status',undefined,false,'?offer=1'),true)}catch(_){}}
 function setImage(id,src){const n=$(id);if(src){n.src=src;n.hidden=false}else{n.removeAttribute('src');n.hidden=true}$(id==='orig'?'origEmpty':'resultEmpty').hidden=!!src}
 function setMode(v){
  mode=v;
  for(const id of ['remove','restore','erase','keep'])$(id).setAttribute('aria-pressed',String(mode===id));
  $('orig').style.cursor=mode==='restore'?'crosshair':'default';
  $('result').style.cursor=mode&&mode!=='restore'?'crosshair':'default';
  $('hint').textContent=({remove:'오른쪽 결과에서 지울 물체를 클릭하세요.',restore:'왼쪽 원본에서 되살릴 물체를 클릭하세요.',erase:'오른쪽 결과를 드래그해 지우세요.',keep:'오른쪽 결과를 드래그해 복원하세요.'})[mode]||'자동 결과가 아쉬운 경우에만 사용하세요.';
 }
 function showCandidates(){
  $('candidates').replaceChildren();
  for(const c of candidates){if(typeof c.preview!=='string'||!c.preview.startsWith('data:image/png;base64,'))continue;
   const b=document.createElement('button');b.type='button';b.className='ccbg-btn ccbg-candidate';
   const img=document.createElement('img');img.src=c.preview;img.alt='';
   const label=document.createElement('span');label.textContent=c.label||'후보';
   b.append(img,label);b.onclick=()=>edit('choose',{index:c.index},'다른 결과 적용 중');$('candidates').append(b);
  }
 }
 function apply(d){
  if(!d||typeof d.result!=='string'||!d.result.startsWith('data:image/png;base64,'))throw Error('유효한 배경 제거 결과를 받지 못했습니다.');
  setImage('result',d.result);hasResult=true;dirty=true;
  smartCount=Number(d.smartCount||0);$('other').textContent=smartCount>1?'다른 범위 ('+(Number(d.smartIndex||0)+1)+'/'+smartCount+')':'다른 범위';
  if(Array.isArray(d.candidates)){candidates=d.candidates;showCandidates()}
  if(d.diagnostics){const x=d.diagnostics;$('diag').textContent=[x.chosen?'선택: '+x.chosen:'',Number.isFinite(x.elapsed)?'AI 처리: '+x.elapsed+'초':'',...(x.flags||[]),...(x.warnings||[])].filter(Boolean).join('\n')}
  return d;
 }
 // Both models ran but saw nothing to cut out, e.g. in a landscape. Other failures keep the engine's own words.
 function plainError(m){return /usable foreground/.test(m)&&/Invalid BiRefNet mask/.test(m)?'사진에서 대상과 배경을 구분하지 못했습니다. 인물이나 물건이 또렷하게 보이는 사진을 넣어 주세요.':m}
 async function run(label,task){
  if(busy)return;busy=true;controls();const start=performance.now();
  message(label,'working');
  progressTimer=setInterval(async()=>{try{const d=await request('status');if(busy)message((d.busy&&d.stage?d.stage:label)+' · '+((performance.now()-start)/1000).toFixed(1)+'초','working')}catch(_){}},1000);
  try{const d=await task();message((d?.label||'완료')+' · '+((performance.now()-start)/1000).toFixed(1)+'초'+(d?.seconds?' / AI '+d.seconds.toFixed(2)+'초'+(gpu?' · 그래픽카드 사용':''):''));return d}
  catch(e){message(plainError(e.message),'err');if(e.status===502||e.status===503||e.status===404||(e.status===409&&e.message.includes('다시 연결'))){ready=false;const d=await inspect(false);if(e.status===503)await failed(e);else if(d?.ready)$('setup').hidden=false}return null}
  finally{clearInterval(progressTimer);progressTimer=null;busy=false;controls()}
 }
 function showShrunk(d){
  const was=Array.isArray(d?.shrunkFrom)?d.shrunkFrom:null,size=(w,h)=>w+' × '+h;
  $('shrunk').hidden=!was;$('shrunk').textContent=was?'사진이 너무 커서 자동으로 줄였습니다: '+size(...was)+' → '+size(d.width,d.height)+' (PNG도 이 크기로 저장됩니다)':'';
 }
 function resetResult(){hasOriginal=false;hasResult=false;dirty=false;smartCount=0;candidates=[];showCandidates();setImage('orig',null);setImage('result',null);$('diag').textContent='';$('name').textContent='';showShrunk(null);setMode('')}
 async function openFile(i){
  if(busy||i<0||i>=items.length)return;
  if(dirty&&!confirm('현재 결과를 저장하지 않고 다른 사진을 열까요?')){$('files').value=String(index);return}
  const file=items[i];index=i;$('files').value=String(i);
  return run('사진 불러오는 중',async()=>{
   if(warming)await warming;
   await connect(); // Also when already connected: this window now holds a photo.
   const most=gpu?120:60; // MB, the limit of the engine.
   if(file.size>most*1048576)throw Error('파일이 너무 큽니다 ('+Math.ceil(file.size/1048576)+'MB). '+most+'MB 이하의 사진을 넣어 주세요.');
   resetResult();fileName=file.name||'image.png';
   const d=await request('upload',file,true,'?name='+encodeURIComponent(fileName));
   if(!d.original?.startsWith('data:image/png;base64,'))throw Error('원본 이미지를 읽지 못했습니다.');
   setImage('orig',d.original);hasOriginal=true;$('name').textContent=d.width+' × '+d.height;showShrunk(d);
   message('자동 배경 제거 중','working');
   return apply(await request('auto',{}));
  });
 }
 function addFiles(list){
  if(busy)return;
  const files=Array.from(list||[]).filter(f=>f&&(f.type?.startsWith('image/')||/\.(png|jpe?g|webp|bmp|tiff?)$/i.test(f.name)));
  if(!files.length){message('지원되는 이미지 파일을 선택해 주세요.','err');return}
  if(dirty&&!confirm('현재 결과를 저장하지 않고 새 사진을 열까요?'))return;
  dirty=false;items=files;index=-1;$('files').replaceChildren();
  items.forEach((f,i)=>{const o=document.createElement('option');o.value=String(i);o.textContent=f.name||'이미지 '+(i+1);$('files').append(o)});
  $('queue').hidden=items.length<2;openFile(0);
 }
 async function edit(op,data,label){if(busy||!ready)return;return run(label,async()=>apply(await request(op,data)))}
 $('connect').onclick=()=>run('배경 제거 엔진 연결 중',async()=>{await connect();return {label:'준비 완료 · 사진을 추가하세요'}});
 $('install').onclick=()=>$('zip').click();
 $('zip').onchange=e=>{const file=e.target.files[0];e.target.value='';if(!file)return;run('V5 엔진 파일 검증 중',async()=>{await request('install',file,true,'?root='+encodeURIComponent($('root').value.trim()));await connect();return {label:'V5 엔진 연결 완료'}})};
 $('close').onclick=()=>{if(busy||!ready)return;if(dirty&&!confirm('저장하지 않은 배경 제거 결과가 있습니다. 작업을 종료할까요?'))return;
  run('작업 종료 중',async()=>{await request('close',{});ready=false;resetResult();return {label:'작업을 종료했습니다. 다시 사진을 추가할 수 있습니다.'}})};
 $('drop').onclick=e=>{if(e.target!==$('file')&&!busy)$('file').click()};
 $('drop').onkeydown=e=>{if(!busy&&(e.key==='Enter'||e.key===' ')){e.preventDefault();$('file').click()}};
 $('file').onchange=e=>{addFiles(e.target.files);e.target.value=''};
 $('drop').ondragover=e=>{e.preventDefault();if(!busy)$('drop').classList.add('drag')};
 $('drop').ondragleave=()=>$('drop').classList.remove('drag');
 $('drop').ondrop=e=>{e.preventDefault();$('drop').classList.remove('drag');addFiles(e.dataTransfer.files)};
 document.addEventListener('paste',e=>{if(panel.hidden||busy||e.target?.matches?.('input[type=text],textarea'))return;const files=Array.from(e.clipboardData?.items||[]).filter(i=>i.type.startsWith('image/')).map(i=>i.getAsFile()).filter(Boolean);if(files.length){e.preventDefault();addFiles(files)}});
 $('files').onchange=e=>openFile(Number(e.target.value));$('prev').onclick=()=>openFile(index-1);$('next').onclick=()=>openFile(index+1);
 $('bg').onchange=e=>{$('resultStage').className='ccbg-stage '+e.target.value};
 $('auto').onclick=()=>edit('auto',{},'자동 배경 제거 중');
 for(const id of ['remove','restore','erase','keep'])$(id).onclick=()=>setMode(mode===id?'':id);
 $('other').onclick=()=>edit('smart_next',{},'다른 선택 범위 적용 중');
 $('undo').onclick=()=>edit('undo',{},'직전 결과 복원 중');
 $('refine').onclick=()=>edit('refine',{band:8,color:true},'외곽선 정밀 보정 중');
 function point(e,n){const r=n.getBoundingClientRect();return [Math.min(1,Math.max(0,(e.clientX-r.left)/r.width)),Math.min(1,Math.max(0,(e.clientY-r.top)/r.height))]}
 $('orig').onclick=e=>{if(!busy&&hasResult&&mode==='restore')edit('smart_edit',{point:point(e,$('orig')),keep:true},'선택한 물체 복원 중')};
 $('result').onpointerdown=e=>{if(busy||!hasResult)return;const p=point(e,$('result'));
  if(mode==='remove')edit('smart_edit',{point:p,keep:false},'선택한 물체 제거 중');
  else if(mode==='erase'||mode==='keep'){e.preventDefault();stroke=[p];$('result').setPointerCapture(e.pointerId)}
 };
 $('result').onpointermove=e=>{if(stroke&&stroke.length<10000)stroke.push(point(e,$('result')))};
 $('result').onpointerup=()=>{if(!stroke)return;const p=stroke;stroke=null;edit('brush',{points:p,keep:mode==='keep',radius:Number($('radius').value)},'브러시 보정 중')};
 $('result').onpointercancel=()=>{stroke=null};
 $('save').onclick=()=>run('원본 해상도 PNG 생성 중',async()=>{const blob=await request('png');if(blob.type!=='image/png')throw Error('PNG 결과를 받지 못했습니다.');const a=document.createElement('a'),u=URL.createObjectURL(blob);a.href=u;a.download=fileName.replace(/\.[^.]+$/,'')+'_cutout.png';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(u),30000);dirty=false;return {label:'투명 PNG 저장 요청 완료'}});
 $('copy').onclick=async()=>{if(busy||!hasResult)return;if(!navigator.clipboard||!window.ClipboardItem){message('브라우저가 PNG 복사를 지원하지 않습니다. PNG 저장을 사용하세요.','err');return}
  // Initiate clipboard write directly from the trusted button click.
  busy=true;controls();message('투명 PNG 복사 중','working');try{await navigator.clipboard.write([new ClipboardItem({'image/png':request('png')})]);dirty=false;message('투명 PNG 복사 완료')}catch(e){message('클립보드 복사 실패: '+e.message+' · PNG 저장을 사용하세요.','err')}finally{busy=false;controls()}
 };
 controls();return {activate:()=>warmUp()};
};
})();