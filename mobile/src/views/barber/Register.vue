<template>
  <div class="page">
    <van-nav-bar title="新客登记" left-text="返回" left-arrow @click-left="router.back()" />

    <van-form @submit="handleSubmit">
      <van-cell-group inset title="账户">
        <van-field
          v-model="form.phone"
          label="手机号"
          placeholder="11 位手机号"
          maxlength="11"
          required
          @blur="handlePhoneBlur"
        />
        <van-field v-model="form.title" label="账户称呼" placeholder="可空，默认取首位成员姓名" />
      </van-cell-group>

      <!-- 查重命中：给出「选已有成员」与「新增家庭成员」两个动作入口 -->
      <van-cell-group v-if="duplicate" inset title="该手机号已存在账户">
        <van-cell :title="`账户：${duplicate.account.title}`" :label="`含 ${duplicate.members.length} 位成员`" />
        <van-cell
          v-for="m in duplicate.members"
          :key="m.id"
          :title="m.name"
          :label="relationLabel(m.relation)"
          is-link
          @click="goCheckout(m.id)"
        >
          <template #right-icon>
            <van-button size="mini" type="primary" @click.stop="goCheckout(m.id)">直接开单</van-button>
          </template>
        </van-cell>
        <van-cell>
          <van-button block plain type="primary" @click="switchToAddMember">新增家庭成员</van-button>
        </van-cell>
      </van-cell-group>

      <van-cell-group v-if="!duplicate" inset title="首位成员">
        <van-field v-model="form.member_name" label="姓名" placeholder="必填" required />
        <van-field name="relation" label="关系">
          <template #input>
            <van-radio-group v-model="form.relation" direction="horizontal">
              <van-radio v-for="o in RELATION_OPTIONS" :key="o.value" :name="o.value">{{ o.label }}</van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <van-field name="source_channel" label="来源渠道">
          <template #input>
            <van-radio-group v-model="form.source_channel" direction="horizontal">
              <van-radio v-for="o in SOURCE_CHANNEL_OPTIONS" :key="o.value" :name="o.value">{{ o.label }}</van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <!-- 生日只能通过日期选择器录入，禁止手输（MUST NOT 保留可编辑输入） -->
        <van-field
          :model-value="form.birthday"
          label="生日"
          placeholder="点击选择（可选）"
          readonly
          is-link
          @click="openBirthdayPicker"
        />
        <van-field v-model="form.remark" label="备注" type="textarea" rows="2" />
      </van-cell-group>

      <div v-if="!duplicate" class="submit-bar">
        <van-button block type="primary" native-type="submit" :loading="submitting">保存并开单</van-button>
      </div>
    </van-form>

    <!-- Vant 4 日期选择器：v-model 绑定字符串数组（如 ['1990','05','20']），
         不是单个 yyyy-MM-dd 字符串；max-date / min-date 必须传 Date 对象。 -->
    <van-popup v-model:show="showBirthdayPicker" position="bottom" round>
      <van-date-picker
        v-model="birthdayPickerValue"
        title="选择生日"
        :min-date="birthdayMinDate"
        :max-date="birthdayMaxDate"
        @confirm="onBirthdayConfirm"
        @cancel="showBirthdayPicker = false"
      />
    </van-popup>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { checkBarberPhone, createBarberAccount, createBarberMember } from '@/api'
import {
  RELATION_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  isValidMainlandPhone,
  normalizePhone,
  relationLabel,
} from '@/utils/barber'

// 非法手机号的提示文案：全页只有这一处定义（失焦查重与提交前拦截共用）。
const PHONE_INVALID_MESSAGE = '请输入 11 位手机号'

const router = useRouter()
const submitting = ref(false)
const duplicate = ref(null)
// 命中已有账户后切到「新增家庭成员」模式：此时提交走 POST /members 而非 POST /accounts
const existingAccountId = ref(0)

const form = reactive({
  phone: '',
  title: '',
  member_name: '',
  relation: 1,
  source_channel: 1,
  birthday: '',
  remark: '',
})

