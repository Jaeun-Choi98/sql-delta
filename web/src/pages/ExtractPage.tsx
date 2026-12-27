import { useEffect, useRef, useState, type FormEvent } from 'react'
import { errorMessage, isAbortError } from '../api/client'
import { extract, transform, type DbType, type ExtractResult } from '../api/sqldelta'
import DbForm from '../components/DbForm'
import ScriptView from '../components/ScriptView'
import TransformOptions, { EMPTY_TRANSFORM, hasTransform, type TransformValues } from '../components/TransformOptions'
import { formatNumber } from '../utils/format'
import { copyText, downloadText, kindLabel } from '../utils/script'
import { emptyDatabase, loadValue, parseDbType, portForType, type SavedDatabase, saveValue } from '../utils/storage'
import styles from './ExtractPage.module.css'

interface Saved {
  type: DbType
  database: SavedDatabase
  options: TransformValues
}

const KEY = 'sqldelta.extract'

function load(): Saved {
  const v = loadValue<Saved>(KEY, { type: 'maria', database: emptyDatabase('maria'), options: EMPTY_TRANSFORM })
  const type = parseDbType(v.type)
  return { type, database: { ...emptyDatabase(type), ...v.database }, options: { ...EMPTY_TRANSFORM, ...v.options } }
}

type RunState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'done'; result: ExtractResult }

export default function ExtractPage() {
  const [saved, setSaved] = useState<Saved>(load)
  const [password, setPassword] = useState('')
  const [run, setRun] = useState<RunState>({ status: 'idle' })
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => saveValue(KEY, saved), [saved])
  useEffect(() => () => abortRef.current?.abort(), [])

  const changeType = (type: DbType) => {
    setSaved((s) => ({
      ...s,
      type,
      database: { ...s.database, port: portForType(type, s.database.port) },
    }))
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const controller = new AbortController()
    abortRef.current = controller
    setRun({ status: 'loading' })
    try {
      const result = await extract({ ...saved.database, type: saved.type, password }, controller.signal)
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
        <div className={styles.option}>
          <label htmlFor="extract-db-type" className="required">DB 종류</label>
          <select id="extract-db-type" value={saved.type} disabled={loading} onChange={(e) => changeType(e.target.value as DbType)}>
            <option value="maria">MariaDB</option>
            <option value="oracle">Oracle</option>
            <option value="postgres">PostgreSQL</option>
            <option value="tibero">Tibero</option>
          </select>
        </div>

        <div className={styles.db}>
          <DbForm
            idPrefix="extract"
            title="추출 대상"
            description="이 스키마의 객체를 DDL 로 만듭니다"
            type={saved.type}
            value={saved.database}
            password={password}
            disabled={loading}
            onChange={(database) => setSaved((s) => ({ ...s, database }))}
            onPasswordChange={setPassword}
          />
        </div>

        <div className={styles.actions}>
          <button type="submit" className="primary" disabled={loading}>
            {loading ? '추출 중...' : '추출'}
          </button>
          {loading && (
            <button type="button" onClick={() => abortRef.current?.abort()}>
              취소
            </button>
          )}
          <span className="muted">스키마와 테이블스페이스를 붙이지 않은 이름으로 추출합니다. 비밀번호는 저장하지 않습니다.</span>
        </div>
      </form>

      <section className={styles.result} aria-live="polite">
        {run.status === 'idle' && <p className="muted">접속 정보를 입력하고 추출을 실행하십시오.</p>}
        {run.status === 'loading' && <p className="muted">스키마를 읽는 중입니다. 스키마 크기에 따라 시간이 걸릴 수 있습니다.</p>}
        {run.status === 'error' && (
          <p className="error-text" role="alert">
            {run.message}
          </p>
        )}
        {run.status === 'done' && (
          <ExtractResultView
            result={run.result}
            options={saved.options}
            onOptionsChange={(options) => setSaved((s) => ({ ...s, options }))}
          />
        )}
      </section>
    </main>
  )
}

type ApplyState =
  | { status: 'idle' }
  | { status: 'applying' }
  | { status: 'applied'; script: string; changed: number; warnings: string[] }
  | { status: 'error'; message: string }

interface ResultProps {
  result: ExtractResult
  options: TransformValues
  onOptionsChange: (value: TransformValues) => void
}

type View = 'script' | 'erd'

