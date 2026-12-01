"""Verify the integrated six-field time entry and the real segment API contract
in Chromium, without fetching external videos. Screenshots show the actual UI.
"""
from pathlib import Path
from urllib.parse import urlparse
import json
from playwright.sync_api import expect, sync_playwright

ROOT=Path(__file__).resolve().parents[1]
WEB=ROOT/'src'/'web'
OUT=ROOT/'qa-output';OUT.mkdir(exist_ok=True)
html=(WEB/'index.html').read_text(encoding='utf-8')
extra=['premiere.js','quality.js','workspace-tabs.js','lifecycle.js',
       'inline-download-ui.js','segment-enhancement.js','preview-manual-update.js']
html=html.replace('</body>', ''.join('<script src="/'+x+'"></script>' for x in extra)+'</body>',1)
html=html.replace('__APP_VERSION__','2.0.1-test.24')
posted=[]
update_requests={'check':0,'install':0}
state={'version':'2.0.1-test.24','channel':'preview','phase':'ready','jobs':[],
       'save_dir':'C:\\ClipCatch\\Downloads','output_mode':'original',
       'app_update':{'status':'current'},'update_next_check_at':4102444800000,'update_required':False,
       'engine':{'channel':'stable','message':'ready'}}
def serve(route):
    path=urlparse(route.request.url).path
    if path=='/':
        route.fulfill(status=200,content_type='text/html; charset=utf-8',body=html)
    elif path.endswith(('.js','.css')) and (WEB/path.lstrip('/')).is_file():
        route.fulfill(status=200,content_type='text/css' if path.endswith('.css') else 'text/javascript',
                      body=(WEB/path.lstrip('/')).read_text(encoding='utf-8'))
    elif path=='/api/segment/preset':
        route.fulfill(json={'preset':'dotbogi-a-body','installed_font':True,
            'width':1080,'height':1350,'font_size':76})
    elif path=='/api/check-app-update' and route.request.method=='POST':
        update_requests['check']+=1
        state['app_update']={'status':'available','latest':'2.0.1-test.25'}
        route.fulfill(json={'ok':True,'started':True})
    elif path=='/api/install-app-update' and route.request.method=='POST':
        update_requests['install']+=1
        route.fulfill(json={'ok':True})
    elif path=='/api/segment' and route.request.method=='POST':
        data=route.request.post_data_json
        posted.append(data)
        state['jobs'].insert(0,{'id':'preview-test-'+str(len(posted)),'status':'done',
            'file':'C:\\ClipCatch\\Downloads\\test.mp4','percent':100,'detail':'downloaded','duration_seconds':3.7})
        route.fulfill(status=202,json={'ok':True,'job_id':'preview-test-'+str(len(posted)),'kind':data['kind']})
    elif path=='/api/state':route.fulfill(json=state)
    elif path=='/api/browser-link/status':route.fulfill(json={'paired':False})
    elif path=='/api/quality/status':route.fulfill(json={'engine_ready':False})
    elif route.request.method=='POST':route.fulfill(json={'ok':True})
    else:route.fulfill(status=404,body='Not found')