// ==================== 生日选择器（Vant 4） ====================
// 绑定值是字符串数组：['1990','05','20']，与表单里的 yyyy-MM-dd 互转在本页完成。
const showBirthdayPicker = ref(false)
const birthdayPickerValue = ref([])
// 上限今天（含今天），下限放开到 1900-01-01：Vant 默认下限只回溯 10 年，会挡住正常生日。
const birthdayMaxDate = new Date()
const birthdayMinDate = new Date(1900, 0, 1)
// 打开选择器且表单为空时的初始滚动位置，不落库（必须点「确认」才会写入生日）。
const BIRTHDAY_FALLBACK = new Date(1995, 0, 1)

const pad2 = (n) => String(n).padStart(2, '0')

function dateToPickerValue(date) {
  return [String(date.getFullYear()), pad2(date.getMonth() + 1), pad2(date.getDate())]
}

function openBirthdayPicker() {
  const valid = /^\d{4}-\d{2}-\d{2}$/.test(form.birthday)
  birthdayPickerValue.value = valid ? form.birthday.split('-') : dateToPickerValue(BIRTHDAY_FALLBACK)
  showBirthdayPicker.value = true
}

// confirm 载荷是 { selectedValues, selectedOptions, selectedIndexes }，
// selectedValues 已是补零的 [年, 月, 日] 字符串，直接拼成 yyyy-MM-dd。
function onBirthdayConfirm({ selectedValues }) {
  const [y, m, d] = selectedValues
  form.birthday = `${y}-${pad2(m)}-${pad2(d)}`
  showBirthdayPicker.value = false
}

// ==================== 手机号 ====================
// 手机号失焦查重：命中已有账户时展示成员列表与两个动作入口（spec 要求 1 秒内返回）。
// 与提交前拦截共用 isValidMainlandPhone 这一处判定（判定基于归一化值）。
async function handlePhoneBlur() {
  duplicate.value = null
  existingAccountId.value = 0
  if (!isValidMainlandPhone(form.phone)) return
  const res = await checkBarberPhone(normalizePhone(form.phone))
  if (res.data.matched) {
    duplicate.value = res.data
  }
}

function switchToAddMember() {
  existingAccountId.value = duplicate.value.account.id
  duplicate.value = null
  form.member_name = ''
  form.relation = 5
}

async function handleSubmit() {
  // 新增家庭成员分支不校验手机号（POST /members 不接收手机号）。
  if (!existingAccountId.value && !isValidMainlandPhone(form.phone)) {
    showToast(PHONE_INVALID_MESSAGE)
    return
  }
  if (!form.member_name.trim()) {
    showToast('请填写成员姓名')
    return
  }
  submitting.value = true
  try {
    if (existingAccountId.value) {
      const res = await createBarberMember({
        account_id: existingAccountId.value,
        name: form.member_name,
        relation: form.relation,
        source_channel: form.source_channel,
        birthday: form.birthday || null,
        remark: form.remark,
      })
      showToast(res.data.duplicate_name_warning ? '成员已新增（该账户下已有同名成员）' : '成员已新增')
      // 落地 id 一律取响应的 member_id，取不到就不跳转（保留表单内容）
      const memberId = resolveMemberId(res)
      if (!memberId) return
      goCheckout(memberId)
      return
    }
    const res = await createBarberAccount({
      phone: normalizePhone(form.phone),
      title: form.title,
      member_name: form.member_name,
      relation: form.relation,
      source_channel: form.source_channel,
      birthday: form.birthday || null,
      remark: form.remark,
    })
    showToast('登记成功')
    const memberId = resolveMemberId(res)
    if (!memberId) return
    goCheckout(memberId)
  } finally {
    submitting.value = false
  }
}

// resolveMemberId 取响应里的 data.member_id；缺失或为 0 时就地提示并返回 0，
// 禁止用 undefined / 0 去发起详情请求（会变成 GET /members/undefined）。
function resolveMemberId(res) {
  const id = Number(res?.data?.member_id)
  if (!Number.isFinite(id) || id <= 0) {
    showToast('登记已完成，但未取到成员编号，请到成员列表查看')
    return 0
  }
  return id
}

function goCheckout(memberId) {
  const id = Number(memberId)
  if (!Number.isFinite(id) || id <= 0) {
    showToast('登记已完成，但未取到成员编号，请到成员列表查看')
    return
  }
  // 登记完直接去结算：replace 掉登记页，结算结束返回不会再回到表单
  router.replace({ name: 'BarberCheckout', query: { member_id: id, from: 'register' } })
}
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
}
.submit-bar {
  padding: 24px 16px;
}
</style>