function ExtractResultView({ result, options, onOptionsChange }: ResultProps) {
  const [apply, setApply] = useState<ApplyState>({ status: 'idle' })
  const [notice, setNotice] = useState('')
  const [view, setView] = useState<View>('script')
  const [erdIndex, setErdIndex] = useState(0)
  const [erdColumns, setErdColumns] = useState(false) // 새로 추출해도 유지한다

  // 새 추출 결과가 오면 적용 상태를 초기화한다
  useEffect(() => {
    setApply({ status: 'idle' })
    setNotice('')
    setErdIndex(0)
  }, [result])

  const changeView = (v: View) => {
    setView(v)
    setNotice('')
  }

  const script = apply.status === 'applied' ? apply.script : result.script
  const erds = erdColumns ? result.erdColumns : result.erds
  const erd = erds[Math.min(erdIndex, erds.length - 1)]
  const shown = view === 'erd' && erd ? erd.code : script
  const shownFile = view === 'erd' && erd ? erd.fileName : result.fileName
  const warnings = apply.status === 'applied' ? [...result.warnings, ...apply.warnings] : result.warnings
  const type = result.dbType

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (type === 'postgres' || !hasTransform(type, options)) {
      setApply({ status: 'idle' }) // 원래 스크립트로
      return
    }
    setApply({ status: 'applying' })
    try {
      // 항상 원래 추출 결과에서 다시 변환한다
      const r = await transform({ dbType: type, script: result.script, ...options })
      setApply({ status: 'applied', script: r.script, changed: r.changed, warnings: r.warnings })
    } catch (err) {
      setApply({ status: 'error', message: errorMessage(err) })
    }
  }

  const copy = async () => setNotice((await copyText(shown)) ? '복사되었습니다' : '복사하지 못했습니다. 다운로드를 이용하십시오')

  if (result.objects.length === 0) {
    return (
      <div className={styles.done}>
        <h2 className={styles.heading}>추출 결과</h2>
        <p>추출할 객체가 없습니다.</p>
      </div>
    )
  }

  return (
    <div className={styles.done}>
      <div className={styles.summary}>
        <h2 className={styles.heading}>추출 결과</h2>
        <span className="muted">{result.generatedAt}</span>
        <span>{result.objects.map((o) => `${kindLabel(o.kind)} ${formatNumber(o.count)}`).join(' · ')}</span>
        <span className={styles.spacer} />
        {notice && <span className="muted">{notice}</span>}
        <button type="button" onClick={copy}>복사</button>
        <button type="button" onClick={() => downloadText(shownFile, shown)}>다운로드</button>
      </div>

      <div className={styles.views} role="group" aria-label="결과 형식">
        <button type="button" className={view === 'script' ? styles.active : undefined} aria-pressed={view === 'script'} onClick={() => changeView('script')}>
          DDL 스크립트
        </button>
        <button type="button" className={view === 'erd' ? styles.active : undefined} aria-pressed={view === 'erd'} onClick={() => changeView('erd')}>
          ERD (Mermaid)
        </button>
      </div>

      {warnings.length > 0 && (
        <div className={styles.warnings}>
          <strong>주의</strong>
          <ul>
            {warnings.map((w, i) => (
              <li key={i}>{w}</li>
            ))}
          </ul>
        </div>
      )}

      {view === 'script' && type !== 'postgres' && (
        <form onSubmit={submit} className={styles.apply}>
          <div className={styles.applyRow}>
            <TransformOptions
              idPrefix="extract-opt"
              type={type}
              value={options}
              disabled={apply.status === 'applying'}
              onChange={(v) => {
                onOptionsChange(v)
                if (apply.status === 'error') setApply({ status: 'idle' })
              }}
            />
            <button type="submit" disabled={apply.status === 'applying'}>
              {apply.status === 'applying' ? '적용 중...' : '적용'}
            </button>
          </div>
          <p className={apply.status === 'error' ? 'error-text' : 'muted'} role={apply.status === 'error' ? 'alert' : undefined}>
            {apply.status === 'error'
              ? apply.message
              : apply.status === 'applied'
                ? `적용되었습니다. 문장 ${formatNumber(apply.changed)}개를 바꿨습니다.`
                : '입력한 값을 넣어 스크립트를 다시 만듭니다. 모두 비우고 적용하면 원래 추출 결과로 돌아갑니다.'}
          </p>
        </form>
      )}

      {view === 'erd' && (
        <div className={styles.apply}>
          <label className={styles.check}>
            <input
              type="checkbox"
              checked={erdColumns}
              onChange={(e) => {
                setErdColumns(e.target.checked)
                setErdIndex(0)
                setNotice('')
              }}
            />
            컬럼 표시
          </label>
          {erds.length > 1 && (
            <div className={styles.erdPick}>
              <label htmlFor="extract-erd">다이어그램</label>
              <select
                id="extract-erd"
                value={erdIndex}
                onChange={(e) => {
                  setErdIndex(Number(e.target.value))
                  setNotice('')
                }}
              >
                {erds.map((d, i) => (
                  <option key={d.fileName} value={i}>
                    {`${i + 1}/${erds.length} · ${d.title}`}
                  </option>
                ))}
              </select>
            </div>
          )}
          <p className="muted">
            {erdColumns ? '테이블, 컬럼(타입, PK/FK/UK, 설명), 외래키 관계를 넣습니다.' : '테이블과 외래키 관계만 넣습니다.'} 인덱스는 넣지 않습니다.
            Mermaid 를 지원하는 문서 도구(마크다운 편집기, 위키 등)에 붙여 넣으면 그림으로 보입니다.
            {erds.length > 1 &&
              ` Mermaid 글자 수 한도(50,000자)를 넘어 외래키로 이어진 테이블끼리 ${formatNumber(erds.length)}개로 나눴습니다. 복사와 다운로드는 고른 다이어그램만 합니다.`}
          </p>
        </div>
      )}

      <ScriptView script={shown} label={view === 'erd' ? 'ERD (Mermaid)' : undefined} />
    </div>
  )
}
