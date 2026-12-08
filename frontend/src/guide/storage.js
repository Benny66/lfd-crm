// 引导「已看过」的本地记录。
// 键含用户标识与内容版本：同一台电脑多账号互不影响，内容升级后重新引导一次。
// 无痕/配额异常下读写都会抛错，这里全部吞掉，由调用方用内存标记兜底同页去重。
import { GUIDE_VERSION } from './flows'

// 注意：键名不要写成「词-冒号-词」的形态，前端 RBAC 护栏会把引号包裹的这种串当成权限码校验。
const KEY_PREFIX = 'guide.done'

/** 取用户标识：优先 id，回退 username，都没有返回空串（调用方据此不自动启动） */
export function resolveUserId(userInfo) {
  if (!userInfo) return ''
  const id = userInfo.id ?? userInfo.user_id
  if (id !== undefined && id !== null && id !== '') return String(id)
  return userInfo.username ? String(userInfo.username) : ''
}

export function doneKey(userId, version = GUIDE_VERSION) {
  return `${KEY_PREFIX}:${userId}:v${version}`
}

export function isDone(userId) {
  if (!userId) return false
  try {
    return localStorage.getItem(doneKey(userId)) === '1'
  } catch {
    return false
  }
}

export function markDone(userId) {
  if (!userId) return false
  try {
    localStorage.setItem(doneKey(userId), '1')
    return true
  } catch {
    return false
  }
}

// 同一次页面加载内只自动启动一次：localStorage 不可用时仍能防重复弹窗
let autoStarted = false

export function hasAutoStartedThisLoad() {
  return autoStarted
}

export function markAutoStartedThisLoad() {
  autoStarted = true
}
