// App.jsx — titik masuk: cek sesi lalu tampilkan AuthScreen atau ChatApp.
import { useEffect, useState } from 'react'
import AuthScreen from './AuthScreen.jsx'
import ChatApp from './ChatApp.jsx'
import { API, req, getToken, setToken } from './api.js'

export default function App() {
  const [user, setUser] = useState(null)
  const [checking, setChecking] = useState(!!getToken())

  useEffect(() => {
    if (!getToken()) {
      setChecking(false)
      return
    }
    req(API.me)
      .then((u) => setUser({ username: u.username, email: u.email }))
      .catch(() => setToken(''))
      .finally(() => setChecking(false))
  }, [])

  if (checking) {
    return <div className="min-h-screen bg-zinc-950 flex items-center justify-center text-zinc-500">Memuat…</div>
  }
  if (!user) {
    return <AuthScreen onLogin={(u) => setUser(u)} />
  }
  return <ChatApp user={user} onLogout={() => setUser(null)} />
}
