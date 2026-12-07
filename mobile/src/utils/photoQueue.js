// 理发照片弱网暂存与补传（openspec/changes/barber-haircut-record）。
//
// 队列落在 localStorage：一条记录最多 9 张、压缩后单张约 1-2MB，一轮服务够用；
// IndexedDB 的异步复杂度在这个数据量下没有收益。
//
// 队列项：{ key, recordId, name, dataUrl, angle }
const QUEUE_KEY = 'barber_haircut_photo_queue'

function readQueue() {
  try {
    const raw = localStorage.getItem(QUEUE_KEY)
    const arr = raw ? JSON.parse(raw) : []
    return Array.isArray(arr) ? arr : []
  } catch {
    return []
  }
}

function writeQueue(list) {
  try {
    localStorage.setItem(QUEUE_KEY, JSON.stringify(list))
    return true
  } catch {
    // 配额写满：调用方要提示用户，不能静默丢图
    return false
  }
}

// dataUrlToFile 把队列里的 dataURL 还原成 File。
export function dataUrlToFile(dataUrl, name) {
  const [meta, base64] = String(dataUrl).split(',')
  const mime = (meta.match(/data:([^;]+);/) || [])[1] || 'image/jpeg'
  const bin = atob(base64 || '')
  const buf = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i += 1) buf[i] = bin.charCodeAt(i)
  return new File([buf], name || 'photo.jpg', { type: mime })
}

// enqueue 入队。返回 false 表示配额不足（调用方必须提示）。
export function enqueue(item) {
  const list = readQueue()
  const entry = {
    key: `${item.recordId}-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`,
    recordId: item.recordId,
    name: item.name || 'photo.jpg',
    dataUrl: item.dataUrl,
    angle: item.angle || 6,
  }
  list.push(entry)
  return writeQueue(list)
}

// pendingFor 返回某条记录的待补传项。
export function pendingFor(recordId) {
  return readQueue().filter((it) => String(it.recordId) === String(recordId))
}

// remove 出队（补传成功或用户放弃）。
export function remove(key) {
  writeQueue(readQueue().filter((it) => it.key !== key))
}

// flush 把队列里某条记录的照片补传。uploader 为 (recordId, files) => Promise。
// 返回 { uploaded, failed }。
export async function flush(recordId, uploader) {
  const items = pendingFor(recordId)
  let uploaded = 0
  let failed = 0
  for (const it of items) {
    try {
      await uploader(it.recordId, [dataUrlToFile(it.dataUrl, it.name)])
      remove(it.key)
      uploaded += 1
    } catch {
      failed += 1
    }
  }
  return { uploaded, failed }
}
