# ClipCatch Preview V2 test.26 — 개발 인수인계 및 정식 운영판 전환 계획

작성 기준: 2026-12-01 (KST). 이 문서는 담당 개발자와 검토 AI가 같은 소스·릴리스·검증 기준을 사용하기 위한 단일 진입점이다. **정식 배포 승인서가 아니며, 이번 작업은 문서 정리만 수행했다.**

## 1. 가장 먼저 읽을 내용

- 현재 운영판은 **v2.0.1**, 최종 시험판은 **Preview V2 2.0.1-test.26**이다. TEST2는 별도 계열이다.
- test.26은 사용성 정리 및 호환되는 구간 영상의 재인코딩 생략까지 반영했다. **GPU 가속은 비교 시험 코드만 존재하며 실제 일반 앱에는 적용하지 않았다.**
- 필수 Windows, 합성 영상, 브라우저, 출력 검증과 배포 작업은 성공했다. 단, 국회 영상 실시간 다운로드(선택 8초) 검사는 **CC-423으로 실패**했다. 필수가 아닌 단계(continue-on-error)여서 Actions 전체 결과는 성공으로 표시된다. 실제 사용자 PC의 GPU, 업데이트 재시작·다중 탭 검증은 아직 완료하지 않았다.
- 사용자 결정: 본문 편집 설정 자동저장은 개발하지 않는다. 가로 영상 전용 기능, AI 뷰포인트, 영상 위치 조절 UI·드래그는 복구하지 않는다. 기존 1080×1350 출력과 가우시안 블러 선택 기능을 유지한다. 화질 선택 UI는 추가하지 않는다.
- 운영판 반영은 **최신 main을 기준으로 새 후보 브랜치를 만들고 필요한 기능만 옮겨 검증**한다. 시험판 브랜치를 통째로 merge하거나 EXE 이름만 변경하여 운영판으로 배포하지 않는다.
- 실제 사용자 PC 검증 및 별도 배포 승인 전에는 main 코드 수정/병합, VERSION 변경, 정식 release 발행 금지.

### 개발자/AI 시작 순서

