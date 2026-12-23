import { useCallback, useEffect, useState } from 'react'
import { ApiError, errorMessage, setUnauthorizedHandler } from './api/client'
import { logout, me, type User } from './api/sqldelta'
import ComparePage from './pages/ComparePage'
import ExtractPage from './pages/ExtractPage'
import LoginPage from './pages/LoginPage'
import QueryPage from './pages/QueryPage'
import TransformPage from './pages/TransformPage'
import UsersPage from './pages/UsersPage'
import styles from './App.module.css'

// 화면 (주소의 #compare, #extract, #transform, #queries, #users)
const PAGES = [
  { id: 'compare', label: '비교', admin: false },
  { id: 'extract', label: '추출', admin: false },
  { id: 'transform', label: '스크립트 변환', admin: false },
  { id: 'queries', label: '쿼리', admin: false },
  { id: 'users', label: '사용자 관리', admin: true },
] as const
type PageId = (typeof PAGES)[number]['id']

function pageFromHash(): PageId {
  const id = window.location.hash.replace(/^#\/?/, '')
  return PAGES.find((p) => p.id === id)?.id ?? 'compare'
}

type AuthState = { status: 'loading' } | { status: 'error'; message: string } | { status: 'guest' } | { status: 'user'; user: User }

export default function App() {
  const [auth, setAuth] = useState<AuthState>({ status: 'loading' })
  const [page, setPage] = useState<PageId>(pageFromHash)

  useEffect(() => {
    const onHash = () => setPage(pageFromHash())
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  const check = useCallback(async () => {
    setAuth({ status: 'loading' })
    try {
      setAuth({ status: 'user', user: await me() })
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        setAuth({ status: 'guest' })
      } else {
        setAuth({ status: 'error', message: errorMessage(e) })
      }
    }
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(() => setAuth({ status: 'guest' }))
    void check()
    return () => setUnauthorizedHandler(null)
  }, [check])

  const doLogout = async () => {
    try {
      await logout()
    } finally {
      setAuth({ status: 'guest' })
    }
  }

  switch (auth.status) {
    case 'loading':
      return <p className={`muted ${styles.center}`}>불러오는 중...</p>
    case 'error':
      return (
        <div className={styles.center}>
          <p className="error-text" role="alert">{auth.message}</p>
          <button type="button" onClick={check}>다시 시도</button>
        </div>
      )
    case 'guest':
      return <LoginPage onLogin={(user) => setAuth({ status: 'user', user })} />
  }

  const isAdmin = auth.user.admin
  const pages = PAGES.filter((p) => isAdmin || !p.admin)
  // 관리자가 아니면 #users 로 들어와도 비교 화면을 보여준다 (권한은 서버가 검사)
  const current = pages.some((p) => p.id === page) ? page : 'compare'

  return (
    <>
      <header className={styles.header}>
        <span className={styles.brand}>sqldelta</span>
        <nav className={styles.nav} aria-label="메뉴">
          {pages.map((p) => (
            <a key={p.id} href={`#${p.id}`} aria-current={current === p.id ? 'page' : undefined}>
              {p.label}
            </a>
          ))}
        </nav>
        <span className={styles.spacer} />
        <span className="muted">{auth.user.name}</span>
        <button type="button" onClick={doLogout}>로그아웃</button>
      </header>
      {/* 화면을 옮겨도 입력과 결과가 남도록 숨기기만 한다 */}
      <div hidden={current !== 'compare'}>
        <ComparePage />
      </div>
      <div hidden={current !== 'extract'}>
        <ExtractPage />
      </div>
      <div hidden={current !== 'transform'}>
        <TransformPage />
      </div>
      <div hidden={current !== 'queries'}>
        <QueryPage />
      </div>
      {isAdmin && (
        <div hidden={current !== 'users'}>
          <UsersPage />
        </div>
      )}
    </>
  )
}
