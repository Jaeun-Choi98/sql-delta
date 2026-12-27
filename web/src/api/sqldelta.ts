import { request } from './client'

export type DbType = 'maria' | 'oracle' | 'postgres' | 'tibero'
export type TransformDbType = Exclude<DbType, 'postgres'> // 스크립트 변환이 지원하는 종류

// Oracle 문법을 쓰는 종류 (TABLESPACE, 대문자 스키마)
export function isOracleLike(type: DbType): boolean {
  return type === 'oracle' || type === 'tibero'
}
export type DropMode = 'comment' | 'execute'

// 백엔드 request.DatabaseRequest
export interface DatabaseInput {
  type: DbType
  host: string
  port: number
  user: string
  password: string
  name: string // maria, postgres, tibero: database
  serviceName: string // oracle
  schema: string // oracle, tibero: 비우면 USER, postgres: 비우면 public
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

// 백엔드 request.TablespaceRequest. 비우면 TABLESPACE 절을 생략한다 (oracle, tibero 만 사용)
export interface Tablespaces {
  tableTablespace: string
  indexTablespace: string
}

// 백엔드 response.CompareResponse
export interface CompareResult {
  id: string // 스크립트 재생성에 사용
  dbType: DbType
  generatedAt: string
  fileName: string
  script: string
  changes: Change[]
  warnings: string[]
}

// 백엔드 response.ScriptResponse
export interface ScriptResult {
  script: string
  warnings: string[]
}

// 백엔드 response.MeResponse
export interface User {
  name: string
  admin: boolean
}

// 백엔드 response.UserResponse (관리자 전용)
export interface ManagedUser {
  name: string
  idHash: string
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

export function listUsers(): Promise<ManagedUser[]> {
  return request<ManagedUser[]>('/api/users')
}

export function addUser(name: string, id: string, password: string): Promise<unknown> {
  return request<unknown>('/api/users', { method: 'POST', body: { name, id, password } })
}

export function deleteUser(idHash: string): Promise<unknown> {
  return request<unknown>(`/api/users/${encodeURIComponent(idHash)}`, { method: 'DELETE' })
}

export function resetPassword(idHash: string, password: string): Promise<unknown> {
  return request<unknown>(`/api/users/${encodeURIComponent(idHash)}/password`, { method: 'PUT', body: { password } })
}

export function testConnection(database: DatabaseInput): Promise<unknown> {
  return request<unknown>('/api/connection/test', { method: 'POST', body: { database } })
}

export function compare(
  source: DatabaseInput,
  target: DatabaseInput,
  dropMode: DropMode,
  tablespaces: Tablespaces,
  signal: AbortSignal,
): Promise<CompareResult> {
  return request<CompareResult>('/api/compare', {
    method: 'POST',
    body: { source, target, dropMode, ...tablespaces },
    signal,
  })
}

// DB 를 다시 읽지 않고 TABLESPACE 만 바꿔 스크립트를 다시 만든다. 결과는 서버에 1시간 보관된다.
export function renderScript(id: string, tablespaces: Tablespaces): Promise<ScriptResult> {
  return request<ScriptResult>(`/api/compare/${encodeURIComponent(id)}/script`, { method: 'POST', body: tablespaces })
}

// 백엔드 diffservice.KindCount
export interface KindCount {
  kind: string
  count: number
}

// 백엔드 response.ERDResponse
export interface ErdDiagram {
  title: string
  code: string // Mermaid erDiagram 코드
  fileName: string // .mmd
  tables: number
  relations: number
}

// 백엔드 response.ExtractResponse
export interface ExtractResult {
  dbType: DbType
  generatedAt: string
  fileName: string
  script: string
  erds: ErdDiagram[] // 테이블과 관계. Mermaid 한도를 넘으면 여러 개
  erdColumns: ErdDiagram[] // 컬럼까지 넣은 ERD
  objects: KindCount[]
  warnings: string[]
}

// 백엔드 request.TransformRequest
export interface TransformInput extends Tablespaces {
  dbType: TransformDbType
  script: string
  schema: string // 비우면 바꾸지 않음
}

// 백엔드 response.TransformResponse
export interface TransformResult {
  script: string
  statements: number
  changed: number
  warnings: string[]
}

// 백엔드 dbhandler.Query (카탈로그 조회 쿼리 가이드)
export interface CatalogQuery {
  file: string
  title: string
  params: string // 바인드/치환 안내 (줄바꿈 구분)
  sql: string // 끝의 ; 포함
}

export function queries(type: DbType, signal: AbortSignal): Promise<CatalogQuery[]> {
  return request<CatalogQuery[]>(`/api/queries/${type}`, { signal })
}

export function extract(database: DatabaseInput, signal: AbortSignal): Promise<ExtractResult> {
  return request<ExtractResult>('/api/extract', { method: 'POST', body: { database }, signal })
}

export function transform(input: TransformInput): Promise<TransformResult> {
  return request<TransformResult>('/api/transform', { method: 'POST', body: input })
}
