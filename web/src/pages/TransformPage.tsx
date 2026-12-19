import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { errorMessage } from '../api/client'
import { isOracleLike, transform, type TransformDbType, type TransformResult } from '../api/sqldelta'
import ScriptView from '../components/ScriptView'
import TransformOptions, { EMPTY_TRANSFORM, hasTransform, type TransformValues } from '../components/TransformOptions'
import { formatNumber } from '../utils/format'
import { copyText, downloadText } from '../utils/script'
import { loadValue, saveValue } from '../utils/storage'
import styles from './TransformPage.module.css'

interface Saved {
  type: TransformDbType
  options: TransformValues
}

const KEY = 'sqldelta.transform'
const MAX_BYTES = 32 * 1024 * 1024 // 서버 제한과 같음

function load(): Saved {
  const v = loadValue<Saved>(KEY, { type: 'oracle', options: EMPTY_TRANSFORM })
  return { type: v.type === 'maria' || v.type === 'tibero' ? v.type : 'oracle', options: { ...EMPTY_TRANSFORM, ...v.options } }
}

type RunState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'done'; result: TransformResult; fileName: string }

export default function TransformPage() {
  const [saved, setSaved] = useState<Saved>(load)
  const [script, setScript] = useState('')
  const [fileName, setFileName] = useState('') // 불러온 파일 이름
  const [inputError, setInputError] = useState('')
  const [run, setRun] = useState<RunState>({ status: 'idle' })
  const [notice, setNotice] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)

  useEffect(() => saveValue(KEY, saved), [saved])

  const loading = run.status === 'loading'

  const openFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = '' // 같은 파일을 다시 고를 수 있게
    if (!file) return
    if (file.size > MAX_BYTES) {
      setInputError('파일이 너무 큽니다 (최대 32MB)')
      return
    }
    try {
      setScript(await file.text())
      setFileName(file.name)
      setInputError('')
    } catch {
      setInputError('파일을 읽지 못했습니다')
    }
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (script.trim() === '') {
      setInputError('스크립트를 입력하거나 파일을 여십시오')
      return
    }
    if (!hasTransform(saved.type, saved.options)) {
      setInputError(isOracleLike(saved.type) ? '테이블스페이스나 스키마 중 하나 이상 입력하십시오' : '데이터베이스를 입력하십시오')
      return
    }
    setInputError('')
    setNotice('')
    setRun({ status: 'loading' })
    try {
      const result = await transform({ dbType: saved.type, script, ...saved.options })
      setRun({ status: 'done', result, fileName: outputName(fileName) })
    } catch (err) {
      setRun({ status: 'error', message: errorMessage(err) })
    }
  }

  return (
    <main className={styles.page}>
      <form onSubmit={submit} className={styles.form}>
        <div className={styles.row}>
          <div className={styles.option}>
            <label htmlFor="transform-db-type" className="required">DB 종류</label>
            <select
              id="transform-db-type"
              value={saved.type}
              disabled={loading}
              onChange={(e) => setSaved((s) => ({ ...s, type: e.target.value as TransformDbType }))}
            >
              <option value="oracle">Oracle</option>
              <option value="tibero">Tibero</option>
              <option value="maria">MariaDB</option>
            </select>
          </div>
          <TransformOptions
            idPrefix="transform"
            type={saved.type}
            value={saved.options}
            disabled={loading}
            onChange={(options) => setSaved((s) => ({ ...s, options }))}
          />
        </div>

        <div className={styles.field}>
          <div className={styles.labelRow}>
            <label htmlFor="transform-script" className="required">스크립트</label>
            {fileName && (
              <span className={`muted ${styles.fileName}`} title={fileName}>
                {fileName}
              </span>
            )}
            <span className={styles.spacer} />
            <button type="button" onClick={() => fileRef.current?.click()} disabled={loading}>
              파일 열기
            </button>
            <input ref={fileRef} type="file" accept=".sql,.txt,text/plain" hidden onChange={openFile} />
          </div>
          <textarea
            id="transform-script"
            className={styles.textarea}
            value={script}
            onChange={(e) => {
              setScript(e.target.value)
              if (inputError) setInputError('')
            }}
            disabled={loading}
            spellCheck={false}
            placeholder="DDL 스크립트를 붙여 넣거나 파일을 여십시오"
          />
        </div>

        <div className={styles.actions}>
          <button type="submit" className="primary" disabled={loading}>
            {loading ? '변환 중...' : '변환'}
          </button>
          {inputError ? (
            <span className="error-text" role="alert">{inputError}</span>
          ) : (
            <span className="muted">
              CREATE/ALTER/DROP 등의 대상 이름에만 스키마를 붙입니다. 뷰 쿼리와 프로시저 본문은 바꾸지 않습니다.
            </span>
          )}
        </div>
      </form>

      <section className={styles.result} aria-live="polite">
        {run.status === 'idle' && <p className="muted">스크립트와 바꿀 값을 입력하고 변환을 실행하십시오.</p>}
        {run.status === 'loading' && <p className="muted">변환하는 중입니다.</p>}
        {run.status === 'error' && (
          <p className="error-text" role="alert">
            {run.message}
          </p>
        )}
        {run.status === 'done' && (
          <div className={styles.done}>
            <div className={styles.summary}>
              <h2 className={styles.heading}>변환 결과</h2>
              <span>
                문장 {formatNumber(run.result.statements)}개 중 {formatNumber(run.result.changed)}개를 바꿨습니다
              </span>
              <span className={styles.spacer} />
              {notice && <span className="muted">{notice}</span>}
              <button
                type="button"
                onClick={async () =>
                  setNotice((await copyText(run.result.script)) ? '복사되었습니다' : '복사하지 못했습니다. 다운로드를 이용하십시오')
                }
              >
                복사
              </button>
              <button type="button" onClick={() => downloadText(run.fileName, run.result.script)}>다운로드</button>
            </div>
            {run.result.warnings.length > 0 && (
              <div className={styles.warnings}>
                <strong>주의</strong>
                <ul>
                  {run.result.warnings.map((w, i) => (
                    <li key={i}>{w}</li>
                  ))}
                </ul>
              </div>
            )}
            {run.result.changed === 0 && <p>바꿀 문장이 없습니다. 지원하는 DDL 이 있는지 확인하십시오.</p>}
            <ScriptView script={run.result.script} />
          </div>
        )}
      </section>
    </main>
  )
}

function outputName(input: string): string {
  if (input) {
    return input.replace(/\.[^.]*$/, '') + '.transformed.sql'
  }
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `transformed_${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}_${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}.sql`
}
