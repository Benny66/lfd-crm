package models

// 通用店内员工表（openspec/changes/add-stylist-management）。
//
// 登录账号（User）与店内岗位分离：员工是独立实体，有自增 id；发型师只是
// 岗位类型之一。订单 / 理发记录的 stylist_id 指向本表 id，不再指向 user.id。
// 岗位类型用字符串常量，新增岗位只加常量 + 服务层白名单，不改表、不迁移。
type BarberStaff struct {
	BaseModel
	// StaffNo 工号，全局唯一
	StaffNo string `gorm:"size:32;uniqueIndex;not null" json:"staff_no"`
	// Name 员工姓名（取名链第一优先级）
	Name string `gorm:"size:50;not null" json:"name"`
	// Phone 联系电话
	Phone string `gorm:"size:20" json:"phone"`
	// StaffType 岗位类型，取值见 StaffType* 常量
	StaffType string `gorm:"size:20;index;not null" json:"staff_type"`
	// UserID 关联登录账号；NULL 表示未关联，非 NULL 唯一（一个账号最多关联一名员工）。
	// 刻意不建物理外键：与 User.DeptID 的既有约定一致，引用完整性由服务层保证。
	UserID *uint `gorm:"uniqueIndex" json:"user_id"`
	// Status 启用状态，取值见 StaffStatus* 常量
	Status int `gorm:"default:1" json:"status"`
	// Sort 列表排序，小的在前
	Sort int `gorm:"default:0" json:"sort"`
}

// TableName 显式指定表名：GORM 默认复数化会把 Staff 变成 staffs，
// 而历史迁移与种子脚本统一使用 barber_staff 这一名称。
func (BarberStaff) TableName() string { return "barber_staff" }

// 岗位类型。字符串枚举便于自解释与扩展（见 design D1）。
const (
	StaffTypeBarber       = "barber"
	StaffTypeManager      = "manager"
	StaffTypeReceptionist = "receptionist"
	StaffTypeTechnician   = "technician"
)

// 员工启用状态。
const (
	StaffStatusOn  = 1
	StaffStatusOff = 0
)
