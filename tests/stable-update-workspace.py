from pathlib import Path
from playwright.sync_api import sync_playwright

source=(Path(__file__).resolve().parents[1]/'src/web/startup-update.js').read_text(encoding='utf-8')
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True)
    page=browser.new_page()
    errors=[]
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.set_content('<textarea id="urlInput"></textarea><button id="quitBtn">quit</button>')
    page.add_script_tag(content="""
        const $=id=>document.getElementById(id);
        const uiVersion='2.1.0';
        const current={channel:'stable',version:uiVersion,phase:'ready',jobs:[],app_update:{status:'current'},update_next_check_at:4102444800000};
        const available={...current,update_required:true,app_update:{status:'available',latest:'2.1.1'},update_drafts:0,update_unreported:0};
        let lastState=current;
        let render=st=>{lastState=st};
        window.clipcatchWorkspaceID='a'.repeat(32);
        window.clipcatchWorkspaceReady=true;
        const calls=[];
        let post=async(path,body)=>{calls.push({path,body});return {ok:true}};
        let poll=async()=>{};
    """)
    page.add_script_tag(content=source)
    page.evaluate('render(available)')
    page.locator('#requiredUpdateDialog').wait_for(state='visible')
    page.evaluate('render(current)')
    page.locator('#urlInput').fill('https://example.com/video')
    page.evaluate('render(available)')
    page.locator('#activeUpdateNotice').wait_for(state='visible')
    assert not page.locator('#requiredUpdateDialog').is_visible()
    page.locator('#activeUpdateLater').click()
    page.wait_for_function("calls.filter(x=>x.path==='/api/defer-app-update').length===1")
    page.evaluate('render({...available,update_deferred:true})')
    assert not page.locator('#activeUpdateNotice').is_visible()
    assert not page.locator('#requiredUpdateDialog').is_visible()
    assert page.evaluate("calls.filter(x=>x.path==='/api/install-app-update').length") == 0
    page.evaluate("document.getElementById('urlInput').value=''; render({...available,update_deferred:true})")
    assert not page.locator('#requiredUpdateDialog').is_visible()
    # Backend's resume flag denotes a different process, not a page refresh.
    page.evaluate('render({...available,update_resume:true})')
    page.wait_for_function("calls.filter(x=>x.path==='/api/install-app-update').length===1")
    assert page.evaluate("calls.find(x=>x.path==='/api/install-app-update').body.auto_resume") is True
    assert not errors,errors
    browser.close()
    print('PASS: stable work-aware update notice and server-scoped deferral/resume')
