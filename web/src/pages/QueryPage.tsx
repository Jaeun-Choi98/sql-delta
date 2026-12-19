import { useEffect, useState } from 'react'
import { errorMessage, isAbortError } from '../api/client'
import { isOracleLike, queries, type CatalogQuery, type DbType } from '../api/sqldelta'
import ScriptView from '../components/ScriptView'
import { copyText, SCHEMA_PATTERN, SCHEMA_TITLE } from '../utils/script'
import { loadValue, parseDbType, saveValue } from '../utils/storage'
import styles from './QueryPage.module.css'

interface Saved {
  type: DbType
  schema: string
}

const KEY = 'sqldelta.queries'

function load(): Saved {
  const v = loadValue<Saved>(KEY, { type: 'maria', schema: '' })
  return { type: parseDbType(v.type), schema: typeof v.schema === 'string' ? v.schema : '' }
}

const BIND: Record<DbType, string> = { maria: '?', oracle: ':1', postgres: '$1', tibero: '?' }

type LoadState =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'done'; items: CatalogQuery[] }

// 바인드 자리에 스키마 이름을 문자열로 넣는다. (maria ?, oracle :1 :2, postgres $1, tibero ? / oracle, tibero 는 대문자)
function bind(sql: string, type: DbType, schema: string): string {
  if (type === 'maria') {
    return sql.replace(/\?/g, () => `'${schema}'`)
  }
  if (type === 'postgres') {
    return sql.replace(/\$\d+\b/g, () => `'${schema}'`)
  }
  return sql.replace(/:\d+\b|\?/g, () => `'${schema.toUpperCase()}'`)
}

export default function QueryPage() {
  const [saved, setSaved] = useState<Saved>(load)
  const [state, setState] = useState<LoadState>({ status: 'loading' })
  const [reload, setReload] = useState(0)
  const [notice, setNotice] = useState<{ file: string; text: string } | null>(null)

  useEffect(() => saveValue(KEY, saved), [saved])

  useEffect(() => {
    const ctrl = new AbortController()
    setState({ status: 'loading' })
    setNotice(null)
    queries(saved.type, ctrl.signal)
      .then((items) => setState({ status: 'done', items }))
      .catch((e: unknown) => {
        if (!isAbortError(e)) setState({ status: 'error', message: errorMessage(e) })
      })
    return () => ctrl.abort()
  }, [saved.type, reload])

  const schema = saved.schema.trim()
  const schemaValid = schema === '' || new RegExp(`^(?:${SCHEMA_PATTERN[saved.type]})$`).test(schema)
  const sqlOf = (q: CatalogQuery) => (schema !== '' && schemaValid ? bind(q.sql, saved.type, schema) : q.sql)

  const copy = async (q: CatalogQuery) => {
    const ok = await copyText(sqlOf(q))
    setNotice({ file: q.file, text: ok ? '복사되었습니다' : '복사하지 못했습니다. 직접 선택해서 복사하십시오' })
  }

  return (
    <main className={styles.page}>
      <div className={styles.intro}>
        <h1 className={styles.title}>카탈로그 조회 쿼리</h1>
        <p className="muted">
          비교와 추출이 스키마 정보를 읽을 때 쓰는 쿼리입니다. 스키마 이름을 입력하면 바인드 자리를 그 값으로 바꿔 보여 줍니다.
          {isOracleLike(saved.type) && ' ALL_* 뷰는 접속한 계정이 접근할 수 있는 객체만 보여 주므로 도구와 같은 계정으로 실행하십시오.'}
          {saved.type === 'postgres' && ' 먼저 SET search_path TO 스키마; 를 실행해야 정의에서 자기 스키마 이름이 도구와 같이 생략됩니다.'}
        </p>
      </div>

      <div className={styles.row}>
        <div className={styles.option}>
          <label htmlFor="queries-db-type">DB 종류</label>
          <select
            id="queries-db-type"
            value={saved.type}
            onChange={(e) => setSaved((s) => ({ ...s, type: e.target.value as DbType }))}
          >
            <option value="maria">MariaDB</option>
            <option value="oracle">Oracle</option>
            <option value="postgres">PostgreSQL</option>
            <option value="tibero">Tibero</option>
          </select>
        </div>
        <div className={styles.option}>
          <label htmlFor="queries-schema">{saved.type === 'maria' ? '데이터베이스' : '스키마'}</label>
          <input
            id="queries-schema"
            value={saved.schema}
            pattern={SCHEMA_PATTERN[saved.type]}
            title={SCHEMA_TITLE[saved.type]}
            placeholder={`${BIND[saved.type]} 그대로 둠`}
            spellCheck={false}
            autoComplete="off"
            onChange={(e) => setSaved((s) => ({ ...s, schema: e.target.value }))}
          />
        </div>
        {!schemaValid && (
          <span className="error-text" role="alert">
            {SCHEMA_TITLE[saved.type]}
          </span>
        )}
      </div>

      <section aria-live="polite">
        {state.status === 'loading' && <p className="muted">불러오는 중입니다.</p>}
        {state.status === 'error' && (
          <div className={styles.row}>
            <p className="error-text" role="alert">
              쿼리 목록을 불러오지 못했습니다: {state.message}
            </p>
            <button type="button" onClick={() => setReload((n) => n + 1)}>다시 시도</button>
          </div>
        )}
        {state.status === 'done' && state.items.length === 0 && <p className="muted">쿼리가 없습니다.</p>}
        {state.status === 'done' && state.items.length > 0 && (
          <div className={styles.list}>
            <nav aria-label="쿼리 목록" className={styles.toc}>
              <ol>
                {state.items.map((q) => (
                  <li key={q.file}>
                    <button
                      type="button"
                      className={styles.tocLink}
                      onClick={() => document.getElementById(`query-${q.file}`)?.scrollIntoView()}
                    >
                      {q.title}
                    </button>
                  </li>
                ))}
              </ol>
            </nav>
            {state.items.map((q, i) => (
              <article key={q.file} id={`query-${q.file}`} className={styles.item}>
                <div className={styles.itemHead}>
                  <h2 className={styles.itemTitle}>
                    {i + 1}. {q.title}
                  </h2>
                  <span className={`muted ${styles.file}`}>{q.file}</span>
                  <span className={styles.spacer} />
                  {notice?.file === q.file && <span className="muted">{notice.text}</span>}
                  <button type="button" onClick={() => copy(q)}>복사</button>
                </div>
                {q.params && <p className={`muted ${styles.params}`}>{q.params}</p>}
                <ScriptView script={sqlOf(q)} label={`${q.title} 쿼리`} />
              </article>
            ))}
          </div>
        )}
      </section>
    </main>
  )
}
