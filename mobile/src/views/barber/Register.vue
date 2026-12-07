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
        <van-field v-model="form.birthday" label="生日" placeholder="yyyy-MM-dd（可选）" />
        <van-field v-model="form.remark" label="备注" type="textarea" rows="2" />
      </van-cell-group>

      <div v-if="!duplicate" class="submit-bar">
        <van-button block type="primary" native-type="submit" :loading="submitting">保存并开单</van-button>
      </div>
    </van-form>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { checkBarberPhone, createBarberAccount, createBarberMember } from '@/api'
import { RELATION_OPTIONS, SOURCE_CHANNEL_OPTIONS, relationLabel } from '@/utils/barber'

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

// 手机号失焦查重：命中已有账户时展示成员列表与两个动作入口（spec 要求 1 秒内返回）。
async function handlePhoneBlur() {
  duplicate.value = null
  existingAccountId.value = 0
  const phone = form.phone.trim()
  if (phone.length !== 11) return
  const res = await checkBarberPhone(phone)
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
  if (form.phone.trim().length !== 11 && !existingAccountId.value) {
    showToast('请输入 11 位手机号')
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
      goCheckout(res.data.member_id)
      return
    }
    const res = await createBarberAccount({
      phone: form.phone,
      title: form.title,
      member_name: form.member_name,
      relation: form.relation,
      source_channel: form.source_channel,
      birthday: form.birthday || null,
      remark: form.remark,
    })
    showToast('登记成功')
    goCheckout(res.data.member_id)
  } finally {
    submitting.value = false
  }
}

function goCheckout(memberId) {
  router.push({ name: 'BarberCheckout', query: { member_id: memberId } })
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
