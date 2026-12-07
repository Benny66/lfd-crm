package services

import (
	"base-backend/database"
	"base-backend/models"
	"strings"
	"testing"
)

// createMemberForEditTest 造「账户 + 成员」并返回成员 id。
func createMemberForEditTest(t *testing.T, phone, name string, relation, channel int, remark string) uint {
	t.Helper()
	_, memberID := createMemberForExportTest(t, phone, "账户"+name, name, relation, channel, nil, remark)
	return memberID
}

// loadMemberForEditTest 读回成员当前值。
func loadMemberForEditTest(t *testing.T, id uint) models.BarberMember {
	t.Helper()
	var member models.BarberMember
	if err := database.DB.First(&member, id).Error; err != nil {
		t.Fatalf("读取成员 %d 失败: %v", id, err)
	}
	return member
}

// Test_BatchEditMembers_SetsThreeFields 场景「三项统一设置成功」。
func Test_BatchEditMembers_SetsThreeFields(t *testing.T) {
	setupBarberTestDB(t)
	id1 := createMemberForEditTest(t, "13800000101", "甲", models.MemberRelationSelf, models.MemberSourceWalkIn, "")
	id2 := createMemberForEditTest(t, "13800000102", "乙", models.MemberRelationSelf, models.MemberSourceWalkIn, "")
	id3 := createMemberForEditTest(t, "13800000103", "丙", models.MemberRelationSelf, models.MemberSourceWalkIn, "")

	relation := models.MemberRelationSpouse
	channel := models.MemberSourceMeituan
	remark := "老客"
	result, err := BatchEditMembers([]uint{id1, id2, id3}, BatchEditPatch{
		Relation:      &relation,
		SourceChannel: &channel,
		Remark:        &remark,
	})
	if err != nil {
		t.Fatalf("批量编辑失败: %v", err)
	}
	if result.UpdatedCount != 3 {
		t.Fatalf("updated_count 应为 3，实际 %d", result.UpdatedCount)
	}
	if len(result.Rows) != 0 {
		t.Fatalf("成功时 MUST NOT 返回逐行失败原因，实际 %+v", result.Rows)
	}

	for _, id := range []uint{id1, id2, id3} {
		member := loadMemberForEditTest(t, id)
		if member.Relation != relation || member.SourceChannel != channel || member.Remark != remark {
			t.Fatalf("成员 %d 三列应为提交值，实际 relation=%d channel=%d remark=%q",
				id, member.Relation, member.SourceChannel, member.Remark)
		}
		// MUST NOT 触碰姓名与生日。
		if member.Name == "" || member.Birthday != nil {
			t.Fatalf("批量编辑 MUST NOT 改动姓名/生日，实际 %q %v", member.Name, member.Birthday)
		}
	}
}

// Test_BatchEditMembers_RejectsForbiddenField 场景「请求体含禁用字段被拒」。
func Test_BatchEditMembers_RejectsForbiddenField(t *testing.T) {
	setupBarberTestDB(t)
	id1 := createMemberForEditTest(t, "13800000111", "甲", models.MemberRelationSelf, models.MemberSourceWalkIn, "原备注")

	for _, forbidden := range []string{"name", "birthday", "status"} {
		relation := models.MemberRelationSpouse
		_, err := BatchEditMembers([]uint{id1}, BatchEditPatch{
			Relation:      &relation,
			UnknownFields: []string{forbidden},
		})
		if err == nil {
			t.Fatalf("含禁用字段 %q 时 MUST 拒绝整批", forbidden)
		}
		if !strings.Contains(err.Error(), forbidden) || !strings.Contains(err.Error(), "不允许批量修改") {
			t.Fatalf("错误文案 MUST 指明字段 %q 不允许批量修改，实际 %v", forbidden, err)
		}
	}

	member := loadMemberForEditTest(t, id1)
	if member.Relation != models.MemberRelationSelf || member.Remark != "原备注" {
		t.Fatalf("被拒时 MUST NOT 修改任何行，实际 relation=%d remark=%q", member.Relation, member.Remark)
	}
}

