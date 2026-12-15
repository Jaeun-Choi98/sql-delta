import { useMemo, useState } from 'react'
import type { Change, ChangeAction } from '../api/sqldelta'
import { formatNumber } from '../utils/format'
import styles from './ChangeTable.module.css'

const ACTION_LABEL: Record<ChangeAction, string> = { create: '생성', alter: '변경', drop: '삭제' }
const FILTERS: Array<ChangeAction | 'all'> = ['all', 'create', 'alter', 'drop']

interface Props {
  changes: Change[]
}

export default function ChangeTable({ changes }: Props) {
  const [filter, setFilter] = useState<ChangeAction | 'all'>('all')

  const counts = useMemo(() => {
    const c: Record<ChangeAction | 'all', number> = { all: changes.length, create: 0, alter: 0, drop: 0 }
    for (const ch of changes) {
      c[ch.action]++
    }
    return c
  }, [changes])

  const rows = filter === 'all' ? changes : changes.filter((c) => c.action === filter)

  return (
    <div>
      <div className={styles.filters} role="group" aria-label="동작 필터">
        {FILTERS.map((f) => (
          <button
            key={f}
            type="button"
            aria-pressed={filter === f}
            className={filter === f ? styles.active : undefined}
            onClick={() => setFilter(f)}
          >
            {f === 'all' ? '전체' : ACTION_LABEL[f]} {formatNumber(counts[f])}
          </button>
        ))}
      </div>

      {rows.length === 0 ? (
        <p className="muted">해당하는 항목이 없습니다.</p>
      ) : (
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th className={styles.action}>동작</th>
                <th className={styles.kind}>종류</th>
                <th className={styles.table_}>테이블</th>
                <th className={styles.name}>이름</th>
                <th>내용</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((c, i) => (
                <tr key={`${c.action}-${c.kind}-${c.table ?? ''}-${c.name}-${i}`}>
                  <td className={styles[c.action]}>{ACTION_LABEL[c.action]}</td>
                  <td>{c.kind}</td>
                  <td className={styles.ellipsis} title={c.table}>{c.table ?? ''}</td>
                  <td className={styles.ellipsis} title={c.name}>{c.name}</td>
                  <td className={styles.ellipsis} title={c.detail}>{c.detail ?? ''}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
