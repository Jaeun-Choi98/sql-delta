import type { DatabaseInput, DbType, DropMode } from '../api/sqldelta'

// 비밀번호를 뺀 접속 정보만 브라우저에 기억한다.
export type SavedDatabase = Omit<DatabaseInput, 'password' | 'type'>

export interface SavedSettings {
  type: DbType
  source: SavedDatabase
  target: SavedDatabase
  dropMode: DropMode
}

const KEY = 'sqldelta.settings'

export const DEFAULT_PORT: Record<DbType, number> = { maria: 3306, oracle: 1521 }

export function emptyDatabase(type: DbType): SavedDatabase {
  return { host: '', port: DEFAULT_PORT[type], user: '', name: '', serviceName: '', schema: '' }
}

export function loadSettings(): SavedSettings {
  const fallback: SavedSettings = {
    type: 'maria',
    source: emptyDatabase('maria'),
    target: emptyDatabase('maria'),
    dropMode: 'comment',
  }
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) {
      return fallback
    }
    const parsed = JSON.parse(raw) as Partial<SavedSettings>
    return {
      type: parsed.type === 'oracle' ? 'oracle' : 'maria',
      source: { ...fallback.source, ...parsed.source },
      target: { ...fallback.target, ...parsed.target },
      dropMode: parsed.dropMode === 'execute' ? 'execute' : 'comment',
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
