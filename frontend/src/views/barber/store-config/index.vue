<template>
  <div v-loading="loading">
    <el-card shadow="never">
      <template #header>
        <div class="card-header">
          <span>门店配置</span>
          <el-tag v-if="!canEdit" size="small" type="info">只读（无 store_config:edit 权限）</el-tag>
        </div>
      </template>

      <el-form :model="form" label-width="180px" style="max-width: 640px" :disabled="!canEdit">
        <el-form-item label="经营主体类型">
          <el-radio-group v-model="form.subject_type">
            <el-radio v-for="o in SUBJECT_TYPE_OPTIONS" :key="o.value" :value="o.value">{{ o.label }}</el-radio>
          </el-radio-group>
          <div class="hint">企业法人主体下，充值时购卡人信息必填。</div>
        </el-form-item>

        <el-form-item label="储值扣减顺序">
          <el-radio-group v-model="form.deduction_order">
            <el-radio v-for="o in DEDUCTION_ORDER_OPTIONS" :key="o.value" :value="o.value">{{ o.label }}</el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item label="消费积分（元/分）">
          <el-input-number v-model="form.points_per_yuan" :min="0" />
          <span class="hint">每消费 1 元赠送的积分</span>
        </el-form-item>

        <el-form-item label="积分余额上限">
          <el-input-number v-model="form.points_balance_cap" :min="1" />
        </el-form-item>

        <el-form-item label="单账户成员数上限">
          <el-input-number v-model="form.max_members_per_account" :min="1" :max="20" />
          <span class="hint">取值范围 1–20</span>
        </el-form-item>

        <el-form-item label="银卡阈值（元）">
          <el-input-number v-model="form.level_silver_yuan" :min="0" :precision="2" :step="100" />
        </el-form-item>
        <el-form-item label="金卡阈值（元）">
          <el-input-number v-model="form.level_gold_yuan" :min="0" :precision="2" :step="100" />
        </el-form-item>
        <el-form-item label="黑卡阈值（元）">
          <el-input-number v-model="form.level_black_yuan" :min="0" :precision="2" :step="100" />
        </el-form-item>

        <el-form-item label="次卡功能">
          <el-switch v-model="form.card_enabled" />
        </el-form-item>

        <el-form-item v-if="canEdit">
          <el-button type="primary" :loading="saving" @click="submit">保存配置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card class="rules-card" shadow="never">
      <template #header>积分规则</template>
      <el-table :data="rules" border size="small">
        <el-table-column prop="name" label="规则" min-width="140" />
        <el-table-column prop="rule_key" label="标识" min-width="140" />
        <el-table-column label="积分值" width="130">
          <template #default="{ row }">
            <el-input-number
              v-model="row.points_value"
              :min="0"
              :disabled="!canEdit"
              size="small"
            />
          </template>
        </el-table-column>
        <el-table-column label="启用" width="100">
          <template #default="{ row }">
            <el-switch v-model="row.enabled" :disabled="!canEdit" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100">
          <template #default="{ row }">
            <el-button v-if="canEdit" link type="primary" @click="saveRule(row)">保存</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  getBarberPointsRuleList,
  getBarberStoreConfig,
  updateBarberPointsRule,
  updateBarberStoreConfig,
} from '@/api'
import { DEDUCTION_ORDER_OPTIONS, SUBJECT_TYPE_OPTIONS, toCents, yuan } from '@/utils/barber'

const appStore = useAppStore()
const canEdit = computed(() => appStore.hasPermission('store_config:edit'))

const loading = ref(false)
const saving = ref(false)
const rules = ref([])

const form = reactive({
  subject_type: 1,
  deduction_order: 1,
  points_per_yuan: 1,
  points_balance_cap: 100000,
  max_members_per_account: 6,
  level_silver_yuan: 500,
  level_gold_yuan: 1000,
  level_black_yuan: 3000,
  card_enabled: true,
})

async function fetchConfig() {
  loading.value = true
  try {
    const [cfg, ruleList] = await Promise.all([getBarberStoreConfig(), getBarberPointsRuleList()])
    const c = cfg.data
    Object.assign(form, {
      subject_type: c.subject_type,
      deduction_order: c.deduction_order,
      points_per_yuan: c.points_per_yuan,
      points_balance_cap: c.points_balance_cap,
      max_members_per_account: c.max_members_per_account,
      level_silver_yuan: Number(yuan(c.level_silver_cents)),
      level_gold_yuan: Number(yuan(c.level_gold_cents)),
      level_black_yuan: Number(yuan(c.level_black_cents)),
      card_enabled: !!c.card_enabled,
    })
    rules.value = ruleList.data || []
  } finally {
    loading.value = false
  }
}

async function submit() {
  saving.value = true
  try {
    await updateBarberStoreConfig({
      subject_type: form.subject_type,
      deduction_order: form.deduction_order,
      points_per_yuan: form.points_per_yuan,
      points_balance_cap: form.points_balance_cap,
      max_members_per_account: form.max_members_per_account,
      level_silver_cents: toCents(form.level_silver_yuan),
      level_gold_cents: toCents(form.level_gold_yuan),
      level_black_cents: toCents(form.level_black_yuan),
      card_enabled: form.card_enabled,
    })
    ElMessage.success('配置已保存')
    fetchConfig()
  } finally {
    saving.value = false
  }
}

async function saveRule(row) {
  await updateBarberPointsRule(row.id, { points_value: row.points_value, enabled: row.enabled })
  ElMessage.success('规则已保存')
  fetchConfig()
}

onMounted(fetchConfig)
</script>

<style scoped>
.card-header {
  display: flex;
  align-items: center;
  gap: 8px;
}
.rules-card {
  margin-top: 16px;
}
.hint {
  margin-left: 8px;
  color: #909399;
  font-size: 12px;
}
</style>
