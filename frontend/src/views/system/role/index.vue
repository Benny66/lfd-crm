<template>
  <div>
    <el-card class="search-card" shadow="never">
      <el-form inline>
        <el-form-item label="关键字">
          <el-input v-model="query.keyword" placeholder="角色名/编码" clearable style="width: 220px" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="toolbar">
        <el-button v-permission="'roles:create'" type="primary" :disabled="demoLocked" :title="demoLocked ? '演示环境不开放账号与权限的改动' : ''" @click="openCreate">新增角色</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column prop="name" label="角色名" width="140" />
        <el-table-column prop="code" label="编码" width="140" />
        <el-table-column prop="description" label="描述" />
        <el-table-column prop="sort" label="排序" width="80" />
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small">
              {{ row.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button v-permission="'roles:edit'" size="small" :disabled="demoLocked" :title="demoLocked ? '演示环境不开放账号与权限的改动' : ''" @click="openEdit(row)">编辑</el-button>
            <el-button v-permission="'roles:edit'" size="small" type="primary" :disabled="demoLocked" :title="demoLocked ? '演示环境不开放账号与权限的改动' : ''" @click="openAssign(row)">分配权限</el-button>
            <el-button v-permission="'roles:delete'" size="small" type="danger" :disabled="demoLocked" :title="demoLocked ? '演示环境不开放账号与权限的改动' : ''" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        class="pagination"
        :current-page="query.page"
        :page-size="query.page_size"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="handlePageChange"
      />
    </el-card>

    <!-- 新增/编辑弹窗 -->
    <el-dialog v-model="dialogVisible" :title="isEdit ? '编辑角色' : '新增角色'" width="420px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="角色名" required>
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="编码" required>
          <el-input v-model="form.code" :disabled="isEdit" placeholder="如 user / admin" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" />
        </el-form-item>
        <!-- 数据范围：并入角色弹窗，不新增独立菜单；resource 字段不出现在界面上 -->
        <el-form-item v-if="isEdit" label="数据范围">
          <el-select v-model="form.scope" placeholder="未配置（全量）" style="width: 100%">
            <el-option v-for="opt in scopeOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
          <div class="scope-tip">未配置 = 全量可见；可选：全部数据 / 仅本人数据</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">确定</el-button>
      </template>
    </el-dialog>

    <!-- 分配权限弹窗 -->
    <el-dialog v-model="assignVisible" title="分配权限" width="480px">
      <el-tree
        v-if="permissionTree.length > 0"
        ref="treeRef"
        :data="permissionTree"
        show-checkbox
        node-key="id"
        :props="{ label: 'label', children: 'children' }"
        default-expand-all
      />
      <el-empty v-else description="暂无权限数据" :image-size="60" />
      <template #footer>
        <el-button @click="assignVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleAssign">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
const appStore = useAppStore()
// 演示环境：账号与权限体系只读，与后端 DemoGuard 同规则
const demoLocked = computed(() => appStore.demoMode)

import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAppStore } from '@/stores/app'
import {
  getRoleList, createRole, updateRole, deleteRole,
  getAllPermissions, getRolePermissions, assignPermissionsToRole,
  getRoleDataScope, setRoleDataScope,
} from '@/api'
import { buildPermissionTree } from '@/utils/permissionTree'

const list = ref([])
const total = ref(0)
const loading = ref(false)
const query = reactive({ page: 1, page_size: 10, keyword: '' })

const dialogVisible = ref(false)
const isEdit = ref(false)
const submitting = ref(false)
const form = reactive({ id: null, name: '', code: '', description: '', sort: 0, scope: '' })

// 只暴露真正可用的两档：部门三档（dept / dept_and_child / custom）已从界面下线，
// 原因是业务资源未接部门列（除用户列表外），配了会落到空集——见
// openspec/changes/hide-department-management。后端仍认五档，此处只是不提供入口。
const scopeOptions = [
  { label: '全部数据', value: 'all' },
  { label: '仅本人数据', value: 'self' },
]

const assignVisible = ref(false)
const assignRoleId = ref(null)
const permissionTree = ref([])
const treeRef = ref(null)

async function fetchList() {
  loading.value = true
  try {
    const res = await getRoleList(query)
    list.value = res.data.list
    total.value = res.data.total
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  query.page = 1
  fetchList()
}
function handleReset() {
  query.keyword = ''
  handleSearch()
}
function handlePageChange(p) {
  query.page = p
  fetchList()
}

function openCreate() {
  isEdit.value = false
  Object.assign(form, { id: null, name: '', code: '', description: '', sort: 0, scope: '' })
  dialogVisible.value = true
}
async function openEdit(row) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id, name: row.name, code: row.code, description: row.description, sort: row.sort, scope: '',
  })
  dialogVisible.value = true
  try {
    // 无规则的存量角色：后端返回 scope 空串 → 界面显示「未配置（全量）」占位，
    // 不得替管理员默认选中某一档（尤其不能默认 self）
    const res = await getRoleDataScope(row.id)
    form.scope = res.data?.scope || ''
  } catch (e) {
    form.scope = ''
  }
}

