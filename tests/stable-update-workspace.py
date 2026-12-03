from pathlib import Path
from playwright.sync_api import TimeoutError, sync_playwright

source=(Path(__file__).resolve().parents[1]/'src/web/startup-update.js').read_text(encoding='utf-8')
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True)
    page=browser.new_page()
    errors=[]
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.set_content('<main class="wrap"><textarea id="urlInput"></textarea><button id="quitBtn">quit</button></main>')
    page.add_script_tag(content="""
        const $=id=>document.getElementById(id);
        const uiVersion='2.2.0';
        const current={channel:'stable',version:uiVersion,phase:'ready',jobs:[],app_update:{status:'current'},update_next_check_at:4102444800000};
        const available={...current,update_required:true,app_update:{status:'available',latest:'2.2.1'},update_drafts:0,update_unreported:0};
        let lastState=current;
        let render=st=>{lastState=st};
        window.clipcatchWorkspaceID='a'.repeat(32);
        window.clipcatchWorkspaceReady=true;
        const calls=[];
        let confirmations=0;
        window.confirm=()=>{confirmations++;return true};
        let rejectInstall;
        let pauseInstall=false;
        let post=async(path,body)=>{
            calls.push({path,body});
            if(path==='/api/install-app-update'&&pauseInstall) return new Promise((_,reject)=>{rejectInstall=reject});
            return {ok:true};
        };
        let poll=async()=>{};
    """)
    page.add_script_tag(content=source)
    page.evaluate('render({...available,update_startup_install:true})')
    page.locator('#requiredUpdateDialog').wait_for(state='visible')
    # An expired wait returns to the normal reservation notice.
    page.evaluate('render({...available,update_deferred:true,update_unreported:1})')
    notice=page.locator('#activeUpdateNotice')
    assert notice.is_visible() and not page.locator('#requiredUpdateDialog').is_visible()
    assert page.locator('#activeUpdateNow').is_disabled()
    page.evaluate('render({...available,update_deferred:true})')
    assert page.locator('#activeUpdateNow').is_enabled()
    assert page.evaluate("calls.every(x=>x.path!=='/api/install-app-update')")
    page.evaluate('render(current)')
    page.locator('#urlInput').fill('https://example.com/video')
    page.evaluate('render(available)')
    page.locator('#activeUpdateNotice').wait_for(state='visible')
    assert not page.locator('#requiredUpdateDialog').is_visible()
    page.locator('#activeUpdateLater').click()
    page.wait_for_function("calls.filter(x=>x.path==='/api/defer-app-update').length===1")
    page.evaluate('render({...available,update_deferred:true})')
    assert notice.is_visible() and '다음에 켤 때 자동으로 업데이트돼요' in notice.inner_text()
    failures=[]
    if notice.locator('button:visible').count() != 2:
        failures.append("reserved notice needs only Install now and Dismiss")
    assert page.locator('#activeUpdateNow').is_enabled()
    assert not page.locator('#requiredUpdateDialog').is_visible()
    assert page.evaluate("calls.filter(x=>x.path==='/api/install-app-update').length") == 0
    for guard,reason in [
        ("update_bridge_grace:true","진행 중인 작업"),
        ("active_tasks:1","진행 중인 작업"),
        ("update_drafts:2","다른 작업창"),
        ("update_unreported:1","다른 작업창"),
        ("phase:'preparing'","도구"),
    ]:
        page.evaluate("render({...available,update_deferred:true,"+guard+"})")
        assert page.locator('#activeUpdateNow').is_disabled()
        if reason not in notice.inner_text():
            failures.append("disabled button needs explanation: "+guard)
    close=page.locator('#activeUpdateClose')
    if close.is_visible():
        close.click()
        page.evaluate('render({...available,update_deferred:true})')
        assert not notice.is_visible()
    else:
        failures.append("reserved notice must be dismissible for this run")

    # The backend picks a startup reservation. A page refresh of this run
    # cannot install the reservation it just created.
    page.evaluate("""document.getElementById('urlInput').value='';
                     render({...available,update_startup_install:true,update_resume:true,update_unreported:1})""")
    assert page.locator('#requiredUpdateInstall').is_disabled()
    assert page.evaluate("calls.every(x=>x.path!=='/api/install-app-update')")
    page.evaluate('pauseInstall=true; render({...available,update_startup_install:true,update_resume:true})')
    page.wait_for_function("!!rejectInstall")
    assert page.locator('#requiredUpdateDialog').evaluate("el=>el.matches(':modal')") is True
    page.locator('#urlInput').evaluate("el=>el.focus()")
    page.keyboard.type("must not enter the sending workspace")
    assert page.locator('#urlInput').input_value() == ""
    if not page.locator('.wrap').evaluate("el=>el.inert"):
        failures.append("sending workspace must stay inert until the request completes")
    assert page.evaluate("calls.find(x=>x.path==='/api/install-app-update').body") == {
        "workspace_id": "a"*32, "confirm_drafts": False, "auto_resume": True
    }
    assert page.evaluate("confirmations") == 0
    # The other workspace reports before the next poll. No blocked state renders.
    page.evaluate("""pauseInstall=false;
                     rejectInstall(Object.assign(new Error('아직 보고되지 않은 작업창'),{status:409}));""")
    page.wait_for_function("!document.querySelector('.wrap').inert")
    assert page.evaluate("calls.filter(x=>x.path==='/api/install-app-update').length") == 1
    page.evaluate('render({...available,update_startup_install:true,update_resume:true})')
    try:
        page.wait_for_function("calls.filter(x=>x.path==='/api/install-app-update').length===2",timeout=1200)
    except TimeoutError:
        failures.append("preflight rejection should allow one new request once the waiting condition clears")

    for message in ["업데이트 예약을 저장하지 못했어.", "지난 업데이트 설치가 끝나지 않아 이전 버전으로 계속 씁니다."]:
        page.evaluate("""detail=>render({...available,app_update:{...available.app_update,status:'error',detail}})""",message)
        if not notice.is_visible() or message not in notice.inner_text():
            failures.append("fallback must show the reason and leave work accessible: "+message)
        elif not page.locator('#activeUpdateNow').is_enabled():
            failures.append("manual retry is not available")
    assert not errors,errors
    browser.close()
    assert not failures, failures
    print('PASS: reservation notice, input lock, guarded startup, and manual fallback')
