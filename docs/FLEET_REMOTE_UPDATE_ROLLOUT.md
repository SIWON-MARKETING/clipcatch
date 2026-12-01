# ChatGPT 지시 → 전사 클립캐치 업데이트: 도입 준비

**상태: 개발 브랜치 test.15에 시험용 클라이언트/허브/명령 자동화 코드 마련. 실제 서버 배포·PC 연결·정식판 적용은 아직 안 됨.** 조직 GitHub 저장소는 Public이므로 비밀번호·인증 토큰·PC 식별 정보·영상은 커밋하지 않는다.

## 목표
사용자가 ChatGPT에서 **“클립캐치 시험판 전체 업데이트해”**라고 명시적으로 지시하면, 모델이 정확한 릴리스 태그와 대상 채널을 확인하고 승인된 GitHub 명령 파일에 한 번 기록한다. GitHub Actions가 등록된 HTTPS 중앙 허브에 명령을 전달하고, 연결된 각 PC는 **지속적인 SSE 연결**을 통해 즉시 명령을 받는다. **15분마다 업데이트 서버를 조회하지 않는다.**

`ChatGPT(승인) → SIWON-MARKETING GitHub 명령 기록 → GitHub Actions → HTTPS 중앙 허브 → SSE 연결된 PC → 공식 Release/체크섬/EXE 검증 → 작업 완료 후 재시작`

## 현재 준비된 소스
- 클라이언트: [src/fleet_update.go](../src/fleet_update.go). `CLIPCATCH_FLEET_EVENTS_URL`과 `CLIPCATCH_FLEET_AGENT_TOKEN`이 없으면 **완전히 비활성화**. Preview만 허용하며 HTTPS로 연결하고 실패 시 연결 재시도. 버전·채널·명령 ID·14일 유효기간 검증. 현재 작업이 없을 때만 설치 시도.
- 허브: [tools/fleet-hub/app.py](../tools/fleet-hub/app.py). Python 표준 라이브러리 SSE 서버. 별도 관리자/에이전트 토큰 필요. 최신 명령은 0600 JSON 파일에 원자적으로 저장해 재접속 기기에 다시 전달. 정식판 명령은 기본 차단.
- 명령: [ops/remote-updates/command.json](../ops/remote-updates/command.json) — **execute:false** 기본값, 배포 트리거 아님.
- 브리지: [.github/workflows/fleet-update-command.yml](../.github/workflows/fleet-update-command.yml) — `main` 명령 파일이 변경될 때만 실행. Preview/정식판 정확한 GitHub Release와 SHA256SUMS, 소스 커밋 파일 존재 여부 검사 후 허브 전달. 허브 URL/토큰 비설정 시 실행 안 함.

## 운영 전에 반드시 필요한 항목
1. 기존 시원마케팅 HTTPS 서버 또는 별도 안전한 사내 서버에 허브 배포. 엔드포인트는 **HTTPS**여야 하며 허브 자체는 반드시 loopback 주소에 바인딩. 관리자가 직접 토큰을 생성해 해당 서버/PC에 보안 설정한다.
2. GitHub 조직 저장소 비밀값: `CLIPCATCH_FLEET_HUB_URL` (예: `https://업데이트-허브/v1/commands`), `CLIPCATCH_FLEET_ADMIN_TOKEN`. **정식판 허용 비밀값은 설정하지 않는다.**
3. 시험 PC 2대를 첫 설치/등록: `CLIPCATCH_FLEET_EVENTS_URL` (예: `https://업데이트-허브/v1/events`), `CLIPCATCH_FLEET_AGENT_TOKEN`. 중앙 연결이 없는 구버전에는 원격 명령을 보낼 수 없으므로 **최초 1회 버전 교체/등록**이 필요하다.
4. GitHub `main`에 명령 워크플로를 반영하고, 허브의 안전한 인증 로그 및 승인 흐름을 점검한다. **현재는 테스트 브랜치에만 존재한다.**
5. 시험판 test.15 → 추후 다음 Preview 버전으로 **2대 동시 수신·실행·재시작·파일 보존·실패 복구**를 실기기로 검증한다. 인터넷이 끊긴 PC는 허브 재접속 시 최신 명령(14일 유효)을 확인한다.
6. 완료/실패 결과를 모든 PC에서 수집하는 에이전트별 확인(ack)/대시보드는 별도 구축해야 한다. 현재 허브는 명령 **전달**만 지원한다. 사용자가 모든 PC의 성공을 확인할 수 있기 전에는 “전원 업데이트 완료”라고 보고하지 않는다.

## 안전 규칙
- 명령에는 **버전·채널만** 담고 임의의 EXE 주소, 파일 경로, 쉘 명령, 스크립트 실행, 사용자 영상·자격증명을 허용하지 않는다.
- 연결된 PC에서도 GitHub 공식 릴리스 태그·소유자·SHA256SUMS·EXE 빌드 신원을 다시 검증하며 버전 강등을 막는다.
- 진행 중인 다운로드·편집 작업이 있으면 종료하지 않고 작업 종료 후에 업데이트한다. 실패하면 기존 설치본/사용자 파일을 지우지 않는다.
- **운영판은 현재 완전 비활성 상태**. 시험판 검증 후 운영판 소스에 별도 PR, 이사/관리자 승인, 제한된 PC 시범 운영과 롤백 테스트가 필요하다.
- 허브 액세스 토큰을 PC에 배포하는 방식은 IT/담당자 권한 체계와 맞춰야 한다. 운영 전에는 디바이스별 분리 토큰, 강제 폐기, 감사 로그, 업데이트 완료 응답 기능을 추가 검토한다.

## 실제 ChatGPT 지시 예시 (향후 활성화 후)
“ClipCatch Preview V2 전체를 `2.0.1-test.16`으로 업데이트해.” → 대상, 버전, 공식 릴리스 및 검증 파일 확인 → 사용자가 최종 승인 → `main`의 `ops/remote-updates/command.json`에 고유 요청 ID/정확한 Preview 버전/`execute:true`를 기록 → Actions가 허브로 전달 → 허브 연결 PC에 적용. **추가 설치 서버·앱 연결 전에는 실행 불가.**

현재 적용 확인: Preview test.15 코드 작성 단계. 운영판은 기존 `v2.0.1` 유지.
