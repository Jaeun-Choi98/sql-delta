import { useState } from 'react'
import { errorMessage } from '../api/client'
import { isOracleLike, testConnection, type DbType } from '../api/sqldelta'
import type { SavedDatabase } from '../utils/storage'
import styles from './DbForm.module.css'

interface Props {
  idPrefix: string
  title: string
  description: string
  type: DbType
  value: SavedDatabase
  password: string
  disabled: boolean
  onChange: (value: SavedDatabase) => void
  onPasswordChange: (password: string) => void
}

type TestState = { status: 'idle' } | { status: 'testing' } | { status: 'ok' } | { status: 'error'; message: string }

export default function DbForm({ idPrefix, title, description, type, value, password, disabled, onChange, onPasswordChange }: Props) {
  const [test, setTest] = useState<TestState>({ status: 'idle' })

  const set = <K extends keyof SavedDatabase>(key: K, v: SavedDatabase[K]) => {
    onChange({ ...value, [key]: v })
    setTest({ status: 'idle' })
  }

  const runTest = async () => {
    setTest({ status: 'testing' })
    try {
      await testConnection({ ...value, type, password })
      setTest({ status: 'ok' })
    } catch (e) {
      setTest({ status: 'error', message: errorMessage(e) })
    }
  }

  const id = (name: string) => `${idPrefix}-${name}`

  return (
    <fieldset className={styles.form} disabled={disabled}>
      <legend className={styles.legend}>
        <span className={styles.title}>{title}</span>
        <span className="muted">{description}</span>
      </legend>

      <div className={styles.grid}>
        <div className={styles.field}>
          <label htmlFor={id('host')} className="required">호스트</label>
          <input id={id('host')} value={value.host} onChange={(e) => set('host', e.target.value)} required />
        </div>
        <div className={styles.field}>
          <label htmlFor={id('port')} className="required">포트</label>
          <input
            id={id('port')}
            type="number"
            min={1}
            max={65535}
            value={value.port || ''}
            onChange={(e) => set('port', Number(e.target.value))}
            required
          />
        </div>

        <div className={styles.field}>
          <label htmlFor={id('user')} className="required">계정</label>
          <input id={id('user')} value={value.user} onChange={(e) => set('user', e.target.value)} required autoComplete="off" />
        </div>
        <div className={styles.field}>
          <label htmlFor={id('password')}>비밀번호</label>
          <input
            id={id('password')}
            type="password"
            value={password}
            onChange={(e) => {
              onPasswordChange(e.target.value)
              setTest({ status: 'idle' })
            }}
            autoComplete="new-password"
          />
        </div>

        {type === 'oracle' ? (
          <div className={styles.field}>
            <label htmlFor={id('service')} className="required">서비스명</label>
            <input id={id('service')} value={value.serviceName} onChange={(e) => set('serviceName', e.target.value)} required />
          </div>
        ) : (
          <div className={styles.field}>
            <label htmlFor={id('name')} className="required">데이터베이스</label>
            <input id={id('name')} value={value.name} onChange={(e) => set('name', e.target.value)} required />
          </div>
        )}
        {type !== 'maria' && (
          <div className={styles.field}>
            <label htmlFor={id('schema')}>스키마</label>
            <input
              id={id('schema')}
              value={value.schema}
              placeholder={isOracleLike(type) ? '비우면 계정과 같음' : '비우면 public'}
              onChange={(e) => set('schema', e.target.value)}
            />
          </div>
        )}
      </div>

      <div className={styles.test}>
        <button type="button" onClick={runTest} disabled={test.status === 'testing'}>
          {test.status === 'testing' ? '확인 중...' : '접속 확인'}
        </button>
        {test.status === 'ok' && <span className={styles.ok}>접속되었습니다</span>}
        {test.status === 'error' && (
          <span className={`error-text ${styles.message}`} title={test.message} role="alert">
            {test.message}
          </span>
        )}
      </div>
    </fieldset>
  )
}
