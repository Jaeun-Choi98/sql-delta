// 스크립트 다운로드/복사 공용 함수

export function downloadText(fileName: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = fileName
  a.click()
  URL.revokeObjectURL(url)
}

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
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
}

export function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind
}

// 백엔드 config.Tablespaces.Validate 와 같은 규칙 (따옴표 없는 Oracle 식별자)
export const TABLESPACE_PATTERN = '[A-Za-z][A-Za-z0-9_$#]{0,127}'
export const TABLESPACE_TITLE = '영문자로 시작하고 영문자, 숫자, _, $, # 만 사용할 수 있습니다'

// 백엔드 config.NormalizeSchema 와 같은 규칙
export const SCHEMA_PATTERN: Record<'maria' | 'oracle', string> = {
  oracle: TABLESPACE_PATTERN,
  maria: '[A-Za-z0-9_$]{1,64}',
}
export const SCHEMA_TITLE: Record<'maria' | 'oracle', string> = {
  oracle: TABLESPACE_TITLE,
  maria: '영문자, 숫자, _, $ 만 사용할 수 있습니다',
}
