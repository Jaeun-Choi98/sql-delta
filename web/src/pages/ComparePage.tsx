import { useEffect, useRef, useState, type FormEvent } from 'react'
import { errorMessage, isAbortError } from '../api/client'
import { compare, renderScript, type CompareResult, type DbType, type DropMode, type Tablespaces } from '../api/sqldelta'
import ChangeTable from '../components/ChangeTable'
import DbForm from '../components/DbForm'
import ScriptView from '../components/ScriptView'
import { formatNumber } from '../utils/format'
import { DEFAULT_PORT, loadSettings, saveSettings, type SavedSettings } from '../utils/storage'
import styles from './ComparePage.module.css'

type RunState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'done'; result: CompareResult }

type Tab = 'changes' | 'script'

const NO_TABLESPACES: Tablespaces = { tableTablespace: '', indexTablespace: '' }

export default function ComparePage() {
  const [settings, setSettings] = useState<SavedSettings>(loadSettings)
  const [passwords, setPasswords] = useState({ source: '', target: '' })
  const [run, setRun] = useState<RunState>({ status: 'idle' })
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => saveSettings(settings), [settings])
  useEffect(() => () => abortRef.current?.abort(), [])

  const changeType = (type: DbType) => {
    const other = type === 'maria' ? DEFAULT_PORT.oracle : DEFAULT_PORT.maria
    const port = (p: number) => (p === other || !p ? DEFAULT_PORT[type] : p)
    setSettings((s) => ({
      ...s,
      type,
      source: { ...s.source, port: port(s.source.port) },
      target: { ...s.target, port: port(s.target.port) },
    }))
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const controller = new AbortController()
    abortRef.current = controller
    setRun({ status: 'loading' })
    try {
      const result = await compare(
        { ...settings.source, type: settings.type, password: passwords.source },
        { ...settings.target, type: settings.type, password: passwords.target },
        settings.dropMode,
        settings.type === 'oracle' ? settings.tablespaces : NO_TABLESPACES,
        controller.signal,
      )
      setRun({ status: 'done', result })
    } catch (err) {
      setRun(isAbortError(err) ? { status: 'idle' } : { status: 'error', message: errorMessage(err) })
    } finally {
      abortRef.current = null
    }
  }

  const loading = run.status === 'loading'

  return (
    <main className={styles.page}>
      <form onSubmit={submit} className={styles.form}>
        <div className={styles.options}>
          <div className={styles.option}>
            <label htmlFor="db-type" className="required">DB 종류</label>
            <select
              id="db-type"
              value={settings.type}
              disabled={loading}
              onChange={(e) => changeType(e.target.value as DbType)}
            >
              <option value="maria">MariaDB</option>
              <option value="oracle">Oracle</option>
            </select>
          </div>
          <div className={styles.option}>
            <label htmlFor="drop-mode">삭제 대상 출력</label>
            <select
              id="drop-mode"
              value={settings.dropMode}
              disabled={loading}
              onChange={(e) => setSettings((s) => ({ ...s, dropMode: e.target.value as DropMode }))}
            >
              <option value="comment">주석으로 출력</option>
              <option value="execute">실행문으로 출력</option>
            </select>
          </div>
        </div>

        <div className={styles.dbs}>
          <DbForm
            idPrefix="source"
            title="기준"
            description="이 상태로 맞춥니다"
            type={settings.type}
            value={settings.source}
            password={passwords.source}
            disabled={loading}
            onChange={(source) => setSettings((s) => ({ ...s, source }))}
            onPasswordChange={(source) => setPasswords((p) => ({ ...p, source }))}
          />
          <DbForm
            idPrefix="target"
            title="대상"
            description="스크립트를 실행할 DB"
            type={settings.type}
            value={settings.target}
            password={passwords.target}
            disabled={loading}
            onChange={(target) => setSettings((s) => ({ ...s, target }))}
            onPasswordChange={(target) => setPasswords((p) => ({ ...p, target }))}
          />
        </div>

        <div className={styles.actions}>
          <button type="submit" className="primary" disabled={loading}>
            {loading ? '비교 중...' : '비교'}
          </button>
          {loading && (
            <button type="button" onClick={() => abortRef.current?.abort()}>
              취소
            </button>
          )}
          <span className="muted">비밀번호는 저장하지 않습니다.</span>
        </div>
      </form>

      <section className={styles.result} aria-live="polite">
        <ResultView
          run={run}
          tablespaces={settings.tablespaces}
          onTablespacesChange={(tablespaces) => setSettings((s) => ({ ...s, tablespaces }))}
          onScriptChange={(script, warnings) =>
            setRun((r) => (r.status === 'done' ? { status: 'done', result: { ...r.result, script, warnings } } : r))
          }
        />
      </section>
    </main>
  )
}

interface ResultViewProps {
  run: RunState
  tablespaces: Tablespaces
  onTablespacesChange: (value: Tablespaces) => void
  onScriptChange: (script: string, warnings: string[]) => void
}

