import { request } from './client'

export type DbType = 'maria' | 'oracle'
export type DropMode = 'comment' | 'execute'

// 백엔드 request.DatabaseRequest
export interface DatabaseInput {
  type: DbType
  host: string
  port: number
  user: string
  password: string
  name: string // maria: database
  serviceName: string // oracle
  schema: string // oracle: 비우면 USER
}

export type ChangeAction = 'create' | 'alter' | 'drop'

// 백엔드 diffservice.Change
export interface Change {
  action: ChangeAction
  kind: string
  table?: string
  name: string
  detail?: string
}

// 백엔드 response.CompareResponse
export interface CompareResult {
  generatedAt: string
  fileName: string
  script: string
  changes: Change[]
  warnings: string[]
}

export interface User {
  name: string
}

export function login(id: string, password: string): Promise<User> {
  return request<User>('/api/auth/login', { method: 'POST', body: { id, password } })
}

export function logout(): Promise<unknown> {
  return request<unknown>('/api/auth/logout', { method: 'POST' })
}

export function me(): Promise<User> {
  return request<User>('/api/auth/me')
}

export function testConnection(database: DatabaseInput): Promise<unknown> {
  return request<unknown>('/api/connection/test', { method: 'POST', body: { database } })
}

export function compare(
  source: DatabaseInput,
  target: DatabaseInput,
  dropMode: DropMode,
  signal: AbortSignal,
): Promise<CompareResult> {
  return request<CompareResult>('/api/compare', { method: 'POST', body: { source, target, dropMode }, signal })
}