// Test_BatchEditMembers_AllOrNothingOnMissingMember 场景「选中行含不存在成员时整批不生效」。
func Test_BatchEditMembers_AllOrNothingOnMissingMember(t *testing.T) {
	setupBarberTestDB(t)
	id1 := createMemberForEditTest(t, "13800000121", "甲", models.MemberRelationSelf, models.MemberSourceWalkIn, "甲备注")
	id2 := createMemberForEditTest(t, "13800000122", "乙", models.MemberRelationSelf, models.MemberSourceWalkIn, "乙备注")
	missingID := uint(999999)

	relation := models.MemberRelationOther
	result, err := BatchEditMembers([]uint{id1, missingID, id2}, BatchEditPatch{Relation: &relation})
	if err != nil {
		t.Fatalf("行级失败 MUST NOT 返回错误（走 updated_count=0 + 逐行原因），实际 %v", err)
	}
	if result.UpdatedCount != 0 {
		t.Fatalf("updated_count 应为 0，实际 %d", result.UpdatedCount)
	}

	var reason string
	for _, row := range result.Rows {
		if row.ID == missingID {
			reason = row.Reason
		}
	}
	if !strings.Contains(reason, "成员不存在") {
		t.Fatalf("逐行原因 MUST 含「成员不存在」，实际 %+v", result.Rows)
	}

	for _, id := range []uint{id1, id2} {
		if member := loadMemberForEditTest(t, id); member.Relation != models.MemberRelationSelf {
			t.Fatalf("成员 %d MUST NOT 被修改，实际 relation=%d", id, member.Relation)
		}
	}
}

// Test_BatchEditMembers_RejectsInvalidEnum 场景「枚举值非法被拒」。
func Test_BatchEditMembers_RejectsInvalidEnum(t *testing.T) {
	setupBarberTestDB(t)
	id := createMemberForEditTest(t, "13800000131", "甲", models.MemberRelationSelf, models.MemberSourceWalkIn, "")

	badRelation := 9
	if _, err := BatchEditMembers([]uint{id}, BatchEditPatch{Relation: &badRelation}); err == nil {
		t.Fatal("relation=9 MUST 被拒")
	}
	badChannel := 9
	if _, err := BatchEditMembers([]uint{id}, BatchEditPatch{SourceChannel: &badChannel}); err == nil {
		t.Fatal("source_channel=9 MUST 被拒")
	}

	// 合法边界：relation=1..5、source_channel=0（清空回未填）..8。
	okRelation := models.MemberRelationOther
	okChannel := models.MemberSourceUnspecified
	if _, err := BatchEditMembers([]uint{id}, BatchEditPatch{
		Relation:      &okRelation,
		SourceChannel: &okChannel,
	}); err != nil {
		t.Fatalf("合法枚举 MUST 通过，实际 %v", err)
	}
	if member := loadMemberForEditTest(t, id); member.SourceChannel != models.MemberSourceUnspecified {
		t.Fatalf("source_channel=0 MUST 能清空回未填，实际 %d", member.SourceChannel)
	}
}

// Test_BatchEditMembers_RejectsLongRemark 场景「备注超长被拒」。
func Test_BatchEditMembers_RejectsLongRemark(t *testing.T) {
	setupBarberTestDB(t)
	id := createMemberForEditTest(t, "13800000141", "甲", models.MemberRelationSelf, models.MemberSourceWalkIn, "原备注")

	longRemark := strings.Repeat("字", 501)
	_, err := BatchEditMembers([]uint{id}, BatchEditPatch{Remark: &longRemark})
	if err == nil {
		t.Fatal("501 字备注 MUST 被拒")
	}
	if err.Error() != "备注不能超过 500 字" {
		t.Fatalf("错误文案应为「备注不能超过 500 字」，实际 %q", err.Error())
	}
	if member := loadMemberForEditTest(t, id); member.Remark != "原备注" {
		t.Fatalf("被拒时 MUST NOT 修改任何行，实际 %q", member.Remark)
	}

	// 恰好 500 字允许。
	limitRemark := strings.Repeat("字", 500)
	if _, err := BatchEditMembers([]uint{id}, BatchEditPatch{Remark: &limitRemark}); err != nil {
		t.Fatalf("500 字备注 MUST 允许，实际 %v", err)
	}
}

// Test_BatchEditMembers_RejectsEmptyIDs 场景「未选中任何成员被拒」。
func Test_BatchEditMembers_RejectsEmptyIDs(t *testing.T) {
	setupBarberTestDB(t)

	remark := "老客"
	_, err := BatchEditMembers(nil, BatchEditPatch{Remark: &remark})
	if err == nil {
		t.Fatal("空 ids MUST 被拒")
	}
	if err.Error() != "请选择要修改的成员" {
		t.Fatalf("错误文案应为「请选择要修改的成员」，实际 %q", err.Error())
	}

	// 空 ids 数组同样被拒。
	if _, err := BatchEditMembers([]uint{}, BatchEditPatch{Remark: &remark}); err == nil {
		t.Fatal("空 ids 数组 MUST 被拒")
	}
	// 三项全不传（无字段可改）同样被拒。
	if _, err := BatchEditMembers([]uint{1}, BatchEditPatch{}); err == nil {
		t.Fatal("无字段可改 MUST 被拒")
	}
}
