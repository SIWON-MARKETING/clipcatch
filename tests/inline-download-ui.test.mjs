import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';
const source=readFileSync(new URL('../src/web/inline-download-ui.js',import.meta.url),'utf8');
function fakeUI(){
 const map=new Map();
 const create=id=>{
  if(map.has(id))return map.get(id);
  const item={
   id,hidden:false,value:'',dataset:{},style:{},textContent:'',
   attributes:{},listeners:{},aria:{},src:'',onloadedmetadata:null,
   setAttribute(k,v){this.attributes[k]=String(v)},
   getAttribute(k){return this.attributes[k]||null},
   addEventListener(k,fn){(this.listeners[k]??=[]).push(fn)},
   dispatch(k,data={}){for(const fn of this.listeners[k]||[])fn({clientX:0,clientY:0,pointerId:1,preventDefault(){},target:this,currentTarget:this,...data})},
   click(){this.dispatch('click')},
   focus(){this.focused=true},
   removeAttribute(k){delete this[k]},
   insertAdjacentHTML(where,html){for(const match of html.matchAll(/id="([^"]+)"/g))create(match[1])},
   getBoundingClientRect(){return {left:0,top:0,width:250,height:313}},
   setPointerCapture(){},
   querySelector(selector){return selector==='.ccw-preview-gradient'?create('ccw-gradient'):null},
   classList:{add(){},remove(){},toggle(){}}
  };map.set(id,item);return item;
 };
 const entry=create('entry'),info=create('info'),row=create('originalAction');
 entry.querySelector=selector=>selector==='.info-line'?info:selector==='.action-row'?row:null;
 create('downloadBtn');create('urlInput');
 const doc={
  head:{append(){}},
  createElement:tag=>create(tag+'-created'),
  querySelector:selector=>selector==='.main-card .entry'?entry:null,
  getElementById:id=>map.get(id)||null
 };
 const sandbox={document:doc,window:{addEventListener(){}},URL:class{},console};
 runInNewContext(source,sandbox);
 create('ccwStart').value='00:00:00';create('ccwEnd').value='00:00:30';
 return {create,win:sandbox.window};
}
test('full download is untouched; Preview has inline controls and no detailed dialog',()=>{
 const {create,win}=fakeUI();
 assert.equal(create('originalAction').hidden,false);
 assert.equal(create('ccwEdit').hidden,true);
 create('ccwPart').click();
 assert.equal(create('ccwEdit').hidden,false);
 assert.equal(create('originalAction').hidden,true);
 assert.equal(create('ccwTrimActions').hidden,false);
 assert.equal(create('ccwDetailOpen').listeners.click?.length,undefined);
 assert.equal(create('ccwDetailDialog').listeners.click?.length,undefined);
 assert.match(create('ccwWorkflow').id,/ccwWorkflow/);
 assert.equal(win.ClipCatchTrimUI.getDraft().mode,'trim');
 create('ccwAll').click();
 assert.equal(create('originalAction').hidden,false);
});
test('time validation and numeric font size update immediately',()=>{
 const {create,win}=fakeUI();create('ccwPart').click();
 assert.equal(win.ClipCatchTrimUI.parseTime('01:02:03'),3723);
 assert.equal(win.ClipCatchTrimUI.parseTime('00:61:00'),null);
 create('ccwStart').value='00:01:10';create('ccwEnd').value='00:01:00';
 create('ccwStart').dispatch('input');
 assert.equal(create('ccwDurationRow').dataset.error,'true');
 create('ccwEnd').value='00:01:40';create('ccwEnd').dispatch('input');
 assert.equal(create('ccwDuration').textContent,'선택 00:00:30');
 create('ccwCopy').value='첫 번째 줄\n둘째 줄';create('ccwCopy').dispatch('input');
 create('ccwFontSize').value='92';create('ccwFontSize').dispatch('input');
 assert.equal(win.ClipCatchTrimUI.getDraft().size,92);
 assert.equal(win.ClipCatchTrimUI.getDraft().advanced,true);
 assert.equal(create('ccwPreviewText').style.textAlign,'center');
 assert.equal(create('ccwPreviewText').textContent,'첫 번째 줄\n둘째 줄');
});
test('HEX and RGB are synchronized and text moves up with every extra line',()=>{
 const {create,win}=fakeUI();
 create('ccwCopy').value='첫 줄';create('ccwCopy').dispatch('input');
 create('ccwFontSize').value='92';create('ccwFontSize').dispatch('input');
 const topOne=parseFloat(create('ccwPreviewText').style.top);
 assert.equal(win.ClipCatchTrimUI.getDraft().position,'auto');
 create('ccwCopy').value='첫 줄\n둘째 줄\n셋째 줄';create('ccwCopy').dispatch('input');
 const topThree=parseFloat(create('ccwPreviewText').style.top);
 assert.ok(topThree<topOne,'Three lines must move caption UP even in edited font mode');
 create('ccwHex').value='#12A4BC';create('ccwHex').dispatch('input');
 assert.equal(win.ClipCatchTrimUI.getDraft().color,'#12a4bc');
 assert.equal(create('ccwRed').value,'18');
 assert.equal(create('ccwGreen').value,'164');
 assert.equal(create('ccwBlue').value,'188');
 create('ccwRed').value='255';create('ccwRed').dispatch('input');
 assert.equal(win.ClipCatchTrimUI.getDraft().color,'#ffa4bc');
 assert.equal(create('ccwHex').value,'#FFA4BC');
 create('ccwHex').value='not-a-color';create('ccwHex').dispatch('input');
 assert.equal(win.ClipCatchTrimUI.getDraft().color,'#ffa4bc','invalid HEX ignored');
});
test('draggable text snaps; center action stays within bottom caption area and reset restores auto',()=>{
 const {create,win}=fakeUI();
 create('ccwCopy').value='본문';create('ccwCopy').dispatch('input');
 create('ccwPreviewText').dispatch('pointerdown',{clientX:125,clientY:156});
 create('ccwPreviewText').dispatch('pointermove',{clientX:132,clientY:156});
 assert.equal(win.ClipCatchTrimUI.getDraft().x,50);
 assert.equal(win.ClipCatchTrimUI.getDraft().position,'custom');
 create('ccwPreviewText').dispatch('pointermove',{clientX:150,clientY:150});
 assert.equal(win.ClipCatchTrimUI.getDraft().x,60);
 create('ccwPreviewText').dispatch('pointerup');
 create('ccwCenterText').click();
 let state=win.ClipCatchTrimUI.getDraft();
 assert.equal(state.position,'center');
 assert.equal(state.x,50);assert.equal(state.y,72);
 assert.equal(state.advanced,true);
 create('ccwResetStyle').click();
 state=win.ClipCatchTrimUI.getDraft();
 assert.equal(state.advanced,false);assert.equal(state.position,'auto');
 assert.equal(state.body,'본문');
});
test('video preview stays centered without position controls; Gaussian contain still works',()=>{
 const {create,win}=fakeUI();
 let st=win.ClipCatchTrimUI.getDraft();
 assert.equal(st.viewX,50);assert.equal(st.viewY,50);
 assert.equal(st.x,50);assert.equal(st.fit,'cover');
 assert.equal(create('ccwVideo').style.objectFit,'cover');
 assert.equal(create('ccwVideo').style.objectPosition,'50% 50%');
 assert.equal(create('ccwBlurVideo').style.objectPosition,'50% 50%');
 create('ccwVideoRegion').dispatch('pointerdown',{clientX:20,clientY:20});
 create('ccwVideoRegion').dispatch('pointermove',{clientX:190,clientY:170});
 st=win.ClipCatchTrimUI.getDraft();
 assert.equal(st.viewX,50);assert.equal(st.viewY,50);
 create('ccwGaussianBlur').checked=true;create('ccwGaussianBlur').dispatch('change');
 st=win.ClipCatchTrimUI.getDraft();
 assert.equal(st.gaussianBlur,true);assert.equal(st.fit,'contain');
 assert.equal(create('ccwVideo').style.objectFit,'contain');
 assert.equal(create('ccwVideo').style.objectPosition,'50% 50%');
});


test('color controls stay hidden until user opens the palette',()=>{
 const {create}=fakeUI();
 const pop=create('ccwColorPopover');
 pop.hidden=true;
 create('ccwColorToggle').click();
 assert.equal(pop.hidden,false);
 assert.equal(create('ccwColorToggle').attributes['aria-expanded'],'true');
 create('ccwHex').value='#2187D5';create('ccwHex').dispatch('input');
 assert.equal(create('ccwColorSample').style.background,'#2187d5');
 create('ccwColorToggle').click();
 assert.equal(pop.hidden,true);
 assert.equal(create('ccwColorToggle').attributes['aria-expanded'],'false');
});
test('preview caption keeps placement, and video position controls are removed',()=>{
 const {create}=fakeUI();
 const t=create('ccwPreviewText');
 assert.equal(t.style.bottom,'auto');
 assert.equal(t.style.right,'auto');
 assert.equal(t.style.height,'auto');
 assert.equal(t.style.overflowWrap,'normal');
 assert.equal(t.style.textAlign,'center');
 assert.equal(source.includes('ccwViewportDetails'),false);
 assert.equal(source.includes('ccwViewX'),false);
 assert.equal(source.includes('ccwViewY'),false);
 assert.equal(create('ccwVideoRegion').listeners.pointerdown?.length,undefined);
});

test('five preset swatches plus HSV saturation, hue and cancel/confirm picker',()=>{
 const {create,win}=fakeUI();
 const source=readFileSync(new URL('../src/web/inline-download-ui.js',import.meta.url),'utf8');
 const colors=[...source.matchAll(/ccw-color-swatch/g)];
 assert.equal(colors.length,5,'only five recommended colors remain');
 create('ccwColorPopover').hidden=true;
 create('ccwColorToggle').click();
 assert.equal(create('ccwColorPopover').hidden,false);
 create('ccwHue').value='210';create('ccwHue').dispatch('input');
 create('ccwSV').dispatch('pointerdown',{clientX:250,clientY:0});
 let d=win.ClipCatchTrimUI.getDraft();
 assert.match(d.color,/^#[0-9a-f]{6}$/);
 assert.notEqual(d.color,'#ffffff');
 create('ccwColorCancel').click();
 assert.equal(win.ClipCatchTrimUI.getDraft().color,'#ffffff');
 create('ccwColorToggle').click();
 create('ccwHex').value='#2187D5';create('ccwHex').dispatch('input');
 create('ccwColorConfirm').click();
 assert.equal(win.ClipCatchTrimUI.getDraft().color,'#2187d5');
 assert.equal(create('ccwColorPopover').hidden,true);
});
// The same table is checked against the renderer in src/segment_caption_test.go.
test('long caption lines wrap in the preview exactly like the finished MP4',()=>{
 const {create,win}=fakeUI();create('ccwPart').click();
 const type=text=>{create('ccwCopy').value=text;create('ccwCopy').dispatch('input');return win.ClipCatchTrimUI.geometry(text);};
 for(const [text,want,size] of [
  ['짧은 문구\n둘째 줄','짧은 문구\n둘째 줄',76],
  ['가'.repeat(25),'가'.repeat(25),40],
  ['가'.repeat(30),'가'.repeat(15)+'\n'+'가'.repeat(15),66],
  ['영탁이 말하는 연애의 조건 이거 하나면 충분하다고 합니다 정말로','영탁이 말하는 연애의 조건 이거\n하나면 충분하다고 합니다 정말로',66]
 ]){
  assert.equal(type(text).size,size);
  assert.equal(create('ccwPreviewText').textContent,want);
 }
 create('ccwFontSize').value='76';create('ccwFontSize').dispatch('input');
 type('연애의 조건은 딱 하나라고 말한 영탁');
 assert.equal(create('ccwPreviewText').textContent,'연애의 조건은 딱\n하나라고 말한 영탁');
});