with sync_playwright() as p:
    browser=p.chromium.launch(headless=True)
    page=browser.new_page(viewport={'width':1366,'height':768},device_scale_factor=1)
    errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    page.route('http://127.0.0.1:18768/**',serve)
    page.goto('http://127.0.0.1:18768/')
    expect(page.locator('#ccwWorkflow')).to_be_visible()
    assert page.locator('.workspace-tabs [role=tab]').count()==3,'Must use existing tab'
    page.locator('#ccwPart').click()
    expect(page.locator('#ccwEdit')).to_be_visible()
    expect(page.locator('#ccwStartHour')).to_be_visible()
    expect(page.locator('#ccwStartMinute')).to_be_visible()
    expect(page.locator('#ccwStartSecond')).to_be_visible()
    expect(page.locator('#ccwEndHour')).to_be_visible()
    # Typing into a default 0 should replace it; pasted numbers lose leading 0.
    page.locator('#ccwStartMinute').fill('0')
    page.locator('#ccwStartMinute').focus()
    page.keyboard.press('5')
    expect(page.locator('#ccwStartMinute')).to_have_value('5')
    page.locator('#ccwStartMinute').fill('001')
    expect(page.locator('#ccwStartMinute')).to_have_value('1')
    page.locator('#ccwStartMinute').fill('0165')
    expect(page.locator('#ccwStartMinute')).to_have_value('165')
    expect(page.locator('#ccwStartMinute')).to_have_attribute('aria-invalid','true')
    page.locator('#ccwStartMinute').fill('0')
    page.locator('#urlInput').fill('https://w3.assembly.go.kr/main/player.do?menu=10&mc=10&ct1=22&ct2=439&ct3=11&wv=1')
    page.locator('#ccwStartHour').fill('0')
    page.locator('#ccwStartMinute').fill('1')
    page.locator('#ccwStartSecond').fill('20')
    page.locator('#ccwEndHour').fill('0')
    page.locator('#ccwEndMinute').fill('1')
    page.locator('#ccwEndSecond').fill('55')
    expect(page.locator('#ccwDuration')).to_contain_text('00:00:35')
    assert update_requests['check']==0,'Preview must not check updates automatically on opening'
    assert page.locator('#ccwDetailOpen').count()==0,'Separate detailed-editor button must be removed'
    assert page.locator('#ccwDetailDialog').count()==0,'Separate modal must be removed'
    expect(page.locator('#ccwFontSize')).to_be_visible()
    assert page.locator('#ccwFontSize').get_attribute('type')=='number'
    page.locator('#ccwCopy').fill('아래에서 나온 새로운 소식\n두 번째 줄의 본문')
    expect(page.locator('#ccwPreviewText')).to_contain_text('아래에서 나온')
    # The video overlay is Bridge C (14px black outline) even though we keep
    # the user's prior full-card geometry and font-size controls unchanged.
    outline=page.locator('#ccwPreviewText').evaluate("""el=>{
      const frame=document.querySelector('#ccwFrame').getBoundingClientRect().width;
      const c=getComputedStyle(el);
      return {stroke:parseFloat(c.webkitTextStrokeWidth),expected:14*frame/1080,
        color:c.webkitTextStrokeColor,order:c.paintOrder}
    }""")
    assert abs(outline['stroke']-outline['expected'])<0.1 and outline['stroke']>0,outline
    # Chromium serializes 'stroke fill' as 'stroke' (default trailing fill omitted).
    assert outline['color']=='rgb(17, 17, 17)' and outline['order'] in ('stroke','stroke fill'),outline
    primary=page.locator('#ccwCreateCarousel').evaluate("(el)=>getComputedStyle(el).backgroundColor")
    secondary=page.locator('#ccwTrimOnly').evaluate("(el)=>getComputedStyle(el).backgroundColor")
    assert primary=='rgb(217, 255, 87)',('carousel',primary)
    assert secondary!='rgb(217, 255, 87)',('section-only must be secondary',secondary)
    assert page.locator('#ccwTrimActions').evaluate("(el)=>el.parentElement.id")=='ccwEdit'
    assert page.locator('#ccwFrame').evaluate("(el)=>el.nextElementSibling.classList.contains('ccw-preview-options')")
    assert page.locator('#ccwClockHour').count()==0,'Keep the existing six named fields only'
    assert page.locator('#ccwStartHour').get_attribute('aria-label')=='시작 시'
    assert page.locator('#ccwStartHour').evaluate("(el)=>el.getBoundingClientRect().width")<=65,'Time fields should stay compact'
    assert page.locator('.ccw-edit-notice').is_hidden(),'Redundant editor instructions should be hidden'
    assert page.locator('#ccwInlineNumber').count()==0,'Yellow number must not be inserted'
    expect(page.locator('#ccwChooseLocal')).to_be_hidden()
    # Verify effective geometry, including the expanded editor selector.
    # A compact override previously reduced the preview to 130px.
    page.wait_for_function("() => document.querySelector('#ccwFrame') && parseFloat(getComputedStyle(document.querySelector('#ccwFrame')).width)>=210",timeout=10000)
    dimensions=page.locator('#ccwFrame').evaluate('(el)=>({width:el.getBoundingClientRect().width,css:getComputedStyle(el).width,parent:el.parentElement.getBoundingClientRect().width})')
    print('In-page preview dimensions:',dimensions,flush=True)
    page.screenshot(path=str(OUT/'preview-v2-six-fields-basic-1366.png'),full_page=False)
    assert dimensions['width']>=210,dimensions
    assert page.locator('#ccwFrame .ccw-preview-gradient').evaluate('(el)=>getComputedStyle(el).backgroundImage')=='none'
    assert page.locator('#ccwVideo').evaluate('(el)=>getComputedStyle(el).objectFit')=='cover'
    assert page.locator('#ccwVideoRegion').evaluate("(el)=>Math.round(el.getBoundingClientRect().height/el.closest('#ccwFrame').getBoundingClientRect().height*100)")>=98
    assert page.locator('#ccwFrame .ccw-preview-gradient').evaluate('(el)=>getComputedStyle(el).display')=='none'
    assert page.locator('#ccwGaussianBlur').count()==1
    # The Bridge body template dynamically pushes two lines higher than one line.
    geometry=page.evaluate("ClipCatchSegmentV2.geometry('첫 줄\\n둘째 줄')")
    assert geometry['bodyY']>=800 and geometry['photoY']<1100,geometry
    assert page.evaluate("getComputedStyle(document.querySelector('#ccwPreviewText')).position")=='absolute'
    page.screenshot(path=str(OUT/'preview-v2-six-fields-basic-1366.png'),full_page=False)
    page.locator('#ccwFontSize').fill('90')
    assert page.locator('#ccwX').count()==0 and page.locator('#ccwY').count()==0
    assert page.locator('#ccwCenterText').count()==1
    page.locator('#ccwCopy').fill('첫 줄')
    before=float(page.locator('#ccwPreviewText').evaluate('(el)=>parseFloat(el.style.top)'))
    page.locator('#ccwCopy').fill('첫 줄\n둘째 줄\n셋째 줄')
    after=float(page.locator('#ccwPreviewText').evaluate('(el)=>parseFloat(el.style.top)'))
    assert after<before,(before,after)
    placement=page.locator('#ccwPreviewText').evaluate("""el=>{
      const outer=document.querySelector('#ccwFrame').getBoundingClientRect(),b=el.getBoundingClientRect();
      return {bottomGap:outer.bottom-b.bottom,topGap:b.top-outer.top,
        bottom:el.style.bottom,right:el.style.right}
    }""")
    assert placement['bottomGap']>=8 and placement['topGap']>0,placement
    assert placement['bottom']=='auto' and placement['right']=='auto',placement
    expect(page.locator('#ccwColorPopover')).to_be_hidden()
    assert page.locator('.ccw-color-swatch').count()==5
    assert page.locator('#ccwColorPopover').locator('text=5개').count()==1
    assert page.locator('#ccwPalette [data-ccw-color="#D9FF57"]').count()==0
    assert page.locator('#ccwPalette button').nth(2).get_attribute('data-ccw-color')=='#FFFF00'
    assert page.locator('#ccwSV').count()==1 and page.locator('#ccwHue').count()==1
    assert page.locator('#ccwColorConfirm').count()==1 and page.locator('#ccwColorCancel').count()==1
    expect(page.locator('#ccwViewportDetails')).not_to_have_attribute('open', '')
    page.locator('#ccwColorToggle').click()
    expect(page.locator('#ccwColorPopover')).to_be_visible()
    pop=page.locator('#ccwColorPopover').evaluate("""el=>{
      const rect=el.getBoundingClientRect();
      return {inBody:el.parentElement===document.body,top:rect.top,
        bottom:rect.bottom,max:innerHeight,position:getComputedStyle(el).position,
        z:getComputedStyle(el).zIndex}
    }""")
    assert pop['inBody'] and pop['position']=='fixed' and pop['top']>=8 and pop['bottom']<=pop['max']-3,pop
    page.locator('#ccwPalette [data-ccw-color="#FFFF00"]').click()
    assert page.locator('#ccwHex').input_value().upper()=='#FFFF00'
    page.locator('#ccwHue').evaluate("(el)=>{el.value='140';el.dispatchEvent(new Event('input',{bubbles:true}));}")
    page.locator('#ccwSV').click(position={'x':120,'y':35})
    page.locator('#ccwHex').fill('#C83264')
    page.locator('#ccwColorConfirm').click()
    expect(page.locator('#ccwColorPopover')).to_be_hidden()
    # User's screenshot: bottom of the picker was clipped by page controls.
    # On a short laptop window, confirm/cancel must remain reachable inside
    # the viewport (the picker scrolls instead of flowing below the window).
    page.set_viewport_size({'width':1024,'height':480})
    page.locator('#ccwColorToggle').click()
    expect(page.locator('#ccwColorPopover')).to_be_visible()
    compact=page.locator('#ccwColorPopover').evaluate("""el=>{
      const r=el.getBoundingClientRect(),styles=getComputedStyle(el);
      return {top:r.top,bottom:r.bottom,height:innerHeight,
        scrollable:styles.overflowY==='auto',
        inBody:el.parentElement===document.body}
    }""")
    assert compact['inBody'] and compact['scrollable'] and compact['top']>=8 and compact['bottom']<=compact['height']-4,compact
    page.locator('#ccwColorConfirm').scroll_into_view_if_needed()
    expect(page.locator('#ccwColorConfirm')).to_be_visible()
    page.screenshot(path=str(OUT/'preview-v2-color-picker-short-viewport.png'),full_page=False)
    page.locator('#ccwColorCancel').click()
    page.set_viewport_size({'width':1366,'height':768})
    assert page.evaluate('ClipCatchTrimUI.getDraft().color')=='#c83264'
    assert page.locator('#ccwRed').input_value()=='200'
    assert page.locator('#ccwGreen').input_value()=='50'
    assert page.locator('#ccwBlue').input_value()=='100'
    page.locator('#ccwCenterText').click()
    draft=page.evaluate('ClipCatchTrimUI.getDraft()')
    assert draft['size']==90 and draft['position']=='center' and draft['x']==50 and draft['advanced'],draft
    expected_center=float(page.locator('#ccwPreviewText').evaluate('(el)=>parseFloat(el.style.top)'))
    assert expected_center>68,('Body center must be in lower caption region, not canvas center',expected_center)
    assert page.locator('#ccwPreviewText').evaluate('(el)=>getComputedStyle(el).textAlign')=='center'
    style=page.locator('#ccwPreviewText').evaluate("(el)=>getComputedStyle(el).webkitTextStrokeColor")
    assert style=='rgb(17, 17, 17)',style
    # The video itself must no longer shift its viewport on mouse drag.
    # The preexisting X/Y sliders below the preview still work.
    page.locator('#ccwVideoRegion').scroll_into_view_if_needed()
    rect=page.locator('#ccwVideoRegion').bounding_box()
    assert rect and rect['width']>150 and rect['height']>150,rect
    assert page.locator('#ccwVideoRegion').evaluate("(el)=>getComputedStyle(el).cursor")=='default'
    before_drag=page.evaluate("()=>({x:ClipCatchTrimUI.getDraft().viewX,y:ClipCatchTrimUI.getDraft().viewY})")
    page.mouse.move(rect['x']+rect['width']*.25,rect['y']+rect['height']*.15)
    page.mouse.down()
    page.mouse.move(rect['x']+rect['width']*.7,rect['y']+rect['height']*.4,steps=6)
    page.mouse.up()
    after_drag=page.evaluate("()=>({x:ClipCatchTrimUI.getDraft().viewX,y:ClipCatchTrimUI.getDraft().viewY})")
    assert before_drag==after_drag,('Mouse dragging unexpectedly changed the video viewport',before_drag,after_drag)
    page.locator('#ccwViewportDetails').evaluate("(el)=>el.open=true")
    page.locator('#ccwViewX').evaluate("(el)=>{el.value='82';el.dispatchEvent(new Event('input',{bubbles:true}));}")
    page.locator('#ccwViewY').evaluate("(el)=>{el.value='30';el.dispatchEvent(new Event('input',{bubbles:true}));}")
    draft=page.evaluate('ClipCatchTrimUI.getDraft()')
    assert draft['viewX']==82 and draft['viewY']==30 and draft['fit']=='cover',draft
    page.locator('#ccwGaussianBlur').check()
    draft=page.evaluate('ClipCatchTrimUI.getDraft()')
    assert draft['gaussianBlur'] and draft['fit']=='contain',draft
    assert page.locator('#ccwVideoRegion').get_attribute('data-gaussian')=='true'
    page.locator('#ccwGaussianBlur').uncheck()
    assert page.evaluate('ClipCatchTrimUI.getDraft().fit')=='cover'
    page.locator('#ccwTrimOnly').click()
    page.wait_for_function("() => document.querySelector('#ccwInlineStatus').textContent.includes('저장 완료')")
    assert len(posted)==1,posted
    assert posted[0]['start_seconds']==80 and posted[0]['end_seconds']==115 and posted[0]['kind']=='clip'
    page.locator('#ccwCreateCarousel').click()
    page.wait_for_function("() => document.querySelector('#ccwInlineStatus').textContent.includes('저장 완료')")
    assert len(posted)==2 and posted[1]['kind']=='carousel' and '첫 줄' in posted[1]['caption'],posted
    assert posted[1]['size']==90 and posted[1]['x']==50,posted
    assert posted[1]['position']=='center' and posted[1]['color']=='#c83264',posted
    assert posted[1]['view_x']==82 and posted[1]['view_y']==30 and posted[1]['fit']=='cover' and not posted[1]['gaussian_blur'],posted
    expect(page.locator('#ccwInlineStatus')).to_contain_text('3.7초')
    page.screenshot(path=str(OUT/'preview-v2-inline-editor-1366.png'),full_page=False)
    page.locator('#ccwResetStyle').click()
    assert page.evaluate('ClipCatchTrimUI.getDraft().advanced') is False
    assert page.evaluate('ClipCatchTrimUI.getDraft().position')=='auto'
    page.locator('#ccwResetView').click()
    assert page.evaluate('ClipCatchTrimUI.getDraft().viewX')==50
    page.set_viewport_size({'width':390,'height':844})
    expect(page.locator('#ccwFrame')).to_be_visible()
    order=page.evaluate("""()=>{
      const a=id=>document.getElementById(id).getBoundingClientRect();
      return {control:a('ccwCopySection').bottom,preview:a('ccwFrame').top,
              previewEnd:a('ccwViewportDetails').bottom,action:a('ccwTrimActions').top,
              viewportWidth:innerWidth,bodyWidth:document.documentElement.scrollWidth};
    }""")
    assert order['control']<order['preview']<order['previewEnd']<order['action'],order
    assert order['bodyWidth']<=order['viewportWidth']+2,('Unexpected horizontal overflow',order)
    page.screenshot(path=str(OUT/'preview-v2-inline-editor-mobile.png'),full_page=True)
    assert not errors,errors
    # Existing full download button must still be available in original mode.
    page.locator('#ccwAll').click()
    expect(page.locator('#downloadBtn')).to_be_visible()
    assert update_requests['check']==0,'Opening tabs or editing must not poll GitHub'
    page.locator('#settingsPanel > summary').click()
    expect(page.locator('#checkAppUpdate')).to_be_visible()
    # Already editing: unobtrusive notice, with BOTH options. Installing now
    # must request explicit consent to discard unsaved changes.
    expect(page.locator('#previewUpdateNotice')).to_be_hidden()
    page.locator('#checkAppUpdate').click()
    expect(page.locator('#previewUpdateNotice')).to_be_visible()
    expect(page.locator('#previewUpdateFullDialog')).not_to_have_attribute('open','')
    expect(page.locator('#previewUpdateNotice')).to_contain_text('2.0.1-test.25')
    expect(page.locator('#previewUpdateNotice button').filter(has_text='지금 업데이트')).to_be_enabled()
    assert update_requests['check']==1 and update_requests['install']==0,update_requests
    assert page.evaluate("ClipCatchPreviewUpdate.hasDraft()"),'Edited caption must count as unsaved work'
    decisions=[]
    def decline(dialog):
        decisions.append(dialog.message)
        dialog.dismiss()
    page.on('dialog',decline)
    page.locator('#previewUpdateNotice button').filter(has_text='지금 업데이트').click()
    assert len(decisions)==1,'Updating with an unsaved draft must ask for confirmation'
    assert update_requests['install']==0,'Declining must protect unsaved work'
    page.locator('#previewUpdateNotice button').filter(has_text='다음 실행 시 업데이트').click()
    expect(page.locator('#previewUpdateNotice')).to_be_hidden()
    assert update_requests['install']==0,'Deferring must never restart current work'
    assert page.evaluate("localStorage.getItem('clipcatch-preview-deferred-update')")=='2.0.1-test.25'

    # Starting a clean workspace must use the blocking dialog from the stable flow.
    # Simply choosing the section editor is NOT an unsaved draft.
    clean=browser.new_page(viewport={'width':1280,'height':800})
    clean_errors=[];clean.on('pageerror',lambda e:clean_errors.append(str(e)))
    clean.route('http://127.0.0.1:18768/**',serve)
    clean.goto('http://127.0.0.1:18768/')
    clean.wait_for_function("()=>document.querySelector('#previewUpdateFullDialog').open")
    expect(clean.locator('#previewUpdateInstall')).to_be_enabled()
    expect(clean.locator('#previewUpdateNotice')).to_be_hidden()
    assert clean.evaluate("()=>{document.querySelector('#ccwPart').click();return ClipCatchPreviewUpdate.hasDraft()}") is False
    assert clean.evaluate("document.querySelector('#ccwPart').getAttribute('aria-pressed')")=='true'
    clean.screenshot(path=str(OUT/'preview-v2-mandatory-update-before-work.png'),full_page=False)
    clean.locator('#previewUpdateInstall').click()
    clean.wait_for_timeout(600)
    assert update_requests['install']==1,'Blocking dialog must allow an immediate install'
    assert not clean_errors,clean_errors
    clean.close()

    # The 'next run' choice should automatically apply only after a fresh,
    # clean launch, never during the interrupted editing session.
    page.reload()
    page.wait_for_function("()=>localStorage.getItem('clipcatch-preview-deferred-update')===null",timeout=8000)
    assert update_requests['install']==2,'Deferred update must apply on next clean launch'
    assert update_requests['check']==1,'No periodic GitHub polling'
    assert not errors,errors
    browser.close()
print('PASS: mandatory update before work, nonblocking edit notice, manual and deferred install')