function ResultView({ run, tablespaces, onTablespacesChange, onScriptChange }: ResultViewProps) {
  const [tab, setTab] = useState<Tab>('changes')
  const [notice, setNotice] = useState('')

  useEffect(() => {
    setNotice('')
  }, [run])

  switch (run.status) {
    case 'idle':
      return <p className="muted">접속 정보를 입력하고 비교를 실행하십시오.</p>
    case 'loading':
      return <p className="muted">스키마를 읽고 비교하는 중입니다. 스키마 크기에 따라 시간이 걸릴 수 있습니다.</p>
    case 'error':
      return (
        <p className="error-text" role="alert">
          {run.message}
        </p>
      )
  }

  const { result } = run
  const count = (action: string) => result.changes.filter((c) => c.action === action).length

  const download = () => {
    const url = URL.createObjectURL(new Blob([result.script], { type: 'text/plain;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = result.fileName
    a.click()
    URL.revokeObjectURL(url)
  }

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(result.script)
      setNotice('복사되었습니다')
    } catch {
      setNotice('복사하지 못했습니다. 다운로드를 이용하십시오')
    }
  }

  return (
    <div className={styles.done}>
      <div className={styles.summary}>
        <h2 className={styles.heading}>비교 결과</h2>
        <span className="muted">{result.generatedAt}</span>
        {result.changes.length > 0 && (
          <span>
            생성 {formatNumber(count('create'))} · 변경 {formatNumber(count('alter'))} · 삭제 {formatNumber(count('drop'))}
          </span>
        )}
        <span className={styles.spacer} />
        {notice && <span className="muted">{notice}</span>}
        <button type="button" onClick={copy}>복사</button>
        <button type="button" onClick={download}>다운로드</button>
      </div>

      {result.warnings.length > 0 && (
        <div className={styles.warnings}>
          <strong>주의</strong>
          <ul>
            {result.warnings.map((w, i) => (
              <li key={i}>{w}</li>
            ))}
          </ul>
        </div>
      )}

      {result.dbType === 'oracle' && result.changes.length > 0 && (
        <TablespaceForm
          compareId={result.id}
          value={tablespaces}
          onChange={onTablespacesChange}
          onApplied={(r) => {
            onScriptChange(r.script, r.warnings)
            setTab('script')
          }}
        />
      )}

      {result.changes.length === 0 ? (
        <p>차이가 없습니다.</p>
      ) : (
        <>
          <div className={styles.tabs} role="tablist">
            <button type="button" role="tab" aria-selected={tab === 'changes'} onClick={() => setTab('changes')}>
              변경 목록
            </button>
            <button type="button" role="tab" aria-selected={tab === 'script'} onClick={() => setTab('script')}>
              스크립트
            </button>
          </div>
          {tab === 'changes' ? <ChangeTable changes={result.changes} /> : <ScriptView script={result.script} />}
        </>
      )}
    </div>
  )
}

type ApplyState = { status: 'idle' } | { status: 'applying' } | { status: 'applied' } | { status: 'error'; message: string }

interface TablespaceFormProps {
  compareId: string
  value: Tablespaces
  onChange: (value: Tablespaces) => void
  onApplied: (result: { script: string; warnings: string[] }) => void
}

// oracle: 새로 만드는 테이블/인덱스의 TABLESPACE 를 지정해 스크립트만 다시 만든다 (DB 를 다시 읽지 않음).
function TablespaceForm({ compareId, value, onChange, onApplied }: TablespaceFormProps) {
  const [apply, setApply] = useState<ApplyState>({ status: 'idle' })
  const applying = apply.status === 'applying'

  const set = (key: keyof Tablespaces, v: string) => {
    onChange({ ...value, [key]: v })
    setApply({ status: 'idle' })
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setApply({ status: 'applying' })
    try {
      onApplied(await renderScript(compareId, value))
      setApply({ status: 'applied' })
    } catch (err) {
      setApply({ status: 'error', message: errorMessage(err) })
    }
  }

  return (
    <form onSubmit={submit} className={styles.tablespaces}>
      <fieldset disabled={applying} className={styles.tablespaceFields}>
        <div className={styles.option}>
          <label htmlFor="ts-table">테이블 테이블스페이스</label>
          <input
            id="ts-table"
            value={value.tableTablespace}
            onChange={(e) => set('tableTablespace', e.target.value)}
            placeholder="계정 기본값"
            pattern={TABLESPACE_PATTERN}
            title={TABLESPACE_TITLE}
            autoComplete="off"
          />
        </div>
        <div className={styles.option}>
          <label htmlFor="ts-index">인덱스 테이블스페이스</label>
          <input
            id="ts-index"
            value={value.indexTablespace}
            onChange={(e) => set('indexTablespace', e.target.value)}
            placeholder="계정 기본값"
            pattern={TABLESPACE_PATTERN}
            title={TABLESPACE_TITLE}
            autoComplete="off"
          />
        </div>
        <button type="submit">{applying ? '적용 중...' : '적용'}</button>
      </fieldset>
      <p className={apply.status === 'error' ? 'error-text' : 'muted'} role={apply.status === 'error' ? 'alert' : undefined}>
        {apply.status === 'error'
          ? apply.message
          : apply.status === 'applied'
            ? '스크립트에 적용되었습니다.'
            : '새로 만드는 테이블과 인덱스(PK/UNIQUE 포함)에만 TABLESPACE 절을 붙입니다. 비워 두면 생략합니다.'}
      </p>
    </form>
  )
}

// 백엔드 config.Tablespaces.Validate 와 같은 규칙 (따옴표 없는 Oracle 식별자)
const TABLESPACE_PATTERN = '[A-Za-z][A-Za-z0-9_$#]{0,127}'
const TABLESPACE_TITLE = '영문자로 시작하고 영문자, 숫자, _, $, # 만 사용할 수 있습니다'
