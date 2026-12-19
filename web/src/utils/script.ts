import type { DbType } from '../api/sqldelta'

// 스크립트 다운로드/복사 공용 함수

export function downloadText(fileName: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = fileName
  a.click()
  URL.revokeObjectURL(url)
}

// navigator.clipboard 는 HTTPS 나 localhost 에서만 있다. 폐쇄망에서 http://IP 로 접속하면 없으므로
// 숨긴 입력란을 선택해 복사 명령으로 복사한다.
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 권한 거부 등: 아래 방식으로 다시 시도
    }
  }
  return copyWithSelection(text)
}

function copyWithSelection(text: string): boolean {
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const area = document.createElement('textarea')
  area.value = text
  area.setAttribute('readonly', '')
  area.style.position = 'fixed'
  area.style.top = '0'
  area.style.left = '0'
  area.style.opacity = '0'
  document.body.appendChild(area)
  area.select()
  let ok = false
  try {
    // 대체 API 가 없어 사용한다 (보안 컨텍스트가 아닌 페이지에서 클립보드에 쓰는 유일한 방법)
    ok = document.execCommand('copy')
  } catch {
    ok = false
  }
  document.body.removeChild(area)
  active?.focus()
  return ok
}

const KIND_LABELS: Record<string, string> = {
  TABLE: '테이블',
  INDEX: '인덱스',
  SEQUENCE: '시퀀스',
  VIEW: '뷰',
  FUNCTION: '함수',
  PROCEDURE: '프로시저',
  PACKAGE: '패키지',
  'PACKAGE BODY': '패키지 본문',
  TRIGGER: '트리거',
  EVENT: '이벤트',
  JOB: '잡',
  TYPE: '타입',
  DOMAIN: '도메인',
  'MATERIALIZED VIEW': '구체화된 뷰',
}

export function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind
}

// 백엔드 config.Tablespaces.Validate 와 같은 규칙 (따옴표 없는 Oracle 식별자)
export const TABLESPACE_PATTERN = '[A-Za-z][A-Za-z0-9_$#]{0,127}'
export const TABLESPACE_TITLE = '영문자로 시작하고 영문자, 숫자, _, $, # 만 사용할 수 있습니다'

// 백엔드 config.NormalizeSchema 와 같은 규칙
export const SCHEMA_PATTERN: Record<DbType, string> = {
  oracle: TABLESPACE_PATTERN,
  tibero: TABLESPACE_PATTERN,
  maria: '[A-Za-z0-9_$]{1,64}',
  postgres: '[A-Za-z0-9_$]{1,63}',
}
export const SCHEMA_TITLE: Record<DbType, string> = {
  oracle: TABLESPACE_TITLE,
  tibero: TABLESPACE_TITLE,
  maria: '영문자, 숫자, _, $ 만 사용할 수 있습니다',
  postgres: '영문자, 숫자, _, $ 만 사용할 수 있습니다',
}
