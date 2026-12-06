// AuthScreen.jsx — halaman login / registrasi.
import { useState } from 'react'
import { API, req, setToken } from './api.js'

export default function AuthScreen({ onLogin }) {
  const [mode, setMode] = useState('login')
  const [form, setForm] = useState({ username: '', email: '', password: '' })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function submit(e) {
    e.preventDefault()
    setErr('')
    setBusy(true)
    try {
      let data
      if (mode === 'login') {
        data = await fetch(API.login, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ login: form.username || form.email, password: form.password }),
        }).then(async (r) => {
          const d = await r.json()
          if (!r.ok) throw new Error(d?.error?.message || 'login gagal')
          return d
        })
      } else {
        data = await req(API.register, {
          method: 'POST',
          headers: { Authorization: '' },
          body: form,
        })
      }
      setToken(data.token)
      onLogin(data.user)
    } catch (e2) {
      setErr(e2.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="min-h-screen bg-zinc-950 flex items-center justify-center p-4">
      <form
        onSubmit={submit}
        className="w-full max-w-sm bg-zinc-900 border border-zinc-800 rounded-2xl p-6 space-y-4"
      >
        <div className="flex items-center gap-2">
          <img src="/chanthecno.svg" alt="" className="w-8 h-8" />
          <h1 className="text-xl font-bold text-white">
            Mino <span className="text-emerald-400">· chanthecno</span>
          </h1>
        </div>
        <p className="text-sm text-zinc-400">
          {mode === 'login' ? 'Masuk ke akun kamu' : 'Buat akun baru (API key dibuat otomatis)'}
        </p>

        {mode === 'register' && (
          <input className="input" placeholder="Email" type="email" value={form.email} onChange={set('email')} required />
        )}
        <input
          className="input"
          placeholder={mode === 'login' ? 'Username atau email' : 'Username'}
          value={mode === 'login' ? form.username || form.email : form.username}
          onChange={mode === 'login' ? set('username') : set('username')}
          required
        />
        <input className="input" placeholder="Password" type="password" value={form.password} onChange={set('password')} required minLength={6} />

        {err && <p className="text-sm text-red-400">{err}</p>}

        <button disabled={busy} className="w-full bg-emerald-500 hover:bg-emerald-400 text-zinc-950 font-semibold rounded-xl py-2.5 disabled:opacity-50">
          {busy ? 'Memproses…' : mode === 'login' ? 'Masuk' : 'Daftar'}
        </button>

        <button type="button" onClick={() => setMode(mode === 'login' ? 'register' : 'login')} className="w-full text-sm text-zinc-400 hover:text-white">
          {mode === 'login' ? 'Belum punya akun? Daftar' : 'Sudah punya akun? Masuk'}
        </button>
      </form>
    </div>
  )
}
