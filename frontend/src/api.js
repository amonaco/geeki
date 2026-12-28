// Thin wrapper around fetch for Geeki's JSON API.
export class ApiError extends Error {
  constructor(status, message, data) {
    super(message)
    this.status = status
    this.data = data // the whole answer, which may hold details
  }
}

let onUnauthorized = () => {}
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn
}

async function request(method, path, body) {
  let res
  try {
    res = await fetch('/api' + path, {
      method,
      headers: body === undefined || body instanceof Blob ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined || body instanceof Blob ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'Could not reach the server. Check your connection and try again.')
  }
  const data = res.status === 204 ? null : await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/')) onUnauthorized()
    const msg = data?.error || `The server returned an error (${res.status}).`
    throw new ApiError(res.status, msg[0].toUpperCase() + msg.slice(1), data)
  }
  return data
}

// The API address of a node, given its path (/ops/guides). Paths may come from
// the address bar, so anything special in them is escaped.
export const node = (path, query = '') => '/tree' + path.split('/').map(encodeURIComponent).join('/') + query

export const api = {
  get: (path) => request('GET', path),
  post: (path, body) => request('POST', path, body),
  upload: (path, file) => request('POST', path, file),
  put: (path, body) => request('PUT', path, body),
  patch: (path, body) => request('PATCH', path, body),
  delete: (path) => request('DELETE', path),
}
