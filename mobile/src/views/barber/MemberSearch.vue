<template>
  <div class="page">
    <van-nav-bar :title="redirect ? `选择客户 · ${redirect.label}` : '成员查档'" left-text="返回" left-arrow @click-left="router.back()" />

    <van-search
      v-model="keyword"
      placeholder="姓名 / 手机号后四位"
      show-action
      @search="handleSearch"
    >
      <template #action>
        <div @click="handleSearch">查询</div>
      </template>
    </van-search>

    <van-loading v-if="loading" class="loading" size="24px">检索中</van-loading>

    <van-empty v-else-if="!list.length" description="未检索到成员" />

    <van-cell-group v-else inset>
      <van-cell
        v-for="m in list"
        :key="m.id"
        is-link
        @click="goDetail(m.id)"
      >
        <template #title>
          <div class="row">
            <van-image v-if="m.avatar" round width="36" height="36" :src="m.avatar" />
            <div v-else class="avatar-fallback">{{ (m.name || '?').slice(0, 1) }}</div>
            <div class="info">
              <div class="name">
                {{ m.name }}
                <van-tag size="medium" plain>{{ relationLabel(m.relation) }}</van-tag>
              </div>
              <div class="sub">{{ m.phone_masked }} · 账户 {{ m.account_id }}</div>
            </div>
          </div>
        </template>
        <template #right-icon>
          <van-button size="mini" type="primary" @click.stop="goAction(m)">{{ redirect ? redirect.label : '开单' }}</van-button>
        </template>
      </van-cell>
    </van-cell-group>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getBarberMemberList } from '@/api'
import { relationLabel } from '@/utils/barber'

const route = useRoute()
const router = useRouter()

// 首页的「储值充值 / 购买次卡 / 余额流水」必须先选客户：查档页带上 redirect 后，
// 列表右侧按钮从「开单」换成对应动作，选中后按 account_id 跳过去。
const REDIRECTS = {
  checkout: { label: '开单', name: 'BarberCheckout' },
  // 无开单权的角色（发型师）用「记一笔」进理发记录表单
  haircut: { label: '记一笔', name: 'BarberHaircutCreate' },
  recharge: { label: '充值', name: 'BarberRecharge' },
  'buy-card': { label: '购卡', name: 'BarberBuyCard' },
  'balance-ledger': { label: '流水', name: 'BarberBalanceLedger' },
}

// 带 redirect 说明是「从开单/记一笔入口进来选客户」，属于一次性流程：
// 后续跳转一律 replace，把选客户页从历史里替掉，流程结束返回即回来源 tab。
const inFlow = computed(() => !!route.query.redirect)
const redirect = computed(() => REDIRECTS[route.query.redirect] || null)
const keyword = ref('')
const list = ref([])
const loading = ref(false)

// 11 位数字按「手机号后四位」检索，其余按姓名模糊检索（spec 两种检索都要求）。
async function handleSearch() {
  const kw = keyword.value.trim()
  loading.value = true
  try {
    const params = { page: 1, page_size: 50 }
    if (/^\d{4}$/.test(kw)) {
      params.phone_last_four = kw
    } else if (kw) {
      params.keyword = kw
    }
    const res = await getBarberMemberList(params)
    list.value = res.data.list || []
  } finally {
    loading.value = false
  }
}

function goDetail(id) {
  const target = {
    name: 'BarberMemberDetail',
    params: { id },
    query: inFlow.value ? { from: route.query.redirect } : {},
  }
  if (inFlow.value) router.replace(target)
  else router.push(target)
}

function goAction(m) {
  if (redirect.value) {
    // 流程内：替换掉本页，选中即进入动作页
    router.replace({
      name: redirect.value.name,
      query: { account_id: m.account_id, member_id: m.id, from: route.query.redirect },
    })
    return
  }
  router.push({ name: 'BarberCheckout', query: { member_id: m.id } })
}

onMounted(handleSearch)
</script>

<style scoped>
.page {
  min-height: 100%;
  /* 该页同时是 tab 根页，底部 fixed 导航需要占位 */
  padding-bottom: calc(72px + env(safe-area-inset-bottom));
  background: #f7f8fa;
}
.loading {
  padding: 32px 0;
  text-align: center;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
}
.avatar-fallback {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: #ecf5ff;
  color: #409eff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
}
.name {
  font-size: 15px;
  display: flex;
  align-items: center;
  gap: 6px;
}
.sub {
  font-size: 12px;
  color: #969799;
}
</style>
