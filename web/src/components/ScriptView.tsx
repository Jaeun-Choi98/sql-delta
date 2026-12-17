import styles from './ScriptView.module.css'

interface Props {
  script: string
  label?: string
}

export default function ScriptView({ script, label = '생성된 스크립트' }: Props) {
  return (
    <pre className={styles.script} tabIndex={0} aria-label={label}>
      {script}
    </pre>
  )
}
