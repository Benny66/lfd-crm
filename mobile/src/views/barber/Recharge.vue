<template>
  <div class="page">
    <van-nav-bar title="储值充值" left-text="返回" left-arrow @click-left="router.back()" />

    <van-loading v-if="loading" class="loading" size="24px">加载中</van-loading>

    <!-- 充值必须落到具体账户：没有账户时先引导选客户，而不是让店员手输账户ID -->
    <EmptyState v-else-if="!form.account_id" type="member" description="请先选择客户">
      <van-button round type="primary" @click="goPick">去选择客户</van-button>
    </EmptyState>

    <van-form v-else @submit="handleSubmit">
      <van-cell-group inset title="账户">
        <van-cell title="账户" :value="accountLabel" />
        <van-cell title="当前储值" :value="`${yuan(storeBalance)} 元`" />
        <van-cell title="经营主体" :value="subjectTypeLabel(subjectType)" />
      </van-cell-group>

      <van-cell-group inset title="经办成员">
        <van-field name="member_id" label="经办成员" required>
          <template #input>
            <van-radio-group v-model="form.member_id">
              <!-- 经办成员是后端必填字段（spec：充值/购卡记录 MUST 含经办成员），只能从账户成员里选 -->
              <van-radio v-for="m in members" :key="m.id" :name="m.id">
                {{ m.name }}（{{ relationLabel(m.relation) }}）
              </van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <van-cell v-if="!members.length" title="该账户暂无成员" value="请先到成员档案登记" />
      </van-cell-group>

      <van-cell-group inset title="金额">
        <van-field v-model="form.principal_yuan" label="本金(元)" type="number" required placeholder="客户实付" />
        <!-- 门店成交额集中在几个整数档：给快捷按钮省掉每次手输，也少打错一个零 -->
        <van-cell class="quick-cell">
          <div class="quick-amount">
            <van-button
              v-for="v in QUICK_AMOUNTS"
              :key="v"
              size="small"
              plain
              type="primary"
              @click="form.principal_yuan = String(v)"
            >
              {{ v }}
            </van-button>
          </div>
        </van-cell>
        <van-field v-model="form.gift_yuan" label="赠送金(元)" type="number" placeholder="可 0" />
        <van-field name="pay_method" label="支付方式">
          <template #input>
            <van-radio-group v-model="form.pay_method" direction="horizontal">
              <van-radio v-for="o in RECHARGE_PAY_METHOD_OPTIONS" :key="o.value" :name="o.value">
                {{ o.label }}
              </van-radio>
            </van-radio-group>
          </template>
        </van-field>
        <van-field v-model="form.activity_name" label="活动名称" placeholder="可选" />
        <van-field v-model="form.prepaid_contract_no" label="预付合同编号" placeholder="可选" />
      </van-cell-group>

      <van-cell-group inset :title="`购卡人信息（${subjectType === 2 ? '企业法人必填' : '选填'}）`">
        <van-field v-model="form.purchaser_name" label="姓名" :required="subjectType === 2" />
        <van-field v-model="form.purchaser_id_type" label="证件类型" placeholder="身份证/营业执照" />
        <van-field v-model="form.purchaser_id_no" label="证件号" :required="subjectType === 2" />
        <van-field v-model="form.purchaser_phone" label="手机号" maxlength="11" />
      </van-cell-group>

      <van-cell-group inset title="告知">
        <van-cell>
          <van-checkbox v-model="form.share_notified" shape="square">
            已告知客户「储值与积分由账户下全部成员共享」
          </van-checkbox>
        </van-cell>
      </van-cell-group>

      <div class="submit-bar">
        <van-button block type="primary" native-type="submit" :loading="submitting">确认充值</van-button>
      </div>
    </van-form>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { createBarberRecharge, getBarberAccount, getBarberMemberList, getBarberStoreConfig } from '@/api'
import { RECHARGE_PAY_METHOD_OPTIONS, relationLabel, subjectTypeLabel, toCents, yuan } from '@/utils/barber'
import EmptyState from '@/components/EmptyState.vue'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const submitting = ref(false)
const account = ref(null)
const members = ref([])
const subjectType = ref(1)

// 门店最常办的几档充值额
const QUICK_AMOUNTS = [500, 1000, 2000, 3000]

const form = reactive({
  account_id: Number(route.query.account_id || 0),
  member_id: Number(route.query.member_id || 0),
  principal_yuan: '',
  gift_yuan: '0',
  pay_method: 2,
  activity_name: '',
  prepaid_contract_no: '',
  purchaser_name: '',
  purchaser_id_type: '',
  purchaser_id_no: '',
  purchaser_phone: '',
  share_notified: false,
})

const storeBalance = computed(
  () => (account.value?.principal_balance_cents || 0) + (account.value?.gift_balance_cents || 0),
)

function goPick() {
  router.push({ name: 'BarberMemberSearch', query: { redirect: 'recharge' } })
}

const accountLabel = computed(() => {
  if (!account.value) return '加载中…'
  return `${account.value.title || '未命名'} · ${account.value.phone_masked || ''}`
})

async function loadAccount() {
  if (!form.account_id) return
  const res = await getBarberAccount(form.account_id)
  account.value = res.data
  const ms = await getBarberMemberList({ page: 1, page_size: 20, account_id: form.account_id })
  members.value = ms.data.list || []
  // 从查档跳进来时已带上 member_id；否则默认选「本人」，没有本人就选第一位
  if (!form.member_id && members.value.length) {
    const self = members.value.find((m) => m.relation === 1)
    form.member_id = (self || members.value[0]).id
  }
}

async function handleSubmit() {
  if (!form.member_id) {
    showToast({ message: '请选择经办成员', position: 'top' })
    return
  }
  if (!form.share_notified) {
    showToast({ message: '请先勾选共享告知', position: 'top' })
    return
  }
  submitting.value = true
  try {
    await createBarberRecharge({
      account_id: form.account_id,
      member_id: form.member_id,
      principal_cents: toCents(form.principal_yuan),
      gift_cents: toCents(form.gift_yuan),
      pay_method: form.pay_method,
      activity_name: form.activity_name,
      prepaid_contract_no: form.prepaid_contract_no,
      purchaser_name: form.purchaser_name,
      purchaser_id_type: form.purchaser_id_type,
      purchaser_id_no: form.purchaser_id_no,
      purchaser_phone: form.purchaser_phone,
      share_notified: form.share_notified,
    })
    showToast({ message: '充值成功', position: 'top' })
    router.back()
  } finally {
    submitting.value = false
  }
}

watch(
  () => form.account_id,
  () => loadAccount(),
)

onMounted(async () => {
  loading.value = true
  try {
    const cfg = await getBarberStoreConfig()
    subjectType.value = cfg.data.subject_type
    await loadAccount()
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.page {
  min-height: 100%;
  background: #f7f8fa;
  padding-bottom: 80px;
}
.loading {
  padding: 32px 0;
  text-align: center;
}
.submit-bar {
  padding: 24px 16px;
}
.quick-cell {
  padding-top: 0;
  padding-bottom: 8px;
}
.quick-amount {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
