// ChatApp.jsx — UI utama: sidebar percakapan + area chat dengan upload gambar/dokumen.
import { useEffect, useRef, useState } from 'react'
import ReactMarkdown from 'react-markdown'
import { API, req, setToken, chatComplete, uploadFile } from './api.js'

export default function ChatApp({ user, onLogout }) {
  const [convs, setConvs] = useState([])
  const [activeId, setActiveId] = useState(null)
  const [messages, setMessages] = useState([])
  const [input, setInput] = useState('')
  const [pending, setPending] = useState([]) // file terupload menunggu dikirim
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [showKeys, setShowKeys] = useState(false)
  const fileRef = useRef()
  const endRef = useRef()

  useEffect(() => {
    loadConvs()
  }, [])

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages, busy])

  async function loadConvs() {
    try {
      const list = await req(API.conversations)
      setConvs(list)
      if (list.length && !activeId) openConv(list[0].id)
    } catch (e) {
      if (String(e.message).includes('login')) onLogout()
    }
  }

  async function newConv() {
    const c = await req(API.conversations, { method: 'POST', body: { title: 'Percakapan baru' } })
    setConvs((p) => [c, ...p])
    openConv(c.id)
  }

  async function openConv(id) {
    setActiveId(id)
    const msgs = await req(API.messages(id))
    setMessages(msgs.map((m) => ({ role: m.role, content: m.content, attachments: m.attachments })))
  }

  async function delConv(id) {
    await req(API.deleteConversation(id), { method: 'DELETE' })
    setConvs((p) => p.filter((c) => c.id !== id))
    if (id === activeId) {
      setActiveId(null)
      setMessages([])
    }
  }

  async function onPickFiles(e) {
    const files = [...e.target.files]
    e.target.value = ''
    for (const f of files) {
      try {
        const info = await uploadFile(f)
        setPending((p) => [...p, info])
      } catch (er) {
        setErr(`Gagal upload ${f.name}: ${er.message}`)
      }
    }
  }

  async function send() {
    if ((!input.trim() && pending.length === 0) || busy) return
    setErr('')
    let convId = activeId
    if (!convId) {
      const c = await req(API.conversations, { method: 'POST', body: {} })
      convId = c.id
      setActiveId(convId)
      setConvs((p) => [c, ...p])
    }

    const atts = pending
    const text = input.trim()
    setInput('')
    setPending([])
    setMessages((m) => [...m, { role: 'user', content: text, attachments: atts }])

    // simpan pesan user ke server
    await req(API.messages(convId), {
      method: 'POST',
      body: { role: 'user', content: text, attachments: atts.map(({ data_b64, ...rest }) => rest) },
    }).catch(() => {})

    // bangun riwayat untuk model (multimodal)
    const history = []
    for (const m of [...messages, { role: 'user', content: text, attachments: atts }]) {
      if (m.role === 'system') continue
      const parts = []
      for (const a of m.attachments || []) {
        if (a.is_image) parts.push({ type: 'image_url', image_url: { url: `data:${a.mime};base64,${a.data_b64 ?? a.DataB64}` } })
        else if (a.text_extracted) parts.push({ type: 'file', filename: a.name, text: a.text_extracted })
      }
      if (m.content) parts.push({ type: 'text', text: m.content })
      history.push({ role: m.role, content: parts.length ? parts : m.content })
    }

    setBusy(true)
    try {
      const res = await chatComplete(history)
      const answer = res?.choices?.[0]?.message?.content || '(kosong)'
      setMessages((m) => [...m, { role: 'assistant', content: answer }])
      await req(API.messages(convId), { method: 'POST', body: { role: 'assistant', content: answer } }).catch(() => {})
      loadConvs() // refresh judul otomatis
    } catch (e2) {
      setErr(e2.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="h-screen flex bg-zinc-950 text-zinc-100">
      {/* Sidebar */}
      <aside className="w-64 shrink-0 border-r border-zinc-800 flex flex-col">
        <div className="p-4 flex items-center gap-2 border-b border-zinc-800">
          <img src="/chanthecno.svg" alt="" className="w-7 h-7" />
          <span className="font-bold">Mino<span className="text-emerald-400">·cc</span></span>
        </div>
        <button onClick={newConv} className="m-3 rounded-xl border border-zinc-700 hover:border-emerald-400 py-2 text-sm">
          + Percakapan baru
        </button>
        <div className="flex-1 overflow-y-auto px-2 space-y-1">
          {convs.map((c) => (
            <div
              key={c.id}
              onClick={() => openConv(c.id)}
              className={`group flex items-center justify-between px-3 py-2 rounded-lg cursor-pointer text-sm ${
                c.id === activeId ? 'bg-zinc-800' : 'hover:bg-zinc-900'
              }`}
            >
              <span className="truncate">{c.title}</span>
              <button
                onClick={(e) => { e.stopPropagation(); delConv(c.id) }}
                className="opacity-0 group-hover:opacity-100 text-zinc-500 hover:text-red-400 ml-2"
              >✕</button>
            </div>
          ))}
        </div>
        <div className="p-3 border-t border-zinc-800 text-sm space-y-2">
          <div className="text-zinc-400 truncate">👤 {user?.username}</div>
          <button onClick={() => setShowKeys(true)} className="text-emerald-400 hover:underline w-full text-left">API Keys</button>
          <button onClick={() => { setToken(''); onLogout() }} className="text-zinc-500 hover:text-white w-full text-left">Keluar</button>
        </div>
      </aside>

      {/* Chat area */}
      <main className="flex-1 flex flex-col min-w-0">
        <header className="px-6 py-3 border-b border-zinc-800 text-sm text-zinc-400">
          Endpoint: <code className="text-emerald-400">/chanthecno/v1/chat/completions</code> · model GGUF lokal
        </header>

        <div className="flex-1 overflow-y-auto px-6 py-4 space-y-4">
          {messages.length === 0 && (
            <div className="h-full flex items-center justify-center text-zinc-600 text-sm">
              Mulai chat dengan Mino — bisa kirim teks, gambar, dan dokumen.
            </div>
          )}
          {messages.map((m, i) => (
            <div key={i} className={`flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
              <div className={`max-w-[75%] rounded-2xl px-4 py-3 text-sm leading-relaxed ${
                m.role === 'user' ? 'bg-emerald-600/20 border border-emerald-800' : 'bg-zinc-900 border border-zinc-800'
              }`}>
                {(m.attachments || []).map((a, j) =>
                  a.is_image ? (
                    <img key={j} src={a.url || `data:${a.mime};base64,${a.data_b64}`} alt={a.name} className="rounded-lg max-h-56 mb-2" />
                  ) : (
                    <div key={j} className="text-xs bg-zinc-800 rounded px-2 py-1 mb-2 inline-block mr-2">📄 {a.name}</div>
                  )
                )}
                {m.content && (m.role === 'assistant'
                  ? <div className="prose prose-invert prose-sm max-w-none"><ReactMarkdown>{m.content}</ReactMarkdown></div>
                  : <p className="whitespace-pre-wrap">{m.content}</p>)}
              </div>
            </div>
          ))}
          {busy && <div className="text-zinc-500 text-sm animate-pulse">Mino sedang berpikir…</div>}
          {err && <div className="text-red-400 text-sm">{err}</div>}
          <div ref={endRef} />
        </div>

        {/* Composer */}
        <div className="p-4 border-t border-zinc-800">
          {pending.length > 0 && (
            <div className="flex gap-2 mb-2 flex-wrap">
              {pending.map((a, i) => (
                <span key={i} className="text-xs bg-zinc-800 border border-zinc-700 rounded-full px-3 py-1">
                  {a.is_image ? '🖼️' : '📄'} {a.name}
                  <button onClick={() => setPending((p) => p.filter((_, j) => j !== i))} className="ml-2 text-zinc-400 hover:text-red-400">✕</button>
                </span>
              ))}
            </div>
          )}
          <div className="flex items-end gap-2">
            <input ref={fileRef} type="file" multiple hidden onChange={onPickFiles}
              accept="image/*,.txt,.md,.csv,.json,.log,.pdf,.docx" />
            <button onClick={() => fileRef.current?.click()} title="Upload gambar/dokumen"
              className="h-11 w-11 shrink-0 rounded-xl border border-zinc-700 hover:border-emerald-400 text-lg">＋</button>
            <textarea
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send() } }}
              placeholder="Tulis pesan… (Enter kirim, Shift+Enter baris baru)"
              rows={1}
              className="flex-1 resize-none bg-zinc-900 border border-zinc-700 focus:border-emerald-500 outline-none rounded-xl px-4 py-2.5 text-sm"
            />
            <button onClick={send} disabled={busy}
              className="h-11 px-5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-zinc-950 font-semibold text-sm">
              Kirim
            </button>
          </div>
        </div>
      </main>

      {showKeys && <KeysModal onClose={() => setShowKeys(false)} />}
    </div>
  )
}

function KeysModal({ onClose }) {
  const [me, setMe] = useState(null)
  const [name, setName] = useState('')
  const [created, setCreated] = useState('')

  useEffect(() => { req(API.me).then(setMe).catch(() => {}) }, [])

  async function create() {
    const d = await req(API.keys, { method: 'POST', body: { name } })
    setCreated(d.key)
    setName('')
    setMe(await req(API.me))
  }

  async function revoke(id) {
    await req(`${API.keys}/${id}`, { method: 'DELETE' })
    setMe(await req(API.me))
  }

  return (
    <div className="fixed inset-0 bg-black/60 flex items-center justify-center p-4" onClick={onClose}>
      <div className="bg-zinc-900 border border-zinc-700 rounded-2xl p-6 w-full max-w-md space-y-4" onClick={(e) => e.stopPropagation()}>
        <h2 className="font-bold">API Keys — Mino chanthecno</h2>
        <p className="text-xs text-zinc-400">
          Gunakan: <code>Authorization: Bearer &lt;key&gt;</code> pada{' '}
          <code>POST /chanthecno/v1/chat/completions</code>
        </p>
        {created && (
          <div className="text-xs bg-emerald-900/30 border border-emerald-700 rounded-lg p-3 break-all select-all">
            ✅ Key baru (sekali tampil): {created}
          </div>
        )}
        <ul className="space-y-2 text-sm">
          {(me?.api_keys || []).map((k) => (
            <li key={k.id} className="flex items-center justify-between bg-zinc-800 rounded-lg px-3 py-2">
              <span>{k.name} <span className="text-zinc-500 text-xs">({k.key})</span></span>
              <button onClick={() => revoke(k.id)} className="text-red-400 text-xs hover:underline">cabut</button>
            </li>
          ))}
        </ul>
        <div className="flex gap-2">
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="nama key (opsional)"
            className="input flex-1" />
          <button onClick={create} className="bg-emerald-500 text-zinc-950 font-semibold rounded-xl px-4 text-sm">Buat</button>
        </div>
        <button onClick={onClose} className="text-sm text-zinc-400 hover:text-white w-full">Tutup</button>
      </div>
    </div>
  )
}
