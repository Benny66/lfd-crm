// 客户档案批量编辑：整批统一设置「与户主关系 / 来源渠道 / 备注」，全有或全无。
//
// 分层铁律：本文件 MUST NOT import gin。
//
// 关键约束（design D6）：
//   - 白名单只接受 relation / source_channel / remark，出现其余字段 MUST 拒绝整批
//     （MUST NOT 采用「忽略未知字段」策略，否则店主会以为改了）；
//   - 请求级非法（空 ids、枚举越界、备注超长、禁用字段）返回错误 → controller 转 400；
//   - 行级失败（选中行含不存在成员）MUST NOT 返回错误，走 updated_count=0 + 逐行原因；
//   - 单事务，任一选中成员不存在则一行都不改（全有或全无）；
//   - MUST NOT 触碰余额、积分、姓名、生日、成员状态。
package services

import (
	"base-backend/database"
	"base-backend/models"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// 批量编辑的枚举与长度约束（与 spec 一致：relation 1..5、source_channel 0..8）。
const (
	batchEditMinRelation      = models.MemberRelationSelf      // 1
	batchEditMaxRelation      = models.MemberRelationOther     // 5
	batchEditMinSourceChannel = models.MemberSourceUnspecified // 0（清空回「未填」）
	batchEditMaxSourceChannel = models.MemberSourceOther       // 8
	batchEditMaxRemarkRunes   = 500
)

// BatchEditPatch 批量编辑的字段补丁。
//
// 三个指针字段为 nil 表示「本次不修改该字段」；Remark 传空串表示清空。
type BatchEditPatch struct {
	Relation      *int
	SourceChannel *int
	Remark        *string
	// UnknownFields 请求体里出现的白名单外字段名（由 controller 解析 JSON 后填入）。
	//
	// service 据此拒绝整批：这些字段 MUST NOT 被批量修改，
	// controller MUST 把请求体的全部键与白名单比对后填入本字段。
	UnknownFields []string
}

// hasEditableField 是否存在可修改字段。
func (p BatchEditPatch) hasEditableField() bool {
	return p.Relation != nil || p.SourceChannel != nil || p.Remark != nil
}

// BatchEditRowResult 批量编辑的逐行结果（行级失败时给出原因）。
type BatchEditRowResult struct {
	ID     uint   `json:"id"`
	Reason string `json:"reason"`
}

// BatchEditResult 批量编辑结果。
type BatchEditResult struct {
	UpdatedCount int                  `json:"updated_count"`
	Rows         []BatchEditRowResult `json:"rows"`
}

// errBatchEditMemberMissing 内部哨兵：选中行含不存在的成员，用于中止事务。
var errBatchEditMemberMissing = errors.New("成员不存在")

// BatchEditMembers 批量设置三项属性：ids 去重后整批统一写入，全有或全无。
//
// 返回错误表示请求级非法（controller 转 400）；返回结果表示请求成立，
// 行级失败体现在 UpdatedCount=0 与 Rows 的逐行原因里（controller 转 200）。
func BatchEditMembers(ids []uint, patch BatchEditPatch) (*BatchEditResult, error) {
	uniqueIDs := dedupeBatchEditIDs(ids)
	if len(uniqueIDs) == 0 {
		return nil, errors.New("请选择要修改的成员")
	}
	if len(patch.UnknownFields) > 0 {
		return nil, fmt.Errorf("字段「%s」不允许批量修改", patch.UnknownFields[0])
	}
	if !patch.hasEditableField() {
		return nil, errors.New("请选择要修改的内容")
	}
	if patch.Relation != nil &&
		(*patch.Relation < batchEditMinRelation || *patch.Relation > batchEditMaxRelation) {
		return nil, errors.New("与户主关系取值应为 1-5")
	}
	if patch.SourceChannel != nil &&
		(*patch.SourceChannel < batchEditMinSourceChannel || *patch.SourceChannel > batchEditMaxSourceChannel) {
		return nil, errors.New("来源渠道取值应为 0-8")
	}
	if patch.Remark != nil && len([]rune(*patch.Remark)) > batchEditMaxRemarkRunes {
		return nil, errors.New("备注不能超过 500 字")
	}

	result := &BatchEditResult{Rows: []BatchEditRowResult{}}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		// 一次 IN 查存在性（MUST NOT 逐行 SELECT）。
		var foundIDs []uint
		if err := tx.Model(&models.BarberMember{}).
			Where("id IN ?", uniqueIDs).
			Pluck("id", &foundIDs).Error; err != nil {
			return err
		}
		found := make(map[uint]bool, len(foundIDs))
		for _, id := range foundIDs {
			found[id] = true
		}

		missing := make([]uint, 0)
		for _, id := range uniqueIDs {
			if !found[id] {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			// 全有或全无：一行都不改，逐行给出原因后正常返回。
			for _, id := range missing {
				result.Rows = append(result.Rows, BatchEditRowResult{ID: id, Reason: errBatchEditMemberMissing.Error()})
			}
			return errBatchEditMemberMissing
		}

		// 一次 IN 更新（只写白名单内的列；MUST NOT 触碰姓名/生日/状态/资产）。
		updates := map[string]interface{}{}
		if patch.Relation != nil {
			updates["relation"] = *patch.Relation
		}
		if patch.SourceChannel != nil {
			updates["source_channel"] = *patch.SourceChannel
		}
		if patch.Remark != nil {
			updates["remark"] = strings.TrimSpace(*patch.Remark)
		}

		res := tx.Model(&models.BarberMember{}).Where("id IN ?", uniqueIDs).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if int(res.RowsAffected) != len(uniqueIDs) {
			// 行数不符（并发删除等）时整批回滚，避免「只改了一部分」。
			for _, id := range uniqueIDs {
				result.Rows = append(result.Rows, BatchEditRowResult{ID: id, Reason: errBatchEditMemberMissing.Error()})
			}
			return errBatchEditMemberMissing
		}
		result.UpdatedCount = len(uniqueIDs)
		return nil
	})
	if err != nil {
		if errors.Is(err, errBatchEditMemberMissing) {
			// 行级失败：不返回错误，由 controller 走 code 200 + 逐行原因。
			return result, nil
		}
		return nil, err
	}

	return result, nil
}

// dedupeBatchEditIDs 去重并保持传入顺序。
func dedupeBatchEditIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	unique := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	return unique
}
