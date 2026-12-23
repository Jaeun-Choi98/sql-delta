// 백엔드 BaseResponse 공통 형식: result 가 0 이면 성공, 아니면 data 에 오류 메시지(string)
export interface BaseResponse<T> {
  result: number
  data: T
}

export class ApiError extends Error {
  readonly result: number
  readonly status: number

  constructor(result: number, message: string, status: number) {
    super(message)
    this.result = result
    this.status = status
  }
}

let unauthorizedHandler: (() => void) | null = null

// 401 응답을 받으면 호출된다 (로그인 화면 전환)
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, signal } = options

  let res: Response
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: 'same-origin',
      signal,
    })
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') {
      throw e
    }
    throw new ApiError(-1, '서버에 연결할 수 없습니다', 0)
  }

  if (res.status === 401) {
    unauthorizedHandler?.()
  }

  let json: BaseResponse<unknown>
  try {
    json = (await res.json()) as BaseResponse<unknown>
  } catch {
    throw new ApiError(-1, `서버 응답을 해석할 수 없습니다 (HTTP ${res.status})`, res.status)
  }

  if (json.result !== 0) {
    const message = typeof json.data === 'string' ? json.data : '요청을 처리하지 못했습니다'
    throw new ApiError(json.result, message, res.status)
  }
  return json.data as T
}

export function isAbortError(e: unknown): boolean {
  return e instanceof DOMException && e.name === 'AbortError'
}

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) {
    return e.message
  }
  return '알 수 없는 오류가 발생했습니다'
}
