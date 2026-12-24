import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { MIN_PASSWORD_LENGTH } from '../api/auth'
import { useAuth } from '../auth/context'
import { AuthLayout } from '../components/AuthLayout'
import { errorMessage } from '../components/errors'

// Count characters the way the server does (utf8.RuneCountInString), not UTF-16 units.
const charCount = (s: string) => [...s].length

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const length = charCount(password)
  const tooShort = length < MIN_PASSWORD_LENGTH

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (!username.trim()) return setError('Choose a username.')
    if (tooShort) return setError(`Password must be at least ${MIN_PASSWORD_LENGTH} characters.`)
    if (password !== confirm) return setError('Passwords do not match.')

    setBusy(true)
    try {
      await register(username.trim(), password)
      navigate('/', { replace: true })
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <AuthLayout title="Create an account">
      <form onSubmit={onSubmit} className="form" noValidate>
        <label>
          Username
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            autoCapitalize="none"
          />
        </label>
        <label>
          Password
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            aria-describedby="password-hint"
          />
        </label>
        <p id="password-hint" className={`hint ${password && tooShort ? 'hint-warn' : ''}`}>
          At least {MIN_PASSWORD_LENGTH} characters ({length}/{MIN_PASSWORD_LENGTH}). A passphrase of a few
          words works well.
        </p>
        <label>
          Confirm password
          <input
            type="password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="new-password"
          />
        </label>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <button type="submit" disabled={busy}>
          {busy ? 'Creating account…' : 'Create account'}
        </button>
      </form>
      <p className="form-footer">
        Already have an account? <Link to="/login">Log in</Link>
      </p>
    </AuthLayout>
  )
}
