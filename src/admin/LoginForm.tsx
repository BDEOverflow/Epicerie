import { useState, type FormEvent } from 'react'
import { Button } from '../Button'

export function LoginForm({ onSubmit }: { onSubmit: (token: string) => void }) {
  const [token, setToken] = useState('')

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    onSubmit(token.trim())
  }

  return (
    <form className="admin-login type-small" onSubmit={submit}>
      <label>
        Token d’administration
        <input
          autoComplete="current-password"
          onChange={(event) => setToken(event.target.value)}
          required
          type="password"
          value={token}
        />
      </label>
      <Button type="submit">Entrer</Button>
    </form>
  )
}
