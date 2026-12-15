import { useCallback, useEffect, useState } from 'react'
import { ApiError, errorMessage, setUnauthorizedHandler } from './api/client'
import { logout, me, type User } from './api/sqldelta'
import ComparePage from './pages/ComparePage'
import LoginPage from './pages/LoginPage'
import styles from './App.module.css'

type AuthState = { status: 'loading' } | { status: 'error'; message: string } | { status: 'guest' } | { status: 'user'; user: User }

export default function App() {
  const [auth, setAuth] = useState<AuthState>({ status: 'loading' })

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

  return (
    <>
      <header className={styles.header}>
        <span className={styles.brand}>sqldelta</span>
        <span className="muted">스키마 비교 · 동기화 스크립트 생성</span>
        <span className={styles.spacer} />
        <span className="muted">{auth.user.name}</span>
        <button type="button" onClick={doLogout}>로그아웃</button>
      </header>
      <ComparePage />
    </>
  )
}
