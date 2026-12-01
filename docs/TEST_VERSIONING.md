# ClipCatch 테스트 버전 관리 기준

승인일: 2026-11-26. 정식 버전과 테스트 버전 모두 GitHub에서 추적한다.

## 원칙

1. 모든 테스트 빌드는 정확한 소스 커밋에 대응하는 **고유 버전**을 갖는다(예: `2.0.1-test.9`, `2.0.1-test.10`). 실행파일의 `go version -m` 내 `vcs.revision`으로 빌드 원본을 확인한다.
2. 테스트 버전별 GitHub 브랜치를 고정해 구분한다: `test/clipcatch-preview-<버전>`. 각 빌드를 만든 뒤에는 그 브랜치의 해당 커밋 해시를 테스트 기록에 적는다. 과거 테스트 브랜치를 새 버전으로 덮어쓰지 않는다.
3. 테스트 로그에는 요구사항, 변경 파일, 확인한 항목/실패/미실행, 빌드 명령/실행환경, ZIP/EXE SHA-256, 이전 버전 복구 기준을 남긴다. **검증되지 않은 항목을 통과로 표시하지 않는다.**
4. 배포용 테스트 ZIP은 해당 소스 커밋에서 빌드해야 한다. GitHub Actions 보관 기간은 영구 보존이 아니므로 필요한 테스트 실행파일은 GitHub prerelease 또는 별도 승인된 보관처에 체크섬과 함께 저장한다. Git 브랜치만 생성한 상태를 실행파일 보관 완료로 부르지 않는다.
5. `main` 정식 빌드와 테스트 브랜치를 분리한다. 운영 실행파일, 설치 경로, 데이터 폴더, 포트, 업데이트 피드, 브라우저 확장 페어링을 임의로 변경하지 않는다. 정식 버전 반영/배포는 별도 승인 후 검증한다.
6. 사용자 콘텐츠/영상 파일, 계정/토큰/쿠키, PC 설치 폰트는 GitHub에 올리지 않는다. 일반 테스트 증거는 민감 정보를 제거하고 기록한다.

## 현재 기준

- `2.0.1-test.9`: 정확한 소스 커밋 `1b766874219d3c3d3ef987f1390f1aa1cafd664f`; 브랜치 `test/clipcatch-preview-2.0.1-test.9`.
- `2.0.1-test.10`: 소스 기록 및 Actions 빌드 이력 보존(Windows 빌드 성공, 전체 통합 검사 실패). 브랜치 `test/clipcatch-preview-2.0.1-test.10`.
- `2.0.1-test.11`: `test.10` 기반 Preview 브랜치 `test/clipcatch-preview-2.0.1-test.11`.
- `2.0.1-test.12`: Preview 브랜치 `test/clipcatch-preview-2.0.1-test.12`, CI 및 Pre-release 완료.
- `2.0.1-test.13`: Preview 브랜치 `test/clipcatch-preview-2.0.1-test.13`, 배포 소스 `ca08277d90ce46109c2b99528fd1ce06142dbe73`, CI 검증 후 Pre-release 완료.

## 버전별 기록

- [2.0.1-test.9](test-builds/2.0.1-test.9.md)
- [2.0.1-test.10](test-builds/2.0.1-test.10.md)
- [2.0.1-test.13 개발·검증 기록](https://github.com/SIWON-MARKETING/clipcatch/blob/test/clipcatch-preview-2.0.1-test.13/docs/test-builds/2.0.1-test.13.md)

## 현재 시험판 실행파일 (조직 GitHub)

- **현재 시험판**: [ClipCatch Preview V2 test.13 Pre-release](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.13) — [Windows·미디어·Chromium 통합 CI 모두 성공](https://github.com/SIWON-MARKETING/clipcatch/actions/runs/46551103284). HEX/RGB 편집, 줄바꿈 본문 위쪽 확장, 글씨 위치 숫자 입력 제거, 본문 카드 정중앙 버튼 및 Preview V2 전용 업데이트 확인/설치 기능. 실제 사용자 PC의 차기 버전 간 업데이트 실험은 별도.
- **이전 시험판**: [test.12 Pre-release](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.12) — 자동 업데이트 기능 없는 보관본.
- **이전 시험판**: [test.11 Pre-release](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.11) — 이전 버전으로 보존.
- **과거 보관용**: [test.10 Pre-release](https://github.com/SIWON-MARKETING/clipcatch/releases/tag/preview-v2.0.1-test.10) — 이전 Windows QA 미통과 버전. 보존/비교용이며 사용 비권장.
- **정식 운영판**: [Stable Releases](https://github.com/SIWON-MARKETING/clipcatch/releases/latest) — Preview와 별도.

## Preview 실행파일 보관 규칙 (2026-12-01)

- **정식 버전**은 `main`에서 빌드하고 `vX.Y.Z` 릴리스(최신판)에만 등록한다.
- **Preview 시험판**은 각 버전별 독립 테스트 브랜치에서 빌드해 `preview-vX.Y.Z-test.N` 태그의 GitHub **Pre-release**에 올린다. `--latest=false`를 유지한다.
- Windows EXE, `SHA256SUMS`, `SOURCE-COMMIT.txt`, 테스트 범위·미검증·주의사항을 함께 게시하고, 성공한 자동검사와 정확한 Git 커밋을 연결한다. Windows 설치파일만 빌드됐거나 일부 QA가 실패하면 **실행파일을 릴리스 완료로 표시하지 않는다.**
- **test.13부터** Preview 앱은 운영판·TEST2와 별개의 포트·데이터·업데이트 릴리스 채널에서 시작 시/15분 간격으로 새 Preview 버전을 확인하고, 사용자가 설치 버튼을 누르면 검증된 Preview 실행파일로 교체·재시작한다. test.12 이전 설치본에는 해당 코드가 없으므로 처음 test.13로 한 번은 직접 설치해야 한다. 후속 버전으로의 실제 Windows 교체 테스트는 차기 릴리스 시 별도 진행한다.
- 이미 발행한 태그/실행파일을 덮어쓰지 않고 다음 `test.N` 번호를 발급한다. 이전 태그와 브랜치는 삭제하지 않는다.
- 최신 시험판의 자동 발행 정의: [test.13 전용 검증·Pre-release 워크플로](https://github.com/SIWON-MARKETING/clipcatch/blob/test/clipcatch-preview-2.0.1-test.13/.github/workflows/segment-preview.yml). **다음 테스트 버전에서는 해당 브랜치·빌드 버전·태그를 함께 변경해야 한다.**
- 테스트 자료의 폰트, 쿠키, 토큰, 개인 영상, 개인 파일 경로는 릴리스에 포함하지 않는다.
