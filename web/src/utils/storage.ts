import type { DatabaseInput, DbType, DropMode, Tablespaces } from '../api/sqldelta'

// 비밀번호를 뺀 접속 정보만 브라우저에 기억한다.
export type SavedDatabase = Omit<DatabaseInput, 'password' | 'type'>

export interface SavedSettings {
  type: DbType
  source: SavedDatabase
  target: SavedDatabase
  dropMode: DropMode
  tablespaces: Tablespaces // oracle 결과 화면에서 입력
}

const KEY = 'sqldelta.settings'

export const DEFAULT_PORT: Record<DbType, number> = { maria: 3306, oracle: 1521, postgres: 5432, tibero: 8629 }

export function parseDbType(v: unknown): DbType {
  return v === 'oracle' || v === 'postgres' || v === 'tibero' ? v : 'maria'
}

// DB 종류를 바꿀 때: 비었거나 다른 종류의 기본 포트면 새 기본 포트로 바꾼다.
export function portForType(type: DbType, port: number): number {
  return !port || Object.values(DEFAULT_PORT).includes(port) ? DEFAULT_PORT[type] : port
}

export function emptyDatabase(type: DbType): SavedDatabase {
  return { host: '', port: DEFAULT_PORT[type], user: '', name: '', serviceName: '', schema: '' }
}

export function loadSettings(): SavedSettings {
  const fallback: SavedSettings = {
    type: 'maria',
    source: emptyDatabase('maria'),
    target: emptyDatabase('maria'),
    dropMode: 'comment',
    tablespaces: { tableTablespace: '', indexTablespace: '' },
  }
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) {
      return fallback
    }
    const parsed = JSON.parse(raw) as Partial<SavedSettings>
    return {
      type: parseDbType(parsed.type),
      source: { ...fallback.source, ...parsed.source },
      target: { ...fallback.target, ...parsed.target },
      dropMode: parsed.dropMode === 'execute' ? 'execute' : 'comment',
      tablespaces: { ...fallback.tablespaces, ...parsed.tablespaces },
    }
  } catch {
    return fallback
  }
}

export function saveSettings(settings: SavedSettings): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(settings))
  } catch {
    // 저장 공간을 쓸 수 없으면 기억하지 않는다
  }
}

// 페이지별 입력값(비밀번호 제외)을 기억한다.
export function loadValue<T extends object>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key)
    return raw ? { ...fallback, ...(JSON.parse(raw) as Partial<T>) } : fallback
  } catch {
    return fallback
  }
}

export function saveValue(key: string, value: object): void {
  try {
    localStorage.setItem(key, JSON.stringify(value))
  } catch {
    // 저장 공간을 쓸 수 없으면 기억하지 않는다
  }
}
