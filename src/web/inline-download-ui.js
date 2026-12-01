(() => {
'use strict';
const $=id=>document.getElementById(id);
const entry=document.querySelector('.main-card .entry');
const info=entry?.querySelector('.info-line');
const originalAction=entry?.querySelector('.action-row');
const originalButton=$('downloadBtn');
if(!entry||!info||!originalAction||!originalButton||$('ccwWorkflow'))return;
const css=document.createElement('link');css.rel='stylesheet';css.href='/inline-download-ui.css';document.head.append(css);
info.insertAdjacentHTML('afterend',"\n<section class=\"ccw-workflow\" id=\"ccwWorkflow\" aria-label=\"영상 구간 및 캐러셀 편집\">\n  <div class=\"ccw-mode\">\n    <span class=\"ccw-mode-label\">다운로드 범위</span>\n    <div class=\"ccw-segment\" role=\"group\" aria-label=\"다운로드 범위 선택\">\n      <button id=\"ccwAll\" type=\"button\" aria-pressed=\"true\">전체 영상</button>\n      <button id=\"ccwPart\" type=\"button\" aria-pressed=\"false\">구간 지정</button>\n    </div>\n    <span class=\"ccw-summary\" id=\"ccwModeHint\">전체 영상은 기존 방식대로 다운로드해.</span>\n  </div>\n  <div id=\"ccwEdit\" class=\"ccw-edit\" hidden>\n    <div class=\"ccw-quickgrid\">\n      <div class=\"ccw-controls\">\n        <div class=\"ccw-rowtitle\">사용할 영상 구간 <small>시 : 분 : 초</small></div>\n        <div class=\"ccw-times\">\n          <label for=\"ccwStart\"><span>시작</span><input id=\"ccwStart\" type=\"text\" value=\"00:00:00\" maxlength=\"9\" aria-label=\"시작 시간\"></label>\n          <span class=\"ccw-tilde\">~</span>\n          <label for=\"ccwEnd\"><span>종료</span><input id=\"ccwEnd\" type=\"text\" value=\"00:00:30\" maxlength=\"9\" aria-label=\"종료 시간\"></label>\n        </div>\n        <div class=\"ccw-duration\" id=\"ccwDurationRow\"><span id=\"ccwTimeHint\">시작과 종료 시간을 설정해 줘.</span><strong id=\"ccwDuration\">선택 00:00:30</strong></div>\n        <div class=\"ccw-copy-section\" id=\"ccwCopySection\">\n          <label for=\"ccwCopy\">본문 문구 <span id=\"ccwCopyStyle\">가운데 정렬 · POP 기본형</span></label>\n          <textarea id=\"ccwCopy\" maxlength=\"220\" placeholder=\"본문을 입력해줘\" rows=\"3\"></textarea>\n        </div>\n        <div class=\"ccw-style-panel\" id=\"ccwStylePanel\">\n          <div class=\"ccw-style-toolbar\">\n            <label for=\"ccwFontSize\" class=\"ccw-font-control\">글씨 크기\n              <input id=\"ccwFontSize\" type=\"number\" min=\"40\" max=\"110\" step=\"1\" value=\"76\" inputmode=\"numeric\">\n              <span>px</span>\n            </label>\n            <div class=\"ccw-color-control\">\n              <button type=\"button\" class=\"ccw-subbtn ccw-color-toggle\" id=\"ccwColorToggle\" aria-expanded=\"false\" aria-controls=\"ccwColorPopover\"><span id=\"ccwColorSample\" class=\"ccw-color-chip\" style=\"background:#ffffff\"></span> 색상 선택</button>\n              <div class=\"ccw-color-popover\" id=\"ccwColorPopover\" hidden>\n                <div class=\"ccw-color-heading\">글씨 색상 <small>미리보기 적용 후 확인</small></div>\n                <div id=\"ccwSV\" class=\"ccw-sv-area\" role=\"slider\" tabindex=\"0\" aria-label=\"채도와 밝기 선택\" aria-valuemin=\"0\" aria-valuemax=\"100\" aria-valuenow=\"0\"><span id=\"ccwSVHandle\" class=\"ccw-sv-handle\"></span></div>\n                <div class=\"ccw-color-hue-row\">\n                  <span id=\"ccwCurrentColor\" class=\"ccw-current-color\" aria-label=\"현재 선택 색상\"></span>\n                  <button id=\"ccwEyedropper\" type=\"button\" class=\"ccw-subbtn ccw-eyedropper\" title=\"화면에서 색상 추출\" aria-label=\"스포이트로 화면 색상 추출\">✥</button>\n                  <input id=\"ccwHue\" type=\"range\" min=\"0\" max=\"360\" value=\"0\" step=\"1\" aria-label=\"색조\">\n                </div>\n                <div class=\"ccw-color-heading\">추천 색상 <small>6개</small></div>\n                <div class=\"ccw-color-palette\" id=\"ccwPalette\"><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#FFFFFF\" style=\"background:#FFFFFF\" aria-label=\"#FFFFFF\" title=\"#FFFFFF\"></button><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#111111\" style=\"background:#111111\" aria-label=\"#111111\" title=\"#111111\"></button><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#D9FF57\" style=\"background:#D9FF57\" aria-label=\"#D9FF57\" title=\"#D9FF57\"></button><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#FF6868\" style=\"background:#FF6868\" aria-label=\"#FF6868\" title=\"#FF6868\"></button><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#57C9FF\" style=\"background:#57C9FF\" aria-label=\"#57C9FF\" title=\"#57C9FF\"></button><button type=\"button\" class=\"ccw-color-swatch\" data-ccw-color=\"#FFFF00\" style=\"background:#FFFF00\" aria-label=\"노란색 #FFFF00\" title=\"노란색 #FFFF00\"></button></div>\n                <div class=\"ccw-color-fields\">\n                  <label for=\"ccwColor\">직접 색상 선택<input id=\"ccwColor\" type=\"color\" value=\"#ffffff\"></label>\n                  <label for=\"ccwHex\">HEX<input id=\"ccwHex\" type=\"text\" value=\"#FFFFFF\" maxlength=\"7\" spellcheck=\"false\" placeholder=\"#FFFFFF\" aria-label=\"16진수 색상코드\"></label>\n                </div>\n                <fieldset class=\"ccw-rgb-control\" aria-label=\"RGB 색상 값\"><legend>RGB (0~255)</legend>\n                  <label for=\"ccwRed\">R<input id=\"ccwRed\" type=\"number\" min=\"0\" max=\"255\" step=\"1\" value=\"255\" inputmode=\"numeric\"></label>\n                  <label for=\"ccwGreen\">G<input id=\"ccwGreen\" type=\"number\" min=\"0\" max=\"255\" step=\"1\" value=\"255\" inputmode=\"numeric\"></label>\n                  <label for=\"ccwBlue\">B<input id=\"ccwBlue\" type=\"number\" min=\"0\" max=\"255\" step=\"1\" value=\"255\" inputmode=\"numeric\"></label>\n                </fieldset>\n                <div class=\"ccw-color-actions\">\n                  <button type=\"button\" class=\"ccw-subbtn\" id=\"ccwColorCancel\">취소</button>\n                  <button type=\"button\" class=\"ccw-subbtn ccw-green\" id=\"ccwColorConfirm\">확인</button>\n                </div>\n              </div>\n            </div>\n            <button type=\"button\" class=\"ccw-subbtn ccw-green\" id=\"ccwCenterText\">본문 영역 중앙</button>\n            <button type=\"button\" class=\"ccw-subbtn\" id=\"ccwResetStyle\">초기화</button>\n          </div>\n        </div>\n      </div>\n      <div class=\"ccw-preview-area\">\n        <div class=\"ccw-preview-header\"><span>영상 캐러셀 미리보기</span><span>1080 × 1350</span></div>\n        <div class=\"ccw-preview-options\">\n          <label class=\"ccw-gaussian-control\" for=\"ccwGaussianBlur\">\n            <input id=\"ccwGaussianBlur\" type=\"checkbox\">\n            <span>가우시안 블러</span><small>원본을 전부 보여주고 남는 공간만 흐린 영상으로 채우기</small>\n          </label>\n        </div>\n        <div class=\"ccw-preview-frame\" id=\"ccwFrame\">\n          <div class=\"ccw-video-region\" id=\"ccwVideoRegion\" aria-label=\"영상 뷰포인트 드래그 이동\">\n            <div id=\"ccwPreviewEmpty\" class=\"ccw-preview-placeholder\">미리보기 지원 영상은<br>전체 카드 배경에 표시돼</div>\n            <video id=\"ccwBlurVideo\" class=\"ccw-blur-source\" muted playsinline preload=\"metadata\" hidden></video>\n            <video id=\"ccwVideo\" class=\"ccw-front-source\" muted playsinline preload=\"metadata\" hidden></video>\n          </div>\n          <div class=\"ccw-preview-gradient\" aria-hidden=\"true\"></div>\n          <div class=\"ccw-center-guide ccw-center-vertical\" id=\"ccwCenterX\" aria-hidden=\"true\"></div>\n          <div class=\"ccw-center-guide ccw-center-horizontal\" id=\"ccwCenterY\" aria-hidden=\"true\"></div>\n          <div id=\"ccwPreviewText\" class=\"ccw-preview-text\" aria-label=\"본문 위치를 드래그해 조절\" tabindex=\"0\" hidden></div>\n        </div>\n        <details class=\"ccw-viewport-settings\" id=\"ccwViewportDetails\">\n          <summary>영상 위치 조절 <small>선택 사항</small></summary>\n          <div class=\"ccw-viewport-inner\">\n          <label for=\"ccwViewX\">좌우 <input id=\"ccwViewX\" type=\"range\" min=\"0\" max=\"100\" step=\"1\" value=\"50\"><output id=\"ccwViewXLabel\">가운데</output></label>\n          <label for=\"ccwViewY\">상하 <input id=\"ccwViewY\" type=\"range\" min=\"0\" max=\"100\" step=\"1\" value=\"50\"><output id=\"ccwViewYLabel\">가운데</output></label>\n          <button id=\"ccwResetView\" class=\"ccw-subbtn\" type=\"button\">뷰포인트 가운데로</button>\n        \n          </div>\n        </details>\n        <span class=\"ccw-preview-note\">기본형은 전체 1080×1350을 영상으로 채워. 가우시안 블러를 켜면 원본 전체를 보여줘.</span>\n      </div>\n    </div>\n    <p class=\"ccw-edit-notice\">본문 위치·크기·색상을 이 화면에서 바로 조절할 수 있어.</p>\n    <p id=\"ccwInlineStatus\" class=\"ccw-status\" role=\"status\" aria-live=\"polite\" hidden></p>\n  </div>\n</section>");
originalAction.insertAdjacentHTML('afterend',"\n<div class=\"ccw-trim-actions\" id=\"ccwTrimActions\" hidden>\n  <button id=\"ccwTrimOnly\" class=\"ccw-download\" type=\"button\">이 구간만 다운로드</button>\n  <button id=\"ccwCreateCarousel\" class=\"ccw-carousel\" type=\"button\">영상 캐러셀 MP4 만들기</button>\n  <small>저장 상태는 아래 작업 목록에서 확인할 수 있어.</small>\n</div>");
const state={mode:'full',body:'',advanced:false,size:76,color:'#ffffff',x:50,y:72,position:'auto',gaussianBlur:false,viewX:50,viewY:50,videoDuration:null,previewURL:null};
const originalModeAction=originalAction,trimActions=$('ccwTrimActions');
const clamp=(n,a,b)=>Math.max(a,Math.min(b,n));
const frame=$('ccwFrame'),label=$('ccwPreviewText');
const displayFont='ONE Mobile POP, ONE Mobile POP OTF, Malgun Gothic, sans-serif';
function timeParse(s){
 if(!/^\d{1,3}:\d{2}:\d{2}$/.test(s))return null;
 const [h,m,sec]=s.split(':').map(Number);
 return m<=59&&sec<=59?h*3600+m*60+sec:null;
}
function timeFormat(t){t=Math.max(0,Math.floor(t));return [Math.floor(t/3600),Math.floor(t/60)%60,t%60].map(n=>String(n).padStart(2,'0')).join(':');}
function range(){
 const start=timeParse($('ccwStart').value.trim()),end=timeParse($('ccwEnd').value.trim());
 return {start,end,valid:start!==null&&end!==null&&end>start&&end-start<=3600&&(state.videoDuration===null||end<=state.videoDuration+1)};
}
function refreshRange(){
 const r=range();
 $('ccwStart').setAttribute('aria-invalid',String(r.start===null));
 $('ccwEnd').setAttribute('aria-invalid',String(r.end===null||r.start!==null&&r.end<=r.start));
 $('ccwDurationRow').dataset.error=String(!r.valid);
 $('ccwDuration').textContent=r.valid?'선택 '+timeFormat(r.end-r.start):'시간을 확인해줘';
}
function setStatus(message,error=false){
 const box=$('ccwInlineStatus');box.hidden=false;box.textContent=message;box.dataset.error=String(error);
}
function approxWidth(line,size){
 return Array.from(line).reduce((n,ch)=>n+(ch===' '?0.34:ch.codePointAt(0)<128?0.55:1)*size,0);
}
// Mirror the FFmpeg caption panel's sizing logic so the on-page preview matches.
function geometry(body){
 const lines=String(body||' ').replace(/\r/g,'').split('\n');
 let size=state.advanced?state.size:76;
 if(!state.advanced)while(size>40&&lines.some(l=>approxWidth(l,size)>1008))size-=2;
 const lineHeight=Math.round(size*1.2);
 const textHeight=Math.ceil(lines.length*size*1.2);
 const photoY=1350-(18+textHeight+58);
 return {size,photoY,bodyY:photoY+18,textHeight,lineHeight};
}
function updatePreview(){
 const txt=state.body.trim(),g=geometry(txt);
 label.hidden=!txt;label.textContent=txt;
 const width=frame.getBoundingClientRect().width||250;
 $('ccwVideoRegion').style.height='100%';
 const mask=frame.querySelector('.ccw-preview-gradient');
 if(mask){mask.style.display='none';mask.style.height='0';}
 label.style.fontFamily=displayFont;
 label.style.fontSize=(g.size*width/1080).toFixed(2)+'px';
 label.style.color=state.advanced?state.color:'#ffffff';
 label.style.textAlign='center';label.style.whiteSpace='pre-wrap';
 label.style.lineHeight='1.2';label.style.width=(1008/1080*100)+'%';
 // Bridge/video-overlay C is the relevant source for readable white captions
 // on full-frame footage; A's plain body copy has no outline.
 // Native renderer: #111111 stroke width 14, stroke BEFORE white glyph fill.
 label.style.fontWeight='400';label.style.letterSpacing='normal';
 label.style.webkitTextStroke=(14*width/1080).toFixed(3)+'px #111111';
 label.style.paintOrder='stroke fill';label.style.textShadow='none';
 const custom=state.position==='custom';
 label.style.left=(custom?state.x:50)+'%';
 label.style.top=(custom?state.y:(g.bodyY+g.textHeight/2)/1350*100)+'%';
 // The original stylesheet fixed bottom:7% and right:4%; combined with top
 // this stretched the text box and shifted lines below the canvas.
 label.style.bottom='auto';label.style.right='auto';
 label.style.height='auto';label.style.margin='0';label.style.padding='0';
 label.style.overflowWrap='normal';
 label.style.transform='translate(-50%,-50%)';
 const v=$('ccwVideo'),bg=$('ccwBlurVideo');
 $('ccwVideoRegion').dataset.gaussian=String(state.gaussianBlur);
 v.style.objectFit=state.gaussianBlur?'contain':'cover';
 v.style.objectPosition=state.viewX+'% '+state.viewY+'%';
 bg.style.objectFit='cover';bg.style.objectPosition=state.viewX+'% '+state.viewY+'%';
 bg.hidden=!state.gaussianBlur||v.hidden;
 $('ccwViewXLabel').textContent=state.viewX===50?'가운데':state.viewX+'%';
 $('ccwViewYLabel').textContent=state.viewY===50?'가운데':state.viewY+'%';
 $('ccwCopyStyle').textContent=state.advanced?'가운데 정렬 · 직접 편집 적용':'가운데 정렬 · POP 기본형';
}
function modeChange(next){
 state.mode=next;const part=next==='trim';
 $('ccwAll').setAttribute('aria-pressed',String(!part));
 $('ccwPart').setAttribute('aria-pressed',String(part));
 $('ccwEdit').hidden=!part;originalModeAction.hidden=part;trimActions.hidden=!part;
 $('ccwModeHint').textContent=part?'구간을 지정하고 본문·뷰포인트를 이 화면에서 편집해.':'전체 영상은 기존 방식대로 다운로드해.';
 if(part)refreshRange();
}
function emitChanged(){
 state.advanced=true;
 updatePreview();
}
$('ccwAll').addEventListener('click',()=>modeChange('full'));
$('ccwPart').addEventListener('click',()=>modeChange('trim'));
for(const id of ['ccwStart','ccwEnd']){
 $(id).addEventListener('input',refreshRange);
 $(id).addEventListener('blur',()=>{const t=timeParse($(id).value.trim());if(t!==null)$(id).value=timeFormat(t);refreshRange();});
}
$('ccwCopy').addEventListener('input',e=>{
 state.body=String(e.target.value).slice(0,220);
 // A typed newline increases text height and pushes the *top* upward while
 // keeping the panel's safe bottom padding.
 if(state.position!=='center'&&state.position!=='custom')state.position='auto';
 updatePreview();
});
$('ccwFontSize').addEventListener('input',()=>{
 const n=Number($('ccwFontSize').value);
 if(!Number.isFinite(n)||n<40||n>110)return;
 state.size=Math.round(n);emitChanged();
});

const picker={previous:'#ffffff',h:0,s:0,v:1};
function hexToRGB(hex){return [1,3,5].map(i=>parseInt(hex.slice(i,i+2),16));}
function rgbToHSV(rgb){
 const [r,g,b]=rgb.map(n=>n/255),max=Math.max(r,g,b),min=Math.min(r,g,b),d=max-min;
 let h=0;
 if(d!==0){if(max===r)h=((g-b)/d)%6;else if(max===g)h=(b-r)/d+2;else h=(r-g)/d+4;h*=60;}
 if(h<0)h+=360;
 return {h,s:max===0?0:d/max,v:max};
}
function hsvToHex(h,s,v){
 const c=v*s,x=c*(1-Math.abs((h/60)%2-1)),m=v-c;
 let rgb;
 if(h<60)rgb=[c,x,0];else if(h<120)rgb=[x,c,0];
 else if(h<180)rgb=[0,c,x];else if(h<240)rgb=[0,x,c];
 else if(h<300)rgb=[x,0,c];else rgb=[c,0,x];
 return '#'+rgb.map(n=>Math.round((n+m)*255).toString(16).padStart(2,'0')).join('');
}
function showPickerPosition(){
 const area=$('ccwSV'),point=$('ccwSVHandle');
 area.style.background='linear-gradient(to top, #000, transparent),linear-gradient(to right, #fff, hsl('+Math.round(picker.h)+' 100% 50%))';
 point.style.left=(picker.s*100)+'%';point.style.top=((1-picker.v)*100)+'%';
 $('ccwHue').value=String(Math.round(picker.h));
 $('ccwCurrentColor').style.background=state.color;
 area.setAttribute('aria-valuenow',String(Math.round(picker.s*100)));
 area.setAttribute('aria-valuetext','채도 '+Math.round(picker.s*100)+'%, 밝기 '+Math.round(picker.v*100)+'%');
}
function updateColor(hex,updateHSV=true){
 state.color=hex.toLowerCase();
 const sample=$('ccwColorSample');if(sample)sample.style.background=state.color;
 $('ccwColor').value=state.color;
 $('ccwHex').value=state.color.toUpperCase();
 const channels=hexToRGB(state.color);
 for(const [field,n] of [['ccwRed',channels[0]],['ccwGreen',channels[1]],['ccwBlue',channels[2]]])$(field).value=String(n);
 if(updateHSV){
  const hsv=rgbToHSV(channels);
  if(hsv.s!==0)picker.h=hsv.h; // retain hue when choosing white/grey/black
  picker.s=hsv.s;picker.v=hsv.v;
 }
 showPickerPosition();
 emitChanged();
}
// Move the popup OUT of scrolling/overflow-clipped download panels. Keep it
// inside the visual viewport, and scroll within it on short laptop windows.
const colorPopup=$('ccwColorPopover');
function positionColorPopup(){
 if(colorPopup.hidden)return;
 const toggle=$('ccwColorToggle');
 const r=toggle.getBoundingClientRect();
 const width=typeof window.innerWidth==='number'?window.innerWidth:1366;
 const height=typeof window.innerHeight==='number'?window.innerHeight:768;
 const margin=12;
 const maxHeight=Math.max(180,height-2*margin);
 colorPopup.style.maxHeight=maxHeight+'px';
 colorPopup.style.position='fixed';
 colorPopup.style.right='auto';
 colorPopup.style.bottom='auto';
 colorPopup.style.zIndex='2147483000';
 const popupHeight=Math.min(colorPopup.getBoundingClientRect().height||maxHeight,maxHeight);
 const popupWidth=Math.min(colorPopup.getBoundingClientRect().width||352,Math.max(200,width-2*margin));
 let top=r.bottom+8;
 // Prefer opening above the button if the editor is near the window bottom.
 if(top+popupHeight>height-margin && r.top-popupHeight-8>=margin)top=r.top-popupHeight-8;
 else if(top+popupHeight>height-margin)top=Math.max(margin,height-margin-popupHeight);
 colorPopup.style.top=Math.max(margin,top)+'px';
 colorPopup.style.left=Math.max(margin,Math.min(r.left,width-margin-popupWidth))+'px';
}
function closePalette(){
 colorPopup.hidden=true;
 $('ccwColorToggle').setAttribute('aria-expanded','false');
}
$('ccwColorToggle').addEventListener('click',()=>{
 if(colorPopup.hidden){
  picker.previous=state.color;
  // A fixed child of an overflow/transform parent may still be clipped.
  // Attaching to body removes every clipping ancestor, including footer panels.
  if(document.body&&colorPopup.parentElement!==document.body)document.body.appendChild(colorPopup);
  colorPopup.hidden=false;
  showPickerPosition();
  positionColorPopup();
 }else closePalette();
 $('ccwColorToggle').setAttribute('aria-expanded',String(!colorPopup.hidden));
});
if(typeof window!=='undefined'&&window.addEventListener){
 window.addEventListener('resize',positionColorPopup);
 window.addEventListener('scroll',positionColorPopup,true);
}
if(typeof document!=='undefined'&&document.addEventListener){
 document.addEventListener('keydown',event=>{if(event.key==='Escape'&&!colorPopup.hidden)closePalette();});
}
$('ccwColorCancel').addEventListener('click',()=>{
 updateColor(picker.previous);closePalette();
});
$('ccwColorConfirm').addEventListener('click',closePalette);
$('ccwColor').addEventListener('input',()=>updateColor($('ccwColor').value));
$('ccwPalette').addEventListener('click',event=>{
 const target=event.target?.closest?.('[data-ccw-color]');
 if(!target)return;
 const value=target.getAttribute('data-ccw-color');
 if(/^#[0-9a-fA-F]{6}$/.test(value))updateColor(value);
});
$('ccwHue').addEventListener('input',()=>{
 picker.h=Number($('ccwHue').value);
 updateColor(hsvToHex(picker.h,picker.s,picker.v),false);
});
const sv=$('ccwSV');
function seekSV(e){
 const rect=sv.getBoundingClientRect();
 if(rect.width<=0||rect.height<=0)return;
 picker.s=clamp((e.clientX-rect.left)/rect.width,0,1);
 picker.v=1-clamp((e.clientY-rect.top)/rect.height,0,1);
 updateColor(hsvToHex(picker.h,picker.s,picker.v),false);
}
let svDragging=false;
sv.addEventListener('pointerdown',e=>{
 svDragging=true;if(sv.setPointerCapture)sv.setPointerCapture(e.pointerId);
 seekSV(e);if(e.preventDefault)e.preventDefault();
});
sv.addEventListener('pointermove',e=>{if(svDragging)seekSV(e)});
for(const evt of ['pointerup','pointercancel','lostpointercapture'])sv.addEventListener(evt,()=>svDragging=false);
sv.addEventListener('keydown',e=>{
 const delta=e.shiftKey?0.1:0.02;
 if(!['ArrowUp','ArrowDown','ArrowLeft','ArrowRight'].includes(e.key))return;
 e.preventDefault();
 picker.s=clamp(picker.s+(e.key==='ArrowRight'?delta:e.key==='ArrowLeft'?-delta:0),0,1);
 picker.v=clamp(picker.v+(e.key==='ArrowUp'?delta:e.key==='ArrowDown'?-delta:0),0,1);
 updateColor(hsvToHex(picker.h,picker.s,picker.v),false);
});
$('ccwHex').addEventListener('input',()=>{
 const raw=$('ccwHex').value.trim();
 const hex=/^#?[0-9a-fA-F]{6}$/.test(raw)?'#'+raw.replace(/^#/,''):null;
 $('ccwHex').setAttribute('aria-invalid',String(!hex));
 if(hex)updateColor(hex);
});
for(const id of ['ccwRed','ccwGreen','ccwBlue'])$(id).addEventListener('input',()=>{
 const v=['ccwRed','ccwGreen','ccwBlue'].map(x=>Number($(x).value));
 if(v.some(n=>!Number.isInteger(n)||n<0||n>255))return;
 updateColor('#'+v.map(n=>n.toString(16).padStart(2,'0')).join(''));
});
const eye=$('ccwEyedropper');
if(typeof window==='undefined'||typeof window.EyeDropper!=='function'){
 eye.disabled=true;eye.title='현재 실행 환경에서 스포이트가 지원되지 않아';
}else{
 eye.addEventListener('click',async()=>{
  try{const result=await new window.EyeDropper().open();if(result?.sRGBHex)updateColor(result.sRGBHex)}
  catch(e){ /* cancelled by user: preserve previous color */ }
 });
}
showPickerPosition();
function snapMid(n){return Math.abs(n-50)<=4?50:n;}
function changeTextXY(x,y){
 state.x=snapMid(clamp(Math.round(x),10,90));
 state.y=snapMid(clamp(Math.round(y),15,90));
 state.position='custom';
 emitChanged();
}
$('ccwCenterText').addEventListener('click',()=>{
 state.position='center';state.x=50;state.y=72;state.advanced=true;
 updatePreview();setStatus('본문을 하단 문구 영역의 가운데에 정렬했어.');
});
$('ccwResetStyle').addEventListener('click',()=>{
 Object.assign(state,{advanced:false,size:76,color:'#ffffff',x:50,y:72,position:'auto'});
 $('ccwFontSize').value='76';updateColor('#ffffff');state.advanced=false;
 updatePreview();setStatus('본문 기본형으로 복원했어. 문구는 그대로 유지돼.');
});
let textDrag=null;
label.addEventListener('pointerdown',e=>{
 if(!state.body.trim())return;
 const rect=frame.getBoundingClientRect();
 if(!rect.width||!rect.height)return;
 const g=geometry(state.body);
 textDrag={startX:e.clientX,startY:e.clientY,x:state.position==='custom'?state.x:50,y:state.position==='custom'?state.y:(g.bodyY+g.textHeight/2)/1350*100};
 if(label.setPointerCapture)label.setPointerCapture(e.pointerId);
 e.preventDefault();
});
label.addEventListener('pointermove',e=>{
 if(!textDrag)return;
 const rect=frame.getBoundingClientRect();
 changeTextXY(textDrag.x+(e.clientX-textDrag.startX)/rect.width*100,textDrag.y+(e.clientY-textDrag.startY)/rect.height*100);
 $('ccwCenterX').classList.toggle('visible',state.x===50);
 $('ccwCenterY').classList.toggle('visible',state.y===50);
});
function stopDrag(){textDrag=null;$('ccwCenterX').classList.remove('visible');$('ccwCenterY').classList.remove('visible');}
for(const type of ['pointerup','pointercancel','lostpointercapture'])label.addEventListener(type,stopDrag);
label.addEventListener('keydown',e=>{
 const step=e.shiftKey?10:1;
 if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key))return;
 e.preventDefault();
 const g=geometry(state.body);
 const x=state.position==='custom'?state.x:50;
 const y=state.position==='custom'?state.y:(g.bodyY+g.textHeight/2)/1350*100;
 const dx=e.key==='ArrowRight'?step:e.key==='ArrowLeft'?-step:0;
 const dy=e.key==='ArrowDown'?step:e.key==='ArrowUp'?-step:0;
 changeTextXY(x+dx,y+dy);
});
function viewChange(x,y){
 state.viewX=clamp(Math.round(x),0,100);state.viewY=clamp(Math.round(y),0,100);
 $('ccwViewX').value=String(state.viewX);$('ccwViewY').value=String(state.viewY);
 updatePreview();
}
$('ccwViewX').addEventListener('input',()=>viewChange(Number($('ccwViewX').value),state.viewY));
$('ccwViewY').addEventListener('input',()=>viewChange(state.viewX,Number($('ccwViewY').value)));
$('ccwResetView').addEventListener('click',()=>viewChange(50,50));
$('ccwGaussianBlur').addEventListener('change',event=>{
 state.gaussianBlur=!!event.target.checked;
 updatePreview();
});
let videoDrag=null;
const videoRegion=$('ccwVideoRegion');
videoRegion.addEventListener('pointerdown',e=>{
 const rect=videoRegion.getBoundingClientRect();
 if(!rect.width||!rect.height)return;
 videoDrag={sx:e.clientX,sy:e.clientY,x:state.viewX,y:state.viewY};
 if(videoRegion.setPointerCapture)videoRegion.setPointerCapture(e.pointerId);
});
videoRegion.addEventListener('pointermove',e=>{
 if(!videoDrag)return;
 const rect=videoRegion.getBoundingClientRect();
 viewChange(videoDrag.x-(e.clientX-videoDrag.sx)/rect.width*100,
            videoDrag.y-(e.clientY-videoDrag.sy)/rect.height*100);
});
for(const t of ['pointerup','pointercancel','lostpointercapture'])videoRegion.addEventListener(t,()=>{videoDrag=null;});
// Direct MP4 URLs can be previewed in the browser. Other platforms remain
// handled by the local downloader, not unreliable cross-origin video embeds.
function maybePreviewDirectVideo(){
 const raw=$('urlInput').value.trim();
 const urls=raw.match(/https?:\/\/[^\s]+/g)||[];
 const video=$('ccwVideo'),bg=$('ccwBlurVideo');
 if(urls.length!==1||!/^https:\/\//i.test(urls[0])||!/\.mp4(?:[?#]|$)/i.test(urls[0])){
  if(video.src)video.removeAttribute('src');
  if(bg.src)bg.removeAttribute('src');
  bg.hidden=true;video.hidden=true;$('ccwPreviewEmpty').hidden=false;state.videoDuration=null;refreshRange();return;
 }
 video.src=urls[0];bg.src=urls[0];video.hidden=false;bg.hidden=!state.gaussianBlur;$('ccwPreviewEmpty').hidden=true;
 video.onloadedmetadata=()=>{state.videoDuration=Number.isFinite(video.duration)?video.duration:null;refreshRange();};
 video.onerror=()=>{video.hidden=true;bg.hidden=true;$('ccwPreviewEmpty').hidden=false;state.videoDuration=null;refreshRange();};
}
const urlInput=$('urlInput');if(urlInput)urlInput.addEventListener('change',maybePreviewDirectVideo);
window.ClipCatchTrimUI={
 parseTime:timeParse,formatTime:timeFormat,range,getDraft:()=>({
  mode:state.mode,start:$('ccwStart').value,end:$('ccwEnd').value,
  body:state.body,advanced:state.advanced,size:state.size,color:state.color,
  x:state.x,y:state.y,position:state.position,fit:state.gaussianBlur?'contain':'cover',gaussianBlur:state.gaussianBlur,viewX:state.viewX,viewY:state.viewY
 }),geometry,refresh:updatePreview,setStatus
};
modeChange('full');refreshRange();updatePreview();
})();