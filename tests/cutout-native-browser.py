"""Browser workflow against real Go API and a deterministic fixture worker."""
import io
import json
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright
from PIL import Image

def main():
    url, evidence = sys.argv[1:]
    evidence = Path(evidence)
    evidence.mkdir(parents=True, exist_ok=True)
    source = io.BytesIO()
    Image.new("RGB", (32, 24), (210, 90, 50)).save(source, format="PNG")
    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=True)
        ctx = browser.new_context(accept_downloads=True, viewport={"width": 1250, "height": 1000})
        page = ctx.new_page()
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.goto(url, wait_until="domcontentloaded")
        page.get_by_role("heading", name="배경 제거", exact=True).wait_for()
        page.locator('[data-id="file"]').set_input_files({"name":"browser-test.png","mimeType":"image/png","buffer":source.getvalue()})
        page.wait_for_function("document.querySelector('[data-id=result]').naturalWidth === 32 && !document.querySelector('[data-id=save]').disabled")
        assert page.locator('[data-id="orig"]').evaluate("(img)=>img.naturalWidth") == 32
        assert "iframe" not in page.locator("#cutoutPreviewPanel").inner_html()
        page.get_by_role("button", name="클릭 제거", exact=True).click()
        page.locator('[data-id="result"]').click(position={"x":10,"y":10})
        page.wait_for_function("document.querySelector('[data-id=status]').textContent.includes('선택한 물체 제거 완료') && !document.querySelector('[data-id=save]').disabled")
        page.get_by_role("button", name="되돌리기", exact=True).click()
        page.wait_for_function("document.querySelector('[data-id=status]').textContent.includes('직전 결과 복원') && !document.querySelector('[data-id=save]').disabled")
        page.screenshot(path=str(evidence / "cutout-native-workspace.png"), full_page=True)
        with page.expect_download() as result:
            page.get_by_role("button", name="PNG 저장", exact=True).click()
        download = result.value
        path = evidence / "fixture-cutout.png"
        download.save_as(str(path))
        with Image.open(path) as im:
            assert im.size == (32, 24)
            assert im.mode == "RGBA"
            assert im.getpixel((0,0))[3] == 0
            assert im.getpixel((20,12))[3] == 255
        page.wait_for_function("!document.querySelector('[data-id=close]').disabled")
        page.get_by_role("button", name="작업 종료", exact=True).click()
        page.wait_for_function("document.querySelector('[data-id=close]').disabled && document.querySelector('[data-id=result]').hidden")
        assert not errors, errors
        ctx.close()
        browser.close()
    print(json.dumps({"browser": "passed", "fixture": "mock inference, real UI/API/PNG download"}))

if __name__ == "__main__":
    main()
