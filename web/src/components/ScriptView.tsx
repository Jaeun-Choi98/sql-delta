import styles from './ScriptView.module.css'

interface Props {
  script: string
}

export default function ScriptView({ script }: Props) {
  return (
    <pre className={styles.script} tabIndex={0} aria-label="생성된 스크립트">
      {script}
    </pre>
  )
}
