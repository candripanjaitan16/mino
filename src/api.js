// api.js — pembungkus panggilan ke Mino server (identitas chanthecno).
// Basis URL: https://thecnomino.chanthecno.com (produksi) / http://localhost:8080 (dev).

export const API = (() => {
  const base = import.meta.env.VITE_MINO_API || ''
  return {
    base,
    chat: `${base}/chanthecno/v1/chat/completions`,
    models: `${base}/chanthecno/v1/models`,
    register: `${base}/chanthecno/v1/auth/register`,
    login: `${base}/chanthecno/v1/auth/login`,
    me: `${base}/chanthecno/v1/me`,
    conversations: `${base}/chanthecno/v1/conversations`,
    messages: (id) => `${base}/chanthecno/v1/conversations/${id}/messages`,
    deleteConversation: (id) => `${base}/chanthecno/v1/conversations/${id}`,
    keys: `${base}/chanthecno/v1/keys`,
    upload: `${base}/chanthecno/v1/upload`,
  }
})()

export function getToken() {
  return localStorage.getItem('mino_token') || ''
}
export function setToken(t) {
  t ? localStorage.setItem('mino_token', t) : localStorage.removeItem('mino_token')
}

export async function req(url, { method = 'GET', body, headers = {}, raw = false } = {}) {
  const res = await fetch(url, {
    method,
    headers: {
      ...(raw ? {} : { 'Content-Type': 'application/json' }),
      Authorization: `Bearer ${getToken()}`,
      ...headers,
    },
    body: raw ? body : body ? JSON.stringify(body) : undefined,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data?.error?.message || `HTTP ${res.status}`)
  return data
}

// Panggil model via endpoint utama Mino.
// parts: array [{type:'text',text}, {type:'image_url',image_url:{url}}, {type:'file',filename,text}]
export async function chatComplete(messages) {
  return req(API.chat, {
    method: 'POST',
    body: { model: 'mino-gguf', messages, stream: false },
  })
}

export async function uploadFile(file) {
  const fd = new FormData()
  fd.append('file', file)
  return req(API.upload, { method: 'POST', body: fd, raw: true })
}
