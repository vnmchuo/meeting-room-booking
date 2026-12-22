import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Icon } from './Art'
import { message } from './api'

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty" role="status">{children}</div>
}

export function ErrorBox({ error, retry }: { error: string; retry?: () => void }) {
  return error && <div role="alert">{error}
    {retry && <button className="link" onClick={retry}>Retry</button>}
  </div>
}

export function Modal({ title, close, children }: {
  title: string; close: () => void; children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return <dialog ref={ref} aria-labelledby="dialog-title" onCancel={e => { e.preventDefault(); close() }}>
    <div className="between">
      <h2 id="dialog-title">{title}</h2>
      <button className="icon" aria-label="Close" onClick={close}><Icon name="close"/></button>
    </div>
    {children}
  </dialog>
}

export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function run(task: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    setError('')
    try { await task() }
    catch (e) { setError(message(e)) }
    finally { setBusy(false) }
  }
  return { busy, error, run }
}

export function Confirm({ title, detail, label, action, close, danger = false }: {
  title: string; detail: string; label: string; action: () => Promise<void>
  close: () => void; danger?: boolean
}) {
  const { busy, error, run } = useAction()
  return <Modal title={title} close={() => !busy && close()}>
    <p>{detail}</p>
    <ErrorBox error={error}/>
    <div className="actions">
      <button disabled={busy} onClick={close}>Go back</button>
      <button className={danger ? 'danger' : 'primary'} disabled={busy}
        onClick={() => run(action)}>{busy ? 'Saving…' : label}</button>
    </div>
  </Modal>
}
