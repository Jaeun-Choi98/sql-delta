import { useState, type FormEvent } from 'react'
import { errorMessage, isAbortError } from '../api/client'
import { login, type User } from '../api/sqldelta'
import styles from './LoginPage.module.css'

interface Props {
  onLogin: (user: User) => void
}

export default function LoginPage({ onLogin }: Props) {
  const [id, setId] = useState('')
  const [password, setPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    setError('')
    try {
      onLogin(await login(id, password))
    } catch (err) {
      if (!isAbortError(err)) {
        setError(errorMessage(err))
      }
      setSubmitting(false)
    }
  }

  return (
    <main className={styles.page}>
      <form className={styles.form} onSubmit={submit}>
        <h1 className={styles.title}>sqldelta</h1>
        <p className="muted">스키마 비교와 동기화 스크립트 생성</p>

        <div className={styles.field}>
          <label htmlFor="login-id" className="required">아이디</label>
          <input id="login-id" value={id} onChange={(e) => setId(e.target.value)} required autoFocus autoComplete="username" />
        </div>
        <div className={styles.field}>
          <label htmlFor="login-password" className="required">비밀번호</label>
          <input
            id="login-password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            autoComplete="current-password"
          />
        </div>

        {error && <p className="error-text" role="alert">{error}</p>}

        <button type="submit" className="primary" disabled={submitting || !id || !password}>
          {submitting ? '로그인 중...' : '로그인'}
        </button>
      </form>
    </main>
  )
}
