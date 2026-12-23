import { useEffect, useRef, type ReactNode } from 'react'
import styles from './Dialog.module.css'

interface Props {
  title: string
  onClose: () => void
  children: ReactNode
}

// 브라우저 기본 <dialog> 모달. Esc 로 닫히고 포커스가 대화상자 안에 머문다.
export default function Dialog({ title, onClose, children }: Props) {
  const ref = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const el = ref.current
    if (el && !el.open) {
      el.showModal()
    }
    // 닫을 때는 부모가 이 컴포넌트를 없앤다 (DOM 에서 빠지면 모달도 끝난다)
  }, [])

  return (
    <dialog ref={ref} className={styles.dialog} aria-labelledby="dialog-title" onClose={onClose}>
      <h2 id="dialog-title" className={styles.title}>{title}</h2>
      {children}
    </dialog>
  )
}
