import { isOracleLike, type DbType } from '../api/sqldelta'
import { SCHEMA_PATTERN, SCHEMA_TITLE, TABLESPACE_PATTERN, TABLESPACE_TITLE } from '../utils/script'
import styles from './TransformOptions.module.css'

export interface TransformValues {
  tableTablespace: string
  indexTablespace: string
  schema: string
}

export const EMPTY_TRANSFORM: TransformValues = { tableTablespace: '', indexTablespace: '', schema: '' }

interface Props {
  idPrefix: string
  type: DbType
  value: TransformValues
  disabled?: boolean
  onChange: (value: TransformValues) => void
}

// 테이블/인덱스 테이블스페이스(Oracle)와 스키마 입력란. 제출 버튼은 부모 폼에 둔다.
export default function TransformOptions({ idPrefix, type, value, disabled, onChange }: Props) {
  const set = (key: keyof TransformValues, v: string) => onChange({ ...value, [key]: v })
  const id = (name: string) => `${idPrefix}-${name}`

  return (
    <div className={styles.fields}>
      {isOracleLike(type) && (
        <>
          <div className={styles.field}>
            <label htmlFor={id('table-ts')}>테이블 테이블스페이스</label>
            <input
              id={id('table-ts')}
              value={value.tableTablespace}
              onChange={(e) => set('tableTablespace', e.target.value)}
              placeholder="바꾸지 않음"
              pattern={TABLESPACE_PATTERN}
              title={TABLESPACE_TITLE}
              disabled={disabled}
              autoComplete="off"
            />
          </div>
          <div className={styles.field}>
            <label htmlFor={id('index-ts')}>인덱스 테이블스페이스</label>
            <input
              id={id('index-ts')}
              value={value.indexTablespace}
              onChange={(e) => set('indexTablespace', e.target.value)}
              placeholder="바꾸지 않음"
              pattern={TABLESPACE_PATTERN}
              title={TABLESPACE_TITLE}
              disabled={disabled}
              autoComplete="off"
            />
          </div>
        </>
      )}
      <div className={styles.field}>
        <label htmlFor={id('schema')}>{isOracleLike(type) ? '스키마' : '데이터베이스'}</label>
        <input
          id={id('schema')}
          value={value.schema}
          onChange={(e) => set('schema', e.target.value)}
          placeholder="붙이지 않음"
          pattern={SCHEMA_PATTERN[type]}
          title={SCHEMA_TITLE[type]}
          disabled={disabled}
          autoComplete="off"
        />
      </div>
    </div>
  )
}

// 입력값이 하나라도 있는지 (DB 종류에 맞는 항목만)
export function hasTransform(type: DbType, v: TransformValues): boolean {
  return v.schema.trim() !== '' || (isOracleLike(type) && (v.tableTablespace.trim() !== '' || v.indexTablespace.trim() !== ''))
}