async function handleSubmit() {
  if (!form.name || !form.code) {
    ElMessage.warning('请填写角色名和编码')
    return
  }
  submitting.value = true
  try {
    if (isEdit.value) {
      await updateRole(form.id, { name: form.name, description: form.description, sort: form.sort })
      // 角色更新成功后再落范围配置；scope 为空串代表管理员未配置过，
      // 不提交（后端只接受五档取值，空串会被按「无效档位」拒绝）。
      // 界面已不再提供 dept / dept_and_child / custom，故不携带 dept_ids。
      if (form.scope) {
        await setRoleDataScope(form.id, { scope: form.scope })
      }
      ElMessage.success('更新成功')
    } else {
      await createRole({ name: form.name, code: form.code, description: form.description, sort: form.sort })
      ElMessage.success('创建成功')
    }
    dialogVisible.value = false
    fetchList()
  } finally {
    submitting.value = false
  }
}

function handleDelete(row) {
  ElMessageBox.confirm(`确定删除角色「${row.name}」？`, '警告', { type: 'error' })
    .then(async () => {
      await deleteRole(row.id)
      ElMessage.success('删除成功')
      fetchList()
    })
    .catch(() => {})
}

// 收集树里真实权限项的 id（分组节点 id 是 group:<模块名> 字符串，不是权限实体，必须排除）
function collectPermissionIds(nodes) {
  const ids = []
  nodes.forEach((node) => {
    if (node.isGroup) {
      ids.push(...collectPermissionIds(node.children || []))
    } else {
      ids.push(node.id)
    }
  })
  return ids
}

async function openAssign(row) {
  assignRoleId.value = row.id
  // 按权限码资源前缀分组构树（与权限管理列表页共用同一套逻辑）。
  // departments:* 已无业务入口，分配树不展示；权限管理列表页仍保留完整台账，
  // 故过滤只发生在这里，不动共用模块 @/utils/permissionTree。
  const permsRes = await getAllPermissions()
  const perms = (permsRes.data || []).filter(
    (p) => !String(p.code || '').startsWith('departments:'),
  )
  permissionTree.value = buildPermissionTree(perms)

  // 回显已分配权限：只喂真实权限 id，历史脏值/分组合成 id 用当前树做存在性过滤挡掉
  const assignedRes = await getRolePermissions(row.id)
  const assigned = assignedRes.data || []
  const validIds = new Set(collectPermissionIds(permissionTree.value))
  const checkedIds = assigned.filter((id) => validIds.has(id))
  assignVisible.value = true
  setTimeout(() => {
    treeRef.value?.setCheckedKeys(checkedIds)
  }, 100)
}

async function handleAssign() {
  // 勾选一级分组会连带勾中该组全部权限项，但 getCheckedKeys 同时返回分组节点本身
  // （id 为 group:<模块名> 字符串）——这一行过滤是本次唯一会写出脏数据的地方，不要省
  const checkedKeys = (treeRef.value?.getCheckedKeys() || []).filter((k) => typeof k === 'number')
  submitting.value = true
  try {
    await assignPermissionsToRole(assignRoleId.value, { permission_ids: checkedKeys })
    ElMessage.success('权限分配成功')
    assignVisible.value = false
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  fetchList()
})
</script>

<style scoped>
.search-card {
  margin-bottom: 16px;
}
.toolbar {
  margin-bottom: 16px;
}
.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
.scope-tip {
  margin-top: 4px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.5;
}
</style>
