import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { errorMessage } from '../api/client'
import { addUser, deleteUser, listUsers, resetPassword, type ManagedUser } from '../api/sqldelta'
import Dialog from '../components/Dialog'
import styles from './UsersPage.module.css'

// 서버 규칙과 같게 맞춘다 (8자 이상, 72바이트 이하)
function passwordProblem(password: string, confirm: string): string {
  if ([...password].length < 8) {
    return '비밀번호는 8자 이상이어야 합니다'
  }
  if (new TextEncoder().encode(password).length > 72) {
    return '비밀번호는 72바이트 이하여야 합니다 (한글은 한 글자가 3바이트)'
  }
  if (password !== confirm) {
    return '비밀번호가 일치하지 않습니다'
  }
  return ''
}

type ListState = { status: 'loading' } | { status: 'error'; message: string } | { status: 'done'; users: ManagedUser[] }

export default function UsersPage() {
  const [list, setList] = useState<ListState>({ status: 'loading' })
  const [notice, setNotice] = useState('')
  const [deleting, setDeleting] = useState<ManagedUser | null>(null)
  const [resetting, setResetting] = useState<ManagedUser | null>(null)

  const load = useCallback(async () => {
    setList({ status: 'loading' })
    try {
      setList({ status: 'done', users: await listUsers() })
    } catch (e) {
      setList({ status: 'error', message: errorMessage(e) })
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const done = (message: string) => {
    setNotice(message)
    void load()
  }

  return (
    <main className={styles.page}>
      <section className={styles.section}>
        <h1 className={styles.heading}>사용자 추가</h1>
        <AddUserForm onAdded={(name) => done(`${name} 사용자가 추가되었습니다`)} onStart={() => setNotice('')} />
      </section>

      <section className={styles.section}>
        <div className={styles.listHeader}>
          <h2 className={styles.heading}>사용자 목록</h2>
          <button type="button" onClick={load} disabled={list.status === 'loading'}>새로고침</button>
        </div>
        {notice && <p className="muted" role="status">{notice}</p>}
        <UserList
          state={list}
          onRetry={load}
          onDelete={(u) => {
            setNotice('')
            setDeleting(u)
          }}
          onReset={(u) => {
            setNotice('')
            setResetting(u)
          }}
        />
        <p className="muted">관리자 계정은 목록에 없으며 화면에서 바꿀 수 없습니다. 아이디는 해시로만 저장되어 표시할 수 없습니다.</p>
      </section>

      {deleting && (
        <DeleteDialog
          user={deleting}
          onClose={() => setDeleting(null)}
          onDone={() => {
            setDeleting(null)
            done(`${deleting.name} 사용자가 삭제되었습니다`)
          }}
        />
      )}
      {resetting && (
        <ResetDialog
          user={resetting}
          onClose={() => setResetting(null)}
          onDone={() => {
            setResetting(null)
            done(`${resetting.name} 사용자의 비밀번호가 재설정되었습니다`)
          }}
        />
      )}
    </main>
  )
}

function UserList({
  state,
  onRetry,
  onDelete,
  onReset,
}: {
  state: ListState
  onRetry: () => void
  onDelete: (u: ManagedUser) => void
  onReset: (u: ManagedUser) => void
}) {
  if (state.status === 'loading') {
    return <p className="muted">불러오는 중...</p>
  }
  if (state.status === 'error') {
    return (
      <div className={styles.row}>
        <p className="error-text" role="alert">{state.message}</p>
        <button type="button" onClick={onRetry}>다시 시도</button>
      </div>
    )
  }
  if (state.users.length === 0) {
    return <p className="muted">등록된 사용자가 없습니다</p>
  }
  return (
    <table className={styles.table}>
      <thead>
        <tr>
          <th>이름</th>
          <th className={styles.actions} aria-label="동작" />
        </tr>
      </thead>
      <tbody>
        {state.users.map((u) => (
          <tr key={u.idHash}>
            <td className={styles.ellipsis} title={u.name}>{u.name}</td>
            <td className={styles.actions}>
              <button type="button" onClick={() => onReset(u)}>비밀번호 재설정</button>
              <button type="button" onClick={() => onDelete(u)}>삭제</button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function AddUserForm({ onAdded, onStart }: { onAdded: (name: string) => void; onStart: () => void }) {
  const [name, setName] = useState('')
  const [id, setId] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    onStart()
    const problem = passwordProblem(password, confirm)
    if (problem) {
      setError(problem)
      return
    }
    setSubmitting(true)
    setError('')
    try {
      await addUser(name.trim(), id, password)
      setName('')
      setId('')
      setPassword('')
      setConfirm('')
      onAdded(name.trim())
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className={styles.form} onSubmit={submit}>
      <div className={styles.fields}>
        <div className={styles.field}>
          <label htmlFor="user-name" className="required">이름</label>
          <input id="user-name" value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} autoComplete="off" />
        </div>
        <div className={styles.field}>
          <label htmlFor="user-id" className="required">아이디</label>
          <input id="user-id" value={id} onChange={(e) => setId(e.target.value)} required maxLength={100} autoComplete="off" />
        </div>
        <div className={styles.field}>
          <label htmlFor="user-password" className="required">비밀번호</label>
          <input id="user-password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="new-password" />
        </div>
        <div className={styles.field}>
          <label htmlFor="user-password2" className="required">비밀번호 확인</label>
          <input id="user-password2" type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required autoComplete="new-password" />
        </div>
      </div>
      <p className="muted">아이디는 대소문자를 구분하지 않습니다. 비밀번호는 8자 이상입니다.</p>
      {error && <p className="error-text" role="alert">{error}</p>}
      <div>
        <button type="submit" className="primary" disabled={submitting || !name.trim() || !id.trim() || !password || !confirm}>
          {submitting ? '추가 중...' : '추가'}
        </button>
      </div>
    </form>
  )
}

function DeleteDialog({ user, onClose, onDone }: { user: ManagedUser; onClose: () => void; onDone: () => void }) {
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  const submit = async () => {
    setSubmitting(true)
    setError('')
    try {
      await deleteUser(user.idHash)
      onDone()
    } catch (err) {
      setError(errorMessage(err))
      setSubmitting(false)
    }
  }

  return (
    <Dialog title="사용자 삭제" onClose={onClose}>
      <div className={styles.dialogBody}>
        <p className={styles.ellipsis} title={user.name}>
          <strong>{user.name}</strong> 사용자를 삭제합니다.
        </p>
        <p className="muted">삭제하면 되돌릴 수 없고, 이 사용자는 즉시 로그아웃됩니다.</p>
        {error && <p className="error-text" role="alert">{error}</p>}
        <div className={styles.dialogActions}>
          <button type="button" onClick={onClose}>취소</button>
          <button type="button" className="primary" onClick={submit} disabled={submitting}>
            {submitting ? '삭제 중...' : '삭제'}
          </button>
        </div>
      </div>
    </Dialog>
  )
}

function ResetDialog({ user, onClose, onDone }: { user: ManagedUser; onClose: () => void; onDone: () => void }) {
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const problem = passwordProblem(password, confirm)
    if (problem) {
      setError(problem)
      return
    }
    setSubmitting(true)
    setError('')
    try {
      await resetPassword(user.idHash, password)
      onDone()
    } catch (err) {
      setError(errorMessage(err))
      setSubmitting(false)
    }
  }

  return (
    <Dialog title="비밀번호 재설정" onClose={onClose}>
      <form className={styles.dialogBody} onSubmit={submit}>
        <p className={styles.ellipsis} title={user.name}>
          <strong>{user.name}</strong> 사용자의 새 비밀번호를 입력하십시오.
        </p>
        <div className={styles.field}>
          <label htmlFor="reset-password" className="required">새 비밀번호</label>
          <input id="reset-password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoFocus autoComplete="new-password" />
        </div>
        <div className={styles.field}>
          <label htmlFor="reset-password2" className="required">새 비밀번호 확인</label>
          <input id="reset-password2" type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required autoComplete="new-password" />
        </div>
        <p className="muted">저장하면 이 사용자는 즉시 로그아웃됩니다.</p>
        {error && <p className="error-text" role="alert">{error}</p>}
        <div className={styles.dialogActions}>
          <button type="button" onClick={onClose}>취소</button>
          <button type="submit" className="primary" disabled={submitting || !password || !confirm}>
            {submitting ? '저장 중...' : '저장'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