1. 이 문서의 기준 커밋·릴리스·검증 실패를 확인한다.
2. [정식 개발 정책](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/docs/DEVELOPMENT_POLICY.md)과 [버전 관리 정책](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/docs/TEST_VERSIONING.md)을 읽는다. 기존 버전 관리 문서의 최신 시험판 표기는 test.18까지이며, 이후 이력과 최신 기준은 이 인수인계 문서 및 실제 Releases로 확인한다.
3. [정식판과 시험판의 비교](https://github.com/SIWON-MARKETING/clipcatch/compare/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d...379c1efd1197cac906693828f24115b04baf147e)와 §4 파일 지도를 읽는다.
4. §5~7의 검증 계획을 적용하고, 통과·실패·미실행을 구분한 검토 결과 및 변경 계획을 먼저 제출한다. 승인 없이 구현 범위나 정식 배포 상태를 바꾸지 않는다.

## 2. 기준 버전과 파일 다운로드

| 구분 | 현재 버전 | 기준 소스 | 배포 파일 |
| --- | --- | --- | --- |
| 운영판 | v2.0.1 (2026-11-26) | [발행 커밋](https://github.com/SIWON-MARKETING/clipcatch/commit/811b545676f58999e0caed91031517b87a55cd7c) | [정식 릴리스](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/v2.0.1) / [ClipCatch.exe](https://github.com/SIWON-MARKETING/clipcatch/releases/download/v2.0.1/ClipCatch.exe) |
| 운영판 main | VERSION 2.0.1 | [인수인계 시점 HEAD](https://github.com/SIWON-MARKETING/clipcatch/commit/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d) | main HEAD와 발행된 바이너리의 커밋은 동일하지 않음 |
| 최종 시험판 | 2.0.1-test.26 (2026-12-01) | [고정 커밋](https://github.com/SIWON-MARKETING/clipcatch/commit/379c1efd1197cac906693828f24115b04baf147e) / [시험판 브랜치](https://github.com/SIWON-MARKETING/clipcatch/tree/test/clipcatch-preview-2.0.1-test.26) | [Preview 릴리스](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.26) / [ClipCatch-Preview-V2.exe](https://github.com/SIWON-MARKETING/clipcatch/releases/download/preview-v2.0.1-test.26/ClipCatch-Preview-V2.exe) |
| 직전 비교판 | 2.0.1-test.25 | [고정 커밋](https://github.com/SIWON-MARKETING/clipcatch/commit/757d7aa743304f070b4cd89d81d8fee6c059cc4d) | [릴리스](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.25) / [EXE](https://github.com/SIWON-MARKETING/clipcatch/releases/download/preview-v2.0.1-test.25/ClipCatch-Preview-V2.exe) |

- 운영판 v2.0.1 EXE SHA-256: `58d2bc37a1faab688b0bb05e8a03ea20dd2052c7af48e9a6e58c783438ae0098`
- test.26 EXE SHA-256: `a1a35d6846d529e4ef7a6f4ee11d1f13d874adbb99b6b89aca632213df059fcf`
- test.26 발행 시각: 2026-12-01 19:40:50 KST (10:40:50 UTC).
- [test.26 전체 CI](https://github.com/SIWON-MARKETING/clipcatch/actions/runs/46628578016), [Windows job](https://github.com/SIWON-MARKETING/clipcatch/actions/runs/46628578016/job/142576755106), [Ubuntu/브라우저/실시간 소스 job](https://github.com/SIWON-MARKETING/clipcatch/actions/runs/46628578016/job/142576755675). 특히 실시간 소스 검사는 로그의 FAIL/CC-423을 별도로 확인할 것.

### 릴리스 파일 찾는 방법 (일반 사용자)

1. [GitHub Releases](https://github.com/SIWON-MARKETING/clipcatch/releases)로 이동한다. Code의 ZIP/Source code가 아니라 **Releases**를 열어야 한다.
2. 운영판은 [Latest 정식 릴리스](https://github.com/SIWON-MARKETING/clipcatch/releases/latest)에서 `ClipCatch.exe`를 받는다. [항상 최신 정식판 직접 다운로드](https://github.com/SIWON-MARKETING/clipcatch/releases/latest/download/ClipCatch.exe).
3. 시험판은 태그 `preview-v2.0.1-test.26`의 **Pre-release** 항목을 열고 하단 Assets의 `ClipCatch-Preview-V2.exe`를 받는다. 최신 번호인지 확인한다. 일반 운영 PC에 Preview를 정식 업데이트로 설치하지 않는다.
4. 운영판은 `SHA256SUMS`와 `build-info.json`, Preview는 `SHA256SUMS`와 `SOURCE-COMMIT.txt`를 함께 확인한다. Windows PowerShell에서 `Get-FileHash .\ClipCatch-Preview-V2.exe -Algorithm SHA256`으로 해시를 대조한다(운영판은 파일명만 변경).
5. 시험판 실행 중 구버전이 남아 있는 경우 해당 Preview 프로그램을 종료하고 공식 EXE를 실행한다. 운영판 종료나 기존 데이터 삭제는 요구하지 않는다. 두 채널을 파일 이름만 바꾸어 교체하지 않는다.
6. 개발자는 필요하면 Actions 실행 페이지의 Artifacts에서 검사 로그와 스크린샷을 확인한다. Actions 보관 기간은 제한되어 있으므로 배포 바이너리는 Releases를 기준으로 한다.

### 설치 및 채널 격리 (코드 기준)

| 항목 | 정식 | Preview V2 | TEST2 |
| --- | --- | --- | --- |
| app/channel | clipcatch / stable | clipcatch-preview-v2 / preview | clipcatch-test2 / test |
| Windows EXE | ClipCatch.exe | ClipCatch-Preview-V2.exe | TEST2 전용 |
| 데이터 디렉터리 이름 | ClipCatch | ClipCatch-Preview-V2 | ClipCatch-Test2 |
| 기본 저장 폴더 | Downloads/ClipCatch | Downloads/ClipCatch-Preview-V2 | Downloads/ClipCatch-Test2 |
| 로컬 포트 | 8765 | 18768 | 18766 |
| 릴리스 채널 | vX.Y.Z, Latest | preview-vX.Y.Z-test.N, Pre-release | test2 계열 |

기존 Windows 설치 위치, 저장 경로 override, 설정/히스토리, 브라우저 확장 페어링, 데이터 마이그레이션, 롤백을 보존한다. 사용자 데이터·영상·쿠키·토큰·설치 폰트는 공개 저장소에 업로드하지 않는다. [정식 런타임](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/trial_runtime.go), [Preview 런타임](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/trial_runtime.go), [src/build_identity.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/build_identity.go).

## 3. 이번 시험판에서 확정한 기능과 개발 이력

| 버전 | 변경 및 상태 |
| --- | --- |
| test.19 | 활동 시 업데이트 확인(15분 쿨다운, 주기적 외부 조회 없음), 편집 작업 보호와 다음 실행 예약 도입. 초기 구현의 항상 작은 팝업/즉시 설치 비활성 문제는 후속 수정. |
| test.20 | 편집 UI 간격·배치·중복 설명 정리, 구간 다운로드 보조 버튼 및 캐러셀 주요 버튼, 좁은 화면 대응. |
| test.21~22 | 실제 작업 전 전체 화면 업데이트 안내, 편집 중 작은 팝업, 즉시 업데이트 시 미저장 내용 확인, 다운로드 중 보호. test.22가 후속 보완판. |
| test.23 | 시간칸 기본 0을 숫자 입력 시 대체, 불필요한 앞자리 0 제거 및 노란색 추가. 독립 CI 실패로 릴리스 없음. |
| test.24 | 추천색상 5개 유지(라임그린 추천색을 #FFFF00으로 교체), 영상 미리보기 드래그 제거. 앱의 라임 테마는 유지. |
| test.25 | 영상 위치 조절 슬라이더·가운데 버튼까지 제거, 영상 프레이밍 중앙 고정. 본문 위치 드래그와 블러 유지. |
| test.26 | 호환되는 구간 영상의 중복 영상 재인코딩 생략 및 실패 시 기존 방식 복귀. GPU 비교 테스트 추가(일반 동작은 CPU). |

- [test.19 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.19.md)
- [test.20 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.20.md)
- [test.21 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.21.md)
- [test.22 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.22.md)
- [test.23 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.23.md) (실패한 CI: https://github.com/SIWON-MARKETING/clipcatch/actions/runs/46620946468)
- [test.24 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.24.md)
- [test.25 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.25.md)
- [test.26 상세 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.26.md)

기존 다중 사이트 다운로드 및 국회·네이버 공식 재생 메타데이터 처리, Reddit 브라우저 확장 경로도 통합 시 별도로 검토한다. 사용자가 승인한 다운로드/편집 기능만 옮기며, 원격 fleet 명령 서버, 자동 시작, 비용이 드는 서버, 신규 AI 기능은 제외한다.

### 유지해야 할 UX 및 출력

- 전체 영상 다운로드와 구간 다운로드를 구분한다. 구간 시작·종료 시/분/초 입력과 오류 표시, 앞자리 0 처리 유지.
- 영상 캐러셀: **1080×1350 (4:5), 30fps, H.264, AAC 128kbps / 48kHz / stereo**. 과거 대화에서 3:4라는 표현이 있었지만 실제 확정 소스 규격은 4:5이다.
- ONE Mobile POP 사용자 설치 글꼴, 흰색 기본 본문, 검정 #111111 외곽선(CSS 14px / FFmpeg borderw 7), 기본 본문 크기 및 줄별 자동 위치, 텍스트 드래그, 크기·색상·중앙 정렬 유지. 폰트 파일 재배포 금지.
- 기본 모드는 화면을 채우도록 중앙 crop. 가우시안 블러 선택 시 원본 전체를 보존하는 foreground contain + blur background. 9:16 원본의 중앙 crop은 상하 약 29.7%가 잘리는 것이 정상이다. 블러를 선택하면 원본 전체를 담을 수 있다. **비율 기반 블러 자동 적용은 이번 확정 범위가 아니며 현재 사용자가 선택한다.**
- 영상 자체를 옮기는 드래그·좌우/상하 슬라이더는 삭제된 상태 유지. 본문 이동은 유지.
- 일반 다운로드의 기본 포맷 선택은 yt-dlp `bv*+ba/b`이며, 사이트별 제공 포맷과 호환성 조건의 영향을 받는다. 실제 원본 최고 해상도라고 무조건 보장하지 않는다. 캐러셀 CPU 설정은 libx264 veryfast / CRF 21. 추가 화질 선택 UI는 불필요.
- 직접 MP4 링크 이외의 사이트 미리보기 제한은 남아 있다. 편집한 결과는 실제 MP4로 확인해야 한다. 새 미리보기 다운로드/캐시/AI를 임의 추가하지 않는다.

## 4. AI 검토용 코드 지도

| 대상 | 기준 코드 / 확인할 내용 |
| --- | --- |
| 구간/캐러셀 UI | [src/web/inline-download-ui.js](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/web/inline-download-ui.js) / [src/web/inline-download-ui.css](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/web/inline-download-ui.css) — 편집 상태, 색상, 본문, 중앙 고정 프레이밍 |
| 작업 등록 및 진행 표시 | [src/web/segment-enhancement.js](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/web/segment-enhancement.js) / [src/web/segment-enhancement.css](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/web/segment-enhancement.css) — 시/분/초, /api/segment 요청, 작업 ID, 진행/완료/오류 |
| 렌더/검증 | [src/segment_render.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_render.go) — segmentSpec.validate, segmentArgs, segmentHandler, finishSegment, renderSegmentClip, renderSegmentCarouselWithEncoder |
| 구간 작업 임시 파일 | [src/segment_workspace.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_workspace.go) — 작업별 격리, 소유 확인 후 cleanup |
| 속도 개선 | [src/segment_speed.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_speed.go) / [src/segment_speed_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_speed_test.go) — stream-copy 조건, 해상도/프레임/오디오/길이 검사 |
| GPU 실험 | [src/segment_gpu_benchmark_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_gpu_benchmark_test.go) — CPU/NVENC/QSV/AMF 3회 비교, SSIM, 파일 크기, 호환성 |
| 다운로드 및 서버 진입 | [src/main.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/main.go) / [src/site_media_resolver.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/site_media_resolver.go) / [src/download_preparation_guard.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/download_preparation_guard.go) — URL 검증, 공식 소스, 큐, 네트워크/정지/구간 fallback |
| 기존 호환성 변환 | [src/edit_media.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/edit_media.go) 및 [src/edit_media.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/edit_media.go) — 기존 변환을 보존하고 추가 프레임 메타데이터만 선별 반영 |
| Preview 업데이트 UI | [src/web/preview-manual-update.js](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/web/preview-manual-update.js) — hasDraft, hasActiveJobs, isWorkProtected, beforeWorkClick, renderUpdate, install, localStorage 예약 |
| 정식 업데이트 UI 및 게이트 | [src/web/startup-update.js](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/web/startup-update.js) / [src/update_gate.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/update_gate.go) / [src/update_activity.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/update_activity.go) — 정식 강제 업데이트, 활동 시 확인, 서버측 작업 차단 |
| 업데이트 조회/검증/설치 | [src/update_policy.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/update_policy.go) / [src/updater.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/updater.go) / [src/preview_update.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/preview_update.go) — 채널별 릴리스, 체크섬, identity, 안전한 교체 |
| 브라우저 확장/기존 기능 | [src/browser_bridge.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/browser_bridge.go) / [src/browser_extension/core.mjs](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/browser_extension/core.mjs) / [src/quality.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/quality.go) / [src/premiere.go](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/src/premiere.go) — 기존 운영판 로직과 확장 페어링 회귀 확인 |
| 주요 QA | [tests/segment-preview-browser.py](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/tests/segment-preview-browser.py) / [tests/inline-download-ui.test.mjs](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/tests/inline-download-ui.test.mjs) / [src/segment_render_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_render_test.go) / [src/segment_native_windows_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_native_windows_test.go) / [src/preview_manual_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/preview_manual_test.go) / [src/segment_live_test.go](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/src/segment_live_test.go) |
| CI 정의 | [시험판 검증·발행](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/.github/workflows/segment-preview.yml) / [정식판 검증·발행](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/.github/workflows/release.yml) |

### 병합 주의

GitHub compare API 기준: 정식 main HEAD와 test.26 발행 커밋은 **diverged**, Preview 쪽 ahead 325 / behind 19, 공통 기준 `161817a3d15d4d66029fcd35ac21953c3255f94d`이다. 이 수는 작성 시점의 커밋 이력 차이이며 필요한 기능의 개수는 아니다. 특히 Preview의 `src/update_policy.go`는 정식판에 있던 기존 저장소 이전 힌트 호환 조건을 일부 되돌린 상태이므로 통째로 덮어쓰면 안 된다. 기존 운영판의 이전 저장소 이전 복구 로직을 유지한다.

## 5. 현재 검증 결과 및 남은 검증

| 항목 | 상태 | 근거 / 다음 행동 |
| --- | --- | --- |
| test.26 Windows 빌드·별도 채널·네이티브 렌더 | PASS | Actions Windows job |
| 브라우저 UI, 시간칸, 색상, 본문, 영상 위치 조절 제거 | PASS | Chromium/Node 자동 검사 |
| 합성 원본으로 캐러셀 1080×1350 H.264/AAC | PASS | Ubuntu 및 Windows 테스트 |
| 호환 구간 영상의 재인코딩 생략 및 프레임 보존 | PASS | 합성 720×1280, 8초, 30fps: 240개 decoded-frame hash 일치. 통합 테스트에서 copy+검증+저장 261.223ms 기록 |
| 기존 인코딩 대비 속도 | 제한적 측정 | 별도 합성 영상 변환 실험 0.765초 → 0.239초(3회 중앙값). 다운로드 제외. 전체 작업 및 캐러셀 3.2배 향상 아님 |
| 국회 영상 실시간 8초 구간 | **FAIL / 정식 전 확인 필수** | CC-423: 요청 구간보다 긴 중간 영상 감지로 중단. test.26 Actions Ubuntu job 로그. 선택형 검사라 전체 워크플로는 성공. 속도 개선이 원인이라고 확정하지 않음 |
| GPU 지원 및 성능 | 미검증 | benchmark 코드만 있음, 일반 실행은 CPU |
| 업데이트 실사용/다중 탭/실제 프로그램 재시작 | 미검증 | 브라우저 mock 통과와 실제 Windows 프로세스·업데이트 동작은 구분 |
| 기존 운영판 업그레이드/데이터 보존 | 미검증 | Preview 격리 검사만으로 운영판 전환 검증을 대체할 수 없음 |

### 사용자 실사용 검증 (기능 담당자)

- [ ] 자주 쓰는 X/YouTube/네이버/국회 및 지원되는 사이트의 전체/구간 다운로드 (Reddit은 해당 확장 경로).
- [ ] 요청 시작/끝과 출력 구간이 일치, 음성 존재, A/V sync 및 Instagram/Premiere 재생 확인.
- [ ] 9:16·4:5·가로 원본의 기본 crop 및 수동 가우시안 블러, 본문 위치/색상/크기/검정 외곽선 확인.
- [ ] 실제 동일 구간으로 test.25/test.26 소요 시간과 결과물을 비교. 체감 문제만 보고하고 불필요한 기능 추가는 하지 않음.

### 개발자 필수 검증

1. 국회 CC-423 재현: 승인된 공개 테스트 URL과 구간으로 반복 실행한다. 정상 구간 및 원본 시간 기준, 다운로드 구간 길이, 오디오 길이, keyframe/PTS를 확인하고 실제 원본 장면과 비교한다. 안전장치의 허용 범위를 늘리거나 긴 파일을 그냥 성공 처리하지 않는다. 정확한 범위 추출이 안 되면 원인·지원 제한을 명확히 기록하고 해당 소스 경로를 수정한 뒤 재검증한다.
2. 구간 fast path: 30fps 정상 H.264 MP4, HEVC/VP9, 24/60fps, VFR, 회전, HDR, 오디오 불일치, 긴/짧은 결과, 취소, 전체 원본 fallback을 점검한다. 정확하게 잘린 호환 트랙만 복사, AAC-LC는 정규화, 검사 실패 시 CPU 변환. 단순 메타데이터 일치가 실제 장면의 정확성을 모두 보장하지 않으므로 시간/장면·오디오 싱크도 확인한다.
3. GPU benchmark는 [test.26 상세 실행법](https://github.com/SIWON-MARKETING/clipcatch/blob/379c1efd1197cac906693828f24115b04baf147e/docs/test-builds/2.0.1-test.26.md) 기준으로 실제 대상 PC에서만 실행한다. CPU와 사용 가능한 NVENC/QSV/AMF를 같은 로컬 10초 영상·본문·일반/블러 조건으로 3회 이상 비교한다. 전체 시간, CPU/GPU 사용률, 출력 크기, 1080×1350/30fps/H.264/AAC-LC, 시각적 품질/SSIM, 오디오 싱크를 기록한다. 드라이버 또는 GPU 미지원/오류 시 CPU 유지. SSIM 하나만으로 동등 화질로 판단하지 않는다. 현재 GPU 가속 적용은 승인/검증 전 보류.
4. 업데이트 검증: §6의 상태별 매트릭스 전부 통과 후 운영판 전환.
5. 운영판 회귀: 이미지/영상 품질 개선(번들 AI 포함), 전체 영상 다운로드·기존 설정·저장 위치·히스토리·브라우저 확장·Premiere 변환·실행/종료·저장소 이전 호환·기존 데이터·롤백 검사. native Windows에서 실제 v2.0.1 설치본을 업그레이드한다. 기존 release.yml의 v1.9.5 업그레이드 회귀도 유지한다.

#### 속도 측정 기준

같은 PC, 같은 FFmpeg 버전, 같은 URL/구간/설정, 같은 네트워크 조건에서 다운로드/구간 추출, 렌더, 검증/저장, 전체 소요 시간을 분리 기록한다. 동일 로컬 파일의 A/B를 따로 측정하면 네트워크 변동을 제거할 수 있다. 최소 3회 중간값과 실패 횟수를 비교한다. 결과의 선명도·음질·정확성·CPU 점유율 악화 없이 실익이 있을 때만 반영한다. 강제 keyframe 정확 추출을 무조건 끄거나 무조건 낮은 원본 화질을 선택하지 않는다.

## 6. 업데이트 방식: 현재 동작과 운영판 목표

### 현재 실제 구현

| 항목 | 운영판 v2.0.1 | Preview test.26 |
| --- | --- | --- |
| 새 버전 조회 | 공식 GitHub stable Latest / build-info 힌트 및 검증 | 공식 GitHub preview prerelease 목록 중 유효한 최신 버전 |
| 자동 확인 | 실행·작업창 열기/사용자 활동, 서버 쿨다운 1시간 | 사용자 활동 시 15분 쿨다운, 주기적 GitHub 조회 없음 |
| 작업 전 | 기존 전체 화면 강제 업데이트 + 서버 신규 작업 gate | 새 버전 확인 상태에서 전체 화면 dialog |
| 작업 중 | 기존 진행 작업 유지, 업데이트 요구 화면 및 설치 대기 | 작은 안내, 지금 업데이트(미저장 내용 확인)/다음 실행/닫기, active job 있으면 설치 비활성 |
| 다음 실행 | 기존 정식 updater 정책 | 브라우저 localStorage 예약 및 페이지 상태 기반 자동 설치 시도 |
| 채널 안전 | stable 버전·공식 URL·SHA-256·build identity 검증 | preview 전용 태그·EXE·체크섬·identity 검사 |

**중요한 구현 차이:** Preview의 서버 `updateRequiredLocked()`는 false를 반환한다. 작업 전 차단이 주로 브라우저 UI에 의존하며, 설치 예약과 편집 상태도 브라우저 페이지 중심이다. 따라서 다른 탭에서 편집 중이거나 단순 새로고침을 실제 재실행으로 착각하는 경우를 별도로 검증해야 한다. 이 상태를 운영판의 완전한 강제 업데이트 정책으로 간주하거나 정식 서버 gate를 삭제해서는 안 된다.

### 운영판에 반영할 목표 (구현·검증 계획, 아직 미반영)

- 사용자 요구: 프로그램이 시작되거나 새 작업 탭을 열려고 할 때 업데이트가 이미 확인되면 기존처럼 전체 화면 앞에 업데이트 창을 띄우고 바로 설치. 실제 편집·입력·다운로드·변환 중인 경우에만 작은 알림을 표시한다.
- 15분은 확인 쿨다운이지 반복 타이머가 아니다. 활동이 없을 때 GitHub 조회를 새로 추가하지 않는다. 실행/새 작업 시작 활동에 따라 확인하며 같은 앱의 여러 탭 및 재실행에서 중복 조회를 막는다. 현 정식판의 1시간을 15분 활동형으로 바꾸는 것은 운영판 통합안이며, 최종 승인 및 회귀 테스트 후 적용한다.
- 업데이트 확인이 필요한 새 작업 경계에서는 서버가 최신 확인 상태와 작업 보호 상태를 조율한다. 이미 검증된 새 버전은 새 작업 전 차단하되 기존 작업을 취소하지 않는다. GitHub 장애/오프라인/조회 제한을 새 버전 존재로 오인해 무기한 막지 않는다.
- 편집 중에는 작은 안내창: 지금 업데이트, 다음 실행, 닫기. 실제 작업 중 즉시 설치 금지, 미저장 입력만 있다면 사용자가 명시적으로 확인할 때에만 설치. 단순 탭 선택만으로는 편집 중이라고 판단하지 않는다.
- **다음 실행 예약은 앱 프로세스 단위로 관리**한다. 현재 실제 작업은 그대로 완료할 수 있고 새로고침/다른 브라우저 탭에서 설치가 시작되지 않는다. 다음 완전한 앱 실행에서 진행 중 작업이 없는지 확인하고 적용한다. 예약 상태는 정상 설치/새 버전 실행 확인 후 해제한다. 편집 설정 자동저장 기능 자체는 개발 범위가 아니다.
- 작업 상태와 설치 요청은 서버에서 최종 재확인하고 원자적으로 설치 진행 상태를 확보한다. 모든 신규 작업 경로(확장 포함)에 동일한 차단 원칙을 적용하고, 설치 시작 이후 신규 작업 생성이 경합으로 통과하지 않게 한다.
- GitHub 공식 릴리스·SHA-256·버전 비교·build identity·안전한 실행파일 교체/백업·기존 health check/rollback 절차를 재사용한다. 정식판과 Preview/TEST2 간 교차 설치 금지.
- 새 서버/원격 fleet 명령/별도 유료 도구 없이 GitHub 릴리스를 배포 원본으로 유지한다.

### 운영판 업데이트 검증 매트릭스

| 상황 | 기대 결과 |
| --- | --- |
| 시작/새 작업 탭, 새 버전 있음, 편집 없음 | 전체 화면 업데이트 안내, 즉시 설치 가능 |
| 구간 지정 탭만 열고 값은 기본값 | 작업 전과 동일. 불필요한 draft 판정 금지 |
| 본문/구간/링크 등 수정 중 | 작은 팝업만 표시, 기존 편집 유지, 즉시 설치 시 삭제 가능성 확인 |
| 다운로드/인코딩/AI/변환 실행 또는 대기 | 기존 작업 유지, 즉시 설치 불가, 다음 실행 선택 가능 |
| 작업 완료 후 | 즉시 설치 가능 여부 재평가, 새 작업 경계에서 업데이트 안내 |
| 다음 실행 예약 후 새로고침/새 탭 | 현재 프로세스 내 자동 설치 금지, 예약 유지 |
| 다음 실제 프로세스 시작 | 안전한 상태에서 예약된 공식 새 버전 적용, 성공 확인 |
| 여러 탭 중 한 탭 편집/다른 탭 새 실행 | 실제 작업 보호, 서버 차단과 팝업 일관성, 중복 설치 금지 |
| 업데이트 다운로드 중 새 작업 요청 | 모든 경로 차단, 이미 진행 중 작업 보호 |
| 오프라인/GitHub 429/timeout | 불필요한 중복 요청 및 무한 blocking 없음 |
| SHA-256/identity/버전 불일치, 파일 잠김 | 설치 거부/오류 표시, 기존 실행파일·데이터 유지 |
| 교체 후 기동 실패 | 기존 updater의 복구 절차 검증, 안전한 재설치 안내 |
| 정식/Preview/TEST2 상호 교차 | 모두 거부, 기존 채널 및 저장 위치 보존 |

## 7. 정식 운영판 적용 및 배포 절차 (담당 개발자용)

### A. 인수 및 통합 후보

1. 최신 main HEAD, 운영판 Latest release, VERSION 및 시험판 최신 공식 tag를 다시 확인한다. 이 문서는 위 날짜의 고정 기준이다.
2. 로컬의 안전한 개발 환경에서 main 기준 새 통합 브랜치를 만든다(예: `release/preview-integration`, 이름은 제안). 이전 Preview의 정확한 커밋을 비교하되 전체 브랜치를 merge하지 않는다.
3. §3 확정 범위만 이식한다. 현재 main의 기능/안전 정책/저장소 이전 호환을 우선 보존한다. 구간 API와 스크립트의 Preview 전용 조건, 안정판용 모듈 로드/라우트/게이트를 의도적으로 재구성하고 모든 테스트를 새 정식 조건으로 수정한다. 단순 `isPreviewBuild` 일괄 치환 금지. Preview 전용 브랜치, 포트, 리소스, updater, fleet 실험은 정식 채널에 섞지 않는다.
4. 실제 v2.0.1 기반 native Windows 업그레이드 및 §5~6 시험을 완료한다. 국회 live 실패와 GPU 미검증은 각각 명시적으로 해결/보류 결정하고, 검증되지 않은 기능은 배포 대상에서 제외한다. GPU benchmark 실험을 일반 실행에 연결하지 않는다.
5. PR을 만들고 리뷰/CI/업무 실사용 검증 결과, 변경 파일, 미해결 사항을 공유한다. 테스트 실행파일은 정식 Latest로 등록하지 않는다. 정식 배포 승인을 별도로 받는다.

### B. 정식 릴리스 작성

현재 stable VERSION은 2.0.1. 다음 정식 버전 번호는 개발자 검토·사용자 승인 후 확정한다(기능 추가가 큰 경우 v2.1.0은 후보일 뿐 확정 아님). 이미 발행한 태그나 EXE를 재사용/덮어쓰기 금지.

- 승인 후 VERSION, `docs/releases/v<버전>.md` 및 필요한 회귀 테스트를 함께 변경한다. `src/**`, `VERSION`, `tests/**`, `tools/**`, release.yml 변경을 main에 push하면 정식 배포 워크플로가 자동으로 실행된다. **PR merge 자체가 실제 정식 배포 트리거가 될 수 있으므로 승인 전 merge하지 않는다.**
- [현재 정식 release.yml](https://github.com/SIWON-MARKETING/clipcatch/blob/9c983a1d99f8d36cd76cf2805538d7ab9df07a9d/.github/workflows/release.yml)은 PR에서 검사하고, main push에서 검증을 통과하면 publish job으로 진행한다. Ubuntu media regression 및 Windows unit/vet, 브라우저/확장, 품질 AI 번들, 설치/롤백/업그레이드 검증을 유지한다. 새 구간/캐러셀/업데이트 검증도 필수 job으로 추가한다. 현재 선택형 국회 live 테스트는 결과를 명확하게 보고하며 미해결 상태를 무시한 정식 배포를 방지한다.
- 정식 빌드는 `-tags bundled_ai`, `-X main.appChannel=stable`, 확정 version을 사용해 **ClipCatch.exe**를 빌드한다. Windows 리소스·아이콘·메타데이터, `build-info.json`의 app=clipcatch/channel=stable/version, SHA-256, 정확한 소스 커밋을 확인한다.
- workflow는 기존 동일 태그가 있으면 오류로 중단하며, `ClipCatch.exe`, `SHA256SUMS`, `build-info.json`을 draft release에 등록 후 Latest로 공개한다. 정확한 커밋은 release target과 GitHub Actions 기록으로 확인한다. 변경된 바이너리가 승인된 후보인지 최종 확인한다.
- 실제 발행 후 Latest, 다운로드 자산, SHA-256, build identity, 업데이트 경로, 기존 v2.0.1 사용자 전환을 다시 검증한다. 테스트 설치 PC의 결과를 보고한 후 전체 운영 PC 적용 완료 여부를 별도로 확인한다.

### C. 직원 PC 업데이트 운영

1. 기존 운영판에 새 정식 릴리스가 공개되면 기존 updater가 활동 시 공식 GitHub를 확인한다. 아직 구버전인 PC는 그 구버전 코드의 확인 주기(현재 v2.0.1은 1시간 쿨다운)와 UI를 따른다. 새 15분 정책/작업 보호 개선은 새 버전 설치 후 적용된다.
2. 작업 전 업데이트 안내에서 설치·재실행한다. 작업 중일 경우 기존 작업을 완료한 뒤 설치하거나, 새 방식이 설치된 PC에서 다음 실행 예약을 이용한다. 모든 PC에 즉시 푸시되는 구조가 아니며 절대 시각을 보장하지 않는다.
3. 구버전 또는 업데이트 문제로 안내가 뜨지 않으면 [공식 정식 EXE](https://github.com/SIWON-MARKETING/clipcatch/releases/latest/download/ClipCatch.exe)를 받아 정식 설치 경로의 기존 안전한 교체 절차를 사용한다. 작업 중 종료 강제 금지. Preview EXE는 운영판에 설치하지 않는다. 데이터 폴더를 지우거나 수동으로 설치 경로를 섞지 않는다.
4. 운영 확인: 각 PC에서 실제 표시 버전과 실행/다운로드/편집이 정상인지 확인한다. 중앙 장비 목록·자동 수집은 승인되지 않았으므로 담당자 확인으로 한다.
5. 문제 발생 시 추가 배포 중단, 오류 코드/비식별 로그/버전 확인. 기존 바이너리 및 release 기록 보존. 설치 트랜잭션 실패는 기존 rollback 경로를 검증한다. 기능 결함으로 내려야 한다면 임의 downgrade/태그 덮어쓰기 대신 기존 정상 소스 기반의 **더 높은 버전 수정 릴리스**를 승인 후 발행한다. 심각한 문제의 경우 운영 적용 중단 및 정식 복구 경로 별도 협의.

### D. 이후 업데이트/시험판 관리

- 다음 시험판은 새 test.N 번호, 독립 브랜치, 버전 고정 workflow, exact commit, EXE/SHA256SUMS/SOURCE-COMMIT 및 문서/CI 기록으로 발행한다. test.26을 덮어쓰지 않는다.
- 정식 릴리스마다 사용자 변경 사항, 고정 커밋, 자산/해시, 시험/실패/미검증, 실사용 검증, 배포 승인 및 롤백 기준을 남긴다.
- 업데이트 조회 횟수, 작업 보호 및 안전장치의 변화는 승인받아 반영한다. GitHub API 반복 polling/중앙 서버/원격 fleet 기능을 별도 요청 없이 도입하지 않는다.
- 일반 사용자는 Releases에서 최신 정식 EXE만 받는다. 담당 개발자와 검토 AI는 이 문서 및 후속 릴리스 기록을 근거로 다음 계획을 작성한다.

## 8. 검토 AI에 전달할 작업 지시

> 저장소 SIWON-MARKETING/clipcatch의 이 인수인계 문서를 먼저 읽고, 고정 main/Preview 소스 및 실제 release/Actions 로그를 교차 검증하라. Preview test.26의 확정 기능을 운영판에 이식할 파일별 변경 계획, 차단해야 할 회귀 위험, 국회 CC-423 재현·해결 방안, 실제 Windows 업데이트 매트릭스 및 GPU 성능 검증 계획을 작성하라. Preview 전체 merge와 시험판 EXE의 이름 변경 배포를 금지한다. 운영판의 채널/기존 기능/데이터/설치/업데이터 및 기존 복구 로직을 유지하라. 모든 결과를 PASS/FAIL/미실행으로 구분하고, 미검증 사항이나 가정은 명시하라. 운영판 코드 변경, PR merge, VERSION 변경 및 정식 release는 별도 승인 없이 수행하지 말라.

## 9. 기록 및 제한

- 이 문서는 GitHub의 실제 파일, release API, compare 결과와 CI 로그를 확인해 작성했다. 소스 코드·릴리스 자산의 실행/변조를 이 인수인계 작업에서 수행하지 않았다.
- 자동 테스트 결과와 실제 업무 PC 결과를 구분한다. 실제 GPU 및 Windows 사용자 PC 업데이트 실증, 국회 영상 실패 원인 해결, 정식판 통합 빌드는 아직 완료되지 않았다.
- 정식판 전환 방법, 후보 버전 번호, 서버측 작업 보호 세부 구현은 검토 제안이다. 최종 승인된 것은 기존 기능과 사용자 요구이며, 통합 개발 및 실제 배포는 별도 승인 대상이다.
